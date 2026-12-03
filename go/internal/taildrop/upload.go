package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// Local files and folders that go to another device's share, with Taildrive.
// They run like downloads, but in a queue of their own, and are forgotten
// when the layer ends. Nothing on the device is replaced. A folder is made
// first, then its files are sent one after another; what was sent stays if
// the rest is stopped. Only the part of a file that was being sent is
// deleted again.

const (
	uploadAtOnce = 2
	maxUploads   = protocol.DriveMaxItems // that have not ended
)

// leftTimeout is how long deleting the part of a file may take.
var leftTimeout = 20 * time.Second

// Share is what an upload needs of another device's share. Its paths begin
// with the device.
type Share interface {
	Exists(ctx context.Context, path []string) (bool, error)
	Mkdir(ctx context.Context, path []string) error
	Put(ctx context.Context, path []string, body io.Reader, size int64) error
	Delete(ctx context.Context, path []string) error
}

var (
	errExists      = &taildrive.Problem{Code: protocol.DriveExists, Text: "there is already a file or folder with this name"}
	errSendSilent  = &taildrive.Problem{Code: protocol.DriveTimeout, Text: "the device does not take anything any more"}
	errUploadLimit = errors.New("there is more in the folder than can be uploaded at once, so nothing was uploaded")
)

// uploads is the queue. The box's mu guards it.
type uploads struct {
	list    []*upload
	running int
}

type upload struct {
	protocol.DriveUpload
	loaded atomic.Int64 // Loaded is only right when it is over
	// Only of one that was begun:
	cancel context.CancelCauseFunc
	over   chan struct{} // closed once its worker has ended
}

func (u *upload) active() bool {
	return u.State == protocol.DownloadQueued || u.State == protocol.DownloadLoading
}

// stop needs the box's mu. If there is a worker, that records it.
func (u *upload) stop(reason error) {
	switch u.State {
	case protocol.DownloadLoading:
		u.cancel(reason)
	case protocol.DownloadQueued:
		u.State, u.Error = protocol.DownloadCanceled, reason.Error()
	}
}

// Upload puts a local file or folder into the queue. folder is the device,
// its share and the folders in it, which were checked.
func (b *Box) Upload(folder []string, local string) (id string, err error) {
	if !filepath.IsAbs(local) {
		return "", fmt.Errorf("%s %w: it is not a full path", local, ErrFile)
	}
	local = filepath.Clean(local)
	// As with Taildrop: what the user chose may be a link.
	fi, err := os.Stat(local)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("%s %w: there is no such file or folder", local, ErrFile)
	case err != nil:
		return "", fmt.Errorf("%s %w: %w", local, ErrFile, err)
	case !fi.IsDir() && !fi.Mode().IsRegular():
		return "", fmt.Errorf("%s %w: it is neither a regular file nor a folder", local, ErrFile)
	}
	name := filepath.Base(local)
	if strings.ContainsRune(name, filepath.Separator) { // the root of a drive
		return "", fmt.Errorf("%s %w: it has no name", local, ErrFile)
	}
	path := append(slices.Clone(folder), name)
	if err := taildrive.CheckPath(path); err != nil {
		return "", fmt.Errorf("%s %w: %w", local, ErrFile, err)
	}
	u := &upload{DriveUpload: protocol.DriveUpload{
		ID: newID(), Path: path, Local: local, Size: fi.Size(), State: protocol.DownloadQueued,
	}}
	if fi.IsDir() {
		u.Size, u.Tree = -1, &protocol.DriveSaved{}
	}
	if err := b.queueUpload(u); err != nil {
		return "", err
	}
	b.cfg.Changed()
	return u.ID, nil
}

func (b *Box) queueUpload(u *upload) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	active := 0
	for _, other := range b.uploads.list {
		if !other.active() {
			continue
		}
		active++
		// Both would find the name free.
		if slices.Equal(other.Path, u.Path) {
			return fmt.Errorf("%w: something is being uploaded with this name already", ErrState)
		}
	}
	if b.closed {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if active >= maxUploads {
		return fmt.Errorf("%w: %d uploads have not ended yet", ErrState, active)
	}
	b.uploads.list = append(b.uploads.list, u)
	b.sendNext()
	return nil
}

// CancelUpload does nothing to one that is over.
func (b *Box) CancelUpload(id string) {
	b.mu.Lock()
	for _, u := range b.uploads.list {
		if u.ID == id {
			u.stop(errByUser)
		}
	}
	b.trimUploads()
	b.mu.Unlock()
	b.cfg.Changed()
}

// cancelUploads stops all of them because of reason, and returns those that
// still have to end.
func (b *Box) cancelUploads(reason error) (running []*upload) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, u := range b.uploads.list {
		if u.State == protocol.DownloadLoading {
			running = append(running, u)
		}
		u.stop(reason)
	}
	b.trimUploads()
	return running
}

// sendNext begins what may run now. It needs mu.
func (b *Box) sendNext() {
	for _, u := range b.uploads.list {
		if b.closed || b.uploads.running >= uploadAtOnce {
			return
		}
		if u.State != protocol.DownloadQueued {
			continue
		}
		ctx, cancel := context.WithCancelCause(b.ctx)
		u.State, u.cancel, u.over = protocol.DownloadLoading, cancel, make(chan struct{})
		b.uploads.running++
		b.background(func() { b.runUpload(ctx, u) })
	}
}

// trimUploads forgets the oldest ones that are over. It needs mu.
func (b *Box) trimUploads() {
	over := 0
	for _, u := range b.uploads.list {
		if !u.active() {
			over++
		}
	}
	b.uploads.list = slices.DeleteFunc(b.uploads.list, func(u *upload) bool {
		if u.active() || over <= maxLoaded {
			return false
		}
		over--
		return true
	})
}

func (b *Box) runUpload(ctx context.Context, u *upload) {
	defer close(u.over)
	var err error
	share := Share(nil)
	if b.cfg.Share == nil {
		err = fmt.Errorf("%w: this layer cannot upload", ErrState)
	} else {
		share, err = b.cfg.Share(ctx)
	}
	if err == nil {
		if u.Tree != nil { // it stays nil, or stays set
			err = b.putTree(ctx, u, share)
		} else {
			err = b.putFile(ctx, u, share, u.Path, u.Local, true)
		}
	}
	if err != nil && ctx.Err() != nil { // what then went wrong says less than why it was stopped
		err = fmt.Errorf("%w%s", context.Cause(ctx), leftOf(err))
	}
	u.cancel(nil)
	b.mu.Lock()
	u.Loaded, u.Speed = u.loaded.Load(), 0
	var problem *taildrive.Problem
	switch {
	case err == nil:
		u.State = protocol.DownloadDone
	case errors.Is(err, errByUser), errors.Is(err, ErrEnded), errors.As(err, new(Canceled)):
		u.State, u.Error = protocol.DownloadCanceled, err.Error()
	case errors.As(err, &problem):
		u.State, u.Problem, u.Reason, u.Error = protocol.DownloadFailed, problem.Code, problem.Text, err.Error()
	default:
		u.State, u.Error = protocol.DownloadFailed, err.Error()
	}
	state, loaded := u.State, u.Loaded
	b.uploads.running--
	b.trimUploads()
	b.sendNext()
	b.mu.Unlock()
	b.cfg.Logf("upload %s: %s, %d bytes", u.ID, state, loaded) // without any names
	b.cfg.Changed()
}

// errLeft is about the part of a file that could not be deleted.
type errLeft struct{ err error }

func (e errLeft) Error() string {
	return "; what was sent of the file could not be deleted on the device: " + e.err.Error()
}

// leftOf keeps what errLeft says when err is replaced.
func leftOf(err error) string {
	var left errLeft
	if errors.As(err, &left) {
		return left.Error()
	}
	return ""
}

// withLeft is err, and that its part could not be deleted.
type withLeft struct {
	err  error
	left errLeft
}

func (w withLeft) Error() string   { return w.err.Error() + w.left.Error() }
func (w withLeft) Unwrap() []error { return []error{w.err, w.left} }

// putFile sends one file to path. Unless check is false, it first makes sure
// that the name is free. If sending fails, the part on the device is deleted.
func (b *Box) putFile(ctx context.Context, u *upload, share Share, path []string, local string, check bool) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s %w: it is not a regular file", local, ErrFile)
	}
	size := fi.Size()
	if check {
		exists, err := share.Exists(ctx, path)
		if err != nil {
			return err
		}
		if exists {
			return errExists
		}
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	in := &sending{r: io.LimitReader(f, size), u: u}
	err = b.meter(&u.loaded, &u.Speed, func() {
		if in.sent.Load() < size { // afterwards the device may store the file for long
			cancel(errSendSilent)
		}
	}, func() error { return share.Put(ctx, path, in, size) })
	if err == nil && in.sent.Load() != size {
		err = fmt.Errorf("%s %w: the file has changed while it was sent", local, ErrFile)
	}
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	if !refusedAtOnce(err) {
		// It was free before, so what is there now is this part.
		derr := deleteLeft(ctx, share, path)
		var p *taildrive.Problem
		if derr != nil && !(errors.As(derr, &p) && p.Code == protocol.DriveNotFound) {
			return withLeft{err, errLeft{derr}}
		}
	}
	return err
}

// deleteLeft deletes the part of a file, also after ctx has ended. The device
// may still write it for a moment, until it sees that the request has ended.
func deleteLeft(ctx context.Context, share Share, path []string) error {
	limit, done := context.WithTimeout(context.WithoutCancel(ctx), leftTimeout)
	defer done()
	for {
		err := share.Delete(limit, path)
		if !errors.Is(err, taildrive.ErrLocked) {
			return err
		}
		select {
		case <-limit.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// refusedAtOnce: the device refused the file, and has made nothing.
func refusedAtOnce(err error) bool {
	var p *taildrive.Problem
	if !errors.As(err, &p) {
		return false
	}
	switch p.Code {
	case protocol.DriveDenied, protocol.DriveNotFound, protocol.DriveExists:
		return true
	}
	return false
}

// sending counts what was read of a file.
type sending struct {
	r    io.Reader
	u    *upload
	sent atomic.Int64
}

func (s *sending) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	s.sent.Add(int64(n))
	s.u.loaded.Add(int64(n))
	return n, err
}

// localTree is what is in a local folder. The first folder is the folder
// itself, and each one comes after its parent.
type localTree struct {
	folders [][]string // the way from the folder itself
	files   []localFile
	size    int64
	skipped int // links, what is not a regular file, and names that cannot be used
	// unlisted folders were made, but what is in them could not be read.
	unlisted int
	over     bool
}

type localFile struct {
	path  []string // as in folders, with the name
	local string
	size  int64
}

// walkLocal lists a local folder. It never follows a link in it: one could
// lead out of the folder, or into itself.
func walkLocal(ctx context.Context, root string) (*localTree, error) {
	t := &localTree{folders: [][]string{{}}}
	for n := 0; n < len(t.folders); n++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		inside := t.folders[n]
		entries, err := os.ReadDir(filepath.Join(append([]string{root}, inside...)...))
		if err != nil {
			if n == 0 {
				return nil, err
			}
			t.unlisted++
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if taildrive.CheckPath([]string{name}) != nil {
				t.skipped++
				continue
			}
			path := append(slices.Clone(inside), name)
			switch {
			case e.IsDir() && len(path) > taildrive.MaxDepth:
				t.over = true
			case e.IsDir():
				t.folders = append(t.folders, path)
			case e.Type().IsRegular():
				info, err := e.Info()
				if err != nil {
					t.skipped++
					continue
				}
				if info.Size() > taildrive.MaxSize-t.size {
					t.over = true
					break
				}
				local := filepath.Join(append([]string{root}, path...)...)
				t.files = append(t.files, localFile{path: path, local: local, size: info.Size()})
				t.size += info.Size()
			default: // a link, a pipe, a device
				t.skipped++
			}
			if len(t.files)+len(t.folders) > taildrive.MaxEntries {
				t.over = true
			}
			if t.over {
				return t, nil
			}
		}
	}
	return t, nil
}

// countUpload changes the numbers. Earlier copies keep theirs.
func (b *Box) countUpload(u *upload, change func(saved *protocol.DriveSaved)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	saved := *u.Tree
	change(&saved)
	u.Tree = &saved
}

// putTree makes the folder and all folders in it, and then sends the files.
func (b *Box) putTree(ctx context.Context, u *upload, share Share) error {
	tree, err := walkLocal(ctx, u.Local)
	if err != nil {
		return err
	}
	if tree.over {
		return errUploadLimit
	}
	b.mu.Lock()
	u.Size = tree.size
	b.mu.Unlock()
	b.countUpload(u, func(s *protocol.DriveSaved) {
		s.AllFiles, s.AllFolders, s.Skipped, s.Unlisted = len(tree.files), len(tree.folders), tree.skipped, tree.unlisted
	})
	b.cfg.Changed()

	exists, err := share.Exists(ctx, u.Path)
	if err != nil {
		return err
	}
	if exists {
		return errExists
	}
	for _, inside := range tree.folders {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := share.Mkdir(ctx, append(slices.Clone(u.Path), inside...)); err != nil {
			return err
		}
		b.countUpload(u, func(s *protocol.DriveSaved) { s.Folders++ })
	}
	b.cfg.Changed()

	var first error // of a file
	failed, shown := 0, time.Now()
	for _, f := range tree.files {
		before := u.loaded.Load()
		err := ctx.Err()
		if err == nil {
			// The folder is new, so its names are free.
			err = b.putFile(ctx, u, share, append(slices.Clone(u.Path), f.path...), f.local, false)
		}
		if err != nil {
			u.loaded.Store(before) // only what was sent whole counts
		}
		switch {
		case err == nil:
			b.countUpload(u, func(s *protocol.DriveSaved) { s.Files++ })
		case ctx.Err() != nil:
			return err
		case errors.Is(err, ErrFile), errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission), onlyThisFile(err):
			failed++
			if first == nil {
				first = err
			}
			b.countUpload(u, func(s *protocol.DriveSaved) { s.Failed++ })
		default:
			return err
		}
		if now := time.Now(); now.Sub(shown) >= time.Second {
			shown = now
			b.cfg.Changed()
		}
	}
	if first != nil {
		return fmt.Errorf("%d files could not be uploaded, the first one because: %w", failed, first)
	}
	return nil
}

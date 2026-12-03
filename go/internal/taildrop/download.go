package taildrop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// Files of other devices' shares, downloaded with Taildrive. They get their
// names, their mark and their place like received files. Only what must be
// deleted after a crash is on the disk. Nothing is continued: the file may be
// another one by then, and only the other device could tell.

const (
	loadAtOnce   = 3 // until the user chooses, and the most is maxAtOnce; both as on Android
	maxAtOnce    = 4
	maxDownloads = 500
	maxLoaded    = 50 // entries that are over and stay in the list
)

// loadSilence is how long nothing may come.
var loadSilence = 30 * time.Second

// ErrFolder is wrapped by errors about a folder that files cannot go to.
var ErrFolder = errors.New("files cannot be saved there")

// ErrSetting is wrapped by errors about a value that cannot be chosen.
var ErrSetting = errors.New("this cannot be chosen")

// atOnce is how many downloads may run. A whole folder is one.
func (s *state) atOnce() int {
	if s.AtOnce < 1 || s.AtOnce > maxAtOnce {
		return loadAtOnce
	}
	return s.AtOnce
}

// CheckFolder makes sure that downloads can be saved there. It returns the
// folder as it will be used. An empty one is not checked.
func CheckFolder(folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	folder = filepath.Clean(folder)
	if err := writable(folder); err != nil {
		return "", fmt.Errorf("%w: %w", ErrFolder, err)
	}
	return folder, nil
}

// SetDownloads remembers the folder for downloads and how many may run, as
// far as they are not nil or 0. Downloads that run go on if there are too
// many now.
func (b *Box) SetDownloads(folder *string, atOnce int) error {
	if atOnce < 0 || atOnce > maxAtOnce {
		return fmt.Errorf("%w: %d downloads at once; it can be 1 to %d", ErrSetting, atOnce, maxAtOnce)
	}
	if folder != nil {
		checked, err := CheckFolder(*folder)
		if err != nil {
			return err
		}
		folder = &checked
	}
	err := b.change(func(s *state) {
		if folder != nil {
			s.Downloads = *folder
		}
		if atOnce != 0 {
			s.AtOnce = atOnce
		}
	})
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.loadNext()
	b.mu.Unlock()
	b.cfg.Changed()
	return nil
}

// downloads is the queue. The box's mu guards it, except partsMu.
type downloads struct {
	list    []*download
	running int
	partsMu sync.Mutex // one change of downloads.json at a time
}

type download struct {
	protocol.DriveDownload
	loaded atomic.Int64 // Loaded is only right when it is over
	// Only of one that was begun:
	cancel context.CancelCauseFunc
	over   chan struct{} // closed once its worker has ended

	agreed protocol.DriveTree // with Tree, see downloadtree.go
}

func (d *download) active() bool {
	return d.State == protocol.DownloadQueued || d.State == protocol.DownloadLoading
}

// stop needs the box's mu. If there is a worker, that records it.
func (d *download) stop(reason error) {
	switch d.State {
	case protocol.DownloadLoading:
		d.cancel(reason)
	case protocol.DownloadQueued:
		d.State, d.Error = protocol.DownloadCanceled, reason.Error()
	}
}

// Drive is a copy.
func (b *Box) Drive() *protocol.Drive {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := &protocol.Drive{Folder: b.st.Downloads, AtOnce: b.st.atOnce()}
	for _, d := range b.downloads.list {
		one := d.DriveDownload
		if d.State == protocol.DownloadLoading {
			one.Loaded = d.loaded.Load()
		}
		v.Downloads = append(v.Downloads, one)
	}
	for _, u := range b.uploads.list {
		one := u.DriveUpload
		if u.State == protocol.DownloadLoading {
			one.Loaded = u.loaded.Load()
		}
		v.Uploads = append(v.Uploads, one)
	}
	return v
}

// Download puts a file into the queue. An empty folder is the one for
// received files when the download begins. It takes the place of earlier
// downloads of this file that did not work.
func (b *Box) Download(path []string, folder string) (id string, err error) {
	return b.addDownload(&download{DriveDownload: protocol.DriveDownload{Path: slices.Clone(path)}}, folder)
}

func (b *Box) addDownload(d *download, folder string) (id string, err error) {
	if folder, err = CheckFolder(folder); err != nil {
		return "", err
	}
	d.ID, d.Folder, d.Size, d.State = newID(), folder, -1, protocol.DownloadQueued
	if err := b.queueDownload(d); err != nil {
		return "", err
	}
	b.cfg.Changed()
	return d.ID, nil
}

func (b *Box) queueDownload(d *download) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	all := &b.downloads
	active := 0
	for _, other := range all.list {
		if other.active() {
			active++
		}
	}
	if b.closed {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if active >= maxDownloads {
		return fmt.Errorf("%w: %d files are being downloaded already", ErrState, active)
	}
	all.list = slices.DeleteFunc(all.list, func(old *download) bool {
		return !old.active() && old.State != protocol.DownloadDone && slices.Equal(old.Path, d.Path)
	})
	all.list = append(all.list, d)
	b.loadNext()
	return nil
}

// CancelDownload does nothing to one that is over.
func (b *Box) CancelDownload(id string) {
	b.mu.Lock()
	for _, d := range b.downloads.list {
		if d.ID == id {
			d.stop(errByUser)
		}
	}
	b.trimDownloads()
	b.mu.Unlock()
	b.cfg.Changed()
}

// cancelDownloads stops all of them because of reason, and returns those that
// still have to end.
func (b *Box) cancelDownloads(reason error) (running []*download) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, d := range b.downloads.list {
		if d.State == protocol.DownloadLoading {
			running = append(running, d)
		}
		d.stop(reason)
	}
	b.trimDownloads()
	return running
}

// loadNext begins what may run now. It needs mu.
func (b *Box) loadNext() {
	for _, d := range b.downloads.list {
		if b.closed || b.downloads.running >= b.st.atOnce() {
			return
		}
		if d.State != protocol.DownloadQueued {
			continue
		}
		ctx, cancel := context.WithCancelCause(b.ctx)
		d.State, d.cancel, d.over = protocol.DownloadLoading, cancel, make(chan struct{})
		b.downloads.running++
		b.background(func() { b.runDownload(ctx, d) })
	}
}

func (b *Box) runDownload(ctx context.Context, d *download) {
	defer close(d.over)
	load := b.load
	if d.Tree != nil { // it stays nil, or stays set
		load = b.loadTree
	}
	saved, note, err := load(ctx, d)
	if err != nil && ctx.Err() != nil { // what then went wrong says less than why it was stopped
		err = context.Cause(ctx)
	}
	d.cancel(nil)
	b.mu.Lock()
	d.Loaded, d.Speed = d.loaded.Load(), 0
	d.Saved, d.Note = saved, note // of a folder also after an error
	switch {
	case err == nil:
		d.State = protocol.DownloadDone
		if d.Tree == nil {
			d.Size = d.Loaded
		}
	case errors.Is(err, errByUser), errors.Is(err, ErrEnded), errors.As(err, new(Canceled)):
		d.State, d.Error = protocol.DownloadCanceled, err.Error()
	default:
		d.State, d.Error = protocol.DownloadFailed, err.Error()
		var problem *taildrive.Problem
		if errors.As(err, &problem) {
			d.Problem = problem.Code
		}
	}
	state, loaded := d.State, d.Loaded
	b.downloads.running--
	b.trimDownloads()
	b.loadNext()
	b.mu.Unlock()
	b.cfg.Logf("download %s: %s, %d bytes", d.ID, state, loaded) // without any names
	b.cfg.Changed()
}

// trimDownloads forgets the oldest ones that are over. It needs mu.
func (b *Box) trimDownloads() {
	over := 0
	for _, d := range b.downloads.list {
		if !d.active() {
			over++
		}
	}
	b.downloads.list = slices.DeleteFunc(b.downloads.list, func(d *download) bool {
		if d.active() || over <= maxLoaded {
			return false
		}
		over--
		return true
	})
}

// load downloads one file and gives it its name in the folder.
func (b *Box) load(ctx context.Context, d *download) (saved, note string, err error) {
	body, size, err := b.cfg.Open(ctx, d.Path)
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	folder, err := b.destination(d, size)
	if err != nil {
		return "", "", err
	}
	return b.saveBody(ctx, d, body, size, folder, d.Path[len(d.Path)-1])
}

// destination also records the size of the download, -1 if it is not known.
func (b *Box) destination(d *download, size int64) (string, error) {
	b.mu.Lock()
	d.Size = size
	folder, own, broken := d.Folder, false, error(nil)
	if folder == "" {
		folder, own, broken = b.st.folder(), b.st.Folder == "", b.broken
	}
	b.mu.Unlock()
	if broken != nil {
		return "", broken
	}
	return folder, needFolder(folder, own)
}

// saveBody writes the body of size bytes, or -1 if that is not known, into a part
// in the folder, and then gives it its own name. remote is its name on the
// other device.
func (b *Box) saveBody(ctx context.Context, d *download, body io.Reader, size int64, folder, remote string) (saved, note string, err error) {
	temp := filepath.Join(folder, ".tailsocks-"+d.ID+".part")
	if err := b.changeParts(func(parts []string) []string { return append(parts, temp) }); err != nil {
		return "", "", err
	}
	left := false // temp is there
	defer func() {
		if left {
			err := os.Remove(temp)
			left = err != nil && !errors.Is(err, fs.ErrNotExist)
		}
		if !left { // otherwise the next layer deletes it
			b.forgetPart(temp)
		}
	}()
	out, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return "", "", err
	}
	left = true
	before := d.loaded.Load()
	err = b.copyBody(d, out, body)
	if got := d.loaded.Load() - before; err == nil && size >= 0 && got > size {
		err = errChanged
	} else if err == nil && size >= 0 && got < size {
		err = &taildrive.Problem{Code: protocol.DriveBroken, Text: "the connection ended too early"}
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil { // Windows deletes only closed files
		err = cerr
	}
	if err == nil {
		err = ctx.Err() // it was stopped at the very end
	}
	if err != nil {
		return "", "", err
	}
	if err := mark(temp); err != nil {
		note = "the file is not marked as one from another computer: " + err.Error()
	}
	name := foreign(remote)
	for n := 0; ; n++ {
		final := filepath.Join(folder, numbered(name, n))
		if _, err := os.Lstat(final); err == nil {
			continue
		}
		if err := publish(ctx, temp, final); err == nil {
			left = false
			return final, note, nil
		} else if !errors.Is(err, fs.ErrExist) {
			return "", "", err
		}
	}
}

// copyBody also keeps the speed, as long as it runs.
func (b *Box) copyBody(d *download, out io.Writer, body io.Reader) error {
	return b.meter(&d.loaded, &d.Speed, nil, func() error {
		_, err := io.Copy(out, loading{body, d})
		return err
	})
}

// meter keeps the speed of what loaded counts while run runs. speed is
// guarded by the box's mu. If silent is not nil, it is called each second
// once nothing has moved for loadSilence.
func (b *Box) meter(loaded *atomic.Int64, pace *int64, silent func(), run func() error) error {
	stop, stopped, start := make(chan struct{}), make(chan struct{}), loaded.Load()
	defer func() {
		close(stop)
		<-stopped
	}()
	go func() {
		defer close(stopped)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last, before, moved := start, time.Now(), time.Now()
		for {
			select {
			case <-stop:
				return
			case now := <-tick.C:
				got := loaded.Load()
				b.mu.Lock()
				old := *pace
				*pace = speed(old, got-last, now.Sub(before))
				if got == last && *pace < 1024 {
					*pace = 0
				}
				changed := got != last || *pace != old
				b.mu.Unlock()
				if got != last {
					moved = now
				} else if silent != nil && now.Sub(moved) >= loadSilence {
					silent()
				}
				last, before = got, now
				if changed {
					b.cfg.Changed()
				}
			}
		}
	}()
	return run()
}

var errLoadSilent = &taildrive.Problem{Code: protocol.DriveTimeout, Text: "the device does not send anything any more"}

// loading stops the download if nothing comes. Only the time of a read counts
// for that, and not the time of a slow disk.
type loading struct {
	body io.Reader
	d    *download
}

func (l loading) Read(p []byte) (int, error) {
	silence := time.AfterFunc(loadSilence, func() { l.d.cancel(errLoadSilent) })
	n, err := l.body.Read(p)
	silence.Stop()
	l.d.loaded.Add(int64(n))
	return n, err
}

// The parts of files are in the user's folders. After a crash nobody else
// deletes them, so they are written into a list before they are made.

func (b *Box) partsFile() string { return filepath.Join(b.cfg.Dir, "downloads.json") }

func (b *Box) changeParts(change func(parts []string) []string) error {
	b.downloads.partsMu.Lock()
	defer b.downloads.partsMu.Unlock()
	if b.isSealed() {
		return errSealed
	}
	var parts []string
	data, err := os.ReadFile(b.partsFile())
	switch {
	case err == nil:
		err = json.Unmarshal(data, &parts)
	case errors.Is(err, fs.ErrNotExist):
		err = nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", b.partsFile(), err)
	}
	before := len(parts)
	parts = change(parts)
	if len(parts) == 0 {
		if before == 0 {
			return nil
		}
		return os.Remove(b.partsFile())
	}
	if data, err = json.Marshal(parts); err != nil {
		return err
	}
	return account.WriteFile(b.partsFile(), data)
}

func (b *Box) forgetPart(path string) {
	err := b.changeParts(func(parts []string) []string {
		return slices.DeleteFunc(parts, func(part string) bool { return part == path })
	})
	// After Close the next Open forgets it.
	if err != nil && !errors.Is(err, errSealed) {
		b.cfg.Logf("%v", err)
	}
}

// deleteParts deletes what a layer that has crashed left. If a folder is
// missing, for example with its drive, the next start tries it again.
func (b *Box) deleteParts() {
	err := b.changeParts(func(parts []string) []string {
		return slices.DeleteFunc(parts, func(part string) bool {
			name := filepath.Base(part)
			if !filepath.IsAbs(part) || !strings.HasPrefix(name, ".tailsocks-") || !strings.HasSuffix(name, ".part") {
				return true // it is not one of ours, so it must stay
			}
			if isFolder(filepath.Dir(part)) != nil {
				return false
			}
			err := os.Remove(part)
			return err == nil || errors.Is(err, fs.ErrNotExist)
		})
	})
	if err != nil {
		b.cfg.Logf("%v", err)
	}
}

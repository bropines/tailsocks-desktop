package taildrop

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

const (
	// tailscaled's names for files that are not complete, or already deleted.
	partialSuffix = ".partial"
	deletedSuffix = ".deleted"

	firstRetry   = 5 * time.Second
	maxRetry     = 5 * time.Minute
	stalledAfter = 5 * time.Second // tailscaled reports once a second
	lostAfter    = 2 * time.Minute // it reports nothing when a transfer fails
)

// move is a file on its way from the private folder to the user's one. Each
// step is recorded before it is done, so that after a crash the file is there
// exactly once:
//
//  1. Final is empty: Source is being copied to Temp.
//  2. Temp is complete and gets the name Final. After a crash only looking
//     tells whether it has got it.
//  3. Saved: it has got it, and only Source is left to delete.
type move struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Temp   string `json:"temp"`
	Final  string `json:"final,omitempty"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Saved  bool   `json:"saved,omitempty"`
	From   string `json:"from,omitempty"`
	Note   string `json:"note,omitempty"`
}

// Kick looks for received files. It may be called often. After an error it
// waits for the next attempt: a large file must not be copied again and again
// to a full disk.
func (b *Box) Kick() { b.kick(false) }

// Save is Kick without waiting.
func (b *Box) Save() { b.kick(true) }

func (b *Box) kick(now bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now && time.Now().Before(b.retryAt) {
		return
	}
	b.kicked = true
	if !b.collecting {
		b.collecting = b.background(b.collectLoop)
	}
}

func (b *Box) collectLoop() {
	for {
		b.mu.Lock()
		if !b.kicked || b.closed {
			b.collecting = false
			b.mu.Unlock()
			return
		}
		b.kicked = false
		b.mu.Unlock()

		err := b.collect()
		if b.ctx.Err() != nil {
			continue // closed
		}
		files, lerr := b.staged()
		if err == nil {
			err = lerr
		}

		b.mu.Lock()
		problem, waiting := fmt.Sprint(b.problem), b.waiting
		b.problem, b.waiting = err, len(files)
		if err == nil {
			b.failures, b.retryAt = 0, time.Time{}
		} else {
			delay := min(firstRetry<<min(b.failures, 10), maxRetry)
			b.failures++
			b.retryAt = time.Now().Add(delay)
			if b.retry != nil {
				b.retry.Stop()
			}
			if !b.closed {
				b.retry = time.AfterFunc(delay, b.Save)
			}
		}
		changed := problem != fmt.Sprint(b.problem) || waiting != b.waiting
		b.mu.Unlock()
		if changed {
			if err != nil {
				b.cfg.Logf("%d received files wait: %v", len(files), err)
			}
			b.cfg.Changed()
		}
	}
}

// Rescue saves what still waits, before the account's folder is deleted. The
// account must be stopped.
func (b *Box) Rescue() error {
	files, err := b.staged()
	if err == nil && len(files) > 0 {
		if err = b.collect(); err == nil {
			files, err = b.staged()
		}
		if err == nil && len(files) > 0 {
			err = fmt.Errorf("there are still %d", len(files))
		}
	}
	if err != nil {
		return fmt.Errorf("received files are not in your folder yet and would be lost: %w", err)
	}
	return nil
}

// staged lists the complete files in the private folder.
func (b *Box) staged() (files []string, err error) {
	dirs := []string{Incoming(b.cfg.Dir)}
	// A daemon that was started without TS_TAILDROP_DIR has a folder for each
	// user that was logged in.
	users := filepath.Join(b.cfg.Dir, "state", "files")
	entries, err := os.ReadDir(users)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(users, e.Name()))
		}
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if e.Type().IsRegular() && !strings.HasSuffix(name, partialSuffix) && !strings.HasSuffix(name, deletedSuffix) {
				files = append(files, filepath.Join(dir, name))
			}
		}
	}
	return files, nil
}

// collect finishes what was begun, and saves what waits. One bad file does
// not hold up the others. It returns the first error.
func (b *Box) collect() error {
	b.moving.Lock()
	defer b.moving.Unlock()
	b.mu.Lock()
	moves, broken := slices.Clone(b.st.Moves), b.broken
	folder, own := b.st.folder(), b.st.Folder == ""
	b.mu.Unlock()
	if broken != nil {
		return broken
	}
	var first error
	failed := func(source string, err error) {
		if first == nil {
			first = fmt.Errorf("%s: %w", filepath.Base(source), err)
		}
	}
	begun := map[string]bool{}
	for _, m := range moves {
		if err := b.finish(m, folder); err != nil {
			begun[m.Source] = true
			failed(m.Source, err)
		}
	}
	files, err := b.staged()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return first
	}
	if err := needFolder(folder, own); err != nil {
		return err
	}
	for _, source := range files {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		if begun[source] {
			continue
		}
		if err := b.save(source, folder); err != nil {
			failed(source, err)
		}
	}
	return first
}

func needFolder(folder string, own bool) error {
	if folder == "" {
		return errNoFolder
	}
	if own {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	return isFolder(folder)
}

// setMove records a move, or forgets it if m is nil.
func (b *Box) setMove(id string, m *move) error {
	return b.change(func(s *state) {
		if m != nil {
			m.From = b.from(*m)
		}
		s.setMove(id, m)
	})
}

func (s *state) setMove(id string, m *move) {
	n := slices.IndexFunc(s.Moves, func(m move) bool { return m.ID == id })
	switch {
	case m == nil && n >= 0:
		s.Moves = slices.Delete(s.Moves, n, n+1)
	case m != nil && n >= 0:
		s.Moves[n] = *m
	case m != nil:
		s.Moves = append(s.Moves, *m)
	}
}

// save moves one file into the folder.
func (b *Box) save(source, folder string) (err error) {
	name := filepath.Base(source)
	m := move{ID: newID(), Source: source}
	m.From = b.moves(source, m.ID)
	m.Temp = filepath.Join(folder, ".tailsocks-"+m.ID+".part")
	if runtime.GOOS == "windows" {
		name = portable(name)
	}
	published := false
	defer func() {
		if !published {
			err = errors.Join(err, b.undo(m))
		}
	}()
	if err := b.setMove(m.ID, &m); err != nil {
		return err
	}
	if m.Size, m.SHA256, err = copyFile(b.ctx, source, m.Temp); err != nil {
		return err
	}
	if err := mark(m.Temp); err != nil {
		m.Note = "the file is not marked as one from another computer: " + err.Error()
		b.cfg.Logf("received file %s: %s", m.ID, m.Note)
	}
	for n := 0; !published; n++ {
		m.Final = filepath.Join(folder, numbered(name, n))
		if _, err := os.Lstat(m.Final); err == nil {
			continue
		}
		if err := b.setMove(m.ID, &m); err != nil {
			return err
		}
		err := publish(b.ctx, m.Temp, m.Final)
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		published = err == nil
	}
	return b.saved(m)
}

// undo forgets a move whose file has no final name.
func (b *Box) undo(m move) error {
	if err := os.Remove(m.Temp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // the next collect tries it again
	}
	return b.setMove(m.ID, nil)
}

// copyFile copies a file to the new file temp, and waits until it is on the
// disk.
func copyFile(ctx context.Context, source, temp string) (size int64, sum string, err error) {
	in, err := os.Open(source)
	if err != nil {
		return 0, "", err
	}
	defer in.Close()
	out, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(out, h), reader{ctx, in})
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return size, hex.EncodeToString(h.Sum(nil)), err
}

// reader stops when ctx is done.
type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// Two accounts may save into one folder.
var publishing sync.Mutex

// publish gives a file its final name, if ctx is not done. It never replaces
// another file.
func publish(ctx context.Context, temp, final string) error {
	publishing.Lock()
	defer publishing.Unlock()
	if err := ctx.Err(); err != nil { // another one may have taken long
		return err
	}
	err := renameNew(temp, final)
	if !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	// Some file systems cannot do that in one step. Then another program has
	// only the moment between these two steps to make such a file.
	if _, err := os.Lstat(final); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(temp, final)
}

// saved records that the file has its final name, and deletes its source.
func (b *Box) saved(m move) error {
	// The source is the only other copy, so first the name must be on the
	// disk. On Windows renameNew has done that, and a folder cannot be synced.
	if d, err := os.Open(filepath.Dir(m.Final)); err == nil {
		d.Sync()
		d.Close()
	}
	m.Saved = true
	name := filepath.Base(m.Source)
	err := b.change(func(s *state) {
		m.From = b.from(m)
		s.setMove(m.ID, &m)
		s.addReceived(protocol.ReceivedFile{
			ID: m.ID, Name: name, Path: m.Final, From: m.From, Size: m.Size, At: time.Now().Unix(), Note: m.Note,
		})
	})
	if err != nil {
		return err
	}
	b.cfg.Logf("received file %s is saved, %d bytes", m.ID, m.Size)
	b.cfg.Changed()
	if err := b.removeSource(m.Source); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return b.setMove(m.ID, nil)
}

func (s *state) addReceived(f protocol.ReceivedFile) {
	s.Received = slices.DeleteFunc(s.Received, func(o protocol.ReceivedFile) bool { return o.ID == f.ID })
	s.Past = slices.DeleteFunc(s.Past, func(o protocol.TaildropEntry) bool { return o.ID == f.ID })
	s.Received = slices.Insert(s.Received, 0, f)
	shown := min(len(s.Received), maxReceived)
	var old []protocol.TaildropEntry
	for _, f := range s.Received[shown:] {
		old = append(old, receivedEntry(f))
	}
	s.Received = s.Received[:shown]
	s.keep(old...)
}

// finish ends a move after a crash or an error. folder is the one that the
// user wants now.
func (b *Box) finish(m move, folder string) error {
	if m.Saved {
		// Source may be a new file with the same name.
		same, err := isFile(b.ctx, m.Source, m)
		if err == nil && same {
			err = b.removeSource(m.Source)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return b.setMove(m.ID, nil)
	}
	dir := filepath.Dir(m.Temp)
	if err := isFolder(dir); err != nil {
		if dir == folder && m.Final != "" {
			return err // only the folder can tell whether the file is there
		}
		// The user has chosen another folder: rather twice than not at all.
		return b.setMove(m.ID, nil)
	}
	if m.Final != "" {
		if _, err := os.Lstat(m.Temp); errors.Is(err, fs.ErrNotExist) {
			same, err := isFile(b.ctx, m.Final, m)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if same {
				return b.saved(m)
			}
		}
	}
	err := b.undo(m)
	if err != nil && dir != folder {
		b.cfg.Logf("%s could not be deleted: %v", m.Temp, err)
		err = b.setMove(m.ID, nil)
	}
	return err
}

// isFile reports whether the file at path is the one that was moved.
func isFile(ctx context.Context, path string, m move) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != m.Size {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, reader{ctx, f})
	return err == nil && hex.EncodeToString(h.Sum(nil)) == m.SHA256, err
}

// incoming is a file that tailscaled is receiving.
type incoming struct {
	protocol.IncomingFile
	last time.Time
}

// Notify takes tailscaled's list of the files that it is receiving. Each one
// is in it about once a second while data comes, and once more when it is
// done. A transfer that fails is only missing in the next list, if there is
// one.
func (b *Box) Notify(files []ipn.PartialFile) {
	now := time.Now()
	names := map[string]string{}
	for _, f := range files {
		if id := senderID(f); id != "" && names[id] == "" {
			names[id] = b.nodeName(id)
		}
	}
	b.mu.Lock()
	seen, found := map[string]bool{}, false
	for _, f := range files {
		key := fmt.Sprintf("%s\x00%s\x00%d", f.Name, f.PartialPath, f.Started.UnixNano())
		seen[key] = true
		node := senderID(f)
		if f.Done {
			if b.incoming[key] != nil {
				b.senders.went[key] = true
			}
			if b.tell(f, key, node, names[node]) {
				found = true
			}
			delete(b.incoming, key)
			continue
		}
		in := b.incoming[key]
		if in == nil {
			in = &incoming{last: now}
			in.Name, in.From, in.Received = f.Name, names[node], f.Received
			b.incoming[key] = in
		} else if f.Received != in.Received {
			in.Speed = speed(in.Speed, f.Received-in.Received, now.Sub(in.last))
			in.Received, in.last, in.Stalled = f.Received, now, false
		}
		in.Size = f.DeclaredSize
	}
	var lost []*incoming
	for key, in := range b.incoming {
		if !seen[key] {
			lost = append(lost, in)
			delete(b.incoming, key)
		}
	}
	if len(b.incoming) > 0 && !b.watching {
		b.watching = b.background(b.watch)
	}
	b.mu.Unlock()
	if found {
		b.updateSenders()
	}
	b.lost(lost)
}

// senderID is the sender's node ID: the partial file is called
// NAME.ID.partial.
func senderID(f ipn.PartialFile) string {
	id, ok := strings.CutPrefix(filepath.Base(f.PartialPath), f.Name+".")
	if ok {
		id, ok = strings.CutSuffix(id, partialSuffix)
	}
	if !ok {
		return ""
	}
	return id
}

func (b *Box) nodeName(node string) string {
	if node == "" {
		return ""
	}
	return cmp.Or(b.cfg.NodeName(node), node)
}

// watch finds the transfers that no longer go on. It runs while there are any.
func (b *Box) watch() {
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-time.After(time.Second):
		}
		var lost []*incoming
		changed := false
		b.mu.Lock()
		for key, in := range b.incoming {
			quiet := time.Since(in.last)
			if quiet > lostAfter {
				lost = append(lost, in)
				delete(b.incoming, key)
			} else if stalled := quiet > stalledAfter; stalled != in.Stalled {
				in.Stalled, in.Speed, changed = stalled, 0, true
			}
		}
		b.watching = len(b.incoming) > 0
		watching := b.watching
		b.mu.Unlock()
		b.lost(lost)
		if changed {
			b.cfg.Changed()
		}
		if !watching {
			return
		}
	}
}

// Stopped says that tailscaled has ended, and its transfers with it.
func (b *Box) Stopped() {
	var lost []*incoming
	b.mu.Lock()
	for _, in := range b.incoming {
		lost = append(lost, in)
	}
	clear(b.incoming)
	b.mu.Unlock()
	b.lost(lost)
	b.Kick()
}

func (b *Box) lost(files []*incoming) {
	if len(files) == 0 {
		return
	}
	err := b.change(func(s *state) {
		for _, f := range files {
			s.addReceived(protocol.ReceivedFile{
				ID: newID(), Name: f.Name, From: f.From, Size: max(f.Size, 0), At: time.Now().Unix(),
				Error: fmt.Sprintf("the transfer stopped after %d bytes", f.Received), Reason: protocol.ReasonIncomplete,
			})
		}
	})
	if err != nil {
		b.cfg.Logf("%v", err)
	}
	b.cfg.Changed()
}

// speed follows the last seconds without jumping.
func speed(old, bytes int64, d time.Duration) int64 {
	if d <= 0 || bytes < 0 {
		return old
	}
	now := int64(float64(bytes) / d.Seconds())
	if old == 0 {
		return now
	}
	return (old + now) / 2
}

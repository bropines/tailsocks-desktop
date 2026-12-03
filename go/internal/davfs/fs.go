package davfs

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// How long an answer about a path or a folder is used again. Explorer asks
// for the same ones many times in a row.
const cacheFor = 2 * time.Second

// How long what [Client.CanWrite] said about a share is used again. A 403 of
// a change makes the share read-only at once.
const rightsFor = time.Minute

// TaildriveDepth is how many parts the path of a share has in Taildrive: the
// tailnet, the device and the share. What is above them is made by
// tailscaled and can never be changed.
const TaildriveDepth = 3

// FS is a file system over a [Client]. A file that is written is kept in a
// temporary file and sent whole when it is flushed or closed: WebDAV can only
// replace a whole file.
//
// Whether a share may be changed is known before anything is changed (see
// [FS.ReadOnly]), so that a read-only share refuses a change where the system
// passes the error on to the program: when a file is opened for writing, made,
// emptied or checked before it is deleted. WinFsp sends the last data of a
// file and deletes it only after the program's CloseHandle has returned,
// where an error reaches nobody; such errors go to [FS.Failed].
type FS struct {
	c   *Client
	tmp string // a folder of this user for the files that are written
	now func() time.Time

	// ShareDepth is the number of parts of a share's path, [TaildriveDepth]
	// by default. Set it before use.
	ShareDepth int
	// Failed, if set, is told of every change that the server refused or that
	// did not reach it, with the reason. Set it before use.
	Failed func(op, path string, err error)

	mu      sync.Mutex
	handles map[uint64]*handle
	next    uint64
	attrs   map[string]cached
	lists   map[string]listed
	rights  map[string]right
}

type cached struct {
	entry Entry
	err   error
	until time.Time
}

type listed struct {
	entries []Entry
	until   time.Time
}

type right struct {
	readOnly bool
	until    time.Time
}

type handle struct {
	mu    sync.Mutex
	path  string // under FS.mu, as Rename changes it
	file  *os.File
	dirty bool
	// unsent is dirty, also while it is being sent. It is read without mu,
	// which a long PUT holds.
	unsent atomic.Bool
}

// New makes a file system. tmp is a folder that only this user can read.
func New(c *Client, tmp string) *FS {
	return &FS{
		c: c, tmp: tmp, now: time.Now, ShareDepth: TaildriveDepth,
		handles: map[uint64]*handle{}, attrs: map[string]cached{}, lists: map[string]listed{},
		rights: map[string]right{},
	}
}

// forget drops what is known about these paths, their folders and, for a
// folder, everything in it.
func (fs *FS) forget(paths ...string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, p := range paths {
		p = Clean(p)
		parent := Clean(path.Dir("/" + p))
		delete(fs.lists, parent)
		for k := range fs.attrs {
			if k == p || strings.HasPrefix(k, p+"/") {
				delete(fs.attrs, k)
			}
		}
		for k := range fs.lists {
			if k == p || strings.HasPrefix(k, p+"/") {
				delete(fs.lists, k)
			}
		}
	}
}

// shareOf is the path of the share that p is in, and false for a path above
// the shares.
func (fs *FS) shareOf(p string) (string, bool) {
	p = Clean(p)
	var parts []string
	if p != "" {
		parts = strings.Split(p[1:], "/")
	}
	if len(parts) < fs.ShareDepth {
		return "", false
	}
	return Clean(strings.Join(parts[:fs.ShareDepth], "/")), true
}

// ReadOnly says whether p may not be changed: it is above the shares, or its
// share is read-only for this device, or the proxy is. It asks the server
// once a minute per share, without changing anything. If that is not known,
// for example as the device does not answer, it is false: the server decides,
// and its error is returned or goes to [FS.Failed].
func (fs *FS) ReadOnly(p string) bool {
	share, in := fs.shareOf(p)
	if !in {
		return true
	}
	now := fs.now()
	fs.mu.Lock()
	r, ok := fs.rights[share]
	fs.mu.Unlock()
	if ok && now.Before(r.until) {
		return r.readOnly
	}
	can, err := fs.c.CanWrite(share)
	r = right{readOnly: err == nil && !can, until: now.Add(rightsFor)}
	if err != nil {
		r.until = now.Add(cacheFor) // asked again soon
	}
	fs.mu.Lock()
	fs.rights[share] = r
	fs.mu.Unlock()
	return r.readOnly
}

// failed tells of a change that did not work, and returns its error. A 403
// makes the share read-only, also if the probe said otherwise.
func (fs *FS) failed(op, p string, err error) error {
	if err == nil {
		return nil
	}
	var status *StatusError
	if errors.As(err, &status) && status.Code == http.StatusForbidden {
		if share, in := fs.shareOf(p); in {
			fs.mu.Lock()
			fs.rights[share] = right{readOnly: true, until: fs.now().Add(rightsFor)}
			fs.mu.Unlock()
			fs.forget(share)
		}
	}
	if fs.Failed != nil {
		fs.Failed(op, p, err)
	}
	return err
}

// writable returns EACCES for a path that may not be changed.
func (fs *FS) writable(paths ...string) error {
	for _, p := range paths {
		if fs.ReadOnly(p) {
			return EACCES
		}
	}
	return nil
}

// parent is the folder of p. Making, deleting and moving p change that
// folder, so its share decides: a share itself is never made or deleted here.
func parent(p string) string { return Clean(path.Dir("/" + Clean(p))) }

// written is what the temporary file of an open file at p says, if one has it.
func (fs *FS) written(p string) (os.FileInfo, bool) {
	fs.mu.Lock()
	var open []*handle
	for _, h := range fs.handles {
		if h.path == p {
			open = append(open, h)
		}
	}
	fs.mu.Unlock()
	for _, h := range open {
		h.mu.Lock()
		var info os.FileInfo
		err := os.ErrNotExist
		if h.file != nil {
			info, err = h.file.Stat()
		}
		h.mu.Unlock()
		if err == nil {
			return info, true
		}
	}
	return nil, false
}

// Getattr says what is at p.
func (fs *FS) Getattr(p string) (Entry, error) {
	p = Clean(p)
	if p == "" {
		return Entry{Name: "/", Dir: true, ReadOnly: fs.ReadOnly(p)}, nil
	}
	if info, ok := fs.written(p); ok {
		return Entry{Name: path.Base(p), Size: info.Size(), Modified: info.ModTime()}, nil
	}
	now := fs.now()
	fs.mu.Lock()
	c, ok := fs.attrs[p]
	fs.mu.Unlock()
	if !ok || !now.Before(c.until) {
		e, err := fs.c.Stat(p)
		if err != nil && ErrnoOf(err) != ENOENT {
			return Entry{}, err // not kept: it may work next time
		}
		c = cached{entry: e, err: err, until: now.Add(cacheFor)}
		fs.mu.Lock()
		fs.attrs[p] = c
		fs.mu.Unlock()
	}
	if c.err != nil {
		return Entry{}, c.err
	}
	e := c.entry
	e.ReadOnly = fs.ReadOnly(p)
	return e, nil
}

// Readdir lists a folder.
func (fs *FS) Readdir(p string) ([]Entry, error) {
	p = Clean(p)
	now := fs.now()
	fs.mu.Lock()
	l, ok := fs.lists[p]
	fs.mu.Unlock()
	if !ok || !now.Before(l.until) {
		entries, err := fs.c.List(p)
		if err != nil {
			return nil, err
		}
		l = listed{entries: entries, until: now.Add(cacheFor)}
		fs.mu.Lock()
		fs.lists[p] = l
		for _, e := range entries {
			fs.attrs[p+"/"+e.Name] = cached{entry: e, until: now.Add(cacheFor)}
		}
		fs.mu.Unlock()
	}
	out := make([]Entry, len(l.entries))
	for i, e := range l.entries {
		e.ReadOnly = fs.ReadOnly(p + "/" + e.Name) // one question per share
		out[i] = e
	}
	return out, nil
}

func (fs *FS) add(h *handle) uint64 {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.next++
	fs.handles[fs.next] = h
	return fs.next
}

func (fs *FS) get(fh uint64) (*handle, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	h, ok := fs.handles[fh]
	if !ok {
		return nil, EINVAL
	}
	return h, nil
}

// pathOf is where a handle's file is now.
func (fs *FS) pathOf(h *handle) string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return h.path
}

// Open opens a file. write is an opening for writing, trunc empties it too.
// Both fail with EACCES where nothing may be changed.
func (fs *FS) Open(p string, write, trunc bool) (uint64, error) {
	p = Clean(p)
	e, err := fs.Getattr(p)
	if err != nil {
		return 0, err
	}
	if e.Dir {
		return 0, EISDIR
	}
	if (write || trunc) && e.ReadOnly {
		return 0, EACCES
	}
	h := &handle{path: p}
	if trunc {
		if h.file, err = os.CreateTemp(fs.tmp, "w-*"); err != nil {
			return 0, err
		}
		h.dirty = true
		h.unsent.Store(true)
	}
	return fs.add(h), nil
}

// Create makes an empty file at once, so that it is there for the system.
func (fs *FS) Create(p string) (uint64, error) {
	p = Clean(p)
	if p == "" {
		return 0, EISDIR
	}
	if err := fs.writable(parent(p)); err != nil {
		return 0, err
	}
	if err := fs.failed("create", p, fs.c.Put(p, nil, 0)); err != nil {
		return 0, err
	}
	fs.forget(p)
	file, err := os.CreateTemp(fs.tmp, "w-*")
	if err != nil {
		return 0, err
	}
	return fs.add(&handle{path: p, file: file}), nil
}

// load fetches the whole file into a temporary one, before it is changed.
// Call it with h.mu held.
func (fs *FS) load(h *handle, p string) error {
	if h.file != nil {
		return nil
	}
	file, err := os.CreateTemp(fs.tmp, "w-*")
	if err != nil {
		return err
	}
	if err := fs.c.Download(p, file); err != nil {
		file.Close()
		os.Remove(file.Name())
		return err
	}
	h.file = file
	return nil
}

// Read reads at off into buf.
func (fs *FS) Read(fh uint64, buf []byte, off int64) (int, error) {
	h, err := fs.get(fh)
	if err != nil {
		return 0, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.file != nil {
		n, err := h.file.ReadAt(buf, off)
		if err == io.EOF {
			err = nil
		}
		return n, err
	}
	data, err := fs.c.Read(fs.pathOf(h), off, len(buf))
	return copy(buf, data), err
}

// Write writes data at off. It is sent with [FS.Flush].
func (fs *FS) Write(fh uint64, data []byte, off int64) (int, error) {
	h, err := fs.get(fh)
	if err != nil {
		return 0, err
	}
	p := fs.pathOf(h)
	if err := fs.writable(p); err != nil {
		return 0, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := fs.load(h, p); err != nil {
		return 0, err
	}
	n, err := h.file.WriteAt(data, off)
	if n > 0 {
		h.dirty = true
		h.unsent.Store(true)
	}
	return n, err
}

// Truncate changes the size of a file, of an open one if fh is not 0.
func (fs *FS) Truncate(p string, size int64, fh uint64) error {
	if size < 0 {
		return EINVAL
	}
	if fh == 0 {
		p = Clean(p)
		if err := fs.writable(p); err != nil {
			return err
		}
		if size == 0 {
			err := fs.c.Put(p, nil, 0)
			fs.forget(p)
			return fs.failed("truncate", p, err)
		}
		var err error
		if fh, err = fs.Open(p, true, false); err != nil {
			return err
		}
		defer fs.Release(fh) // tries once more if the PUT below failed
		if err := fs.truncate(fh, size); err != nil {
			return err
		}
		return fs.Flush(fh) // sent here, where its error is returned
	}
	return fs.truncate(fh, size)
}

func (fs *FS) truncate(fh uint64, size int64) error {
	h, err := fs.get(fh)
	if err != nil {
		return err
	}
	p := fs.pathOf(h)
	if err := fs.writable(p); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if size == 0 && h.file == nil {
		if h.file, err = os.CreateTemp(fs.tmp, "w-*"); err != nil {
			return err
		}
	} else if err := fs.load(h, p); err != nil {
		return err
	}
	if err := h.file.Truncate(size); err != nil {
		return err
	}
	h.dirty = true
	h.unsent.Store(true)
	return nil
}

// Flush sends what was written, and returns the error of the server.
func (fs *FS) Flush(fh uint64) error {
	h, err := fs.get(fh)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return fs.send(h)
}

// Call it with h.mu held. What was not sent stays to be sent again.
func (fs *FS) send(h *handle) error {
	if !h.dirty || h.file == nil {
		return nil
	}
	p := fs.pathOf(h)
	info, err := h.file.Stat()
	if err != nil {
		return fs.failed("write", p, err)
	}
	err = fs.c.Put(p, io.NewSectionReader(h.file, 0, info.Size()), info.Size())
	fs.forget(p)
	if err != nil {
		return fs.failed("write", p, err)
	}
	h.dirty = false
	h.unsent.Store(false)
	return nil
}

// Release sends what was not sent yet, also once more after a [FS.Flush]
// that failed, and closes the file.
func (fs *FS) Release(fh uint64) error {
	h, err := fs.get(fh)
	if err != nil {
		return err
	}
	h.mu.Lock()
	err = fs.send(h)
	if h.file != nil {
		h.file.Close()
		os.Remove(h.file.Name())
		h.file = nil
	}
	h.unsent.Store(false) // what is still unsent is lost, and was told to Failed
	h.mu.Unlock()
	fs.mu.Lock()
	delete(fs.handles, fh)
	fs.mu.Unlock()
	return err
}

// Busy lists the files that are open, and those of them whose changes are not
// sent yet, or are being sent.
func (fs *FS) Busy() (open, unsent []string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, h := range fs.handles {
		open = append(open, h.path)
		if h.unsent.Load() {
			unsent = append(unsent, h.path)
		}
	}
	sort.Strings(open)
	sort.Strings(unsent)
	return open, unsent
}

// WaitIdle waits up to limit until no file is open, and says what still is.
// A file that a program has closed is released by WinFsp a moment later, and
// only then is the rest of it sent.
func (fs *FS) WaitIdle(limit time.Duration) (open, unsent []string) {
	end := time.Now().Add(limit)
	for {
		open, unsent = fs.Busy()
		if len(open) == 0 || !time.Now().Before(end) {
			return open, unsent
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Access answers what the system asks before it acts: whether p may be
// written (write) and whether it may be deleted (del). A file to be deleted
// must also be there now: WinFsp deletes it only after the program's handle
// is closed, where an error reaches nobody.
func (fs *FS) Access(p string, write, del bool) error {
	p = Clean(p)
	if del && p == "" {
		return EBUSY
	}
	if (write || del) && fs.ReadOnly(p) || del && fs.ReadOnly(parent(p)) {
		return EACCES
	}
	if del {
		fs.forget(p)
		if _, err := fs.c.Stat(p); err != nil {
			return err
		}
	}
	return nil
}

// Mkdir makes a folder.
func (fs *FS) Mkdir(p string) error {
	p = Clean(p)
	if err := fs.writable(parent(p)); err != nil {
		return err
	}
	err := fs.c.Mkdir(p)
	fs.forget(p)
	if ErrnoOf(err) == EEXIST {
		return err // not a failure of the server
	}
	return fs.failed("mkdir", p, err)
}

// Unlink deletes a file.
func (fs *FS) Unlink(p string) error {
	p = Clean(p)
	e, err := fs.Getattr(p)
	if err != nil {
		if ErrnoOf(err) == ENOENT {
			return err
		}
		return fs.failed("delete", p, err) // WinFsp drops what Unlink returns
	}
	if e.Dir {
		return EISDIR
	}
	if e.ReadOnly || fs.ReadOnly(parent(p)) {
		return EACCES
	}
	err = fs.c.Remove(p)
	fs.forget(p)
	return fs.failed("delete", p, err)
}

// Rmdir deletes an empty folder. WebDAV would delete a full one too.
func (fs *FS) Rmdir(p string) error {
	p = Clean(p)
	if p == "" {
		return EBUSY
	}
	if err := fs.writable(parent(p)); err != nil {
		return err
	}
	entries, err := fs.c.List(p)
	if err != nil {
		if ErrnoOf(err) == ENOENT {
			return err
		}
		return fs.failed("delete", p, err)
	}
	if len(entries) > 0 {
		return ENOTEMPTY
	}
	err = fs.c.Remove(p)
	fs.forget(p)
	return fs.failed("delete", p, err)
}

// Rename moves a file or a folder, and replaces what is at to.
func (fs *FS) Rename(from, to string) error {
	from, to = Clean(from), Clean(to)
	if from == "" || to == "" {
		return EBUSY
	}
	if err := fs.writable(parent(from), parent(to)); err != nil {
		return err
	}
	err := fs.c.Move(from, to)
	fs.forget(from, to)
	if err != nil {
		return fs.failed("rename to "+to, from, err)
	}
	fs.mu.Lock()
	for _, h := range fs.handles {
		if h.path == from {
			h.path = to
		} else if strings.HasPrefix(h.path, from+"/") {
			h.path = to + strings.TrimPrefix(h.path, from)
		}
	}
	fs.mu.Unlock()
	return nil
}

// Close drops all temporary files, also of files that were not closed.
func (fs *FS) Close() {
	fs.mu.Lock()
	all := fs.handles
	fs.handles = map[uint64]*handle{}
	fs.mu.Unlock()
	for _, h := range all { // h.mu after fs.mu, never inside it
		h.mu.Lock()
		if h.file != nil {
			h.file.Close()
			os.Remove(h.file.Name())
			h.file = nil
		}
		h.unsent.Store(false)
		h.mu.Unlock()
	}
}

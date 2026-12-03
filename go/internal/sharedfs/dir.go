package sharedfs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tailscale/xnet/webdav"
)

// Dir is webdav.Dir without what is kept. Like that one it follows links, also
// out of the folder.
//
// ctx is the one of the server. After its end nothing new begins: no
// operation, no entry of one that goes through a folder, and no part of a
// file. What the system is just doing for one of them goes on. The context of
// a request does not count: clients leave when a change takes long, and half
// of it would be worse.
func (k *Keep) Dir(ctx context.Context, folder string) webdav.FileSystem {
	return &dir{ctx, filepath.Clean(folder), k}
}

type dir struct {
	ctx  context.Context
	root string
	keep *Keep
}

var (
	errEnded   = errors.New("the folder is not shared any more")
	errChanged = errors.New("the folder has just changed")
)

func (d *dir) ended() error {
	if d.ctx.Err() != nil {
		return errEnded
	}
	return nil
}

// renames lets only one Rename run at a time, in all shared folders. Only a
// Rename can put a link where a folder was, and os.Rename takes whole paths.
// Everything else does not depend on that, see keep.go.
var renames = make(chan struct{}, 1)

// failed hides where the folder is. The WebDAV server leaves out of a list
// what it gets an *os.PathError for, as if it was not there. So the end of the
// server must be another one.
func (d *dir) failed(op, name string, err error) error {
	if errors.Is(err, errEnded) {
		return errEnded
	}
	d.keep.tell(filepath.Join(d.root, filepath.FromSlash(name)), err)
	var p *os.PathError
	var l *os.LinkError
	switch {
	case errors.Is(err, errKept):
		err = fs.ErrNotExist
	case errors.As(err, &p):
		err = p.Err
	case errors.As(err, &l):
		err = l.Err
	}
	return &os.PathError{Op: op, Path: name, Err: err}
}

// find is the path on this computer, as webdav.Dir makes it.
func (d *dir) find(name string) (string, error) {
	if err := d.ended(); err != nil {
		return "", err
	}
	if filepath.Separator != '/' && strings.ContainsRune(name, filepath.Separator) || strings.Contains(name, "\x00") {
		return "", fs.ErrNotExist
	}
	return filepath.Join(d.root, filepath.FromSlash(path.Clean("/"+name))), nil
}

// change opens the parent of something that is not the shared folder itself.
// Opening it can take long, so ask for the end again before the change.
func (d *dir) change(name string) (full string, r *os.Root, err error) {
	if full, err = d.find(name); err != nil {
		return "", nil, err
	}
	if full == d.root {
		return "", nil, fs.ErrInvalid
	}
	r, err = d.keep.parent(full)
	return full, r, err
}

func (d *dir) Mkdir(_ context.Context, name string, perm os.FileMode) error {
	full, r, err := d.change(name)
	if err == nil {
		defer r.Close()
		err = d.ended()
	}
	if err == nil {
		err = r.Mkdir(filepath.Base(full), perm)
	}
	if err != nil {
		return d.failed("mkdir", name, err)
	}
	return nil
}

func (d *dir) RemoveAll(_ context.Context, name string) error {
	full, r, err := d.change(name)
	if err == nil {
		defer r.Close()
		err = d.keep.free(r, filepath.Base(full))
	}
	if err == nil {
		err = d.remove(r, filepath.Base(full))
	}
	if err != nil {
		return d.failed("removeall", name, err)
	}
	return nil
}

// remove is r.RemoveAll that can end between two entries. Like that one it
// goes on after an error, deletes links themselves, and needs no name to stay
// as it was: a folder must be the one that was looked at before it was opened.
// Nothing that is kept is in it, see free.
func (d *dir) remove(r *os.Root, name string) error {
	if err := d.ended(); err != nil {
		return err
	}
	err := r.Remove(name)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	fi, lerr := r.Lstat(name)
	if errors.Is(lerr, fs.ErrNotExist) {
		return nil
	}
	if lerr != nil || !fi.IsDir() {
		return err
	}
	in, err := openSame(r, name, fi)
	if err != nil {
		return err
	}
	defer in.Close()
	names, err := d.names(in)
	for _, entry := range names {
		if eerr := d.remove(in, entry); errors.Is(eerr, errEnded) {
			return errEnded
		} else if err == nil {
			err = eerr
		}
	}
	if eerr := d.ended(); eerr != nil {
		return eerr
	}
	if rerr := r.Remove(name); rerr == nil || errors.Is(rerr, fs.ErrNotExist) {
		return nil
	} else if err == nil {
		err = rerr
	}
	return err
}

// openSame opens a folder that is still fi. Meanwhile a link can be there, and
// os.Root follows those that stay in r. It could lead to the data folder.
func openSame(r *os.Root, name string, fi os.FileInfo) (*os.Root, error) {
	in, err := r.OpenRoot(name + "/.") // only if it is a folder, as in openRoot
	if err != nil {
		return nil, err
	}
	if at, err := in.Stat("."); err != nil || !os.SameFile(at, fi) {
		in.Close()
		return nil, errors.Join(errChanged, err)
	}
	return in, nil
}

// names reads all of them first: deleting one can change where the system
// would go on.
func (d *dir) names(r *os.Root) (all []string, err error) {
	f, err := r.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for {
		names, err := f.Readdirnames(atOnce)
		all = append(all, names...)
		if errors.Is(err, io.EOF) {
			return all, nil
		}
		if err == nil {
			err = d.ended()
		}
		if err != nil {
			return all, err
		}
	}
}

// atOnce is how many entries of a folder are read before ended is asked again.
const atOnce = 256

func (d *dir) Rename(ctx context.Context, from, to string) error {
	if err := d.ended(); err != nil {
		return err
	}
	select {
	case renames <- struct{}{}:
		defer func() { <-renames }()
	case <-d.ctx.Done():
		return errEnded
	case <-ctx.Done(): // nothing was done yet, and the client has left
		return ctx.Err()
	}
	var full [2]string
	for n, name := range []string{from, to} {
		path, r, err := d.change(name)
		if err == nil {
			err = d.keep.free(r, filepath.Base(path))
			r.Close()
		}
		if err != nil {
			return d.failed("rename", name, err)
		}
		full[n] = path
	}
	err := d.ended()
	if err == nil {
		err = os.Rename(full[0], full[1])
	}
	if err != nil {
		return d.failed("rename", from, err)
	}
	return nil
}

func (d *dir) Stat(_ context.Context, name string) (os.FileInfo, error) {
	full, err := d.find(name)
	var fi os.FileInfo
	if err == nil {
		fi, err = os.Stat(full)
	}
	if err == nil {
		err = d.keep.checkName(full, fi)
	}
	if err != nil {
		return nil, d.failed("stat", name, err)
	}
	return fi, nil
}

func (d *dir) OpenFile(_ context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	full, err := d.find(name)
	var f *file
	if err == nil {
		f, err = d.open(full, flag, perm)
	}
	if err != nil {
		return nil, d.failed("open", name, err)
	}
	return f, nil
}

func (d *dir) open(full string, flag int, perm os.FileMode) (*file, error) {
	// Nothing may be created or emptied before the check.
	f, err := open(d.ctx, full, flag&^(os.O_CREATE|os.O_TRUNC))
	if errors.Is(err, fs.ErrNotExist) && flag&os.O_CREATE != 0 {
		if f, err = d.create(full, flag, perm); errors.Is(err, fs.ErrExist) {
			// Somebody was quicker. It can also be a link to nothing, where
			// nothing is created, and then this fails too.
			f, err = open(d.ctx, full, flag&^(os.O_CREATE|os.O_TRUNC))
		}
	}
	if err != nil {
		return nil, err
	}
	err = d.keep.check(f)
	if err == nil {
		err = d.ended()
	}
	if err == nil && flag&os.O_TRUNC != 0 {
		err = f.Truncate(0)
	}
	var fi os.FileInfo
	if err == nil {
		fi, err = f.Stat()
	}
	opened := &file{dir: d, f: f}
	if err == nil && fi.IsDir() {
		opened.hidden, err = d.keep.in(fi)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return opened, nil
}

// create makes a new file, and follows no link that has its name.
func (d *dir) create(full string, flag int, perm os.FileMode) (*os.File, error) {
	r, err := d.keep.parent(full)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if err := d.ended(); err != nil {
		return nil, err
	}
	return r.OpenFile(filepath.Base(full), flag&^os.O_TRUNC|os.O_EXCL, perm.Perm())
}

// in returns the kept folders that are right in this one.
func (k *Keep) in(folder os.FileInfo) (found []kept, err error) {
	all, err := k.folders()
	if err != nil {
		return nil, err
	}
	for _, f := range all {
		parent, err := os.Stat(filepath.Dir(f.real))
		if errors.Is(err, fs.ErrPermission) {
			continue // the folder above could be opened, so it is another one
		}
		if err != nil {
			return nil, err
		}
		if os.SameFile(parent, folder) {
			found = append(found, f)
		}
	}
	return found, nil
}

// file has only these methods. With the others of os.File the system could
// copy a whole file at once.
type file struct {
	dir    *dir
	f      *os.File
	hidden []kept // not listed, and nobody can open them
}

func (f *file) Close() error                                 { return f.f.Close() }
func (f *file) Seek(offset int64, whence int) (int64, error) { return f.f.Seek(offset, whence) }
func (f *file) Stat() (os.FileInfo, error)                   { return f.f.Stat() }

func (f *file) Read(b []byte) (int, error) {
	if err := f.dir.ended(); err != nil {
		return 0, err
	}
	return f.f.Read(b)
}

func (f *file) Write(b []byte) (int, error) {
	if err := f.dir.ended(); err != nil {
		return 0, err
	}
	return f.f.Write(b)
}

// Readdir always returns the whole list. Nobody asks for less here.
func (f *file) Readdir(int) (list []os.FileInfo, err error) {
	for {
		if err := f.dir.ended(); err != nil {
			return nil, err
		}
		some, err := f.f.Readdir(atOnce)
		list = append(list, some...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return list, err
		}
	}
	if len(f.hidden) > 0 {
		list = slices.DeleteFunc(list, func(fi os.FileInfo) bool { return fi.IsDir() && same(fi, f.hidden) })
	}
	return list, nil
}

package main

import (
	"github.com/winfsp/cgofuse/fuse"

	"github.com/bropines/tailsocks-desktop/go/internal/davfs"
)

// adapter gives davfs.FS to cgofuse. Everything else is refused or ignored,
// as a WebDAV server has no owners, modes or links.
type adapter struct {
	fuse.FileSystemBase
	fs *davfs.FS
}

var errnos = map[davfs.Errno]int{
	davfs.ENOENT: fuse.ENOENT, davfs.EACCES: fuse.EACCES, davfs.EEXIST: fuse.EEXIST,
	davfs.ENOTDIR: fuse.ENOTDIR, davfs.EISDIR: fuse.EISDIR, davfs.ENOTEMPTY: fuse.ENOTEMPTY,
	davfs.EIO: fuse.EIO, davfs.EINVAL: fuse.EINVAL, davfs.ENOSPC: fuse.ENOSPC, davfs.EBUSY: fuse.EBUSY,
}

func errno(err error) int {
	if err == nil {
		return 0
	}
	if code, ok := errnos[davfs.ErrnoOf(err)]; ok {
		return -code
	}
	return -fuse.EIO
}

// fill says what an entry is. One that may not be changed has no write bits,
// so that WinFsp's access check refuses an opening for writing, and a file
// gets the read-only attribute, with which Windows refuses to delete it.
func fill(st *fuse.Stat_t, e davfs.Entry) {
	*st = fuse.Stat_t{Nlink: 1, Blksize: 4096}
	mode := modeOf(e)
	if e.Dir {
		st.Mode = fuse.S_IFDIR | mode
	} else {
		st.Mode = fuse.S_IFREG | mode
		st.Size = e.Size
		st.Blocks = (e.Size + 511) / 512
		if e.ReadOnly {
			st.Flags = fuse.UF_READONLY
		}
	}
	t := fuse.NewTimespec(e.Modified)
	st.Atim, st.Mtim, st.Ctim, st.Birthtim = t, t, t, t
}

func (a *adapter) Destroy() { a.fs.Close() }

func (a *adapter) Statfs(path string, st *fuse.Statfs_t) int {
	// Nothing says how much fits, so it is much.
	*st = fuse.Statfs_t{Bsize: 4096, Frsize: 4096, Blocks: 1 << 32, Bfree: 1 << 31, Bavail: 1 << 31, Namemax: 255}
	return 0
}

func (a *adapter) Getattr(path string, st *fuse.Stat_t, fh uint64) int {
	e, err := a.fs.Getattr(path)
	if err == nil {
		fill(st, e)
	}
	return errno(err)
}

func (a *adapter) Opendir(path string) (int, uint64) {
	e, err := a.fs.Getattr(path)
	if err == nil && !e.Dir {
		return -fuse.ENOTDIR, ^uint64(0)
	}
	return errno(err), 0
}

func (a *adapter) Readdir(path string, fill_ func(string, *fuse.Stat_t, int64) bool, ofst int64, fh uint64) int {
	entries, err := a.fs.Readdir(path)
	if err != nil {
		return errno(err)
	}
	fill_(".", nil, 0)
	fill_("..", nil, 0)
	for _, e := range entries {
		var st fuse.Stat_t
		fill(&st, e)
		if !fill_(e.Name, &st, 0) {
			break
		}
	}
	return 0
}

func (a *adapter) Open(path string, flags int) (int, uint64) {
	write := flags&fuse.O_ACCMODE != fuse.O_RDONLY
	fh, err := a.fs.Open(path, write, flags&fuse.O_TRUNC != 0)
	if err != nil {
		return errno(err), ^uint64(0)
	}
	return 0, fh
}

func (a *adapter) Create(path string, flags int, mode uint32) (int, uint64) {
	fh, err := a.fs.Create(path)
	if err != nil {
		return errno(err), ^uint64(0)
	}
	return 0, fh
}

func (a *adapter) Read(path string, buff []byte, ofst int64, fh uint64) int {
	n, err := a.fs.Read(fh, buff, ofst)
	if err != nil {
		return errno(err)
	}
	return n
}

func (a *adapter) Write(path string, buff []byte, ofst int64, fh uint64) int {
	n, err := a.fs.Write(fh, buff, ofst)
	if err != nil {
		return errno(err)
	}
	return n
}

func (a *adapter) Truncate(path string, size int64, fh uint64) int {
	if fh == ^uint64(0) {
		fh = 0
	}
	return errno(a.fs.Truncate(path, size, fh))
}

func (a *adapter) Flush(path string, fh uint64) int { return errno(a.fs.Flush(fh)) }

func (a *adapter) Fsync(path string, datasync bool, fh uint64) int { return errno(a.fs.Flush(fh)) }

func (a *adapter) Release(path string, fh uint64) int { return errno(a.fs.Release(fh)) }

// Access is asked with DELETE_OK before a file or folder is deleted
// (SetCapDeleteAccess): that error reaches the program, while the delete
// itself happens in WinFsp's Cleanup, after its CloseHandle.
func (a *adapter) Access(path string, mask uint32) int {
	return errno(a.fs.Access(path, mask&fuse.W_OK != 0, mask&fuse.DELETE_OK != 0))
}

func (a *adapter) Mkdir(path string, mode uint32) int { return errno(a.fs.Mkdir(path)) }

func (a *adapter) Unlink(path string) int { return errno(a.fs.Unlink(path)) }

func (a *adapter) Rmdir(path string) int { return errno(a.fs.Rmdir(path)) }

func (a *adapter) Rename(oldpath, newpath string) int { return errno(a.fs.Rename(oldpath, newpath)) }

// Copies set times and modes. The server keeps its own, so these are ignored.
func (a *adapter) Utimens(path string, tmsp []fuse.Timespec) int { return 0 }
func (a *adapter) Chmod(path string, mode uint32) int            { return 0 }
func (a *adapter) Chown(path string, uid, gid uint32) int        { return 0 }

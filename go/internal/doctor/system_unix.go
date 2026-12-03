//go:build !windows

package doctor

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

const maxFiles = 5000

// openFiles finds what other users can open, and what belongs to them. Inside
// a folder with 0700 nobody else gets to the files, whatever their rights.
// Access lists that go beyond these rights are not seen.
func openFiles(root string) (open, foreign []string, err error) {
	n := 0
	private := map[string]bool{} // folders that keep others out
	err = filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path != root {
			return nil // it has just gone
		}
		if err != nil {
			return err
		}
		if n++; n > maxFiles {
			return errors.New("there are too many files")
		}
		fi, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) && path != root {
			return nil
		}
		if err != nil {
			return err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return errors.New("the owner of a file is not known")
		}
		if int(st.Uid) != os.Getuid() {
			foreign = append(foreign, path)
		}
		inside := private[filepath.Dir(path)]
		if !inside && fi.Mode()&fs.ModeSymlink == 0 && fi.Mode().Perm()&0o077 != 0 {
			open = append(open, path)
		}
		if fi.IsDir() && (inside || fi.Mode().Perm()&0o077 == 0) {
			private[path] = true
		}
		return nil
	})
	return open, foreign, err
}

// canWrite asks for the rights only. It writes nothing.
func canWrite(dir string) (bool, error) {
	err := unix.Access(dir, unix.W_OK|unix.X_OK)
	if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EROFS) || errors.Is(err, unix.EPERM) {
		return false, nil
	}
	return err == nil, err
}

func freeSpace(path string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func exist(paths ...string) (found []string, err error) {
	for _, p := range paths {
		switch _, e := os.Lstat(p); {
		case e == nil:
			found = append(found, p)
		case !errors.Is(e, fs.ErrNotExist) && !errors.Is(e, syscall.ENOTDIR):
			err = errors.Join(err, e)
		}
	}
	return found, err
}

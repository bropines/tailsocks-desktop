//go:build !windows

package supervisor

import (
	"errors"
	"os"
	"syscall"
)

// createPrivate creates a file that only the user can read. If it does not
// come out so, because of the file system or the folder, it is deleted while
// it is still empty.
func createPrivate(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if err := onlyForUser(f); err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(path))
	}
	return f, nil
}

// onlyForUser only looks at the open file.
func onlyForUser(f *os.File) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return errors.New("others can read files in this folder")
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return errors.New("files in this folder belong to somebody else")
	}
	return noAccessList(f)
}

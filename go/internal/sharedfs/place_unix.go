//go:build !windows

package sharedfs

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// realName is the path without links. It ends with an error for what is not a
// place, such as the files of /proc/PID/fd for a connection.
func realName(path string) (string, error) { return filepath.EvalSymlinks(path) }

// namesOf is how many hard links a file has.
func namesOf(_ *os.File, fi os.FileInfo) (uint64, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, errors.New("the system does not say how many names the file has")
	}
	return uint64(st.Nlink), nil
}

// elsewhere is for a file of which the system cannot say the path. Here it
// always can.
func (k *Keep) elsewhere(*os.File) bool   { return false }
func (k *Keep) elsewhereAt(_ string) bool { return false }

// withHandle calls f with the file's number, and leaves the file as it is.
func withHandle(file *os.File, f func(fd uintptr) error) error {
	c, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := c.Control(func(fd uintptr) { ferr = f(fd) }); err != nil {
		return err
	}
	return ferr
}

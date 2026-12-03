// Package lock keeps a second tailsocksd from using the same folder.
package lock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// ErrHeld means that another process has the lock.
var ErrHeld = errors.New("another tailsocksd already uses this folder")

// Take holds path until the file is closed or the process ends, however it
// ends. Keep the file open and never delete it.
func Take(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			err = ErrHeld
		}
		return nil, err
	}
	return f, nil
}

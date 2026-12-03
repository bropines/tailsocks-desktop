package lock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Log takes the lock of a log that exists, until the file is closed. It gives
// ErrHeld while a tailscaled keeps its log small by itself, see lockOwnLog in
// patches/desktop/66. Both sides must take the same lock. It is far behind the
// end of the file, because Windows keeps others from a locked part.
func Log(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{OffsetHigh: 1 << 30})
	if err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			err = ErrHeld
		}
		return nil, err
	}
	return f, nil
}

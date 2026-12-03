package cat

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/lock"
)

// LockWait is a variable only for the tests.
var LockWait = 2 * time.Second

// TakeLock takes the lock in the folder of a tunnel, until the file is closed.
// The error is lock.ErrHeld if a process has it.
//
// It waits a little for that: a process without a Config ends at once, and the
// layer takes the lock for a moment to look. Between fork and exec a child of
// the layer also has the layer's open files.
func TakeLock(dir string) (*os.File, error) {
	for end := time.Now().Add(LockWait); ; time.Sleep(20 * time.Millisecond) {
		f, err := lock.Take(filepath.Join(dir, LockName))
		if !errors.Is(err, lock.ErrHeld) || time.Now().After(end) {
			return f, err
		}
	}
}

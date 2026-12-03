//go:build !windows

package sharedfs

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	leaseMost  = time.Minute // Linux takes a lease away after 45 seconds
	leaseRetry = 50 * time.Millisecond
)

// openAtOnce does not wait for the other end of a pipe, and a terminal never
// becomes the one of this process.
//
// On Linux another program, such as Samba, can have a lease on a file. Without
// O_NONBLOCK opening it waits until that is given back. With it the system
// also asks for that, but says EAGAIN, so this waits here.
func openAtOnce(ctx context.Context, path string, flag int) (*os.File, error) {
	for end := time.Now().Add(leaseMost); ; {
		f, err := os.OpenFile(path, flag|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
		if !errors.Is(err, syscall.EAGAIN) || time.Now().After(end) {
			return f, err
		}
		select {
		case <-ctx.Done():
			return nil, errEnded
		case <-time.After(leaseRetry):
		}
	}
}

// waitAsUsual undoes O_NONBLOCK. With it a slow file system, such as one that
// a program makes (FUSE), could answer that there is nothing to read yet.
func waitAsUsual(f *os.File) error {
	return withHandle(f, func(fd uintptr) error { return syscall.SetNonblock(int(fd), false) })
}

// openRoot needs a folder: the dot is in nothing else, so a pipe is not opened.
func openRoot(path string) (*os.Root, error) { return os.OpenRoot(path + "/.") }

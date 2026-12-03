//go:build !windows

package tvtest

import (
	"errors"
	"syscall"
)

// portBusy reports whether a listener could not bind its port because it is
// not free.
func portBusy(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

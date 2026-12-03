package tvtest

import (
	"errors"

	"golang.org/x/sys/windows"
)

// portBusy reports whether a listener could not bind its port because it is
// not free. Here syscall.EADDRINUSE is only a number that Go has made up.
// WSAEACCES is a port inside a range that Windows keeps back (Hyper-V, WinNAT):
// it too is a port the session must not use, so it takes another key.
func portBusy(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}

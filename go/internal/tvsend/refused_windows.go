package tvsend

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// Here syscall.ECONNREFUSED is only a number that Go has made up.
var refusedHere = []syscall.Errno{windows.WSAECONNREFUSED, windows.WSAECONNRESET}

//go:build !windows

package tvsend

import "syscall"

var refusedHere []syscall.Errno

package sharedfs

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

func notSpecial(*os.File) error { return nil }

func systemFolders() []string {
	return []string{"/System", "/Library", "/Applications", "/usr", "/bin", "/sbin", "/dev", "/private/etc", "/private/var/db"}
}

// realOf asks the system for the path of an open file.
func realOf(file *os.File) (string, error) {
	buf := make([]byte, unix.PathMax)
	var pin runtime.Pinner // the call gets its address as a number
	pin.Pin(&buf[0])
	defer pin.Unpin()
	err := withHandle(file, func(fd uintptr) error {
		_, err := unix.FcntlInt(fd, unix.F_GETPATH, int(uintptr(unsafe.Pointer(&buf[0]))))
		return err
	})
	return unix.ByteSliceToString(buf), err
}

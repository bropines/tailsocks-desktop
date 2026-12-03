package supervisor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// noAccessList checks the open file itself, and not its path, which another
// user may be able to change. A file can get an access list from its folder,
// and that counts besides the bits. Only the user can add one later. What is
// not understood is an error.
func noAccessList(f *os.File) error {
	// This is struct attrlist of sys/attr.h.
	wanted := struct {
		count, _                       uint16
		common, volume, dir, file, ext uint32
	}{
		count:  unix.ATTR_BIT_MAP_COUNT,
		common: unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_OWNERID | unix.ATTR_CMN_EXTENDED_SECURITY,
	}
	// Its whole length, an attribute_set_t (the first part is of the common
	// ones), the owner, and the offset and length of the list. Without a list
	// these two are 0, and the set does not have it. The owner is always
	// there, so it shows that the answer was understood. A list comes after
	// all that, and does not have to fit.
	var answer [36]byte
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errno unix.Errno
	err = conn.Control(func(fd uintptr) {
		_, _, errno = unix.Syscall6(unix.SYS_FGETATTRLIST, fd, uintptr(unsafe.Pointer(&wanted)),
			uintptr(unsafe.Pointer(&answer[0])), uintptr(len(answer)), unix.FSOPT_REPORT_FULLSIZE, 0)
	})
	runtime.KeepAlive(&wanted)
	if err == nil && errno != 0 {
		err = errno
	}
	if err != nil {
		return fmt.Errorf("the access list of the file is not known: %w", err)
	}
	number := func(at int) uint32 { return binary.NativeEndian.Uint32(answer[at:]) }
	length, returned := number(0), number(4)
	switch {
	case returned&unix.ATTR_CMN_EXTENDED_SECURITY != 0 || number(32) != 0:
		return errors.New("files in this folder get an access list, so others may be able to read them")
	case length != uint32(len(answer)), returned != unix.ATTR_CMN_RETURNED_ATTRS|unix.ATTR_CMN_OWNERID,
		number(24) != uint32(os.Getuid()), number(28) != 0:
		return errors.New("the access list of the file is not known: the answer of macOS is not understood")
	}
	return nil
}

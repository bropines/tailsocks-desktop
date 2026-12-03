package sharedfs

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func notSpecial(*os.File) error { return nil }

func systemFolders() (all []string) {
	for _, name := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if dir := os.Getenv(name); dir != "" {
			all = append(all, dir)
		}
	}
	return all
}

func withHandle(file *os.File, f func(h windows.Handle) error) error {
	c, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := c.Control(func(fd uintptr) { ferr = f(windows.Handle(fd)) }); err != nil {
		return err
	}
	return ferr
}

// Of GetFinalPathNameByHandle: with a drive letter, or with the volume's ID
// if it has none.
const (
	volumeNameDOS  = 0x0
	volumeNameGUID = 0x1
)

// finalPath begins with \\?\.
func finalPath(h windows.Handle) (string, error) {
	var errs []error
	for _, flags := range []uint32{volumeNameDOS, volumeNameGUID} {
		buf := make([]uint16, windows.MAX_PATH)
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), flags)
		if err == nil && n > uint32(len(buf)) { // it is the size that it needs
			buf = make([]uint16, n)
			n, err = windows.GetFinalPathNameByHandle(h, &buf[0], n, flags)
		}
		if err == nil && int(n) >= len(buf) {
			err = windows.ERROR_INSUFFICIENT_BUFFER // it was renamed meanwhile
		}
		if err == nil {
			return windows.UTF16ToString(buf[:n]), nil
		}
		errs = append(errs, err)
	}
	return "", errors.Join(errs...)
}

// realOf asks the system for the path of an open file.
func realOf(file *os.File) (real string, err error) {
	err = withHandle(file, func(h windows.Handle) (err error) {
		real, err = finalPath(h)
		return err
	})
	return real, err
}

// look calls f with a handle that can read nothing but where the file is. It
// needs no rights to what is in it, and follows links of all kinds.
func look(path string, f func(h windows.Handle) error) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	return f(h)
}

// realName is the path without links, junctions and short names.
func realName(path string) (real string, err error) {
	err = look(path, func(h windows.Handle) (err error) {
		real, err = finalPath(h)
		return err
	})
	return real, err
}

// namesOf is how many hard links a file has.
func namesOf(file *os.File, _ os.FileInfo) (uint64, error) {
	var info windows.ByHandleFileInformation
	err := withHandle(file, func(h windows.Handle) error { return windows.GetFileInformationByHandle(h, &info) })
	return uint64(info.NumberOfLinks), err
}

// elsewhere is for a file of which the system cannot say the path, as with the
// drivers of some virtual disks. It is certain that such a file is not kept if
// it is on another volume.
func (k *Keep) elsewhere(file *os.File) bool {
	var of windows.ByHandleFileInformation
	err := withHandle(file, func(h windows.Handle) error { return windows.GetFileInformationByHandle(h, &of) })
	return err == nil && k.otherVolume(of)
}

func (k *Keep) elsewhereAt(path string) bool {
	var of windows.ByHandleFileInformation
	err := look(path, func(h windows.Handle) error { return windows.GetFileInformationByHandle(h, &of) })
	return err == nil && k.otherVolume(of)
}

func (k *Keep) otherVolume(of windows.ByHandleFileInformation) bool {
	all, err := k.folders()
	if err != nil {
		return false
	}
	for _, f := range all {
		var kept windows.ByHandleFileInformation
		err := look(f.real, func(h windows.Handle) error { return windows.GetFileInformationByHandle(h, &kept) })
		if err != nil || kept.VolumeSerialNumber == of.VolumeSerialNumber {
			return false
		}
	}
	return true
}

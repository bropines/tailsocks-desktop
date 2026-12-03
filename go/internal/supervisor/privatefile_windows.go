package supervisor

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	win "golang.org/x/sys/windows"
)

// createPrivate creates a file that only the user can read, whatever its
// folder gives to its files. If it does not come out so, for example on FAT,
// it is deleted while it is still empty.
func createPrivate(path string) (*os.File, error) {
	user, err := win.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	// P: nothing is inherited. FA: all rights.
	wanted, err := win.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return nil, err
	}
	name, err := win.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	sa := win.SecurityAttributes{SecurityDescriptor: wanted}
	sa.Length = uint32(unsafe.Sizeof(sa))
	// GENERIC_WRITE includes READ_CONTROL. Nobody else can open it meanwhile.
	// Without FILE_FLAG_OPEN_REPARSE_POINT, CREATE_NEW would create the file
	// that a link with this name leads to, as long as that is not there. Links
	// in the rest of the path are still followed. Go does the same for O_EXCL.
	h, err := win.CreateFile(name, win.GENERIC_WRITE, 0, &sa, win.CREATE_NEW, win.FILE_ATTRIBUTE_NORMAL|win.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "create", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	if err := sameAccess(h, wanted); err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(path))
	}
	return f, nil
}

func sameAccess(h win.Handle, wanted *win.SECURITY_DESCRIPTOR) error {
	got, err := win.GetSecurityInfo(h, win.SE_FILE_OBJECT, win.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	control, _, err := got.Control()
	if err != nil {
		return err
	}
	// Both are written by Windows, so the same user looks the same in them.
	_, gotList, _ := strings.Cut(got.String(), "(")
	_, wantedList, _ := strings.Cut(wanted.String(), "(")
	if control&win.SE_DACL_PROTECTED == 0 || gotList == "" || gotList != wantedList {
		return errors.New("files in this folder cannot be only for one user")
	}
	return nil
}

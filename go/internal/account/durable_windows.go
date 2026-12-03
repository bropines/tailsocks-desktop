package account

import (
	"os"

	"golang.org/x/sys/windows"
)

// renameDurable only returns when the new name is on the disk.
func renameDurable(from, to string) error {
	f, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(f, t, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// removeDurable first gives the file another name, because only that can be
// waited for. Nobody reads it there, so it does not matter if it stays.
func removeDurable(path string) error {
	if err := renameDurable(path, path+".deleted"); err != nil {
		return err
	}
	os.Remove(path + ".deleted")
	return nil
}

// syncDir has nothing to do: renameDurable has waited for the disk.
func syncDir(string) error { return nil }

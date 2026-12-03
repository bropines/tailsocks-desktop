package taildrop

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// Downloads is the user's downloads folder. It may be on another drive.
func Downloads() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DONT_VERIFY)
}

// mark says that the file came from the internet zone, so that Windows checks
// it before it is opened.
func mark(path string) error {
	return os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600)
}

// renameNew never replaces a file.
func renameNew(from, to string) error {
	f, err := windows.UTF16PtrFromString(long(from))
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(long(to))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(f, t, windows.MOVEFILE_WRITE_THROUGH)
}

// long lets Windows take a full path that is longer than its old limit. The
// os package does the same.
func long(path string) string {
	switch {
	case len(path) < 248 || strings.HasPrefix(path, `\\?\`):
		return path
	case strings.HasPrefix(path, `\\`):
		return `\\?\UNC\` + path[2:]
	}
	return `\\?\` + path
}

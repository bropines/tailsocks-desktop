package taildrop

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Downloads is the user's downloads folder.
func Downloads() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	b, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs")) // often there is none
	return xdgDownloads(string(b), home), nil
}

func mark(string) error {
	return errors.New("Linux has no such mark")
}

// renameNew never replaces a file.
func renameNew(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) {
		return errors.ErrUnsupported
	}
	return err
}

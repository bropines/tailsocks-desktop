package taildrop

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Downloads is the user's downloads folder.
func Downloads() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}

const quarantine = "com.apple.quarantine"

// mark says that the file came from another computer, so that Gatekeeper
// checks it before it is opened. The fields are the flags (0x0080 and 0x0001,
// as browsers set them), the time, the program and an ID.
func mark(path string) error {
	b := make([]byte, 16)
	rand.Read(b)
	id := fmt.Sprintf("%X-%X-%X-%X-%X", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
	value := fmt.Sprintf("0081;%08x;TailSocks;%s", time.Now().Unix(), id)
	return unix.Setxattr(path, quarantine, []byte(value), 0)
}

// renameNew never replaces a file.
func renameNew(from, to string) error {
	err := unix.RenamexNp(from, to, unix.RENAME_EXCL)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) {
		return errors.ErrUnsupported
	}
	return err
}

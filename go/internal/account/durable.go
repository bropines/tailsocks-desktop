package account

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// syncFolder makes the names in a folder durable. Only tests change it.
var syncFolder = syncDir

// WriteDurable is WriteFile, but after it without an error a power cut cannot
// bring the old file back. replaced says whether the new one is in place,
// which can also be so with an error.
func WriteDurable(path string, b []byte) (replaced bool, err error) {
	if err := writeWith(path, b, renameDurable); err != nil {
		// Windows may move it, and only then fail to wait for the disk.
		now, readErr := os.ReadFile(path)
		return readErr == nil && bytes.Equal(now, b), err
	}
	return true, syncFolder(filepath.Dir(path))
}

// RemoveDurable deletes a file. After it without an error a power cut cannot
// bring it back. removed can also be true with an error.
func RemoveDurable(path string) (removed bool, err error) {
	if err := removeDurable(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return true, syncFolder(filepath.Dir(path)) // also if it was gone already
}

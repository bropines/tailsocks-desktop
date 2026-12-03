package server

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// readLayerFile reads a file of the layer in root, for a test that looks for
// secrets in all of them. Windows lets nobody read the lock of a running
// layer, not even its owner through another handle. So that one file must be
// empty there, which its open handle says. Any other file must be readable.
func readLayerFile(root, path string) (string, error) {
	if runtime.GOOS != "windows" || path != filepath.Join(root, "lock") {
		b, err := os.ReadFile(path)
		return string(b), err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat() // not the folder's entry, which can be old
	if err == nil && fi.Size() != 0 {
		err = fmt.Errorf("%s has %d bytes that nobody can read", path, fi.Size())
	}
	return "", err
}

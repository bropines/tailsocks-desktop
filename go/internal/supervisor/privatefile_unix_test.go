//go:build !windows

package supervisor

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func checkPrivate(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode() != 0o600 {
		t.Errorf("%s: %v, %v", path, fi, err)
	}
}

func TestOnlyForUser(t *testing.T) {
	old := syscall.Umask(0)
	defer syscall.Umask(old)
	f, err := createPrivate(filepath.Join(t.TempDir(), "a"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	checkPrivate(t, f.Name())
	// As a file system that cannot store this would show it.
	for _, mode := range []os.FileMode{0o640, 0o604, 0o620} {
		if err := f.Chmod(mode); err != nil {
			t.Fatal(err)
		}
		if err := onlyForUser(f); err == nil {
			t.Errorf("%o was taken for private", mode)
		}
	}
}

//go:build !windows

package supervisor

import (
	"os"
	"path/filepath"
	"testing"
)

// unwritable makes it impossible to replace or delete the file.
func unwritable(t *testing.T, path string) (undo func()) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	undo = func() { os.Chmod(dir, 0o700) }
	t.Cleanup(undo)
	return undo
}

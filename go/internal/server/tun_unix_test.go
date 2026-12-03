//go:build !windows

package server

import (
	"os"
	"path/filepath"
	"testing"
)

// The real host looks only for files that the installation leaves behind.
func TestAnyThere(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "unit")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing")
	if got, err := anyThere([]string{missing, file}); !got || err != nil {
		t.Errorf("one is there: %v, %v", got, err)
	}
	if got, err := anyThere([]string{missing}); got || err != nil {
		t.Errorf("none is there: %v, %v", got, err)
	}
	// Nothing can be under a file, but that is not "missing" for certain.
	if got, err := anyThere([]string{filepath.Join(file, "x")}); got || err == nil {
		t.Errorf("not known: %v, %v", got, err)
	}
	if len(tunInstallPaths) == 0 {
		t.Error("nothing to look for")
	}
}

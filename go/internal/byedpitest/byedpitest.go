// Package byedpitest finds the real ByeDPI for tests.
package byedpitest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Program returns the full path of ciadpi: TAILSOCKS_CIADPI, or the one that
// scripts/build-byedpi.sh has built. Without it the test is NOT CHECKED. It is
// for packages in go/internal.
func Program(t *testing.T) string {
	t.Helper()
	own := os.Getenv("TAILSOCKS_CIADPI")
	path := own
	if path == "" {
		path = filepath.Join("..", "..", "..", "build", "bin", runtime.GOOS+"-"+runtime.GOARCH, "ciadpi")
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
	}
	path, err := filepath.Abs(path)
	if err == nil {
		_, err = os.Stat(path)
	}
	if err != nil && (own != "" || !os.IsNotExist(err)) {
		t.Fatal(err)
	}
	if err != nil {
		t.Skipf("NOT CHECKED with the real ByeDPI: %v. Run scripts/build-byedpi.sh or set TAILSOCKS_CIADPI", err)
	}
	return path
}

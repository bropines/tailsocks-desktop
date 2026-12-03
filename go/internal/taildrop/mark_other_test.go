//go:build !darwin

package taildrop

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func checkMark(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		return // there is none
	}
	b, err := os.ReadFile(path + ":Zone.Identifier")
	if err != nil || !strings.Contains(string(b), "ZoneId=3") {
		t.Errorf("%s has the mark %q, %v", path, b, err)
	}
}

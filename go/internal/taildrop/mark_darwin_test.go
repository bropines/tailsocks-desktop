package taildrop

import (
	"regexp"
	"testing"

	"golang.org/x/sys/unix"
)

func checkMark(t *testing.T, path string) {
	t.Helper()
	b := make([]byte, 200)
	n, err := unix.Getxattr(path, quarantine, b)
	if err != nil {
		t.Errorf("%s has no mark: %v", path, err)
	} else if !regexp.MustCompile(`^0081;[0-9a-f]{8};TailSocks;[0-9A-F]{8}(-[0-9A-F]{4}){3}-[0-9A-F]{12}$`).Match(b[:n]) {
		t.Errorf("%s has the mark %q", path, b[:n])
	}
}

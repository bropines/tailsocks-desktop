package tunmac

import (
	"path/filepath"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// The real Launch with a program and a log that cannot be opened. It starts
// nothing, so it needs no VM.
func TestLaunchStartsNothing(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing", "file")
	for name, c := range map[string]Command{
		"no program": {Path: missing, Log: filepath.Join(dir, "log")},
		"no log":     {Path: "/usr/bin/true", Log: missing},
	} {
		if _, err := NewHost().Launch(c); !tunservice.IsNotStarted(err) {
			t.Errorf("%s: %v, which does not say that it was not started", name, err)
		}
	}
}

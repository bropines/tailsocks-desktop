package taildrive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TestAFileIsNoEmptyFolder: a path that the user has typed can be a file.
// Taildrive's own code is on both sides.
func TestAFileIsNoEmptyFolder(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"a.txt": "one", "none.txt": ""} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, root := core(t, folder), []string{"me@example.com"}
	for _, name := range []string{"a.txt", "none.txt"} {
		l, err := c.List(t.Context(), root, []string{"nas", "docs", name}, nil, 10)
		var p *Problem
		if !errors.As(err, &p) || p.Code != protocol.DriveNotFolder {
			t.Errorf("%s: %+v, %v", name, l, err)
		}
	}
	if l, err := c.List(t.Context(), root, []string{"nas", "docs", "empty"}, nil, 10); err != nil || len(l.Entries) != 0 {
		t.Errorf("an empty folder: %+v, %v", l, err)
	}
	_, err := c.List(t.Context(), root, []string{"nas", "docs", "missing"}, nil, 10)
	var p *Problem
	if !errors.As(err, &p) || p.Code != protocol.DriveNotFound {
		t.Errorf("a missing one: %v", err)
	}
}

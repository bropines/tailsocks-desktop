package sharedfs

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/tailscale/xnet/webdav"
)

func TestReadOnlyRefusesWrites(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	r := ReadOnly(webdav.Dir(root))
	ctx := context.Background()
	if _, err := r.OpenFile(ctx, "file", os.O_WRONLY|os.O_TRUNC, 0600); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("open write: %v", err)
	}
	f, err := r.OpenFile(ctx, "file", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write([]byte("bad")); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("write: %v", err)
	}
	if err := r.RemoveAll(ctx, "file"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("remove: %v", err)
	}
	if err := r.Rename(ctx, "file", "other"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("rename: %v", err)
	}
	if err := r.Mkdir(ctx, "new", 0700); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("mkdir: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, "file"))
	if err != nil || string(b) != "safe" {
		t.Fatalf("content %q: %v", b, err)
	}
}

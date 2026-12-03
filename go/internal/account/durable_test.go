package account

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// A folder that cannot be synced is an error, and what was done is still said.
func TestDurable(t *testing.T) {
	defer func(f func(string) error) { syncFolder = f }(syncFolder)
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	var synced []string
	var syncErr error
	syncFolder = func(dir string) error {
		synced = append(synced, dir)
		return errors.Join(syncErr, syncDir(dir))
	}
	for n, want := range []error{nil, errors.New("not synced")} {
		synced, syncErr = nil, want
		text := string(rune('a' + n))
		replaced, err := WriteDurable(path, []byte(text))
		b, readErr := os.ReadFile(path)
		if !replaced || !errors.Is(err, want) || readErr != nil || string(b) != text || len(synced) != 1 || synced[0] != dir {
			t.Errorf("written: %v, %v, %q, %v, synced %q", replaced, err, b, readErr, synced)
		}
		synced = nil
		removed, err := RemoveDurable(path)
		if _, statErr := os.Stat(path); !removed || !errors.Is(err, want) || !errors.Is(statErr, fs.ErrNotExist) || len(synced) != 1 {
			t.Errorf("removed: %v, %v, %v, synced %q", removed, err, statErr, synced)
		}
	}
	syncErr = nil
	if replaced, err := WriteDurable(filepath.Join(dir, "none", "file"), nil); replaced || err == nil {
		t.Errorf("without its folder: %v, %v", replaced, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("something is left: %v, %v", left, err)
	}
}

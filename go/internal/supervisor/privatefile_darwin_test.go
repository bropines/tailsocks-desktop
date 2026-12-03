package supervisor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func chmodList(t *testing.T, entry, path string) {
	t.Helper()
	if out, err := exec.Command("/bin/chmod", "+a", entry, path).CombinedOutput(); err != nil {
		t.Fatalf("chmod +a %q: %v: %s", entry, err, out)
	}
}

// The bits alone do not show that others can read it. A list that a file gets
// from its folder is refused, and one that is only for the folder is not.
func TestPrivateFileWithAccessList(t *testing.T) {
	const list, hidden = "get an access list", "permission denied"
	for _, tt := range []struct {
		what    string
		entries []string
		refused string // a part of the reason, or "" if it is private
	}{
		{"none", nil, ""},
		{"only for the folder", []string{"everyone allow list"}, ""},
		{"inherited", []string{"everyone allow read,file_inherit"}, list},
		{"several", []string{"everyone allow read,file_inherit", "everyone deny writeextattr,file_inherit", "staff allow write,file_inherit"}, list},
		// macOS does not even let its owner ask about it.
		{"hidden", []string{"everyone allow read,file_inherit", "everyone deny readsecurity,file_inherit,only_inherit"}, hidden},
	} {
		t.Run(tt.what, func(t *testing.T) {
			dir := t.TempDir()
			for _, entry := range tt.entries {
				chmodList(t, entry, dir)
			}
			path := filepath.Join(dir, "a")
			f, err := createPrivate(path)
			if err == nil {
				f.Close()
			}
			if tt.refused == "" {
				if err != nil {
					t.Fatal(err)
				}
				checkPrivate(t, path)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.refused) {
				t.Errorf("others could read it, but the answer is %v", err)
			}
			if entries, err := os.ReadDir(dir); len(entries) > 0 || err != nil {
				t.Errorf("left: %v, %v", entries, err)
			}
			if tt.refused == hidden {
				return
			}
			// CONTROL: such a file has the right bits, so only the list is wrong.
			usual := filepath.Join(dir, "b")
			if err := os.WriteFile(usual, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			checkPrivate(t, usual)
		})
	}
}

// Somebody who may rename files in the folder can put another one at the path.
// The answer must be about the open file, in both directions.
func TestAccessListIsOfTheOpenFile(t *testing.T) {
	dir := t.TempDir()
	open := func(name string, list bool) *os.File {
		t.Helper()
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		if list {
			chmodList(t, "everyone allow read", path)
		}
		return f
	}
	readable, private := open("a", true), open("b", false)
	for _, names := range [][2]string{{"a", "c"}, {"b", "a"}, {"c", "b"}} {
		if err := os.Rename(filepath.Join(dir, names[0]), filepath.Join(dir, names[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := onlyForUser(readable); err == nil || !strings.Contains(err.Error(), "get an access list") {
		t.Errorf("the file at its old path is private, but the open one is not: %v", err)
	}
	if err := onlyForUser(private); err != nil {
		t.Errorf("the open one is private: %v", err)
	}
}

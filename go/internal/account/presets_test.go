package account

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPresets(t *testing.T) {
	root := t.TempDir()
	p := OpenPresets(root)
	if all, err := p.List(); len(all) != 0 || err != nil {
		t.Fatalf("a new folder: %d, %v", len(all), err)
	}
	for _, a := range [][3]string{
		{" work ", "http://me@proxy.lan:3128", "first-secret"},
		{"", "socks5://127.0.0.1:1080", ""},
	} {
		if err := p.Add(a[0], a[1], a[2]); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range [][3]string{
		{"a", "", ""},
		{"a", NoControlProxy, ""},
		{"a", "ftp://proxy.lan:3128", ""},
		{"a", "http://proxy.lan:3128", "the-secret"}, // without a user name
		{"a", "http://me:the-secret@proxy.lan:3128", ""},
	} {
		if err := p.Add(a[0], a[1], a[2]); err == nil || strings.Contains(err.Error(), "the-secret") {
			t.Errorf("Add(%q) gave %v", a[1], err)
		}
	}

	p = OpenPresets(root)
	all, err := p.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("%d presets, %v", len(all), err)
	}
	host, work := all[0], all[1]
	if host.Name != "127.0.0.1:1080" || host.Password != "" || host.ID == work.ID {
		t.Errorf("the one without a name is called %q", host.Name)
	}
	if work.Name != "work" || work.Proxy != "http://me@proxy.lan:3128" || work.Password != "first-secret" {
		t.Errorf("read back %q with %q", work.Name, work.Proxy)
	}
	if got, err := p.Get(work.ID); got != work || err != nil {
		t.Errorf("Get: %v", err)
	}
	if runtime.GOOS != "windows" { // there these bits say nothing
		for path, want := range map[string]fs.FileMode{p.dir: 0o700, filepath.Join(p.dir, work.ID+presetFile): 0o600} {
			if fi, err := os.Stat(path); err != nil {
				t.Error(err)
			} else if fi.Mode().Perm() != want {
				t.Errorf("%s: %v, want %v", path, fi.Mode(), want)
			}
		}
	}

	for _, id := range []string{"", "..", "../accounts", "other"} {
		if _, err := p.Get(id); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Get(%q): %v", id, err)
		}
		if err := p.Remove(id); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Remove(%q): %v", id, err)
		}
	}
	if err := p.Remove(work.ID); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(p.dir); len(files) != 1 {
		t.Errorf("after the removal there are %d files", len(files))
	}
	if all, err := p.List(); len(all) != 1 || all[0] != host || err != nil {
		t.Errorf("after the removal there are %d presets, %v", len(all), err)
	}
}

// One bad file hides no other preset, and what is in it is never shown.
func TestDamagedPreset(t *testing.T) {
	p := OpenPresets(t.TempDir())
	if err := p.Add("good", "http://proxy.lan:3128", ""); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(p.dir, "bad"+presetFile)
	for _, text := range []string{
		"", "{}", "null", `"the-secret"`, `the-secret`, `{"name":"x","proxy":1,"password":"the-secret"}`,
		`{"name":"x","proxy":"none"}`,
		`{"name":"","proxy":"http://proxy.lan:3128"}`,
		`{"name":"x","proxy":"http://me:the-secret@proxy.lan:3128"}`,
		`{"name":"x","proxy":"http://proxy.lan:3128","password":"the-secret"}`,
	} {
		if err := os.WriteFile(bad, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		all, err := p.List()
		if len(all) != 1 || all[0].Name != "good" {
			t.Fatalf("with %q there are %d presets", text, len(all))
		}
		if err == nil || !strings.Contains(err.Error(), bad) || strings.Contains(err.Error(), "the-secret") {
			t.Errorf("with %q the error is %v", text, err)
		}
		if _, err := p.Get(all[0].ID); err != nil {
			t.Errorf("the good one: %v", err)
		}
		if _, err := p.Get("bad"); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the bad one: %v", err)
		}
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}

	// What a crash left while it was saved, and a file of somebody else.
	left, other := filepath.Join(p.dir, ".tmp-1"), filepath.Join(p.dir, "notes.txt")
	for _, path := range []string{left, other} {
		if err := os.WriteFile(path, []byte("the-secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if all, err := p.List(); len(all) != 1 || err != nil {
		t.Errorf("%d presets, %v", len(all), err)
	}
	if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("half a file is still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error(err)
	}
}

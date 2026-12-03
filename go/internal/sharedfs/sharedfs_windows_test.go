package sharedfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Any user can make a junction. It is no symbolic link: Go does not resolve
// it, and only the handle says where it leads.
func TestDirNeverFollowsJunctions(t *testing.T) {
	for what, c := range map[string]struct{ to, name string }{
		"to the folder":     {"Library/Support/TailSocks", "/j/accounts/one/state"},
		"to a folder in it": {"Library/Support/TailSocks/accounts/one", "/j/state"},
		"to its parent":     {"Library/Support", "/j/TailSocks/accounts/one/state"},
		"to something new":  {"Library/Support/TailSocks/accounts", "/j/one/new"},
	} {
		p := newPlace(t)
		junction(t, filepath.Join(p.docs, "j"), filepath.Join(p.home, filepath.FromSlash(c.to)))
		dir := p.keep.Dir(ctx, p.docs)
		p.refused(dir, what, c.name)
		if err := dir.Mkdir(ctx, c.name+"x", 0o777); err == nil {
			t.Errorf("%s: a new folder", what)
		}
		if err := dir.Rename(ctx, "/a.txt", c.name); err == nil {
			t.Errorf("%s: replaced", what)
		}
		// Deleting a junction leaves what it leads to.
		if err := dir.RemoveAll(ctx, "/j"); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		p.unchanged(what)
	}
	p := newPlace(t)
	junction(t, filepath.Join(p.home, "Library", "j"), p.docs)
	if got, err := get(p.keep.Dir(ctx, filepath.Join(p.home, "Library")), "/j/a.txt"); got != "fine" {
		t.Errorf("another junction: %q, %v", got, err)
	}
}

func junction(t *testing.T, at, to string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, to).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func TestDirOtherNames(t *testing.T) {
	p := newPlace(t)
	const state = "/Library/Support/TailSocks/accounts/one/state"
	for what, name := range map[string]string{
		"its data": state + "::$DATA", "a stream of it": state + ":x", "a stream of the folder": "/Library/Support/TailSocks:x",
		"its index": "/Library/Support/TailSocks::$INDEX_ALLOCATION/accounts/one/state",
		"a dot":     "/Library/Support/TailSocks./accounts/one/state",
		"a space":   "/Library/Support/TailSocks /accounts/one/state",
	} {
		if got, err := get(p.fs, name); err == nil {
			t.Errorf("%s: %q", what, got)
		}
		if err := put(p.fs, name, "x"); err == nil {
			t.Errorf("%s: written", what)
		}
		p.unchanged(what)
	}

	if short := p.short(p.data); short != "" {
		p.refused(p.fs, "its short name", "/Library/Support/"+short+"/accounts/one/state")
	}
}

// short is the short name (8.3) of a folder, or nothing if it has none.
func (p *place) short(path string) string {
	p.t.Helper()
	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		p.t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) >= len(buf) {
		p.t.Fatalf("the short name: %d, %v", n, err)
	}
	short := filepath.Base(windows.UTF16ToString(buf[:n]))
	if strings.EqualFold(short, filepath.Base(path)) {
		p.t.Logf("NOT CHECKED: %s has no short name", filepath.Base(path))
		return ""
	}
	return short
}

// The check before a change uses os.Root, and the change itself os.Rename with
// the whole path. Windows must understand each name in the same way for both.
// Whether there is an error does not matter, as a name can also be of nothing.
func TestDirChangesNothingWithOtherNames(t *testing.T) {
	type name struct{ what, folder, name string } // folder has it, and ends with a slash
	var all []name
	p := newPlace(t)
	for _, f := range []struct{ in, name string }{
		{"/", "Library"}, {"/Library/", "Support"}, {"/Library/Support/", "TailSocks"},
		{"/Library/Support/TailSocks/", "accounts"},
	} {
		for _, end := range []string{
			"", ".", "..", "...", " ", "  ", " .", ". ", ". .", " ", ":", "::", "::$DATA", "::$INDEX_ALLOCATION",
			":$I30:$INDEX_ALLOCATION", "::$index_allocation", ".::$INDEX_ALLOCATION", "/", "/.", "/. ", "/./.",
		} {
			all = append(all,
				name{"the end " + end, f.in, f.name + end},
				name{"upper case and the end " + end, f.in, strings.ToUpper(f.name) + end})
		}
		if short := p.short(filepath.Join(p.home, filepath.FromSlash(f.in), f.name)); short != "" {
			for _, end := range []string{"", ".", " ", "::$INDEX_ALLOCATION"} {
				all = append(all, name{"a short name and the end " + end, f.in, short + end})
			}
		}
	}
	for _, n := range all {
		for what, do := range map[string]func(p *place, at string){
			"move":                  func(p *place, at string) { p.fs.Rename(ctx, at, "/docs/x") },
			"move to the same name": func(p *place, at string) { p.fs.Rename(ctx, at, n.folder+"moved") },
			"replace":               func(p *place, at string) { p.fs.Rename(ctx, "/docs", at) },
			"replace with a file":   func(p *place, at string) { p.fs.Rename(ctx, "/docs/a.txt", at) },
			"move into it":          func(p *place, at string) { p.fs.Rename(ctx, "/docs/a.txt", at+"/state") },
			"delete":                func(p *place, at string) { p.fs.RemoveAll(ctx, at) },
			"delete in it":          func(p *place, at string) { p.fs.RemoveAll(ctx, at+"/one") },
			"a new folder":          func(p *place, at string) { p.fs.Mkdir(ctx, at+"/accounts", 0o777) },
		} {
			p := newPlace(t)
			do(p, n.folder+n.name)
			p.unchanged(n.folder + n.name + ": " + n.what + ": " + what)
		}
	}
}

// A junction on the way to a data folder is like a link.
func TestOthersCannotMoveAJunctionOnTheWay(t *testing.T) {
	for what, do := range map[string]func(p *place) error{
		"move":      func(p *place) error { return p.fs.Rename(ctx, "/way/j", "/docs/j") },
		"move it":   func(p *place) error { return p.fs.Rename(ctx, "/way", "/docs/way") },
		"delete":    func(p *place) error { return p.fs.RemoveAll(ctx, "/way/j") },
		"delete it": func(p *place) error { return p.fs.RemoveAll(ctx, "/way") },
	} {
		p := newPlace(t)
		for _, dir := range []string{"root", "way"} {
			if err := os.Mkdir(filepath.Join(p.home, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		junction(t, filepath.Join(p.home, "way", "j"), filepath.Dir(p.data))
		p.keep = NewKeep(filepath.Join(p.home, "root"), filepath.Join(p.home, "way", "j", "TailSocks"))
		p.fs = p.keep.Dir(ctx, p.home)
		if do(p) == nil {
			t.Errorf("%s: no error", what)
		}
		p.refused(p.fs, what, "/Library/Support/TailSocks/accounts/one/state")
		p.refused(p.fs, what, "/way/j/TailSocks/accounts/one/state")
	}
}

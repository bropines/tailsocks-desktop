package sharedfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// newOther is a place with another --root. Its default data folder is the one
// with the secret, and a link on the way to it can be reached: "settings" in
// the folder "way".
func newOther(t *testing.T) *place {
	t.Helper()
	p := newPlace(t)
	root := filepath.Join(p.home, "root")
	for _, dir := range []string{root, filepath.Join(p.home, "way")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p.link(filepath.Join("..", "Library", "Support"), filepath.Join(p.home, "way", "settings"))
	p.keep = NewKeep(root, filepath.Join(p.home, "way", "settings", filepath.Base(p.data)))
	if err := p.keep.Check(); err != nil {
		t.Fatal(err)
	}
	p.fs = p.keep.Dir(ctx, p.home)
	return p
}

// What others can do with the link, and with the folder that it is in.
func TestOthersCannotMoveTheWay(t *testing.T) {
	for what, do := range map[string]func(p *place) error{
		"move the link":         func(p *place) error { return p.fs.Rename(ctx, "/way/settings", "/docs/l") },
		"move its folder":       func(p *place) error { return p.fs.Rename(ctx, "/way", "/docs/way") },
		"replace the link":      func(p *place) error { return p.fs.Rename(ctx, "/docs/a.txt", "/way/settings") },
		"replace its folder":    func(p *place) error { return p.fs.Rename(ctx, "/docs", "/way") },
		"delete the link":       func(p *place) error { return p.fs.RemoveAll(ctx, "/way/settings") },
		"delete its folder":     func(p *place) error { return p.fs.RemoveAll(ctx, "/way") },
		"move the real folder":  func(p *place) error { return p.fs.Rename(ctx, "/Library", "/docs/x") },
		"delete what is inside": func(p *place) error { return p.fs.RemoveAll(ctx, "/way/settings/TailSocks") },
	} {
		p := newOther(t)
		if do(p) == nil {
			t.Errorf("%s: no error", what)
		}
		p.unchanged(what)
		if _, err := os.Stat(p.keep.paths[1]); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		p.refused(p.fs, what, "/Library/Support/TailSocks/accounts/one/state")
		p.refused(p.fs, what, "/way/settings/TailSocks/accounts/one/state")
	}

	// Other links can still be moved, also next to it.
	p := newOther(t)
	p.link("../docs", filepath.Join(p.home, "way", "other"))
	if err := p.fs.Rename(ctx, "/way/other", "/way/l"); err != nil {
		t.Error(err)
	}
	if got, err := get(p.fs, "/way/l/a.txt"); got != "fine" {
		t.Errorf("%q, %v", got, err)
	}
}

// It is still the same folder if this user has moved the link to it.
func TestKeepsTheFolderWithoutItsPath(t *testing.T) {
	p := newOther(t)
	if err := os.Rename(filepath.Join(p.home, "way", "settings"), filepath.Join(p.docs, "l")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.keep.paths[1]); err == nil {
		t.Fatal("the path still leads there, so this shows nothing")
	}
	p.refused(p.fs, "its own name", "/Library/Support/TailSocks/accounts/one/state")
	p.refused(p.fs, "the moved link", "/docs/l/TailSocks/accounts/one/state")
	if err := p.fs.RemoveAll(ctx, "/Library"); err == nil {
		t.Error("deleted")
	}
	p.unchanged("after the delete")
	if got, err := get(p.fs, "/docs/a.txt"); got != "fine" || p.keep.Check() != nil {
		t.Errorf("something else: %q, %v, %v", got, err, p.keep.Check())
	}

	// If it is moved itself, nobody can say what it is in.
	for what, change := range map[string]func(p *place) error{
		"moved":      func(p *place) error { return os.Rename(p.data, filepath.Join(p.home, "away")) },
		"its parent": func(p *place) error { return os.Rename(filepath.Dir(p.data), filepath.Join(p.home, "away")) },
		"replaced": func(p *place) error {
			return errors.Join(os.Rename(p.data, filepath.Join(p.home, "away")), os.Mkdir(p.data, 0o700))
		},
	} {
		p := newOther(t)
		if err := change(p); err != nil {
			t.Fatal(err)
		}
		if err := p.keep.Check(); !errors.Is(err, errMoved) {
			t.Errorf("%s: %v", what, err)
		}
		for _, name := range []string{"/docs/a.txt", "/away/accounts/one/state", "/away/TailSocks/accounts/one/state"} {
			if got, err := get(p.fs, name); err == nil {
				t.Errorf("%s: %s: %q", what, name, got)
			}
		}
		if err := p.fs.RemoveAll(ctx, "/away"); err == nil {
			t.Errorf("%s: deleted", what)
		}
	}
}

// Another TailSocks can make the default folder at any time.
func TestKeepsAFolderFromWhenItIsThere(t *testing.T) {
	p := newPlace(t)
	p.write(filepath.Join(p.home, "real", "state"), "not a secret")
	at := filepath.Join(p.home, "later")
	p.keep = NewKeep(p.data, at)
	p.fs = p.keep.Dir(ctx, p.home)
	// The second one finds in seen that the folder is outside.
	for range 2 {
		if got, err := get(p.fs, "/real/state"); got != "not a secret" {
			t.Fatalf("%q, %v", got, err)
		}
	}
	p.link("real", at)
	for _, name := range []string{"/real/state", "/later/state"} {
		if got, err := get(p.fs, name); err == nil {
			t.Errorf("%s: %q", name, got)
		}
	}
	if err := p.fs.Rename(ctx, "/real", "/docs/real"); err == nil {
		t.Error("it can be moved")
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if got, err := get(p.fs, "/real/state"); err == nil {
		t.Errorf("without its path: %q", got)
	}
}

// Only a folder that is not there can be left out.
func TestKeepsNothingThatItCannotFind(t *testing.T) {
	p := newPlace(t)
	loop := filepath.Join(p.home, "loop")
	p.link("loop", loop)
	for what, path := range map[string]string{"a loop": loop, "in a loop": filepath.Join(loop, "TailSocks")} {
		keep := NewKeep(p.data, path)
		if err := keep.Check(); err == nil {
			t.Errorf("%s: no error", what)
		}
		if got, err := get(keep.Dir(ctx, p.docs), "/a.txt"); err == nil {
			t.Errorf("%s: served %q", what, got)
		}
	}
	p.link(filepath.Join(p.home, "unplugged"), filepath.Join(p.home, "l"))
	keep := NewKeep(p.data, filepath.Join(p.home, "l"))
	if err := keep.Check(); err != nil {
		t.Errorf("a link to nothing: %v", err)
	}
	if err := keep.Dir(ctx, p.home).Rename(ctx, "/l", "/docs/l"); err == nil {
		t.Error("a link to nothing that is there later was moved")
	}
}

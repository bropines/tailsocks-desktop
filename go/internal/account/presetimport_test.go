package account

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
)

const presetProxy = "http://me@proxy.lan:3128"

// values are the presets without their random IDs.
func values(all []Preset) (out []string) {
	for _, p := range all {
		out = append(out, p.Name+" "+p.Proxy+" "+p.Password)
	}
	return out
}

func mustList(t *testing.T, p *Presets) []Preset {
	t.Helper()
	all, err := p.List()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// importCase has two presets here, and changes that replace one and add two.
func importCase(t *testing.T) (p *Presets, run func() (warning, err error), old, after []string) {
	t.Helper()
	p = OpenPresets(t.TempDir())
	for _, name := range []string{"keep", "replace"} {
		if err := p.Add(name, presetProxy, "old-secret"); err != nil {
			t.Fatal(err)
		}
	}
	old = []string{"keep " + presetProxy + " old-secret", "replace " + presetProxy + " old-secret"}
	after = []string{"add " + presetProxy + " new-secret", "keep " + presetProxy + " old-secret", "more " + presetProxy + " new-secret", "replace " + presetProxy + " new-secret"}
	if got := values(mustList(t, p)); !slices.Equal(got, old) {
		t.Fatalf("before: %q", got)
	}
	return p, func() (error, error) {
		return p.Import(func(now []Preset) ([]PresetChange, error) {
			changed := func(name, replaces string) PresetChange {
				return PresetChange{Preset{Name: name, Proxy: presetProxy, Password: "new-secret"}, replaces}
			}
			return []PresetChange{changed("replace", now[1].ID), changed("add", ""), changed("more", "")}, nil
		})
	}, old, after
}

func atPresetStep(t *testing.T, f func(step string) error) {
	before := presetStep
	t.Cleanup(func() { presetStep = before })
	presetStep = f
}

func copyPresets(t *testing.T, p *Presets) *Presets {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "proxy-presets"), os.DirFS(p.dir)); err != nil {
		t.Fatal(err)
	}
	return OpenPresets(root)
}

// onlyPresets says if anything else is left, which may have a password.
func onlyPresets(t *testing.T, p *Presets, count int) {
	t.Helper()
	files, err := os.ReadDir(p.dir)
	if err != nil || len(files) != count {
		t.Errorf("there are %v, %v", files, err)
	}
	for _, f := range files {
		if filepath.Ext(f.Name()) != presetFile {
			t.Errorf("%s is left", f.Name())
		}
	}
}

// Each step with its place: 3 writes, the note, 3 renames, 1 deletion, and the
// end of the note.
var presetSteps = []string{"write", "write", "write", "note", "rename", "rename", "rename", "delete", "clean"}

// A crash before any step leaves all old or all new presets.
func TestImportPresetsAfterACrash(t *testing.T) {
	p, run, old, after := importCase(t)
	var steps []string
	var crashes []*Presets
	atPresetStep(t, func(step string) error {
		steps, crashes = append(steps, step), append(crashes, copyPresets(t, p))
		return nil
	})
	if warning, err := run(); warning != nil || err != nil {
		t.Fatalf("%v, %v", warning, err)
	}
	if !slices.Equal(steps, presetSteps) {
		t.Fatalf("the steps are %q", steps)
	}
	presetStep = func(string) error { return nil }
	for n, crashed := range append(crashes, p) {
		want := after
		if n <= slices.Index(presetSteps, "note") {
			want = old
		}
		if got := values(mustList(t, crashed)); !slices.Equal(got, want) {
			t.Errorf("before step %d: %q", n, got)
		}
		onlyPresets(t, crashed, len(want))
	}
}

// An error says that nothing changed, and a warning that all of it did. That
// is so at once, for the next layer, and while the same step still fails.
func TestImportPresetsWithAnError(t *testing.T) {
	integ.Need(t)
	full := errors.New("the disk is full")
	for n, name := range presetSteps {
		p, run, old, after := importCase(t)
		at := 0
		atPresetStep(t, func(string) error {
			if at++; at == n+1 {
				return full
			}
			return nil
		})
		warning, err := run()
		want := after
		if n <= slices.Index(presetSteps, "note") {
			want = old
			if warning != nil || !errors.Is(err, full) || errors.Is(err, ErrPresetsUnknown) {
				t.Errorf("%d %s: %v, %v", n, name, warning, err)
			}
			onlyPresets(t, p, len(old))
		} else if err != nil || !errors.Is(warning, full) {
			t.Errorf("%d %s: %v, %v", n, name, warning, err)
		}
		presetStep = func(step string) error {
			if step == name {
				return full
			}
			return nil
		}
		all, err := p.List()
		if got := values(all); !slices.Equal(got, want) {
			t.Errorf("%d %s: %q", n, name, got)
		}
		if len(want) == len(after) {
			if !errors.Is(err, full) {
				t.Errorf("%d %s: it is not said that something is left: %v", n, name, err)
			}
			if p.Remove(all[0].ID) == nil {
				t.Errorf("%d %s: removed although the import is not finished", n, name)
			}
			if got, err := p.Get(all[0].ID); got != all[0] || err != nil {
				t.Errorf("%d %s: cannot be used: %v", n, name, err)
			}
		}
		presetStep = func(string) error { return nil }
		if got := values(mustList(t, OpenPresets(filepath.Dir(p.dir)))); !slices.Equal(got, want) {
			t.Errorf("%d %s: the next layer has %q", n, name, got)
		}
		onlyPresets(t, p, len(want))
	}
}

// The note is there, but it is not certain that it is on the disk: the import
// has happened, and the old ones can still come back with a power cut.
func TestImportPresetsWithAnUncertainNote(t *testing.T) {
	p, run, old, after := importCase(t)
	sync := syncFolder
	t.Cleanup(func() { syncFolder = sync })
	failed := errors.New("no sync")
	atPresetStep(t, func(step string) error {
		if step == "note" {
			syncFolder = func(string) error { return failed }
		}
		return nil
	})
	if warning, err := run(); err != nil || !errors.Is(warning, failed) {
		t.Fatalf("%v, %v", warning, err)
	}
	all, err := p.List()
	if got := values(all); !slices.Equal(got, after) || !errors.Is(err, failed) {
		t.Errorf("%q, %v", got, err)
	}
	// The power cut, also after that look. Nothing is mixed.
	without := copyPresets(t, p)
	if err := os.Remove(filepath.Join(without.dir, importFile)); err != nil {
		t.Fatal(err)
	}
	syncFolder = sync
	if got := values(mustList(t, without)); !slices.Equal(got, old) {
		t.Errorf("without the note there are %q", got)
	}
	if got := values(mustList(t, p)); !slices.Equal(got, after) {
		t.Errorf("later there are %q", got)
	}
	onlyPresets(t, p, len(after))
}

func TestImportPresetsRefuses(t *testing.T) {
	p, _, old, _ := importCase(t)
	id := mustList(t, p)[0].ID
	good := Preset{Name: "a", Proxy: presetProxy, Password: "marker"}
	for what, changes := range map[string][]PresetChange{
		"gone":           {{good, "gone"}},
		"twice":          {{good, id}, {good, id}},
		"no name":        {{Preset{Proxy: presetProxy}, ""}},
		"another form":   {{Preset{Name: " a", Proxy: presetProxy}, ""}},
		"no address":     {{Preset{Name: "a"}, ""}},
		"password there": {{Preset{Name: "a", Proxy: "http://me:marker@proxy.lan:1"}, ""}},
	} {
		_, err := p.Import(func([]Preset) ([]PresetChange, error) { return changes, nil })
		if err == nil || strings.Contains(err.Error(), "marker") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := os.WriteFile(filepath.Join(p.dir, "broken"+presetFile), []byte("marker"), 0o600); err != nil {
		t.Fatal(err)
	}
	never := func([]Preset) ([]PresetChange, error) { t.Error("asked"); return nil, nil }
	if _, err := p.Import(never); err == nil || strings.Contains(err.Error(), "marker") {
		t.Errorf("with one that cannot be read: %v", err)
	}
	if err := os.Remove(filepath.Join(p.dir, "broken"+presetFile)); err != nil {
		t.Fatal(err)
	}
	if got := values(mustList(t, p)); !slices.Equal(got, old) {
		t.Errorf("there are %q", got)
	}

	// Nobody knows what such a note wanted, so nothing is used or deleted.
	for _, note := range []string{"marker", `{"add":[],"remove":["../marker"]}`, `{"add":[""],"remove":[]}`} {
		path := filepath.Join(p.dir, importFile)
		if err := os.WriteFile(path, []byte(note), 0o600); err != nil {
			t.Fatal(err)
		}
		all, err := p.List()
		if len(all) != 0 || err == nil || strings.Contains(err.Error(), "marker") {
			t.Errorf("%s: %d, %v", note, len(all), err)
		}
		if _, err := p.Import(never); err == nil {
			t.Errorf("%s: imported", note)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if got := values(mustList(t, p)); !slices.Equal(got, old) {
		t.Errorf("there are %q", got)
	}

	// A leftover that cannot be removed is reported, not ignored.
	left := filepath.Join(p.dir, "left"+presetFile+stagedFile)
	if err := os.MkdirAll(filepath.Join(left, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if all, err := p.List(); err == nil || len(all) != len(old) {
		t.Errorf("leftover not reported: %d, %v", len(all), err)
	}
	if err := os.RemoveAll(left); err != nil {
		t.Fatal(err)
	}
}

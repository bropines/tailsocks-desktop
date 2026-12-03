package account

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// An import of presets has one moment at which it happens: when its note gets
// its name. Before that, the new presets are in files that nobody reads, and
// what is left of them is deleted. From then on only the new presets are there
// for everybody, even if some files still have to be renamed or deleted: the
// note says which, and each later look tries that again.

const (
	importFile  = "import.note"
	stagedFile  = ".staged"
	deletedFile = ".deleted" // see removeDurable
)

// ErrPresetsUnknown means that nobody knows whether an import happened. The
// next look at the presets finds out.
var ErrPresetsUnknown = errors.New("it is not known whether the saved proxies were imported")

// presetStep is called before each step of an import. Tests fail there, and
// look at what a crash would leave.
var presetStep = func(string) error { return nil }

// PresetChange is a new preset. Replaces is the ID of the one that it takes
// the place of, or "".
type PresetChange struct {
	Preset   Preset
	Replaces string
}

type importNote struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// CheckPreset says whether a preset can be one. Its error never has a value.
func CheckPreset(name, proxy, password string) error {
	if stored, err := CheckName(name); err != nil || stored != name {
		return errors.New("its name is not as TailSocks stores it")
	}
	if address, _, err := ParseControlProxy(proxy); err != nil || address != proxy {
		return errors.New("its address is not as TailSocks stores it")
	}
	p := Preset{Name: name, Proxy: proxy, Password: password}
	return p.check()
}

// isPresetID is strict: files with these names get renamed and deleted.
func isPresetID(id string) bool {
	return id != "" && filepath.Base(id) == id && filepath.IsLocal(id) && !strings.ContainsAny(id, `/\:`)
}

// readNote returns nil if there is none.
func (p *Presets) readNote() (*importNote, error) {
	path := filepath.Join(p.dir, importFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var n importNote
	if json.Unmarshal(b, &n) != nil || slices.ContainsFunc(slices.Concat(n.Add, n.Remove), func(id string) bool { return !isPresetID(id) }) {
		return nil, fmt.Errorf("%s is damaged, so it is not known which saved proxies there are. Nothing was changed", path)
	}
	return &n, nil
}

// finish does what is left of an import that has happened. With an error,
// look at the note that it returns. It needs mu.
func (p *Presets) finish() (*importNote, error) {
	n, err := p.readNote()
	if n == nil || err != nil {
		return n, err
	}
	// Again, because a power cut must not take the note away when some of
	// this is already done: that would be a mix of both.
	b, err := json.Marshal(n)
	if err == nil {
		_, err = WriteDurable(filepath.Join(p.dir, importFile), b)
	}
	if err != nil {
		return n, err
	}
	for _, id := range n.Add {
		path := filepath.Join(p.dir, id+presetFile)
		if err = presetStep("rename"); err == nil {
			err = renameDurable(path+stagedFile, path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // an earlier try has done it
			return n, err
		}
	}
	if err := syncFolder(p.dir); err != nil {
		return n, err
	}
	for _, id := range n.Remove {
		if err = presetStep("delete"); err == nil {
			_, err = RemoveDurable(filepath.Join(p.dir, id+presetFile))
		}
		if err != nil {
			return n, err
		}
	}
	if err = presetStep("clean"); err == nil {
		_, err = RemoveDurable(filepath.Join(p.dir, importFile))
	}
	if err != nil {
		return n, err
	}
	return nil, nil
}

// Import makes all changes or none. decide gets the presets that there are,
// and no other change happens meanwhile. After an error nothing has changed,
// except for [ErrPresetsUnknown]. warning is what did not work after the
// change: everybody already gets only the new presets.
func (p *Presets) Import(decide func(now []Preset) ([]PresetChange, error)) (warning, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.finish(); err != nil {
		return nil, fmt.Errorf("an earlier import of saved proxies is not finished: %w", err)
	}
	now, err := p.list()
	if err != nil {
		return nil, err // what cannot be read cannot be compared
	}
	changes, err := decide(now)
	if err != nil || len(changes) == 0 {
		return nil, err
	}
	var n importNote
	for _, c := range changes {
		if err := CheckPreset(c.Preset.Name, c.Preset.Proxy, c.Preset.Password); err != nil {
			return nil, fmt.Errorf("a saved proxy cannot be imported: %w", err)
		}
		if c.Replaces != "" {
			if !slices.ContainsFunc(now, func(p Preset) bool { return p.ID == c.Replaces }) || slices.Contains(n.Remove, c.Replaces) {
				return nil, errors.New("a saved proxy that would be replaced is not there, or is replaced twice")
			}
			n.Remove = append(n.Remove, c.Replaces)
		}
	}
	if err := os.MkdirAll(p.dir, 0o700); err != nil {
		return nil, err
	}
	if err := syncFolder(filepath.Dir(p.dir)); err != nil {
		return nil, err
	}
	if err := p.stage(changes, &n); err != nil {
		return nil, errors.Join(err, p.unstage(n.Add))
	}
	replaced, err := false, presetStep("note")
	if err == nil {
		var b []byte
		if b, err = json.Marshal(n); err == nil {
			replaced, err = WriteDurable(filepath.Join(p.dir, importFile), b)
		}
	}
	if err != nil && !replaced {
		// Only without the note it is certain that nothing happened.
		if _, gone := RemoveDurable(filepath.Join(p.dir, importFile)); gone != nil {
			return nil, fmt.Errorf("%w: %w", ErrPresetsUnknown, errors.Join(err, gone))
		}
		return nil, errors.Join(err, p.unstage(n.Add))
	}
	if err != nil {
		// It is there, but a power cut could still undo it. So nothing that it
		// needs is deleted before a later look.
		return err, nil
	}
	_, warning = p.finish()
	return warning, nil
}

// stage writes the new presets where nobody reads them.
func (p *Presets) stage(changes []PresetChange, n *importNote) error {
	for _, c := range changes {
		b, err := json.Marshal(c.Preset)
		if err != nil {
			return errors.New("a saved proxy cannot be imported")
		}
		id := strings.ToLower(rand.Text())
		n.Add = append(n.Add, id)
		if err := presetStep("write"); err != nil {
			return err
		}
		if _, err := WriteDurable(filepath.Join(p.dir, id+presetFile+stagedFile), b); err != nil {
			return err
		}
	}
	return nil
}

// unstage deletes them again. What stays is deleted by the next look.
func (p *Presets) unstage(ids []string) error {
	var errs []error
	for _, id := range ids {
		if err := os.Remove(filepath.Join(p.dir, id+presetFile+stagedFile)); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

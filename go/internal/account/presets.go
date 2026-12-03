package account

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Preset is a proxy for control servers that can be used for any account. It
// may have a password, so never print one.
type Preset struct {
	ID       string `json:"-"` // also the name of its file
	Name     string `json:"name"`
	Proxy    string `json:"proxy"` // from ParseControlProxy
	Password string `json:"password,omitempty"`
}

// Presets keeps every preset with its password in a file of its own, which
// only the user can read, like the passwords of the accounts. So a preset is
// always whole, and no list elsewhere can differ from the files.
type Presets struct {
	dir string
	mu  sync.Mutex
}

const presetFile = ".json"

func OpenPresets(root string) *Presets {
	return &Presets{dir: filepath.Join(root, "proxy-presets")}
}

// List returns the presets that can be read, also together with an error
// about the others. An error never repeats what is in a file.
func (p *Presets) List() ([]Preset, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.list()
}

func (p *Presets) list() (all []Preset, err error) {
	if _, err := os.Stat(p.dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var note importNote // what is not done yet of an import that has happened
	n, err := p.finish()
	if err != nil && n == nil {
		return nil, err
	}
	errs := []error{err}
	if n != nil {
		note = *n
	}
	files, err := os.ReadDir(p.dir)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		path := filepath.Join(p.dir, f.Name())
		name, staged := strings.CutSuffix(f.Name(), stagedFile)
		id, ok := strings.CutSuffix(name, presetFile)
		imported := staged && ok && slices.Contains(note.Add, id)
		if strings.HasPrefix(name, ".tmp-") || strings.HasSuffix(name, deletedFile) || staged && !imported {
			// A crash left it, and it may have a password.
			errs = append(errs, os.Remove(path))
			continue
		}
		if !ok || slices.Contains(note.Remove, id) {
			continue // not ours, or replaced
		}
		preset, err := readPreset(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		preset.ID = id
		all = append(all, preset)
	}
	slices.SortFunc(all, func(a, b Preset) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	return all, errors.Join(errs...)
}

func readPreset(path string) (Preset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Preset{}, err
	}
	var p Preset
	if json.Unmarshal(b, &p) != nil { // its error may show a part of the file
		return Preset{}, fmt.Errorf("%s is damaged; delete it and save the preset again", path)
	}
	if err := p.check(); err != nil {
		return Preset{}, fmt.Errorf("%s cannot be used; delete it and save the preset again: %w", path, err)
	}
	return p, nil
}

func (p *Preset) check() error {
	address, password, err := ParseControlProxy(p.Proxy)
	switch {
	case err != nil:
		return err
	case address == "" || address == NoControlProxy:
		return errors.New("it has no address of a proxy")
	case address != p.Proxy || password != "":
		return errors.New("its address has another form")
	}
	if _, err := CheckName(p.Name); err != nil {
		return errors.New("it has no name")
	}
	return CheckControlProxyPassword(p.Proxy, p.Password)
}

// Get returns a preset with its password.
func (p *Presets) Get(id string) (Preset, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.get(id)
}

func (p *Presets) get(id string) (Preset, error) {
	all, err := p.list()
	for _, preset := range all {
		if preset.ID == id {
			return preset, nil // another one may be damaged
		}
	}
	return Preset{}, cmp.Or(err, error(fs.ErrNotExist))
}

// Add saves a new preset. The values are those that an account has stored.
// Without a name it is called like the proxy's host and port.
func (p *Presets) Add(name, proxy, password string) error {
	u, err := url.Parse(proxy)
	if err != nil {
		return errors.New("the proxy's address is not valid")
	}
	preset := Preset{Name: cmp.Or(strings.TrimSpace(name), u.Host), Proxy: proxy, Password: password}
	if err := preset.check(); err != nil {
		return fmt.Errorf("the preset cannot be saved: %w", err)
	}
	b, err := json.Marshal(preset)
	if err != nil {
		return errors.New("the preset cannot be saved")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(p.dir, 0o700); err != nil {
		return err
	}
	return WriteFile(filepath.Join(p.dir, strings.ToLower(rand.Text())+presetFile), b)
}

// Remove deletes a preset with its password. The accounts that use the same
// proxy have their own copy.
func (p *Presets) Remove(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.get(id); err != nil {
		return err
	}
	if _, err := p.finish(); err != nil {
		return fmt.Errorf("an earlier import of saved proxies is not finished: %w", err)
	}
	return os.Remove(filepath.Join(p.dir, id+presetFile))
}

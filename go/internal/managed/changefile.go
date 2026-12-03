package managed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// record is what is needed to undo a change. It is on the disk before the
// change is made. It has its own file: the one of the pairings may be emptied
// or deleted, so that no removed pairing comes back, and an undo must not go
// with it.
type record struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Key     string `json:"key"`
	Right   string `json:"right"`
	Old     Value  `json:"old"`
	New     Value  `json:"new"`
	// Label is New for the journal, with the name of an exit node.
	Label string `json:"label,omitempty"`
	// Before is the last value of a device that changes the same thing again,
	// until that is done.
	Before      *Value `json:"before,omitempty"`
	BeforeRight string `json:"beforeRight,omitempty"`
	// Instead is what tailscaled has set although it was asked for another.
	Instead *Value `json:"instead,omitempty"`
	// Made says that tailscaled has set New. Until then, another value is not
	// certainly the user's.
	Made bool `json:"made,omitempty"`
	// Undoing is from before the undo is written until it was checked.
	Undoing bool `json:"undoing,omitempty"`
	// Profile is the one of tailscaled that has these values, and Identity
	// who it was signed in as.
	Profile  string   `json:"profile"`
	Identity Identity `json:"identity,omitzero"`
	// Switch and Around are from before the first change. An older record has
	// neither Identity nor Around, so they are not known.
	Switch Switch  `json:"killSwitch"`
	Around *Around `json:"around,omitempty"`
	Node   string  `json:"nodeId"`
	Name   string  `json:"name,omitempty"`
	Class  string  `json:"class"`
	Hash   string  `json:"tokenSha256"`
}

// ours says whether a value comes from the device that made the change. Any
// other one is the user's.
func (r *record) ours(v Value) bool {
	return same(v, r.New) || r.Before != nil && same(v, *r.Before) || r.Instead != nil && same(v, *r.Instead)
}

func (r *record) whole() error {
	switch {
	case r.Version != storeVersion:
		return fmt.Errorf("its version is %d, not %d", r.Version, storeVersion)
	case r.ID == "" || r.Key == "" || r.Profile == "" || !remote.IsNodeID(r.Node) ||
		r.Switch < SwitchUnknown || r.Switch > SwitchOn:
		return errors.New("it is not whole")
	}
	return nil
}

// hasAll is for what would mean something if it was left out: no exit node,
// or that nothing was open or blocked. Without "around" none of it is known,
// and the rules are careful with that.
func hasAll(b []byte) error {
	var r struct {
		Old, New *Value
		Around   *struct {
			Exit                                 *Value
			LAN, Routes, DNS, Shields, Connector *bool
			Nets, Protection                     *string
		}
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	if r.Old == nil || r.New == nil {
		return errors.New("a value is missing")
	}
	if a := r.Around; a != nil && (a.Exit == nil || a.LAN == nil || a.Routes == nil || a.DNS == nil || a.Shields == nil ||
		a.Connector == nil || a.Nets == nil || a.Protection == nil) {
		return errors.New("a part of what was around the change is missing")
	}
	return nil
}

// readRecord returns nil if there is none.
func readRecord(path string) (*record, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(b) == 0 { // see eraseFile
		return nil, nil
	}
	r := new(record)
	if err == nil {
		err = json.Unmarshal(b, r)
	}
	if err == nil {
		err = errors.Join(r.whole(), hasAll(b))
	}
	if err != nil {
		return nil, err
	}
	r.Name = remote.Clean(r.Name, maxName)
	return r, nil
}

func writeFile(path string, r *record) error {
	b, err := json.MarshalIndent(r, "", "\t")
	if err == nil {
		err = account.WriteFile(path, b)
	}
	if err == nil {
		err = syncDir(path)
	}
	return err
}

// syncDir also makes the new name of a file durable. Windows has no way for
// that.
func syncDir(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// eraseFile empties the file if it cannot be deleted.
func eraseFile(path string) error {
	err := os.Remove(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err == nil:
		syncDir(path) // without it, only a power cut can bring it back
		return nil
	}
	f, openErr := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if openErr != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

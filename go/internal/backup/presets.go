package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const maxPresets = 200

// Preset is a saved proxy. It has a password, so never print one.
type Preset struct {
	Name     string `json:"name"`
	Proxy    string `json:"proxy"`
	Password string `json:"password"`
}

// PresetsOf leaves out what is there twice with everything the same.
func PresetsOf(all []account.Preset) (out []Preset) {
	for _, p := range all {
		if saved := (Preset{p.Name, p.Proxy, p.Password}); !slices.Contains(out, saved) {
			out = append(out, saved)
		}
	}
	return out
}

func checkPresets(all []Preset) error {
	if len(all) > maxPresets {
		return fmt.Errorf("it has more than %d saved proxies", maxPresets)
	}
	for n, p := range all {
		err := account.CheckPreset(p.Name, p.Proxy, p.Password)
		for _, text := range []string{p.Name, p.Proxy, p.Password} {
			if len(text) > maxText {
				err = errors.New("a text is too long")
			} else if hasKey(text) {
				err = errors.New("it has something that looks like a key. Keys never belong into a backup")
			}
		}
		if err == nil && slices.Contains(all[:n], p) {
			err = errors.New("it is there twice")
		}
		if err != nil {
			return fmt.Errorf("saved proxy %d: %w", n+1, err)
		}
	}
	return nil
}

// presetAddress is what can be shown.
func presetAddress(proxy string) (out string) {
	json.Unmarshal(withoutUser(proxy), &out)
	return out
}

// PresetChanges says what an import of each saved proxy would do. The result
// has no user name and no password.
func PresetChanges(now []account.Preset, saved []Preset) (out []protocol.BackupPreset) {
	for _, p := range saved {
		address := presetAddress(p.Proxy)
		c := protocol.BackupPreset{
			Name: p.Name, Proxy: address, Login: p.Password != "" || proxyUser(p.Proxy) != "", Action: protocol.BackupPresetAdd,
		}
		var sameName []account.Preset
		for _, here := range now {
			if here.Name == p.Name {
				sameName = append(sameName, here)
			}
			if presetAddress(here.Proxy) == address && c.Here == "" {
				c.Here = here.Name
			}
		}
		inFile := 0
		for _, other := range saved {
			if other.Name == p.Name {
				inFile++
			}
		}
		same := slices.IndexFunc(now, func(here account.Preset) bool { return here.Proxy == p.Proxy && here.Password == p.Password })
		switch {
		case same >= 0: // perhaps with another name
			c.Action, c.Here = protocol.BackupPresetSame, now[same].Name
		case len(sameName) > 1 || len(sameName) == 1 && inFile > 1:
			c.Action = protocol.BackupPresetSeveral
		case len(sameName) == 1:
			c.Action, c.Now = protocol.BackupPresetReplace, presetAddress(sameName[0].Proxy)
		}
		out = append(out, c)
	}
	return out
}

// PresetPlan is like Plan. A preset never changes, so its ID says enough
// about what is here.
func PresetPlan(hash string, now []account.Preset, changes []protocol.BackupPreset) string {
	ids := []string{}
	for _, p := range now {
		ids = append(ids, p.ID)
	}
	return planOf("presets", hash, ids, changes)
}

// MergePresets returns what is changed here. replace are the places in the
// file of those that take the place of one here. The others of that kind are
// left out.
func MergePresets(now []account.Preset, saved []Preset, changes []protocol.BackupPreset, replace []int) (out []account.PresetChange, err error) {
	for at, n := range replace {
		if n < 0 || n >= len(changes) || changes[n].Action != protocol.BackupPresetReplace || slices.Contains(replace[:at], n) {
			return nil, badRequest("there is a yes for a saved proxy that was not asked")
		}
	}
	for n, c := range changes {
		p := account.PresetChange{Preset: account.Preset{Name: saved[n].Name, Proxy: saved[n].Proxy, Password: saved[n].Password}}
		switch {
		case c.Action == protocol.BackupPresetAdd:
		case slices.Contains(replace, n):
			at := slices.IndexFunc(now, func(here account.Preset) bool { return here.Name == c.Name })
			p.Replaces = now[at].ID // there is exactly one, see PresetChanges
		default:
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

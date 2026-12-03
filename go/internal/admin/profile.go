package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	kindToken     = protocol.AdminToken
	kindOAuth     = protocol.AdminOAuth
	kindHeadscale = protocol.AdminHeadscale

	maxProfiles = 20
	maxName     = 100 // characters
)

// Profile is what a file keeps of a profile. It has no secret.
type Profile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	URL      string `json:"url,omitempty"`
	Tailnet  string `json:"tailnet,omitempty"`
	ClientID string `json:"client_id,omitempty"`
	Writable bool   `json:"writable,omitempty"`
	Via      string `json:"via,omitempty"`
	Checks   bool   `json:"checks,omitempty"` // see Console.SetChecks
	// Keep: the secrets are also kept in the system's password store (F130).
	Keep bool `json:"keep_secret,omitempty"`
	// Only with viaSocks.
	SocksAddress string `json:"socks_address,omitempty"`
	SocksUser    string `json:"socks_user,omitempty"`
}

// base is where the profile's secret goes, and nowhere else.
func (p Profile) base() string {
	if p.Kind == kindHeadscale {
		return p.URL
	}
	return tailscaleAPI
}

// sameServer says that the secret of one is also for the other.
func (p Profile) sameServer(q Profile) bool {
	return p.Kind == q.Kind && p.URL == q.URL && p.Tailnet == q.Tailnet && p.ClientID == q.ClientID
}

// check returns the profile in one form.
func (p Profile) check() (Profile, error) {
	p.Name, p.Tailnet, p.ClientID = strings.TrimSpace(p.Name), strings.TrimSpace(p.Tailnet), strings.TrimSpace(p.ClientID)
	switch {
	case p.Name == "":
		return p, errors.New("the profile needs a name")
	case utf8.RuneCountInString(p.Name) > maxName:
		return p, fmt.Errorf("the name can have up to %d characters", maxName)
	case p.Tailnet != "" && !validID(p.Tailnet):
		return p, errors.New("this is no tailnet: leave it empty for the one of the token")
	case p.ClientID != "" && !validID(p.ClientID):
		return p, errors.New("this is no ID of an OAuth client")
	}
	switch p.Kind {
	case kindToken:
		p.URL, p.ClientID = "", ""
	case kindOAuth:
		p.URL = ""
	case kindHeadscale:
		p.Tailnet, p.ClientID = "", ""
		var err error
		if p.URL, err = checkURL(p.URL); err != nil {
			return p, err
		}
	default:
		return p, fmt.Errorf("there is no kind of profile %.40q", p.Kind)
	}
	return p.checkVia()
}

func (c *Console) profilesFile() string { return filepath.Join(c.dir, "profiles.json") }

// load reads the profiles once. If that fails, it tries again with the next
// call. It needs mu.
func (c *Console) load() error {
	if c.loaded {
		return nil
	}
	b, err := os.ReadFile(c.profilesFile())
	if errors.Is(err, fs.ErrNotExist) {
		c.loaded = true
		return nil
	}
	if err != nil {
		return err
	}
	var all []Profile
	if err := json.Unmarshal(b, &all); err != nil {
		return fmt.Errorf("%s is damaged: %w", c.profilesFile(), err)
	}
	seen := map[string]bool{}
	for n := range all {
		// Somebody may have changed the file. A secret is only entered later,
		// so it cannot go to a place that the user did not see.
		checked, err := all[n].check()
		if err != nil || !validID(all[n].ID) || seen[all[n].ID] {
			return fmt.Errorf("%s is damaged: its profile %d cannot be used", c.profilesFile(), n+1)
		}
		all[n], seen[checked.ID] = checked, true
	}
	c.profiles, c.loaded = all, true
	c.kept.setProfiles(all)
	return nil
}

// store replaces the profiles and needs mu.
func (c *Console) store(all []Profile) error {
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	if err := account.WriteFile(c.profilesFile(), b); err != nil {
		return err
	}
	c.profiles = all
	c.kept.setProfiles(all)
	return nil
}

func noProfile(id string) error {
	return &protocol.Error{Code: protocol.CodeNotFound, Message: fmt.Sprintf("there is no admin profile %.40q", id)}
}

func bad(err error) error {
	return &protocol.Error{Code: protocol.CodeBadRequest, Message: err.Error()}
}

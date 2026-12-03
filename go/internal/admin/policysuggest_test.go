package admin

import (
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func suggestedIn(t *testing.T, m protocol.AdminPolicyModel, section string) (out []string) {
	for _, s := range formOf(t, m, section).Suggested {
		if s.Title == "" || s.Russian == "" || s.Title == s.Russian {
			t.Errorf("%+v", s)
		}
		id := s.ID
		if s.Before {
			id = "before " + id
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func TestTemplatesAreSuggestedWhereAndroidDoes(t *testing.T) {
	const (
		rule  = `{"action": "accept", "src": ["*"], "dst": ["*:*"]}`
		drive = "before taildrive-own-devices"
	)
	empty := []string{"admins-everything", "group-to-tag", "guests-exit-nodes", "own-devices", "tailsocks-remote"}
	c := policyConsole(t, "")
	for text, want := range map[string][]string{
		"{}":                        empty,
		`{"acls": [], "grants":[]}`: empty,
		`{"acls": [` + rule + `]}`:  {"tailsocks-remote"},
		`{"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"]}]}`: {"tailsocks-remote"},
		// A rule that the form cannot show is one, too.
		`{"acls": ["odd"]}`: {"tailsocks-remote"},
	} {
		m := c.model(text)
		same(t, "acls of "+text, suggestedIn(t, m, "acls"), want)
		same(t, "grants of "+text, suggestedIn(t, m, "grants"), want)
		same(t, "nodeAttrs of "+text, suggestedIn(t, m, "nodeAttrs"), []string{drive, "faster-start"})
		same(t, "groups of "+text, suggestedIn(t, m, "groups"), nil)
	}
	// Those for peer relays, as long as there are none.
	same(t, "no relays", suggestedIn(t, c.model("{}"), protocol.AdminPolicyRelays), []string{"relays-self", "relays-site"})
	relays := `{"grants": [{"src": ["a"], "dst": ["b"], "app": {"tailscale.com/cap/relay": []}}]}`
	same(t, "with relays", suggestedIn(t, c.model(relays), protocol.AdminPolicyRelays), nil)
	// Not what is already there, and nothing that could not be added.
	m := c.model(`{"nodeAttrs": [{"target": ["*"], "attr": ["cache-network-maps"]}]}`)
	same(t, "with the attribute", suggestedIn(t, m, "nodeAttrs"), []string{drive})
	for _, f := range c.model(`{"hosts": {}, "hosts": {}}`).Forms {
		if f.Suggested != nil {
			t.Errorf("%+v", f)
		}
	}

	c = policyConsole(t, "0.29.4")
	usable := map[string]bool{}
	for _, one := range c.templates() {
		usable[one.ID] = true
	}
	for _, f := range c.model("{}").Forms {
		for _, s := range f.Suggested {
			if !usable[s.ID] {
				t.Errorf("Headscale cannot use %s", s.ID)
			}
		}
	}
	same(t, "requests", c.api.paths(), nil)
}

func (c *console) templates() []protocol.AdminPolicyTemplate {
	c.t.Helper()
	out, err := c.PolicyTemplates(protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err != nil {
		c.t.Fatal(err)
	}
	return out.Templates
}

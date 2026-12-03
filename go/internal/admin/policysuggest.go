package admin

import (
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// suggest adds the templates that Android's pages of the same rules offer
// (AccessSection.kt, NodeAttrsSection.kt and PeerRelaysSection.kt, a9dae8cc).
// They change nothing.
// Here acls and grants are two forms, and one page there.
func suggest(m *protocol.AdminPolicyModel, templates []*policy.Template, text string, headscale bool) error {
	if len(m.Unclear) > 0 {
		return nil // nothing could be added
	}
	slots := map[string][]string{"attributes": {"before", "after"}, "access": {"empty"}}
	pages := map[string]string{
		string(policy.SectionACLs): "access", string(policy.SectionGrants): "access",
		string(policy.SectionNodeAttrs): "attributes", protocol.AdminPolicyRelays: "peer-relays",
	}
	for _, f := range m.Forms {
		switch empty := len(f.Items)+f.Others == 0; {
		case pages[f.Section] == "access" && !empty:
			slots["access"] = []string{"after"}
		case f.Section == protocol.AdminPolicyRelays && empty:
			slots["peer-relays"] = []string{"empty"}
		}
	}
	found := map[string][]protocol.AdminPolicySuggested{}
	for _, t := range templates {
		for _, s := range t.Suggest {
			has := slices.ContainsFunc(found[s.Page], func(have protocol.AdminPolicySuggested) bool { return have.ID == t.ID })
			if has || !slices.Contains(slots[s.Page], s.Slot) || !t.Suggested(s.Page, s.Slot, text, &policy.Tailnet{Headscale: headscale}) {
				continue
			}
			found[s.Page] = append(found[s.Page], protocol.AdminPolicySuggested{
				ID: t.ID, Before: s.Slot == "before", Title: t.Title.In("en"), Russian: t.Title.In("ru"),
			})
		}
	}
	for n := range m.Forms {
		m.Forms[n].Suggested = found[pages[m.Forms[n].Section]]
	}
	return nil
}

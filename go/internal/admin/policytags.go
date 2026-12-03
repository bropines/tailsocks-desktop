package admin

import (
	"context"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// PolicyTags reads the server's policy for the tags that it defines, like
// policyTags in Android's TailscaleBackend.kt (a9dae8cc). Unlike Android, it
// does not search for them in a text that is no policy. It does not remember
// the version, so it changes nothing for a review or a save.
func (c *Console) PolicyTags(ctx context.Context, p protocol.AdminParams) (out protocol.AdminPolicyTags, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	server, err := policyOf(b)
	if err != nil {
		return out, err
	}
	at := c.now().Unix()
	now, err := server.policy(ctx)
	if err != nil {
		return out, err
	}
	out.At = at
	f, issue := parsePolicy(now.text)
	if out.Issue = issue; issue != nil {
		return out, nil
	}
	m := f.Model()
	has := slices.ContainsFunc(m.Sections, func(e policy.SectionEntry) bool { return e.Section == policy.SectionTagOwners })
	out.Unclear = len(unclearSections(m)) > 0 || has && !f.HasKind(policy.SectionTagOwners)
	for _, tag := range m.TagOwners {
		switch {
		case !tagText.MatchString(tag.Name):
			out.Unclear = true
		case !slices.Contains(out.Tags, tag.Name):
			out.Tags = append(out.Tags, tag.Name)
		}
	}
	slices.Sort(out.Tags)
	out.More = max(len(out.Tags)-maxValues, 0)
	out.Tags = out.Tags[:len(out.Tags)-out.More]
	return out, nil
}

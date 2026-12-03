package admin

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const maxCovered = 10 // names and selectors of one side

// coverConditions are fields that can leave out devices. Android's
// RuleCoverage.kt (a9dae8cc) says nothing about them.
var coverConditions = []string{"srcPosture", "via"}

// PolicyCovers is for the sections for which Android has such a number on the
// cards of the rules.
func (c *Console) PolicyCovers(ctx context.Context, p protocol.AdminPolicyCoversParams) (out protocol.AdminPolicyCovers, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	file, issue := parsePolicy(p.Text)
	if issue != nil {
		out.Unknown = true
		return out, nil
	}
	m := file.Model()
	f, item := ruleAt(file, m, p.Path)
	if item == nil {
		return out, bad(errors.New("there is no such rule"))
	}
	t, devices, missing := s.policyLists(ctx)
	out.Missing = missing
	if out.Unknown = t.Devices == nil || !item.origin.Editable() || len(unclearSections(m)) > 0; out.Unknown {
		return out, nil
	}
	names := map[string]string{}
	for _, d := range devices {
		names[d.ID] = cmp.Or(d.Name, d.ID)
	}
	has := func(key string) bool { return len(item.values[f.index(key)]) > 0 }
	for _, key := range []string{"src", "dst", "target"} {
		n := f.index(key)
		if n < 0 {
			continue
		}
		words := item.values[n]
		if f.section == string(policy.SectionACLs) && key == "dst" {
			words = nil
			for _, dst := range item.values[n] {
				words = append(words, policy.SplitHostPorts(dst).Host)
			}
		}
		out.Sides = append(out.Sides, coverView(key, file.Covers(words, t, ""), names))
	}
	for _, key := range coverConditions {
		if f.index(key) >= 0 && has(key) {
			out.Conditions = append(out.Conditions, key)
		}
	}
	// It counts for rules without postures of their own. Anything in the
	// section counts, also what is not understood.
	byDefault := slices.ContainsFunc(m.Sections, func(e policy.SectionEntry) bool { return e.Section == policy.SectionDefaultPosture })
	if byDefault && f.index("srcPosture") >= 0 && !has("srcPosture") {
		out.Conditions = append(out.Conditions, string(policy.SectionDefaultPosture))
	}
	for _, key := range item.origin.Extra {
		if key != "app" { // it says what is allowed, and not for whom
			out.Conditions = append(out.Conditions, clean(key))
		}
	}
	for _, r := range m.RelayGrants() {
		if r.Origin.Path == item.origin.Path {
			notes, broad := file.RelayNotes(r.Src, r.Dst, t)
			out.OutMore = max(len(notes)-maxCovered, 0)
			for _, n := range notes[:len(notes)-out.OutMore] {
				out.Out = append(out.Out, protocol.AdminPolicyNote{Code: string(n.Problem), Detail: names[n.DeviceID]})
			}
			out.Broad = broad
		}
	}
	return out, nil
}

// ruleAt only finds rules of the sections that name devices.
func ruleAt(file *policy.File, m *policy.Model, path string) (*form, *formItem) {
	for _, section := range []policy.Section{policy.SectionACLs, policy.SectionGrants, policy.SectionSSH, policy.SectionNodeAttrs} {
		f := &forms[slices.IndexFunc(forms, func(f form) bool { return f.section == string(section) })]
		items, _ := f.items(file, m)
		for i := range items {
			if string(f.path(&items[i])) == path {
				return f, &items[i]
			}
		}
	}
	return nil, nil
}

func (f *form) index(key string) int {
	return slices.IndexFunc(f.fields, func(field formField) bool { return field.key == key })
}

func coverView(key string, c policy.Coverage, names map[string]string) protocol.AdminPolicyCover {
	out := protocol.AdminPolicyCover{Key: key, Count: len(c.Devices)}
	for _, id := range c.Devices {
		out.Names = append(out.Names, names[id])
	}
	slices.Sort(out.Names)
	out.Names = out.Names[:min(len(out.Names), maxCovered)]
	out.Unresolved = cleanAll(c.Unresolved[:min(len(c.Unresolved), maxCovered)])
	out.More = len(c.Unresolved) - len(out.Unresolved)
	return out
}

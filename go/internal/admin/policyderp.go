package admin

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// The DERP regions follow Android's DerpRelays.kt and RelaysSection.kt
// (a9dae8cc). Android downloads Tailscale's regions and takes the home regions
// and times from the API's devices. Here an account's tailscaled has them, so
// there are no times, and only the devices that it sees.

// Region is a DERP region that an account uses. Homes are the devices for
// which it is the home region, with this one.
type Region struct {
	ID, Code, Name string
	Servers        int
	Homes          []string
}

// RegionsOf puts together what tailscaled says. A device only says the code of
// its region. If two have it, the device is at both.
func RegionsOf(m *tailcfg.DERPMap, st *ipnstate.Status) []Region {
	homes := map[string][]string{}
	add := func(p *ipnstate.PeerStatus) {
		if p != nil && p.Relay != "" {
			name := cmp.Or(strings.TrimSuffix(p.DNSName, "."), p.HostName, string(p.ID))
			homes[p.Relay] = append(homes[p.Relay], clean(name))
		}
	}
	add(st.Self)
	for _, p := range st.Peer {
		add(p)
	}
	var out []Region
	for id, r := range m.Regions {
		if r == nil {
			continue
		}
		region := Region{ID: strconv.Itoa(int(id)), Code: clean(r.RegionCode), Name: clean(r.RegionName)}
		for _, n := range r.Nodes {
			if n != nil && !n.STUNOnly {
				region.Servers++
			}
		}
		region.Homes = slices.Sorted(slices.Values(homes[r.RegionCode]))
		out = append(out, region)
	}
	slices.SortFunc(out, func(a, b Region) int { return cmp.Compare(number(a.ID), number(b.ID)) })
	return out
}

func number(id string) int {
	n, err := strconv.Atoi(id)
	if err != nil {
		return int(^uint(0) >> 1)
	}
	return n
}

// defaultRegions are Tailscale's that the server uses now. The account's map
// also has those of the policy in force, which are no defaults.
func (s *session) defaultRegions(ctx context.Context) (all []Region, account string, why *protocol.AdminPolicyNote) {
	because := func(code, detail string) ([]Region, string, *protocol.AdminPolicyNote) {
		return nil, "", &protocol.AdminPolicyNote{Code: code, Detail: detail}
	}
	if s.p.Kind == kindHeadscale {
		return because(protocol.AdminPolicyDERPHeadscale, "")
	}
	s.policies.mu.Lock()
	versions := s.policies.versions
	s.policies.mu.Unlock()
	if len(versions) == 0 {
		return because(protocol.AdminPolicyDERPVersion, "")
	}
	file, issue := parsePolicy(versions[len(versions)-1].text)
	if issue != nil {
		return because(protocol.AdminPolicyDERPVersion, "")
	}
	force := file.DERP()
	if force.Lock != "" {
		return because(protocol.AdminPolicyDERPVersion, "")
	}
	t, devices, missing := s.policyLists(ctx)
	code, detail := protocol.AdminPolicyDERPAccount, ""
	for _, a := range s.c.mine(ctx, s.p).accounts {
		isThis := func(d protocol.AdminDevice) bool { return a.Self != nil && sameNode(s.p, d, *a.Self) }
		if a.ID == "" || !slices.ContainsFunc(devices, isThis) {
			continue // TUN's tailscaled is not asked
		}
		regions, err := s.c.host.Regions(ctx, a.ID)
		if err != nil {
			detail = a.Name + ": " + clean(err.Error())
			continue
		}
		regions = slices.DeleteFunc(slices.Clone(regions), func(r Region) bool {
			_, own := force.Region(r.ID)
			return own
		})
		return regions, a.Name, nil
	}
	if detail == "" && t.Devices == nil {
		code = protocol.AdminPolicyDERPDevices
		for _, list := range missing {
			if list.Code == "devices" {
				detail = list.Detail
			}
		}
	}
	return because(code, detail)
}

func (c *Console) policyDERP(ctx context.Context, profile, text string) (out protocol.AdminPolicyDERP, err error) {
	if err := checkPolicySize(text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(profile)
	if err != nil {
		return out, err
	}
	file, issue := parsePolicy(text)
	if issue != nil {
		out.Issue = issue
		return out, nil
	}
	defaults, account, why := s.defaultRegions(ctx)
	out = derpView(file.DERP(), defaults, why == nil)
	out.Account, out.Why = account, why
	if out.Lock == "" && len(unclearSections(file.Model())) > 0 {
		out.Lock = "unclear"
	}
	return out, nil
}

// PolicyDERP only reads.
func (c *Console) PolicyDERP(ctx context.Context, p protocol.AdminPolicyParams) (protocol.AdminPolicyDERP, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return c.policyDERP(ctx, p.Profile, p.Text)
}

// derpView does not list Tailscale's regions if none of them are used.
func derpView(d policy.DERP, defaults []Region, known bool) protocol.AdminPolicyDERP {
	out := protocol.AdminPolicyDERP{Line: d.Line, Lock: string(d.Lock), Omit: d.OmitDefault}
	replaced := map[string]bool{}
	for _, r := range d.Regions {
		if r.Kind != policy.DERPExcluded {
			replaced[r.ID] = true
			out.Own = append(out.Own, protocol.AdminPolicyRegion{
				ID: clean(r.ID), Code: clean(r.Code), Name: clean(r.Name), Servers: r.Servers,
				Known: r.Kind == policy.DERPOwn, Odd: r.Kind == policy.DERPOther, Line: r.Line,
			})
		}
	}
	if d.OmitDefault {
		return out
	}
	for _, r := range defaults {
		if replaced[r.ID] {
			continue
		}
		view := protocol.AdminPolicyRegion{ID: r.ID, Code: r.Code, Name: r.Name, Servers: r.Servers, Known: true}
		view.Homes = r.Homes[:min(len(r.Homes), maxCovered)]
		view.HomesMore = len(r.Homes) - len(view.Homes)
		if found, ok := d.Region(r.ID); ok {
			view.Excluded, view.Line = true, found.Line
		}
		out.Regions = append(out.Regions, view)
	}
	for _, r := range d.Regions {
		listed := slices.ContainsFunc(out.Regions, func(v protocol.AdminPolicyRegion) bool { return v.ID == r.ID })
		if r.Kind == policy.DERPExcluded && !listed {
			out.Regions = append(out.Regions, protocol.AdminPolicyRegion{ID: clean(r.ID), Excluded: true, Line: r.Line})
		}
	}
	serves := func(v protocol.AdminPolicyRegion) bool { return known && v.Known && !v.Excluded && v.Servers > 0 }
	for n := range out.Regions {
		others := slices.ContainsFunc(out.Regions, func(v protocol.AdminPolicyRegion) bool {
			return v.ID != out.Regions[n].ID && serves(v)
		})
		switch {
		case out.Regions[n].Excluded || others:
		case d.OwnServing() > 0:
			out.Regions[n].Left = protocol.AdminPolicyRegionOwn
		default:
			out.Regions[n].Left = protocol.AdminPolicyRegionNone
		}
	}
	slices.SortStableFunc(out.Regions, func(a, b protocol.AdminPolicyRegion) int {
		homes := func(r protocol.AdminPolicyRegion) int { return len(r.Homes) + r.HomesMore }
		return cmp.Or(homes(b)-homes(a), cmp.Compare(number(a.ID), number(b.ID)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

const (
	editRegionUnknown policy.EditCode = "region_unknown"
	editLastRegion    policy.EditCode = "last_region"
)

// PolicyRegion only makes a text. The regions are looked at again for it.
func (c *Console) PolicyRegion(ctx context.Context, p protocol.AdminPolicyRegionParams) (out protocol.AdminPolicyEdited, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	derp, err := c.policyDERP(ctx, p.Profile, p.Text)
	if err != nil {
		return out, err
	}
	text := ""
	switch n := slices.IndexFunc(derp.Regions, func(r protocol.AdminPolicyRegion) bool { return r.ID == p.ID }); {
	case derp.Issue != nil:
		err = refused(policy.EditUnparsable, "")
	case derp.Lock != "":
		err = refused(policy.EditAmbiguous, string(policy.SectionDERPMap))
	case derp.Why != nil && derp.Why.Code == protocol.AdminPolicyDERPHeadscale, n < 0, p.Exclude && !derp.Regions[n].Known:
		err = refused(editRegionUnknown, p.ID)
	case p.Exclude && derp.Regions[n].Left == protocol.AdminPolicyRegionNone:
		err = refused(editLastRegion, p.ID)
	default:
		op := policy.EditIncludeRegion
		if p.Exclude {
			op = policy.EditExcludeRegion
		}
		text, err = policy.Apply(p.Text, policy.Edit{Op: op, Name: p.ID})
	}
	return editedView(p.Text, text, "", err)
}

// editedView is the answer to an edit. What was refused is no error.
func editedView(before, text, path string, err error) (out protocol.AdminPolicyEdited, _ error) {
	var refused *policy.EditError
	if errors.As(err, &refused) {
		out.Refused = &protocol.AdminPolicyNote{Code: string(refused.Code), Detail: refused.Detail}
		return out, nil
	}
	if err == nil {
		err = checkPolicySize(text)
	}
	if err != nil {
		return out, bad(err)
	}
	diff, err := policy.Compare(before, text)
	if err != nil {
		return out, bad(err)
	}
	out.Text, out.Path, out.Diff = text, path, &protocol.AdminPolicyReview{}
	compared(out.Diff, diff)
	return out, nil
}

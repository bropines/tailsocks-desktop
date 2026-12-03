package admin

import (
	"context"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// PolicyMap writes the text for an AI agent. Only the client gets it.
func (c *Console) PolicyMap(ctx context.Context, p protocol.AdminPolicyMapParams) (out protocol.AdminPolicyMap, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	var about protocol.AdminListed
	b.about(&about)
	t, devices, missing := s.policyLists(ctx)
	// A login of a Headscale can have no @. Such a word in the policy is only
	// known to be a login from the list of users, so without it nothing is
	// written. "Hidden" would not be true.
	if t.Headscale && t.Users == nil && p.Logins != protocol.AdminPolicyShown && (p.Policy || p.Groups || p.Devices) {
		text := "the users are not known, so it is not possible to find and hide all of their logins"
		for _, list := range missing {
			if list.Code == "users" && list.Detail != "" {
				text += ": " + list.Detail
			}
		}
		return out, &failure{code: protocol.CodeAdminUnclear, text: text}
	}
	if t.Devices != nil {
		for n, d := range devices {
			addTimes(&t.Devices[n], d)
		}
	}
	m := policy.Map{
		Tailnet: *t, Name: s.p.Tailnet, Domain: domainOf(devices), Policy: p.Text,
		External: p.Place == protocol.AdminPolicyElsewhere, Version: about.Server,
	}
	if p.Place == protocol.AdminPolicyFile || p.Place == protocol.AdminPolicyDatabase {
		m.InFile = new(p.Place == protocol.AdminPolicyFile)
	}
	out.Text = policy.Export(m, policy.ExportOptions{
		Tailnet: p.Tailnet, Users: p.Users, Groups: p.Groups, Devices: p.Devices, Policy: p.Policy, Comments: p.Comments,
		Logins: policy.Show(p.Logins), Addresses: policy.Show(p.Addresses), Russian: p.Russian,
	}, c.now())
	for _, list := range missing {
		if list.Code == "users" && p.Users || list.Code == "devices" && p.Devices {
			out.Missing = append(out.Missing, list)
		}
	}
	return out, nil
}

// addTimes has what only the map shows.
func addTimes(to *policy.Device, d protocol.AdminDevice) {
	when := func(at int64) string {
		if at == 0 {
			return ""
		}
		return time.Unix(at, 0).UTC().Format(time.RFC3339)
	}
	to.Online, to.NoExpiry = d.Online, d.NeverExpires
	to.LastSeen, to.Expires = when(d.LastSeen), when(d.KeyExpiry)
}

// domainOf is the domain that all devices of this tailnet have, or "".
func domainOf(devices []protocol.AdminDevice) string {
	domain := ""
	for _, d := range devices {
		_, of, ok := strings.Cut(strings.TrimSuffix(d.Name, "."), ".")
		switch {
		case d.External || !ok:
		case domain != "" && domain != of:
			return ""
		default:
			domain = of
		}
	}
	return domain
}

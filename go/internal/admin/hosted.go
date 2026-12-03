package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// The services of an account's device, as its tailnet knows them. The states
// are those of Android's ServeServices.kt (a9dae8cc).
//
// Unlike Android, we do not choose the profile by a name that it once learned,
// or because it is the only one: the device itself must be in its tailnet. A
// device that is only shared into a tailnet does not count. Errors are also
// shown, and creating a service and approving the device are two changes, each
// with its own question.

// nodeOf is the connected device of an account.
func (c *Console) nodeOf(id string) (a protocol.Account, node protocol.Node, err error) {
	for _, a := range c.host.Accounts() {
		if a.ID != id {
			continue
		}
		if a.State != ipn.Running.String() || a.Self == nil || a.Self.ID == "" {
			return a, node, &failure{code: protocol.CodeState, text: "the account is not connected, so its device is not known"}
		}
		return a, *a.Self, nil
	}
	return a, node, &failure{code: protocol.CodeNotFound, text: "the account is not there"}
}

// hasNode always asks the server.
func (s *session) hasNode(ctx context.Context, node protocol.Node) (bool, error) {
	all, info, err := list(ctx, s, "devices", 0, readDevices)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(all, func(d protocol.AdminDevice) bool { return !d.External && sameNode(s.p, d, node) }) {
		return true, nil
	}
	if info.Unread > 0 || info.Cut > 0 {
		return false, unclear("the list of devices") // it may be one of those
	}
	return false, nil
}

// rightTailnet is for a change of an account's service. It is part of each
// look, also of the one right before the change is sent.
func (l *looker) rightTailnet(ctx context.Context) error {
	p := l.params
	if p.Account == "" {
		return nil
	}
	a, node, err := l.s.c.nodeOf(p.Account)
	if err != nil {
		return err
	}
	found := false
	if fits(l.s.p.Kind, a) {
		if found, err = l.s.hasNode(ctx, node); err != nil {
			return err
		}
	}
	if !found {
		return &failure{
			code: protocol.CodeAdminChanged,
			text: "the device of the account is not in the tailnet of this profile, so nothing was sent",
		}
	}
	if p.Action == protocol.AdminServiceApprove && p.Value != node.ID {
		return &failure{code: protocol.CodeAdminChanged, text: "this is not the device of the account any more, so nothing was sent"}
	}
	return nil
}

// Hosted only reads. A problem with one profile does not stop the others.
func (c *Console) Hosted(ctx context.Context, p protocol.AdminHostedParams) (out protocol.AdminHosted, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	a, node, err := c.nodeOf(p.Account)
	if err != nil {
		return out, err
	}
	profiles, err := c.Profiles()
	if err != nil {
		return out, err
	}
	all := profiles.Profiles
	slices.SortStableFunc(all, func(a, b protocol.AdminProfile) int {
		switch {
		case a.Writable == b.Writable:
			return 0
		case a.Writable:
			return -1
		}
		return 1
	})
	for _, profile := range all {
		if !fits(profile.Kind, a) {
			continue
		}
		s, err := c.usable(profile)
		found := false
		if err == nil {
			found, err = s.hasNode(ctx, node)
		}
		var services protocol.AdminHosted
		if err == nil && found {
			services, err = s.hosted(ctx, node.ID, p.Names)
		}
		switch {
		case err != nil:
			out.Problems = append(out.Problems, protocol.AdminHostedProblem{Name: profile.Name, Error: clean(err.Error())})
		case found:
			services.Problems = out.Problems
			return services, nil
		}
	}
	return out, nil
}

// usable asks nobody, also not the user.
func (c *Console) usable(p protocol.AdminProfile) (*session, error) {
	switch {
	case p.Problem != "":
		return nil, errors.New(p.Problem)
	case p.Secret && p.Ask != nil:
		return nil, &failure{code: protocol.CodeAdminAsk, text: "open this profile in the admin console first: it has a question about the connection"}
	}
	return c.session(p.ID)
}

func (s *session) hosted(ctx context.Context, node string, names []string) (out protocol.AdminHosted, err error) {
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	out = protocol.AdminHosted{
		Profile: s.p.ID, Name: s.p.Name, Writable: s.p.Writable, At: s.c.now().Unix(), Node: node,
	}
	all, unread, paths, err := listServices(ctx, b)
	if err != nil {
		return protocol.AdminHosted{}, err
	}
	for _, service := range all[:min(len(all), maxEntries)] {
		out.All = append(out.All, service.Name)
	}
	for _, name := range names {
		one := protocol.AdminHostedService{Name: name}
		n := slices.IndexFunc(all, func(service protocol.AdminService) bool { return service.Name == name })
		switch {
		case n >= 0:
			one.Service = &all[n]
			hosts, err := readHosts(ctx, b, paths, name)
			if err != nil {
				one.Error = clean(err.Error())
			} else {
				one.State, one.Auto = hostState(hosts, node)
			}
		case unread > 0:
			one.Error = fmt.Sprintf("%d entries of the list of services could not be understood", unread)
		default:
			one.State = protocol.AdminHostedMissing
		}
		out.Services = append(out.Services, one)
	}
	return out, nil
}

// hostState is empty if it is not known.
func hostState(hosts protocol.AdminServiceHosts, node string) (state string, auto bool) {
	n := slices.IndexFunc(hosts.Hosts, func(h protocol.AdminServiceHost) bool { return h.ID == node })
	switch {
	case n < 0 && hosts.Unread > 0:
		return "", false
	case n < 0:
		return protocol.AdminHostedUnlisted, false
	}
	host := hosts.Hosts[n]
	switch {
	case host.Approved == nil:
		return "", false
	case !*host.Approved:
		return protocol.AdminHostedWaiting, false
	}
	return protocol.AdminHostedApproved, strings.HasSuffix(host.Approval, ":auto")
}

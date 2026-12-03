package admin

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

const (
	// outcomeAbsent: this computer is certainly not in this tailnet, so it has
	// nothing to lose there.
	outcomeAbsent = "absent"
	outcomeClosed = "closed"

	// The devices and users may be this old for a review.
	policyListAge = time.Minute
)

// policyLists are what package policy needs. A list that could not be read, or
// not completely, is not known, and then it says why. devices has what there
// is in any case.
func (s *session) policyLists(ctx context.Context) (t *policy.Tailnet, devices []protocol.AdminDevice, missing []protocol.AdminPolicyNote) {
	t = &policy.Tailnet{Headscale: s.p.Kind == kindHeadscale}
	whole := func(name string, info protocol.AdminListed, err error) bool {
		why := protocol.AdminPolicyNote{Code: name}
		if err != nil {
			why.Detail = clean(err.Error())
		}
		is := err == nil && info.Unread == 0 && info.Cut == 0
		if !is {
			missing = append(missing, why)
		}
		return is
	}
	devices, info, err := list(ctx, s, "devices", policyListAge, readDevices)
	if whole("devices", info, err) {
		t.Devices = make([]policy.Device, 0, len(devices))
		for _, d := range devices {
			t.Devices = append(t.Devices, policyDevice(d))
		}
	}
	readUsers := func(ctx context.Context, b backend) ([]protocol.AdminUser, int, error) { return b.users(ctx) }
	users, info, err := list(ctx, s, "users", policyListAge, readUsers)
	if whole("users", info, err) {
		t.Users = make([]policy.User, 0, len(users))
		for _, u := range users {
			t.Users = append(t.Users, policy.User{Login: u.Login, Name: u.Name, Role: u.Role, Type: u.Type})
		}
	}
	return t, devices, missing
}

func policyDevice(d protocol.AdminDevice) policy.Device {
	return policy.Device{
		ID: d.ID, Name: d.Name, User: d.User, Tags: d.Tags, Addresses: d.IPs, OS: d.OS, ClientVersion: d.Version,
		Shared: d.External, Authorized: d.Authorized, AdvertisedRoutes: values(d.Advertised), EnabledRoutes: values(d.Enabled),
	}
}

// lockout says what this computer could lose. It can be in the tailnet with
// several accounts, and with TUN.
//
// It does not cover logging in with Tailscale SSH: which user that would be is
// not known here. The port for it is covered.
func (s *session) lockout(ctx context.Context, t *policy.Tailnet, devices []protocol.AdminDevice, before, after string) protocol.AdminPolicyLockout {
	var out protocol.AdminPolicyLockout
	here := false
	unsure := func(account string) {
		out.Reasons = append(out.Reasons, protocol.AdminPolicyNote{Code: "account", Detail: account})
	}
	for _, a := range s.c.mine(ctx, s.p).accounts {
		if a.Self == nil || a.Self.ID == "" {
			// Without a login there is no device.
			if a.State != ipn.NeedsLogin.String() {
				unsure(a.Name)
			}
			continue
		}
		n := slices.IndexFunc(devices, func(d protocol.AdminDevice) bool { return sameNode(s.p, d, *a.Self) })
		self := policy.Device{ID: a.Self.ID, Name: a.Self.Name, Addresses: a.Self.IPs}
		switch {
		case n >= 0:
			self = policyDevice(devices[n])
		case t.Devices != nil:
			continue // in another tailnet
		}
		here = true
		if a.Prefs == nil {
			unsure(a.Name) // maybe it has an exit node
		}
		result := policy.CheckLockout(policy.LockoutRequest{
			Before: before, After: after, Tailnet: t, Device: self,
			ExitNode: a.ExitNode != "", Others: s.wayToServer(a, self),
		})
		for _, r := range notes(result.Reasons) {
			out.Reasons = append(out.Reasons, r)
		}
		for _, w := range result.Ways {
			out.Ways = append(out.Ways, wayView(a.Name, w, string(w.Outcome)))
		}
		for _, w := range result.NotOpen {
			out.Ways = append(out.Ways, wayView(a.Name, w, outcomeClosed))
		}
	}
	has := func(o policy.Outcome) bool {
		return slices.ContainsFunc(out.Ways, func(w protocol.AdminPolicyWay) bool { return w.Outcome == string(o) })
	}
	switch {
	case has(policy.Lost):
		out.Outcome = string(policy.Lost)
	case !here && len(out.Reasons) == 0:
		out.Outcome = outcomeAbsent
	case len(out.Reasons) > 0 || has(policy.OutcomeUnknown) || !has(policy.Stays):
		out.Outcome = string(policy.OutcomeUnknown)
	default:
		out.Outcome = string(policy.Stays)
	}
	return out
}

// wayToServer is the way to this Headscale, if it can be one through the
// tailnet. Without it, the change could not be taken back here. The address
// behind a name is not known here, so that way is unknown.
func (s *session) wayToServer(a protocol.Account, self policy.Device) []policy.Query {
	u, err := url.Parse(s.p.base())
	if err != nil || s.p.Kind != kindHeadscale || s.p.Via != a.ID || !private(u.Hostname()) || loopback(u.Hostname()) {
		return nil // With TUN, the profile's way and the account's ID are both empty.
	}
	port, err := strconv.Atoi(cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme]))
	if err != nil {
		return nil
	}
	return []policy.Query{{
		From: policy.Endpoint{Kind: policy.EndpointDevice, Device: &self},
		To:   policy.Endpoint{Kind: policy.EndpointAddress, Value: u.Hostname()},
		Port: port,
	}}
}

func wayView(account string, w policy.Way, outcome string) protocol.AdminPolicyWay {
	out := protocol.AdminPolicyWay{Account: account, Kind: string(w.Kind), Outcome: outcome, Reasons: notes(w.Reasons)}
	switch w.Kind {
	case policy.WayPort:
		out.Target = strconv.Itoa(w.Query.Port)
	case policy.WaySubnet, policy.WayOther:
		out.Target = policy.PreviewAddress(w.Query.To.Value, w.Query.Port)
	}
	return out
}

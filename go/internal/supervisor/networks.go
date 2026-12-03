package supervisor

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/exitallow"
	"tailscale.com/net/tsaddr"
)

// allowEnv is how tailscaled gets the networks that the kill switch allows. It
// would not start with a wrong list either, but here the reason is shown. A
// part of the list is never used.
func allowEnv(o account.Options) ([]string, error) {
	if !o.KillSwitch || o.KillSwitchAllow == "" {
		return nil, nil
	}
	if _, err := exitallow.Parse(o.KillSwitchAllow); err != nil {
		return nil, fmt.Errorf("the networks that the kill switch allows cannot be used, so the proxies stay closed; enter them again: %w", err)
	}
	return []string{"TS_EXIT_GUARD_ALLOW=" + o.KillSwitchAllow}, nil
}

// Networks says which networks the kill switch allows, and which ones other
// VPNs have. It does not wait for other operations.
func (i *Instance) Networks(ctx context.Context) protocol.Networks {
	found, err := doctor.Networks()
	var st *ipnstate.Status
	if i.needRunning() == nil {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		if got, err := i.lc.Status(ctx); err == nil && connected(got) == nil {
			st = got
		}
	}
	v := i.View()
	return networks(i.options(), found, err, st, v.Prefs != nil && v.Prefs.AcceptRoutes)
}

// networks needs a status only to say what is the tailnet's.
func networks(o account.Options, found []doctor.Network, foundErr error, st *ipnstate.Status, acceptRoutes bool) protocol.Networks {
	out := protocol.Networks{Found: []protocol.Network{}, Allowed: []protocol.Network{}, TailnetUnknown: st == nil}
	if foundErr != nil {
		out.FoundError = foundErr.Error()
	}
	describe := func(p netip.Prefix) protocol.Network {
		n := protocol.Network{Network: p.String(), Public: !doctor.Private(p), Tailnet: inTailnet(p, st, acceptRoutes)}
		for s := range strings.SplitSeq(cmp.Or(o.DNSServers, defaultDNS), ",") {
			if ip, err := netip.ParseAddr(s); err == nil && p.Contains(ip.WithZone("")) {
				n.DNS = append(n.DNS, s)
			}
		}
		return n
	}
	for _, f := range found {
		n := describe(f.Prefix)
		n.Interface, n.Program = f.Interface, f.Program
		out.Found = append(out.Found, n)
	}
	// If the list is damaged, the account's problem says it.
	allowed, _ := exitallow.Parse(o.KillSwitchAllow)
	for _, p := range allowed {
		n := describe(p)
		if f := slices.IndexFunc(found, func(f doctor.Network) bool { return f.Prefix == p }); f >= 0 {
			n.Interface, n.Program = found[f].Interface, found[f].Program
		}
		out.Allowed = append(out.Allowed, n)
	}
	return out
}

// inTailnet names some of what the tailnet has in p. tailscaled itself looks
// at each address, with LocalBackend.TailnetAddr.
func inTailnet(p netip.Prefix, st *ipnstate.Status, acceptRoutes bool) (out []string) {
	const most = 5
	if st == nil {
		return nil
	}
	add := func(d *ipnstate.PeerStatus) {
		if slices.ContainsFunc(d.TailscaleIPs, p.Contains) {
			out = append(out, node(d).Name)
		}
		if d.AllowedIPs == nil {
			return
		}
		for _, r := range d.AllowedIPs.All() {
			own := r.IsSingleIP() && slices.Contains(d.TailscaleIPs, r.Addr())
			service := r.IsSingleIP() && tsaddr.IsTailscaleIP(r.Addr()) // needs no accepted routes
			if r.Bits() > 0 && !own && (acceptRoutes || service) && r.Overlaps(p) {
				out = append(out, r.String())
			}
		}
	}
	if st.Self != nil {
		add(st.Self)
	}
	for _, d := range st.Peer {
		add(d)
	}
	slices.Sort(out) // the devices are in a map
	out = slices.Compact(out)
	return out[:min(len(out), most)]
}

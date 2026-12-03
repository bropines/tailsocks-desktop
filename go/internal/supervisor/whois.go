package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// listMost limits each list of texts from the tailnet.
const listMost = 50

// listTexts makes a list from outside safe to show. If it is too long, its
// last entry says how many are missing.
func listTexts[T ~string](all []T) (out []string) {
	for n, s := range all {
		if n == listMost {
			return append(out, fmt.Sprintf("… +%d", len(all)-n))
		}
		out = append(out, webText(string(s)))
	}
	return out
}

// unixOrZero is 0 for a time that is not known.
func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return max(0, t.Unix())
}

// whoUser is the login name, which a device with tags does not have.
func whoUser(who *apitype.WhoIsResponse) string {
	if who.UserProfile == nil || len(who.Node.Tags) > 0 {
		return ""
	}
	return webText(who.UserProfile.LoginName)
}

// WhoIs finds the device of an address or a connection. The server has checked
// the address. It does not wait for other operations.
func (i *Instance) WhoIs(ctx context.Context, addr string) (w protocol.WhoIs, err error) {
	if err := i.needRunning(); err != nil {
		return w, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return w, err
	}
	who, err := i.lc.WhoIs(ctx, addr)
	switch {
	case errors.Is(err, local.ErrPeerNotFound):
		return w, nil
	case err != nil:
		return w, err
	case who == nil || who.Node == nil:
		return w, errors.New("the answer of tailscaled has no device")
	}
	n := who.Node
	w = protocol.WhoIs{
		Found: true, Node: string(n.StableID),
		Name: webText(cmp.Or(strings.TrimSuffix(n.Name, "."), string(n.StableID))),
		User: whoUser(who), Tags: listTexts(n.Tags),
		Grants: listTexts(slices.Sorted(maps.Keys(who.CapMap))),
	}
	for _, p := range n.Addresses {
		w.IPs = append(w.IPs, p.Addr().String())
	}
	w.IPs = w.IPs[:min(len(w.IPs), listMost)]
	return w, nil
}

// deviceMore fills in what is not in the snapshot. who has its Node.
func deviceMore(d *protocol.Device, p *ipnstate.PeerStatus, who *apitype.WhoIsResponse) {
	d.User = whoUser(who)
	if !p.PublicKey.IsZero() {
		d.NodeKey = p.PublicKey.String()
	}
	if p.AllowedIPs != nil {
		d.Routes = listTexts(routesOf(p.AllowedIPs.AsSlice(), p.TailscaleIPs))
	}
	d.Relay, d.PeerAPI, d.SSH = webText(p.Relay), listTexts(p.PeerAPIURL), len(p.SSH_HostKeys) > 0
	d.Capabilities = listTexts(slices.Sorted(maps.Keys(p.CapMap)))
	d.Grants = listTexts(slices.Sorted(maps.Keys(who.CapMap)))
	d.Created, d.LastWrite = unixOrZero(p.Created), unixOrZero(p.LastWrite)
	d.LastHandshake = unixOrZero(p.LastHandshake)
	if h := who.Node.Hostinfo; h.Valid() {
		d.Services = webServices(h.Services().AsSlice())
	}
}

// routesOf are the networks behind a device: not its own addresses, and not
// the whole internet, which is for an exit node.
func routesOf(allowed []netip.Prefix, own []netip.Addr) (out []string) {
	for _, r := range allowed {
		if r.Bits() > 0 && !(r.IsSingleIP() && slices.Contains(own, r.Addr())) {
			out = append(out, r.String())
		}
	}
	return out
}

// notWeb are well-known ports without a web page. Linux reports all its ports.
var notWeb = []uint16{
	21, 22, 23, 25, 53, 110, 111, 135, 139, 143, 445, 465, 587, 993, 995,
	2049, 3306, 3389, 5432, 5900, 6379,
}

// webServices are the TCP ports that may have a web page, the lowest first. It
// is advertisedWebServices in ui/PeerCopyAs.kt of the Android app (commit
// c2224f4be8167e51864d451da36895bbd815b58b): some systems report the port of
// the peerAPI again as a normal one.
func webServices(all []tailcfg.Service) (out []protocol.Service) {
	skip := slices.Clone(notWeb)
	for _, s := range all {
		if strings.HasPrefix(string(s.Proto), "peerapi") {
			skip = append(skip, s.Port)
		}
	}
	for _, s := range all {
		if s.Proto == tailcfg.TCP && s.Port != 0 && !slices.Contains(skip, s.Port) {
			skip = append(skip, s.Port) // each only once
			out = append(out, protocol.Service{Port: s.Port, Name: webText(s.Description)})
		}
	}
	slices.SortFunc(out, func(a, b protocol.Service) int { return cmp.Compare(a.Port, b.Port) })
	return out[:min(len(out), listMost)]
}

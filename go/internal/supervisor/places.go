package supervisor

import (
	"context"
	"math"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// Places does not wait for other operations, and they do not wait for it. Like
// Traffic it asks tailscaled for its status, but a client asks only when it
// opens a map, so nothing is kept.
func (i *Instance) Places(ctx context.Context) (protocol.Places, error) {
	if err := i.needRunning(); err != nil {
		return protocol.Places{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return protocol.Places{}, err
	}
	return places(st), nil
}

// places lists the devices that route a subnet or have a place, by their IDs.
func places(st *ipnstate.Status) protocol.Places {
	out := protocol.Places{Devices: []protocol.DevicePlace{}}
	for _, p := range st.Peer {
		if p.ID == "" {
			continue
		}
		d := protocol.DevicePlace{ID: string(p.ID), Location: location(p.Location)}
		d.Routes, d.RoutesMore = subnets(p)
		if len(d.Routes) > 0 || d.Location != nil {
			out.Devices = append(out.Devices, d)
		}
	}
	slices.SortFunc(out.Devices, func(a, b protocol.DevicePlace) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// subnets are the routes that a device is allowed besides its own addresses.
// The routes of an exit node are not subnets: it has its own flag.
func subnets(p *ipnstate.PeerStatus) (routes []string, more int) {
	if p.AllowedIPs == nil {
		return nil, 0
	}
	var all []netip.Prefix
	for _, r := range p.AllowedIPs.AsSlice() {
		own := r.IsSingleIP() && slices.Contains(p.TailscaleIPs, r.Addr())
		if r.IsValid() && r.Bits() != 0 && !own {
			all = append(all, r.Masked())
		}
	}
	slices.SortFunc(all, netip.Prefix.Compare)
	all = slices.Compact(all)
	if len(all) > protocol.MaxPlaceRoutes {
		more, all = len(all)-protocol.MaxPlaceRoutes, all[:protocol.MaxPlaceRoutes]
	}
	for _, r := range all {
		routes = append(routes, r.String())
	}
	return routes, more
}

// location is what a device says, with texts cut to a length that a screen can
// show. Nil if it says nothing that is of use.
func location(l *tailcfg.Location) *protocol.Location {
	if l == nil {
		return nil
	}
	out := protocol.Location{
		Country: clip(l.Country), CountryCode: clip(l.CountryCode), City: clip(l.City), CityCode: clip(l.CityCode),
		Priority: max(l.Priority, 0),
	}
	if isPlace(l.Latitude, l.Longitude) {
		out.Lat, out.Lon = l.Latitude, l.Longitude
	}
	if out == (protocol.Location{Priority: out.Priority}) {
		return nil
	}
	return &out
}

// isPlace is false for a point that is nowhere, and for the point (0, 0) that
// a device without a place gets from a program that fills in zeros.
func isPlace(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && (lat != 0 || lon != 0)
}

// clip cuts a text from the tailnet, and its control characters.
func clip(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > protocol.MaxPlaceText {
		s = string(r[:protocol.MaxPlaceText])
	}
	return strings.TrimSpace(s)
}

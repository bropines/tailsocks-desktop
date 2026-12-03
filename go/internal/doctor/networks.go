package doctor

import (
	"cmp"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"

	"tailscale.com/net/tsaddr"
)

// Network is a private network that a VPN's interface leads to.
type Network struct {
	Prefix    netip.Prefix
	Interface string
	Program   string // "" if it is not known
}

type iface struct {
	name  string
	flags net.Flags
	addrs []netip.Prefix // as they are set, not masked
}

type osRoute struct {
	iface string
	dst   netip.Prefix
}

// Networks finds the networks of other VPNs, such as NetBird's, by the
// interfaces and routes of this system. It only reads them, and speaks with no
// VPN. Our own tailscaled has no interface. If there is an error, some may be
// missing.
func Networks() ([]Network, error) {
	ifaces, err := interfaces()
	routes, routesErr := osRoutes()
	list, _ := processes() // without it only the program is not known
	return vpnNetworks(ifaces, routes, list), errors.Join(err, routesErr)
}

func interfaces() (out []iface, err error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, i := range all {
		addrs, e := i.Addrs()
		err = errors.Join(err, e)
		one := iface{name: i.Name, flags: i.Flags}
		for _, a := range addrs {
			if p, e := netip.ParsePrefix(a.String()); e == nil {
				one.addrs = append(one.addrs, p)
			}
		}
		out = append(out, one)
	}
	return out, err
}

var privateNetworks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	tsaddr.CGNATRange(),
	netip.MustParsePrefix("fc00::/7"),
}

// Private says whether all of p is in ranges that the internet does not use.
func Private(p netip.Prefix) bool {
	return slices.ContainsFunc(privateNetworks, func(r netip.Prefix) bool {
		return r.Bits() <= p.Bits() && r.Contains(p.Addr())
	})
}

// worthOffering leaves out what is not a single private network. All of
// 100.64.0.0/10 and Tailscale's own IPv6 range would be every tailnet.
func worthOffering(p netip.Prefix) bool {
	return p.IsValid() && !p.IsSingleIP() && Private(p) && p != tsaddr.CGNATRange() &&
		!tsaddr.TailscaleULARange().Overlaps(p)
}

func vpnNetworks(ifaces []iface, routes []osRoute, processes []process) (out []Network) {
	for _, i := range ifaces {
		if !tunnel(i) {
			continue
		}
		nets := slices.Clone(i.addrs)
		for _, r := range routes {
			if r.iface == i.name {
				nets = append(nets, r.dst)
			}
		}
		for n := range nets {
			nets[n] = nets[n].Masked()
		}
		nets = slices.DeleteFunc(nets, func(p netip.Prefix) bool { return !worthOffering(p) })
		slices.SortFunc(nets, func(a, b netip.Prefix) int {
			return cmp.Or(a.Addr().Compare(b.Addr()), cmp.Compare(a.Bits(), b.Bits()))
		})
		program := vpnProgram(i, processes)
		for n, p := range nets {
			// A part of a network comes after it.
			if !slices.ContainsFunc(nets[:n], func(q netip.Prefix) bool { return q.Overlaps(p) }) {
				out = append(out, Network{p, i.name, program})
			}
		}
	}
	return out
}

// tunnel says whether i may be a VPN's. On macOS and Linux these are
// point-to-point. Windows says neither that nor "broadcast" for a Wintun or
// WireGuard adapter. VPNs that pretend to be Ethernet (TAP) are not found.
func tunnel(i iface) bool {
	if i.flags&net.FlagUp == 0 || i.flags&net.FlagLoopback != 0 {
		return false
	}
	return i.flags&net.FlagPointToPoint != 0 || i.flags&net.FlagBroadcast == 0
}

// vpnProgram is the program that i belongs to, if its name or addresses and a
// running process say the same. It is not a proof, only a help for the user.
func vpnProgram(i iface, processes []process) string {
	runs := func(names ...string) bool {
		return slices.ContainsFunc(processes, func(p process) bool {
			return slices.Contains(names, strings.TrimSuffix(strings.ToLower(p.name), ".exe"))
		})
	}
	switch {
	case slices.ContainsFunc(i.addrs, func(p netip.Prefix) bool { return tsaddr.TailscaleULARange().Contains(p.Addr()) }):
		return "Tailscale"
	// The names that NetBird uses unless they are changed.
	case (i.name == "wt0" || i.name == "utun100") && runs("netbird"):
		return "NetBird"
	}
	return ""
}

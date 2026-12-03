package routecheck

import (
	"net"
	"net/netip"
	"slices"
	"strings"

	"tailscale.com/net/tsaddr"
)

type interfaces struct {
	goos string
	list []iface
}

func newInterfaces(goos string, list []iface) interfaces { return interfaces{goos, list} }

func isTailscale(a netip.Addr) bool {
	return tsaddr.IsTailscaleIP(a.Unmap())
}

func (k interfaces) find(name string) (iface, bool) {
	for _, i := range k.list {
		if i.name == name {
			return i, true
		}
	}
	return iface{}, false
}

// tailscale lists the interfaces that are up and have a Tailscale address.
func (k interfaces) tailscale() []string {
	var out []string
	for _, i := range k.list {
		if i.flags&net.FlagUp != 0 && slices.ContainsFunc(i.addrs, isTailscale) {
			out = append(out, i.name)
		}
	}
	return out
}

// vpnNames are the names that VPNs give to their interfaces, besides the flag
// of a point-to-point interface.
var vpnNames = []string{"utun", "tun", "tap", "wg", "ppp", "ipsec", "nordlynx", "proton", "wt", "zt", "tailscale"}

// kind says whether the interface has a Tailscale address, or else looks like
// the interface of another VPN. An interface that is not known has neither.
func (k interfaces) kind(name string) (ts, vpn bool) {
	i, ok := k.find(name)
	if !ok || i.flags&net.FlagUp == 0 || i.flags&net.FlagLoopback != 0 {
		return false, false
	}
	if slices.ContainsFunc(i.addrs, isTailscale) {
		return true, false
	}
	lower := strings.ToLower(i.name)
	named := slices.ContainsFunc(vpnNames, func(p string) bool { return strings.HasPrefix(lower, p) })
	// Windows says neither "point-to-point" nor "broadcast" for the adapter of
	// a VPN.
	notBroadcast := k.goos == "windows" && i.flags&net.FlagBroadcast == 0
	return false, i.flags&net.FlagPointToPoint != 0 || notBroadcast || named
}

// byAddress is the name of the interface that has addr.
func (k interfaces) byAddress(addr netip.Addr) string {
	for _, i := range k.list {
		if slices.Contains(i.addrs, addr) {
			return i.name
		}
	}
	return ""
}

func (k interfaces) byIndex(n int) string {
	for _, i := range k.list {
		if i.index == n {
			return i.name
		}
	}
	return ""
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

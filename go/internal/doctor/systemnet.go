package doctor

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// No packet is ever sent to these. They only stand for the parts of the
// internet: OpenVPN and others leave the default route as it is and add two
// routes for half of all addresses each. None of them is a usual DNS server,
// because VPNs often have routes of their own for those.
var (
	internet4 = []string{"64.0.0.1:9", "198.41.0.4:9"}
	internet6 = []string{"[2001:503:ba3e::2:30]:9", "[2a00::1]:9"}
)

// SystemNetwork starts no program and needs no rights.
func SystemNetwork() protocol.SystemNetwork {
	ifaces, err := interfaces()
	n := protocol.SystemNetwork{
		Routes: []protocol.SystemRoute{
			wayOut("ipv4", internet4, ifaces, err, sourceOf("udp4")),
			wayOut("ipv6", internet6, ifaces, err, sourceOf("udp6")),
		},
		DNSFrom: dnsFrom,
	}
	n.DNS, err = systemDNS()
	if n.DNS == nil {
		n.DNS = []protocol.SystemDNS{}
	}
	if err != nil {
		n.DNSProblem = err.Error()
	}
	return n
}

// sourceOf lets the system choose the address that a packet to a target would
// have. "Connecting" a UDP socket does that and sends nothing. It follows all
// tables and rules, unlike a search for the default route: wg-quick and
// NetBird on Linux have tables of their own, and macOS has scoped routes.
func sourceOf(network string) func(target string) (netip.Addr, error) {
	return func(target string) (netip.Addr, error) {
		c, err := net.Dial(network, target)
		if err != nil {
			return netip.Addr{}, err
		}
		defer c.Close()
		addr, ok := c.LocalAddr().(*net.UDPAddr)
		if !ok {
			return netip.Addr{}, errors.New("the system names no address")
		}
		return addr.AddrPort().Addr().Unmap(), nil
	}
}

// wayOut finds the interfaces with the addresses that source returns. ifErr
// says why some may be missing.
func wayOut(family string, targets []string, ifaces []iface, ifErr error, source func(string) (netip.Addr, error)) protocol.SystemRoute {
	r := protocol.SystemRoute{Family: family}
	unknown := func(err error) protocol.SystemRoute {
		return protocol.SystemRoute{Family: family, State: protocol.RouteUnknown, Problem: err.Error()}
	}
	missing := 0
	for _, target := range targets {
		addr, err := source(target)
		if slices.ContainsFunc(noRoute, func(no error) bool { return errors.Is(err, no) }) {
			missing++
			continue
		}
		if err != nil {
			return unknown(withoutTarget(err))
		}
		var found []iface
		for _, i := range ifaces {
			if slices.ContainsFunc(i.addrs, func(p netip.Prefix) bool { return p.Addr() == addr }) {
				found = append(found, i)
			}
		}
		if len(found) != 1 {
			return unknown(errors.Join(errors.New("it is not clear which network interface has the address that the system chooses"), ifErr))
		}
		if name := found[0].name; !slices.Contains(r.Interfaces, name) {
			r.Interfaces = append(r.Interfaces, name)
		}
		r.State = protocol.RouteNormal
		if tunnel(found[0]) {
			r.State = protocol.RouteTunnel
		}
	}
	switch {
	case missing == len(targets):
		r.State = protocol.RouteNone
	case missing > 0 || len(r.Interfaces) > 1:
		r.State = protocol.RouteMixed
	}
	return r
}

// withoutTarget leaves the made-up targets out: nobody knows them.
func withoutTarget(err error) error {
	if op, ok := errors.AsType[*net.OpError](err); ok {
		return op.Err
	}
	return err
}

const (
	resolvConf = "/etc/resolv.conf"
	// Here systemd-resolved writes the servers that it asks itself, of all
	// networks together.
	resolvedConf = "/run/systemd/resolve/resolv.conf"
)

// Where systemd-resolved listens.
var resolvedStubs = []string{"127.0.0.53", "127.0.0.54"}

// dnsFromFiles also reads the second file if the first one only leads to
// systemd-resolved. If there is an error, something is missing.
func dnsFromFiles(main, resolved string) (all []protocol.SystemDNS, err error) {
	one, err := dnsFromFile(main)
	if err != nil {
		return nil, err
	}
	all = append(all, one)
	other := func(server string) bool { return !slices.Contains(resolvedStubs, server) }
	if len(one.Servers) == 0 || slices.ContainsFunc(one.Servers, other) {
		return all, nil
	}
	one, err = dnsFromFile(resolved)
	if err != nil {
		return all, err
	}
	return append(all, one), nil
}

func dnsFromFile(path string) (protocol.SystemDNS, error) {
	d := protocol.SystemDNS{Source: path, Servers: []string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return d, err
	}
	for line := range strings.Lines(string(b)) {
		// Comments begin with # or ;, so they are no "nameserver".
		words := strings.Fields(line)
		if len(words) < 2 || words[0] != "nameserver" {
			continue
		}
		// The system does not use what is no address either.
		if addr, err := netip.ParseAddr(words[1]); err == nil {
			d.Servers = append(d.Servers, addr.String())
		}
	}
	return d, nil
}

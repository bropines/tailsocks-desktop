package netask

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Which network and which of its DNS servers are asked is decided here, from
// plain data, so that it is tested on every system. Reading that data is the
// part of each system (tunservice and tunwin).

// Link is one network interface.
type Link struct {
	Name  string
	Index int
	LUID  uint64 // on Windows
	// Real: it is up and is certainly a network card, Ethernet or Wi-Fi. A
	// tunnel, a VPN, a bridge and everything that is not certain is not.
	Real   bool
	Tunnel bool // it is ours
	Addrs  []netip.Addr
}

// Route is one route of the system to other computers. The metric is the
// system's whole one, so the lowest wins.
type Route struct {
	Dst    netip.Prefix
	Index  int
	Metric uint64
	Many   bool // it goes through several interfaces
}

// Choose returns the real interface with the best default route. An error
// says why it is not certain which one that is. Routes of other interfaces,
// such as a VPN, do not count: the question leaves through a network card.
func Choose(links []Link, routes []Route) (Link, error) {
	byIndex := map[int]Link{}
	for _, l := range links {
		byIndex[l.Index] = l
	}
	chosen := 0
	for _, v6 := range []bool{false, true} {
		best, tie := Route{}, false
		for _, r := range routes {
			if r.Dst.Bits() != 0 || r.Dst.Addr().Is6() != v6 {
				continue
			}
			if r.Many {
				return Link{}, errors.New("the default route goes through several networks")
			}
			if l := byIndex[r.Index]; !l.Real || l.Tunnel {
				continue
			}
			switch {
			case best.Index == 0 || r.Metric < best.Metric:
				best, tie = r, false
			case r.Metric == best.Metric && r.Index != best.Index:
				tie = true
			}
		}
		switch {
		case best.Index == 0:
			continue
		case tie:
			return Link{}, errors.New("two networks have the same default route")
		case chosen != 0 && chosen != best.Index:
			return Link{}, errors.New("IPv4 and IPv6 use different networks")
		}
		chosen = best.Index
	}
	if chosen == 0 {
		return Link{}, errors.New("no network card has a default route")
	}
	return byIndex[chosen], nil
}

// Find puts the parts together: the interface, and of its DNS servers those
// that may be asked. servers asks the system for those of one interface.
func Find(links []Link, routes []Route, servers func(Link) ([]netip.Addr, error)) (n Network, err error) {
	l, err := Choose(links, routes)
	if err != nil {
		return n, fmt.Errorf("it is not certain which network is the current one: %w", err)
	}
	all, err := servers(l)
	if err != nil {
		return n, fmt.Errorf("the DNS servers of the current network are not known: %w", err)
	}
	n = Network{Interface: l.Name, Index: l.Index, LUID: l.LUID, Addrs: l.Addrs}
	tunnels := map[int]bool{}
	for _, l := range links {
		n.Own = append(n.Own, l.Addrs...)
		tunnels[l.Index] = l.Tunnel
	}
	var behind []netip.Prefix
	for _, r := range routes {
		// The exit node's own routes, /0 or its two halves, say nothing
		// about where one address is.
		if tunnels[r.Index] && r.Dst.Bits() > 1 {
			behind = append(behind, r.Dst)
		}
	}
	n.Servers, err = pick(all, n.Own, behind)
	return n, err
}

// pick keeps the order, and leaves out what may never be asked.
func pick(all, own []netip.Addr, behind []netip.Prefix) (good []netip.Addr, err error) {
	for _, s := range all {
		s = s.Unmap()
		in := func(p netip.Prefix) bool { return p.Contains(s) }
		if serverOK(s) && !slices.Contains(own, s) && !slices.ContainsFunc(behind, in) && !slices.Contains(good, s) {
			good = append(good, s)
		}
	}
	switch {
	case len(all) == 0:
		return nil, errors.New("the current network has no DNS servers that are known for certain")
	case len(good) == 0:
		return nil, errors.New("the current network's DNS servers are this computer itself or behind the tunnel, so none is asked")
	}
	return good[:min(len(good), MaxServers)], nil
}

// ParseResolvectl reads what "resolvectl dns NAME" prints, such as
// "Link 2 (eth0): 192.168.1.1 fe80::1%2". A server with a port or a name
// (DNS over TLS) is not understood, and then nothing is certain.
func ParseResolvectl(out string, l Link) (servers []netip.Addr, err error) {
	out = strings.TrimSpace(out)
	rest, ok := strings.CutPrefix(out, fmt.Sprintf("Link %d (%s):", l.Index, l.Name))
	if !ok || strings.Contains(rest, "\n") {
		return nil, fmt.Errorf("resolvectl says what is not understood: %.80q", out)
	}
	for _, f := range strings.Fields(rest) {
		a, err := parseServer(f, l)
		if err != nil {
			return nil, err
		}
		servers = append(servers, a)
	}
	return servers, nil
}

// ParseNmcli reads what "nmcli -t -e no -f IP4.DNS,IP6.DNS device show NAME"
// prints, such as "IP4.DNS[1]:192.168.1.1". An empty one is normal.
func ParseNmcli(out string, l Link) (servers []netip.Addr, err error) {
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		field, value, ok := strings.Cut(line, ":")
		name, number, has := strings.Cut(strings.TrimSuffix(field, "]"), "[")
		if n, err := strconv.Atoi(number); !ok || name != "IP4.DNS" && name != "IP6.DNS" || has && (err != nil || n < 1) {
			return nil, fmt.Errorf("nmcli says what is not understood: %.80q", line)
		}
		if value == "" && !has {
			continue
		}
		a, err := parseServer(value, l)
		if err != nil {
			return nil, err
		}
		servers = append(servers, a)
	}
	return servers, nil
}

// parseServer drops a zone only if it is the interface itself.
func parseServer(text string, l Link) (netip.Addr, error) {
	a, err := netip.ParseAddr(text)
	if err != nil {
		return a, fmt.Errorf("the DNS server %.80q is not understood", text)
	}
	if z := a.Zone(); z != "" && z != l.Name && z != strconv.Itoa(l.Index) {
		return a, fmt.Errorf("the DNS server %.80q belongs to another network", text)
	}
	return a.WithZone(""), nil
}

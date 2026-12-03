// Package wfpblock is the block of the TUN kill switch on Windows (Q31,
// docs/TUN.md): filters of the Windows Filtering Platform that let traffic
// out only through our tunnel and from our tailscaled.exe. They are objects
// of the system, not of a process, so they stay when everything of ours has
// ended, and through a restart of the computer.
//
// This file is the rules themselves, as plain data. It is built and tested on
// every system; only engine_windows.go talks to Windows.
//
// What the rules let through, and nothing else:
//   - our tailscaled.exe, by its full path, but not from the tunnel's address
//     through another adapter,
//   - everything on our tunnel, while tailscaled runs,
//   - loopback,
//   - DHCP and IPv6 neighbor discovery, without which no network comes up.
//
// DNS off the tunnel is closed for everyone, also for tailscaled.exe: its
// resolver at 100.100.100.100 answers other programs, and with an exit node
// and "allow LAN access" it would ask a server in the local network, which
// asks the internet for us. Upstream's own kill switch lets port 53 out.
//
// That also closes tailscaled's own lookups of its control server and the
// relays: on Windows Go's resolver makes them inside tailscaled.exe, on the
// same port, and a filter cannot tell the two apart. Through the tunnel they
// still work. Otherwise it uses the address that it saved earlier, or the
// relays' lookup over HTTPS; docs/TUN.md says for which servers that is
// enough.
package wfpblock

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/netip"
)

// The names of our objects in Windows. They never change: an uninstall of any
// later version must find what this one made. `netsh wfp show filters` shows
// them, and the provider's name is what a user would search for.
const (
	ProviderID   = "{7e217cc2-bf1e-41ae-9808-1634adcf6f29}"
	SublayerID   = "{0058da46-8d35-4586-ad73-4dbbf290fd0d}"
	ProviderName = "TailSocks kill switch"
	SublayerName = "TailSocks kill switch: only the tunnel may be used"

	// namespace makes the IDs of the filters: each is the UUID (version 5) of
	// its name in it. rules_test.go has the list, so that none changes by
	// accident.
	namespace = "6b4cdd7b-e9a4-4c89-bd68-4daa734bc96a"
)

// Layer is where Windows asks the filters.
type Layer int

const (
	ConnectV4 Layer = iota // what a program on this computer sends first
	ConnectV6
	AcceptV4 // what it receives first
	AcceptV6
	ForwardV4 // what this computer passes on, for a VM or a container
	ForwardV6
	layers
)

func (l Layer) String() string {
	return [...]string{"connect-v4", "connect-v6", "accept-v4", "accept-v6", "forward-v4", "forward-v6"}[l]
}

// V6 reports whether the layer sees IPv6.
func (l Layer) V6() bool { return l%2 == 1 }

// Forward reports whether the layer sees packets that are passed on.
func (l Layer) Forward() bool { return l >= ForwardV4 }

// Life is how long Windows keeps a filter.
type Life int

const (
	// Persistent filters work from the start of the filtering service on,
	// through every restart of the computer, until they are deleted.
	Persistent Life = iota
	// BootTime filters work only before that service has started. Windows
	// does not accept a filter that is both, so the block has two sets.
	BootTime
	// UntilRestart filters are the tunnel's: its number changes with every
	// start of tailscaled, and Windows may give the old one to another
	// program's adapter. On the real system they do not even last until a
	// restart: they are in a session that ends with the service's process
	// (engine_windows.go), so a crash of the service closes the tunnel's
	// number by itself. The name is older than that.
	UntilRestart
	// OneLookup filters end with a session of their own, see lookup.go.
	OneLookup
)

func (l Life) String() string { return [...]string{"persistent", "boot", "tunnel", "lookup"}[l] }

// Field is what a condition looks at.
type Field int

const (
	App          Field = iota + 1 // the sending or receiving program, by its path
	Loopback                      // the packet never leaves the computer
	Protocol                      // 6 TCP, 17 UDP, 58 ICMPv6
	LocalPort                     // for ICMP the type
	RemotePort                    // for ICMP the code
	LocalAddr                     //
	RemoteAddr                    //
	Interface                     // the adapter of the local address; for Forward the one it came in on
	OutInterface                  // Forward only: the adapter it leaves through
	NotNextHop                    // Connect only: it leaves through another adapter than this one
	NotLoopback                   // the opposite of Loopback
	User                          // Connect and Accept: the user of the program, see LookupUser
)

// Cond is one condition. Only the value of its field is used. A filter
// matches if for every field that it names one of that field's conditions
// holds: Windows joins the same field with "or" and different ones with "and".
type Cond struct {
	Field Field
	Num   uint16       // Protocol, LocalPort, RemotePort
	Net   netip.Prefix // LocalAddr, RemoteAddr
	Path  string       // App
	LUID  uint64       // Interface, OutInterface, NotNextHop
	SDDL  string       // User
}

// Filter is one filter of ours.
type Filter struct {
	ID     string // "{...}", lower case
	Name   string
	Layer  Layer
	Life   Life
	Permit bool
	Weight uint64
	Conds  []Cond
}

// Within our sublayer the matching filter with the highest weight decides.
// The block has the lowest and no condition, so it gets all the rest.
const (
	weightStray  = 16 // blocks tailscaled's tunnel connections elsewhere
	weightOwn    = 15 // the tunnel, loopback
	weightLookup = 15 // one lookup in the network's DNS, see lookup.go
	weightDNS    = 14 // blocks ports 53 and 853, also for tailscaled
	weightDaemon = 13 // tailscaled
	weightKnown  = 12 // DHCP, neighbor discovery
	weightBlock  = 0
)

const (
	protoTCP    = 6
	protoUDP    = 17
	protoICMPv6 = 58
)

var (
	broadcast      = netip.MustParsePrefix("255.255.255.255/32")
	linkLocal      = netip.MustParsePrefix("fe80::/10")
	allRouters     = netip.MustParsePrefix("ff02::2/128")
	dhcpLinkLocal  = netip.MustParsePrefix("ff02::1:2/128")
	dhcpSiteLocal  = netip.MustParsePrefix("ff05::1:3/128")
	alePerProtocol = [2][2]Layer{{ConnectV4, AcceptV4}, {ConnectV6, AcceptV6}} // [v6][inbound]
)

// id is the UUID, version 5, of name in our namespace.
func id(name string) string {
	ns, err := hex.DecodeString(namespace[0:8] + namespace[9:13] + namespace[14:18] + namespace[19:23] + namespace[24:])
	if err != nil || len(ns) != 16 {
		panic("wfpblock: bad namespace")
	}
	h := sha1.Sum(append(ns, name...))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("{%x-%x-%x-%x-%x}", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// set collects the filters of one life.
type set struct {
	life    Life
	filters []Filter
}

// add makes one filter. Its ID comes from its life, layer and name, so a rule
// whose conditions change must get a new name: Windows cannot change a filter,
// and an older version's filter with the same ID would be taken for this one.
func (s *set) add(name string, layer Layer, permit bool, weight uint64, conds ...Cond) {
	full := fmt.Sprintf("%s/%s/%s", s.life, layer, name)
	s.filters = append(s.filters, Filter{
		ID: id(full), Name: "TailSocks kill switch: " + full,
		Layer: layer, Life: s.life, Permit: permit, Weight: weight, Conds: conds,
	})
}

func num(f Field, n uint16) Cond        { return Cond{Field: f, Num: n} }
func addr(f Field, p netip.Prefix) Cond { return Cond{Field: f, Net: p} }
func udp(local, remote uint16) []Cond {
	return []Cond{num(Protocol, protoUDP), num(LocalPort, local), num(RemotePort, remote)}
}
func icmp6(kind uint16, more ...Cond) []Cond {
	return append([]Cond{num(Protocol, protoICMPv6), num(LocalPort, kind), num(RemotePort, 0)}, more...)
}

// network adds what every network needs to come up, and the block itself.
func (s *set) network() {
	for l := ConnectV4; l <= AcceptV6; l++ {
		s.add("loopback", l, true, weightOwn, Cond{Field: Loopback})
	}
	// DHCP. A request goes to everyone; a renewal that is sent to the server
	// alone is not let out, and the client then asks everyone again.
	s.add("dhcp-request", ConnectV4, true, weightKnown, append(udp(68, 67), addr(RemoteAddr, broadcast))...)
	s.add("dhcp-answer", AcceptV4, true, weightKnown, udp(68, 67)...)
	s.add("dhcp-request", ConnectV6, true, weightKnown,
		append(udp(546, 547), addr(LocalAddr, linkLocal), addr(RemoteAddr, dhcpLinkLocal), addr(RemoteAddr, dhcpSiteLocal))...)
	s.add("dhcp-answer", AcceptV6, true, weightKnown,
		append(udp(546, 547), addr(LocalAddr, linkLocal), addr(RemoteAddr, linkLocal))...)
	// IPv6 neighbor discovery: router solicitation and advertisement,
	// neighbor solicitation and advertisement, redirect.
	s.add("nd-133", ConnectV6, true, weightKnown, icmp6(133, addr(RemoteAddr, allRouters))...)
	s.add("nd-134", AcceptV6, true, weightKnown, icmp6(134, addr(RemoteAddr, linkLocal))...)
	for _, kind := range []uint16{135, 136} {
		for _, l := range alePerProtocol[1] {
			s.add(fmt.Sprintf("nd-%d", kind), l, true, weightKnown, icmp6(kind)...)
		}
	}
	s.add("nd-137", AcceptV6, true, weightKnown, icmp6(137, addr(RemoteAddr, linkLocal))...)
	for l := Layer(0); l < layers; l++ {
		s.add("block", l, false, weightBlock)
	}
}

// Base returns the filters that make the block, for the tailscaled.exe at
// path. They never change while the block is on. The filters for the time
// before the filtering service runs name no program and no tunnel: neither
// can run that early.
func Base(tailscaled string) []Filter {
	p := set{life: Persistent}
	for l := ConnectV4; l <= AcceptV6; l++ {
		// Install always makes these anew, so the weight may differ from an
		// older version's under the same ID.
		p.add("tailscaled", l, true, weightDaemon, Cond{Field: App, Path: tailscaled})
	}
	// In both directions: after a packet from such a port is let in, Windows
	// lets the answers out. No program is named, though everyone else's are
	// blocked anyway. At boot nothing has a permit that this would overrule.
	for l := ConnectV4; l <= AcceptV6; l++ {
		p.add("dns", l, false, weightDNS,
			num(Protocol, protoTCP), num(Protocol, protoUDP), num(RemotePort, 53), num(RemotePort, 853))
	}
	p.network()
	b := set{life: BootTime}
	b.network()
	return append(p.filters, b.filters...)
}

// Tunnel returns the filters that open our tunnel, the adapter with this
// number (LUID), and keep the connections of the tailscaled.exe at this path
// in it. The number is another one after every start of tailscaled, and
// Windows may give an old one to another program's adapter, so these are only
// there while our tailscaled runs.
func Tunnel(tailscaled string, luid uint64) []Filter {
	t := set{life: UntilRestart}
	// tailscaled gives a connection that is meant for the tunnel the tunnel's
	// address (patch 88). Interface is the adapter of that address, not the
	// one that the packet leaves through. Windows' strong host sends keep the
	// two the same; with weak ones they can differ, and then "tunnel" below
	// and "tailscaled" would both let it out.
	//
	// Windows asks this when the flow starts and when the filters change, but
	// not when a route does (ALE reauthorization). If it does not know the
	// next hop when it asks again, the connection may be blocked and has to
	// be made anew: NOT CHECKED, like all of this. The filter comes first and
	// goes last, so that the tunnel is never open without it.
	for l := ConnectV4; l <= ConnectV6; l++ {
		t.add("stray", l, false, weightStray,
			Cond{Field: App, Path: tailscaled}, Cond{Field: Interface, LUID: luid},
			Cond{Field: NotNextHop, LUID: luid}, Cond{Field: NotLoopback})
	}
	for l := ConnectV4; l <= AcceptV6; l++ {
		t.add("tunnel", l, true, weightOwn, Cond{Field: Interface, LUID: luid})
	}
	for l := ForwardV4; l <= ForwardV6; l++ {
		t.add("from-tunnel", l, true, weightOwn, Cond{Field: Interface, LUID: luid})
		t.add("to-tunnel", l, true, weightOwn, Cond{Field: OutInterface, LUID: luid})
	}
	return t.filters
}

// TunnelIDs are the IDs of the filters of Tunnel, whatever the program and
// the number.
func TunnelIDs() []string { return ids(Tunnel("", 0)) }

func ids(fs []Filter) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.ID
	}
	return out
}

package wfpblock

import (
	"cmp"
	_ "embed"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write testdata/ids.txt anew; only for a filter that is new")

// In the program, so that it is also there where the tests run without the
// sources, as in the kit for Windows.
//
//go:embed testdata/ids.txt
var knownIDs string

const (
	ours     = `C:\Program Files\TailSocks\tailscaled.exe`
	browser  = `C:\Program Files\Browser\browser.exe`
	svchost  = `C:\Windows\System32\svchost.exe`
	tunLUID  = uint64(0x35000001000000)
	ethernet = uint64(0x6000001000000)
	otherVPN = uint64(0x35000002000000)
)

// packet is what Windows shows the filters of one layer.
type packet struct {
	layer        Layer
	app          string
	loopback     bool
	proto        uint16
	lport, rport uint16
	laddr, raddr string
	iface, out   uint64
	next         uint64 // the adapter it leaves through; 0 is iface
	user         string // "LS" or another one, see LookupUser
}

func (c Cond) holds(p packet) bool {
	in := func(s string) bool {
		a, err := netip.ParseAddr(s)
		return err == nil && c.Net.Contains(a)
	}
	switch c.Field {
	case App:
		return p.app == c.Path
	case Loopback:
		return p.loopback
	case Protocol:
		return p.proto == c.Num
	case LocalPort:
		return p.lport == c.Num
	case RemotePort:
		return p.rport == c.Num
	case LocalAddr:
		return in(p.laddr)
	case RemoteAddr:
		return in(p.raddr)
	case Interface:
		return p.iface == c.LUID
	case OutInterface:
		return p.out == c.LUID
	case NotNextHop:
		return cmp.Or(p.next, p.iface) != c.LUID
	case NotLoopback:
		return !p.loopback
	case User:
		return p.user != "" && strings.HasSuffix(c.SDDL, ";"+p.user+")")
	}
	panic("unknown field")
}

// matches is Windows' rule: "or" within a field, "and" between fields.
func (f Filter) matches(p packet) bool {
	if f.Layer != p.layer {
		return false
	}
	fields := map[Field]bool{}
	for _, c := range f.Conds {
		fields[c.Field] = fields[c.Field] || c.holds(p)
	}
	for _, ok := range fields {
		if !ok {
			return false
		}
	}
	return true
}

// decide is what our sublayer says: the matching filter with the highest
// weight. boot is the time before the filtering service has started.
func decide(t *testing.T, fs []Filter, boot bool, p packet) (permit bool, by string) {
	t.Helper()
	var best *Filter
	for i, f := range fs {
		if (f.Life == BootTime) != boot || !f.matches(p) {
			continue
		}
		if best != nil && best.Weight == f.Weight && best.Permit != f.Permit {
			t.Fatalf("%q and %q have the same weight and disagree about %+v", best.Name, f.Name, p)
		}
		if best == nil || f.Weight > best.Weight {
			best = &fs[i]
		}
	}
	if best == nil {
		return true, "no filter: Windows lets it through"
	}
	return best.Permit, best.Name
}

func addrs(l Layer) (local, lan, internet, dns string) {
	if l.V6() {
		return "2001:db8:1::5", "2001:db8:1::1", "2606:4700::1111", "2001:4860:4860::8888"
	}
	return "192.168.1.5", "192.168.1.1", "93.184.216.34", "8.8.8.8"
}

func TestWhatGetsOut(t *testing.T) {
	up := append(Base(ours), Tunnel(ours, tunLUID)...)
	down := Base(ours)
	type c struct {
		name   string
		fs     []Filter
		boot   bool
		p      packet
		permit bool
	}
	var cases []c
	for l := ConnectV4; l <= AcceptV6; l++ {
		local, lan, internet, dns := addrs(l)
		web := packet{layer: l, app: browser, proto: protoTCP, lport: 50000, rport: 443, laddr: local, raddr: internet, iface: ethernet}
		viaTunnel := web
		viaTunnel.iface, viaTunnel.laddr = tunLUID, "100.64.0.5"
		daemon := web
		daemon.app = ours
		loop := web
		loop.loopback, loop.raddr = true, "127.0.0.1"
		stale := viaTunnel
		stale.iface = otherVPN
		if l <= ConnectV6 {
			// What tailscaled means for the tunnel has the tunnel's address
			// and must not leave through another adapter.
			inside := viaTunnel
			inside.app = ours
			strayed := inside
			strayed.next = ethernet
			itself := strayed
			itself.loopback = true
			cases = append(cases,
				c{"tailscaled, through the tunnel", up, false, inside, true},
				c{"tailscaled, the tunnel's address through another adapter", up, false, strayed, false},
				c{"tailscaled to itself at the tunnel's address", up, false, itself, true},
				// CONTROL: the filters that are always there do not stop it.
				c{"the same without the tunnel's filters", down, false, strayed, true},
			)
		}
		cases = append(cases,
			c{"a program, directly", up, false, web, false},
			c{"a program, through the tunnel", up, false, viaTunnel, true},
			c{"tailscaled, directly", up, false, daemon, true},
			c{"loopback", up, false, loop, true},
			c{"a program, through another VPN's adapter", up, false, stale, false},
			// tailscaled has ended: the tunnel's filters are gone.
			c{"a program, directly, TUN down", down, false, web, false},
			c{"the old tunnel's number, TUN down", down, false, viaTunnel, false},
			c{"tailscaled, directly, TUN down", down, false, daemon, true},
			// Before the filtering service: nothing of ours can run yet.
			c{"a program, at boot", up, true, web, false},
			c{"tailscaled's path, at boot", up, true, daemon, false},
			c{"the tunnel's number, at boot", up, true, viaTunnel, false},
			c{"loopback, at boot", up, true, loop, true},
		)
		// DNS is the leak that upstream's kill switch has. Every way of it
		// off the tunnel is blocked, also the system's own resolver.
		for _, proto := range []uint16{protoUDP, protoTCP} {
			for _, port := range []uint16{53, 853, 443, 5353, 5355} {
				for _, to := range []string{lan, dns} {
					for _, app := range []string{browser, svchost} {
						q := packet{layer: l, app: app, proto: proto, lport: 50001, rport: port, laddr: local, raddr: to, iface: ethernet}
						name := fmt.Sprintf("DNS %d/%d to %s by %s", proto, port, to, app)
						cases = append(cases, c{name, up, false, q, false}, c{name + ", TUN down", down, false, q, false}, c{name + ", at boot", up, true, q, false})
					}
				}
			}
		}
		// Also from tailscaled.exe, whose resolver answers other programs.
		// Its other connections, its DNS through the tunnel and on this
		// computer still work. A packet that came in must not open the way.
		for _, proto := range []uint16{protoUDP, protoTCP} {
			for _, port := range []uint16{53, 853} {
				for _, to := range []string{lan, dns} {
					q := packet{layer: l, app: ours, proto: proto, lport: 50001, rport: port, laddr: local, raddr: to, iface: ethernet}
					in, here := q, q
					in.iface, in.laddr = tunLUID, "100.64.0.5"
					here.loopback, here.raddr = true, "127.0.0.1"
					name := fmt.Sprintf("tailscaled's DNS %d/%d to %s", proto, port, to)
					cases = append(cases,
						c{name, up, false, q, false}, c{name + ", TUN down", down, false, q, false},
						c{name + ", through the tunnel", up, false, in, true},
						c{name + ", on this computer", down, false, here, true})
				}
			}
			stun := packet{layer: l, app: ours, proto: proto, lport: 53, rport: 3478, laddr: local, raddr: internet, iface: ethernet}
			cases = append(cases, c{"CONTROL: tailscaled from port 53 to another one", up, false, stun, true})
		}
		magic := packet{layer: l, app: svchost, proto: protoUDP, lport: 50001, rport: 53, laddr: "100.64.0.5", raddr: "100.100.100.100", iface: tunLUID}
		cases = append(cases, c{"DNS through the tunnel", up, false, magic, true})
	}
	for _, boot := range []bool{false, true} {
		for _, fs := range [][]Filter{up, down} {
			cases = append(cases,
				c{"DHCP request", fs, boot, packet{layer: ConnectV4, app: svchost, proto: protoUDP, lport: 68, rport: 67, laddr: "0.0.0.0", raddr: "255.255.255.255", iface: ethernet}, true},
				c{"DHCP answer", fs, boot, packet{layer: AcceptV4, app: svchost, proto: protoUDP, lport: 68, rport: 67, laddr: "192.168.1.5", raddr: "192.168.1.1", iface: ethernet}, true},
				// The ports of DHCP are no way out to the internet.
				c{"DHCP's ports to the internet", fs, boot, packet{layer: ConnectV4, app: browser, proto: protoUDP, lport: 68, rport: 67, laddr: "192.168.1.5", raddr: "8.8.8.8", iface: ethernet}, false},
				c{"DHCPv6 request", fs, boot, packet{layer: ConnectV6, app: svchost, proto: protoUDP, lport: 546, rport: 547, laddr: "fe80::5", raddr: "ff02::1:2", iface: ethernet}, true},
				c{"DHCPv6 answer", fs, boot, packet{layer: AcceptV6, app: svchost, proto: protoUDP, lport: 546, rport: 547, laddr: "fe80::5", raddr: "fe80::1", iface: ethernet}, true},
				c{"DHCPv6's ports to the internet", fs, boot, packet{layer: ConnectV6, app: browser, proto: protoUDP, lport: 546, rport: 547, laddr: "2001:db8:1::5", raddr: "2606:4700::1111", iface: ethernet}, false},
				c{"router solicitation", fs, boot, packet{layer: ConnectV6, proto: protoICMPv6, lport: 133, laddr: "fe80::5", raddr: "ff02::2", iface: ethernet}, true},
				c{"router advertisement", fs, boot, packet{layer: AcceptV6, proto: protoICMPv6, lport: 134, laddr: "fe80::5", raddr: "fe80::1", iface: ethernet}, true},
				c{"a router advertisement from the internet", fs, boot, packet{layer: AcceptV6, proto: protoICMPv6, lport: 134, laddr: "2001:db8:1::5", raddr: "2606:4700::1111", iface: ethernet}, false},
				c{"neighbor solicitation, out", fs, boot, packet{layer: ConnectV6, proto: protoICMPv6, lport: 135, laddr: "fe80::5", raddr: "fe80::1", iface: ethernet}, true},
				c{"neighbor advertisement, in", fs, boot, packet{layer: AcceptV6, proto: protoICMPv6, lport: 136, laddr: "fe80::5", raddr: "fe80::1", iface: ethernet}, true},
				c{"ping over IPv6", fs, boot, packet{layer: ConnectV6, app: browser, proto: protoICMPv6, lport: 128, laddr: "2001:db8:1::5", raddr: "2606:4700::1111", iface: ethernet}, false},
				c{"ping over IPv4", fs, boot, packet{layer: ConnectV4, app: browser, proto: 1, lport: 8, laddr: "192.168.1.5", raddr: "8.8.8.8", iface: ethernet}, false},
				c{"a connection from the LAN", fs, boot, packet{layer: AcceptV4, app: svchost, proto: protoTCP, lport: 445, rport: 50002, laddr: "192.168.1.5", raddr: "192.168.1.9", iface: ethernet}, false},
			)
		}
	}
	// What a VM or a container sends is passed on, not sent by a program.
	for _, l := range []Layer{ForwardV4, ForwardV6} {
		local, _, internet, _ := addrs(l)
		direct := packet{layer: l, laddr: local, raddr: internet, iface: ethernet + 1, out: ethernet}
		out := direct
		out.out = tunLUID
		back := packet{layer: l, laddr: internet, raddr: local, iface: tunLUID, out: ethernet + 1}
		cases = append(cases,
			c{"a VM, directly", up, false, direct, false},
			c{"a VM, through the tunnel", up, false, out, true},
			c{"the answer for a VM, from the tunnel", up, false, back, true},
			c{"a VM, TUN down", down, false, out, false},
			c{"a VM, at boot", up, true, out, false},
		)
	}
	for _, c := range cases {
		if got, by := decide(t, c.fs, c.boot, c.p); got != c.permit {
			t.Errorf("%s, %s: permit = %v by %q, want %v\n%+v", c.name, c.p.layer, got, by, c.permit, c.p)
		}
	}
}

// TestShape checks what the cases above cannot: that nothing falls through,
// and that no filter is wider than its name says.
func TestShape(t *testing.T) {
	all := append(Base(ours), Tunnel(ours, tunLUID)...)
	seen := map[string]string{}
	blocks := map[string]int{}
	for _, f := range all {
		if other, dup := seen[f.ID]; dup {
			t.Errorf("%q and %q have the same ID", f.Name, other)
		}
		seen[f.ID] = f.Name
		if !strings.HasPrefix(f.Name, "TailSocks kill switch: ") {
			t.Errorf("%q does not say whose it is", f.Name)
		}
		switch {
		case !f.Permit && strings.HasSuffix(f.Name, "/dns"): // in addition to the block
			if f.Life != Persistent || f.Weight <= weightDaemon || f.Weight >= weightOwn {
				t.Errorf("%q must outweigh tailscaled's permit, but not the tunnel's", f.Name)
			}
		case !f.Permit && strings.HasSuffix(f.Name, "/stray"): // the same
			if f.Life != UntilRestart || f.Weight <= weightOwn || f.Conds[0] != (Cond{Field: App, Path: ours}) {
				t.Errorf("%q must outweigh the tunnel's permit, but only for tailscaled", f.Name)
			}
		case !f.Permit && (len(f.Conds) != 0 || f.Weight != weightBlock):
			t.Errorf("%q: a block with conditions or a weight leaves a hole", f.Name)
		case !f.Permit:
			blocks[fmt.Sprint(f.Life, f.Layer)]++
		case len(f.Conds) == 0:
			t.Errorf("%q permits everything", f.Name)
		case f.Weight <= weightBlock:
			t.Errorf("%q does not outweigh the block", f.Name)
		}
		for _, c := range f.Conds {
			early := c.Field == App || c.Field == Interface || c.Field == OutInterface || c.Field == NotNextHop
			if f.Life == BootTime && early {
				t.Errorf("%q: before the filtering service there is no program and no tunnel to name", f.Name)
			}
			if (c.Field == Interface || c.Field == OutInterface || c.Field == NotNextHop) && f.Life != UntilRestart {
				t.Errorf("%q: an adapter's number must not outlive a restart", f.Name)
			}
			if c.Field == OutInterface && !f.Layer.Forward() {
				t.Errorf("%q: only passed-on packets have an adapter to leave through", f.Name)
			}
			if c.Net.IsValid() && c.Net.Addr().Is6() != f.Layer.V6() {
				t.Errorf("%q: the address %v is of the other protocol", f.Name, c.Net)
			}
		}
	}
	for _, life := range []Life{Persistent, BootTime} {
		for l := Layer(0); l < layers; l++ {
			if blocks[fmt.Sprint(life, l)] != 1 {
				t.Errorf("%v, %v: %d blocks, want 1", life, l, blocks[fmt.Sprint(life, l)])
			}
		}
	}
	// The tunnel's filters must be the same ones for every number, or an
	// old one could not be found and removed.
	if a, b := ids(Tunnel(ours, 1)), ids(Tunnel(browser, 2)); !slices.Equal(a, b) || !slices.Equal(a, TunnelIDs()) {
		t.Error("the IDs of the tunnel's filters depend on its number or the program")
	}
	// Another path is another program.
	if a, b := ids(Base(ours)), ids(Base(browser)); !slices.Equal(a, b) {
		t.Error("the IDs depend on the path: a moved tailscaled.exe would leave filters behind")
	}
}

// TestIDs keeps the IDs the same forever: a later version must find and
// remove what this one made.
func TestIDs(t *testing.T) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s provider\n%s sublayer\n", ProviderID, SublayerID)
	for _, f := range append(Base(ours), Tunnel(ours, tunLUID)...) {
		fmt.Fprintf(&b, "%s %s\n", f.ID, strings.TrimPrefix(f.Name, "TailSocks kill switch: "))
	}
	const path = "testdata/ids.txt"
	if *update {
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if b.String() != knownIDs {
		t.Errorf("the IDs or names changed. A changed rule needs a new name, and the old ID must stay known for removal.\ngot:\n%s", b.String())
	}
}

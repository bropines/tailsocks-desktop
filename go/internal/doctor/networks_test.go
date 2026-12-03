package doctor

import (
	"fmt"
	"net"
	"net/netip"
	"testing"
)

func TestVPNNetworks(t *testing.T) {
	const (
		tun = net.FlagUp | net.FlagPointToPoint
		lan = net.FlagUp | net.FlagBroadcast
	)
	addrs := func(list ...string) (out []netip.Prefix) {
		for _, s := range list {
			out = append(out, netip.MustParsePrefix(s))
		}
		return out
	}
	route := func(i, dst string) osRoute { return osRoute{i, netip.MustParsePrefix(dst)} }
	netbird := []process{{7, "netbird"}}
	for _, tt := range []struct {
		what      string
		ifaces    []iface
		routes    []osRoute
		processes []process
		want      string
	}{
		{"nothing", nil, nil, nil, "[]"},
		{"NetBird by its address", []iface{{"wt0", tun, addrs("100.90.1.2/16")}}, nil, netbird,
			"[{100.90.0.0/16 wt0 NetBird}]"},
		{"NetBird by its route", []iface{{"utun100", tun, addrs("100.90.1.2/32")}},
			[]osRoute{route("utun100", "100.90.0.0/16"), route("en0", "192.168.1.0/24")}, netbird,
			"[{100.90.0.0/16 utun100 NetBird}]"},
		{"Windows' adapters have neither flag", []iface{{"wt0", net.FlagUp, addrs("100.90.1.2/16")}}, nil,
			[]process{{7, "NetBird.exe"}}, "[{100.90.0.0/16 wt0 NetBird}]"},
		{"another program, or NetBird does not run", []iface{{"wt0", tun, addrs("100.90.1.2/16")}, {"wg0", tun, addrs("10.8.0.2/24")}},
			nil, []process{{7, "netbird-ui"}}, "[{100.90.0.0/16 wt0 } {10.8.0.0/24 wg0 }]"},
		{"networks behind it, one inside another", []iface{{"wt0", tun, addrs("100.90.1.2/16", "fd12:3456::2/64")}},
			[]osRoute{route("wt0", "10.20.0.0/16"), route("wt0", "10.20.30.0/24"), route("wt0", "100.90.0.0/16")}, netbird,
			"[{10.20.0.0/16 wt0 NetBird} {100.90.0.0/16 wt0 NetBird} {fd12:3456::/64 wt0 NetBird}]"},
		{"not a single private network", []iface{{"tun0", tun, addrs("10.8.0.2/32", "fe80::1/64", "198.51.100.2/24")}}, []osRoute{
			route("tun0", "0.0.0.0/0"), route("tun0", "0.0.0.0/1"), route("tun0", "128.0.0.0/1"), route("tun0", "::/0"),
			route("tun0", "8000::/1"), route("tun0", "224.0.0.0/4"), route("tun0", "10.0.0.0/7"), route("tun0", "192.0.0.0/8"),
		}, nil, "[]"},
		{"the official client", []iface{{"utun4", tun, addrs("100.70.1.2/32", "fd7a:115c:a1e0::1/128")}},
			[]osRoute{route("utun4", "100.64.0.0/10"), route("utun4", "fd7a:115c:a1e0::/48"), route("utun4", "10.1.0.0/16")}, nil,
			"[{10.1.0.0/16 utun4 Tailscale}]"},
		{"not a VPN", []iface{
			{"en0", lan, addrs("192.168.1.5/24")},
			{"lo0", net.FlagUp | net.FlagLoopback, addrs("10.0.0.1/8")},
			{"wg1", net.FlagPointToPoint, addrs("10.9.0.2/24")}, // it is down
		}, []osRoute{route("en0", "10.0.0.0/8")}, netbird, "[]"},
	} {
		if got := fmt.Sprint(vpnNetworks(tt.ifaces, tt.routes, tt.processes)); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.what, got, tt.want)
		}
	}
}

func TestPrivate(t *testing.T) {
	for s, want := range map[string]bool{
		"10.0.0.0/8": true, "10.0.0.0/7": false, "100.64.0.0/10": true, "100.0.0.0/8": false, "172.32.0.0/16": false,
		"192.168.1.1/32": true, "fd00::/8": true, "fe80::/10": false, "2000::/3": false, "192.0.2.0/24": false,
	} {
		if got := Private(netip.MustParsePrefix(s)); got != want {
			t.Errorf("%s: %v, want %v", s, got, want)
		}
	}
}

// This computer's own networks are not printed: they are private.
func TestNetworksReadsThisSystem(t *testing.T) {
	if _, err := interfaces(); err != nil {
		t.Error("the interfaces cannot be read")
	}
	routes, err := osRoutes()
	if err != nil {
		t.Fatal("the routes cannot be read")
	}
	loopback := false
	for _, r := range routes {
		if !r.dst.IsValid() || r.iface == "" {
			t.Error("a route has no network or no interface")
		}
		loopback = loopback || r.dst.Contains(netip.MustParseAddr("127.0.0.1"))
	}
	if !loopback {
		t.Error("no route leads to 127.0.0.1")
	}
	all, err := Networks()
	if err != nil {
		t.Error("the networks cannot be read")
	}
	for _, n := range all {
		if !worthOffering(n.Prefix) || n.Interface == "" {
			t.Error("a network is not a single private one, or has no interface")
		}
	}
}

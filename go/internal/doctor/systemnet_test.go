package doctor

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestWayOut(t *testing.T) {
	prefix := func(s string) []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix(s)} }
	const lan = net.FlagUp | net.FlagBroadcast
	ifaces := []iface{
		{"en0", lan, prefix("192.168.1.5/24")},
		{"utun4", net.FlagUp | net.FlagPointToPoint, prefix("10.8.0.2/32")},
		{"one", lan, prefix("10.1.1.1/24")},
		{"two", lan, prefix("10.1.1.1/16")},
	}
	failed := errors.New("the reason")
	none := &net.OpError{Op: "dial", Net: "udp4", Addr: &net.UDPAddr{IP: net.IPv4(64, 0, 0, 1)}, Err: os.NewSyscallError("connect", noRoute[0])}
	route := func(state string, names ...string) protocol.SystemRoute {
		return protocol.SystemRoute{Family: "ipv4", State: state, Interfaces: names}
	}
	for _, tt := range []struct {
		what    string
		answers [2]any // an address or an error
		want    protocol.SystemRoute
	}{
		{"a normal network", [2]any{"192.168.1.5", "192.168.1.5"}, route(protocol.RouteNormal, "en0")},
		{"a VPN", [2]any{"10.8.0.2", "10.8.0.2"}, route(protocol.RouteTunnel, "utun4")},
		{"one half through a VPN", [2]any{"10.8.0.2", "192.168.1.5"}, route(protocol.RouteMixed, "utun4", "en0")},
		{"one half cannot be reached", [2]any{none, "192.168.1.5"}, route(protocol.RouteMixed, "en0")},
		{"no way", [2]any{none, none}, route(protocol.RouteNone)},
		{"an error is not no way", [2]any{"192.168.1.5", failed}, route(protocol.RouteUnknown)},
		{"an address that nothing has", [2]any{"10.9.9.9", "10.9.9.9"}, route(protocol.RouteUnknown)},
		{"an address that two have", [2]any{"10.1.1.1", "10.1.1.1"}, route(protocol.RouteUnknown)},
	} {
		asked := 0
		got := wayOut("ipv4", internet4, ifaces, nil, func(string) (netip.Addr, error) {
			asked++
			if err, ok := tt.answers[asked-1].(error); ok {
				return netip.Addr{}, err
			}
			return netip.MustParseAddr(tt.answers[asked-1].(string)), nil
		})
		if (got.Problem != "") != (got.State == protocol.RouteUnknown) {
			t.Errorf("%s: %+v", tt.what, got)
		}
		got.Problem = ""
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.what, got, tt.want)
		}
	}

	// The reasons are there, without the made-up target.
	refused := &net.OpError{Op: "dial", Net: "udp4", Addr: &net.UDPAddr{IP: net.IPv4(64, 0, 0, 1)}, Err: failed}
	r := wayOut("ipv4", internet4, ifaces, nil, func(string) (netip.Addr, error) { return netip.Addr{}, refused })
	if r.Problem != "the reason" {
		t.Errorf("%+v", r)
	}
	r = wayOut("ipv4", internet4, nil, failed, func(string) (netip.Addr, error) { return netip.MustParseAddr("10.9.9.9"), nil })
	if !strings.Contains(r.Problem, "the reason") {
		t.Errorf("%+v", r)
	}
}

// Addresses of this computer need no network, and nothing is sent.
func TestSourceOf(t *testing.T) {
	if addr, err := sourceOf("udp4")("127.0.0.1:9"); err != nil || addr != netip.MustParseAddr("127.0.0.1") {
		t.Errorf("%v, %v", addr, err)
	}
	if addr, err := sourceOf("udp4")("[::1]:9"); err == nil {
		t.Errorf("IPv6 with udp4: %v without an error", addr)
	}
}

func TestDNSFromFiles(t *testing.T) {
	dir := t.TempDir()
	file := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	real := file("real", "# nameserver 192.0.2.1\n;nameserver 192.0.2.2\nsearch a.example\nnameserver\t192.168.1.1\r\n"+
		"nameserver fe80::1%en0 # comment\nnameserver name.example\nnameserver\noptions edns0\nnameserver 2001:db8::53")
	stub := file("stub", "nameserver 127.0.0.53\noptions edns0 trust-ad\n")
	empty := file("empty", "")
	missing := filepath.Join(dir, "missing")
	servers := protocol.SystemDNS{Source: real, Servers: []string{"192.168.1.1", "fe80::1%en0", "2001:db8::53"}}
	local := protocol.SystemDNS{Source: stub, Servers: []string{"127.0.0.53"}}
	for _, tt := range []struct {
		what, main, resolved string
		want                 []protocol.SystemDNS
		fails                bool
	}{
		{"its own servers", real, stub, []protocol.SystemDNS{servers}, false},
		{"systemd-resolved", stub, real, []protocol.SystemDNS{local, servers}, false},
		{"its file is missing", stub, missing, []protocol.SystemDNS{local}, true},
		{"no servers", empty, real, []protocol.SystemDNS{{Source: empty, Servers: []string{}}}, false},
		{"no file", missing, real, nil, true},
	} {
		got, err := dnsFromFiles(tt.main, tt.resolved)
		if !reflect.DeepEqual(got, tt.want) || (err != nil) != tt.fails {
			t.Errorf("%s: %+v, %v, want %+v", tt.what, got, err, tt.want)
		}
	}
}

// On this computer, whatever its network is.
func TestSystemNetwork(t *testing.T) {
	n := SystemNetwork()
	t.Logf("%d places with DNS servers from %s, problem: %v", len(n.DNS), n.DNSFrom, n.DNSProblem != "")
	if len(n.Routes) != 2 || n.Routes[0].Family != "ipv4" || n.Routes[1].Family != "ipv6" {
		t.Fatalf("%+v", n.Routes)
	}
	for _, r := range n.Routes {
		t.Logf("%s: %s %q", r.Family, r.State, r.Problem)
		if r.State == "" || (r.State == protocol.RouteUnknown) != (r.Problem != "") {
			t.Errorf("%+v", r)
		}
	}
	want := map[string]string{
		"darwin": protocol.DNSFromMacFile, "linux": protocol.DNSFromFile, "windows": protocol.DNSFromAdapters,
	}[runtime.GOOS]
	if n.DNSFrom != want || n.DNS == nil {
		t.Errorf("%+v", n)
	}
}

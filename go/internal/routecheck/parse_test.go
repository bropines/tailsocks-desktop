package routecheck

import (
	"errors"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func data(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func hop(iface, gateway string) protocol.RouteHop {
	return protocol.RouteHop{State: protocol.HopOK, Interface: iface, Gateway: gateway}
}

func TestParseMacDefaults(t *testing.T) {
	got := parseNetstatDefaults(data(t, "mac_netstat_inet.txt"), "0.0.0.0/0")
	want := []protocol.RouteHop{
		{Kind: "default", Dest: "0.0.0.0/0", State: "ok", Interface: "en0", Gateway: "192.168.1.1"},
		{Kind: "default", Dest: "0.0.0.0/0", State: "ok", Interface: "en0", Gateway: "192.168.1.1", Scoped: true},
		{Kind: "default", Dest: "0.0.0.0/0", State: "ok", Interface: "utun4", Scoped: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	six := parseNetstatDefaults(data(t, "mac_netstat_inet6.txt"), "::/0")
	if len(six) != 5 || six[0].Interface != "utun0" || six[0].Gateway != "" || six[4].Interface != "utun4" ||
		six[4].Gateway != "fd7a:115c:a1e0::" || !six[4].Scoped {
		t.Errorf("got %+v", six)
	}
	if got := parseNetstatDefaults("garbage\ndefault\n", "::/0"); got != nil {
		t.Errorf("%+v", got)
	}
}

func TestParseMacRouteGet(t *testing.T) {
	notInTable := errors.New("exit status 1: route: writing to routing socket: not in table")
	for _, c := range []struct {
		name string
		out  string
		err  error
		want protocol.RouteHop
	}{
		{"public", data(t, "mac_route_get_public.txt"), nil, hop("en0", "192.168.1.1")},
		{"tailnet", data(t, "mac_route_get_tailnet.txt"), nil, hop("utun4", "")},
		{"none", "", notInTable, protocol.RouteHop{State: "none"}},
		{"failed", "", errors.New("it took more than 4s"), protocol.RouteHop{State: "unknown", Problem: "it took more than 4s"}},
		{"empty", "route to: x\n", nil, protocol.RouteHop{State: "unknown", Problem: "the system names no interface"}},
	} {
		if got := parseRouteGetMac(c.out, c.err); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestParseScutilDNS(t *testing.T) {
	d := parseScutilDNS(data(t, "mac_scutil_dns.txt"))
	// The resolver of Tailscale without a domain is only for search domains,
	// so the one of the network is the one for all names. The part for scoped
	// queries is not read.
	wantResolvers := []protocol.RouteResolver{rs("1.1.1.1", "en0"), rs("8.8.8.8", "en0"), rs("9.9.9.9", "en0")}
	if !reflect.DeepEqual(d.Resolvers, wantResolvers) {
		t.Errorf("resolvers %+v", d.Resolvers)
	}
	rules := map[string]protocol.RouteDNSRule{}
	for _, r := range d.Rules {
		rules[r.Domain] = r
	}
	if r := rules["example-tailnet.ts.net"]; !reflect.DeepEqual(r.Servers, []string{"100.100.100.100", "fd7a:115c:a1e0::53"}) || r.Interface != "utun4" {
		t.Errorf("rule %+v", r)
	}
	if r := rules["a.corp.example"]; len(r.Servers) != 1 || r.Interface != "" {
		t.Errorf("rule %+v", r)
	}
	if _, ok := rules["local"]; ok {
		t.Error("a domain without servers is no rule")
	}
	if !reflect.DeepEqual(d.Search, []string{"example-tailnet.ts.net", "home.example", "corp.example"}) {
		t.Errorf("search %v", d.Search)
	}
	if got := magicState(d); got != protocol.MagicSplit {
		t.Errorf("magic %s", got)
	}
}

func TestParseScutilProxy(t *testing.T) {
	if got := parseScutilProxy(data(t, "mac_scutil_proxy_off.txt")); got != nil {
		t.Errorf("a proxy that is off: %+v", got)
	}
	want := []protocol.RouteProxy{
		px("system", "http", "proxy.example:8080"), px("system", "https", "proxy.example:8443"),
		px("system", "socks", "127.0.0.1:1080"), px("system", "pac", "http://wpad.example/proxy.pac"),
	}
	if got := parseScutilProxy(data(t, "mac_scutil_proxy_on.txt")); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := parseScutilProxy("HTTPEnable : 1\n"); got[0].Value != "?" {
		t.Errorf("a proxy without an address: %+v", got)
	}
}

func TestParseLinux(t *testing.T) {
	four := parseIPDefaults(data(t, "linux_ip_route_default4.txt"), "0.0.0.0/0")
	if len(four) != 2 || four[0].Interface != "wlp3s0" || four[0].Gateway != "192.168.1.1" || four[1].Interface != "tun0" || four[1].Gateway != "" {
		t.Errorf("%+v", four)
	}
	six := parseIPDefaults(data(t, "linux_ip_route_default6.txt"), "::/0")
	if len(six) != 1 || six[0].Gateway != "fe80::1" || six[0].Dest != "::/0" {
		t.Errorf("%+v", six)
	}

	for _, c := range []struct {
		name string
		out  string
		err  error
		want protocol.RouteHop
	}{
		{"public", data(t, "linux_ip_route_get_public.txt"), nil, hop("wlp3s0", "192.168.1.1")},
		{"wireguard", data(t, "linux_ip_route_get_wg.txt"), nil, hop("wg0", "")},
		{"none", data(t, "linux_ip_route_get_none.txt"), errors.New("exit status 2: RTNETLINK answers: Network is unreachable"), protocol.RouteHop{State: "none"}},
		{"unreachable", "unreachable 1.1.1.1 dev lo table 255 \n", nil, protocol.RouteHop{State: "none"}},
		{"failed", "", errors.New("exec: not found"), protocol.RouteHop{State: "unknown", Problem: "exec: not found"}},
	} {
		if got := parseIPRouteGet(c.out, c.err); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}

	rules := customRules(data(t, "linux_ip_rule_wg.txt"))
	if !reflect.DeepEqual(rules, []string{"32764: from all lookup main suppress_prefixlength 0", "32765: not from all fwmark 0xca6c lookup 51820"}) {
		t.Errorf("rules %q", rules)
	}
}

func TestParseResolvectl(t *testing.T) {
	d := parseResolvectl(data(t, "linux_resolvectl_status.txt"))
	// Global, and the link that has +DefaultRoute. The one of Tailscale has not.
	want := []protocol.RouteResolver{rs("192.168.1.1", ""), rs("2001:db8::53", "wlp3s0")}
	if !reflect.DeepEqual(d.Resolvers, want) {
		t.Errorf("resolvers %+v", d.Resolvers)
	}
	domains := map[string]string{}
	for _, r := range d.Rules {
		domains[r.Domain] = r.Interface + " " + strings.Join(r.Servers, ",")
	}
	if domains["ts.net"] != "tailscale0 100.100.100.100" || domains["corp.example"] != "tailscale0 100.100.100.100" ||
		domains["lan"] != "wlp3s0 192.168.1.1,2001:db8::53" {
		t.Errorf("rules %v", domains)
	}
	// Routing domains (~) are not search domains.
	if !reflect.DeepEqual(d.Search, []string{"lan", "example-tailnet.ts.net"}) {
		t.Errorf("search %v", d.Search)
	}
	if got := magicState(d); got != protocol.MagicSplit {
		t.Errorf("magic %s", got)
	}

	// A link with ~. is for all names, and a continued list is one list.
	more := "Link 4 (tun0)\n  Protocols: -DefaultRoute\n  DNS Servers: 10.8.0.1\n               2001:db8::1 [::2]:53#name\n  DNS Domain: ~.\n"
	d = parseResolvectl(more)
	if len(d.Resolvers) != 3 || d.Resolvers[1].Address != "2001:db8::1" || d.Resolvers[2].Address != "::2" {
		t.Errorf("%+v", d.Resolvers)
	}
}

func TestParseResolvConf(t *testing.T) {
	d := parseResolvConf(data(t, "linux_resolv_conf_stub.txt"))
	if !reflect.DeepEqual(d.Resolvers, []protocol.RouteResolver{{Address: "127.0.0.53"}}) ||
		!reflect.DeepEqual(d.Search, []string{"lan", "example-tailnet.ts.net"}) {
		t.Errorf("%+v", d)
	}
	d = parseResolvConf("nameserver not-an-address\n;nameserver 1.1.1.1\nnameserver 1.1.1.1 # c\nnameserver 1.1.1.1\n")
	if len(d.Resolvers) != 1 {
		t.Errorf("%+v", d.Resolvers)
	}
}

func winInterfaces() interfaces {
	return newInterfaces("windows", []iface{
		{name: "Ethernet", index: 12, flags: 19, addrs: addrs("192.168.1.50")},
		{name: "OpenVPN Wintun", index: 30, flags: 1, addrs: addrs("10.8.0.6")},
		{name: "Tailscale", index: 21, flags: 1, addrs: addrs("100.101.102.103", "fd7a:115c:a1e0:ab12:4843:cd96:6265:6567")},
	})
}

func addrs(list ...string) (out []netip.Addr) {
	for _, s := range list {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

func TestParseWindowsRoutes(t *testing.T) {
	k := winInterfaces()
	four := parseRoutePrint4(data(t, "windows_route_print4.txt"), k)
	if len(four) != 6 {
		t.Fatalf("%d routes: %+v", len(four), four)
	}
	if r := four[1]; r.prefix.String() != "0.0.0.0/0" || r.iface != "OpenVPN Wintun" || r.gateway != "" || r.metric != 3 {
		t.Errorf("%+v", r)
	}
	if r := four[2]; r.prefix.String() != "100.64.0.0/10" || r.iface != "Tailscale" {
		t.Errorf("%+v", r)
	}
	six := parseRoutePrint6(data(t, "windows_route_print6.txt"), k)
	if len(six) != 5 {
		t.Fatalf("%d routes: %+v", len(six), six)
	}
	// The gateway of a long destination is on the next line.
	if r := six[3]; r.prefix.Bits() != 128 || r.iface != "Tailscale" || r.gateway != "" {
		t.Errorf("%+v", r)
	}
	if r := six[0]; r.gateway != "fe80::1" || r.iface != "Ethernet" {
		t.Errorf("%+v", r)
	}

	table := append(four, six...)
	// The lowest metric of two default routes, and the longest prefix.
	for addr, want := range map[string]protocol.RouteHop{
		"1.1.1.1":              hop("OpenVPN Wintun", ""),
		"100.127.255.254":      hop("Tailscale", ""),
		"100.100.100.100":      hop("Tailscale", ""),
		"192.168.1.9":          hop("Ethernet", ""),
		"fd7a:115c:a1e0::1":    hop("Tailscale", ""),
		"2606:4700:4700::1111": hop("Ethernet", "fe80::1"),
	} {
		if got := bestRoute(table, netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: got %+v want %+v", addr, got, want)
		}
	}
	if got := bestRoute(four[2:], netip.MustParseAddr("1.1.1.1")); got.State != "none" {
		t.Errorf("without a default route: %+v", got)
	}
	if len(winDefaults(table)) != 3 {
		t.Errorf("%+v", winDefaults(table))
	}
	// Text in the language of the system is no row.
	if got := parseRoutePrint4("Сетевой адрес Маска\n   0.0.0.0  0.0.0.0  Подключено  1.2.3.4  5\n", k); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestParseWindowsRegistry(t *testing.T) {
	rules := parseNRPT(data(t, "windows_reg_nrpt.txt"))
	want := []protocol.RouteDNSRule{
		{Domain: ".example-tailnet.ts.net", Servers: []string{"100.100.100.100"}},
		{Domain: ".ts.net", Servers: []string{"100.100.100.100"}},
		{Domain: ".corp.example", Servers: []string{"10.1.0.2", "fd00::2"}},
		{Domain: "intranet.example"},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("got %+v", rules)
	}

	proxy := parseWinINet(data(t, "windows_reg_wininet.txt"))
	wantProxy := []protocol.RouteProxy{
		px("system", "http", "proxy.example:8080"), px("system", "https", "[hidden]@proxy.example:8443"),
		px("system", "socks", "127.0.0.1:1080"), px("system", "pac", "http://wpad.example/proxy.pac"),
	}
	if !reflect.DeepEqual(proxy, wantProxy) {
		t.Errorf("got %+v", proxy)
	}
	if got := parseWinINet("    ProxyEnable    REG_DWORD    0x0\n    ProxyServer    REG_SZ    a:1\n"); got != nil {
		t.Errorf("a proxy that is off: %+v", got)
	}
	if got := parseWinINet("    ProxyEnable    REG_DWORD    0x1\n    ProxyServer    REG_SZ    a:1\n"); len(got) != 1 || got[0].Kind != "all" {
		t.Errorf("%+v", got)
	}

	if got := parseWinHTTP(data(t, "windows_reg_winhttp.txt")); !reflect.DeepEqual(got, []protocol.RouteProxy{px("winhttp", "all", "proxy.example:3128")}) {
		t.Errorf("got %+v", got)
	}
	if got := parseWinHTTP(data(t, "windows_reg_winhttp_direct.txt")); got != nil {
		t.Errorf("direct access: %+v", got)
	}
	// What does not fit is not "no proxy".
	for _, bad := range []string{"", "    WinHttpSettings    REG_BINARY    18000000\n", "    WinHttpSettings    REG_BINARY    zz\n",
		"    WinHttpSettings    REG_BINARY    180000000100000003000000FF000000AA\n"} {
		if got := parseWinHTTP(bad); len(got) != 1 || got[0].Kind != "unknown" {
			t.Errorf("%q: %+v", bad, got)
		}
	}
}

func TestProxyValuesHaveNoPassword(t *testing.T) {
	for in, want := range map[string]string{
		"http://user:pa@ss@proxy.example:8080/path": "http://[hidden]@proxy.example:8080/path",
		"user:secret@proxy.example:8080":            "[hidden]@proxy.example:8080",
		"proxy.example:8080":                        "proxy.example:8080",
		"http://proxy.example/a@b":                  "http://proxy.example/a@b",
	} {
		if got := hideUserinfo(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
	env := map[string]string{"http_proxy": "http://u:p@a:1", "HTTPS_PROXY": "https://b:2", "ALL_PROXY": "socks5://c:3"}
	got := envProxy(func(k string) string { return env[k] })
	want := []protocol.RouteProxy{px("env", "http", "http://[hidden]@a:1"), px("env", "https", "https://b:2"), px("env", "all", "socks5://c:3")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func rs(address, iface string) protocol.RouteResolver {
	return protocol.RouteResolver{Address: address, Interface: iface}
}

func px(source, kind, value string) protocol.RouteProxy {
	return protocol.RouteProxy{Source: source, Kind: kind, Value: value}
}

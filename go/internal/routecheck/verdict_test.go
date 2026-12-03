package routecheck

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func probe(kind, dest string, h protocol.RouteHop) protocol.RouteHop {
	h.Kind, h.Dest = kind, dest
	return h
}

func plain(iface string) protocol.RouteHop { return protocol.RouteHop{State: "ok", Interface: iface} }
func tun(iface string) protocol.RouteHop {
	return protocol.RouteHop{State: "ok", Interface: iface, Tailscale: true}
}
func vpn(iface string) protocol.RouteHop {
	return protocol.RouteHop{State: "ok", Interface: iface, VPN: true}
}

var (
	none    = protocol.RouteHop{State: "none"}
	unknown = protocol.RouteHop{State: "unknown", Problem: "the reason"}
)

func check(v4, v6, tailnet protocol.RouteHop, resolvers map[string]protocol.RouteHop) protocol.RouteCheck {
	c := protocol.RouteCheck{Routes: []protocol.RouteHop{
		probe("public", public4, v4), probe("public", public6, v6),
		probe("range", "100.64.0.0/10", tailnet), probe("magicdns", magicDNS, tailnet),
	}}
	for addr, h := range resolvers {
		c.DNS.Resolvers = append(c.DNS.Resolvers, protocol.RouteResolver{Address: addr})
		c.Routes = append(c.Routes, probe("resolver", addr, h))
	}
	return c
}

func codes(c protocol.RouteCheck) string {
	var out []string
	for _, v := range Judge(c) {
		out = append(out, v.Code)
	}
	return strings.Join(out, " ")
}

func TestWayVerdicts(t *testing.T) {
	r := map[string]protocol.RouteHop{"192.0.2.53": plain("en0")}
	for _, c := range []struct {
		name         string
		v4, v6, tail protocol.RouteHop
		want         string
	}{
		{"all through TUN", tun("utun4"), tun("utun4"), tun("utun4"), "all_tun"},
		{"IPv6 has no route", tun("utun4"), none, tun("utun4"), "all_tun"},
		{"IPv6 goes around TUN", tun("utun4"), plain("en0"), tun("utun4"), "part_tun"},
		{"another VPN", vpn("tun0"), none, tun("utun4"), "other_vpn"},
		// Part of it is inside Tailscale, so another VPN does not own all of it.
		{"VPN and TUN", vpn("tun0"), tun("utun4"), tun("utun4"), "part_tun"},
		{"only the tailnet", plain("en0"), plain("en0"), tun("tailscale0"), "tailnet_only"},
		{"only proxies", plain("en0"), none, plain("en0"), "proxy_only"},
		{"tailnet has no route", plain("en0"), none, none, "proxy_only"},
		{"IPv4 unknown", unknown, none, tun("utun4"), "routes_unknown"},
		{"IPv6 unknown is not all through TUN", tun("utun4"), unknown, tun("utun4"), "routes_unknown"},
		{"no way", none, none, none, "no_route"},
	} {
		got := Judge(check(c.v4, c.v6, c.tail, r))[0].Code
		if got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
	if got := Judge(protocol.RouteCheck{})[0].Code; got != "routes_unknown" {
		t.Errorf("nothing looked up: %s", got)
	}
}

func TestDNSVerdicts(t *testing.T) {
	for _, c := range []struct {
		name      string
		v4        protocol.RouteHop
		resolvers map[string]protocol.RouteHop
		want      string
		subject   string
	}{
		{"leak while TUN", tun("utun4"), map[string]protocol.RouteHop{"192.0.2.53": plain("en0"), magicDNS: tun("utun4")}, "dns_leak", "192.0.2.53"},
		{"no leak", tun("utun4"), map[string]protocol.RouteHop{magicDNS: tun("utun4")}, "dns_tailnet", magicDNS},
		{"the network's DNS without TUN", plain("en0"), map[string]protocol.RouteHop{"192.0.2.53": plain("en0")}, "dns_system", "192.0.2.53"},
		{"a resolver with no route is not fine", tun("utun4"), map[string]protocol.RouteHop{"192.0.2.53": none}, "dns_unknown", "192.0.2.53"},
		{"a resolver that was not looked up", tun("utun4"), map[string]protocol.RouteHop{"192.0.2.53": unknown}, "dns_unknown", "192.0.2.53"},
		{"leak is not known without routes", unknown, map[string]protocol.RouteHop{"192.0.2.53": plain("en0")}, "dns_system", "192.0.2.53"},
	} {
		v := Judge(check(c.v4, c.v4, c.v4, c.resolvers))[1]
		if v.Code != c.want || v.Subject != c.subject {
			t.Errorf("%s: got %+v want %s", c.name, v, c.want)
		}
	}

	// A local resolver hides where DNS goes.
	loop := check(tun("utun4"), none, tun("utun4"), nil)
	loop.DNS.Resolvers = []protocol.RouteResolver{{Address: "127.0.0.53"}}
	if v := Judge(loop)[1]; v.Code != "dns_unknown" || !strings.Contains(v.Reason, "not known") {
		t.Errorf("%+v", v)
	}
	// No servers, and why.
	if v := Judge(check(plain("en0"), none, none, nil))[1]; v.Code != "dns_unknown" {
		t.Errorf("%+v", v)
	}
	failed := check(plain("en0"), none, none, nil)
	failed.DNS.Problem = "the reason"
	if v := Judge(failed)[1]; v.Code != "dns_unknown" || v.Reason != "the reason" {
		t.Errorf("%+v", v)
	}
	// The default is a leak only with every route of the system inside TUN.
	mixed := check(tun("utun4"), plain("en0"), tun("utun4"), map[string]protocol.RouteHop{"192.0.2.53": plain("en0")})
	if got := codes(mixed); got != "part_tun dns_system" {
		t.Errorf("got %s", got)
	}
}

func TestEveryCodeHasText(t *testing.T) {
	for _, code := range []string{
		protocol.VerdictAllTUN, protocol.VerdictPartTUN, protocol.VerdictTailnetOnly, protocol.VerdictProxyOnly,
		protocol.VerdictOtherVPN, protocol.VerdictNoRoute, protocol.VerdictRoutesUnknown, protocol.VerdictDNSLeak,
		protocol.VerdictDNSTailnet, protocol.VerdictDNSSystem, protocol.VerdictDNSUnknown,
	} {
		if text := VerdictText(protocol.RouteVerdict{Code: code, Subject: "SUBJ"}); strings.HasPrefix(text, "Not known") || strings.Contains(text, "{") {
			t.Errorf("%s: %q", code, text)
		}
	}
	if text := VerdictText(protocol.RouteVerdict{Code: "new"}); text != "Not known: new" {
		t.Errorf("%q", text)
	}
	if text := VerdictText(protocol.RouteVerdict{Code: protocol.VerdictAllTUN}); strings.Contains(text, "()") || strings.Contains(text, "{") {
		t.Errorf("%q", text)
	}
}

// fake is a computer. Tools say what the map says, by the name of the program
// and its arguments.
type fake struct {
	outputs map[string]string
	fail    map[string]error
	files   map[string]string
	ifaces  []iface
	env     map[string]string
	dns     []protocol.SystemDNS
	ran     []string
}

func (f *fake) system(goos string) env {
	return env{
		goos: goos,
		run: func(_ context.Context, name string, args ...string) (string, error) {
			key := strings.Join(append([]string{baseName(name)}, args...), " ")
			f.ran = append(f.ran, key)
			return f.outputs[key], f.fail[key]
		},
		read: func(path string) ([]byte, error) {
			if s, ok := f.files[path]; ok {
				return []byte(s), nil
			}
			return nil, errors.New("no such file")
		},
		getenv:   func(k string) string { return f.env[k] },
		lookPath: func(name string) (string, error) { return "/usr/sbin/" + name, nil },
		ifaces:   func() ([]iface, error) { return f.ifaces, nil },
		adapters: func() ([]protocol.SystemDNS, error) { return f.dns, nil },
	}
}

var notInTable = errors.New("exit status 1: route: writing to routing socket: not in table")

func macComputer(t *testing.T) *fake {
	up := net.FlagUp | net.FlagBroadcast
	public, tailnet := data(t, "mac_route_get_public.txt"), data(t, "mac_route_get_tailnet.txt")
	return &fake{
		outputs: map[string]string{
			"netstat -rn -f inet":          data(t, "mac_netstat_inet.txt"),
			"netstat -rn -f inet6":         data(t, "mac_netstat_inet6.txt"),
			"route -n get 1.1.1.1":         public,
			"route -n get 8.8.8.8":         public,
			"route -n get 9.9.9.9":         public,
			"route -n get 100.127.255.254": tailnet,
			"route -n get 100.100.100.100": tailnet,
			"route -n get 100.101.102.200": tailnet,
			"scutil --dns":                 data(t, "mac_scutil_dns.txt"),
			"scutil --proxy":               data(t, "mac_scutil_proxy_off.txt"),
		},
		fail: map[string]error{
			"route -n get -inet6 2606:4700:4700::1111": notInTable,
			"route -n get -inet6 fd7a:115c:a1e0::1":    notInTable,
		},
		ifaces: []iface{
			{name: "en0", index: 11, flags: up, addrs: addrs("192.168.1.5")},
			{name: "utun4", index: 20, flags: net.FlagUp | net.FlagPointToPoint, addrs: addrs("100.101.102.103", "fd7a:115c:a1e0::1234:5678")},
			{name: "lo0", index: 1, flags: net.FlagUp | net.FlagLoopback, addrs: addrs("127.0.0.1")},
		},
	}
}

func find(c protocol.RouteCheck, kind, dest string) protocol.RouteHop {
	for _, h := range c.Routes {
		if h.Kind == kind && (dest == "" || h.Dest == dest) {
			return h
		}
	}
	return protocol.RouteHop{}
}

func TestCollectMacOS(t *testing.T) {
	f := macComputer(t)
	c := collect(context.Background(), f.system("darwin"), Options{Peer: "100.101.102.200"})
	if got := codes(c); got != "tailnet_only dns_system" {
		t.Errorf("verdicts %s\n%s", got, Text(c))
	}
	if len(c.Tailscale) != 1 || c.Tailscale[0] != "utun4" {
		t.Errorf("tailscale %v", c.Tailscale)
	}
	if h := find(c, "peer", ""); h.Interface != "utun4" || !h.Tailscale || h.Probe != "" {
		t.Errorf("peer %+v", h)
	}
	if h := find(c, "range", "fd7a:115c:a1e0::/48"); h.State != "none" || h.Probe != range6 {
		t.Errorf("range %+v", h)
	}
	if h := find(c, "public", public4); h.Interface != "en0" || h.Gateway != "192.168.1.1" || h.VPN || h.Tailscale {
		t.Errorf("public %+v", h)
	}
	if c.DNS.MagicDNS != "split" || len(c.DNS.Resolvers) != 3 || len(c.Proxy) != 0 || len(c.Rules) != 0 {
		t.Errorf("dns %+v proxy %+v", c.DNS, c.Proxy)
	}
	// Three servers were looked up, not more, and each once.
	if n := len(find2(c, "resolver")); n != 3 {
		t.Errorf("%d resolvers were looked up", n)
	}
	// Only read-only tools ran.
	for _, ran := range f.ran {
		if !strings.HasPrefix(ran, "netstat -rn") && !strings.HasPrefix(ran, "route -n get") && !strings.HasPrefix(ran, "scutil --") {
			t.Errorf("ran %q", ran)
		}
	}
}

func find2(c protocol.RouteCheck, kind string) (out []protocol.RouteHop) {
	for _, h := range c.Routes {
		if h.Kind == kind {
			out = append(out, h)
		}
	}
	return out
}

func TestCollectLinux(t *testing.T) {
	up := net.FlagUp | net.FlagBroadcast
	f := &fake{
		outputs: map[string]string{
			"ip -4 route show default":     data(t, "linux_ip_route_default4.txt"),
			"ip -6 route show default":     data(t, "linux_ip_route_default6.txt"),
			"ip -4 rule show":              data(t, "linux_ip_rule_wg.txt"),
			"ip -6 rule show":              "0:\tfrom all lookup local\n32766:\tfrom all lookup main\n",
			"ip route get 1.1.1.1":         data(t, "linux_ip_route_get_wg.txt"),
			"ip route get 192.168.1.1":     "192.168.1.1 dev wlp3s0 src 192.168.1.50 uid 1000 \n",
			"ip route get 2001:db8::53":    "2001:db8::53 dev wlp3s0 src 2001:db8::50 metric 600 \n",
			"ip route get 100.100.100.100": "100.100.100.100 dev tailscale0 table 52 src 100.101.102.103 uid 1000 \n",
			"ip route get 100.127.255.254": "100.127.255.254 dev tailscale0 table 52 src 100.101.102.103 uid 1000 \n",
			"resolvectl status --no-pager": data(t, "linux_resolvectl_status.txt"),
		},
		fail: map[string]error{
			"ip route get 2606:4700:4700::1111": errors.New("exit status 2: RTNETLINK answers: Network is unreachable"),
			"ip route get fd7a:115c:a1e0::1":    errors.New("exit status 2: RTNETLINK answers: Network is unreachable"),
		},
		ifaces: []iface{
			{name: "wlp3s0", index: 2, flags: up, addrs: addrs("192.168.1.50")},
			{name: "wg0", index: 5, flags: net.FlagUp | net.FlagPointToPoint, addrs: addrs("10.66.0.2")},
			{name: "tailscale0", index: 6, flags: net.FlagUp | net.FlagPointToPoint, addrs: addrs("100.101.102.103")},
		},
		env: map[string]string{"https_proxy": "http://user:secret@proxy.example:3128"},
	}
	c := collect(context.Background(), f.system("linux"), Options{})
	// WireGuard owns the way out: another VPN, with the rules of wg-quick.
	if got := codes(c); got != "other_vpn dns_system" {
		t.Errorf("verdicts %s\n%s", got, Text(c))
	}
	if v := c.Verdicts[0]; v.Subject != "wg0" {
		t.Errorf("%+v", v)
	}
	if len(c.Rules) != 2 {
		t.Errorf("rules %q", c.Rules)
	}
	if len(c.Proxy) != 1 || c.Proxy[0].Value != "http://[hidden]@proxy.example:3128" || strings.Contains(Text(c), "secret") {
		t.Errorf("proxy %+v", c.Proxy)
	}
	if c.DNS.MagicDNS != "split" || len(c.DNS.Resolvers) != 2 {
		t.Errorf("dns %+v", c.DNS)
	}

	// Without resolvectl the file is read, and its stub hides the servers.
	delete(f.outputs, "resolvectl status --no-pager")
	f.fail["resolvectl status --no-pager"] = errors.New("exit status 1")
	f.files = map[string]string{"/etc/resolv.conf": data(t, "linux_resolv_conf_stub.txt")}
	c = collect(context.Background(), f.system("linux"), Options{})
	if got := codes(c); got != "other_vpn dns_unknown" {
		t.Errorf("verdicts %s", got)
	}
	// Neither: not known, and why.
	f.files = nil
	c = collect(context.Background(), f.system("linux"), Options{})
	if v := c.Verdicts[1]; v.Code != "dns_unknown" || !strings.Contains(v.Reason, "no such file") {
		t.Errorf("%+v", v)
	}
}

func TestCollectWindows(t *testing.T) {
	const nrpt = "reg.exe query HKLM\\SYSTEM\\CurrentControlSet\\Services\\Dnscache\\Parameters\\DnsPolicyConfig /s"
	f := &fake{
		outputs: map[string]string{
			"route.exe print -4": data(t, "windows_route_print4.txt"),
			"route.exe print -6": data(t, "windows_route_print6.txt"),
			nrpt:                 data(t, "windows_reg_nrpt.txt"),
			"reg.exe query HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings":                                 data(t, "windows_reg_wininet.txt"),
			"reg.exe query HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Internet Settings\\Connections /v WinHttpSettings": data(t, "windows_reg_winhttp.txt"),
		},
		fail: map[string]error{
			"reg.exe query HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows NT\\DNSClient\\DnsPolicyConfig /s": errors.New("exit status 1"),
		},
		ifaces: []iface{
			{name: "Ethernet", index: 12, flags: net.FlagUp | net.FlagBroadcast, addrs: addrs("192.168.1.50")},
			{name: "OpenVPN Wintun", index: 30, flags: net.FlagUp, addrs: addrs("10.8.0.6")},
			{name: "Tailscale", index: 21, flags: net.FlagUp, addrs: addrs("100.101.102.103", "fd7a:115c:a1e0:ab12:4843:cd96:6265:6567")},
		},
		dns: []protocol.SystemDNS{
			{Source: "Ethernet", Servers: []string{"192.168.1.1"}}, {Source: "Tailscale", Servers: []string{"100.100.100.100"}},
		},
	}
	c := collect(context.Background(), f.system("windows"), Options{})
	if got := codes(c); got != "other_vpn dns_system" {
		t.Errorf("verdicts %s\n%s", got, Text(c))
	}
	if v := c.Verdicts[0]; v.Subject != "OpenVPN Wintun" {
		t.Errorf("%+v", v)
	}
	if h := find(c, "range", "100.64.0.0/10"); h.Interface != "Tailscale" || !h.Tailscale {
		t.Errorf("range %+v", h)
	}
	if len(c.DNS.Rules) != 4 || c.DNS.MagicDNS != "default" {
		t.Errorf("dns %+v", c.DNS)
	}
	if len(c.Proxy) != 5 {
		t.Errorf("proxy %+v", c.Proxy)
	}
	var missing bool
	for _, s := range c.Sources {
		missing = missing || s.State == "missing" && s.Name == "NRPT rules of the policy"
	}
	if !missing {
		t.Errorf("sources %+v", c.Sources)
	}
}

func TestNothingThatFailsIsFine(t *testing.T) {
	boom := errors.New("boom")
	f := &fake{}
	e := f.system("darwin")
	e.run = func(context.Context, string, ...string) (string, error) { return "", boom }
	e.ifaces = func() ([]iface, error) { return nil, boom }
	c := collect(context.Background(), e, Options{})
	if got := codes(c); got != "routes_unknown dns_unknown" {
		t.Errorf("verdicts %s", got)
	}
	if c.DNS.MagicDNS != "unknown" {
		t.Errorf("magic DNS is %q when the DNS was not read", c.DNS.MagicDNS)
	}
	failed := 0
	for _, s := range c.Sources {
		if s.State == "failed" && strings.Contains(s.Problem, "boom") {
			failed++
		}
	}
	if failed < 4 {
		t.Errorf("sources %+v", c.Sources)
	}
	for name, null := range map[string]bool{
		"routes": c.Routes == nil, "tailscale": c.Tailscale == nil, "proxy": c.Proxy == nil, "verdicts": c.Verdicts == nil,
		"sources": c.Sources == nil, "resolvers": c.DNS.Resolvers == nil, "rules": c.DNS.Rules == nil, "search": c.DNS.Search == nil,
	} {
		if null {
			t.Errorf("%s is null", name)
		}
	}
	// An unsupported system is also only unknown.
	if got := codes(collect(context.Background(), f.system("plan9"), Options{})); got != "routes_unknown dns_unknown" {
		t.Errorf("verdicts %s", got)
	}
}

func TestRunToolHasATimeLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sleep")
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep")
	}
	old := oneTool
	oneTool = 200 * time.Millisecond
	defer func() { oneTool = old }()
	start := time.Now()
	_, err = runTool(context.Background(), sleep, "30")
	if err == nil || !strings.Contains(err.Error(), "it took more than") || time.Since(start) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
	// macOS' route: an exit code of 0, and only a message.
	_, err = runTool(context.Background(), "/bin/sh", "-c", "echo 'not in table' >&2")
	if err == nil || !strings.Contains(err.Error(), "not in table") {
		t.Errorf("a message and no output is a failure: %v", err)
	}
	if got := parseRouteGetMac("", err); got.State != "none" {
		t.Errorf("%+v", got)
	}
	out, err := runTool(context.Background(), "/bin/sh", "-c", "echo out; echo reason >&2; exit 3")
	if strings.TrimSpace(out) != "out" || err == nil || !strings.Contains(err.Error(), "reason") {
		t.Errorf("%q %v", out, err)
	}
}

func TestTextNamesNoProbeAddress(t *testing.T) {
	c := collect(context.Background(), macComputer(t).system("darwin"), Options{})
	text := Text(c)
	for _, want := range []string{"Check routing (darwin)", "public IPv4: en0 via 192.168.1.1", "public IPv6: no route", "MagicDNS: split", "== Read", "0.0.0.0/0"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "public IPv4 1.1.1.1") || strings.Contains(text, public6) {
		t.Errorf("a probe address:\n%s", text)
	}
}

// This computer, whatever it is: only read-only tools run, and it always
// answers within the time limit, with every list there.
func TestCollectHere(t *testing.T) {
	start := time.Now()
	c := Collect(context.Background(), Options{})
	if time.Since(start) > total+2*time.Second {
		t.Errorf("it took %v", time.Since(start))
	}
	if c.OS != runtime.GOOS || len(c.Verdicts) != 2 || c.Routes == nil || c.Sources == nil || c.DNS.Resolvers == nil {
		t.Errorf("%+v", c)
	}
	if testing.Verbose() {
		t.Log("\n" + Text(c))
	}
}

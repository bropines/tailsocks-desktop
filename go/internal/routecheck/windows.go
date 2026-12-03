package routecheck

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/netip"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	nrptSystem = `HKLM\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`
	nrptPolicy = `HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient\DnsPolicyConfig`
	wininet    = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	winhttp    = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Internet Settings\Connections`
	tcpipKey   = `HKLM\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters`
)

// adaptersDNS is the servers of the enabled network adapters.
func adaptersDNS() ([]protocol.SystemDNS, error) {
	n := doctor.SystemNetwork()
	if n.DNSProblem != "" {
		return n.DNS, errors.New(n.DNSProblem)
	}
	return n.DNS, nil
}

func (e env) windows(ctx context.Context, s *sources, list []iface) osData {
	var d osData
	known := newInterfaces("windows", list)
	system := e.getenv("SystemRoot")
	if system == "" {
		system = `C:\Windows`
	}
	exe := func(name string) string { return filepath.Join(system, "System32", name) }
	// The tables are read once: every lookup is a search in them.
	var table []winRoute
	for _, f := range []struct{ flag, dest string }{{"-4", "0.0.0.0/0"}, {"-6", "::/0"}} {
		out, ok := e.tool(ctx, s, exe("route.exe"), "print", f.flag)
		if !ok {
			continue
		}
		if f.flag == "-4" {
			table = append(table, parseRoutePrint4(out, known)...)
		} else {
			table = append(table, parseRoutePrint6(out, known)...)
		}
	}
	d.defaults = winDefaults(table)
	d.lookup = func(_ context.Context, addr netip.Addr) protocol.RouteHop {
		if len(table) == 0 {
			return protocol.RouteHop{State: protocol.HopUnknown, Problem: "the route table could not be read"}
		}
		return bestRoute(table, addr)
	}
	d.dns = e.windowsDNS(ctx, s, exe("reg.exe"))
	d.proxy = e.windowsProxy(ctx, s, exe("reg.exe"))
	d.proxy = append(d.proxy, envProxy(e.getenv)...)
	return d
}

func (e env) reg(ctx context.Context, s *sources, exe string, args ...string) (string, bool) {
	return e.tool(ctx, s, exe, append([]string{"query"}, args...)...)
}

func (e env) windowsDNS(ctx context.Context, s *sources, reg string) protocol.RouteDNS {
	var d protocol.RouteDNS
	all, err := e.adapters()
	if err != nil {
		s.failed("dns servers of adapters", err)
		d.Problem = oneLine(err.Error())
	} else {
		s.ok("dns servers of adapters")
	}
	for _, a := range all {
		for _, server := range a.Servers {
			if !hasResolver(d.Resolvers, server) {
				d.Resolvers = append(d.Resolvers, protocol.RouteResolver{Address: server, Interface: a.Source})
			}
		}
	}
	for _, key := range []struct{ path, label string }{{nrptSystem, "NRPT rules"}, {nrptPolicy, "NRPT rules of the policy"}} {
		out, err := e.run(ctx, reg, "query", key.path, "/s")
		switch {
		case err == nil:
			s.ok(key.label)
			d.Rules = append(d.Rules, parseNRPT(out)...)
		case ctx.Err() != nil:
			s.failed(key.label, err)
			d.Problem = joinProblem(d.Problem, key.label+" could not be read")
		default:
			// The key is only there if some program or policy made rules.
			s.missing(key.label, "no key, so no rules")
		}
	}
	if out, err := e.run(ctx, reg, "query", tcpipKey, "/v", "SearchList"); err == nil {
		for _, v := range parseReg(out) {
			for _, name := range strings.Split(v.data, ",") {
				if name = strings.TrimSpace(name); name != "" {
					d.Search = appendNew(d.Search, name)
				}
			}
		}
	}
	return d
}

func joinProblem(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func (e env) windowsProxy(ctx context.Context, s *sources, reg string) (out []protocol.RouteProxy) {
	if text, ok := e.reg(ctx, s, reg, wininet); ok {
		out = append(out, parseWinINet(text)...)
	}
	// Without a proxy set, this value is not there.
	if text, err := e.run(ctx, reg, "query", winhttp, "/v", "WinHttpSettings"); err == nil {
		s.ok("WinHTTP proxy")
		out = append(out, parseWinHTTP(text)...)
	} else {
		s.missing("WinHTTP proxy", "no setting")
	}
	return out
}

type winRoute struct {
	prefix  netip.Prefix
	gateway string
	iface   string
	metric  int
}

// parseRoutePrint4 reads the "Active Routes" of "route print -4": five
// columns, and the interface is its address. The headers are in the language
// of the system, so only rows of that shape count. The persistent routes have
// four columns.
func parseRoutePrint4(text string, known interfaces) (out []winRoute) {
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) != 5 {
			continue
		}
		dest, e1 := netip.ParseAddr(f[0])
		mask, e2 := netip.ParseAddr(f[1])
		self, e3 := netip.ParseAddr(f[3])
		metric, e4 := strconv.Atoi(f[4])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !dest.Is4() || !mask.Is4() {
			continue
		}
		m := mask.As4()
		bits := 0
		for _, b := range m {
			bits += onesIn(b)
		}
		name := known.byAddress(self)
		if name == "" {
			name = self.String()
		}
		out = append(out, winRoute{netip.PrefixFrom(dest, bits), gatewayOf(f[2]), name, metric})
	}
	return out
}

func onesIn(b byte) (n int) {
	for ; b != 0; b <<= 1 {
		n += int(b >> 7)
	}
	return n
}

var ipv6Row = regexp.MustCompile(`^\s*(\d+)\s+(\d+)\s+(\S+)(?:\s+(\S+))?\s*$`)

// parseRoutePrint6 reads "route print -6": interface number, metric,
// destination, and the gateway, which a long destination moves to the next
// line.
func parseRoutePrint6(text string, known interfaces) (out []winRoute) {
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		m := ipv6Row.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		prefix, err := netip.ParsePrefix(m[3])
		if err != nil || !prefix.Addr().Is6() {
			continue
		}
		index, _ := strconv.Atoi(m[1])
		metric, _ := strconv.Atoi(m[2])
		gateway := m[4]
		if gateway == "" && i+1 < len(lines) && len(strings.Fields(lines[i+1])) == 1 && strings.HasPrefix(lines[i+1], " ") {
			i++
			gateway = strings.TrimSpace(lines[i])
		}
		name := known.byIndex(index)
		if name == "" {
			name = "if " + m[1]
		}
		out = append(out, winRoute{prefix, gatewayOf(gateway), name, metric})
	}
	return out
}

// gatewayOf is "" if the text is no address: "On-link", in the language of the
// system.
func gatewayOf(s string) string {
	if a, err := netip.ParseAddr(s); err == nil {
		return a.String()
	}
	return ""
}

func winDefaults(table []winRoute) (out []protocol.RouteHop) {
	for _, r := range table {
		if r.prefix.Bits() == 0 {
			out = append(out, protocol.RouteHop{
				Kind: protocol.RouteKindDefault, Dest: r.prefix.String(), State: protocol.HopOK,
				Interface: r.iface, Gateway: r.gateway,
			})
		}
	}
	return out
}

// bestRoute is the longest prefix, and among those the lowest metric: how the
// system chooses. A route to this computer's own address is a route to
// nowhere that matters, so it is taken as it is.
func bestRoute(table []winRoute, addr netip.Addr) protocol.RouteHop {
	var best *winRoute
	for i := range table {
		r := &table[i]
		if r.prefix.Addr().Is4() != addr.Is4() || !r.prefix.Contains(addr) {
			continue
		}
		if best == nil || r.prefix.Bits() > best.prefix.Bits() ||
			r.prefix.Bits() == best.prefix.Bits() && r.metric < best.metric {
			best = r
		}
	}
	if best == nil {
		return protocol.RouteHop{State: protocol.HopNone}
	}
	return protocol.RouteHop{State: protocol.HopOK, Interface: best.iface, Gateway: best.gateway}
}

type regValue struct {
	key, name, typ, data string
}

var regLine = regexp.MustCompile(`^\s+(\S.*?)\s{4}(REG_[A-Z_]+)(?:\s{4}(.*))?$`)

// parseReg reads the output of "reg query": a line with the key, then its
// values, each with the name, the type and the data.
func parseReg(text string) (out []regValue) {
	key := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "HKEY_") {
			key = line
			continue
		}
		if m := regLine.FindStringSubmatch(line); m != nil {
			out = append(out, regValue{key, m[1], m[2], strings.TrimSpace(m[3])})
		}
	}
	return out
}

// parseNRPT reads the rules of the name resolution policy: a rule has Name,
// the names it is for ("\0" between several), and GenericDNSServers, separated
// by ";". A rule without servers is one that exempts the names.
func parseNRPT(text string) (out []protocol.RouteDNSRule) {
	type rule struct{ names, servers string }
	var order []string
	rules := map[string]*rule{}
	for _, v := range parseReg(text) {
		r := rules[v.key]
		if r == nil {
			r = &rule{}
			rules[v.key] = r
			order = append(order, v.key)
		}
		switch v.name {
		case "Name":
			r.names = v.data
		case "GenericDNSServers":
			r.servers = v.data
		}
	}
	for _, key := range order {
		r := rules[key]
		var servers []string
		for _, s := range strings.Split(r.servers, ";") {
			if a := cleanServer(strings.TrimSpace(s)); a != "" {
				servers = append(servers, a)
			}
		}
		for _, name := range strings.Split(r.names, `\0`) {
			if name = strings.TrimSpace(name); name != "" {
				out = append(out, protocol.RouteDNSRule{Domain: name, Servers: servers})
			}
		}
	}
	return out
}

// parseWinINet reads the settings of the current user, which most programs
// use. Only what is on is returned.
func parseWinINet(text string) (out []protocol.RouteProxy) {
	v := map[string]string{}
	for _, r := range parseReg(text) {
		v[r.name] = r.data
	}
	if on(v["ProxyEnable"]) && v["ProxyServer"] != "" {
		out = append(out, winProxies("system", v["ProxyServer"])...)
	}
	if url := v["AutoConfigURL"]; url != "" {
		out = append(out, protocol.RouteProxy{Source: "system", Kind: "pac", Value: hideUserinfo(url)})
	}
	if on(v["AutoDetect"]) {
		out = append(out, protocol.RouteProxy{Source: "system", Kind: "pac", Value: "auto-detect"})
	}
	return out
}

func on(dword string) bool {
	n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(dword), "0x"), 16, 32)
	return err == nil && n != 0
}

// winProxies reads "host:port" for all, or "http=host:port;https=…".
func winProxies(source, value string) (out []protocol.RouteProxy) {
	if !strings.Contains(value, "=") {
		return []protocol.RouteProxy{{Source: source, Kind: "all", Value: hideUserinfo(value)}}
	}
	for _, part := range strings.Split(value, ";") {
		if kind, host, ok := strings.Cut(strings.TrimSpace(part), "="); ok && host != "" {
			out = append(out, protocol.RouteProxy{Source: source, Kind: strings.ToLower(kind), Value: hideUserinfo(host)})
		}
	}
	return out
}

// parseWinHTTP reads WinHttpSettings, a binary value: a header of 12 bytes
// (size, counter, flags), then the proxy, the bypass list and the address of a
// configuration script, each with its length in four bytes. Flags: 2 is a
// proxy, 4 a script. A value that does not fit is not a proxy that is off:
// it returns "unknown".
func parseWinHTTP(text string) []protocol.RouteProxy {
	var raw string
	for _, v := range parseReg(text) {
		if v.name == "WinHttpSettings" && v.typ == "REG_BINARY" {
			raw = v.data
		}
	}
	b, err := hex.DecodeString(raw)
	if err != nil || len(b) < 16 {
		return []protocol.RouteProxy{{Source: "winhttp", Kind: "unknown", Value: ""}}
	}
	flags := binary.LittleEndian.Uint32(b[8:])
	rest := b[12:]
	next := func() (string, bool) {
		if len(rest) < 4 {
			return "", false
		}
		n := int(binary.LittleEndian.Uint32(rest))
		if n < 0 || len(rest)-4 < n {
			return "", false
		}
		s := string(rest[4 : 4+n])
		rest = rest[4+n:]
		return s, true
	}
	var out []protocol.RouteProxy
	proxy, ok := next()
	if !ok {
		return []protocol.RouteProxy{{Source: "winhttp", Kind: "unknown", Value: ""}}
	}
	if flags&2 != 0 && proxy != "" {
		out = append(out, winProxies("winhttp", proxy)...)
	}
	if _, ok := next(); ok && flags&4 != 0 {
		if url, ok := next(); ok && url != "" {
			out = append(out, protocol.RouteProxy{Source: "winhttp", Kind: "pac", Value: hideUserinfo(url)})
		}
	}
	return out
}

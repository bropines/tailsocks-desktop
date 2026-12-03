package routecheck

import (
	"context"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	macRoute   = "/sbin/route"
	macNetstat = "/usr/sbin/netstat"
	macScutil  = "/usr/sbin/scutil"
)

func (e env) darwin(ctx context.Context, s *sources) osData {
	var d osData
	for _, f := range []struct{ flag, dest string }{{"inet", "0.0.0.0/0"}, {"inet6", "::/0"}} {
		if out, ok := e.tool(ctx, s, macNetstat, "-rn", "-f", f.flag); ok {
			d.defaults = append(d.defaults, parseNetstatDefaults(out, f.dest)...)
		}
	}
	d.lookup = func(ctx context.Context, addr netip.Addr) protocol.RouteHop {
		args := []string{"-n", "get", addr.String()}
		if addr.Is6() {
			args = []string{"-n", "get", "-inet6", addr.String()}
		}
		out, err := e.run(ctx, macRoute, args...)
		return parseRouteGetMac(out, err)
	}
	if out, ok := e.tool(ctx, s, macScutil, "--dns"); ok {
		d.dns = parseScutilDNS(out)
	} else {
		d.dns.Problem = "scutil --dns failed"
	}
	if out, ok := e.tool(ctx, s, macScutil, "--proxy"); ok {
		d.proxy = parseScutilProxy(out)
	}
	d.proxy = append(d.proxy, envProxy(e.getenv)...)
	return d
}

// parseNetstatDefaults reads "netstat -rn -f inet" or "inet6". A gateway like
// link#20, or a link-local address without a host, only says "on this link".
func parseNetstatDefaults(text, dest string) (out []protocol.RouteHop) {
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) < 4 || f[0] != "default" {
			continue
		}
		h := protocol.RouteHop{
			Kind: protocol.RouteKindDefault, Dest: dest, State: protocol.HopOK,
			Gateway: f[1], Interface: f[3],
			// "I" is a route that only a program that binds the interface uses.
			Scoped: strings.Contains(f[2], "I"),
		}
		if strings.HasPrefix(h.Gateway, "link#") || strings.HasPrefix(h.Gateway, "fe80::%") {
			h.Gateway = ""
		}
		out = append(out, h)
	}
	return out
}

// parseRouteGetMac reads "route -n get". The way to nowhere is an error of the
// program, with "not in table", and is not a failure to look.
func parseRouteGetMac(out string, err error) protocol.RouteHop {
	h := protocol.RouteHop{State: protocol.HopUnknown}
	for line := range strings.Lines(out) {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "interface":
			h.Interface = strings.TrimSpace(value)
		case "gateway":
			h.Gateway = strings.TrimSpace(value)
		}
	}
	switch {
	case h.Interface != "":
		h.State = protocol.HopOK
		if strings.HasPrefix(h.Gateway, "link#") {
			h.Gateway = ""
		}
	case err != nil && strings.Contains(err.Error(), "not in table"):
		h.State = protocol.HopNone
	case err != nil:
		h.Problem = oneLine(err.Error())
	default:
		h.Problem = "the system names no interface"
	}
	return h
}

// parseScutilDNS reads the first part of "scutil --dns": what the system
// uses for ordinary queries. The part for scoped queries is for programs that
// choose an interface.
//
// A resolver without a domain answers all names, unless it is "Supplemental":
// then it is only asked for the search domains. A resolver with a domain is a
// rule for that domain.
func parseScutilDNS(text string) protocol.RouteDNS {
	type block struct {
		domain  string
		servers []string
		iface   string
		flags   string
		order   int
	}
	var blocks []block
	var search []string
	seen := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	var cur *block
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "DNS configuration (for scoped") {
			break
		}
		if strings.HasPrefix(line, "resolver #") {
			blocks = append(blocks, block{order: 1 << 30})
			cur = &blocks[len(blocks)-1]
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || cur == nil {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case key == "domain":
			cur.domain = strings.TrimSuffix(value, ".")
		case strings.HasPrefix(key, "search domain["):
			if !seen(search, value) {
				search = append(search, value)
			}
		case strings.HasPrefix(key, "nameserver["):
			cur.servers = append(cur.servers, value)
		case key == "if_index":
			// "20 (utun4)"
			if _, name, ok := strings.Cut(value, "("); ok {
				cur.iface = strings.TrimSuffix(name, ")")
			}
		case key == "flags":
			cur.flags = value
		case key == "order":
			if n, err := strconv.Atoi(value); err == nil {
				cur.order = n
			}
		}
	}
	sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].order < blocks[j].order })
	d := protocol.RouteDNS{Search: search}
	for _, b := range blocks {
		switch {
		case len(b.servers) == 0:
		case b.domain != "":
			if !hasRule(d.Rules, b.domain) {
				d.Rules = append(d.Rules, protocol.RouteDNSRule{Domain: b.domain, Servers: b.servers, Interface: b.iface})
			}
		case strings.Contains(b.flags, "Supplemental"):
		default:
			for _, server := range b.servers {
				if !hasResolver(d.Resolvers, server) {
					d.Resolvers = append(d.Resolvers, protocol.RouteResolver{Address: server, Interface: b.iface})
				}
			}
		}
	}
	return d
}

func hasRule(rules []protocol.RouteDNSRule, domain string) bool {
	for _, r := range rules {
		if r.Domain == domain {
			return true
		}
	}
	return false
}

func hasResolver(list []protocol.RouteResolver, address string) bool {
	for _, r := range list {
		if r.Address == address {
			return true
		}
	}
	return false
}

// parseScutilProxy reads "scutil --proxy". Only what is on is returned.
func parseScutilProxy(text string) (out []protocol.RouteProxy) {
	v := map[string]string{}
	for line := range strings.Lines(text) {
		if key, value, ok := strings.Cut(line, " : "); ok {
			v[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	for _, p := range []struct{ kind, prefix string }{{"http", "HTTP"}, {"https", "HTTPS"}, {"socks", "SOCKS"}, {"ftp", "FTP"}} {
		if v[p.prefix+"Enable"] != "1" {
			continue
		}
		out = append(out, protocol.RouteProxy{Source: "system", Kind: p.kind, Value: hostPort(v[p.prefix+"Proxy"], v[p.prefix+"Port"])})
	}
	if v["ProxyAutoConfigEnable"] == "1" {
		out = append(out, protocol.RouteProxy{Source: "system", Kind: "pac", Value: hideUserinfo(v["ProxyAutoConfigURLString"])})
	}
	return out
}

func hostPort(host, port string) string {
	switch {
	case host == "":
		return "?"
	case port == "":
		return hideUserinfo(host)
	}
	return hideUserinfo(host) + ":" + port
}

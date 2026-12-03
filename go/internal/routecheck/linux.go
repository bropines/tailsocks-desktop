package routecheck

import (
	"context"
	"net/netip"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (e env) linux(ctx context.Context, s *sources) osData {
	var d osData
	ip, err := e.lookPath("ip")
	if err != nil {
		s.failed("ip", err)
	} else {
		for _, f := range []struct{ flag, dest string }{{"-4", "0.0.0.0/0"}, {"-6", "::/0"}} {
			if out, ok := e.tool(ctx, s, ip, f.flag, "route", "show", "default"); ok {
				d.defaults = append(d.defaults, parseIPDefaults(out, f.dest)...)
			}
			if out, ok := e.tool(ctx, s, ip, f.flag, "rule", "show"); ok {
				for _, r := range customRules(out) {
					if f.flag == "-6" {
						r += " (ipv6)"
					}
					d.rules = append(d.rules, r)
				}
			}
		}
		d.lookup = func(ctx context.Context, addr netip.Addr) protocol.RouteHop {
			out, err := e.run(ctx, ip, "route", "get", addr.String())
			return parseIPRouteGet(out, err)
		}
	}
	d.dns = e.linuxDNS(ctx, s)
	d.proxy = envProxy(e.getenv)
	return d
}

// linuxDNS asks systemd-resolved, which knows the servers of each interface
// and its domains. Without it only /etc/resolv.conf is left.
func (e env) linuxDNS(ctx context.Context, s *sources) protocol.RouteDNS {
	if path, err := e.lookPath("resolvectl"); err == nil {
		if out, ok := e.tool(ctx, s, path, "status", "--no-pager"); ok {
			if d := parseResolvectl(out); len(d.Resolvers)+len(d.Rules) > 0 {
				return d
			}
		}
	}
	b, err := e.read("/etc/resolv.conf")
	if err != nil {
		s.failed("/etc/resolv.conf", err)
		return protocol.RouteDNS{Problem: oneLine(err.Error())}
	}
	s.ok("/etc/resolv.conf")
	return parseResolvConf(string(b))
}

// parseIPDefaults reads "ip route show default". Lines with a "nexthop" have
// several ways at once, and are shown by their interfaces.
func parseIPDefaults(text, dest string) (out []protocol.RouteHop) {
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "default" {
			continue
		}
		h := protocol.RouteHop{Kind: protocol.RouteKindDefault, Dest: dest, State: protocol.HopOK}
		for i := 1; i+1 < len(f); i++ {
			switch f[i] {
			case "via":
				h.Gateway = f[i+1]
			case "dev":
				h.Interface = f[i+1]
			}
		}
		if h.Interface != "" {
			out = append(out, h)
		}
	}
	return out
}

// parseIPRouteGet reads "ip route get": the system's own choice, with its
// rules and tables.
func parseIPRouteGet(out string, err error) protocol.RouteHop {
	h := protocol.RouteHop{State: protocol.HopUnknown}
	f := strings.Fields(strings.SplitN(out, "\n", 2)[0])
	if len(f) > 0 {
		switch f[0] {
		case "unreachable", "blackhole", "prohibit", "throw":
			h.State = protocol.HopNone
			return h
		}
	}
	for i := 0; i+1 < len(f); i++ {
		switch f[i] {
		case "via":
			h.Gateway = f[i+1]
		case "dev":
			h.Interface = f[i+1]
		}
	}
	switch {
	case h.Interface != "":
		h.State = protocol.HopOK
	case err != nil && strings.Contains(err.Error(), "unreachable"):
		h.State = protocol.HopNone
	case err != nil:
		h.Problem = oneLine(err.Error())
	default:
		h.Problem = "the system names no interface"
	}
	return h
}

// customRules leaves out the three that every system has.
func customRules(text string) (out []string) {
	for line := range strings.Lines(text) {
		line = oneLine(line)
		switch line {
		case "", "0: from all lookup local", "32766: from all lookup main", "32767: from all lookup default":
			continue
		}
		out = append(out, line)
	}
	return out
}

// parseResolvectl reads "resolvectl status". A link is for all names if it
// has +DefaultRoute or the domain ~. . Its other domains are rules, and the
// ones without ~ are also search domains.
func parseResolvectl(text string) protocol.RouteDNS {
	type link struct {
		name       string
		servers    []string
		domains    []string
		defaultFor bool
	}
	links := []*link{{}} // the first is "Global"
	cur := links[0]
	var key string
	for line := range strings.Lines(text) {
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			continue
		case trim == "Global":
			cur, key = links[0], ""
			continue
		case strings.HasPrefix(trim, "Link "):
			cur = &link{name: linkName(trim)}
			links, key = append(links, cur), ""
			continue
		}
		// Every key has a space, except Protocols. A line without one goes on
		// with the key before: more servers, or more domains. An IPv6 address
		// has colons, but no space.
		k, v, ok := strings.Cut(trim, ":")
		if !ok || !(strings.Contains(k, " ") || k == "Protocols") {
			k, v = key, trim
		}
		key = k
		switch k {
		case "DNS Servers":
			for _, s := range strings.Fields(v) {
				if a := cleanServer(s); a != "" {
					cur.servers = append(cur.servers, a)
				}
			}
		case "DNS Domain":
			cur.domains = append(cur.domains, strings.Fields(v)...)
		case "Protocols":
			if strings.Contains(v, "+DefaultRoute") {
				cur.defaultFor = true
			}
		}
	}
	d := protocol.RouteDNS{}
	for n, l := range links {
		for _, dom := range l.domains {
			switch name := strings.TrimPrefix(dom, "~"); {
			case name == ".":
				l.defaultFor = true
			case dom != name:
				if len(l.servers) > 0 && !hasRule(d.Rules, name) {
					d.Rules = append(d.Rules, protocol.RouteDNSRule{Domain: name, Servers: l.servers, Interface: l.name})
				}
			default:
				d.Search = appendNew(d.Search, name)
				if len(l.servers) > 0 && !hasRule(d.Rules, name) {
					d.Rules = append(d.Rules, protocol.RouteDNSRule{Domain: name, Servers: l.servers, Interface: l.name})
				}
			}
		}
		if n == 0 || l.defaultFor {
			for _, server := range l.servers {
				if !hasResolver(d.Resolvers, server) {
					d.Resolvers = append(d.Resolvers, protocol.RouteResolver{Address: server, Interface: l.name})
				}
			}
		}
	}
	return d
}

func appendNew(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// linkName is eth0 in "Link 2 (eth0)".
func linkName(line string) string {
	_, name, ok := strings.Cut(line, "(")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSpace(name), ")")
}

// cleanServer takes the address from the forms that systemd-resolved writes:
// 1.1.1.1:53#name, [::1]:53, fe80::1%2#name. "" is no address.
func cleanServer(s string) string {
	s, _, _ = strings.Cut(s, "#")
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 0 {
			s = s[1:end]
		}
	} else if strings.Count(s, ":") == 1 { // IPv4 with a port
		s, _, _ = strings.Cut(s, ":")
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return ""
	}
	return a.String()
}

// parseResolvConf reads the lines nameserver, search and domain.
func parseResolvConf(text string) protocol.RouteDNS {
	d := protocol.RouteDNS{}
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "nameserver":
			if a := cleanServer(f[1]); a != "" && !hasResolver(d.Resolvers, a) {
				d.Resolvers = append(d.Resolvers, protocol.RouteResolver{Address: a})
			}
		case "search", "domain":
			if f[0] == "domain" {
				d.Search = nil
			}
			for _, s := range f[1:] {
				if strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
					break
				}
				d.Search = appendNew(d.Search, s)
			}
		}
	}
	return d
}

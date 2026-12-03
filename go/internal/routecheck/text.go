package routecheck

import (
	"fmt"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// VerdictText is the line for a verdict, in English. A code that is not known
// is said so.
func VerdictText(v protocol.RouteVerdict) string {
	with := func(format string) string {
		if v.Subject == "" {
			return strings.NewReplacer(" ({subject})", "", " {subject}", "").Replace(format)
		}
		return strings.ReplaceAll(format, "{subject}", v.Subject)
	}
	switch v.Code {
	case protocol.VerdictAllTUN:
		return with("All traffic goes through a Tailscale interface ({subject})")
	case protocol.VerdictPartTUN:
		return with("Only a part of the traffic goes through a Tailscale interface ({subject})")
	case protocol.VerdictTailnetOnly:
		return with("Only tailnet addresses go through Tailscale ({subject})")
	case protocol.VerdictProxyOnly:
		return "Only apps with the proxy go through Tailscale"
	case protocol.VerdictOtherVPN:
		return with("Another VPN owns the default route ({subject})")
	case protocol.VerdictNoRoute:
		return "This computer has no route to the internet"
	case protocol.VerdictRoutesUnknown:
		return "Where traffic goes is not known"
	case protocol.VerdictDNSLeak:
		return with("DNS can leak to {subject} while all traffic goes through Tailscale")
	case protocol.VerdictDNSTailnet:
		return "All DNS servers are reached through Tailscale"
	case protocol.VerdictDNSSystem:
		return with("DNS goes to the servers of the network ({subject})")
	case protocol.VerdictDNSUnknown:
		return "Where DNS goes is not known"
	}
	return "Not known: " + v.Code
}

func hopLabel(h protocol.RouteHop) string {
	switch h.Kind {
	case protocol.RouteKindPublic:
		// The address is only the one that was looked up.
		return "public " + family(h)
	case protocol.RouteKindRange:
		return "range " + h.Dest
	case protocol.RouteKindPeer:
		return "device " + h.Dest
	case protocol.RouteKindMagicDNS:
		return "MagicDNS " + h.Dest
	case protocol.RouteKindResolver:
		return "DNS server " + h.Dest
	}
	return h.Kind + " " + h.Dest
}

func hopLine(h protocol.RouteHop) string {
	var b strings.Builder
	b.WriteString(hopLabel(h) + ": ")
	switch h.State {
	case protocol.HopNone:
		b.WriteString("no route")
	case protocol.HopOK:
		b.WriteString(h.Interface)
		if h.Gateway != "" {
			b.WriteString(" via " + h.Gateway)
		}
		for _, mark := range []struct {
			on   bool
			text string
		}{{h.Tailscale, "Tailscale"}, {h.VPN, "looks like another VPN"}, {h.Scoped, "only for apps that choose an interface"}} {
			if mark.on {
				b.WriteString(" (" + mark.text + ")")
			}
		}
	default:
		b.WriteString("not known")
		if h.Problem != "" {
			b.WriteString(": " + h.Problem)
		}
	}
	return b.String()
}

// Text is the whole check for a person. It has the real addresses: the layer
// hides the private ones before it sends it as RouteCheck.Text.
func Text(c protocol.RouteCheck) string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	line("Check routing (%s)", c.OS)
	for _, v := range c.Verdicts {
		line("* %s", VerdictText(v))
		if v.Reason != "" {
			line("    %s", v.Reason)
		}
	}
	line("\n== Routes")
	for _, h := range c.Routes {
		line("%s", hopLine(h))
	}
	if len(c.Tailscale) > 0 {
		line("Tailscale interfaces: %s", strings.Join(c.Tailscale, ", "))
	}
	for _, r := range c.Rules {
		line("Rule: %s", r)
	}
	line("\n== DNS")
	for n, r := range c.DNS.Resolvers {
		at := ""
		if r.Interface != "" {
			at = " (" + r.Interface + ")"
		}
		line("%d. %s%s", n+1, r.Address, at)
	}
	for _, r := range c.DNS.Rules {
		at := ""
		if r.Interface != "" {
			at = " (" + r.Interface + ")"
		}
		line("Rule: %s -> %s%s", r.Domain, strings.Join(r.Servers, ", "), at)
	}
	if len(c.DNS.Search) > 0 {
		line("Search domains: %s", strings.Join(c.DNS.Search, ", "))
	}
	line("MagicDNS: %s", c.DNS.MagicDNS)
	if c.DNS.Problem != "" {
		line("Problem: %s", c.DNS.Problem)
	}
	line("\n== Proxy")
	for _, p := range c.Proxy {
		line("%s: %s %s", p.Source, p.Kind, p.Value)
	}
	if len(c.Proxy) == 0 {
		line("none is set (where it could be read)")
	}
	line("\n== Read")
	for _, s := range c.Sources {
		if s.Problem != "" {
			line("%s: %s (%s)", s.Name, s.State, s.Problem)
		} else {
			line("%s: %s", s.Name, s.State)
		}
	}
	return b.String()
}

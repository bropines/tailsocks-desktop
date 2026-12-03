package routecheck

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Judge says in few lines what the facts mean. It only has the facts: a way
// that was not read is "unknown", and a verdict never calls it fine. One line
// is about the way of traffic, and one about DNS.
func Judge(c protocol.RouteCheck) []protocol.RouteVerdict {
	way := judgeWay(c)
	return []protocol.RouteVerdict{way, judgeDNS(c, way.Code == protocol.VerdictAllTUN)}
}

type class int

const (
	classTUN class = iota
	classVPN
	classPlain
	classNone
	classUnknown
)

func classOf(h protocol.RouteHop) class {
	switch {
	case h.State == protocol.HopNone:
		return classNone
	case h.State != protocol.HopOK:
		return classUnknown
	case h.Tailscale:
		return classTUN
	case h.VPN:
		return classVPN
	}
	return classPlain
}

func hops(c protocol.RouteCheck, kind string) (out []protocol.RouteHop) {
	for _, h := range c.Routes {
		if h.Kind == kind {
			out = append(out, h)
		}
	}
	return out
}

func family(h protocol.RouteHop) string {
	if strings.Contains(h.Dest, ":") {
		return "IPv6"
	}
	return "IPv4"
}

func shortHop(h protocol.RouteHop) string {
	switch classOf(h) {
	case classNone:
		return family(h) + " has no route"
	case classUnknown:
		reason := h.Problem
		if reason == "" {
			reason = "not known"
		}
		return family(h) + ": " + reason
	}
	text := family(h) + " goes to " + h.Interface
	if h.Gateway != "" {
		text += " via " + h.Gateway
	}
	return text
}

func judgeWay(c protocol.RouteCheck) protocol.RouteVerdict {
	public := hops(c, protocol.RouteKindPublic)
	if len(public) == 0 {
		return protocol.RouteVerdict{Code: protocol.VerdictRoutesUnknown, Reason: "nothing was looked up"}
	}
	var lines []string
	counts := map[class]int{}
	var vpnHop, tunHop protocol.RouteHop
	for _, h := range public {
		k := classOf(h)
		counts[k]++
		lines = append(lines, shortHop(h))
		switch k {
		case classVPN:
			vpnHop = h
		case classTUN:
			tunHop = h
		}
	}
	reason := strings.Join(lines, "; ")
	known := len(public) - counts[classNone] - counts[classUnknown]
	switch {
	case counts[classUnknown] > 0:
		return protocol.RouteVerdict{Code: protocol.VerdictRoutesUnknown, Reason: reason}
	case known == 0:
		return protocol.RouteVerdict{Code: protocol.VerdictNoRoute, Reason: reason}
	case counts[classTUN] == known:
		return protocol.RouteVerdict{Code: protocol.VerdictAllTUN, Subject: tunHop.Interface, Reason: reason}
	case counts[classVPN] > 0 && counts[classTUN] == 0:
		return protocol.RouteVerdict{Code: protocol.VerdictOtherVPN, Subject: vpnHop.Interface, Reason: reason}
	case counts[classTUN] > 0:
		return protocol.RouteVerdict{Code: protocol.VerdictPartTUN, Subject: tunHop.Interface, Reason: reason}
	}
	// Everything goes the usual way. Does the tailnet have its own?
	for _, kind := range []string{protocol.RouteKindRange, protocol.RouteKindPeer, protocol.RouteKindMagicDNS} {
		for _, h := range hops(c, kind) {
			if classOf(h) == classTUN {
				return protocol.RouteVerdict{Code: protocol.VerdictTailnetOnly, Subject: h.Interface, Reason: reason + "; " + h.Dest + " goes to " + h.Interface}
			}
		}
	}
	return protocol.RouteVerdict{Code: protocol.VerdictProxyOnly, Reason: reason + "; no tailnet address goes to a Tailscale interface"}
}

func judgeDNS(c protocol.RouteCheck, allTUN bool) protocol.RouteVerdict {
	unknown := func(subject, reason string) protocol.RouteVerdict {
		return protocol.RouteVerdict{Code: protocol.VerdictDNSUnknown, Subject: subject, Reason: reason}
	}
	if len(c.DNS.Resolvers) == 0 {
		if c.DNS.Problem != "" {
			return unknown("", c.DNS.Problem)
		}
		return unknown("", "no DNS server for all names was found")
	}
	var outside, unclear, tailnet []string
	var why []string
	for _, r := range c.DNS.Resolvers {
		var h *protocol.RouteHop
		for _, x := range hops(c, protocol.RouteKindResolver) {
			if x.Dest == r.Address {
				h = &x
				break
			}
		}
		addr, _ := netip.ParseAddr(r.Address)
		switch {
		case addr.IsLoopback():
			unclear = append(unclear, r.Address)
			why = append(why, r.Address+" is a resolver on this computer: where it forwards is not known")
		case h == nil:
			unclear = append(unclear, r.Address)
			why = append(why, r.Address+" was not looked up")
		case classOf(*h) == classTUN:
			tailnet = append(tailnet, r.Address)
		case classOf(*h) == classUnknown:
			unclear = append(unclear, r.Address)
			why = append(why, r.Address+": "+h.Problem)
		case classOf(*h) == classNone:
			unclear = append(unclear, r.Address)
			why = append(why, r.Address+" has no route")
		default:
			outside = append(outside, r.Address)
			why = append(why, r.Address+" goes to "+h.Interface)
		}
	}
	reason := strings.Join(why, "; ")
	switch {
	case allTUN && len(outside) > 0:
		return protocol.RouteVerdict{Code: protocol.VerdictDNSLeak, Subject: strings.Join(outside, ", "), Reason: reason}
	case len(outside) == 0 && len(unclear) > 0:
		return unknown(strings.Join(unclear, ", "), reason)
	case len(outside) == 0:
		return protocol.RouteVerdict{Code: protocol.VerdictDNSTailnet, Subject: strings.Join(tailnet, ", "), Reason: fmt.Sprintf("%d DNS servers, all reached through Tailscale", len(tailnet))}
	}
	return protocol.RouteVerdict{Code: protocol.VerdictDNSSystem, Subject: strings.Join(outside, ", "), Reason: reason}
}

package protocol

// MethodRouteCheck is "Check routing": where this computer really sends
// traffic and DNS. It runs the system's own read-only tools (route tables,
// DNS and proxy settings), sends no packet and changes nothing. It needs no
// account. Whatever cannot be read is "unknown", with the reason in Problem
// or in Sources: a client must never show it as fine.
const MethodRouteCheck = "diagnostics.route_check" // {} -> RouteCheck

type RouteCheck struct {
	OS string `json:"os"` // "darwin", "linux" or "windows"
	// Routes: the default routes, then what the system chooses for the
	// tested destinations.
	Routes []RouteHop `json:"routes"`
	// Tailscale are the interfaces that have a Tailscale address, such as the
	// one of TUN or of another Tailscale client.
	Tailscale []string `json:"tailscale"`
	// Rules are the custom rules of Linux that choose a route table (ip
	// rule), without the three standard ones. Other systems have none here.
	Rules    []string       `json:"rules,omitempty"`
	DNS      RouteDNS       `json:"dns"`
	Proxy    []RouteProxy   `json:"proxy"`
	Verdicts []RouteVerdict `json:"verdicts"`
	// Sources says what was read and what failed, so that a missing part is
	// explained.
	Sources []RouteSource `json:"sources"`
	// Text is all of it as English text for copying, with private data hidden
	// like in the report. The layer fills it; it may be empty.
	Text string `json:"text,omitempty"`
}

// RouteHop.Kind. A client shows another one as a plain destination.
const (
	RouteKindDefault  = "default"  // Dest is 0.0.0.0/0 or ::/0
	RouteKindPublic   = "public"   // a public address, Dest
	RouteKindRange    = "range"    // Dest is 100.64.0.0/10 or fd7a:115c:a1e0::/48, tested with Probe
	RouteKindPeer     = "peer"     // a device of a tailnet
	RouteKindMagicDNS = "magicdns" // 100.100.100.100
	RouteKindResolver = "resolver" // a DNS server of the system
)

// RouteHop.State
const (
	HopOK      = "ok"      // with Interface
	HopNone    = "none"    // the system has no route
	HopUnknown = "unknown" // see Problem
)

type RouteHop struct {
	Kind  string `json:"kind"`
	Dest  string `json:"dest"`
	Probe string `json:"probe,omitempty"`
	State string `json:"state"`
	// Interface and Gateway are as the system names them. A gateway is
	// empty on a link without one.
	Interface string `json:"interface,omitempty"`
	Gateway   string `json:"gateway,omitempty"`
	// Tailscale: the interface has a Tailscale address.
	Tailscale bool `json:"tailscale,omitempty"`
	// VPN: it looks like the interface of another VPN (point-to-point, or
	// a known name). A VPN that pretends to be Ethernet is not found.
	VPN bool `json:"vpn,omitempty"`
	// Scoped: macOS uses this default route only for programs that bind an
	// interface.
	Scoped  bool   `json:"scoped,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// RouteDNS.MagicDNS
const (
	MagicDefault = "default" // 100.100.100.100 answers the names that nothing else does
	MagicSplit   = "split"   // only for some names
	MagicNo      = "no"
	MagicUnknown = "unknown"
)

type RouteDNS struct {
	// Resolvers answer every name, in the order that the system uses.
	Resolvers []RouteResolver `json:"resolvers"`
	// Rules are servers for single names or domains (split DNS, NRPT).
	Rules    []RouteDNSRule `json:"rules"`
	Search   []string       `json:"search"`
	MagicDNS string         `json:"magicdns"`
	Problem  string         `json:"problem,omitempty"`
}

type RouteResolver struct {
	Address   string `json:"address"`
	Interface string `json:"interface,omitempty"` // which one has this setting
}

type RouteDNSRule struct {
	Domain    string   `json:"domain"` // "ts.net", or ".ts.net" as NRPT writes it
	Servers   []string `json:"servers"`
	Interface string   `json:"interface,omitempty"`
}

// RouteProxy is a proxy that the system or the environment says programs
// should use. Settings that are off are not here.
type RouteProxy struct {
	Source string `json:"source"` // "system", "env", "winhttp"
	Kind   string `json:"kind"`   // "http", "https", "socks", "ftp", "pac"; others are shown as they are
	Value  string `json:"value"`
}

// RouteVerdict is one line of the summary. Code may get new values: a client
// shows those as not known.
type RouteVerdict struct {
	Code string `json:"code"`
	// Subject is what the line is about: an interface, or a DNS server.
	Subject string `json:"subject,omitempty"`
	// Reason says how it was found, in English, for showing as it is.
	Reason string `json:"reason,omitempty"`
}

// RouteVerdict.Code
const (
	VerdictAllTUN        = "all_tun"      // all traffic goes through a Tailscale interface
	VerdictPartTUN       = "part_tun"     // one of IPv4 and IPv6 does, the other does not
	VerdictTailnetOnly   = "tailnet_only" // only tailnet addresses go through Tailscale
	VerdictProxyOnly     = "proxy_only"   // nothing goes through Tailscale unless a program uses a proxy
	VerdictOtherVPN      = "other_vpn"    // another VPN has the default route
	VerdictRoutesUnknown = "routes_unknown"
	VerdictNoRoute       = "no_route"    // the system has no route to the internet
	VerdictDNSLeak       = "dns_leak"    // a DNS server outside Tailscale is used while all traffic is in it
	VerdictDNSTailnet    = "dns_tailnet" // every DNS server is reached through Tailscale
	VerdictDNSSystem     = "dns_system"  // the DNS servers are those of the network
	VerdictDNSUnknown    = "dns_unknown"
)

// RouteSource.State
const (
	SourceOK      = "ok"
	SourceMissing = "missing" // there is nothing to read, as with no registry key
	SourceFailed  = "failed"  // see Problem
)

type RouteSource struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
}

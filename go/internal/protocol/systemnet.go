package protocol

// MethodSystemNetwork reads how this computer itself gets to the internet, and
// its DNS servers. It changes nothing and sends nothing. It only has facts,
// and not why they are so.
const MethodSystemNetwork = "diagnostics.system_network" // {} -> SystemNetwork

type SystemNetwork struct {
	// Routes are one for IPv4 and one for IPv6.
	Routes []SystemRoute `json:"routes"`
	// DNS are the servers by the place that names them.
	DNS []SystemDNS `json:"dns"`
	// DNSFrom says what is read, and so what can be missing, see DNSFromFile.
	DNSFrom string `json:"dns_from"`
	// DNSProblem is why something that is usually read is missing, or "".
	DNSProblem string `json:"dns_problem,omitempty"`
}

// SystemRoute.State. A client must show others as not known.
const (
	// The interface is a point-to-point one, like those of VPNs. Some modems
	// have them too.
	RouteTunnel = "tunnel"
	// It is not one. But a VPN can also pretend to be a normal network.
	RouteNormal = "normal"
	// Two parts of the internet are reached through different interfaces, or
	// only one of them can be reached. See Interfaces.
	RouteMixed   = "mixed"
	RouteNone    = "none"    // there is no way
	RouteUnknown = "unknown" // see Problem
)

// SystemRoute is the way of a new connection of an ordinary program. A VPN can
// still send single programs another way.
type SystemRoute struct {
	Family     string   `json:"family"` // "ipv4" or "ipv6"
	State      string   `json:"state"`
	Interfaces []string `json:"interfaces,omitempty"`
	Problem    string   `json:"problem,omitempty"`
}

// SystemNetwork.DNSFrom
const (
	// Linux: /etc/resolv.conf. If it only names the one of systemd-resolved on
	// this computer, then also the file with those that it asks.
	DNSFromFile = "file"
	// macOS: the same file, but the system only writes its main servers there.
	// Most programs do not read it.
	DNSFromMacFile = "mac_file"
	// Windows: all network adapters that are up. Rules for single names (NRPT)
	// are not read.
	DNSFromAdapters = "adapters"
)

// SystemDNS can have no servers: then this place names none.
type SystemDNS struct {
	Source  string   `json:"source"` // a path, or the name of an adapter
	Servers []string `json:"servers"`
}

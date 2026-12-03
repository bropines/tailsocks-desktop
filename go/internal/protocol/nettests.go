package protocol

// These measure something or look something up, and only while they are
// called. The account's own tailscaled does it, so its kill switch, its
// proxies and its control server apply like to everything else that it does.
// TUN has its own tailscaled, which they know nothing about.
const (
	// Sends one ping and waits up to 5 seconds. Call it again for more.
	MethodAccountPing = "account.ping" // DeviceParams -> Ping
	// It takes some seconds. An answer may be some seconds old, see Netcheck.At.
	MethodAccountNetcheck = "account.netcheck" // AccountParams -> Netcheck
	MethodAccountDNS      = "account.dns"      // AccountParams -> DNS; asks no server
	// The same lookup as that of a program which asks 100.100.100.100.
	MethodAccountDNSQuery = "account.dns_query" // DNSQueryParams -> DNSAnswer
)

// Ping.Status. A client must accept others.
const (
	PingAnswered = "answered"
	PingNoAnswer = "no_answer" // in time
	// Only Tailscale's own programs can answer. This device has another
	// WireGuard, like the exit nodes of Mullvad. Nothing was sent.
	PingImpossible = "impossible"
	PingRefused    = "refused" // tailscaled did not send it, see Error
)

type Ping struct {
	Status string `json:"status"`
	// Only with PingAnswered: the way of this one answer, like in
	// DeviceTraffic, and how long it took. Traffic may use another way. 0, and
	// so also a missing time, is less than a step of the computer's clock.
	Path      string  `json:"path,omitempty"`
	Addr      string  `json:"addr,omitempty"`
	LatencyMS float64 `json:"latency_ms,omitempty"`

	Error string `json:"error,omitempty"`

	RelayName string `json:"relay_name,omitempty"` // with PathRelay, see DeviceTraffic
}

// Netcheck.Status. A client must accept others.
const (
	NetcheckDone     = "done"
	NetcheckNoRelays = "no_relays" // the control server gave none, so there is nothing to measure with
	NetcheckNoReport = "no_report" // tailscaled reported nothing in time, for example without a network
)

// Netcheck is a report that tailscaled made when it was asked. What is missing
// is not known. It does not look for captive portals: this tailscaled cannot.
type Netcheck struct {
	Status string `json:"status"`
	At     int64  `json:"at"` // Unix time

	UDP    *bool `json:"udp,omitempty"`
	IPv4   *bool `json:"ipv4,omitempty"`
	IPv6   *bool `json:"ipv6,omitempty"`
	IPv6OS *bool `json:"ipv6_os,omitempty"` // only if IPv6 does not work: the system has it
	// HardNAT says that the NAT uses another port for each destination. Then
	// direct connections are often not possible.
	HardNAT *bool `json:"hard_nat,omitempty"`
	// PortMapping are the protocols that the router offers for it, "none", or
	// "" if that is not known.
	PortMapping string `json:"port_mapping,omitempty"`
	// PublicV4 and PublicV6 are this computer's addresses as the relays see
	// them. These questions never go through an exit node.
	PublicV4 string `json:"public_v4,omitempty"`
	PublicV6 string `json:"public_v6,omitempty"`

	// Relays are all of the control server, the nearest first. Those that were
	// not measured this time come last: tailscaled measures all of them at
	// most every 5 minutes, and without UDP it does not tell the latency.
	Relays []NetcheckRelay `json:"relays"`

	// Interface has the default route of this computer. Its MTU is too small
	// for direct connections if it is less than MTUNeeded. 0 is not known.
	Interface string `json:"interface,omitempty"`
	MTU       int    `json:"mtu,omitempty"`
	MTUNeeded int    `json:"mtu_needed,omitempty"`
}

type NetcheckRelay struct {
	ID        int64    `json:"id"`
	Code      string   `json:"code,omitempty"`
	Name      string   `json:"name,omitempty"`
	LatencyMS *float64 `json:"latency_ms,omitempty"` // missing if it was not measured
	Home      bool     `json:"home,omitempty"`       // other devices reach this one through it
}

// DNS.Proxies: who is asked for the names that the account's proxies look up,
// except for names of the tailnet. A client must accept others.
const (
	// tailscaled's own resolver, as for 100.100.100.100: split DNS, the exit
	// node's DNS or the tailnet's servers, and Backup if there are none.
	// With the kill switch, a server of Backup in a network that it allows
	// is asked directly for public names. Never this computer's DNS (patch
	// 42-own-dns, once desktop 99o).
	ProxyDNSTailscaled = "tailscaled"
	// The DNS-over-HTTPS server in DNS.DoH, reached as the user's connections
	// are: through the exit node, under its kill switch. The tailnet's names
	// and split DNS still go to tailscaled's resolver.
	ProxyDNSDoH = "doh"

	// Only from layers before patch 99o (now core patch 42):
	ProxyDNSSystem = "system" // this computer's own DNS
	// The exit node, or Backup through it if it serves no DNS. Nothing else,
	// except for what the kill switch was told to allow.
	ProxyDNSExit = "exit"
	// Without the kill switch: the exit node, or this computer's own DNS if
	// the exit node serves none.
	ProxyDNSExitOrSystem = "exit_or_system"
)

// DNS is what tailscaled got from the control server for 100.100.100.100, and
// what the proxies do. Long lists are cut.
type DNS struct {
	// Off means that the user does not use the rest here, see
	// Prefs.TailnetDNSOff.
	Off      bool   `json:"off,omitempty"`
	MagicDNS bool   `json:"magic_dns,omitempty"` // it knows the names of the devices
	Suffix   string `json:"suffix,omitempty"`    // of those names

	Servers []DNSServer `json:"servers,omitempty"` // for all other names
	Routes  []DNSRoute  `json:"routes,omitempty"`
	Search  []string    `json:"search,omitempty"`
	Records int         `json:"records,omitempty"` // how many more names the control server gave
	Cut     bool        `json:"cut,omitempty"`     // something is missing from the lists

	Proxies string   `json:"proxies"`
	Backup  []string `json:"backup,omitempty"` // with ProxyDNSTailscaled and ProxyDNSExit
	DoH     string   `json:"doh,omitempty"`    // with ProxyDNSDoH
}

type DNSServer struct {
	Addr string `json:"addr"` // an IP address, or the URL of DNS over HTTPS
	// WithExitNode says that it is asked also while there is an exit node.
	// Usually the exit node is asked instead.
	WithExitNode bool `json:"with_exit_node,omitempty"`
}

// DNSRoute says who is asked for the names in a domain. Without servers they
// are only those that tailscaled knows itself.
type DNSRoute struct {
	Domain  string      `json:"domain"`
	Servers []DNSServer `json:"servers,omitempty"`
}

// Why DNS servers outside of a protected exit node may see a name. A client
// must accept others, and must ask about them too.
const (
	DNSLeavesNoExit   = "no_exit_node"   // none is selected
	DNSLeavesNoSwitch = "no_kill_switch" // it may go around the exit node
	DNSLeavesDirect   = "direct_dns"     // Options.KillSwitchDNS
	// Options.KillSwitchAllow, Options.KillSwitchCGNAT or Prefs.ExitNodeLAN: a
	// server there may be asked directly.
	DNSLeavesNetworks = "networks"
)

type DNSQueryParams struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"` // see DNSTypes; "" is A
	// Accept are those of DNSAnswer.Ask that the user has accepted.
	Accept []string `json:"accept,omitempty"`
}

// DNSTypes are the types of records that can be looked up.
var DNSTypes = []string{"A", "AAAA", "CNAME", "MX", "NS", "PTR", "SOA", "SRV", "TXT"}

type DNSAnswer struct {
	// Ask is why the user must be asked first, see DNSLeavesNoExit and the
	// others. Nothing was looked up then, and the rest is empty.
	Ask []string `json:"ask,omitempty"`

	Code    string            `json:"code,omitempty"` // such as NOERROR and NXDOMAIN
	Records []DNSAnswerRecord `json:"records,omitempty"`
	Cut     bool              `json:"cut,omitempty"` // there are more, or a value is longer
	// Servers are those that tailscaled has for this name, also if it knows
	// the name itself. It does not say which one has answered, and it may have
	// been the backup.
	Servers   []DNSServer `json:"servers,omitempty"`
	LatencyMS float64     `json:"latency_ms,omitempty"`
	At        int64       `json:"at,omitempty"` // Unix time
}

type DNSAnswerRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	TTL   uint32 `json:"ttl"` // in seconds
	Value string `json:"value"`
}

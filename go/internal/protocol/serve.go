package protocol

// What an account makes reachable. The app keeps none of it: tailscaled has
// it, and "tailscale serve" or another program may change it at any time. So
// a client asks for it while it is shown, and it is not in the snapshot.
const (
	MethodAccountExposure = "account.exposure" // AccountParams -> Exposure; only looks
	// MethodAccountServePlan says what a change would do, and does nothing.
	MethodAccountServePlan = "account.serve_plan" // ServeChange -> ServePlan
	// MethodAccountServeApply does exactly what the user has seen in a plan.
	// If that is not so any more, it is CodeServeChanged: plan again and ask
	// again.
	MethodAccountServeApply = "account.serve_apply" // ServeApplyParams -> {}
	// MethodAccountServeCert writes a certificate and its private key to a new
	// file. Ask first: whoever has the key can pretend to be this device in
	// the network. If there is no valid certificate, tailscaled gets one, see
	// ServeRiskCertificate. The key is in no answer.
	MethodAccountServeCert = "account.serve_cert" // ServeCertParams -> {}
)

// More error codes. After each of them nothing was changed.
const (
	CodeServeChanged  = "serve_changed"   // not as in the plan any more
	CodeServeTarget   = "serve_target"    // the target cannot be used
	CodeServeOwnProxy = "serve_own_proxy" // the target is a proxy of TailSocks
	CodeServeListen   = "serve_listen"    // the port or the path cannot be used
	CodeServeHTTPS    = "serve_https"     // the network has no HTTPS certificates
	CodeServeFunnel   = "serve_funnel"    // see ServeFunnel.Blocked
	CodeServeFixed    = "serve_fixed"     // see Serve.Fixed and ServeEntry.Fixed
	CodeServeFile     = "serve_file"      // the file for the key cannot be used
	CodeServeService  = "serve_service"   // see HostedServices.Blocked, or the name is wrong
)

// Exposure is what tailscaled said. A part that is nil is not known, and the
// text next to it says why. It never means that nothing is reachable. What is
// in the snapshot, such as Settings, is not repeated here.
type Exposure struct {
	Serve        *Serve       `json:"serve,omitempty"`
	ServeProblem string       `json:"serve_problem,omitempty"`
	Node         *ExposedNode `json:"node,omitempty"`
	NodeProblem  string       `json:"node_problem,omitempty"`
}

// ExposedNode is what this computer offers the tailnet as a device. The
// tailnet's rules decide who may use it.
type ExposedNode struct {
	ShieldsUp bool `json:"shields_up"`
	// Routes are the subnets that it offers. Those in RoutesWaiting nobody
	// can use yet, because the control server has not approved them.
	Routes        []string `json:"routes,omitempty"`
	RoutesWaiting []string `json:"routes_waiting,omitempty"`
	// ExitNode: it offers to be one. ExitNodeWaiting is as above.
	ExitNode        bool `json:"exit_node"`
	ExitNodeWaiting bool `json:"exit_node_waiting,omitempty"`
	SSH             bool `json:"ssh"`
	// Taildrop: the network allows sending files.
	Taildrop bool `json:"taildrop"`
	// More are other things that are on, see Exposed*. A client shows one
	// that it does not know as it is.
	More []string `json:"more,omitempty"`
}

const (
	ExposedWebClient    = "web_client"    // tailscaled's web page for managing it, port 5252
	ExposedAppConnector = "app_connector" // carries the traffic of some names for other devices
	ExposedPeerRelay    = "peer_relay"    // a UDP port of this computer relays for other devices
	ExposedServices     = "services"      // it offers to host Tailscale Services
)

// Serve is tailscaled's serve config. Any program of the user may have
// written its texts. Addresses and targets have no control characters and are
// not long.
type Serve struct {
	// Host is the device's full name in the tailnet, or "" if it has none.
	// Without it nothing can be shared.
	Host string `json:"host,omitempty"`
	// HTTPS: the network gives this device certificates.
	HTTPS   bool         `json:"https"`
	Entries []ServeEntry `json:"entries"`
	Funnel  ServeFunnel  `json:"funnel"`
	// Fixed says why nothing at all can be changed, or is "".
	Fixed string `json:"fixed,omitempty"`
	// Paused are entries that only this layer still knows. They come back
	// only with ServeResume. If PausedProblem says why they cannot be read,
	// it is not known whether there are some.
	Paused        []PausedServe `json:"paused,omitempty"`
	PausedProblem string        `json:"paused_problem,omitempty"`
	// Services is nil from a layer that cannot change them. It would take no
	// notice of the Service fields below, and so change what is shared under
	// the device's own name. A client must not send them to it.
	Services *HostedServices `json:"services,omitempty"`
	// SeveralPorts is false from a layer that takes no notice of Ports and
	// Also in a ServeChange, and would do only a part. Do not send them to it.
	SeveralPorts bool `json:"several_ports,omitempty"`
}

// HostedServices are the Tailscale Services of this device. tailscaled knows
// no others of the network.
type HostedServices struct {
	// Blocked says why nothing can be added to them, or is "".
	Blocked string          `json:"blocked,omitempty"`
	List    []HostedService `json:"list"`
}

// HostedServices.Blocked. A client shows another one as not possible.
const (
	ServicesServer   = "server"   // not Tailscale's control server, and it offers none here
	ServicesUntagged = "untagged" // only a device with a tag can host them
)

// HostedService is one that has entries, or that the device offers to host.
type HostedService struct {
	Name string `json:"name"` // such as svc:web, exactly as it is
	Host string `json:"host,omitempty"`
	// Configured: it has entries, or something else that answers.
	Configured bool `json:"configured,omitempty"`
	// Advertised: the device offers to host it. If not, the network sends it
	// no new connections, as after "tailscale serve drain".
	Advertised bool `json:"advertised,omitempty"`
	// Approved: the network has this device as a host, and IPs are the
	// addresses of the Service. If it is false, an admin must approve the
	// device, or must first create the Service: the device does not know
	// which. It is nil if it is not known.
	Approved *bool    `json:"approved,omitempty"`
	IPs      []string `json:"ips,omitempty"`
}

// PausedServe is an entry that tailscaled does not have. Entry says what it
// would be now, without Funnel.
type PausedServe struct {
	ID    string     `json:"id"`
	Entry ServeEntry `json:"entry"`
}

// ServeFixedUnknown is in Serve.Fixed: the config has parts that this layer
// does not know. It does not show them, and a change would lose them.
const ServeFixedUnknown = "unknown_parts"

// How devices connect to an entry. Anything else is not known.
const (
	ServeHTTPS = "https"
	ServeHTTP  = "http"
	ServeTCP   = "tcp"
	ServeTLS   = "tls" // tailscaled ends TLS and passes on plain TCP
)

// What an entry leads to. Anything else is not known.
const (
	ServeProxy    = "proxy" // a web server
	ServeForward  = "forward"
	ServeText     = "text"
	ServeFile     = "file" // a file or a folder
	ServeRedirect = "redirect"
	ServeNothing  = "nothing"
	ServeTun      = "tun" // all of a Service's traffic
)

// Why one entry cannot be changed here. Anything else cannot be either.
const (
	// ServeForeground: it belongs to a program that still runs, such as
	// "tailscale serve" in a terminal, and ends with it. tailscaled does not
	// say which program that is.
	ServeForeground = "foreground"
	ServeService    = "service" // of a Tailscale Service, see ServeEntry.Service
)

type ServeEntry struct {
	Address string `json:"address"` // a URL, or HOST:PORT
	Listen  string `json:"listen"`
	Kind    string `json:"kind"`
	Target  string `json:"target,omitempty"`

	// These three name the entry in a ServeChange or a ServeRef, exactly as
	// they are. Host and Path are empty if it is all of the port.
	Port uint16 `json:"port"`
	Host string `json:"host,omitempty"`
	Path string `json:"path,omitempty"`

	// Internet: Funnel is on for its port. So anybody on the internet can
	// reach it if the network allows Funnel.
	Internet bool `json:"internet,omitempty"`
	// Unused: the config has it, but tailscaled answers nothing there now.
	Unused bool `json:"unused,omitempty"`
	// OtherName: it is for another name than the device has now, for example
	// the one before a rename.
	OtherName bool `json:"other_name,omitempty"`
	// OwnProxy: it leads to a proxy of TailSocks. The settings that close the
	// proxies to the tailnet do nothing about it.
	OwnProxy bool   `json:"own_proxy,omitempty"`
	Fixed    string `json:"fixed,omitempty"`
	// ProxyProtocol is the version of the PROXY protocol that tells the
	// target who has connected, or 0.
	ProxyProtocol int `json:"proxy_protocol,omitempty"`
	// Short: Target is not exactly what the config has.
	Short bool `json:"short,omitempty"`
	// Cert is the name whose certificate it uses, if the network offers one.
	// Only an Exposure has it.
	Cert string `json:"cert,omitempty"`
	// Service, such as svc:web, names it too if it is of one. Fixed is
	// ServeService then, but only for clients that do not know this field.
	Service string `json:"service,omitempty"`
	// Group: entries of one list with the same number, other than 0, differ
	// only in their port. A client can show them as one. The numbers mean
	// nothing else and can change with each answer. Only an Exposure has them.
	Group int `json:"group,omitempty"`
}

// ServeFunnel says whether Funnel can be turned on, as far as the device
// knows.
type ServeFunnel struct {
	Ports   []uint16 `json:"ports,omitempty"` // the usual ones that the network allows
	Blocked string   `json:"blocked,omitempty"`
}

// ServeFunnel.Blocked. A client shows another one as not possible.
const (
	FunnelShieldsUp = "shields_up" // incoming connections are blocked
	FunnelServer    = "server"     // not Tailscale's control server, and it offers no Funnel
	FunnelNoHTTPS   = "no_https"   // HTTPS is off in the tailnet
	FunnelNoAccess  = "no_access"  // the tailnet's rules do not give it to this device
	FunnelNoPorts   = "no_ports"   // they do, but for none of the usual ports
)

// Actions of a ServeChange. All other entries stay as they are.
const (
	ServeAdd       = "add"
	ServeRemove    = "remove"
	ServeRemoveAll = "remove_all" // all without ServeEntry.Fixed
	ServeFunnelOn  = "funnel_on"  // for all entries of a port with HTTPS or TCP with TLS
	ServeFunnelOff = "funnel_off"
	// ServeEdit replaces the entry From with what the rest says, in one step.
	// Funnel stays as it is if the port does, and is never on for a new port
	// only because of From. A paused entry stays paused.
	ServeEdit = "change"
	// ServePause removes an entry and keeps it in the layer. It only comes
	// back, without Funnel, with ServeResume and all the questions of a plan.
	// Paused names it for that and for ServeForget, which deletes it.
	ServePause  = "pause"
	ServeResume = "resume"
	ServeForget = "forget"
	// These are for all of Service. "on" and "off" are only about whether the
	// device offers to host it. A new Service is turned on with its first
	// entry, and it is turned off when its last one is removed or paused.
	ServeServiceOn     = "service_on"
	ServeServiceOff    = "service_off"
	ServeServiceRemove = "service_remove" // with all its entries
)

// ServeRef names an entry, or one that is paused.
type ServeRef struct {
	Port   uint16 `json:"port,omitempty"`
	Host   string `json:"host,omitempty"`
	Path   string `json:"path,omitempty"`
	Paused string `json:"paused,omitempty"` // then nothing else is set
	// Service is ServeEntry.Service.
	Service string `json:"service,omitempty"`
}

type ServeChange struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	// Port is not for "remove_all", "resume", "forget" and "service_...".
	Port uint16 `json:"port,omitempty"`
	// Host is only for "remove" and "pause". Path is for them, "add" and
	// "change"; in the last two an empty one is "/", and TCP has none.
	Host string `json:"host,omitempty"`
	Path string `json:"path,omitempty"`

	// These are for "add" and "change". Listen is https, http, tcp or tls.
	Listen string `json:"listen,omitempty"`
	// Target is like 3000, localhost:3000 or https://localhost:3000/app. A
	// folder, a file and a Unix socket are not possible.
	Target string `json:"target,omitempty"`
	// Text is shown instead of a target. It is not for TCP.
	Text   string `json:"text,omitempty"`
	Funnel bool   `json:"funnel,omitempty"` // only for HTTPS and tls
	// Redirect is where browsers are sent instead, such as
	// https://example.com. "301:" and the like before it choose the status,
	// and ${HOST} and ${REQUEST_URI} in it are of the request. It is not for
	// TCP. A "change" without Target, Text and Redirect keeps the old one.
	Redirect string `json:"redirect,omitempty"`
	// ProxyProtocol is 1 or 2, only for tcp and tls.
	ProxyProtocol int       `json:"proxy_protocol,omitempty"`
	From          *ServeRef `json:"from,omitempty"`   // for "change"
	Paused        string    `json:"paused,omitempty"` // see ServePause
	// Service is where the entry is or should be, and empty for the device's
	// own name. A new one may be without "svc:". Funnel does not lead there.
	Service string `json:"service,omitempty"`

	// Ports are more ports than Port, for "add" and "change". Also are more
	// entries that the change is about, not for "add". In a "change" they
	// differ from From only in their port. With Funnel they are only ports,
	// and paused ones are only Paused. All of it is one write, or nothing is
	// changed at all. See Serve.SeveralPorts.
	Ports []uint16   `json:"ports,omitempty"`
	Also  []ServeRef `json:"also,omitempty"`
}

// ServeMaxText is the longest ServeChange.Text or Redirect, in bytes.
const ServeMaxText = 4096

type ServePlan struct {
	// ETag is of the config that the plan is about.
	ETag string `json:"etag"`
	// Opens are entries that become reachable for somebody, or that lead to
	// something else than before. Closes are those that were there before,
	// and are not any more.
	Opens  []ServeEntry `json:"opens,omitempty"`
	Closes []ServeEntry `json:"closes,omitempty"`
	// Risks are all that the user must agree to, or none. A client that does
	// not know one must not apply the plan.
	Risks []string `json:"risks,omitempty"`
	// Proxy is only there with ServeRiskProxy, without a name and password.
	Proxy string `json:"proxy,omitempty"`
	// Advertises are the Services that the device begins to offer to host,
	// and Withdraws are those that it no longer offers.
	Advertises []string `json:"advertises,omitempty"`
	Withdraws  []string `json:"withdraws,omitempty"`
}

const (
	// Devices in the tailnet can reach what opens, as far as its rules allow.
	ServeRiskTailnet = "tailnet"
	// Anybody on the internet can reach what opens with Internet.
	ServeRiskInternet = "internet"
	// The target is not on this computer. tailscaled connects to it directly:
	// not through the exit node, and also if the kill switch blocks.
	ServeRiskElsewhere = "elsewhere"
	// tailscaled connects to the target through the SOCKS5 proxy for the
	// control server. So even "localhost" is the computer of that proxy, and
	// it sees the traffic.
	ServeRiskProxy = "proxy"
	// The full name of the device becomes public in the list of certificates
	// (Certificate Transparency), and tailscaled itself asks Let's Encrypt.
	ServeRiskCertificate = "certificate"
	// Something else that was there is replaced.
	ServeRiskReplaces = "replaces"
	// What opens is of a Service. It can be reached as soon as the network has
	// approved this device as a host, and its rules may do that at once. Then
	// connections to the Service that would go to its other hosts can come
	// here.
	ServeRiskService = "service"
	// As ServeRiskCertificate, for the full name of a Service.
	ServeRiskServiceCertificate = "service_certificate"
)

type ServeApplyParams struct {
	Change ServeChange `json:"change"`
	// ETag and Accept are the plan's ETag and Risks, after the user has
	// agreed to them.
	ETag   string   `json:"etag"`
	Accept []string `json:"accept,omitempty"`
}

type ServeCertParams struct {
	ID string `json:"id"`
	// Name is ServeEntry.Cert as the user has seen it. If it is none of this
	// device's any more, it is CodeServeChanged.
	Name string `json:"name"`
	// Path is the whole path of a file that is not there yet. It is created so
	// that only the user can read it. If the folder cannot do that, nothing
	// is written.
	Path string `json:"path"`
}

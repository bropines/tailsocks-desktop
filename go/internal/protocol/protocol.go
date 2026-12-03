// Package protocol is what tailsocksd speaks with the app, the CLI and MCP.
//
// Every message is one JSON object on one line. The first request must be
// "hello" with the same protocol version. Each request gets exactly one
// response with its id: a result or an error with a reason. A client that asked
// for events first gets a full snapshot in the answer to hello, and then a new
// full snapshot after every change. So a client never has to merge changes,
// and after a reconnect it simply starts again.
//
// The event "shutdown" says that the layer ends on purpose, so a client should
// not start it again by itself. Without it the layer has crashed.
//
// "shutdown" is the only request that also works without hello. It and its
// parameters must stay the same in all versions: after an update it is how a
// new app ends an old layer.
package protocol

import "encoding/json"

// Version changes whenever an older client or layer would misread the other.
const Version = 1

// The longest lines. A snapshot of a large tailnet takes several megabytes.
const (
	MaxRequest = 1 << 20
	MaxMessage = 64 << 20
)

type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Message is a response (ID is set) or an event (Event is set).
type Message struct {
	ID     uint64          `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`

	Event    string    `json:"event,omitempty"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`

	// Layer comes with CodeProtocol, so that the client knows which of the two
	// is newer.
	Layer *Layer `json:"layer,omitempty"`
}

const (
	EventSnapshot = "snapshot" // with Snapshot
	EventShutdown = "shutdown"
)

type Error struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	ReasonCode string `json:"reason_code,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// Error codes. Clients choose what to do by code and show the message.
const (
	CodeBadRequest = "bad_request"
	CodeProtocol   = "protocol_mismatch"
	CodeNotFound   = "not_found"
	CodeState      = "wrong_state" // not possible now, for example the account is stopped
	CodeFailed     = "failed"
)

// Methods and their parameters.
const (
	MethodHello         = "hello"          // HelloParams -> HelloResult
	MethodAccountAdd    = "account.add"    // AddParams -> Account
	MethodAccountRemove = "account.remove" // AccountParams -> {}; only a stopped account
	MethodAccountStart  = "account.start"  // AccountParams -> {}
	MethodAccountStop   = "account.stop"   // AccountParams -> {}; stays stopped until started
	MethodAccountLogin  = "account.login"  // LoginParams -> {}; the link comes as an event
	MethodAccountSet    = "account.set"    // SetParams -> {}
	MethodAccountPrefs  = "account.prefs"  // PrefsParams -> {}; only after a login
	MethodAccountRename = "account.rename" // RenameParams -> {}; in any state
	MethodAccountLogout = "account.logout" // AccountParams -> LogoutResult; then it needs a new login
	MethodShutdown      = "shutdown"       // ShutdownParams -> {}
)

type HelloParams struct {
	Protocol int    `json:"protocol"`
	Client   string `json:"client"` // shown in the log, not trusted
	Events   bool   `json:"events"`
	// Brief leaves the accounts out of the answer, for a client that only
	// makes a call. It does nothing together with Events.
	Brief bool `json:"brief,omitempty"`
	// Questions says that this client shows Agents.Questions to the user. It
	// needs Events. Without such a client no agent can ask for anything.
	Questions bool `json:"questions,omitempty"`
}

type HelloResult struct {
	Protocol int      `json:"protocol"`
	Version  string   `json:"version"` // of the layer
	Snapshot Snapshot `json:"snapshot"`
	Build    string   `json:"build,omitempty"` // see Layer
	// Capabilities are what not every layer with this protocol may do, such
	// as CapabilityTUN. They stay the same until it ends.
	Capabilities []string `json:"capabilities,omitempty"`
}

type AccountParams struct {
	ID string `json:"id"`
}

type AddParams struct {
	Name string `json:"name"`
	// ControlURL is empty for Tailscale itself. http:// is fine, for example
	// for a Headscale in the local network.
	ControlURL string `json:"control_url,omitempty"`
	// Way is missing for the system's proxy, see ControlParams.
	Way *FirstWay `json:"way,omitempty"`
}

type LoginParams struct {
	ID string `json:"id"`
	// AuthKey is used once. It is never stored, logged or sent back.
	AuthKey string `json:"auth_key,omitempty"`
}

// SetParams changes only the fields that are present.
type SetParams struct {
	ID        string `json:"id"`
	Connected *bool  `json:"connected,omitempty"` // like "tailscale up" and "down"
	// ExitNode is a stable node ID, or "" for none.
	ExitNode *string `json:"exit_node,omitempty"`
}

// PrefsParams changes only the fields that are present, see Prefs.
type PrefsParams struct {
	ID           string  `json:"id"`
	Hostname     *string `json:"hostname,omitempty"`
	AcceptRoutes *bool   `json:"accept_routes,omitempty"`
	ShieldsUp    *bool   `json:"shields_up,omitempty"`

	ExitNodeLAN   *bool `json:"exit_node_lan,omitempty"`
	TailnetDNSOff *bool `json:"tailnet_dns_off,omitempty"`
}

type RenameParams struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ShutdownParams struct {
	// StopAccounts also stops every tailscaled. Otherwise they go on running
	// and the next layer finds them.
	StopAccounts bool `json:"stop_accounts"`
}

// Snapshot is everything a client shows. It holds no secrets.
type Snapshot struct {
	Seq      uint64    `json:"seq"` // grows with every change
	Accounts []Account `json:"accounts"`
	Tailcat  *Tailcat  `json:"tailcat,omitempty"`
	// Admin has the profiles with checks in the background, see AdminChecks.
	Admin []AdminFound `json:"admin,omitempty"`
	// Agents is missing from an older layer.
	Agents *Agents `json:"agents,omitempty"`
	// DNSBridge is missing from an older layer, which has none.
	DNSBridge *DNSBridge `json:"dns_bridge,omitempty"`
}

// Process states of an account's tailscaled.
const (
	ProcessStopped  = "stopped"  // by the user, or not started yet
	ProcessStarting = "starting" // started or found, its LocalAPI does not answer yet
	ProcessRunning  = "running"
	ProcessWaiting  = "waiting" // it died and will be started again
	ProcessFailed   = "failed"  // gave up, see Problem
)

type Account struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ControlURL string `json:"control_url,omitempty"`
	SocksAddr  string `json:"socks_addr"`
	// HTTPAddr is "" while the HTTP proxy is off (Options.HTTPOff). Its port is
	// kept for when it is on again, see account.Options.HTTPOff.
	HTTPAddr string `json:"http_addr"`
	// HTTPPort is the account's HTTP port, also while the proxy is off. It is
	// missing from an older layer.
	HTTPPort int `json:"http_port,omitempty"`

	Process string `json:"process"`
	PID     int    `json:"pid,omitempty"`
	// Problem says in words what is wrong, or is "".
	Problem string `json:"problem,omitempty"`

	// The rest comes from tailscaled and is only present while it runs.
	State    string `json:"state,omitempty"` // ipn.State: NeedsLogin, Running, ...
	LoginURL string `json:"login_url,omitempty"`
	User     string `json:"user,omitempty"`
	Self     *Node  `json:"self,omitempty"`
	ExitNode string `json:"exit_node,omitempty"` // the selected one, even if it is not there
	Peers    []Node `json:"peers,omitempty"`
	Prefs    *Prefs `json:"prefs,omitempty"`

	// Options are those that the user wants. A running tailscaled has them
	// too: it is restarted when they change.
	Options Options `json:"options"`

	// KillSwitch is nil while the switch is off, and while tailscaled's
	// warnings are not known, for example because it does not run.
	KillSwitch *KillSwitch `json:"kill_switch,omitempty"`
	Taildrop   *Taildrop   `json:"taildrop,omitempty"`
	// ControlProxyInUse is the proxy for the control server, without a name
	// and password, that tailscaled was started with or will be. "" is none.
	// It is missing if it is not known.
	ControlProxyInUse *string `json:"control_proxy_in_use,omitempty"`
	// ControlProblem is missing as long as the control server can be reached.
	ControlProblem *ControlProblem `json:"control_problem,omitempty"`
	// Health are tailscaled's warnings, the most severe first. They only say
	// what tailscaled knows. Problem is what the layer knows.
	Health []Health `json:"health,omitempty"`
	// ControlProxyIgnored are proxies of the environment, without names and
	// passwords, that tailscaled does not get, or will not: they are proxies
	// of TailSocks's own accounts, and it could connect through itself.
	ControlProxyIgnored []string `json:"control_proxy_ignored,omitempty"`
	// Settings are missing from an older layer.
	Settings *Settings `json:"settings,omitempty"`
	// Reach is there only while tailscaled may not follow Settings.
	Reach *Reach `json:"reach,omitempty"`
	// ReachStopped is there if the layer has stopped the account by itself.
	ReachStopped *ReachStopped `json:"reach_stopped,omitempty"`
	// RemotePaired is how many devices RemoteList has.
	RemotePaired int `json:"remote_paired,omitempty"`
	// Drive is missing from an older layer, which has no Taildrive.
	Drive *Drive `json:"drive,omitempty"`
	// ByeDPI is missing from an older layer.
	ByeDPI *ByeDPI `json:"byedpi,omitempty"`
	// DriveProxy is missing from an older layer.
	DriveProxy *DriveProxy `json:"drive_proxy,omitempty"`
	// Sharing is missing from an older layer, which shares no folders.
	Sharing *Sharing `json:"sharing,omitempty"`
	// LAN is there if the proxies are open to the local network, or may be.
	// If it is missing, they are certainly not, but only with LANKnown. An
	// older layer sends neither of them, or only LAN.
	LAN      *LAN `json:"lan,omitempty"`
	LANKnown bool `json:"lan_known,omitempty"`
	// Managed is missing from an older layer, which cannot be managed.
	Managed *Managed `json:"managed,omitempty"`
	// ProblemCode is one of Reason..., or "". Problem has the words for it.
	ProblemCode string `json:"problem_code,omitempty"`
	// ExitDirect is there while the layer waits for the exit node to come
	// back, see MethodAccountExitDirect. An older layer never sends it.
	ExitDirect *ExitDirect `json:"exit_direct,omitempty"`
}

// Prefs are the settings as tailscaled has them. A logout resets them.
type Prefs struct {
	// Hostname is what this computer asks to be called in the tailnet, or ""
	// for its own name. The control server may choose another one.
	Hostname     string `json:"hostname"`
	AcceptRoutes bool   `json:"accept_routes"` // reach the subnets behind other devices
	ShieldsUp    bool   `json:"shields_up"`    // refuse incoming connections

	// ExitNodeLAN only matters with the kill switch: while there is no route
	// through the exit node, private and link-local addresses are then reached
	// directly, around it.
	ExitNodeLAN bool `json:"exit_node_lan,omitempty"`
	// TailnetDNSOff means that 100.100.100.100 does not ask the tailnet's DNS
	// servers. The names that the proxies look up do not depend on it.
	TailnetDNSOff bool `json:"tailnet_dns_off,omitempty"`
}

type Node struct {
	ID             string   `json:"id"` // stable node ID
	Name           string   `json:"name"`
	OS             string   `json:"os,omitempty"`
	IPs            []string `json:"ips,omitempty"`
	Online         bool     `json:"online"`
	ExitNodeOption bool     `json:"exit_node_option,omitempty"`

	// The rest changes rarely, and only other devices have it. What changes
	// all the time is in Traffic.
	LastSeen  int64    `json:"last_seen,omitempty"`  // Unix time, if it is offline and that is known
	KeyExpiry int64    `json:"key_expiry,omitempty"` // Unix time, or 0 for never
	Expired   bool     `json:"expired,omitempty"`    // its key is no longer valid
	Owner     string   `json:"owner,omitempty"`      // the login name, if it is another user
	Tags      []string `json:"tags,omitempty"`       // a device with tags has no owner
	Shared    string   `json:"shared,omitempty"`
	// App is the program that the device says it is. Tailscale's own clients
	// say nothing. It is not to be trusted, like its name.
	App string `json:"app,omitempty"`

	Taildrop string `json:"taildrop,omitempty"` // can it receive files, see TaildropAvailable

	// Where the device says it is: Mullvad's exit nodes, and others that the
	// administrator placed. It is only for showing and sorting, like its name.
	Country     string `json:"country,omitempty"`      // as people write it, "Sweden"
	CountryCode string `json:"country_code,omitempty"` // ISO 3166-1 alpha-2
	City        string `json:"city,omitempty"`
	CityCode    string `json:"city_code,omitempty"` // tells cities of one name apart
	// Priority is which exit node of one place to use first: the one with the
	// highest. 0 is no preference. It is the control server's, see
	// tailcfg.Location.
	Priority int `json:"priority,omitempty"`
}

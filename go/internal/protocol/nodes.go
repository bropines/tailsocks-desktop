package protocol

// Everything that changes all the time stays out of the snapshot: each event is
// a full snapshot. A client asks for these only while it shows them.
const (
	MethodAccountTraffic = "account.traffic"           // AccountParams -> Traffic
	MethodAccountDevice  = "account.device"            // DeviceParams -> Device
	MethodAccountSuggest = "account.suggest_exit_node" // AccountParams -> Suggestion

	// DeviceParams -> {}; selects an exit node like account.set, but only if
	// it can be used right now. Otherwise the selection stays as it is.
	MethodAccountUseExitNode = "account.use_exit_node"
)

// Node.Shared. A client must accept others.
const (
	SharedIn  = "in"  // from another tailnet
	SharedOut = "out" // of a user that something here is shared with; it can only connect to us
)

// Ways to a device, as tailscaled uses them now. A client must accept others.
const (
	PathIdle      = "idle"       // nothing was sent to it lately, so there is no way
	PathDirect    = "direct"     // Addr is the device's address
	PathRelay     = "relay"      // Addr is the code of the DERP region
	PathPeerRelay = "peer_relay" // Addr is the address of the other device that relays
	PathUnknown   = "unknown"    // something was sent, but tailscaled does not say how
)

// Traffic has only the devices with traffic. All others are idle and have sent
// and received nothing. It may be some seconds old.
type Traffic struct {
	Devices []DeviceTraffic `json:"devices"`
	// Read says when the counters were read, without any counters of its own.
	// Without its Clock and Run that is not certain, and there is no speed.
	// See also DeviceTraffic.Session.
	Read SpeedReading `json:"read,omitzero"`
}

type DeviceTraffic struct {
	ID   string `json:"id"` // stable node ID
	Path string `json:"path"`
	Addr string `json:"addr,omitempty"`
	// Rx and Tx are the bytes that tailscaled has received from the device and
	// sent to it. It counts from zero again when it starts, for example.
	Rx int64 `json:"rx,omitempty"`
	Tx int64 `json:"tx,omitempty"`
	// RelayName is the name of the region whose code is Addr, usually its
	// city, as the control server calls it. "" is not known.
	RelayName string `json:"relay_name,omitempty"`
	// Session is the time of the last handshake, in nanoseconds. tailscaled
	// may remove an idle or changed device from WireGuard with its counters
	// at any moment, and count from zero later, even past the old numbers.
	// That needs a new handshake. So only between two answers with the same
	// Session, which is not 0, nothing that was counted is lost. The usual
	// handshakes every two minutes look the same as a loss.
	Session int64 `json:"session,omitempty"`
}

type DeviceParams struct {
	ID   string `json:"id"`   // of the account
	Node string `json:"node"` // stable node ID
}

// Device is what the control server tells about a device beyond its Node.
// Tailscale's own leaves most of it out. "" is not known.
type Device struct {
	OSVersion string `json:"os_version,omitempty"`
	Distro    string `json:"distro,omitempty"` // of Linux, with its version
	Model     string `json:"model,omitempty"`
	Version   string `json:"version,omitempty"` // of its Tailscale

	// Texts here are shortened. If a list is too long, its last entry says how
	// many are missing.
	User    string   `json:"user,omitempty"`     // the login name; a device with tags has none
	NodeKey string   `json:"node_key,omitempty"` // the public one
	Routes  []string `json:"routes,omitempty"`   // networks behind it, without those of an exit node
	Relay   string   `json:"relay,omitempty"`    // the code of its home region, also if it is not used
	PeerAPI []string `json:"peer_api,omitempty"`
	SSH     bool     `json:"ssh,omitempty"` // it says that it runs Tailscale SSH
	// Capabilities are what the control server gave the device, and Grants
	// what the tailnet's rules let it do here. Both are only names.
	Capabilities []string `json:"capabilities,omitempty"`
	Grants       []string `json:"grants,omitempty"`
	// Services may have a web page. The device reports them itself, and only
	// in some tailnets.
	Services []Service `json:"services,omitempty"`
	// Unix times, or 0 if they are not known.
	Created       int64 `json:"created,omitempty"`
	LastWrite     int64 `json:"last_write,omitempty"` // when something was sent to it
	LastHandshake int64 `json:"last_handshake,omitempty"`

	RelayName string `json:"relay_name,omitempty"` // of Relay, see DeviceTraffic
}

type Service struct {
	Port uint16 `json:"port"`           // of TCP
	Name string `json:"name,omitempty"` // of the program, as the device says
}

// Suggestion.Status. A client must accept others.
const (
	SuggestFound       = "found"
	SuggestNone        = "none"        // the control server recommends no exit node that can be reached
	SuggestNotReady    = "not_ready"   // tailscaled has not measured the relays yet, ask again later
	SuggestUnavailable = "unavailable" // this tailscaled cannot suggest one
)

// Suggestion.Rule: how tailscaled compares exit nodes in this tailnet. It does
// not say why it chose one. A client must accept others.
const (
	RuleNearest  = "nearest"  // the one with the nearest relay, or the nearest place
	RulePriority = "priority" // by priorities from the control server
)

type Suggestion struct {
	Status string `json:"status"`
	// Only with SuggestFound.
	ID      string `json:"id,omitempty"` // stable node ID
	Name    string `json:"name,omitempty"`
	Country string `json:"country,omitempty"`
	City    string `json:"city,omitempty"`
	Rule    string `json:"rule,omitempty"`
}

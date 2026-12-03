package protocol

// CapabilityTUN is in HelloResult if the layer may talk to the TUN service.
// TUN is an experimental feature: the app shows it only if its switch is on
// or a service is installed, and asks the service nothing else before. A
// variable in the layer's environment can take this away, see the server.
// The name stays from the time of the preview.
const CapabilityTUN = "tun_preview"

// The answer to the last three only says that the service did it. After it,
// and after an error, ask for the state again. "off" and some settings choose
// direct access, so a client asks the user first and says what that means.
const (
	MethodTUNStatus = "tun.status" // {} -> TUN
	MethodTUNOn     = "tun.on"     // {} -> {}; the service then starts TUN
	// MethodTUNOff turns TUN off and ends its block. It needs nothing that
	// tun.status says.
	MethodTUNOff      = "tun.off"      // {} -> {}
	MethodTUNSettings = "tun.settings" // TUNSettingsParams -> {}
	// MethodTUNHevOn turns on TUN via hev for one account: hev-socks5-tunnel
	// sends the whole system into that account's SOCKS5 port, and its
	// tailscaled stays a proxy without rights. Only one of the two modes of
	// TUN can be on. A service without it answers with an error.
	MethodTUNHevOn = "tun.hev_on" // TUNHevParams -> {}
	// MethodTUNHevOff is final. tun.off ends TUN via hev too.
	MethodTUNHevOff = "tun.hev_off" // {} -> {}
)

// TUNHevParams chooses the account. LAN lets programs reach the local network
// directly where the system routes it outside the tunnel (macOS); elsewhere
// it changes nothing, see docs/TUN.md.
type TUNHevParams struct {
	ID  string `json:"id"`
	LAN bool   `json:"lan,omitempty"`
}

// TUNHev is TUN via hev in TUNStatus, only from a service that has it.
// Enabled is what the owner wants, State is like TUNStatus.State, and Guard
// like Block: "on", "off" or anything else for not known. While Enabled and
// not running, the guard keeps traffic from going around the tunnel, so
// nothing gets out until it runs again or tun.hev_off.
type TUNHev struct {
	Enabled bool   `json:"enabled"`
	Account string `json:"account,omitempty"` // the account's ID
	Name    string `json:"name,omitempty"`
	Port    int    `json:"port,omitempty"`
	LAN     bool   `json:"lan,omitempty"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
	Warning string `json:"warning,omitempty"`
	Guard   string `json:"guard"`
}

// Error codes of these methods, in addition to the others. An error of the
// service itself has its code after CodeTUNService, such as "tun_not_allowed"
// or "tun_busy", and its own words.
const (
	// Nothing was done: there is no service to connect to, or the connection
	// failed for another reason.
	CodeTUNAbsent    = "tun_absent"
	CodeTUNNoConnect = "tun_no_connection"
	// It is not known whether the service did it.
	CodeTUNUnclear = "tun_unclear"
	CodeTUNService = "tun_"
)

// What TUN.Service can be. A client takes every other value for TUNUnknown.
const (
	TUNAnswers = "answers" // with Status
	// TUNAbsent: the service's socket or pipe is not there. The service is not
	// installed or does not run. A block that it has set up may still be
	// there, so this does not mean that nothing is blocked.
	TUNAbsent  = "absent"
	TUNUnknown = "unknown" // with Problem
)

// What TUN.Owner can be. Only the owner may control TUN. The service decides
// that by who the layer's user is, never by what a client says.
const (
	TUNOwnerNone    = "none" // an administrator must choose one
	TUNOwnerYou     = "you"
	TUNOwnerOther   = "other"
	TUNOwnerUnknown = "unknown"
)

// TUN is what the TUN service says now. The layer keeps none of it, and there
// are no events, so it is already old when it arrives.
type TUN struct {
	Service string `json:"service"`
	Problem string `json:"problem,omitempty"` // why there is no Status
	// You is the user whom the service sees, a UID or SID. "" is not known.
	You    string     `json:"you,omitempty"`
	Owner  string     `json:"owner,omitempty"` // only with Status
	Status *TUNStatus `json:"status,omitempty"`
	// Installed says, when the service does not answer, whether it is
	// installed all the same, such as a service that is stopped. nil is not
	// known. A service that answers is installed.
	Installed *bool `json:"installed,omitempty"`
	// Commands need an administrator. They are only for showing: no part of
	// TailSocks may run them or ask for a password.
	Commands []TUNCommand `json:"commands,omitempty"`
}

// TUNStatus is the Status of package tunservice, field by field; the rules for
// it are there. State, Block and OnFailure may get new values, and those are
// shown as they are. Anything but "off" and "on" in Block is not known.
type TUNStatus struct {
	State     string `json:"state"`
	Enabled   bool   `json:"enabled"`
	Owner     string `json:"owner,omitempty"`
	OwnerNote string `json:"owner_note,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Warning   string `json:"warning,omitempty"`
	// WarningCode and BlockCode may get new values, and those are ignored:
	// the words are still there.
	WarningCode string   `json:"warning_code,omitempty"`
	SSH         bool     `json:"ssh,omitempty"`
	KillSwitch  bool     `json:"kill_switch"`
	OnFailure   string   `json:"on_failure"`
	Block       string   `json:"block"`
	BlockLAN    bool     `json:"block_lan,omitempty"`
	BlockNote   string   `json:"block_note,omitempty"`
	BlockCode   string   `json:"block_code,omitempty"`
	Limits      []string `json:"limits,omitempty"`
	// BeforeRoutes is only there if this system has the choice. True is a
	// leak: with the kill switch tailscaled's own connections that belong in
	// the tunnel may go out directly until the system has their route.
	BeforeRoutes *bool `json:"before_routes,omitempty"`
	// ControlLookup is only there if this system has the choice. True: if
	// nothing else finds the control server while the block is on, the DNS of
	// the current network is asked for its name. That DNS server, and whoever
	// can see plain DNS there, then learn the name and the real address.
	// LookupNote is when that was tried last, and how it ended. It is not
	// tried again before LookupAfter, a time like 2026-12-01T10:00:00Z.
	ControlLookup *bool  `json:"control_lookup,omitempty"`
	LookupNote    string `json:"lookup_note,omitempty"`
	LookupAfter   string `json:"lookup_after,omitempty"`
	// Hev is only there from a service that can run TUN via hev.
	Hev *TUNHev `json:"hev,omitempty"`
}

// Names of commands. A client shows one that it does not know by its name.
const (
	TUNInstall = "install"  // by hand, only for a test computer
	TUNTake    = "take"     // makes You the owner; turns TUN off
	TUNSSHOn   = "ssh_on"   // a client shows what this allows
	TUNSSHOff  = "ssh_off"  // forbids it again
	TUNReset   = "reset"    // stops the service, turns TUN off, ends the block
	TUNLastWay = "last_way" // ends the block without the service's program
)

type TUNCommand struct {
	Name  string   `json:"name"`
	Lines []string `json:"lines"` // one after the other
}

// TUNSettingsParams changes only the fields that are present. The local
// network is not here: that is tailscaled's own setting.
type TUNSettingsParams struct {
	KillSwitch *bool   `json:"kill_switch,omitempty"`
	OnFailure  *string `json:"on_failure,omitempty"` // "block" or "direct"

	BeforeRoutes *bool `json:"before_routes,omitempty"` // an error where Status does not have it

	ControlLookup *bool `json:"control_lookup,omitempty"` // the same
}

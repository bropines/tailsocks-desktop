package protocol

// The TUN's own tailscaled. The layer asks it itself, as the user, and only
// for the owner of TUN while the service says that TUN runs. It keeps nothing.
// All of it needs CapabilityTUN. After a change, and after an error, a client
// asks for TUNNode again.
//
// These choose direct access, so a client asks the user first and says what
// that means: no exit node, the local network beside one, disconnecting, and
// logging out, which also ends the choice of the exit node.
const (
	MethodTUNNode = "tun.node" // {} -> TUNNode
	// MethodTUNLogin begins a login. Without a key its link arrives in
	// TUNNode.LoginURL. A login under way gets a new link, and the old one
	// stops working.
	MethodTUNLogin    = "tun.login"     // TUNLoginParams -> {}
	MethodTUNConnect  = "tun.connect"   // TUNConnectParams -> {}
	MethodTUNExitNode = "tun.exit_node" // TUNExitNodeParams -> {}
	MethodTUNLogout   = "tun.logout"    // {} -> LogoutResult
)

// More error codes. After both nothing was done. CodeTUNNoConnect and
// CodeTUNUnclear are also about tailscaled.
const (
	CodeTUNNotOwner   = "tun_not_owner"   // or it is not known who the owner is
	CodeTUNNotRunning = "tun_not_running" // as the service says
)

// TUNTailscale is Tailscale's own control server. There is no default: an
// empty address never means it.
const TUNTailscale = "tailscale"

type TUNLoginParams struct {
	// ControlURL is an http:// or https:// address, or TUNTailscale. It is
	// required. If tailscaled is logged in to another server, log out first.
	ControlURL *string `json:"control_url,omitempty"`
	// AuthKey is used once. It is never stored, logged or sent back.
	AuthKey string `json:"auth_key,omitempty"`
}

type TUNConnectParams struct {
	Connected *bool `json:"connected,omitempty"` // required
}

// TUNExitNodeParams changes only the fields that are present, in one step.
type TUNExitNodeParams struct {
	// ID is a stable node ID, or "" for none. One can only be selected after
	// the login: tailscaled does not save an earlier choice.
	ID       *string `json:"id,omitempty"`
	AllowLAN *bool   `json:"allow_lan,omitempty"`
}

// TUNUnknown is also the value of these if they could not be read. A client
// takes every other new value for it, and never for "none" or "no".
const (
	TUNProfileNone  = "none"  // never logged in, or logged out
	TUNProfileSaved = "saved" // with a device of its own

	TUNExitNone     = "none"
	TUNExitSelected = "selected"

	TUNPeerOnline  = "online"
	TUNPeerOffline = "offline"
	TUNPeerGone    = "gone" // not in the network any more, or no exit node any more
)

// TUNNode is what the TUN's tailscaled says now. What it did not say is absent
// or TUNUnknown, and never empty.
type TUNNode struct {
	State    string `json:"state,omitempty"` // like Account.State
	LoginURL string `json:"login_url,omitempty"`
	Profile  string `json:"profile"`
	// ControlURL is "" for Tailscale itself. Without a profile it is the
	// server of a login under way, and absent if none was chosen.
	ControlURL *string `json:"control_url,omitempty"`
	User       string  `json:"user,omitempty"`
	Tailnet    string  `json:"tailnet,omitempty"`
	// Self is absent before the login. Its KeyExpiry is 0 for never.
	Self *Node `json:"self,omitempty"`

	Exit TUNExit `json:"exit"`
	// ExitNodes can be selected if they are online. It is absent unless
	// tailscaled is connected: what it knew earlier may have changed.
	ExitNodes *[]TUNExitNode `json:"exit_nodes,omitempty"`
	// Health has tailscaled's warnings, in its words. Absent is not known.
	Health *[]string `json:"health,omitempty"`
	// Problem says why something is missing above.
	Problem string `json:"problem,omitempty"`
}

// TUNExit is the selected exit node.
type TUNExit struct {
	Status string `json:"status"`
	ID     string `json:"id,omitempty"`   // absent if it was selected in another way
	Name   string `json:"name,omitempty"` // if it is known
	Peer   string `json:"peer,omitempty"` // only with TUNExitSelected
	// AllowLAN: the local network stays reachable beside an exit node.
	AllowLAN *bool `json:"allow_lan,omitempty"`
}

type TUNExitNode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	// Suggested by tailscaled. None may be, also if that is not known.
	Suggested bool `json:"suggested,omitempty"`
}

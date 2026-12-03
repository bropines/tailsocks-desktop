package protocol

// What this computer offers to the devices of an account's tailnet, and tells
// its control server. tailscaled keeps all of it, and a logout resets it.
const (
	MethodNodeOptions = "account.node_options" // AccountParams -> NodeOptions; only looks
	// MethodSetNodeOptions needs no restart. Most of it opens something or
	// sends something, so a client asks the user first. Changed tags can end
	// the login: if its rules do not allow them, Tailscale's control server
	// lets the key of the device expire, and also if all tags are removed.
	MethodSetNodeOptions = "account.set_node_options" // NodeOptionsParams -> {}
)

// NodeOptions are too large and too rarely needed for the snapshot.
type NodeOptions struct {
	// Profile says that there is a login that tailscaled saves changes for.
	// It may have expired.
	Profile bool `json:"profile"`

	// ExitNode offers the internet. What the devices send through this
	// computer, also to Routes, leaves it directly: an exit node that is
	// selected here and the kill switch do not change that.
	ExitNode bool     `json:"exit_node"`
	Routes   []string `json:"routes"` // the offered subnets
	// Learned counts the single addresses that the app connector offers. While
	// it is on, they are not in Routes, whoever has added them.
	Learned      int      `json:"learned,omitempty"`
	AppConnector bool     `json:"app_connector"`
	Tags         []string `json:"tags"` // that this device asks for
	// Relay is the UDP port of the peer relay, 0 for any free one, or missing
	// if it is off. RelayAddresses are more addresses that it tells the
	// devices. Only MethodExtraArgs changes those.
	Relay          *uint16  `json:"relay,omitempty"`
	RelayAddresses []string `json:"relay_addresses,omitempty"`
	Posture        bool     `json:"posture"` // the control server may ask for serial numbers and MAC addresses
	SSH            bool     `json:"ssh"`

	// CanSSH and CanPosture say whether it works on this system. Otherwise it
	// can only be turned off. SSHUser is the only user of this computer as
	// whom others can log in, or "" if the name is not known.
	CanSSH     bool   `json:"can_ssh"`
	SSHUser    string `json:"ssh_user,omitempty"`
	CanPosture bool   `json:"can_posture"`

	// Known says that there is a network map. Only then the rest means
	// something. It may be a saved one.
	Known bool `json:"known"`
	// The server does not list these as approved.
	ExitNodeWaiting bool     `json:"exit_node_waiting,omitempty"`
	RoutesWaiting   []string `json:"routes_waiting,omitempty"`
	TagsNow         []string `json:"tags_now,omitempty"`      // that this device has
	RelayRefused    bool     `json:"relay_refused,omitempty"` // by the control server
	// SSHRefused: this tailnet has no SSH for this device. If SSH is on
	// nevertheless, tailscaled also refuses every other change of its
	// settings until it is turned off.
	SSHRefused bool `json:"ssh_refused,omitempty"`
}

// NodeOptionsParams changes only the fields that are present. If one is wrong,
// nothing changes.
type NodeOptionsParams struct {
	ID       string `json:"id"`
	ExitNode *bool  `json:"exit_node,omitempty"`
	// Routes and Tags replace the whole list. They have commas or spaces
	// between them. Routes never has the default routes, see ExitNode.
	Routes *string `json:"routes,omitempty"`
	Tags   *string `json:"tags,omitempty"`
	// Turning AppConnector off also withdraws the single addresses, see
	// NodeOptions.Learned.
	AppConnector *bool   `json:"app_connector,omitempty"`
	Relay        *string `json:"relay,omitempty"` // a UDP port, 0 for any free one, or "" for none
	Posture      *bool   `json:"posture,omitempty"`
	SSH          *bool   `json:"ssh,omitempty"` // it can only be turned on while the account is connected
}

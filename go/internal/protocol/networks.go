package protocol

// These are for the networks that are reached directly although the kill
// switch is on, see Options.KillSwitchAllow.
const (
	MethodAccountNetworks = "account.networks"       // AccountParams -> Networks; only looks
	MethodAccountAllow    = "account.allow_networks" // AllowParams -> {}; restarts a running tailscaled
)

// AllowParams replaces the whole list. Networks are like 192.0.2.0/24, with
// commas or spaces between them, and "" allows none. If one is wrong, nothing
// changes. A list that is all of IPv4 or IPv6 is refused.
type AllowParams struct {
	ID       string `json:"id"`
	Networks string `json:"networks"`
}

type Networks struct {
	// Found are private networks behind the interfaces of other VPNs. Nothing
	// is allowed by itself.
	Found []Network `json:"found"`
	// FoundError says why some may be missing from Found, or is "".
	FoundError string `json:"found_error,omitempty"`
	// Allowed are those in the account's options.
	Allowed []Network `json:"allowed"`
	// TailnetUnknown says that Network.Tailnet could not be filled in, for
	// example because the account is not connected.
	TailnetUnknown bool `json:"tailnet_unknown,omitempty"`
}

type Network struct {
	Network   string `json:"network"`
	Interface string `json:"interface,omitempty"` // of the VPN that leads there, if that is known
	Program   string `json:"program,omitempty"`   // for example "NetBird", if that is known
	// Tailnet are the first of the tailnet's devices and subnet routes with
	// addresses in this network: they always go to the tailnet. The names of
	// devices are not to be trusted.
	Tailnet []string `json:"tailnet,omitempty"`
	// Public: some of its addresses are on the internet.
	Public bool `json:"public,omitempty"`
	// DNS are the account's DNS servers in this network. They see the public
	// names that they are asked for, and this computer's address.
	DNS []string `json:"dns,omitempty"`
}

package protocol

// MethodAccountWhoIs asks tailscaled whose an address is. It asks nobody else
// and changes nothing.
const MethodAccountWhoIs = "account.whois" // WhoIsParams -> WhoIs

type WhoIsParams struct {
	ID string `json:"id"` // of the account
	// Addr is an IP address, or one with a port for a connection. A program on
	// this computer sees connections from the tailnet as 127.0.0.1 with a port.
	// tailscaled knows whose they are as long as they are open.
	Addr string `json:"addr"`
}

// WhoIs may have names and texts from the tailnet, which are not to be
// trusted. They have no control characters and are not long. Lists are
// shortened as in Device.
type WhoIs struct {
	Found bool `json:"found"`
	// The rest is only there if it was found.
	Node string   `json:"node,omitempty"` // stable node ID
	Name string   `json:"name,omitempty"`
	IPs  []string `json:"ips,omitempty"`
	User string   `json:"user,omitempty"` // the login name; a device with tags has none
	Tags []string `json:"tags,omitempty"`
	// Grants are the names of what the tailnet's rules let the device do here.
	Grants []string `json:"grants,omitempty"`
}

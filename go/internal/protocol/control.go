package protocol

const MethodAccountControl = "account.control" // ControlParams -> {}; restarts a running tailscaled

// ControlParams changes only the fields that are present. It is for how
// tailscaled reaches the control server and DNS; the result is in Options.
type ControlParams struct {
	ID string `json:"id"`
	// Proxy is "" for the system's, "none", or an address with socks5://,
	// socks5h://, http:// or https://, a port, and perhaps a name and a
	// password. A new address drops the old password.
	Proxy *string `json:"proxy,omitempty"`
	// Password is for the proxy. "" removes it. It is never sent back.
	Password *string `json:"password,omitempty"`
	// DNSServers are IP addresses with commas, or "" for the default ones.
	DNSServers   *string `json:"dns_servers,omitempty"`
	DNSRescueOff *bool   `json:"dns_rescue_off,omitempty"`
	// ProxyDoH: see Options; "" is tailscaled's own resolver.
	ProxyDoH *string `json:"proxy_doh,omitempty"`
	// DNSWithoutControlProxy: see Options.
	DNSWithoutControlProxy *bool `json:"dns_without_control_proxy,omitempty"`
	// NoSystemProxy: see Options.
	NoSystemProxy *bool `json:"no_system_proxy,omitempty"`
}

// ControlProblem says that tailscaled cannot reach the control server.
type ControlProblem struct {
	// Reason is tailscaled's error, or "" if it has none.
	Reason string `json:"reason,omitempty"`
	Since  int64  `json:"since"` // Unix seconds
	// NetworkWorks says that tailscaled goes on with the last network map.
	NetworkWorks bool `json:"network_works"`
}

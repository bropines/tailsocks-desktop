package protocol

// MethodAdminDeviceNetwork reads one device again, only when the user wants to
// see this. Headscale does not have it, so then it is an error.
const MethodAdminDeviceNetwork = "admin.device_network" // AdminOneParams, with a device -> AdminDeviceNetwork

// AdminDeviceNetwork is what the device itself has last told its server about
// its network, so it can be old. What is missing was not reported, and that
// never means "no".
type AdminDeviceNetwork struct {
	At int64 `json:"at"`
	// Reported is missing if the server sent nothing about the network. Blocks
	// can still be there.
	Reported bool `json:"reported,omitempty"`
	// Unread: something was there, but could not be understood. It is missing
	// here too.
	Unread bool `json:"unread,omitempty"`
	// Relay is a DERP region, and Milliseconds is how far it is. It is the
	// device's home region, or with Fastest only the fastest one of those that
	// it has measured, because no home region was reported.
	Relay        string `json:"relay,omitempty"`
	Milliseconds *int   `json:"milliseconds,omitempty"`
	Fastest      bool   `json:"fastest,omitempty"`
	UDP          *bool  `json:"udp,omitempty"`
	IPv6         *bool  `json:"ipv6,omitempty"`
	UPnP         *bool  `json:"upnp,omitempty"`
	PMP          *bool  `json:"pmp,omitempty"`
	PCP          *bool  `json:"pcp,omitempty"`
	// Varies: its NAT gives it another address for each destination, so direct
	// connections are harder.
	Varies *bool `json:"varies,omitempty"`
	// Endpoints are addresses with ports. EndpointsMore are the rest.
	Endpoints     []string `json:"endpoints,omitempty"`
	EndpointsMore int      `json:"endpoints_more,omitempty"`
	// Blocks: it lets no incoming connections in.
	Blocks *bool `json:"blocks,omitempty"`
}

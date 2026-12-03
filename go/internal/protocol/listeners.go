package protocol

// MethodAccountListeners finds the TCP ports of this computer that an account
// in proxy mode could pass on to its tailnet: tailscaled connects to
// 127.0.0.1, so also those of programs that only listen there. It only looks,
// opens no connection and takes at most some seconds. Ask for it only after a
// click: on macOS it starts two programs of the system.
const MethodAccountListeners = "account.listeners" // AccountParams -> Listeners

type Listeners struct {
	// Ports are sorted by their number. UDP is not looked for.
	Ports []ListenerPort `json:"ports"`
	// Incomplete: the system does not show the ports of other users, so some
	// may be missing.
	Incomplete bool `json:"incomplete,omitempty"`
	// More is how many are left out, because there are too many.
	More int `json:"more,omitempty"`
}

// ListenerPort.State. A client must show others as not known.
const (
	// The settings let the tailnet reach it. The tailnet's rules, blocked
	// incoming connections and Serve can still say something else.
	ListenerOpen   = "open"
	ListenerClosed = "closed"
	// tailscaled may not follow the settings, see Account.Reach.
	ListenerUnknown = "unknown"
)

type ListenerPort struct {
	Port uint16 `json:"port"`
	// Process is "" if it is not known, for example of another user.
	Process string `json:"process,omitempty"`
	State   string `json:"state"`
	// Own: the port belongs to TailSocks.
	Own bool `json:"own,omitempty"`
}

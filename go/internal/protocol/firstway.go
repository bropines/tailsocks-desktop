package protocol

// MethodByeDPIAvailable asks whether this package has ByeDPI. The first start
// needs it, when there is no account with a ByeDPI yet. It starts nothing.
const MethodByeDPIAvailable = "byedpi.available" // {} -> ByeDPIAvailable

type ByeDPIAvailable struct {
	Bundled bool `json:"bundled"`
}

// FirstWay is how a new account reaches its control server, from its very
// first start on. It has exactly one of ByeDPI, Proxy and Preset, and is
// recorded in one step with the account: if something is wrong, there is no
// account, and there is never one that could start without it. An older layer
// refuses the whole call.
type FirstWay struct {
	ByeDPI bool `json:"byedpi,omitempty"` // the program of this package
	// Proxy and Password are as in ControlParams. "none" is no proxy at all.
	Proxy    string `json:"proxy,omitempty"`
	Password string `json:"password,omitempty"`
	Preset   string `json:"preset,omitempty"` // the ID of a saved proxy
}

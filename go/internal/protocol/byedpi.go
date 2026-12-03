package protocol

// MethodAccountByeDPI restarts a running tailscaled, and ByeDPI with it.
const MethodAccountByeDPI = "account.byedpi" // ByeDPIParams -> {}

// ByeDPIParams changes only the fields that are present. The result is in
// Options, and what runs is in Account.ByeDPI.
type ByeDPIParams struct {
	ID string `json:"id"`
	// On needs the program of this package or the user's own. While ByeDPI is
	// on, the proxy for the control server is kept but not used. Each time it
	// is turned on, it gets another port.
	On *bool `json:"on,omitempty"`
	// Flags are as the user writes them, and "" is the built-in profile. See
	// ByeDPI.Ignored for the ones that are not used.
	Flags  *string `json:"flags,omitempty"`
	NoIPv6 *bool   `json:"no_ipv6,omitempty"`
	// Program is a full path, or "" for the one of this package. It runs with
	// the user's rights, so ask the user first.
	Program *string `json:"program,omitempty"`
}

// States of ByeDPI. Any other one must be taken for "not known".
const (
	ByeDPIStopped = "stopped" // off, or its account is not started
	ByeDPIRunning = "running"
	ByeDPIWaiting = "waiting" // it has ended and will be started again
	ByeDPIFailed  = "failed"  // not started again until the account is
	ByeDPIUnknown = "unknown" // whether it runs, and which process it is
)

// ByeDPI is the process of an account.
type ByeDPI struct {
	State string `json:"state"`
	// Problem is why it does not run or may not run. tailscaled never
	// connects around it meanwhile, except to private addresses.
	Problem string `json:"problem,omitempty"`
	// ProblemCode is one of Reason..., or "". Problem has the words for it.
	ProblemCode string `json:"problem_code,omitempty"`
	// Addr is where it listens, for example 127.0.0.1:20001, or will listen.
	// It has no password. "" if it is off.
	Addr string `json:"addr,omitempty"`
	// BuiltIn says that it runs with the built-in profile.
	BuiltIn bool `json:"built_in,omitempty"`
	// Ignored are the user's flags that are not in effect: the layer does not
	// accept them, or ByeDPI has refused them all.
	Ignored []string `json:"ignored,omitempty"`
	// Bundled says that the package has the program.
	Bundled bool `json:"bundled,omitempty"`
}

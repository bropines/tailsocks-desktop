package protocol

// Going direct while the selected exit node is gone (F055). Only while the
// kill switch is certainly off: an exit node that the user protected is never
// left by itself.
const (
	// ExitDirectParams -> {}. Node must be the selected exit node, and it must
	// be offline, missing or no longer offered. The layer records that it
	// waits for it, selects none, and selects it again once it is back.
	// Refused with ErrState and the reason while the kill switch is on or not
	// certainly off.
	MethodAccountExitDirect = "account.exit_direct"
	// AccountParams -> {}. Ends the waiting and selects that node again now,
	// whether it is back or not.
	MethodAccountExitReturn = "account.exit_return"
)

type ExitDirectParams struct {
	ID   string `json:"id"`
	Node string `json:"node"` // stable node ID of the selected exit node
}

// ExitDirect is there while the layer waits for an exit node to come back.
// Meanwhile none is selected, and programs connect directly.
type ExitDirect struct {
	Node string `json:"node"`           // the stable node ID it waits for
	Name string `json:"name,omitempty"` // its name when it went away
	Auto bool   `json:"auto,omitempty"` // Settings.ExitDirectAuto did it, not a click
	// Ending: the waiting ends, and the node is selected again as soon as
	// tailscaled answers. Problem says why that has not happened yet.
	Ending bool `json:"ending,omitempty"`
	// Problem is why the last step failed, or "".
	Problem string `json:"problem,omitempty"`
}

package protocol

// Reach.State: what the account's tailscaled does while the layer could not
// give it the settings for the tailnet (Settings: the open proxies, strict
// mode, the open ports and the protection of UDP). A client must take a state
// that it does not know for ReachMayBeOpen.
const (
	// The earlier settings are still in force, and they let the tailnet reach
	// something that the settings shown now close. Nothing here is certain
	// until this ends. To be sure at once, the user can stop the account.
	ReachMayBeOpen = "may_be_open"
	// The earlier settings are still in force, but they let the tailnet reach
	// nothing that the new ones close: what was to be opened is not open yet.
	ReachNotApplied = "not_applied"
	// tailscaled has no settings that it can use, so it lets the tailnet
	// reach nothing on this computer, also not other programs' services and
	// not a proxy that is to be open. It shows its own warning too.
	ReachAllClosed = "all_closed"
)

// Reach is in an account only while its Settings for the tailnet are not
// confirmed: the layer could not write them for tailscaled. It tries again by
// itself, and the field goes away once that works. Whether a tailscaled runs
// that this matters to is Process.
type Reach struct {
	State      string `json:"state"`
	Reason     string `json:"reason"` // why they could not be written, in words
	ReasonCode string `json:"reason_code,omitempty"`
}

// ReachStopped is in a stopped account that the layer has stopped by itself,
// because of Settings.StopIfOpen, until it is started.
type ReachStopped struct {
	Reason     string `json:"reason"` // as in Reach
	ReasonCode string `json:"reason_code,omitempty"`
	// NotSaved is why the stop is not recorded yet, or "". The layer goes on
	// trying. If it ends before that works, the next one starts the account
	// as before. Even then its proxies open only once everything is closed
	// that should be.
	NotSaved     string `json:"not_saved,omitempty"`
	NotSavedCode string `json:"not_saved_code,omitempty"`
}

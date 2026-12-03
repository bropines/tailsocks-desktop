package protocol

// LogoutResult says that this computer has logged out: the node's key is gone.
type LogoutResult struct {
	// Unconfirmed is the reason if the control server did not confirm it.
	// Then it may still list the device.
	Unconfirmed string `json:"unconfirmed,omitempty"`
}

package protocol

// How fast the traffic is, and what happened to the connection. Like the rest
// that changes all the time, both are only answers. The layer measures nothing
// by itself: each question about the speed reads the counters once.
const (
	MethodAccountSpeed   = "account.speed"   // AccountParams -> SpeedReading
	MethodAccountHistory = "account.history" // AccountParams -> History
)

// SpeedReading.Problem. A client must accept others.
const (
	SpeedNotConnected = "not_connected" // so there is nothing to measure
	SpeedUnavailable  = "unavailable"   // this tailscaled has no such counters
	SpeedChanged      = "changed"       // another tailscaled or state during the reading
	SpeedClock        = "clock"         // the computer slept, or its clock was changed during the reading
)

// SpeedReading is one reading of all counters of an account's tailscaled. A
// speed is the difference between two of them, and only if both have the same
// Clock and Run, and no counter became smaller. With a Problem nothing else is
// there.
//
// The counters are tailscaled's own: tailscaled_inbound_bytes_total and
// tailscaled_outbound_bytes_total. They count the encrypted packets of
// WireGuard between this device and all others, also exit nodes, with their
// handshakes and keepalives. They do not count the headers of UDP, IP and the
// relays, the messages that look for a way (disco and STUN), the control
// server, what never goes through the tailnet, such as what the proxies
// connect to directly, and what the kill switch refuses. A packet that is sent
// both directly and through a relay counts twice. Over UDP, Tx also counts
// what the system failed to send, and Rx any packet to tailscaled's port that
// is neither disco nor STUN, before WireGuard checks it.
type SpeedReading struct {
	Problem string `json:"problem,omitempty"`
	// Clock names the clock of At, which is another one in each layer. It
	// never goes back, but may stand still or go on while the computer sleeps.
	// Run names the process of tailscaled.
	Clock string `json:"clock,omitempty"`
	Run   string `json:"run,omitempty"`
	// At is the middle of the reading, in microseconds. Each counter was read
	// at most Within microseconds before or after it.
	At     int64 `json:"at,omitempty"`
	Within int64 `json:"within,omitempty"`
	// Unix is the same moment on the computer's clock, as a Unix time in
	// microseconds. If it does not go as fast as At, the computer slept or its
	// clock was changed.
	Unix int64 `json:"unix,omitempty"`
	// Sleeps changes when the layer notices that the computer slept for a
	// second or more, or that its clock was changed. Between two readings with
	// different ones the time is not certain. A sleep that all clocks of the
	// system count, or none of them, cannot be noticed.
	Sleeps int64 `json:"sleeps,omitempty"`
	// Bytes since this tailscaled was started.
	Rx SpeedBytes `json:"rx,omitzero"`
	Tx SpeedBytes `json:"tx,omitzero"`
}

// SpeedBytes is by the way that the packets took.
type SpeedBytes struct {
	Direct    int64 `json:"direct,omitempty"`
	Relay     int64 `json:"relay,omitempty"`
	PeerRelay int64 `json:"peer_relay,omitempty"`
	Other     int64 `json:"other,omitempty"` // a way that this layer does not know
}

// HistoryEvent.Kind. A client must accept others.
const (
	HistoryConnected    = "connected"
	HistoryBlocked      = "blocked"    // connected, but the kill switch blocks
	HistoryTrouble      = "trouble"    // connected, with a warning that concerns the connection
	HistoryNoNetwork    = "no_network" // the same, and tailscaled says that there is no network
	HistoryConnecting   = "connecting" // also while tailscaled starts
	HistoryNeedsYou     = "needs_you"  // a login or an approval
	HistoryDisconnected = "disconnected"
	HistoryStopped      = "stopped"
	HistoryFailed       = "failed" // Process is failed or waiting
	// Nobody watched. The computer may have slept, its clock may have been
	// changed, or the events of tailscaled were missing for a moment.
	HistoryUnknown = "unknown"
)

// These limit what is kept. Older events are gone.
const (
	HistoryEvents = 500
	HistoryHours  = 25
)

// History is only in the memory of the layer, so it begins anew with it, and
// also if the computer's clock goes back. Nobody knows what was before the
// first event.
type History struct {
	Now    int64          `json:"now"` // a Unix time in milliseconds, like HistoryEvent.At
	Events []HistoryEvent `json:"events"`
}

// HistoryEvent says what is so from its time until the next one.
type HistoryEvent struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"`
	// Seen says that it may have been so already before, when nobody watched.
	Seen bool `json:"seen,omitempty"`
	// ExitNode is the stable ID of the selected exit node, only while the
	// account was connected, also with problems. It does not say that the
	// exit node worked.
	ExitNode string `json:"exit_node,omitempty"`
}

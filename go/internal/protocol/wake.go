package protocol

// MethodAccountWake asks a node of the tailnet to send a Wake-on-LAN packet
// into its own LAN, through its peerAPI (/v0/wol, upstream's wakeonlan). It
// sends nothing else, and only when it is called. The answer says what the
// node said. The packet itself is only a request: whether the computer wakes
// is not known to either side.
const MethodAccountWake = "account.wake" // WakeParams -> WakeResult

type WakeParams struct {
	ID string `json:"id"` // of the account
	// Node is the stable ID of the node that sends the packet.
	Node string `json:"node"`
	// MAC is the address of the computer to wake: six bytes, as
	// 00:11:22:33:44:55, or with - or ., or as 0011.2233.4455.
	MAC string `json:"mac"`
}

// WakeResult.State is one of the Wake constants. SentTo are the names of the
// node's interfaces that sent the packet, Errors those that did not, and
// Detail is a word from the node or why there was no answer.
type WakeResult struct {
	State  string   `json:"state"`
	SentTo []string `json:"sent_to,omitempty"`
	Errors []string `json:"errors,omitempty"`
	Detail string   `json:"detail,omitempty"`
}

const (
	WakeSent        = "sent"        // at least one interface sent it
	WakeNotSent     = "not_sent"    // the node answered, and none did
	WakeRefused     = "refused"     // the node does not let this device (403): it needs the wake-on-LAN grant, or to be of the same user
	WakeUnsupported = "unsupported" // the node has no such service
	WakeUnknown     = "unknown"     // no answer, or one that is not understood
)

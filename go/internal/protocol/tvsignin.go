package protocol

// Signing in on a TV: it shows a code, and this computer sends it a login key,
// see docs/TV-SIGNIN.md. The code and the key are secrets. They only come in,
// and are in no answer, error or log. Nothing of this is in a snapshot.
const (
	// MethodTVRead says what a code means, and connects to nothing.
	MethodTVRead = "tv.read" // TVCode -> TVTarget
	// MethodTVLookup asks TailcatSite which servers the relay of a code has.
	// Only call it after a click that names the site. The layer remembers one
	// relay.
	MethodTVLookup = "tv.lookup" // TVCode -> TVTarget
	// MethodTVAsk says what sending would do. It connects to nothing but the
	// local TUN service. Show all of it and what the key allows, and only call
	// MethodTVSend after a yes to exactly this.
	MethodTVAsk = "tv.ask" // TVAskParams -> TVPlan
	// MethodTVSend sends once and never tries again. It answers at once. It
	// fails if the plan is not true any more, or if a send has not ended.
	MethodTVSend = "tv.send" // TVSendParams -> TVStatus
	// MethodTVWait answers when there is something newer than Seen, or after
	// some seconds. The layer only knows the last send. If it does not know
	// this one, nobody knows here what became of the key: CodeNotFound.
	MethodTVWait = "tv.wait" // TVWaitParams -> TVStatus
	// MethodTVStop ends the send, or the wait for the decision. A key that the
	// TV already has can only be rejected there.
	MethodTVStop = "tv.stop" // TVStopParams -> {}
)

// Why TVTarget has nothing but Error.
const (
	TVNotCode   = "not_a_setup_code"
	TVNewer     = "unsupported_version"
	TVMalformed = "malformed"
)

// What TVStatus.State can be. Outcome says what it means for the key. A client
// shows one that it does not know by its Outcome.
const (
	TVSending  = "sending"
	TVAwaiting = "awaiting" // the TV has it, and a person there decides

	TVConfirmed    = "confirmed"
	TVRejected     = "rejected"
	TVExpired      = "expired"
	TVCancelled    = "cancelled" // the TV ended it before anybody decided
	TVLost         = "lost"
	TVTaken        = "taken"       // the TV already has another key
	TVUnsupported  = "unsupported" // the TV cannot use it
	TVClosed       = "closed"      // the TV does not listen for this code any more
	TVUnreachable  = "unreachable"
	TVWrongNetwork = "wrong_network"
	TVRelayDown    = "relay_unavailable"
	TVNoAnswer     = "no_answer"
	TVBadCode      = "invalid_payload"
	TVStopped      = "stopped" // before anything went out
)

// What TVStatus.Outcome can be. Take everything else that is not empty for
// TVUnknown. Only an answer of the TV itself makes the first two.
const (
	TVAccepted = "accepted"
	TVRefused  = "refused"
	TVNotSent  = "not_sent" // nothing with the key has left this computer
	TVUnknown  = "unknown"
)

// What TVStatus.Path can be.
const (
	TVPathLAN   = "lan"
	TVPathRelay = "relay"
)

type TVCode struct {
	Code string `json:"code"`
}

// TVTarget is what a code says, without its secret.
type TVTarget struct {
	Error string `json:"error,omitempty"`
	// ID is the name that the TV shows too.
	ID string `json:"id,omitempty"`
	// Addresses are in its local network. There may be none if it has a relay.
	Addresses []string `json:"addresses,omitempty"`
	// Relay is a number in the list of TailcatSite, or 0 for none. Relays are
	// its servers, if they have been looked up.
	Relay  int      `json:"relay,omitempty"`
	Relays []string `json:"relays,omitempty"`
}

type TVAskParams struct {
	Code string `json:"code"`
	// Server is the control server that the key belongs to. Empty keeps the
	// TV's own one. This computer never connects to it.
	Server string `json:"server,omitempty"`
	// LANOnly never uses the relay.
	LANOnly bool `json:"lan_only,omitempty"`
}

// TVPlan is what one send does.
type TVPlan struct {
	// Token stands for all of this and for TVAskParams.
	Token string `json:"token"`
	ID    string `json:"id"`
	// Addresses are tried first, directly and without any proxy.
	Addresses []string `json:"addresses,omitempty"`
	// Relays are used if the TV has not answered there. The relay learns the
	// address of this computer, and so does whoever made the code.
	Relays []string `json:"relays,omitempty"`
	// Insecure: TLS does not check who the relay is.
	Insecure bool `json:"insecure,omitempty"`
	// Proxy is the system's, without its name and password. Only the relay may
	// be reached through it.
	Proxy  string `json:"proxy,omitempty"`
	Server string `json:"server,omitempty"`
	// Name is what the TV calls this computer.
	Name string `json:"name,omitempty"`
	// Protected are the names of the accounts whose kill switch is on, or of
	// which that is not known. Nothing of this goes through them.
	Protected []string `json:"protected,omitempty"`
}

type TVSendParams struct {
	TVAskParams
	Token string `json:"token"`
	Key   string `json:"key"`
}

type TVStatus struct {
	Send string `json:"send"` // for MethodTVWait and MethodTVStop
	// Revision is for TVWaitParams.Seen.
	Revision int    `json:"revision"`
	State    string `json:"state"`
	// Outcome is empty until the end.
	Outcome string `json:"outcome,omitempty"`
	// Path is the way that is tried now, or the last one.
	Path    string `json:"path,omitempty"`
	Address string `json:"address,omitempty"` // in the local network
	// Digits must be the same as on the TV, where the user decides. They are
	// missing until the TV has the key.
	Digits string `json:"digits,omitempty"`
	// Changed: the layer has ended it because a kill switch is not as it was
	// for the question.
	Changed bool `json:"changed,omitempty"`
	// Problem is why the relay could not be used, if that is known.
	Problem string `json:"problem,omitempty"`
}

type TVWaitParams struct {
	Send string `json:"send"`
	Seen int    `json:"seen"`
}

type TVStopParams struct {
	Send string `json:"send"`
}

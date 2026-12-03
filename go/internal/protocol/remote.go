package protocol

// Remote management of other devices that run TailSocks for Android, through
// the account's own tailnet. How this computer can be managed itself is in
// managed.go.
// A device is only asked because of one of these calls, and nothing is asked
// twice.
//
// A device is always named by its stable node ID. The token of a pairing is in
// no answer, and the code for a pairing is only in RemotePairParams.
const (
	MethodRemoteList  = "remote.list"  // AccountParams -> RemoteList; asks no device
	MethodRemoteProbe = "remote.probe" // DeviceParams -> RemoteProbe; needs no pairing
	MethodRemotePair  = "remote.pair"  // RemotePairParams -> RemotePair

	// DeviceParams -> RemoteForget. It asks the device to end the pairing, and
	// deletes the token here whatever the device answers.
	MethodRemoteForget = "remote.forget"
)

// RemoteDevice.Class.
const (
	RemoteOwner = "owner"
	RemoteGuest = "guest"
)

// RemoteDevice is a pairing that is stored here.
type RemoteDevice struct {
	Node string `json:"node"` // stable node ID
	// Name is what the device called itself when it was paired.
	Name  string `json:"name,omitempty"`
	Class string `json:"class"`
	Kind  string `json:"kind,omitempty"`  // "tv", "phone" or "tablet", or not known
	Since int64  `json:"since,omitempty"` // Unix time
	// Until is when a guest's pairing ends by this computer's clock, or 0. The
	// device's own clock decides.
	Until int64 `json:"until,omitempty"`
}

// RemoteList has Problem if some pairings could not be read. Their files are
// still there.
type RemoteList struct {
	Devices []RemoteDevice `json:"devices"`
	Problem string         `json:"problem,omitempty"`
}

// RemoteProbe is what a device says to everybody, or Refused.
type RemoteProbe struct {
	Name    string         `json:"name,omitempty"`
	Kind    string         `json:"kind,omitempty"`
	Pairing bool           `json:"pairing,omitempty"` // it shows a code now
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

type RemotePairParams struct {
	ID   string `json:"id"` // of the account
	Node string `json:"node"`
	Code string `json:"code"` // six digits from the device's screen
}

// RemotePair has Device or Refused.
type RemotePair struct {
	Device  *RemoteDevice  `json:"device,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
	// AttemptsLeft comes with RemoteWrong and RemoteLocked.
	AttemptsLeft *int `json:"attempts_left,omitempty"`
}

// RemoteForget has Unconfirmed if the device did not confirm the end of the
// pairing. Then it may still list this computer.
type RemoteForget struct {
	Unconfirmed *RemoteRefusal `json:"unconfirmed,omitempty"`
}

// RemoteRefusal.Code. A client must accept others.
const (
	// Nothing was sent to the device.
	RemoteNotConnected = "not_connected" // the account is not connected, or something could not be checked
	RemoteNoPeer       = "no_peer"       // this tailnet has no such device
	RemoteMoved        = "moved"         // its address is not certainly its own
	RemoteNotPaired    = "not_paired"
	RemoteNotSupported = "not_supported" // the TailSocks there cannot do this
	RemoteClosed       = "closed"        // it was reached, but nothing listens there
	RemoteUnreachable  = "unreachable"   // Message says why, unless Unknown

	RemoteNotTailSocks = "not_tailsocks" // something else answers, or it says that it is another device
	RemoteGarbled      = "garbled"       // the answer makes no sense

	// The device said these. After the first two the token was deleted here.
	RemoteUnauthorized = "unauthorized"
	RemoteExpired      = "expired" // also: the pairing was a guest's and is over by our clock
	RemoteForbidden    = "forbidden"
	RemoteNeedsFull    = "needs_full"
	RemoteFilesClosed  = "files_closed"
	RemoteNotFound     = "not_found"
	RemoteRefused      = "refused" // Message has the words of the app there
	RemoteTooEarly     = "too_early"
	RemoteGuardPending = "guard_pending"
	RemoteSlowDown     = "slow_down"
	RemoteUnavailable  = "unavailable" // the app there was not asked, so nothing has changed
	RemotePending      = "pending"     // it was asked and has not answered
	RemoteFailed       = "failed"

	// Only for a pairing.
	RemoteNoCode     = "no_code" // the device shows no code
	RemoteWrong      = "wrong"
	RemoteLocked     = "locked"
	RemoteUsed       = "used"
	RemoteNotAllowed = "not_allowed"
	RemoteFull       = "full"
	RemoteNotStored  = "not_stored" // the token could not be saved here, Message says why
)

// RemoteRefusal may have text from the device. It has no control characters
// and is not long.
type RemoteRefusal struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	// After is in how many seconds it may be tried again, with RemoteTooEarly.
	After int64 `json:"after,omitempty"`
	// Unknown means that the device may have done what it was asked to do.
	// Read what is so now. Only the user may ask for it again.
	Unknown bool `json:"unknown,omitempty"`
}

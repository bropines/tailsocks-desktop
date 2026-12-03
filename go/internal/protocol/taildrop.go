package protocol

const (
	// TaildropSendParams -> TaildropSendResult. It only puts the files into
	// the queue; what happens to them comes as events.
	MethodTaildropSend   = "taildrop.send"
	MethodTaildropCancel = "taildrop.cancel" // TaildropSendID -> {}
	MethodTaildropRetry  = "taildrop.retry"  // TaildropSendID -> {}; only a failed or canceled one
	MethodTaildropFolder = "taildrop.folder" // TaildropFolderParams -> {}; in any state of the account
	// AccountParams -> {}. Tries at once to save the files that wait.
	MethodTaildropSave = "taildrop.save"
	// AccountParams -> TaildropHistory, in any state of the account.
	MethodTaildropHistory = "taildrop.history"
)

// TaildropSendParams sends files of this computer, all of them or none.
// Folders cannot be sent.
type TaildropSendParams struct {
	ID    string   `json:"id"`
	Node  string   `json:"node"`  // stable node ID
	Files []string `json:"files"` // full paths
}

// TaildropSendResult has one ID for each file, in the same order.
type TaildropSendResult struct {
	Sends []string `json:"sends"`
}

type TaildropSendID struct {
	ID   string `json:"id"`
	Send string `json:"send"`
}

type TaildropFolderParams struct {
	ID string `json:"id"`
	// Folder is the full path of a folder that exists, or "" for the
	// account's own one in the downloads.
	Folder string `json:"folder"`
}

// Taildrop is what an account receives and sends, in any state of the account.
type Taildrop struct {
	// Folder is where received files go. The account's own one is made with
	// the first file. Another one must exist: if it is missing, its drive may
	// be missing, and the files wait.
	Folder    string `json:"folder"`
	OwnFolder bool   `json:"own_folder"`
	// Problem says why received files wait, or is "". They are safe.
	Problem  string         `json:"problem,omitempty"`
	Waiting  int            `json:"waiting,omitempty"`
	Incoming []IncomingFile `json:"incoming,omitempty"`
	Received []ReceivedFile `json:"received,omitempty"` // the newest first
	Sends    []Send         `json:"sends,omitempty"`    // the oldest first

	ProblemCode string `json:"problem_code,omitempty"` // for Problem, see Reason...
}

// IncomingFile is on its way to this computer.
type IncomingFile struct {
	Name     string `json:"name"`
	From     string `json:"from,omitempty"` // the device's name, if it is known
	Size     int64  `json:"size"`           // -1 if it is not known; after a break only the rest
	Received int64  `json:"received"`
	Speed    int64  `json:"speed"`             // bytes per second
	Stalled  bool   `json:"stalled,omitempty"` // nothing arrives
}

// ReceivedFile was received, or with Error it was not.
type ReceivedFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`           // as it was sent
	Path string `json:"path,omitempty"` // where it was saved; the user may have moved it
	From string `json:"from,omitempty"`
	Size int64  `json:"size"`
	At   int64  `json:"at"` // seconds since 1970
	// Note says why the file is not marked as one from another computer.
	Note   string `json:"note,omitempty"`
	Error  string `json:"error,omitempty"`
	Reason string `json:"reason,omitempty"` // for Error, see Reason...
}

// States of a file that is sent.
const (
	SendQueued   = "queued"
	SendSending  = "sending"
	SendDone     = "done"
	SendFailed   = "failed"   // see Error
	SendCanceled = "canceled" // by the user, or see Error
)

// Why a send has failed, for a text in the user's language, together with those
// in reasons.go. Others may come.
const (
	// The device kept an earlier transfer of this name open until the end.
	SendReasonBusy = "busy"
	// The same, and it may already have that whole file.
	SendReasonMaybeThere = "maybe_there"
)

// Send is a file that is or was sent.
type Send struct {
	ID       string `json:"id"`
	Node     string `json:"node"`
	NodeName string `json:"node_name"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Sent     int64  `json:"sent"`
	Speed    int64  `json:"speed"` // bytes per second
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
	// Busy: while it is "sending", the device is still busy with an earlier
	// transfer of this name, and tailsocksd tries it again by itself.
	Busy   bool   `json:"busy,omitempty"`
	Reason string `json:"reason,omitempty"` // one of SendReason... or Reason..., or ""
	// At is when it ended, seconds since 1970, or when tailsocksd found out
	// after a crash. 0 while it goes on, and for entries that an older
	// tailsocksd saved: they have no date.
	At int64 `json:"at,omitempty"`
	// Unsure: it is failed or canceled, but the device may have the whole
	// file. It has not said so.
	Unsure bool `json:"unsure,omitempty"`
}

// TaildropEntry.Direction. Others may come.
const (
	TaildropSent     = "sent"
	TaildropReceived = "received"
)

// TaildropUnknown is the state of an entry if nobody knows how it ended, for
// example because of Send.Unsure.
const TaildropUnknown = "unknown"

// TaildropHistory has all that is over, the newest first, also what failed.
// The lists of Taildrop only have the newest part of it.
type TaildropHistory struct {
	Entries []TaildropEntry `json:"entries"`
	Limit   int             `json:"limit"` // older ones are forgotten
	// Problem says why it cannot be read. Then there are no entries, and the
	// file stays as it is.
	Problem string `json:"problem,omitempty"`
}

// TaildropEntry has no path of a file on this computer. Its texts can come
// from other devices, and are not long.
type TaildropEntry struct {
	// ID is that of the Send or the ReceivedFile, also once that is gone. An
	// attempt that was tried again has one of its own.
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Device    string `json:"device,omitempty"` // if it is known
	Size      int64  `json:"size"`             // what was announced; -1 if it is not known
	At        int64  `json:"at,omitempty"`     // as in Send
	// State is SendDone, SendFailed, SendCanceled or TaildropUnknown.
	State  string `json:"state"`
	Error  string `json:"error,omitempty"`
	Reason string `json:"reason,omitempty"` // as in Send
}

// Whether files can be sent to a device: Node.Taildrop. Empty is not known.
const (
	TaildropAvailable  = "available"
	TaildropOffline    = "offline"
	TaildropOtherUser  = "other_user"  // and the tailnet's rules do not allow it
	TaildropNotAllowed = "not_allowed" // Taildrop is off in this tailnet
	TaildropMissing    = "missing"     // the device has no Taildrop
	TaildropNotReady   = "not_ready"   // the account is not connected
)

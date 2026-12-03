package protocol

// What a paired device says about itself. Nothing of it is stored or in the
// snapshot. All texts are from the device: they have no control characters and
// are not long, but nothing in them is to be trusted.
const (
	MethodRemoteStatus = "remote.status" // DeviceParams -> RemoteState
	// RemoteTextParams -> RemoteText. The device only gives these to an owner,
	// with full control and network access to files on.
	MethodRemoteText = "remote.text"
)

// RemoteState has Status or Refused.
type RemoteState struct {
	Status  *RemoteStatus  `json:"status,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

// RemoteStatus.Ops, with the device's names. A client must accept others.
const (
	RemoteOpExitNode     = "exit_node.set"
	RemoteOpSetting      = "settings.set"
	RemoteOpAction       = "action"
	RemoteOpIdentify     = "identify"
	RemoteOpPermission   = "permission.request"
	RemoteOpElevate      = "elevate.request"
	RemoteOpFiles        = "files"
	RemoteOpDeleteFile   = "files.delete"
	RemoteOpFolders      = "folders"
	RemoteOpSharesRemove = "shares.remove"
	RemoteOpSharesAdd    = "shares.add"
	RemoteOpStorageList  = "storage.list"
	RemoteOpStorageSend  = "storage.send"
	RemoteOpReport       = "diag.report"
	RemoteOpLog          = "diag.log"
)

// RemoteOp is something that the TailSocks on the device can do. Denied is the
// RemoteRefusal.Code of why this computer may not do it now, or "".
type RemoteOp struct {
	Op     string `json:"op"`
	Denied string `json:"denied,omitempty"`
}

type RemoteStatus struct {
	State      string `json:"state"`                 // of its tailscaled, such as "Running"
	Version    string `json:"version,omitempty"`     // of its tailscaled
	AppVersion string `json:"app_version,omitempty"` // of its TailSocks
	// ExitNode is the one in use, or missing.
	ExitNode *RemoteExitNode `json:"exit_node,omitempty"`
	Health   []string        `json:"health,omitempty"`
	// Class is what this computer may act as now. A guest that was given all
	// rights for a while is an owner for RightsLeft seconds.
	Class         string `json:"class"`
	RightsLeft    int64  `json:"rights_left,omitempty"`
	RightsFull    bool   `json:"rights_full,omitempty"`
	RightsNoFiles bool   `json:"rights_no_files,omitempty"`
	Left          int64  `json:"left"`            // seconds of the pairing, -1 until it is removed
	Level         string `json:"level,omitempty"` // "basic", "full", or not known
	Files         string `json:"files,omitempty"` // "open", "closed", or not known
	// Ops has only what the device can do. Do not show anything else.
	Ops []RemoteOp `json:"ops"`
	// Caps names what this build can do, filtered to known capabilities.
	Caps      []string         `json:"caps,omitempty"`
	Model     string           `json:"model,omitempty"`
	Android   string           `json:"android,omitempty"`    // its version
	Mode      string           `json:"mode,omitempty"`       // "proxy", "tun", "root", or not known
	KeyExpiry int64            `json:"key_expiry,omitempty"` // Unix time, or 0 for never or not known
	Advertise *RemoteAdvertise `json:"advertise,omitempty"`  // missing is not known
	// Guard is a change by this computer that is not confirmed yet.
	Guard       *RemoteGuard       `json:"guard,omitempty"`
	Permissions []RemotePermission `json:"permissions,omitempty"`
	Asked       *RemoteAsked       `json:"asked,omitempty"`
	Receive     *RemoteReceive     `json:"receive,omitempty"`
	Saved       []RemoteSavedFile  `json:"saved,omitempty"`
	Folders     []RemoteFolder     `json:"folders,omitempty"`
	FolderCount int                `json:"folder_count,omitempty"`
	Fetch       *RemoteFetch       `json:"fetch,omitempty"`
}

// RemoteReceive is where received Taildrop files go on the device.
type RemoteReceive struct {
	State   string `json:"state"` // "ready", "needs_access", "unavailable", "inbox", "unknown"
	Folder  string `json:"folder,omitempty"`
	Reset   bool   `json:"reset,omitempty"`
	Free    int64  `json:"free"` // -1 when unknown
	Waiting int    `json:"waiting,omitempty"`
}

// RemoteSavedFile is a received file that moved into the device's receive folder.
type RemoteSavedFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time,omitempty"`
	Folder string `json:"folder,omitempty"`
}

// RemoteFolder is a folder the device shares with the tailnet (Taildrive).
type RemoteFolder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// RemoteFetch is a file the device is sending to this computer via Taildrop.
type RemoteFetch struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	State string `json:"state"` // "sending", "sent", "failed", "unknown"
	Error string `json:"error,omitempty"`
	Age   int64  `json:"age,omitempty"`
}

// RemotePermission is one permission of Android's app as the device reports it.
type RemotePermission struct {
	ID    string `json:"id"`
	State string `json:"state"` // "granted", "missing", "unknown", "na"
	Ask   bool   `json:"ask,omitempty"`
}

// RemoteAsked is a permission request that still waits at the device.
type RemoteAsked struct {
	ID     string `json:"id"`
	Result string `json:"result"` // "notified" or "waiting"
	Age    int64  `json:"age,omitempty"`
}

type RemoteExitNode struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Place  string `json:"place,omitempty"`
	Online bool   `json:"online,omitempty"`
}

// RemoteAdvertise is what the device offers to the tailnet. Nobody can use
// what the tailnet has not approved.
type RemoteAdvertise struct {
	ExitNode bool          `json:"exit_node,omitempty"`
	Approved bool          `json:"approved,omitempty"` // the exit node
	Routes   []RemoteRoute `json:"routes,omitempty"`
}

type RemoteRoute struct {
	Network  string `json:"network"`
	Approved bool   `json:"approved,omitempty"`
}

type RemoteTextParams struct {
	ID   string `json:"id"` // of the account
	Node string `json:"node"`
	Log  bool   `json:"log,omitempty"` // and else the report
}

// RemoteText has Lines or Refused. The device hides what it knows to be
// secret. It may not know all of it.
type RemoteText struct {
	Lines []string `json:"lines,omitempty"`
	// Hidden is in how many places of its log it did.
	Hidden  int            `json:"hidden,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

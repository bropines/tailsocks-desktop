package protocol

// Changing a paired device. Each change is sent at most once, after the layer
// has read again what the device allows, and only after a click.
const (
	MethodRemoteChoices = "remote.choices" // DeviceParams -> RemoteChoices
	MethodRemoteChange  = "remote.change"  // RemoteChangeParams -> RemoteChanged
	// RemoteConfirmParams -> RemoteConfirmed. It first reads the status through
	// a new connection: only a device that can still be reached, and that
	// still waits for this change, gets the confirmation.
	MethodRemoteConfirm = "remote.confirm"
)

// RemoteRefusal.Code, only for changes.
const (
	// It is not as the user was told any more, so nothing was sent.
	RemoteStale = "stale"
	// No such change is waiting. It was confirmed or taken back already.
	RemoteNoGuard   = "no_guard"
	RemoteBadValue  = "bad_value"  // this can't be the value of this setting, so nothing was sent
	RemoteLocalOnly = "local_only" // only a person at the device can change it, so nothing was sent
)

// RemoteChoices has Refused or the rest.
type RemoteChoices struct {
	// Current is the exit node in use, or missing. It may be gone from the
	// tailnet, and then it is not in ExitNodes.
	Current   *RemoteExitNode `json:"current,omitempty"`
	ExitNodes []RemoteChoice  `json:"exit_nodes,omitempty"`
	Settings  []RemoteSetting `json:"settings,omitempty"`
	// Guarded means that the device takes back another exit node unless it is
	// confirmed. Older ones can't, so then nobody may be able to reach it.
	Guarded bool           `json:"guarded,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

// RemoteChoice is an exit node that the device can use.
type RemoteChoice struct {
	RemoteExitNode
	Suggested bool `json:"suggested,omitempty"` // by the device's own tailscaled
}

// RemoteSetting.Lock says why it can't be changed now. A client must accept
// others.
const (
	RemoteLockUnknown     = "unknown" // the app there could not read it, so there is no Value
	RemoteLockOwnerOnly   = "owner_only"
	RemoteLockReadOnly    = "read_only"
	RemoteLockFilesClosed = "files_closed"
	RemoteLockNeedsFull   = "needs_full"
	RemoteLockOffAtDevice = "off_at_device" // it is on, and only turned off there
	RemoteLockOnAtDevice  = "on_at_device"  // it is off, and only turned on there
)

// RemoteSetting is one of the settings that this version knows.
type RemoteSetting struct {
	Key   string `json:"key"`
	Kind  string `json:"kind"` // "bool": "true" or "false"; "cidrs": networks with commas
	Value string `json:"value,omitempty"`
	Lock  string `json:"lock,omitempty"`
	// OneWay means that nobody can change it back from here, at least not at
	// the device's level now.
	OneWay bool `json:"one_way,omitempty"`
	// ClearOnly means that the list can only be made empty.
	ClearOnly bool `json:"clear_only,omitempty"`
	// Guarded means that the device takes the change back unless it is confirmed.
	Guarded bool `json:"guarded,omitempty"`
}

// RemoteChangeParams.What.
const (
	RemoteSetExitNode     = "exit_node"              // to Value, a stable node ID, or "" for none
	RemoteSetSetting      = "setting"                // Key to Value
	RemoteReconnect       = "reconnect"              // restarts the connection of TailSocks there
	RemoteReconnectRelays = "reconnect_relays"       // redials the relay servers without restarting
	RemoteIdentify        = "identify"               // the device shows this computer's name
	RemoteAskPermission   = "permission"             // asks the device to show Key's permission page
	RemoteAskFullRights   = "elevate"                // as a guest, asks for full rights for Value seconds
	RemoteDeleteFile      = "file_delete"            // deletes waiting Taildrop file Key on the device
	RemoteSaveReceived    = "save_received"          // moves waiting files into the device's receive folder
	RemoteResetReceive    = "receive_folder_default" // resets a broken receive folder to default
	RemoteFetchFile       = "storage_send"           // asks the device to send storage file Key via Taildrop
	RemoteAddShare        = "share_add"              // shares device folder Value under name Key
	RemoteRemoveShare     = "share_remove"           // removes device Taildrive share Key
)

// RemoteChangeParams is a change as the user was asked about it. Was and
// Guarded are only for an exit node or a setting.
type RemoteChangeParams struct {
	ID      string `json:"id"` // of the account
	Node    string `json:"node"`
	What    string `json:"what"`
	Key     string `json:"key,omitempty"`
	Value   string `json:"value,omitempty"`
	Was     string `json:"was,omitempty"`     // the old value
	Guarded bool   `json:"guarded,omitempty"` // the device takes it back unless it is confirmed
}

// RemoteGuard is a change that the device takes back by itself in Left
// seconds unless it is confirmed. It can be confirmed after After seconds.
type RemoteGuard struct {
	ID    string `json:"id"`
	Key   string `json:"key"` // of a setting, or RemoteSetExitNode
	Left  int64  `json:"left"`
	After int64  `json:"after,omitempty"`
}

// RemoteChanged may have Guard and Refused: the device may still make the
// change, and takes it back like any other.
type RemoteChanged struct {
	Guard *RemoteGuard `json:"guard,omitempty"`
	// Unguarded means that a Guard should be there, but the device did not
	// send one. So it won't take the change back.
	Unguarded bool `json:"unguarded,omitempty"`
	// Shown is how RemoteIdentify, RemoteAskPermission or RemoteAskFullRights ended:
	// "shown", "notified", or "waiting" if nobody there sees it.
	Shown string `json:"shown,omitempty"`
	// Fetch is the transfer started by RemoteFetchFile.
	Fetch   *RemoteFetch   `json:"fetch,omitempty"`
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

type RemoteConfirmParams struct {
	ID    string `json:"id"` // of the account
	Node  string `json:"node"`
	Guard string `json:"guard"` // RemoteGuard.ID
}

// RemoteConfirmed means that the device keeps the change, unless Refused.
type RemoteConfirmed struct {
	Refused *RemoteRefusal `json:"refused,omitempty"`
}

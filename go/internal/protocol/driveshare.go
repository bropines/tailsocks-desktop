package protocol

// Taildrive: the folders of this computer that a proxy account shares with
// its network. tailscaled keeps their list. The layer serves the files, with
// the user's rights, only while it and the account run, and only what the
// user has agreed to: sharing must be on, and the folder, the device, its user
// and its control server must be the same as in the question. A folder that
// another program adds waits for that. tailscaled only knows the names, and
// the same empty folder for all of them.
//
// The data folder of TailSocks is never served, also not through a link.
//
// Network rules decide who may read or change files; a local read-only
// choice can additionally refuse changes to each folder.
const (
	// MethodDriveShares asks tailscaled. It only looks.
	MethodDriveShares = "drive.shares" // AccountParams -> DriveShares
	// MethodDriveSharePlan says what a change would open, and does nothing.
	MethodDriveSharePlan = "drive.share_plan" // DriveShareChange -> DriveSharePlan
	// MethodDriveShareApply does exactly what the user has seen in a plan. If
	// that is not so any more, it is CodeDriveChanged: plan again and ask
	// again. When it answers, what it closes is closed, also for a device that
	// was just reading.
	MethodDriveShareApply = "drive.share_apply" // DriveShareApplyParams -> {}
)

// More error codes. After each of them nothing was changed.
const (
	CodeDriveChanged = "drive_changed" // not as in the plan any more
	CodeDriveName    = "drive_name"    // the name cannot be used, or it is in use
	CodeDriveFolder  = "drive_folder"  // the folder cannot be used, see the message
	CodeDriveBlocked = "drive_blocked" // see DriveShares.Problem
)

// CodeDriveRunning is after "off" and "remove": the access has ended, but a
// change that another device had started may still be running, because the
// computer has not answered yet. See the message for what else was done, and
// DriveShareRunning.
const CodeDriveRunning = "drive_running"

// DriveShares.Problem, besides DriveNotConnected. A client shows another one
// with its Reason.
const (
	DriveShareNotAllowed = "share_not_allowed" // this device has no "drive:share"
	// DriveShareRoot: TailSocks runs as root. It would serve the files that
	// only root may read.
	DriveShareRoot = "share_root"
	// DriveShareCore: it is not known whether the tailscaled that runs is the
	// one of this TailSocks. Another one could try sudo and su.
	DriveShareCore   = "share_core"
	DriveShareFailed = "share_failed" // see Reason; it is tried again
	// DriveShareConsent: what the user wants cannot be read. It is not known,
	// also while the account does not run, and nothing is shared. Only "off"
	// helps. It also forgets what the user has agreed to and which folders are
	// in the list, so ask first. The file stays with another name.
	DriveShareConsent = "share_consent"
	// DriveShareRunning: see CodeDriveRunning. Nothing is shared until it ends.
	DriveShareRunning = "share_running"
	// DriveShareUnsaved: something was closed, but this could not be saved. So
	// it can be shared again when TailSocks starts the next time, see Reason.
	// Nothing else is wrong, and other changes are possible.
	DriveShareUnsaved = "share_unsaved"
)

// Sharing is in the snapshot. It is what the layer does now.
type Sharing struct {
	// On is what the user wants.
	On bool `json:"on,omitempty"`
	// Served is how many folders are served now.
	Served int `json:"served,omitempty"`
	// Problem is why nothing is served although it is on, or what else is
	// wrong, or "". While the account does not run, it can only be one of the
	// last three.
	Problem string `json:"problem,omitempty"`
	Reason  string `json:"reason,omitempty"` // the same in words
}

type DriveShares struct {
	On bool `json:"on"`
	// Known: Shares is what tailscaled has. Otherwise nothing is known about
	// it, and Problem says why.
	Known  bool         `json:"known"`
	Shares []DriveShare `json:"shares"`
	// Problem is why nothing can be shared now, or "".
	Problem string `json:"problem,omitempty"`
	Reason  string `json:"reason,omitempty"` // the same in words
	// ShieldsUp: the account refuses incoming connections, so nobody reaches
	// what is served.
	ShieldsUp bool `json:"shields_up,omitempty"`
}

// States of a DriveShare. A client shows another one as not known.
const (
	DriveShareServed = "served" // now
	DriveShareOff    = "off"    // sharing is off, or not possible, see Problem
	// DriveShareNew: another program has added it or changed its folder. It
	// is not served until DriveShareOn.
	DriveShareNew = "new"
	// The folder is not there, or the user may not read it. If it comes back,
	// it is served again.
	DriveShareGone   = "gone"
	DriveShareDenied = "denied" // see Reason
	DriveShareOurs   = "ours"   // the data folder of TailSocks, or in it; never served
	// DriveShareSilent: the folder does not answer, as with a lost network
	// drive. If it is agreed to, it is served as soon as it does.
	DriveShareSilent = "silent"
)

type DriveShare struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// Real is where the folder is, if it is reached through a link.
	Real   string `json:"real,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// ReadOnly: this user cannot change the folder itself, whatever the rules
	// of the network say. This does not say it about what is in it.
	ReadOnly bool `json:"read_only,omitempty"`
	// ShareReadOnly is the user-selected restriction; nil on older layers.
	ShareReadOnly *bool `json:"share_read_only,omitempty"`
	// Data: the data folder of TailSocks is in it, and is left out. Home: the
	// user's home folder is it or is in it. System: so is, or around it, a
	// folder of the system. Warn about each of them.
	Data   bool `json:"data,omitempty"`
	Home   bool `json:"home,omitempty"`
	System bool `json:"system,omitempty"`
	// Access is missing if nobody asked for it.
	Access *DriveAccess `json:"access,omitempty"`
}

// DriveAccess is what the rules of the network, as tailscaled knows them now,
// let the devices that it knows do with a share. The rules can change at any
// time, and more devices can come.
type DriveAccess struct {
	// Problem says why it is not known. Then there is nothing else.
	Problem string `json:"problem,omitempty"`
	Read    int    `json:"read,omitempty"`  // devices that may only read
	Write   int    `json:"write,omitempty"` // devices that may also change and delete
	// Unchecked devices were not looked at, because there are too many.
	Unchecked int `json:"unchecked,omitempty"`
	// Devices are some of them, those that may write first.
	Devices []DriveAccessDevice `json:"devices,omitempty"`
}

// DriveAccessDevice has texts from the network, without control characters.
type DriveAccessDevice struct {
	Name  string `json:"name"`
	User  string `json:"user,omitempty"`
	Write bool   `json:"write,omitempty"`
}

// Actions of a DriveShareChange. The first three need a plan.
const (
	// DriveShareOn turns sharing on, and agrees to all folders that
	// tailscaled has.
	DriveShareOn = "on"
	// DriveShareAdd also turns sharing on, with all folders that were agreed
	// to before.
	DriveShareAdd = "add"
	// DriveShareRename changes the name, and with it which rules of the
	// network are for the folder.
	DriveShareRename = "rename"

	DriveShareTurnOff  = "off"    // in any state of the account; the list stays
	DriveShareRemove   = "remove" // the folder itself stays as it is
	DriveShareReadOnly = "read_only"
)

type DriveShareChange struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	// Name is for "add", "rename" and "remove". A new one is made lower case,
	// and can have a to z, digits, spaces, "_", "(" and ")".
	Name     string `json:"name,omitempty"`
	Folder   string `json:"folder,omitempty"`   // for "add": a full path
	NewName  string `json:"new_name,omitempty"` // for "rename"
	ReadOnly *bool  `json:"read_only,omitempty"`
}

type DriveSharePlan struct {
	// Token stands for all of this except for Access.
	Token string `json:"token"`
	// Name is the new name as it will be.
	Name string `json:"name,omitempty"`
	// Opens are all folders that others can reach after the change, and could
	// not before, or not under this name. Ask about all of them.
	Opens []DriveShare `json:"opens"`
	// ShieldsUp as in DriveShares.
	ShieldsUp bool `json:"shields_up,omitempty"`
}

type DriveShareApplyParams struct {
	Change DriveShareChange `json:"change"`
	Token  string           `json:"token,omitempty"` // of the plan, if it needs one
}

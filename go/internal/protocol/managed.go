package protocol

// This computer can be managed from devices of an account's tailnet, see
// docs/REMOTE.md. It is off at first, for each account. A token is in no
// answer. A code is only in ManagedCode, which is for the page that shows it.
const (
	// ManagedSetParams -> {}. Turning it on needs the user's agreement first:
	// it lets devices that the user pairs reach this computer. Turning it off
	// never waits for another operation of the account.
	MethodManagedSet = "managed.set"
	// {} -> {}. It turns it off for all accounts and deletes their pairings.
	// It is all off even if the answer is an error, which says what may come
	// back after a restart.
	MethodManagedEnd = "managed.end"
	// ManagedPageParams -> ManagedPage.
	MethodManagedPage = "managed.page"
	// ManagedNewCodeParams -> ManagedCode, a new one. It ends when nobody asks
	// for the page with its ID for ManagedCodeLease.
	MethodManagedCode = "managed.code"
	// ManagedCodeParams -> {}, also if it has ended already.
	MethodManagedHide = "managed.hide"
	// DeviceParams -> {}. The pairing ends at once, also with an error.
	MethodManagedRemove = "managed.remove"
	// ManagedSeenParams -> {}.
	MethodManagedSeen = "managed.seen"
	// ManagedAccessParams -> {}. It is an error if Rights are not what would
	// be allowed now. Allowing more needs the user's agreement to them first.
	MethodManagedAccess = "managed.access"
	// ManagedChangeParams -> {}. The user decides about an open change. To
	// undo it can fail, and then the change stays and is tried again.
	MethodManagedKeep = "managed.keep"
	MethodManagedUndo = "managed.undo"
	// ManagedElevateParams -> {}. Gives the owner's rights to a guest that has
	// asked for them (ManagedPage.Asks), for Seconds as the request said. The
	// app calls it only after the system has confirmed who is at this
	// computer. Without a request of that device, or when remote management
	// is off, it is an error and nothing is given.
	MethodManagedElevate = "managed.elevate"
	// ManagedElevateNoParams -> {}. Refuses a request, also one that is gone.
	MethodManagedElevateNo = "managed.elevate_no"
	// ManagedElevateEndParams -> {}. Takes the rights back at once. It asks
	// nothing, and is also fine if there are none.
	MethodManagedElevateEnd = "managed.elevate_end"
)

// ManagedElevateParams is for MethodManagedElevate.
type ManagedElevateParams struct {
	ID   string `json:"id"`
	Node string `json:"node"`
	// Seconds is ManagedElevateAsk.Seconds: 900, 3600, 28800, or 0 until the
	// pairing ends, a day at most.
	Seconds int64 `json:"seconds"`
}

// ManagedElevateNoParams is for MethodManagedElevateNo.
type ManagedElevateNoParams struct {
	ID   string `json:"id"`
	Node string `json:"node"`
	// Why is "cancelled" or "failed" if the system did not confirm the user.
	// Anything else, or nothing, is the user's no.
	Why string `json:"why,omitempty"`
}

// ManagedElevateEndParams is for MethodManagedElevateEnd.
type ManagedElevateEndParams struct {
	ID   string `json:"id"`
	Node string `json:"node"`
}

// ManagedElevateAsk is a guest that asks for the rights of an owner for a
// while. Its name is not to be trusted.
type ManagedElevateAsk struct {
	Node    string `json:"node"`
	Name    string `json:"name,omitempty"`
	Seconds int64  `json:"seconds"` // what it asks for, 0 until its pairing ends
	Left    int64  `json:"left"`    // seconds the request waits
}

// ManagedCodeLease is in seconds.
const ManagedCodeLease = 15

type ManagedSetParams struct {
	ID string `json:"id"`
	On bool   `json:"on"`
	// Rights are ManagedOffers.Same that the question has shown, with On.
	// Without them paired devices may do no more than before.
	Rights *ManagedRights `json:"rights,omitempty"`
}

// ManagedNewCodeParams is for MethodManagedCode. Rights is as in
// ManagedSetParams.
type ManagedNewCodeParams struct {
	ID     string         `json:"id"`
	Rights *ManagedRights `json:"rights,omitempty"`
}

// ManagedAccessParams has the choice that changes, or only Rights, which are
// then ManagedOffers.Same. What allows less needs no Rights.
type ManagedAccessParams struct {
	ID string `json:"id"`
	// GuestExit lets guests choose the exit node. Rights are
	// ManagedOffers.GuestExit. Off also undoes an open change of a guest.
	GuestExit *bool          `json:"guest_exit,omitempty"`
	Rights    *ManagedRights `json:"rights,omitempty"`
	// Full is full control, with ManagedOffers.Full. Off also undoes an open
	// change that needed it.
	Full *bool `json:"full,omitempty"`
}

type ManagedChangeParams struct {
	ID string `json:"id"`
	// Change is ManagedChange.ID. MethodManagedKeep also takes "": the user
	// has looked at Managed.ChangeLost.
	Change string `json:"change"`
}

type ManagedPageParams struct {
	ID string `json:"id"`
	// Code is ManagedCode.ID while the code is on the screen, or "".
	Code string `json:"code,omitempty"`
}

type ManagedCodeParams struct {
	ID   string `json:"id"`
	Code string `json:"code"` // ManagedCode.ID
}

type ManagedSeenParams struct {
	ID string `json:"id"`
	// Last is the highest ManagedEvent.ID that was shown. Without Events, all
	// Notices of this moment up to it have been seen.
	Last int64 `json:"last"`
	// Events are the IDs of all that were shown. Only these have been seen.
	Events []int64 `json:"events,omitempty"`
}

// States of Managed. Others may come.
const (
	ManagedOff      = "off"
	ManagedWaiting  = "waiting"  // until the account's tailscaled runs
	ManagedStarting = "starting" // it waits until the port is closed to the tailnet
	ManagedOpen     = "open"
	ManagedFailed   = "failed" // it does not answer, see Problem, and is tried again
)

// Managed is there if the layer has this feature. Nothing of it depends on
// whether the app shows the feature.
type Managed struct {
	On      bool   `json:"on,omitempty"` // what the user wants
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
	Paired  int    `json:"paired,omitempty"`
	Code    bool   `json:"code,omitempty"` // one can be used now
	// Unsaved says why the pairings are not on disk as they are. It is tried
	// again. Until then, what was removed may come back after a restart.
	Unsaved string `json:"unsaved,omitempty"`
	// Notices are events that the user must see, until ManagedSeen, also while
	// the app hides the feature. If there are too many, the important ones
	// come first, and the others once these have been seen.
	Notices []ManagedEvent `json:"notices,omitempty"`
	// Change is there until it is confirmed, kept or undone, also while it is
	// off. Only one is open at a time.
	Change *ManagedChange `json:"change,omitempty"`
	// ChangeLost is what is wrong with the record of a change, so that it may
	// not be undone, or undone although it is over.
	ChangeLost string `json:"change_lost,omitempty"`
	GuestExit  bool   `json:"guest_exit,omitempty"` // guests may choose the exit node
	Full       bool   `json:"full,omitempty"`       // owners have full control
	// ElevateAsks is how many guests wait for an answer.
	ElevateAsks int `json:"elevate_asks,omitempty"`
}

// ManagedExitNodeKey is ManagedChange.Key for the exit node. The others are
// keys of settings, as in RemoteSetting.
const ManagedExitNodeKey = "exit_node"

// ManagedChange is undone unless its device confirms it in time.
type ManagedChange struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	// Old and New are "true" and "false", networks with "," between them, or
	// an exit node: its ID, its IP, or "auto:any" if tailscaled chooses one.
	// "" is none.
	Old   string `json:"old"`
	New   string `json:"new"`
	Node  string `json:"node"`
	Name  string `json:"name,omitempty"` // of the device, not to be trusted
	Class string `json:"class"`
	Left  int64  `json:"left"` // seconds, 0 if it is being undone
	// Waits means that it is undone once the account runs and is connected,
	// which only the user decides. There can be a Problem from before.
	Waits bool `json:"waits,omitempty"`
	// Problem is why it could not be undone. It is tried again.
	Problem     string `json:"problem,omitempty"`
	ProblemCode string `json:"problem_code,omitempty"`
}

type ManagedPage struct {
	Managed Managed         `json:"managed"`
	Devices []ManagedDevice `json:"devices"`
	Events  []ManagedEvent  `json:"events"` // the newest first
	// Window is the code of ManagedPageParams, if it can still be used.
	Window *ManagedWindow `json:"window,omitempty"`
	// Ended says how the last code has ended.
	Ended *ManagedEnded `json:"ended,omitempty"`
	// Unreachable says why no device gets here although it is open, such as
	// Serve on the port, or why that is not known.
	Unreachable string `json:"unreachable,omitempty"`
	// Rights are what paired devices may do now, also before it is on. A new
	// version does not change them, see Offers.
	Rights ManagedRights  `json:"rights"`
	Offers *ManagedOffers `json:"offers,omitempty"`
	// Asks are the guests that ask for the rights of an owner.
	Asks []ManagedElevateAsk `json:"elevate_asks,omitempty"`
}

// ManagedOffers are what paired devices would be allowed to do after a "yes"
// of the user. Those that are already paired too.
type ManagedOffers struct {
	Same      ManagedRights `json:"same"`       // with the choices as they are
	GuestExit ManagedRights `json:"guest_exit"` // if guests may choose the exit node
	// More means that Same is more than they may do now, so this version has
	// something new that the user was not asked about.
	More bool          `json:"more,omitempty"`
	Full ManagedRights `json:"full"` // with full control
}

// ManagedRights has what each class may do, mostly by Android's names for its
// operations. Others may come.
type ManagedRights struct {
	Owner []string `json:"owner"`
	Guest []string `json:"guest"`
}

// ManagedDevice can manage this computer. Its names are not to be trusted.
type ManagedDevice struct {
	Node     string `json:"node"` // stable node ID
	Name     string `json:"name,omitempty"`
	Login    string `json:"login,omitempty"`
	Class    string `json:"class"` // RemoteOwner or RemoteGuest
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used,omitempty"`
	Left     int64  `json:"left"` // seconds, or -1 until it is removed
	// ElevatedLeft is the seconds that this guest has the rights of an owner.
	ElevatedLeft int64 `json:"elevated_left,omitempty"`
}

type ManagedCode struct {
	ID   string `json:"id"`
	Code string `json:"code"` // six digits
	// QR is for the scanner of TailSocks for Android. It has the code.
	QR   string `json:"qr"`
	Left int64  `json:"left"` // seconds
}

type ManagedWindow struct {
	Left         int64  `json:"left"` // seconds
	AttemptsLeft int    `json:"attempts_left"`
	LastWrong    string `json:"last_wrong,omitempty"` // the device's name
}

// ManagedEnded.Result.
const (
	ManagedCodePaired    = "paired"
	ManagedCodeExpired   = "expired"
	ManagedCodeLocked    = "locked" // too many wrong ones
	ManagedCodeCancelled = "cancelled"
)

type ManagedEnded struct {
	Result string `json:"result"`
	Name   string `json:"name,omitempty"` // the device that paired, or tried last
	Class  string `json:"class,omitempty"`
}

// ManagedEvent.Op. Others may come.
const (
	ManagedPaired     = "paired"
	ManagedPairFailed = "pair_failed"
	ManagedPairLocked = "pair_locked"
	ManagedUnpaired   = "unpaired" // by the device
	ManagedRevoked    = "revoked"  // here
	ManagedRevokedAll = "revoked_all"
	ManagedExpired    = "expired"
	ManagedReset      = "reset"    // the pairings are gone, Detail says why
	ManagedIdentify   = "identify" // the device asked to be shown here
	ManagedDenied     = "denied"   // Detail is a reason, and after ": " what it was about

	// The rights of an owner for a while. Detail is the length asked for or
	// given in seconds ("3600", "0" until the pairing ends), for ManagedElevateRefused
	// "user", "cancelled" or "failed", and for ManagedElevateEnded "time",
	// "user", "pairing" or "off".
	ManagedElevateAsked   = "elevate_asked"
	ManagedElevated       = "elevated"
	ManagedElevateRefused = "elevate_refused"
	ManagedElevateEnded   = "elevate_ended"

	// Detail is the name of the exit node, or "" for none. Without OK it may
	// not have been changed.
	ManagedExitNode = "exit_node"
	ManagedSetting  = "setting" // the same, but Detail is its key, "=" and its value
	ManagedAction   = "action"  // Detail is its name
	// What has become of an open change. Detail is its key, and a reason
	// before ": " if there is one. Of the first two it is as in
	// ManagedSetting, also with the name of an exit node, or only the key if
	// the value is not known.
	ManagedConfirmed   = "confirmed" // by the device
	ManagedKept        = "kept"      // here
	ManagedTaken       = "taken"     // the user has changed it, so it is not undone
	ManagedGone        = "gone"      // with tailscaled's profile
	ManagedReverted    = "reverted"
	ManagedNotReverted = "not_reverted" // and Managed.Change says whether it is tried again
)

// ManagedEvent is a line of the journal. Its name is not to be trusted.
type ManagedEvent struct {
	ID     int64  `json:"id"` // grows
	Time   int64  `json:"time"`
	Node   string `json:"node,omitempty"`
	Name   string `json:"name,omitempty"`
	Class  string `json:"class,omitempty"`
	Op     string `json:"op"`
	Detail string `json:"detail,omitempty"`
	OK     bool   `json:"ok,omitempty"`
	// Count is how often it has happened, if that is more than once. ID and
	// Time are of the last one, so it is news again each time.
	Count int64 `json:"count,omitempty"`
}

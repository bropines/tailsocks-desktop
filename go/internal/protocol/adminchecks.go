package protocol

// MethodAdminChecks turns the checks of a profile in the background on or off.
// They are off for a new profile. Each one reads what MethodAdminAttention
// reads, about every six hours, and changes nothing.
//
// Turning them on, also again, is the user's yes to the way to the server as it
// is right now. The layer only has it in memory, and a check sends nothing over
// another way, or if there would be a question. Then the checks stop until
// somebody turns them on again, as they do after three errors in a row.
const MethodAdminChecks = "admin.checks" // AdminChecksParams -> AdminProfiles

type AdminChecksParams struct {
	Profile string `json:"profile"`
	On      bool   `json:"on"`
}

// AdminChecks.Stopped. There may be others.
const (
	AdminStopStart   = "start"   // the layer or the profile is new, so there is no yes
	AdminStopWay     = "way"     // the way, its question, a kill switch, its exit node or TUN may have changed
	AdminStopRefused = "refused" // the server refuses the token or key
	AdminStopErrors  = "errors"  // see Error
)

// AdminChecks says what the checks of a profile do. It is missing if they are
// off.
type AdminChecks struct {
	Stopped string `json:"stopped,omitempty"` // why there are none
	Next    int64  `json:"next,omitempty"`
	At      int64  `json:"at,omitempty"` // the last one that got an answer
	Waiting int    `json:"waiting,omitempty"`
	// Unknown are the parts that At could not read, see AdminPart. Nothing is
	// known about what waits there.
	Unknown []string `json:"unknown,omitempty"`
	Error   string   `json:"error,omitempty"` // of the last one
}

// AdminFound is in the snapshot, for notifications. They may be on the lock
// screen, so it only has a number.
type AdminFound struct {
	Profile string `json:"profile"` // its ID
	Name    string `json:"name"`    // the one the user gave it
	// News grows whenever a check finds something that was not there before.
	News    int `json:"news"`
	Waiting int `json:"waiting,omitempty"`
}

package protocol

// Who can reach this computer, and what its user can reach, as the server
// says it. It is never put together with AdminPolicyLockout, which is worked
// out here. Only this computer's own devices are asked about.
//
// AdminPolicyReview asks with the current text and with the new one. It sends
// both whole texts, with this computer's login and its address. After a save,
// AdminPolicyAfter asks again. The question about the save names that.
const (
	// AdminPolicyAfter compares what the server says now with what it said
	// about the saved text before the save. It can do so once for each save.
	// It never changes, saves or undoes anything, and an error or
	// AdminPolicyServerUnknown says nothing about the save itself.
	MethodAdminPolicyAfter = "admin.policy_after" // AdminPolicyAfterParams -> AdminPolicyServer
)

type AdminPolicyAfterParams struct {
	Profile string `json:"profile"`
	Review  string `json:"review"` // the one that was saved
}

// AdminPolicyServer.Result and AdminPolicyServerAsk.Result. Anything else, and
// an answer that is not there, must be taken for AdminPolicyServerUnknown.
// Of several, the first one here counts, but one that is lost does not answer
// the others. Only Asks and Reasons have all of them.
const (
	AdminPolicyServerLost    = "lost"    // something could not be reached any more
	AdminPolicyServerUnknown = "unknown" // see Reasons, or Error
	AdminPolicyServerWider   = "wider"   // more could be reached
	AdminPolicyServerSame    = "same"    // the server's answers mean the same
	AdminPolicyServerAbsent  = "absent"  // this computer is certainly not in the tailnet
)

// AdminPolicyServer.Reasons have these codes.
const (
	AdminPolicyWhyDevices     = "devices"     // they, or not all of them, could be read
	AdminPolicyWhyAccount     = "account"     // it is not known which device the account is
	AdminPolicyWhyUnsupported = "unsupported" // Headscale has no such question
	AdminPolicyWhyWay         = "way"         // it is not known how the questions would go there
	AdminPolicyWhyLimit       = "limit"       // Detail is how many questions were left out
	// Only of AdminPolicyAfter:
	AdminPolicyWhyVersion = "version" // the server has another policy now
	AdminPolicyWhyChanged = "changed" // this computer or the way there has changed
	AdminPolicyWhyNoSave  = "no_save" // no such save is known, or it was asked before
	AdminPolicyWhyBefore  = "before"  // not all of it was known before the save
)

type AdminPolicyServer struct {
	Result string `json:"result"`
	// Reasons are why it is not all known.
	Reasons []AdminPolicyNote      `json:"reasons,omitempty"`
	Asks    []AdminPolicyServerAsk `json:"asks,omitempty"`
	// Rev is the version that AdminPolicyAfter has asked about, see
	// AdminPolicy. It is empty if no version was read.
	Rev string `json:"rev,omitempty"`
}

// AdminPolicyServerAsk is one question, and what is different between its two
// answers.
type AdminPolicyServerAsk struct {
	Account string `json:"account"` // its name
	Ask     string `json:"ask"`     // AdminPolicyAskUser or AdminPolicyAskIPPort
	// For is what was sent: a login, or an address with its port. It is empty
	// if it could not be asked.
	For    string `json:"for,omitempty"`
	Result string `json:"result"`
	// Error is why there is no complete answer.
	Error  string                  `json:"error,omitempty"`
	Lost   *AdminPolicyServerReach `json:"lost,omitempty"`
	Gained *AdminPolicyServerReach `json:"gained,omitempty"`
	// Rewritten: the words of the answers are others, but mean the same.
	Rewritten bool `json:"rewritten,omitempty"`
}

// AdminPolicyServerReach is what only one of the two answers has.
type AdminPolicyServerReach struct {
	Devices []AdminPolicyServerDevice `json:"devices,omitempty"`
	// Words are in the words of the policy. It is not known here which devices
	// they mean.
	Words []string `json:"words,omitempty"`
	// Wildcard are ports of "*". It also covers what is not a device, such as
	// subnets and the internet.
	Wildcard string `json:"wildcard,omitempty"`
	// More devices and words that are not listed.
	More int `json:"more,omitempty"`
}

type AdminPolicyServerDevice struct {
	Name  string `json:"name"`
	Ports string `json:"ports"`
	// Both are the ports that both answers have.
	Both string `json:"both,omitempty"`
}

// AdminPlanned.Skip of AdminPolicySave.
const AdminSkipUsed = "used" // this review was already sent once

// AdminWarning.Code of AdminPolicySave. The first three need their own yes.
const (
	AdminWarnPolicyServerLost    = "policy_server_lost"    // Count questions have lost something
	AdminWarnPolicyServerUnknown = "policy_server_unknown" // it is not known if something is lost
	AdminWarnPolicyServerOld     = "policy_server_old"     // the answers are from too long ago
	AdminWarnPolicyServerWider   = "policy_server_wider"   // Count questions have more
	AdminWarnPolicyServerAbsent  = "policy_server_absent"  // there was nothing to ask about
	// AdminPolicyAfter will send the policy with what Account has, which are
	// the logins and addresses.
	AdminWarnPolicyServerAfter = "policy_server_after"
)

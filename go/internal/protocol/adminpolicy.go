package protocol

// The policy (the ACL file) of a profile's tailnet. Its text is only in these
// calls, and never in the snapshot, a log or the journal.
//
// To save an edited text, send it to AdminPolicyReview and show all of its
// answer. If there is a Review, use AdminPreview with AdminPolicySave, the
// target AdminPolicyTarget, and that Review as the Value, and then AdminApply.
// So only a text that was compared with the server's version can be saved.
const (
	// AdminPolicyRead reads it from the server.
	MethodAdminPolicyRead = "admin.policy" // AdminParams -> AdminPolicy
	// AdminPolicyLint checks a text. It asks no server.
	MethodAdminPolicyLint = "admin.policy_lint" // AdminPolicyParams -> AdminPolicyLint
	// AdminPolicyReview reads the policy again, compares, and sends the text to
	// the server for its own check and for AdminPolicyServer. It saves nothing.
	MethodAdminPolicyReview = "admin.policy_review" // AdminPolicyParams -> AdminPolicyReview
	// AdminPolicyMerge puts a text together with a newer version of the
	// server. It asks no server, and needs both versions to be known.
	MethodAdminPolicyMerge = "admin.policy_merge" // AdminPolicyParams -> AdminPolicyMerged
)

const (
	AdminPolicySave   = "policy.save"
	AdminPolicyTarget = "policy"

	// MaxAdminPolicy is how long an edited text can be, as a JSON string in
	// UTF-8. Longer requests would end the connection, see MaxRequest.
	MaxAdminPolicy = 900 << 10
)

// AdminPolicyParams.
type AdminPolicyParams struct {
	Profile string `json:"profile"`
	Text    string `json:"text"`
	// Rev is the version that the text was made from, see AdminPolicy.
	Rev string `json:"rev,omitempty"`
	// New is the server's newer version, only for a merge.
	New string `json:"new,omitempty"`
}

// AdminPolicy.Place: where the server keeps it.
const (
	AdminPolicyTailscale = "tailscale"
	AdminPolicyElsewhere = "elsewhere" // it is managed somewhere else, for example with Git
	AdminPolicyDatabase  = "database"  // of a Headscale
	AdminPolicyFile      = "file"      // of a Headscale, which changes it nowhere else
	AdminPolicyUnknown   = "unknown"   // the server does not say it
)

// AdminPolicy.Locked: why it cannot be saved here. There may be others. The
// profile may also be read-only.
const (
	AdminPolicyLockedFile      = "file"
	AdminPolicyLockedElsewhere = "elsewhere"
	AdminPolicyLockedNoETag    = "no_etag" // a save could overwrite another change
	AdminPolicyLockedSize      = "size"    // see MaxAdminPolicy
)

type AdminPolicy struct {
	Text   string `json:"text"`
	Rev    string `json:"rev"` // another one for each version
	At     int64  `json:"at"`
	Place  string `json:"place"`
	Locked string `json:"locked,omitempty"`
	// Default: the server has none, and allows everything. This text says it.
	Default bool `json:"default,omitempty"`
	// Unguarded: the server cannot compare the version while it saves. If
	// someone else saves at the same moment, their change could be lost.
	Unguarded bool `json:"unguarded,omitempty"`
	// Server is the version of a Headscale.
	Server string `json:"server,omitempty"`
}

// AdminPolicyIssue says why a text is no policy. Kind is one of
// policy.IssueKind. A column is one character, and both start at 1.
type AdminPolicyIssue struct {
	Kind   string `json:"kind"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Text   string `json:"text,omitempty"`
}

// AdminPolicyNote is something to look at. Code says what. Detail has words
// from the policy, and can only be shown. Line is 0 if there is none.
type AdminPolicyNote struct {
	Level  string `json:"level,omitempty"` // error, warning or info, only in Findings
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// AdminPolicyLint: with an Issue there is nothing else. No findings do not
// mean that the server accepts it.
type AdminPolicyLint struct {
	Issue    *AdminPolicyIssue `json:"issue,omitempty"`
	Findings []AdminPolicyNote `json:"findings,omitempty"`
	More     bool              `json:"more,omitempty"` // there are more than these
}

// AdminPolicyChange is a rule, definition or section that changed. Without
// Wider it can still allow more than before.
type AdminPolicyChange struct {
	Kind    string `json:"kind"` // added, removed, changed or reordered
	Section string `json:"section"`
	Name    string `json:"name,omitempty"`
	Line    int    `json:"line,omitempty"` // in the new text, or for a removed one in the old text
	Wider   bool   `json:"wider,omitempty"`
	// Details are lines like "+ src: x", "- src: y" or "action: a -> b".
	Details []string `json:"details,omitempty"`
}

// AdminPolicyLine is one row of the difference by line. With the kind
// "skipped" it stands for that many lines that are the same.
type AdminPolicyLine struct {
	Kind    string `json:"kind"` // equal, removed, added or skipped
	Old     int    `json:"old,omitempty"`
	New     int    `json:"new,omitempty"`
	Text    string `json:"text,omitempty"`
	Skipped int    `json:"skipped,omitempty"`
}

// AdminPolicyWay is a connection that this computer may need. Outcome is
// stays, lost, unknown or closed (it is not open now either). Anything else
// must be taken for unknown.
type AdminPolicyWay struct {
	Account string            `json:"account"` // its name
	Kind    string            `json:"kind"`    // port, ssh, exit_node, subnet or other
	Target  string            `json:"target,omitempty"`
	Outcome string            `json:"outcome"`
	Reasons []AdminPolicyNote `json:"reasons,omitempty"`
}

// AdminPolicyLockout.Outcome is stays only if every way stays.
type AdminPolicyLockout struct {
	Outcome string            `json:"outcome"` // stays, lost, unknown, or absent: this computer is certainly not in the tailnet
	Ways    []AdminPolicyWay  `json:"ways,omitempty"`
	Reasons []AdminPolicyNote `json:"reasons,omitempty"`
}

// AdminPolicyCheck.Result: what the server's own check said. Any other one
// must be taken for AdminPolicyCheckFailed.
const (
	AdminPolicyCheckOK      = "ok"
	AdminPolicyCheckRefused = "refused"
	AdminPolicyCheckNone    = "none"   // this server only checks it while it saves
	AdminPolicyCheckFailed  = "failed" // it could not be asked
)

type AdminPolicyCheck struct {
	Result string `json:"result"`
	// Messages are the server's words, or the error.
	Messages []string `json:"messages,omitempty"`
}

type AdminPolicyReview struct {
	// Review is for AdminPolicySave. Without it, the text cannot be saved.
	Review string `json:"review,omitempty"`
	// Newer: the server has another version than Rev. Show this one. There is
	// nothing else in the answer.
	Newer *AdminPolicy `json:"newer,omitempty"`
	// Issue: the text is no policy. There is nothing else in the answer.
	Issue *AdminPolicyIssue `json:"issue,omitempty"`

	// Same: it is the same policy, maybe with other comments.
	Same    bool                `json:"same,omitempty"`
	Risks   []AdminPolicyNote   `json:"risks,omitempty"` // what is newly open
	Changes []AdminPolicyChange `json:"changes,omitempty"`
	// Unclear: why it is not clear what one of the versions means.
	Unclear []AdminPolicyNote `json:"unclear,omitempty"`
	// NotEvaluated are changed parts whose effect is not worked out.
	NotEvaluated []string          `json:"not_evaluated,omitempty"`
	Lines        []AdminPolicyLine `json:"lines,omitempty"` // all of them, so also the comments
	Added        int               `json:"added,omitempty"`
	Removed      int               `json:"removed,omitempty"`

	Lint    *AdminPolicyLint    `json:"lint,omitempty"`
	Lockout *AdminPolicyLockout `json:"lockout,omitempty"`
	Check   *AdminPolicyCheck   `json:"check,omitempty"`
	// Server is what the server says about this computer's access. It is only
	// there if the server has not refused the text.
	Server *AdminPolicyServer `json:"server,omitempty"`
}

// AdminPolicyMerged has the text, or the lines of the old version that both
// have changed.
type AdminPolicyMerged struct {
	Text      string             `json:"text,omitempty"`
	Conflicts []AdminPolicyRange `json:"conflicts,omitempty"`
}

type AdminPolicyRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// AdminPlanned.Skip of AdminPolicySave.
const AdminSkipNewer = "newer" // the server has another version

// AdminWarning.Code of AdminPolicySave.
const (
	AdminWarnPolicyLost      = "policy_lost"      // Count ways of this computer are lost
	AdminWarnPolicyUnsure    = "policy_unsure"    // it is not known if all of them stay
	AdminWarnPolicyWider     = "policy_wider"     // Count things are newly open
	AdminWarnPolicyUnclear   = "policy_unclear"   // not all of the change was worked out
	AdminWarnPolicyUnchecked = "policy_unchecked" // see AdminPolicyCheckNone
	AdminWarnPolicyUnguarded = "policy_unguarded" // see AdminPolicy.Unguarded
)

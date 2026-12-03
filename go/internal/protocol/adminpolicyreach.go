package protocol

// Who can reach whom, and the map for an AI agent. What the text of a policy
// says and what the server says are two calls with two answers, and nothing
// puts them together. Only AdminPolicyPreview sends the text to the server.
const (
	// AdminPolicyNames has what a form can offer. This, the next one and the
	// map read the devices and users again if their lists are old.
	MethodAdminPolicyNames = "admin.policy_names" // AdminPolicyParams -> AdminPolicyNames
	// AdminPolicyReach works out an answer from the text alone.
	MethodAdminPolicyReach = "admin.policy_reach" // AdminPolicyReachParams -> AdminPolicyReach
	// AdminPolicyPreview asks the server what it would do with this text. It
	// changes nothing. Headscale cannot answer it.
	MethodAdminPolicyPreview = "admin.policy_preview" // AdminPolicyReachParams -> AdminPolicyPreview
	// AdminPolicyMap writes a text for an AI agent. It sends it nowhere.
	MethodAdminPolicyMap = "admin.policy_map" // AdminPolicyMapParams -> AdminPolicyMap
)

// AdminPolicyNames is what is known now. Names from a policy are unchanged, so
// shorten them to show them. Each list has only its first ones, see More.
type AdminPolicyNames struct {
	// Issue: the text is no policy, so it has no names.
	Issue    *AdminPolicyIssue   `json:"issue,omitempty"`
	Devices  []AdminPolicyDevice `json:"devices,omitempty"`
	Users    []string            `json:"users,omitempty"`
	Groups   []string            `json:"groups,omitempty"`
	Tags     []string            `json:"tags,omitempty"` // also those of devices
	Hosts    []string            `json:"hosts,omitempty"`
	IPSets   []string            `json:"ipsets,omitempty"`
	Postures []string            `json:"postures,omitempty"`
	// Missing are the lists ("devices" or "users") that could not be read, or
	// not completely, and why. They are not known then, and not empty.
	Missing []AdminPolicyNote `json:"missing,omitempty"`
	More    bool              `json:"more,omitempty"`
}

type AdminPolicyDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AdminPolicyEnd.Kind. The last one is only for a destination.
const (
	AdminPolicyEndDevice   = "device" // its ID
	AdminPolicyEndUser     = "user"   // any of their devices without tags
	AdminPolicyEndTag      = "tag"    // any device with only this tag
	AdminPolicyEndAddress  = "address"
	AdminPolicyEndInternet = "internet" // through an exit node
)

type AdminPolicyEnd struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
}

// AdminPolicyReachParams.Ask: what the server is asked.
const (
	AdminPolicyAskUser   = "user"   // what the user, or the owner of the device, in From can reach
	AdminPolicyAskIPPort = "ipport" // who can reach the device or address in To on Port
)

type AdminPolicyReachParams struct {
	Profile string `json:"profile"`
	Text    string `json:"text"`
	// From: without it, each device of the tailnet is asked about.
	From *AdminPolicyEnd `json:"from,omitempty"`
	To   AdminPolicyEnd  `json:"to"`
	Port int             `json:"port,omitempty"`
	// Proto is tcp if it is empty.
	Proto string `json:"proto,omitempty"`
	// SSHUser also asks about Tailscale SSH as this user.
	SSHUser string `json:"ssh_user,omitempty"`
	// Ask is only for AdminPolicyPreview.
	Ask string `json:"ask,omitempty"`
}

// AdminPolicyRule is a rule that allows it, or maybe does.
type AdminPolicyRule struct {
	Section string            `json:"section"`
	Line    int               `json:"line"`
	Answer  string            `json:"answer"`
	Reasons []AdminPolicyNote `json:"reasons,omitempty"`
}

// AdminPolicyAnswer.Answer is yes, no or unknown. Anything else must be taken
// for unknown.
type AdminPolicyAnswer struct {
	// Device is the one that was asked about, if it was each one.
	Device  *AdminPolicyDevice `json:"device,omitempty"`
	Answer  string             `json:"answer"`
	Rules   []AdminPolicyRule  `json:"rules,omitempty"`
	Reasons []AdminPolicyNote  `json:"reasons,omitempty"`
	// SSHCheck: SSH asks to sign in again.
	SSHCheck bool `json:"ssh_check,omitempty"`
	More     bool `json:"more,omitempty"` // there are more rules or reasons
}

// AdminPolicyReach is only what the text says.
type AdminPolicyReach struct {
	// Answers are first those with yes, then unknown, then no.
	Answers []AdminPolicyAnswer `json:"answers,omitempty"`
	// Unlisted are more devices, with any answer.
	Unlisted int `json:"unlisted,omitempty"`
	// Unknown: each device was asked about, but they are not known. This does
	// not mean "none".
	Unknown bool `json:"unknown,omitempty"`
	// See AdminPolicyNames.
	Missing []AdminPolicyNote `json:"missing,omitempty"`
	// NotEvaluated are codes for what also decides, and is never worked out
	// here. They also belong to a yes.
	NotEvaluated []string `json:"not_evaluated"`
}

// AdminPolicyPreview is only what the server said.
type AdminPolicyPreview struct {
	Ask     string             `json:"ask"`
	For     string             `json:"for"`
	Matches []AdminPolicyMatch `json:"matches,omitempty"`
	More    bool               `json:"more,omitempty"` // there are more matches or values
}

// AdminPolicyMatch is in the words of the policy.
type AdminPolicyMatch struct {
	Users []string `json:"users,omitempty"`
	Ports []string `json:"ports,omitempty"`
	Line  int      `json:"line,omitempty"`
}

// AdminPolicyMapParams.Logins and Addresses. Empty, and any other value, hides
// them.
const (
	AdminPolicyReplaced = "replace" // the same made-up value each time
	AdminPolicyShown    = "real"
)

// AdminPolicyMapParams says what is in the text. Nothing is unless it is set.
// Keys in usual forms never are.
type AdminPolicyMapParams struct {
	Profile string `json:"profile"`
	// Text and Place are those of AdminPolicy.
	Text  string `json:"text"`
	Place string `json:"place,omitempty"`
	// The tailnet's own name and domain also need AdminPolicyShown logins.
	Tailnet   bool   `json:"tailnet,omitempty"`
	Users     bool   `json:"users,omitempty"`
	Groups    bool   `json:"groups,omitempty"`
	Devices   bool   `json:"devices,omitempty"`
	Policy    bool   `json:"policy,omitempty"`
	Comments  bool   `json:"comments,omitempty"` // of the policy
	Logins    string `json:"logins,omitempty"`
	Addresses string `json:"addresses,omitempty"`
	Russian   bool   `json:"russian,omitempty"`
}

// AdminPolicyMap. A person has to read all of the text before it goes anywhere.
type AdminPolicyMap struct {
	Text string `json:"text"`
	// See AdminPolicyNames. The text says it, too.
	Missing []AdminPolicyNote `json:"missing,omitempty"`
}

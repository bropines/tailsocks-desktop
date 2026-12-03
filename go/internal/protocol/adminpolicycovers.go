package protocol

const (
	// AdminPolicyCovers says which devices the sides of one rule name. It is
	// worked out from the text. Like AdminPolicyNames, it only reads the
	// devices and users again if their lists are old.
	MethodAdminPolicyCovers = "admin.policy_covers" // AdminPolicyCoversParams -> AdminPolicyCovers
)

type AdminPolicyCoversParams struct {
	Profile string `json:"profile"`
	// Text is the one of the model that Path comes from.
	Text string `json:"text"`
	// Path is a rule of acls, grants, ssh or nodeAttrs.
	Path string `json:"path"`
}

type AdminPolicyCovers struct {
	// Unknown: nothing can be said. The devices are not known then, or the
	// rule can only be changed as text. This does not mean "none".
	Unknown bool               `json:"unknown,omitempty"`
	Sides   []AdminPolicyCover `json:"sides,omitempty"`
	// Conditions are more fields of the rule or the text that decide, such as
	// srcPosture. With one of them, it can be fewer devices.
	Conditions []string `json:"conditions,omitempty"`
	// See AdminPolicyNames.
	Missing []AdminPolicyNote `json:"missing,omitempty"`

	// Only of a grant for peer relays. Out are devices that certainly take no
	// part: Code is one of policy.RelayProblem, and Detail is the name. Others
	// may take no part either, because whether a device is a relay is its own
	// setting. OutMore are not listed.
	Out     []AdminPolicyNote `json:"out,omitempty"`
	OutMore int               `json:"out_more,omitempty"`
	// Broad are sources that stand for too many devices.
	Broad []string `json:"broad,omitempty"`
}

// AdminPolicyCover is one field. A device also counts if only one of its
// addresses is named. This says nothing about ports or access.
type AdminPolicyCover struct {
	Key   string `json:"key"` // src, dst or target
	Count int    `json:"count"`
	// Names are only the first ones.
	Names []string `json:"names,omitempty"`
	// Unresolved are selectors for which it is not known which devices they
	// name, so there can be more devices.
	Unresolved []string `json:"unresolved,omitempty"`
	// More selectors like that, which are not listed.
	More int `json:"more,omitempty"`
}

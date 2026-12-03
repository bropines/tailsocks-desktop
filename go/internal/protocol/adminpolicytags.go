package protocol

// MethodAdminPolicyTags reads the policy from the server, only when the user
// opens the list of tags. Nothing of it can be saved.
const MethodAdminPolicyTags = "admin.policy_tags" // AdminParams -> AdminPolicyTags

// AdminPolicyTags are the tags that the policy defines. Others can still be
// typed, and only the server knows whether it takes them.
type AdminPolicyTags struct {
	At int64 `json:"at"`
	// Issue: the text is no policy, so its tags are not known.
	Issue *AdminPolicyIssue `json:"issue,omitempty"`
	// Unclear: not everything could be understood, so tags may be missing.
	Unclear bool     `json:"unclear,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// More is how many are left out.
	More int `json:"more,omitempty"`
}

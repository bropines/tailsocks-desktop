package protocol

// Templates of the policy. A template only adds to a text, and the result is
// only a text: to save it, send it to AdminPolicyReview like any other.
const (
	// AdminPolicyTemplates has the templates of this program. It asks no
	// server, and downloads nothing.
	MethodAdminPolicyTemplates = "admin.policy_templates" // AdminPolicyTemplatesParams -> AdminPolicyTemplates
	// AdminPolicyPlan says what a template would add to a text. It changes
	// nothing.
	MethodAdminPolicyPlan = "admin.policy_plan" // AdminPolicyPlanParams -> AdminPolicyPlan
	// AdminPolicyTemplatesUpdate downloads newer templates, only when it is
	// called. The profile's own way is used: its account, or its SOCKS5 proxy.
	// What comes is only data, and a bad file is skipped with its reason. A
	// failure is an error with its reason, and the templates stay as they were.
	MethodAdminPolicyTemplatesUpdate = "admin.policy_templates_update" // AdminPolicyTemplatesParams -> AdminPolicyTemplatesUpdate
)

type AdminPolicyTemplatesParams struct {
	Profile string `json:"profile"`
	Russian bool   `json:"russian,omitempty"`
}

// AdminPolicyTemplates has no templates that this server cannot use. Unusable
// says how many there are.
type AdminPolicyTemplates struct {
	Templates []AdminPolicyTemplate `json:"templates"`
	Unusable  int                   `json:"unusable,omitempty"`
	// Remote says how it went when templates were last downloaded. It is
	// missing if they never were.
	Remote *AdminPolicyTemplatesRemote `json:"remote,omitempty"`
}

// AdminPolicyTemplatesRemote: URL is where the templates come from, CheckedAt
// when it was last asked, UpdatedAt when that last gave a set (Unix seconds),
// Error why the last time failed. Used is how many templates of the list are
// downloaded ones.
type AdminPolicyTemplatesRemote struct {
	URL       string `json:"url"`
	CheckedAt int64  `json:"checked_at,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
	Error     string `json:"error,omitempty"`
	Used      int    `json:"used,omitempty"`
}

// AdminPolicyTemplatesUpdate is the result of a download. Added are templates
// that are new, Newer those that replace a built-in one of a lower version.
type AdminPolicyTemplatesUpdate struct {
	Added   int                       `json:"added"`
	Newer   int                       `json:"newer"`
	Skipped []AdminPolicyTemplateSkip `json:"skipped,omitempty"`
	// NotKept: the set works until the layer ends, but it could not be
	// written to disk, and this is why.
	NotKept string `json:"not_kept,omitempty"`
}

// AdminPolicyTemplateSkip is a file of the published set that is not used.
type AdminPolicyTemplateSkip struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
}

type AdminPolicyTemplate struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Downloaded: it is from the published set, not from this program.
	// Version is its own number.
	Downloaded bool `json:"downloaded,omitempty"`
	Version    int  `json:"version,omitempty"`
	// Partial: Headscale only takes a part of it. Note says more about that.
	Partial bool                       `json:"partial,omitempty"`
	Note    string                     `json:"note,omitempty"`
	Params  []AdminPolicyTemplateParam `json:"params,omitempty"`
}

// AdminPolicyTemplateParam.Kind is selector, user, group, tag, port, host,
// cidr, text, bool or choice. A form that does not know it has a text field.
type AdminPolicyTemplateParam struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Help     string `json:"help,omitempty"`
	Required bool   `json:"required,omitempty"`
	Multi    bool   `json:"multi,omitempty"`
	// Items and On are what the form begins with.
	Items []string `json:"items,omitempty"`
	On    bool     `json:"on,omitempty"`
	// Takes are the kinds of selectors, such as user or any (*), and
	// Autogroups are whole names.
	Takes      []string                    `json:"takes,omitempty"`
	Autogroups []string                    `json:"autogroups,omitempty"`
	Options    []AdminPolicyTemplateOption `json:"options,omitempty"`
}

type AdminPolicyTemplateOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// AdminPolicyValue is what the form has for a parameter.
type AdminPolicyValue struct {
	Param string   `json:"param"`
	Items []string `json:"items,omitempty"`
	On    bool     `json:"on,omitempty"`
}

type AdminPolicyPlanParams struct {
	Profile  string             `json:"profile"`
	Text     string             `json:"text"`
	Template string             `json:"template"`
	Values   []AdminPolicyValue `json:"values,omitempty"`
	Russian  bool               `json:"russian,omitempty"`
}

// AdminPolicyProblem is about a parameter of a template, or about the text.
// Code is one of policy.TemplateIssueKind or policy.Problem.
type AdminPolicyProblem struct {
	Code  string `json:"code"`
	Param string `json:"param,omitempty"`
	Value string `json:"value,omitempty"`
	// Existing is what the policy has instead of Value.
	Existing string `json:"existing,omitempty"`
}

// AdminPolicyNoted is something that is so in the text already. Lines are
// where.
type AdminPolicyNoted struct {
	Text  string `json:"text"`
	Lines []int  `json:"lines,omitempty"`
	// Devices take no part in it. Code says why, and Detail has the name.
	Devices []AdminPolicyNote `json:"devices,omitempty"`
	// Broad are selectors that stand for too many devices.
	Broad []string `json:"broad,omitempty"`
}

// AdminPolicyPlan has a Text only if there are no Problems. It is the whole
// new text, and Diff has everything that it changes.
type AdminPolicyPlan struct {
	Problems []AdminPolicyProblem `json:"problems,omitempty"`
	// Hints do not stop anything.
	Hints []AdminPolicyProblem `json:"hints,omitempty"`
	Noted []AdminPolicyNoted   `json:"noted,omitempty"`
	Kept  int                  `json:"kept,omitempty"` // so many things are there already
	Text  string               `json:"text,omitempty"`
	// Diff never has a Review, so it is nothing that could be saved.
	Diff *AdminPolicyReview `json:"diff,omitempty"`
	// See AdminPolicyNames.
	Missing []AdminPolicyNote `json:"missing,omitempty"`
}

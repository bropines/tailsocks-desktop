package protocol

// The visual editor of the policy. It shows a text as forms, and each edit is
// another text. To save that one, send it to AdminPolicyReview as usual.
const (
	// Both ask no server. What the forms do not know stays in the text.
	MethodAdminPolicyModel = "admin.policy_model" // AdminPolicyParams -> AdminPolicyModel
	MethodAdminPolicyEdit  = "admin.policy_edit"  // AdminPolicyEditParams -> AdminPolicyEdited
)

// AdminPolicyModel is a text as forms.
type AdminPolicyModel struct {
	// Issue: the text is no policy. There is nothing else in the answer.
	Issue *AdminPolicyIssue `json:"issue,omitempty"`
	// Unclear are sections that are there twice, or in another spelling. Until
	// that is corrected in the text, every edit is refused.
	Unclear []string           `json:"unclear,omitempty"`
	Forms   []AdminPolicyForm  `json:"forms,omitempty"`
	Rest    []AdminPolicyOther `json:"rest,omitempty"`
}

// AdminPolicyOther is a section that can only be changed as text.
type AdminPolicyOther struct {
	Key  string `json:"key"`
	Line int    `json:"line"`
}

// AdminPolicyForm is one section. Section is a key of the policy, and those of
// autoApprovers are autoApprovers/routes, /exitNode and /services.
type AdminPolicyForm struct {
	Section string `json:"section"`
	// Named: each item has a name. Rules can be moved, duplicated and have
	// comments. Only one item can be there if it is Single, and it can be
	// empty.
	Named  bool `json:"named,omitempty"`
	Rules  bool `json:"rules,omitempty"`
	Single bool `json:"single,omitempty"`
	// Prefix begins each name, such as "group:".
	Prefix string             `json:"prefix,omitempty"`
	Fields []AdminPolicyField `json:"fields"`
	Items  []AdminPolicyItem  `json:"items,omitempty"`
	// Others are items that can only be changed as text.
	Others int `json:"others,omitempty"`
	// Suggested are templates that fit here. They are only for a link to the
	// page of the template.
	Suggested []AdminPolicySuggested `json:"suggested,omitempty"`
}

// AdminPolicySuggested is a template, see AdminPolicyTemplate.
type AdminPolicySuggested struct {
	ID string `json:"id"`
	// Before the items. The others are after them.
	Before  bool   `json:"before,omitempty"`
	Title   string `json:"title"`
	Russian string `json:"russian"`
}

// AdminPolicyField has several items if it is a List. The same Takes and
// Autogroups are in AdminPolicyTemplateParam. Other values can be typed, also
// with Options.
type AdminPolicyField struct {
	Key        string   `json:"key"`
	List       bool     `json:"list,omitempty"`
	Required   bool     `json:"required,omitempty"`
	Takes      []string `json:"takes,omitempty"`
	Autogroups []string `json:"autogroups,omitempty"`
	Options    []string `json:"options,omitempty"`
}

type AdminPolicyItem struct {
	Path string `json:"path"` // only for an edit of the same text
	Line int    `json:"line,omitempty"`
	Name string `json:"name,omitempty"`
	// Note is the comment above it.
	Note   string                  `json:"note,omitempty"`
	Values []AdminPolicyFieldValue `json:"values,omitempty"`
	// Extra are fields that are not in the form. They stay as they are.
	Extra []string `json:"extra,omitempty"`
	// Issues are codes of policy.Shape. With one of them, only AdminPolicyRemove
	// and changes as text are possible.
	Issues []string `json:"issues,omitempty"`
	// Uses is how often the name is used elsewhere in the text.
	Uses int `json:"uses,omitempty"`
	// Also is what else a grant of AdminPolicyRelays has. Its values cannot be
	// changed there then.
	Also []string `json:"also,omitempty"`
}

// AdminPolicyFieldValue: no items mean that the field is not there.
type AdminPolicyFieldValue struct {
	Key   string   `json:"key"`
	Items []string `json:"items,omitempty"`
}

// AdminPolicyEditParams.Op.
const (
	AdminPolicyAdd       = "add"       // an item with Name, Comment and Values
	AdminPolicyChangeOp  = "change"    // what is set of them. The item of Path keeps the rest
	AdminPolicyRemove    = "remove"    // the item of Path
	AdminPolicyDuplicate = "duplicate" // a rule
	AdminPolicyUp        = "up"        // a rule, also past a heading
	AdminPolicyDown      = "down"
	AdminPolicyConvert   = "convert" // a rule of acls becomes grants
	AdminPolicyTest      = "test"    // a new test that a rule of acls or grants allows what it does now
)

type AdminPolicyEditParams struct {
	Profile string `json:"profile"`
	// Text is the one of the model that Path comes from.
	Text    string `json:"text"`
	Op      string `json:"op"`
	Section string `json:"section"`
	Path    string `json:"path,omitempty"`
	// Name: a change renames it, also where it is used.
	Name    string                  `json:"name,omitempty"`
	Comment *string                 `json:"comment,omitempty"`
	Values  []AdminPolicyFieldValue `json:"values,omitempty"`
}

// AdminPolicyEdited has a Text only if nothing was refused. It can be the same
// one.
type AdminPolicyEdited struct {
	Text string `json:"text,omitempty"`
	// Path is where the item is now, if it is still there.
	Path string `json:"path,omitempty"`
	// Diff is what this edit has changed. It never has a Review.
	Diff *AdminPolicyReview `json:"diff,omitempty"`
	// Refused: nothing was changed. Code is one of policy.EditCode, or
	// "missing" with the field in Detail. With "untestable", Detail is the
	// field of the rule that a test cannot check, and with "mixed" it is
	// AdminPolicyItem.Also.
	Refused *AdminPolicyNote `json:"refused,omitempty"`
}

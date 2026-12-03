package policy

// Edits in the policy's own terms. They are those of Android's PolicyEdits.kt,
// RuleForm.kt and PolicyDraft.kt (c2224f4b).

import (
	"encoding/json"
	"slices"
	"strings"
)

// EditOp says what an edit does. Next to each one are the fields of Edit that
// it uses. A field in [brackets] is optional.
type EditOp string

const (
	// Section, Fields, [Index], [Below], [Comment]. Without Index the rule
	// goes last. It is above a heading at that place, or with Below under it.
	EditAddRule EditOp = "add_rule"
	// Path, Fields. Other fields stay, and one without a value is removed.
	// Lists are changed item by item, so that their comments stay.
	EditUpdateRule EditOp = "update_rule"
	// Path: any rule, definition, field or list item.
	EditRemove EditOp = "remove"
	// Section, From, To, [Below]. If From and To are the same, the rule only
	// passes a heading.
	EditMoveRule EditOp = "move_rule"
	// Path. The copy is the same text, and goes right after the rule.
	EditDuplicateRule EditOp = "duplicate_rule"
	// Path, Comment. Without a comment, the one above it is removed.
	EditSetComment EditOp = "set_comment"
	// Section (groups, tagOwners, ipsets or postures), Name, Values. This is
	// the whole list.
	EditPutNamed EditOp = "put_named"
	// The same, but it only adds what the list does not have yet.
	EditExtendNamed EditOp = "extend_named"
	// Name, Address.
	EditPutHost EditOp = "put_host"
	// Name, NewName: of a group, tag, host, IP set or posture. Its uses in
	// rules, owners, approvers and tests change with it. Comments and the
	// users of SSH rules do not.
	EditRename EditOp = "rename"
	// Kind, [Name], Values. Without values the entry is removed.
	EditSetApprovers EditOp = "set_approvers"
	// The same, but it only adds what the list does not have yet.
	EditExtendApprovers EditOp = "extend_approvers"
	// Section (randomizeClientPort, disableIPv4, OneCGNATRoute or
	// defaultSrcPosture), Value. Without a value it is removed.
	EditSetOption EditOp = "set_option"
	// Path: an ACL. It becomes grants, one for each set of ports.
	EditConvertACL EditOp = "convert_acl"
	// Path: a grant for peer relays. Only those go, or the whole grant if it
	// gives nothing else.
	EditRemoveRelays EditOp = "remove_relays"
	// Path: a grant for peer relays and something else. They become two.
	EditSplitRelays EditOp = "split_relays"
	// Name: the ID of one of Tailscale's DERP regions. It is not used any
	// more, or used again.
	EditExcludeRegion EditOp = "exclude_region"
	EditIncludeRegion EditOp = "include_region"
)

// ApproverKind says what is approved automatically.
type ApproverKind string

const (
	ApproveRoutes   ApproverKind = "routes" // Name is the prefix
	ApproveExitNode ApproverKind = "exitNode"
	ApproveServices ApproverKind = "services" // Name is svc:name
)

// RuleField is a field of a rule. Without a value, or with null, it is removed.
type RuleField struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value,omitempty"`
}

// Edit is one change. EditOp says which fields it uses.
type Edit struct {
	Op      EditOp          `json:"op"`
	Section Section         `json:"section,omitempty"`
	Path    Path            `json:"path,omitempty"`
	Kind    ApproverKind    `json:"kind,omitempty"`
	Name    string          `json:"name,omitempty"`
	NewName string          `json:"newName,omitempty"`
	Address string          `json:"address,omitempty"`
	Comment string          `json:"comment,omitempty"`
	Values  []string        `json:"values,omitempty"`
	Fields  []RuleField     `json:"fields,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
	Index   *int            `json:"index,omitempty"`
	From    int             `json:"from,omitempty"`
	To      int             `json:"to,omitempty"`
	Below   bool            `json:"below,omitempty"`
}

// Apply makes all the edits, one after another, and returns the new text. Each
// one changes only its own place. If one is refused, nothing is changed and
// the error is an *EditError. It refuses every edit of a file that has a
// section twice, or in another spelling than the documented one, because it
// would be unclear which one counts.
//
//	text, err := policy.Apply(text, policy.Edit{
//		Op: policy.EditPutNamed, Section: policy.SectionGroups,
//		Name: "group:ops", Values: []string{"alice@example.com"},
//	})
func Apply(text string, edits ...Edit) (string, error) {
	out := text
	for i := range edits {
		var err error
		if out, err = keepLineEndings(out, edits[i].apply); err != nil {
			return "", err
		}
	}
	return out, nil
}

// ruleSections are the ones that hold rules.
var ruleSections = []Section{SectionACLs, SectionGrants, SectionSSH, SectionNodeAttrs, SectionTests, SectionSSHTests}

// namedSections are the ones that hold lists with names.
var namedSections = []Section{SectionGroups, SectionTagOwners, SectionIPSets, SectionPostures}

func (e *Edit) apply(text string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	if err := f.clearSections(); err != nil {
		return "", err
	}
	switch e.Op {
	case EditAddRule:
		return e.addRule(text)
	case EditUpdateRule:
		return e.updateRule(f)
	case EditRemove:
		return removeAt(text, e.Path, true)
	case EditMoveRule:
		if !slices.Contains(ruleSections, e.Section) {
			return "", refuse(EditInvalid, "%s has no rules", e.Section)
		}
		return moveItem(text, PathOf(e.Section), e.From, e.To, e.Below)
	case EditDuplicateRule:
		return duplicateRule(f, e.Path)
	case EditSetComment:
		return setComment(text, e.Path, e.Comment)
	case EditPutNamed, EditExtendNamed:
		return e.putNamed(text)
	case EditPutHost:
		if text, err = ensureSection(text, SectionHosts, object()); err != nil {
			return "", err
		}
		if e.Name == "" || e.Address == "" {
			return "", refuse(EditInvalid, "a host needs a name and an address")
		}
		return putField(text, PathOf(SectionHosts), e.Name, str(e.Address), nil)
	case EditRename:
		return f.rename(e.Name, e.NewName)
	case EditSetApprovers, EditExtendApprovers:
		return e.setApprovers(f)
	case EditSetOption:
		return e.setOption(f)
	case EditConvertACL:
		return convertACL(f, e.Path)
	case EditRemoveRelays:
		return removeRelays(f, e.Path)
	case EditSplitRelays:
		return splitRelays(f, e.Path)
	case EditExcludeRegion, EditIncludeRegion:
		return setRegion(f, e.Name, e.Op == EditExcludeRegion)
	}
	return "", refuse(EditInvalid, "unknown edit %q", e.Op)
}

// clearSections makes sure that it is clear which section counts.
func (f *File) clearSections() error {
	if twice := f.root.duplicateKeys(); len(twice) > 0 {
		return refuse(EditAmbiguous, "%q is there twice", twice[0])
	}
	for i := range f.root.members {
		key := f.root.members[i].key
		if s, exact := sectionOf(key); s != "" && !exact {
			return refuse(EditAmbiguous, "%q should be %q", key, s)
		}
	}
	return nil
}

func (e *Edit) addRule(text string) (string, error) {
	if !slices.Contains(ruleSections, e.Section) {
		return "", refuse(EditInvalid, "%s has no rules", e.Section)
	}
	var fields []field
	for _, rf := range e.Fields {
		v, err := rf.read()
		if err != nil {
			return "", err
		}
		fields = append(fields, field{rf.Key, v})
	}
	rule := object(fields...)
	if len(rule.fields) == 0 {
		return "", refuse(EditInvalid, "a rule needs fields")
	}
	text, err := ensureSection(text, e.Section, value{kind: valueList})
	if err != nil {
		return "", err
	}
	if e.Index == nil {
		return appendItem(text, PathOf(e.Section), rule, e.Comment)
	}
	return insertItem(text, PathOf(e.Section), *e.Index, rule, e.Below, e.Comment)
}

func (rf *RuleField) read() (value, error) { return readValue(rf.Key, rf.Value) }

// readValue reads JSON. Nothing and null both mean that a field is removed.
func readValue(key string, raw json.RawMessage) (value, error) {
	if key == "" {
		return value{}, refuse(EditInvalid, "a field needs a name")
	}
	if len(raw) == 0 || string(raw) == "null" {
		return value{}, nil
	}
	v, err := parseValue(string(raw))
	if err != nil {
		return value{}, refuse(EditInvalid, "the value of %s: %v", key, err)
	}
	return v, nil
}

func (e *Edit) updateRule(f *File) (string, error) {
	text := f.text
	for _, rf := range e.Fields {
		v, err := rf.read()
		if err != nil {
			return "", err
		}
		f, err := readForEdit(text)
		if err != nil {
			return "", err
		}
		rule := f.at(e.Path)
		switch {
		case rule == nil || e.Path == "":
			return "", refuse(EditNotFound, "no rule at %s", e.Path)
		case rule.kind != kindObject:
			return "", refuse(EditWrongType, "%s is not a rule", e.Path)
		case slices.Contains(rule.duplicateKeys(), rf.Key):
			return "", refuse(EditAmbiguous, "%s has %q twice", e.Path, rf.Key)
		}
		for i := range rule.members {
			if key := rule.members[i].key; key != rf.Key && strings.EqualFold(key, rf.Key) {
				return "", refuse(EditAmbiguous, "%s has %q instead of %q", e.Path, key, rf.Key)
			}
		}
		old := rule.field(rf.Key)
		items, isList := v.onlyStrings()
		switch {
		case v.kind == valueAbsent && old == nil:
			continue
		case v.kind == valueAbsent:
			text, err = removeAt(text, e.Path.join(rf.Key), true)
		case isList && (old == nil || old.kind == kindList):
			text, err = setStrings(text, e.Path.join(rf.Key), items, fieldOrder)
		case isList && old.kind == kindString && len(items) == 1 && items[0] == old.text:
			continue // "x" and ["x"] are the same to the server.
		default:
			text, err = putField(text, e.Path, rf.Key, v, fieldOrder)
		}
		if err != nil {
			return "", err
		}
	}
	return text, nil
}

func duplicateRule(f *File, p Path) (string, error) {
	c, i := f.memberAt(p)
	if c == nil {
		return "", refuse(EditNotFound, "nothing at %s", p)
	}
	parent, _, _ := p.split()
	v := c.members[i].value
	return insertItem(f.text, parent, i+1, value{kind: valueRaw, text: f.text[v.start:v.end]}, false, "")
}

func (e *Edit) putNamed(text string) (string, error) {
	if !slices.Contains(namedSections, e.Section) || e.Name == "" {
		return "", refuse(EditInvalid, "there is no list %q in %s", e.Name, e.Section)
	}
	text, err := ensureSection(text, e.Section, object())
	if err != nil {
		return "", err
	}
	return e.putList(text, PathOf(e.Section), e.Name, e.Op == EditExtendNamed)
}

// putList sets or extends a list with a name.
func (e *Edit) putList(text string, in Path, name string, extend bool) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c := f.at(in)
	if c == nil || c.kind != kindObject {
		return "", refuse(EditWrongType, "%s is not an object", in)
	}
	if slices.Contains(c.duplicateKeys(), name) {
		return "", refuse(EditAmbiguous, "%s has %q twice", in, name)
	}
	p := in.join(name)
	if e.Section == SectionPostures {
		if v := c.field(name); v != nil && v.kind == kindObject {
			p = p.join("assertions")
		}
	}
	values := e.Values
	old := f.at(p)
	var o Origin
	have := texts(old, &o)
	if !o.Editable() {
		return "", refuse(EditWrongType, "%s is not a list of strings", p)
	}
	if old != nil && extend {
		missing := missingFrom(have, e.Values)
		if len(missing) == 0 {
			return text, nil
		}
		values = append(slices.Clone(have), missing...)
	}
	order := []string(nil)
	if in == PathOf(SectionAutoApprovers) {
		order = approverOrder
	}
	return setStrings(text, p, values, order)
}

// missingFrom returns what is wanted but not there, each once.
func missingFrom(have, want []string) []string {
	var out []string
	for _, w := range want {
		if !slices.Contains(have, w) && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

var approverOrder = []string{string(ApproveRoutes), string(ApproveExitNode), string(ApproveServices)}

func (e *Edit) setApprovers(f *File) (string, error) {
	in, name := PathOf(SectionAutoApprovers), string(e.Kind)
	if e.Kind != ApproveExitNode {
		in, name = in.join(name), e.Name
	}
	if !slices.Contains(approverOrder, string(e.Kind)) || name == "" {
		return "", refuse(EditInvalid, "%q %q has no approvers", e.Kind, e.Name)
	}
	extend := e.Op == EditExtendApprovers
	if len(e.Values) == 0 {
		if extend || f.at(in.join(name)) == nil {
			return f.text, nil
		}
		return removeAt(f.text, in.join(name), true)
	}
	text, err := ensureSection(f.text, SectionAutoApprovers, object())
	if err != nil {
		return "", err
	}
	if e.Kind != ApproveExitNode {
		g, err := readForEdit(text)
		if err != nil {
			return "", err
		}
		if g.at(in) == nil {
			if text, err = putField(text, PathOf(SectionAutoApprovers), string(e.Kind), object(), approverOrder); err != nil {
				return "", err
			}
		}
	}
	return e.putList(text, in, name, extend)
}

func (e *Edit) setOption(f *File) (string, error) {
	switch e.Section {
	case SectionRandomizePort, SectionDisableIPv4, SectionCGNATRoute, SectionDefaultPosture:
	default:
		return "", refuse(EditInvalid, "%s is not an option", e.Section)
	}
	v, err := readValue(string(e.Section), e.Value)
	if err != nil {
		return "", err
	}
	p, old := PathOf(e.Section), f.section(e.Section)
	items, isList := v.onlyStrings()
	switch {
	case v.kind == valueAbsent && old == nil:
		return f.text, nil
	case v.kind == valueAbsent:
		return removeAt(f.text, p, true)
	case isList:
		return setStrings(f.text, p, items, sectionOrder)
	}
	return putField(f.text, "", string(e.Section), v, sectionOrder)
}

// convertACL replaces an ACL with grants at the end of "grants". Its comment
// goes to the first of them.
func convertACL(f *File, p Path) (string, error) {
	m := f.Model()
	i := slices.IndexFunc(m.ACLs, func(a ACL) bool { return a.Origin.Path == p })
	if i < 0 {
		return "", refuse(EditNotFound, "no ACL at %s", p)
	}
	a := &m.ACLs[i]
	if !a.Origin.Editable() || len(a.Origin.Extra) > 0 || a.Action != "accept" {
		return "", refuse(EditAmbiguous, "%s has more than a grant can say", p)
	}
	rules, ok := grantsFrom(a)
	if !ok {
		return "", refuse(EditInvalid, "%s has a destination without ports", p)
	}
	text, err := removeAt(f.text, p, true)
	if err != nil {
		return "", err
	}
	if text, err = ensureSection(text, SectionGrants, value{kind: valueList}); err != nil {
		return "", err
	}
	note := a.Origin.Note
	for _, rule := range rules {
		if text, err = appendItem(text, PathOf(SectionGrants), rule, note); err != nil {
			return "", err
		}
		note = ""
	}
	return text, nil
}

// grantsFrom makes one grant for each set of ports, as Tailscale's console
// does. Android reads a missing port as "*" here. That could open more than
// the ACL did, so it is refused instead.
func grantsFrom(a *ACL) ([]value, bool) {
	var ports []string
	hosts := map[string][]string{}
	for _, dst := range a.Dst {
		hp := SplitHostPorts(dst)
		if hp.Ports == "" {
			return nil, false
		}
		if hosts[hp.Ports] == nil {
			ports = append(ports, hp.Ports)
		}
		if !slices.Contains(hosts[hp.Ports], hp.Host) {
			hosts[hp.Ports] = append(hosts[hp.Ports], hp.Host)
		}
	}
	var out []value
	for _, spec := range ports {
		ip := splitPorts(spec)
		if a.Proto != "" {
			for i := range ip {
				ip[i] = a.Proto + ":" + ip[i]
			}
		}
		out = append(out, object(
			field{"src", strs(a.Src)}, field{"dst", strs(hosts[spec])}, field{"ip", strs(ip)},
			field{"srcPosture", strsOrAbsent(a.SrcPosture)},
		))
	}
	return out, len(out) > 0
}

type refKind byte

const (
	refPlain refKind = iota
	refPorts         // "name:ports"
	refIPSet         // "add name", "remove host:name"
)

// A ref is a word that names something, or the key that defines it.
type ref struct {
	path  Path
	value *node
	kind  refKind
	key   *member // for a definition
}

// refs returns every definition, and every word where a selector can be. What
// is elsewhere, such as the users of SSH rules, only looks like one.
func (f *File) refs() []ref {
	var out []ref
	words := func(v *node, p Path, k refKind) {
		switch {
		case v == nil:
		case v.kind == kindString:
			out = append(out, ref{path: p, value: v, kind: k})
		case v.kind == kindList:
			for i := range v.members {
				if item := v.members[i].value; item.kind == kindString {
					out = append(out, ref{path: p.index(i), value: item, kind: k})
				}
			}
		}
	}
	defines := func(p Path, k refKind, hasRefs bool) {
		c := f.at(p)
		if c == nil || c.kind != kindObject {
			return
		}
		for i := range c.members {
			m := &c.members[i]
			out = append(out, ref{path: p.join(m.key), key: m})
			if hasRefs {
				words(m.value, p.join(m.key), k)
			}
		}
	}
	defines(PathOf(SectionGroups), refPlain, true)
	defines(PathOf(SectionTagOwners), refPlain, true)
	defines(PathOf(SectionHosts), refPlain, false)
	defines(PathOf(SectionIPSets), refIPSet, true)
	defines(PathOf(SectionPostures), refPlain, false)
	words(f.section(SectionDefaultPosture), PathOf(SectionDefaultPosture), refPlain)
	approvers := PathOf(SectionAutoApprovers)
	if routes := f.at(approvers.join("routes")); routes != nil && routes.kind == kindObject {
		for i := range routes.members {
			m := &routes.members[i]
			words(m.value, approvers.join("routes").join(m.key), refPlain)
		}
	}
	words(f.at(approvers.join("exitNode")), approvers.join("exitNode"), refPlain)
	defines(approvers.join("services"), refPlain, true)
	for _, r := range []struct {
		section Section
		plain   []string
		ports   []string
	}{
		{SectionACLs, []string{"src", "users", "srcPosture"}, []string{"dst", "ports"}},
		{SectionGrants, []string{"src", "dst", "via", "srcPosture"}, nil},
		{SectionSSH, []string{"src", "dst", "srcPosture"}, nil},
		{SectionNodeAttrs, []string{"target"}, nil},
		{SectionTests, []string{"src"}, []string{"accept", "deny", "allow"}},
		{SectionSSHTests, []string{"src", "dst"}, nil},
	} {
		list := f.section(r.section)
		if list == nil || list.kind != kindList {
			continue
		}
		for i := range list.members {
			rule, p := list.members[i].value, PathOf(r.section, i)
			for _, key := range r.plain {
				words(rule.field(key), p.join(key), refPlain)
			}
			for _, key := range r.ports {
				words(rule.field(key), p.join(key), refPorts)
			}
		}
	}
	return out
}

// renamed returns the word with another name, if it uses the old one.
func (r *ref) renamed(old, name string) (string, bool) {
	if r.key != nil {
		return name, r.key.key == old
	}
	word := r.value.text
	switch {
	case word == old:
		return name, true
	case r.kind == refPorts:
		if hp := SplitHostPorts(word); hp.Host == old && hp.Ports != "" {
			return name + ":" + hp.Ports, true
		}
	case r.kind == refIPSet:
		op := ""
		if first, rest, ok := strings.Cut(word, " "); ok && (first == "add" || first == "remove") {
			op, word = first+" ", strings.TrimSpace(rest)
		}
		switch word {
		case old:
			return op + name, true
		case "host:" + old:
			return op + "host:" + name, true
		}
	}
	return "", false
}

func (f *File) rename(old, name string) (string, error) {
	if old == "" || name == "" {
		return "", refuse(EditInvalid, "a name is missing")
	}
	if old == name {
		return f.text, nil
	}
	var out []change
	found := false
	for _, r := range f.refs() {
		if r.key != nil && r.key.key == name {
			return "", refuse(EditTaken, "%s", name)
		}
		word, ok := r.renamed(old, name)
		switch {
		case !ok:
		case r.key != nil:
			found = true
			out = append(out, f.renameChanges(r.key, word)...)
		default:
			out = append(out, change{r.value.start, r.value.end, quote(word)})
		}
	}
	if !found {
		return "", refuse(EditNotFound, "%s is not defined", old)
	}
	return f.finish(out)
}

// Uses returns where a group, tag, host, IP set or posture is used, apart
// from its definition. If it is removed, these would name nothing.
//
//	for _, p := range f.Uses("tag:web") {
//		fmt.Println(f.Line(p))
//	}
func (f *File) Uses(name string) []Path {
	var out []Path
	for _, r := range f.refs() {
		if _, ok := r.renamed(name, name); ok && r.key == nil {
			out = append(out, r.path)
		}
	}
	return out
}

// UseCounts has len(f.Uses(name)) for every name that is used.
//
//	counts := f.UseCounts()
//	fmt.Println(counts["tag:web"])
func (f *File) UseCounts() map[string]int {
	out := map[string]int{}
	for _, r := range f.refs() {
		if r.key != nil {
			continue
		}
		word := r.value.text
		names := map[string]bool{word: true}
		if hp := SplitHostPorts(word); r.kind == refPorts && hp.Ports != "" {
			names[hp.Host] = true
		}
		if r.kind == refIPSet {
			if first, rest, ok := strings.Cut(word, " "); ok && (first == "add" || first == "remove") {
				word = strings.TrimSpace(rest)
			}
			names[word] = true
			names[strings.TrimPrefix(word, "host:")] = true
		}
		for name := range names {
			out[name]++
		}
	}
	return out
}

// MaxUndo is how many steps a draft can go back.
const MaxUndo = 50

// Draft is the text that is being edited, and the steps back and forward. All
// editors share it. It never changes: each step returns a new draft.
type Draft struct {
	Text string
	undo []string
	redo []string
}

// NewDraft starts with the server's version.
//
//	d := policy.NewDraft(text)
func NewDraft(text string) Draft { return Draft{Text: text} }

// Edit makes edits as one step. If they are refused, the draft stays as it is.
//
//	d, err = d.Edit(policy.Edit{Op: policy.EditRemove, Path: "/acls/3"})
func (d Draft) Edit(edits ...Edit) (Draft, error) {
	text, err := Apply(d.Text, edits...)
	if err != nil {
		return d, err
	}
	return d.Replace(text), nil
}

// Replace is for a text from the text editor. It can be broken. Like each
// edit, it can be undone.
//
//	d = d.Replace(typed)
func (d Draft) Replace(text string) Draft {
	if text == d.Text {
		return d
	}
	return Draft{Text: text, undo: pushStep(d.undo, d.Text)}
}

// CanUndo and CanRedo say if there is a step back or forward.
//
//	if d.CanUndo() { d = d.Undo() }
func (d Draft) CanUndo() bool { return len(d.undo) > 0 }

// CanRedo says if there is a step forward.
//
//	if d.CanRedo() { d = d.Redo() }
func (d Draft) CanRedo() bool { return len(d.redo) > 0 }

// Undo goes one step back, if there is one.
//
//	d = d.Undo()
func (d Draft) Undo() Draft {
	if !d.CanUndo() {
		return d
	}
	last := len(d.undo) - 1
	return Draft{Text: d.undo[last], undo: d.undo[:last:last], redo: pushStep(d.redo, d.Text)}
}

// Redo goes one step forward, if there is one.
//
//	d = d.Redo()
func (d Draft) Redo() Draft {
	if !d.CanRedo() {
		return d
	}
	last := len(d.redo) - 1
	return Draft{Text: d.redo[last], undo: pushStep(d.undo, d.Text), redo: d.redo[:last:last]}
}

func pushStep(steps []string, text string) []string {
	out := append(slices.Clone(steps), text)
	return out[max(0, len(out)-MaxUndo):]
}

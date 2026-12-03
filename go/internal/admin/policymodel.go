package admin

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The forms of the visual editor. What they can show and change is what
// package policy has a model and edits for. All of it is worked out from one
// text, so a path is never used with another one.

// formField is one field. It is a list, or only one text.
type formField struct {
	key      string
	list     bool
	required bool
	slot     policy.Slot
	options  []string
}

// form is one section. read returns its items.
type form struct {
	section             string // see AdminPolicyForm
	named, rules, only1 bool
	prefix              string
	fields              []formField
	read                func(m *policy.Model) []formItem
	// headscale: it has this section. Without it, only one that is there
	// anyway is shown.
	headscale bool
	relays    bool // see relayForm
}

// formItem is an item of any section. values are those of the fields.
type formItem struct {
	origin policy.Origin
	name   string
	values [][]string
}

func one(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

func listField(key string, required bool, slot policy.Slot) formField {
	return formField{key: key, list: true, required: required, slot: slot}
}

func oneField(key string, required bool, options ...string) formField {
	return formField{key: key, required: required, options: options}
}

const (
	valuesKey = "values" // of a definition
	valueKey  = "value"  // of an option
)

func namedForm(section policy.Section, prefix string, slot policy.Slot, headscale bool, read func(m *policy.Model) []policy.NamedList) form {
	return form{
		section: string(section), named: true, prefix: prefix, headscale: headscale,
		fields: []formField{listField(valuesKey, false, slot)},
		read:   func(m *policy.Model) []formItem { return namedItems(read(m)) },
	}
}

func namedItems(all []policy.NamedList) (out []formItem) {
	for _, l := range all {
		out = append(out, formItem{l.Origin, l.Name, [][]string{l.Values}})
	}
	return out
}

func approverForm(kind policy.ApproverKind, prefix string, read func(a *policy.AutoApprovers) []formItem) form {
	return form{
		section: string(policy.SectionAutoApprovers) + "/" + string(kind),
		named:   kind != policy.ApproveExitNode, only1: kind == policy.ApproveExitNode, prefix: prefix,
		fields:    []formField{listField(valuesKey, kind != policy.ApproveExitNode, policy.SlotApprover)},
		headscale: kind != policy.ApproveServices,
		read: func(m *policy.Model) []formItem {
			var out []formItem
			if m.AutoApprovers != nil {
				out = read(m.AutoApprovers)
				// The whole section is unclear then.
				if unclear := m.AutoApprovers.Origin.Issues; len(unclear) > 0 {
					for i := range out {
						out[i].origin.Issues = unclear
					}
				}
			}
			return out
		},
	}
}

// optionForm is a section with one value, and not with items.
func optionForm(section policy.Section, headscale bool, field formField, read func(m *policy.Model) []string) form {
	field.key = valueKey
	return form{
		section: string(section), only1: true, headscale: headscale, fields: []formField{field},
		read: func(m *policy.Model) []formItem {
			n := slices.IndexFunc(m.Sections, func(e policy.SectionEntry) bool { return e.Section == section })
			if n < 0 {
				return nil
			}
			return []formItem{{m.Sections[n].Origin, "", [][]string{read(m)}}}
		},
	}
}

func truth(on *bool) []string {
	if on == nil {
		return nil
	}
	return []string{strconv.FormatBool(*on)}
}

var booleans = oneField("", false, "true", "false")

// forms are in the order of Android's VisualSection.kt (c2224f4b).
var forms = []form{
	{
		section: string(policy.SectionACLs), rules: true, headscale: true,
		fields: []formField{
			oneField("action", true, "accept"), listField("src", true, policy.SlotACLSrc),
			listField("dst", true, policy.SlotACLDst), oneField("proto", false, "tcp", "udp", "icmp"),
			listField("srcPosture", false, policy.SlotPosture),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.ACLs {
				out = append(out, formItem{r.Origin, "", [][]string{one(r.Action), r.Src, r.Dst, one(r.Proto), r.SrcPosture}})
			}
			return out
		},
	},
	{
		section: string(policy.SectionGrants), rules: true, headscale: true,
		fields: []formField{
			listField("src", true, policy.SlotGrantSrc), listField("dst", true, policy.SlotGrantDst),
			listField("ip", false, ""), listField("via", false, policy.SlotGrantVia),
			listField("srcPosture", false, policy.SlotPosture),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.Grants {
				out = append(out, formItem{withApps(r.Origin, r.App), "", [][]string{r.Src, r.Dst, r.IP, r.Via, r.SrcPosture}})
			}
			return out
		},
	},
	{
		section: string(policy.SectionSSH), rules: true, headscale: true,
		fields: []formField{
			oneField("action", true, "accept", "check"), listField("src", true, policy.SlotSSHSrc),
			listField("dst", true, policy.SlotSSHDst), listField("users", true, policy.SlotSSHUser),
			oneField("checkPeriod", false, "always", "12h"), listField("acceptEnv", false, ""),
			listField("srcPosture", false, policy.SlotPosture),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.SSH {
				out = append(out, formItem{r.Origin, "", [][]string{
					one(r.Action), r.Src, r.Dst, r.Users, one(r.CheckPeriod), r.AcceptEnv, r.SrcPosture,
				}})
			}
			return out
		},
	},
	approverForm(policy.ApproveRoutes, "", func(a *policy.AutoApprovers) []formItem { return namedItems(a.Routes) }),
	approverForm(policy.ApproveExitNode, "", func(a *policy.AutoApprovers) []formItem {
		if a.ExitNode == nil && a.Origin.Editable() {
			return nil
		}
		return []formItem{{a.Origin, "", [][]string{a.ExitNode}}}
	}),
	approverForm(policy.ApproveServices, "svc:", func(a *policy.AutoApprovers) []formItem { return namedItems(a.Services) }),
	{
		section: string(policy.SectionTests), rules: true, headscale: true,
		fields: []formField{
			{key: "src", required: true, slot: policy.SlotTestSrc}, oneField("proto", false, "tcp", "udp", "icmp"),
			listField("accept", false, policy.SlotTestDst), listField("deny", false, policy.SlotTestDst),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.Tests {
				if r.PostureAttrs != "" {
					r.Origin.Extra = append(slices.Clone(r.Origin.Extra), "srcPostureAttrs")
				}
				out = append(out, formItem{r.Origin, "", [][]string{one(r.Src), one(r.Proto), r.Accept, r.Deny}})
			}
			return out
		},
	},
	{
		section: string(policy.SectionSSHTests), rules: true, headscale: true,
		fields: []formField{
			{key: "src", required: true, slot: policy.SlotSSHTestSrc}, listField("dst", true, policy.SlotSSHTestDst),
			listField("accept", false, policy.SlotSSHUser), listField("check", false, policy.SlotSSHUser),
			listField("deny", false, policy.SlotSSHUser),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.SSHTests {
				out = append(out, formItem{r.Origin, "", [][]string{one(r.Src), r.Dst, r.Accept, r.Check, r.Deny}})
			}
			return out
		},
	},
	namedForm(policy.SectionGroups, "group:", policy.SlotMember, true, func(m *policy.Model) []policy.NamedList { return m.Groups }),
	namedForm(policy.SectionTagOwners, "tag:", policy.SlotTagOwner, true, func(m *policy.Model) []policy.NamedList { return m.TagOwners }),
	{
		section: string(policy.SectionHosts), named: true, headscale: true,
		fields: []formField{oneField("address", true)},
		read: func(m *policy.Model) (out []formItem) {
			for _, h := range m.Hosts {
				out = append(out, formItem{h.Origin, h.Name, [][]string{one(h.Address)}})
			}
			return out
		},
	},
	namedForm(policy.SectionIPSets, "ipset:", "", false, func(m *policy.Model) []policy.NamedList { return m.IPSets }),
	{
		section: string(policy.SectionNodeAttrs), rules: true, headscale: true,
		fields: []formField{
			listField("target", true, policy.SlotNodeTarget), listField("attr", false, ""), listField("ipPool", false, ""),
		},
		read: func(m *policy.Model) (out []formItem) {
			for _, r := range m.NodeAttrs {
				out = append(out, formItem{withApps(r.Origin, r.App), "", [][]string{r.Target, r.Attr, r.IPPool}})
			}
			return out
		},
	},
	{
		section: string(policy.SectionPostures), named: true, prefix: "posture:",
		fields: []formField{listField(valuesKey, true, "")},
		read: func(m *policy.Model) (out []formItem) {
			for _, p := range m.Postures {
				out = append(out, formItem{p.Origin, p.Name, [][]string{p.Assertions}})
			}
			return out
		},
	},
	relayForm(),
	optionForm(policy.SectionDefaultPosture, false, listField("", false, policy.SlotPosture), func(m *policy.Model) []string {
		return m.DefaultPosture
	}),
	optionForm(policy.SectionRandomizePort, true, booleans, func(m *policy.Model) []string { return truth(m.RandomizePort) }),
	optionForm(policy.SectionDisableIPv4, true, booleans, func(m *policy.Model) []string { return truth(m.DisableIPv4) }),
	optionForm(policy.SectionCGNATRoute, false, oneField("", false, "mac-always", "mac-never"), func(m *policy.Model) []string {
		return one(m.CGNATRoute)
	}),
}

// withApps adds the field that the forms do not have.
func withApps(o policy.Origin, apps []policy.App) policy.Origin {
	if len(apps) > 0 {
		o.Extra = append(slices.Clone(o.Extra), "app")
	}
	return o
}

// key is the one in the policy.
func (f *form) key() string {
	key, _, _ := strings.Cut(f.section, "/")
	return key
}

func (c *Console) headscaleProfile(id string) (bool, error) {
	all, err := c.Profiles()
	if err != nil {
		return false, err
	}
	n := slices.IndexFunc(all.Profiles, func(q protocol.AdminProfile) bool { return q.ID == id })
	if n < 0 {
		return false, noProfile(id)
	}
	return all.Profiles[n].Kind == kindHeadscale, nil
}

// PolicyModel needs no secret, and asks nobody.
func (c *Console) PolicyModel(p protocol.AdminPolicyParams) (out protocol.AdminPolicyModel, err error) {
	headscale, err := c.headscaleProfile(p.Profile)
	if err != nil {
		return out, err
	}
	file, issue := parsePolicy(p.Text)
	if issue != nil {
		out.Issue = issue
		return out, nil
	}
	m := file.Model()
	out.Unclear = unclearSections(m)
	known, uses := map[string]bool{}, file.UseCounts()
	for i := range forms {
		f := &forms[i]
		items, others := f.items(file, m)
		known[f.key()] = true
		if headscale && !f.headscale && len(items)+others == 0 {
			continue
		}
		view := protocol.AdminPolicyForm{
			Section: f.section, Named: f.named, Rules: f.rules, Single: f.only1, Prefix: f.prefix,
			Fields: []protocol.AdminPolicyField{}, Others: others,
		}
		for _, field := range f.fields {
			view.Fields = append(view.Fields, field.view(headscale))
		}
		for _, item := range items {
			view.Items = append(view.Items, item.view(f, file, uses))
		}
		out.Forms = append(out.Forms, view)
	}
	// It is no form, but this says where its own page is, see PolicyDERP.
	known[string(policy.SectionDERPMap)] = true
	if !headscale || file.DERP().Line > 0 {
		out.Forms = append(out.Forms, protocol.AdminPolicyForm{Section: string(policy.SectionDERPMap), Fields: []protocol.AdminPolicyField{}})
	}
	templates, err := c.templateList()
	if err != nil {
		return protocol.AdminPolicyModel{}, err
	}
	if err := suggest(&out, templates, p.Text, headscale); err != nil {
		return protocol.AdminPolicyModel{}, err
	}
	for _, e := range m.Sections {
		if !known[string(e.Section)] {
			out.Rest = append(out.Rest, protocol.AdminPolicyOther{Key: clean(e.Key), Line: e.Origin.Line})
		}
	}
	if m.AutoApprovers != nil {
		for _, key := range m.AutoApprovers.Origin.Extra {
			path := policy.PathOf(policy.SectionAutoApprovers, key)
			out.Rest = append(out.Rest, protocol.AdminPolicyOther{Key: clean(string(path[1:])), Line: file.Line(path)})
		}
	}
	return out, nil
}

// unclearSections are those for which package policy refuses every edit.
func unclearSections(m *policy.Model) (out []string) {
	out = append(out, cleanAll(m.DuplicateSections)...)
	for _, e := range m.Sections {
		if e.Section == "" && policy.IsSection(e.Key) {
			out = append(out, clean(e.Key))
		}
	}
	return out
}

// items are those that the model has. others are the rest, for example of
// another type than the section should have.
func (f *form) items(file *policy.File, m *policy.Model) (items []formItem, others int) {
	items = f.read(m)
	if f.key() == string(policy.SectionAutoApprovers) || f.relays {
		return items, 0 // what is wrong is at the items, or in the form of all grants
	}
	if f.only1 {
		if len(items) > 0 && !file.HasKind(policy.Section(f.section)) {
			items[0].origin.Issues = append(slices.Clone(items[0].origin.Issues), policy.ShapeNotString)
		}
		return items, 0
	}
	return items, max(file.Count(policy.Section(f.section))-len(items), 0)
}

func (f *formField) view(headscale bool) protocol.AdminPolicyField {
	out := protocol.AdminPolicyField{
		Key: f.key, List: f.list, Required: f.required, Options: f.options,
		Autogroups: policy.SlotAutogroups(f.slot, headscale),
	}
	for _, kind := range policy.SlotKinds(f.slot, headscale) {
		out.Takes = append(out.Takes, string(kind))
	}
	return out
}

// path: the approvers of exit nodes have no origin of their own.
func (f *form) path(i *formItem) policy.Path {
	if f.only1 && f.key() != f.section {
		return policy.PathOf(f.key(), string(policy.ApproveExitNode))
	}
	return i.origin.Path
}

func (i *formItem) view(f *form, file *policy.File, uses map[string]int) protocol.AdminPolicyItem {
	path := f.path(i)
	out := protocol.AdminPolicyItem{Path: string(path), Line: file.Line(path), Name: i.name}
	if path == i.origin.Path {
		out.Note, out.Extra = i.origin.Note, cleanAll(i.origin.Extra)
	}
	if f.relays {
		out.Also, out.Extra = out.Extra, nil
	}
	for _, issue := range i.origin.Issues {
		out.Issues = append(out.Issues, string(issue))
	}
	for n, field := range f.fields {
		if len(i.values[n]) > 0 {
			out.Values = append(out.Values, protocol.AdminPolicyFieldValue{Key: field.key, Items: i.values[n]})
		}
	}
	if f.named && f.key() != string(policy.SectionAutoApprovers) {
		out.Uses = uses[i.name]
	}
	return out
}

// PolicyEdit only makes a text. The way to save it is a review.
func (c *Console) PolicyEdit(p protocol.AdminPolicyEditParams) (out protocol.AdminPolicyEdited, err error) {
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	headscale, err := c.headscaleProfile(p.Profile)
	if err != nil {
		return out, err
	}
	n := slices.IndexFunc(forms, func(f form) bool { return f.section == p.Section })
	if n < 0 {
		return out, bad(errors.New("this section can only be changed as text"))
	}
	text, path, err := (&forms[n]).edit(&p, headscale)
	return editedView(p.Text, text, path, err)
}

func refused(code policy.EditCode, detail string) error {
	return &policy.EditError{Code: code, Detail: clean(detail)}
}

// editMissing is a code of its own, see AdminPolicyEdited.
const editMissing policy.EditCode = "missing"

// editUntestable: Detail is the field that a test cannot check.
const editUntestable policy.EditCode = "untestable"

func (f *form) edit(p *protocol.AdminPolicyEditParams, headscale bool) (text, path string, err error) {
	file, err := policy.Parse(p.Text)
	if err != nil {
		return "", "", refused(policy.EditUnparsable, err.Error())
	}
	items, _ := f.items(file, file.Model())
	n := slices.IndexFunc(items, func(i formItem) bool { return string(f.path(&i)) == p.Path })
	adds := p.Op == protocol.AdminPolicyAdd
	switch {
	case adds && f.only1 && len(items) > 0:
		return "", "", refused(policy.EditTaken, f.section)
	case adds && f.named && slices.ContainsFunc(items, func(i formItem) bool { return i.name == p.Name }):
		return "", "", refused(policy.EditTaken, p.Name) // it would replace that one
	case f.named && (adds || p.Name != "") && isEmpty(strings.TrimPrefix(p.Name, f.prefix)):
		return "", "", refused(editMissing, "name")
	case f.named && p.Name != "" && (!strings.HasPrefix(p.Name, f.prefix) || strings.TrimSpace(p.Name) != p.Name):
		return "", "", refused(policy.EditInvalid, p.Name)
	case !adds && (p.Path == "" || n < 0):
		return "", "", refused(policy.EditNotFound, p.Path)
	case !adds && p.Op != protocol.AdminPolicyRemove && !items[n].origin.Editable():
		return "", "", refused(policy.EditWrongType, p.Path)
	}
	if f.relays && !adds {
		edits, path, done, err := relayEdit(&items[n], p)
		if err == nil && done {
			text, err = policy.Apply(p.Text, edits...)
		}
		if err != nil || done {
			return text, path, err
		}
	}
	at := policy.Path(p.Path)
	var edits []policy.Edit
	switch p.Op {
	case protocol.AdminPolicyAdd, protocol.AdminPolicyChangeOp:
		name := p.Name
		if !adds {
			name, path = items[n].name, p.Path
		}
		if edits, err = f.values(p, adds, name); err != nil {
			return "", "", err
		}
		if !adds && p.Comment != nil {
			if f.only1 || f.key() == string(policy.SectionAutoApprovers) {
				return "", "", refused(policy.EditInvalid, "comment")
			}
			edits = append(edits, policy.Edit{Op: policy.EditSetComment, Path: at, Comment: *p.Comment})
		}
		// The last one, because the path ends with the name.
		if !adds && p.Name != "" && p.Name != name {
			if !f.named || f.key() == string(policy.SectionAutoApprovers) {
				return "", "", refused(policy.EditInvalid, "name")
			}
			edits = append(edits, policy.Edit{Op: policy.EditRename, Name: name, NewName: p.Name})
			path = string(policy.PathOf(f.section, p.Name))
		}
	case protocol.AdminPolicyRemove:
		edits = []policy.Edit{{Op: policy.EditRemove, Path: at}}
	case protocol.AdminPolicyDuplicate:
		edits = []policy.Edit{{Op: policy.EditDuplicateRule, Path: at}}
	case protocol.AdminPolicyConvert:
		edits = []policy.Edit{{Op: policy.EditConvertACL, Path: at}}
	case protocol.AdminPolicyTest:
		fields, doubt := file.TestFrom(at, headscale)
		if doubt != "" {
			return "", "", refused(editUntestable, doubt)
		}
		edits = []policy.Edit{{Op: policy.EditAddRule, Section: policy.SectionTests, Fields: fields}}
		path = string(policy.PathOf(policy.SectionTests, file.Count(policy.SectionTests)))
	case protocol.AdminPolicyUp, protocol.AdminPolicyDown:
		edit, to := f.move(file, at, p.Op == protocol.AdminPolicyDown)
		edits, path = []policy.Edit{edit}, to
	}
	isRule := []string{
		protocol.AdminPolicyDuplicate, protocol.AdminPolicyConvert, protocol.AdminPolicyUp, protocol.AdminPolicyDown,
	}
	if len(edits) == 0 && p.Op != protocol.AdminPolicyChangeOp || slices.Contains(isRule, p.Op) && !f.rules {
		return "", "", refused(policy.EditInvalid, p.Op)
	}
	text, err = policy.Apply(p.Text, edits...)
	return text, path, err
}

// move passes one rule, or one heading between two rules.
func (f *form) move(file *policy.File, at policy.Path, down bool) (policy.Edit, string) {
	section := policy.Section(f.section)
	index, _ := strconv.Atoi(strings.TrimPrefix(string(at), "/"+f.section+"/")) // it is one of the items
	edit := policy.Edit{Op: policy.EditMoveRule, Section: section, From: index, To: index}
	last := file.Count(section) - 1
	switch {
	case down && index < last && file.Heading(policy.PathOf(section, index+1)) != "":
		edit.Below = true
	case down && index < last:
		edit.To = index + 1
	case !down && file.Heading(at) == "" && index > 0:
		edit.To, edit.Below = index-1, true
	}
	return edit, string(policy.PathOf(section, edit.To))
}

// values makes edits of the fields that were sent. Without one of them, and
// for an item that is not there yet, a required field has to be there.
func (f *form) values(p *protocol.AdminPolicyEditParams, adds bool, name string) ([]policy.Edit, error) {
	sent := map[string][]string{}
	for _, v := range p.Values {
		n := slices.IndexFunc(f.fields, func(field formField) bool { return field.key == v.Key })
		if n < 0 || !f.fields[n].list && len(v.Items) > 1 || slices.ContainsFunc(v.Items, isEmpty) {
			return nil, refused(policy.EditInvalid, v.Key)
		}
		sent[v.Key] = v.Items
	}
	for _, field := range f.fields {
		if items, ok := sent[field.key]; field.required && len(items) == 0 && (ok || adds) {
			return nil, refused(editMissing, field.key)
		}
	}
	if len(p.Values) == 0 && !adds {
		return nil, nil
	}
	section := policy.Section(f.section)
	items := sent[f.fields[0].key]
	switch {
	case f.relays && adds:
		return newRelays(p, sent)
	case f.rules, f.relays:
		edit := policy.Edit{Op: policy.EditUpdateRule, Path: policy.Path(p.Path)}
		if adds {
			edit = policy.Edit{Op: policy.EditAddRule, Section: section}
			if p.Comment != nil {
				edit.Comment = *p.Comment
			}
		}
		for _, field := range f.fields {
			if items, ok := sent[field.key]; ok && (len(items) > 0 || !adds) {
				edit.Fields = append(edit.Fields, policy.RuleField{Key: field.key, Value: rawValue(field.list, items)})
			}
		}
		return []policy.Edit{edit}, nil
	case f.key() == string(policy.SectionAutoApprovers):
		kind := policy.ApproverKind(strings.TrimPrefix(f.section, f.key()+"/"))
		return []policy.Edit{{Op: policy.EditSetApprovers, Kind: kind, Name: name, Values: items}}, nil
	case f.only1:
		value := rawValue(f.fields[0].list, items)
		if !f.fields[0].list && len(items) == 1 && slices.Equal(f.fields[0].options, booleans.options) {
			if !slices.Contains(booleans.options, items[0]) {
				return nil, refused(policy.EditInvalid, items[0])
			}
			value = json.RawMessage(items[0])
		}
		return []policy.Edit{{Op: policy.EditSetOption, Section: section, Value: value}}, nil
	case section == policy.SectionHosts:
		edits := []policy.Edit{{Op: policy.EditPutHost, Name: name, Address: items[0]}}
		return f.withComment(edits, p, adds, name), nil
	}
	edits := []policy.Edit{{Op: policy.EditPutNamed, Section: section, Name: name, Values: items}}
	return f.withComment(edits, p, adds, name), nil
}

// withComment is for a new definition. A rule has its own way.
func (f *form) withComment(edits []policy.Edit, p *protocol.AdminPolicyEditParams, adds bool, name string) []policy.Edit {
	if adds && p.Comment != nil && !isEmpty(*p.Comment) {
		edits = append(edits, policy.Edit{Op: policy.EditSetComment, Path: policy.PathOf(f.section, name), Comment: *p.Comment})
	}
	return edits
}

func isEmpty(s string) bool { return strings.TrimSpace(s) == "" }

// rawValue is absent if there is nothing.
func rawValue(list bool, items []string) json.RawMessage {
	var value any = items
	switch {
	case len(items) == 0:
		return nil
	case !list:
		value = items[0]
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil // strings can always be written
	}
	return raw
}

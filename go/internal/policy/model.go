package policy

// The policy as the visual editor shows it (F136). The reading rules are those
// of Android's PolicyModel.kt (c2224f4b).

import (
	"slices"
	"strings"
)

// Section is a part of the policy file, as the documentation spells it.
type Section string

const (
	SectionGroups          Section = "groups"
	SectionTagOwners       Section = "tagOwners"
	SectionHosts           Section = "hosts"
	SectionIPSets          Section = "ipsets"
	SectionPostures        Section = "postures"
	SectionDefaultPosture  Section = "defaultSrcPosture"
	SectionAutoApprovers   Section = "autoApprovers"
	SectionACLs            Section = "acls"
	SectionGrants          Section = "grants"
	SectionSSH             Section = "ssh"
	SectionNodeAttrs       Section = "nodeAttrs"
	SectionTests           Section = "tests"
	SectionSSHTests        Section = "sshTests"
	SectionDERPMap         Section = "derpMap"
	SectionRandomizePort   Section = "randomizeClientPort"
	SectionDisableIPv4     Section = "disableIPv4"
	SectionCGNATRoute      Section = "OneCGNATRoute"
	SectionExternalTailnet Section = "externalTailnets"
	SectionAttrConfig      Section = "attrConfig"
)

// sectionKinds says which kind of value each section has.
var sectionKinds = map[Section]kind{
	SectionGroups: kindObject, SectionTagOwners: kindObject, SectionHosts: kindObject,
	SectionIPSets: kindObject, SectionPostures: kindObject, SectionDefaultPosture: kindList,
	SectionAutoApprovers: kindObject, SectionACLs: kindList, SectionGrants: kindList,
	SectionSSH: kindList, SectionNodeAttrs: kindList, SectionTests: kindList,
	SectionSSHTests: kindList, SectionDERPMap: kindObject, SectionRandomizePort: kindBool,
	SectionDisableIPv4: kindBool, SectionCGNATRoute: kindString,
	SectionExternalTailnet: kindObject, SectionAttrConfig: kindObject,
}

// ruleKeys are the fields of a rule that this package understands.
var ruleKeys = map[Section][]string{
	SectionACLs:      {"action", "src", "dst", "proto", "srcPosture"},
	SectionGrants:    {"src", "dst", "ip", "app", "via", "srcPosture"},
	SectionSSH:       {"action", "src", "dst", "users", "checkPeriod", "acceptEnv", "srcPosture"},
	SectionNodeAttrs: {"target", "attr", "app", "ipPool"},
	SectionTests:     {"src", "proto", "accept", "deny", "srcPostureAttrs"},
	SectionSSHTests:  {"src", "dst", "accept", "check", "deny"},
}

// legacyKeys say the same as a newer field.
var legacyKeys = map[Section][]string{
	SectionACLs:  {"users", "ports"}, // src and dst
	SectionTests: {"allow"},          // accept
}

// sectionOf finds a section whose key can be in another case, as Go's decoder
// would take it. exact says if it is spelled as documented.
func sectionOf(key string) (s Section, exact bool) {
	for known := range sectionKinds {
		if strings.EqualFold(string(known), key) {
			return known, string(known) == key
		}
	}
	return "", false
}

// Shape says why the visual editor only shows something: it would have to
// guess what it means.
type Shape string

const (
	ShapeNotList   Shape = "not_a_list"
	ShapeNotString Shape = "not_a_string" // also in a list
	ShapeNotObject Shape = "not_an_object"
	// A field is there twice. Only the last one counts.
	ShapeDuplicate Shape = "duplicate_key"
	// "Action" instead of "action". Tailscale accepts that.
	ShapeOddCase Shape = "odd_case"
	// An old field that says the same as a newer one.
	ShapeLegacy Shape = "legacy_field"
)

// Origin says where an element is and what is written around it. Extra are
// the fields that this package does not know. They stay in the file.
type Origin struct {
	Path     Path     `json:"path"`
	Line     int      `json:"line"`
	Note     string   `json:"note,omitempty"`
	Heading  string   `json:"heading,omitempty"`
	Trailing string   `json:"trailing,omitempty"`
	Extra    []string `json:"extra,omitempty"`
	Issues   []Shape  `json:"issues,omitempty"`
}

// Editable says if the visual editor may change the element.
//
//	if rule.Origin.Editable() { /* offer the form */ }
func (o *Origin) Editable() bool { return len(o.Issues) == 0 }

func (o *Origin) add(s Shape) {
	if !slices.Contains(o.Issues, s) {
		o.Issues = append(o.Issues, s)
	}
}

type (
	// NamedList is a group, a tag's owners, an IP set, or the approvers of a
	// route or service.
	NamedList struct {
		Origin Origin   `json:"origin"`
		Name   string   `json:"name"`
		Values []string `json:"values"`
	}
	Host struct {
		Origin  Origin `json:"origin"`
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	// Posture can also be written as an object with a field "assertions".
	Posture struct {
		Origin     Origin   `json:"origin"`
		Name       string   `json:"name"`
		Assertions []string `json:"assertions"`
		ObjectForm bool     `json:"objectForm,omitempty"`
	}
	// App is a capability of a grant or a device attribute, and its
	// parameters as they are written.
	App struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	}
	ACL struct {
		Origin     Origin   `json:"origin"`
		Action     string   `json:"action"`
		Src        []string `json:"src"`
		Dst        []string `json:"dst"`
		Proto      string   `json:"proto,omitempty"`
		SrcPosture []string `json:"srcPosture,omitempty"`
	}
	Grant struct {
		Origin     Origin   `json:"origin"`
		Src        []string `json:"src"`
		Dst        []string `json:"dst"`
		IP         []string `json:"ip,omitempty"`
		App        []App    `json:"app,omitempty"`
		Via        []string `json:"via,omitempty"`
		SrcPosture []string `json:"srcPosture,omitempty"`
	}
	SSH struct {
		Origin      Origin   `json:"origin"`
		Action      string   `json:"action"`
		Src         []string `json:"src"`
		Dst         []string `json:"dst"`
		Users       []string `json:"users"`
		CheckPeriod string   `json:"checkPeriod,omitempty"`
		AcceptEnv   []string `json:"acceptEnv,omitempty"`
		SrcPosture  []string `json:"srcPosture,omitempty"`
	}
	NodeAttr struct {
		Origin Origin   `json:"origin"`
		Target []string `json:"target"`
		Attr   []string `json:"attr,omitempty"`
		App    []App    `json:"app,omitempty"`
		IPPool []string `json:"ipPool,omitempty"`
	}
	AutoApprovers struct {
		Origin   Origin      `json:"origin"`
		Routes   []NamedList `json:"routes,omitempty"`
		ExitNode []string    `json:"exitNode,omitempty"`
		Services []NamedList `json:"services,omitempty"`
	}
	Test struct {
		Origin Origin   `json:"origin"`
		Src    string   `json:"src"`
		Proto  string   `json:"proto,omitempty"`
		Accept []string `json:"accept,omitempty"`
		Deny   []string `json:"deny,omitempty"`
		// As it is written.
		PostureAttrs string `json:"postureAttrs,omitempty"`
	}
	SSHTest struct {
		Origin Origin   `json:"origin"`
		Src    string   `json:"src"`
		Dst    []string `json:"dst"`
		Accept []string `json:"accept,omitempty"`
		Check  []string `json:"check,omitempty"`
		Deny   []string `json:"deny,omitempty"`
	}
	ExternalTailnet struct {
		Origin Origin `json:"origin"`
		Alias  string `json:"alias"`
	}
	// SectionEntry is a section of the file. Section is empty if it is not
	// known. Then it stays as it is.
	SectionEntry struct {
		Origin  Origin  `json:"origin"`
		Key     string  `json:"key"`
		Section Section `json:"section,omitempty"`
	}
)

// Model is a policy that can be shown. It is never written back: edits change
// the text, so what the model does not understand cannot get lost.
type Model struct {
	Sections         []SectionEntry    `json:"sections"`
	Groups           []NamedList       `json:"groups,omitempty"`
	TagOwners        []NamedList       `json:"tagOwners,omitempty"`
	Hosts            []Host            `json:"hosts,omitempty"`
	IPSets           []NamedList       `json:"ipsets,omitempty"`
	Postures         []Posture         `json:"postures,omitempty"`
	DefaultPosture   []string          `json:"defaultSrcPosture,omitempty"`
	AutoApprovers    *AutoApprovers    `json:"autoApprovers,omitempty"`
	ACLs             []ACL             `json:"acls,omitempty"`
	Grants           []Grant           `json:"grants,omitempty"`
	SSH              []SSH             `json:"ssh,omitempty"`
	NodeAttrs        []NodeAttr        `json:"nodeAttrs,omitempty"`
	Tests            []Test            `json:"tests,omitempty"`
	SSHTests         []SSHTest         `json:"sshTests,omitempty"`
	ExternalTailnets []ExternalTailnet `json:"externalTailnets,omitempty"`
	RandomizePort    *bool             `json:"randomizeClientPort,omitempty"`
	DisableIPv4      *bool             `json:"disableIPv4,omitempty"`
	CGNATRoute       string            `json:"oneCGNATRoute,omitempty"`
	// Sections that are there more than once. The visual editor changes
	// nothing until the user corrects that.
	DuplicateSections []string `json:"duplicateSections,omitempty"`
}

// names are what the file defines.
type names struct {
	groups, tags, hosts, ipsets, postures, external map[string]bool
}

func (m *Model) names() *names {
	lists := func(l []NamedList) map[string]bool {
		out := map[string]bool{}
		for i := range l {
			out[l[i].Name] = true
		}
		return out
	}
	n := &names{
		groups: lists(m.Groups), tags: lists(m.TagOwners), ipsets: lists(m.IPSets),
		hosts: map[string]bool{}, postures: map[string]bool{}, external: map[string]bool{},
	}
	for i := range m.Hosts {
		n.hosts[m.Hosts[i].Name] = true
	}
	for i := range m.Postures {
		n.postures[m.Postures[i].Name] = true
	}
	for i := range m.ExternalTailnets {
		n.external[m.ExternalTailnets[i].Alias] = true
	}
	return n
}

// Model reads what the visual editor shows.
//
//	for _, rule := range f.Model().ACLs {
//		fmt.Println(rule.Origin.Line, rule.Src, rule.Dst)
//	}
func (f *File) Model() *Model {
	truth := func(s Section) *bool {
		v := f.section(s)
		if v == nil || v.kind != kindBool {
			return nil
		}
		on := v.text == "true"
		return &on
	}
	m := &Model{
		DuplicateSections: f.root.duplicateKeys(),
		RandomizePort:     truth(SectionRandomizePort),
		DisableIPv4:       truth(SectionDisableIPv4),
		CGNATRoute:        text(f.section(SectionCGNATRoute), &Origin{}),
	}
	for i := range f.root.members {
		key := f.root.members[i].key
		e := SectionEntry{Key: key, Origin: f.origin(PathOf(key), f.root, i, nil, nil)}
		if s, exact := sectionOf(key); exact {
			e.Section = s
		}
		m.Sections = append(m.Sections, e)
	}
	m.Groups = f.namedLists(PathOf(SectionGroups))
	m.TagOwners = f.namedLists(PathOf(SectionTagOwners))
	m.IPSets = f.namedLists(PathOf(SectionIPSets))
	f.eachField(PathOf(SectionHosts), func(o Origin, name string, v *node) {
		m.Hosts = append(m.Hosts, Host{Name: name, Address: text(v, &o), Origin: o})
	})
	for i := range m.Hosts {
		if m.Hosts[i].Address == "" {
			m.Hosts[i].Origin.add(ShapeNotString)
		}
	}
	f.eachField(PathOf(SectionPostures), func(o Origin, name string, v *node) {
		p := Posture{Name: name}
		if v.kind == kindObject {
			p.ObjectForm = true
			for i := range v.members {
				if key := v.members[i].key; key != "assertions" && key != "onFailure" {
					o.Extra = append(o.Extra, key)
				}
			}
			v = v.field("assertions")
		}
		p.Assertions = texts(v, &o)
		p.Origin = o
		m.Postures = append(m.Postures, p)
	})
	m.DefaultPosture = texts(f.section(SectionDefaultPosture), &Origin{})
	m.AutoApprovers = f.autoApprovers()
	f.eachRule(SectionACLs, func(o Origin, r *node) {
		a := ACL{
			Action: text(r.field("action"), &o), Src: texts(r.field("src"), &o), Dst: texts(r.field("dst"), &o),
			Proto: text(r.field("proto"), &o), SrcPosture: texts(r.field("srcPosture"), &o),
		}
		a.Origin = o
		m.ACLs = append(m.ACLs, a)
	})
	f.eachRule(SectionGrants, func(o Origin, r *node) {
		g := Grant{
			Src: texts(r.field("src"), &o), Dst: texts(r.field("dst"), &o), IP: texts(r.field("ip"), &o),
			App: f.apps(r.field("app"), &o), Via: texts(r.field("via"), &o), SrcPosture: texts(r.field("srcPosture"), &o),
		}
		g.Origin = o
		m.Grants = append(m.Grants, g)
	})
	f.eachRule(SectionSSH, func(o Origin, r *node) {
		s := SSH{
			Action: text(r.field("action"), &o), Src: texts(r.field("src"), &o), Dst: texts(r.field("dst"), &o),
			Users: texts(r.field("users"), &o), CheckPeriod: text(r.field("checkPeriod"), &o),
			AcceptEnv: texts(r.field("acceptEnv"), &o), SrcPosture: texts(r.field("srcPosture"), &o),
		}
		s.Origin = o
		m.SSH = append(m.SSH, s)
	})
	f.eachRule(SectionNodeAttrs, func(o Origin, r *node) {
		a := NodeAttr{
			Target: texts(r.field("target"), &o), Attr: texts(r.field("attr"), &o),
			App: f.apps(r.field("app"), &o), IPPool: texts(r.field("ipPool"), &o),
		}
		a.Origin = o
		m.NodeAttrs = append(m.NodeAttrs, a)
	})
	f.eachRule(SectionTests, func(o Origin, r *node) {
		t := Test{
			Src: text(r.field("src"), &o), Proto: text(r.field("proto"), &o),
			Accept: texts(r.field("accept"), &o), Deny: texts(r.field("deny"), &o),
		}
		if v := r.field("srcPostureAttrs"); v != nil {
			t.PostureAttrs = f.text[v.start:v.end]
		}
		t.Origin = o
		m.Tests = append(m.Tests, t)
	})
	f.eachRule(SectionSSHTests, func(o Origin, r *node) {
		t := SSHTest{
			Src: text(r.field("src"), &o), Dst: texts(r.field("dst"), &o), Accept: texts(r.field("accept"), &o),
			Check: texts(r.field("check"), &o), Deny: texts(r.field("deny"), &o),
		}
		t.Origin = o
		m.SSHTests = append(m.SSHTests, t)
	})
	f.eachField(PathOf(SectionExternalTailnet), func(o Origin, name string, v *node) {
		if v.kind != kindObject {
			o.add(ShapeNotObject)
		}
		m.ExternalTailnets = append(m.ExternalTailnets, ExternalTailnet{Origin: o, Alias: name})
	})
	return m
}

func (f *File) section(s Section) *node { return f.root.field(string(s)) }

// origin describes a member. known and legacy are the fields that it can
// have. They are nil if it is not a rule.
func (f *File) origin(p Path, c *node, i int, known, legacy []string) Origin {
	m := &c.members[i]
	cm := f.commentsOf(c, i)
	o := Origin{Path: p, Line: f.lines.line(m.start()), Note: cm.note, Heading: cm.header, Trailing: cm.trailing}
	if known == nil || m.value.kind != kindObject {
		return o
	}
	if len(m.value.duplicateKeys()) > 0 {
		o.add(ShapeDuplicate)
	}
	for j := range m.value.members {
		key := m.value.members[j].key
		if slices.Contains(known, key) || slices.Contains(o.Extra, key) {
			continue
		}
		o.Extra = append(o.Extra, key)
		odd := func(k string) bool { return strings.EqualFold(k, key) }
		if slices.ContainsFunc(legacy, odd) {
			o.add(ShapeLegacy)
		}
		if slices.ContainsFunc(known, odd) {
			o.add(ShapeOddCase)
		}
	}
	return o
}

// eachRule calls fn for each object in a list section. Anything else in it is
// left out here. Lint reports it, and nothing is decided with such a list.
func (f *File) eachRule(s Section, fn func(Origin, *node)) {
	list := f.section(s)
	if list == nil || list.kind != kindList {
		return
	}
	for i := range list.members {
		if v := list.members[i].value; v.kind == kindObject {
			fn(f.origin(PathOf(s, i), list, i, ruleKeys[s], legacyKeys[s]), v)
		}
	}
}

// eachField calls fn for each field of an object.
func (f *File) eachField(p Path, fn func(o Origin, name string, v *node)) {
	c := f.at(p)
	if c == nil || c.kind != kindObject {
		return
	}
	twice := c.duplicateKeys()
	for i := range c.members {
		name := c.members[i].key
		o := f.origin(p.join(name), c, i, nil, nil)
		if slices.Contains(twice, name) {
			o.add(ShapeDuplicate)
		}
		fn(o, name, c.members[i].value)
	}
}

func (f *File) namedLists(p Path) []NamedList {
	var out []NamedList
	f.eachField(p, func(o Origin, name string, v *node) {
		l := NamedList{Name: name, Values: texts(v, &o)}
		if v.kind != kindList {
			o.add(ShapeNotList)
		}
		l.Origin = o
		out = append(out, l)
	})
	return out
}

func (f *File) autoApprovers() *AutoApprovers {
	i := f.root.indexOf(string(SectionAutoApprovers))
	if i < 0 {
		return nil
	}
	p := PathOf(SectionAutoApprovers)
	v := f.root.members[i].value
	a := &AutoApprovers{Origin: f.origin(p, f.root, i, []string{"routes", "exitNode", "services"}, nil)}
	if v.kind != kindObject {
		a.Origin.add(ShapeNotObject)
		return a
	}
	for _, key := range []string{"routes", "services"} {
		if o := v.field(key); o != nil && o.kind != kindObject {
			a.Origin.add(ShapeNotObject)
		}
	}
	a.Routes = f.namedLists(p.join("routes"))
	a.ExitNode = texts(v.field("exitNode"), &a.Origin)
	a.Services = f.namedLists(p.join("services"))
	return a
}

func (f *File) apps(v *node, o *Origin) []App {
	if v == nil {
		return nil
	}
	if v.kind != kindObject {
		o.add(ShapeNotObject)
		return nil
	}
	out := make([]App, len(v.members))
	for i := range v.members {
		m := &v.members[i]
		out[i] = App{Name: m.key, Source: f.text[m.value.start:m.value.end]}
	}
	return out
}

// texts reads a list of strings. One string is a list of one, as the server
// takes it, and null is an empty list.
func texts(v *node, o *Origin) []string {
	switch {
	case v == nil || v.kind == kindNull:
		return nil
	case v.kind == kindString:
		return []string{v.text}
	case v.kind != kindList:
		o.add(ShapeNotList)
		return nil
	}
	out := make([]string, 0, len(v.members))
	for i := range v.members {
		if item := v.members[i].value; item.kind == kindString {
			out = append(out, item.text)
		} else {
			o.add(ShapeNotString)
		}
	}
	return out
}

func text(v *node, o *Origin) string {
	switch {
	case v == nil:
		return ""
	case v.kind != kindString:
		o.add(ShapeNotString)
		return ""
	}
	return v.text
}

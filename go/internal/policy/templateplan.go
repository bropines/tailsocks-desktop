package policy

// What a template would do to a policy. The rules are those of Android's
// TemplateEngine.kt, AccessCoverage.kt and PeerRelays.kt (c2224f4b).

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TemplateIssueKind says why a template cannot be applied yet.
type TemplateIssueKind string

const (
	TemplateMissing        TemplateIssueKind = "missing"   // Param has no value
	TemplateBadValue       TemplateIssueKind = "bad_value" // Param does not take Value
	TemplateSelfNoOwner    TemplateIssueKind = "self_without_owner"
	TemplateNotOnHeadscale TemplateIssueKind = "not_on_headscale"
	// A host in the policy already has another address: Existing, not Value.
	TemplateConflict   TemplateIssueKind = "conflict"
	TemplateUnwritable TemplateIssueKind = "unwritable" // why is in Value
	TemplateUnreadable TemplateIssueKind = "unreadable" // the policy
	TemplateNothing    TemplateIssueKind = "nothing_to_add"
)

// TemplateIssue is why a template cannot be applied yet.
type TemplateIssue struct {
	Kind     TemplateIssueKind `json:"kind"`
	Param    string            `json:"param,omitempty"`
	Value    string            `json:"value,omitempty"`
	Existing string            `json:"existing,omitempty"`
}

// RelayProblem says why a device takes no part in peer relays.
type RelayProblem string

const (
	RelayCannot RelayProblem = "cannot_relay" // phones and TVs
	RelayTooOld RelayProblem = "too_old"      // before 1.86
	RelayShared RelayProblem = "shared"       // from another tailnet
)

// RelayNote is a device that takes no part in peer relays.
type RelayNote struct {
	DeviceID string       `json:"deviceId"`
	Problem  RelayProblem `json:"problem"`
}

// CheckResult says if a check of the template holds. Paths are what it found.
type CheckResult struct {
	ID     string      `json:"id"`
	Holds  bool        `json:"holds"`
	Note   LocalText   `json:"note,omitempty"`
	Paths  []Path      `json:"paths,omitempty"`
	Relays []RelayNote `json:"relays,omitempty"`
	Broad  []string    `json:"broad,omitempty"` // clients that are too many devices
}

// TemplatePlan is what a template would do. It changes nothing: the page shows
// the difference and then makes the Edits, like any others. The only things
// they change in the policy are lists, where they add items. If there are
// Issues, Edits, Text and Diff are empty.
type TemplatePlan struct {
	TemplateID string          `json:"templateId"`
	Issues     []TemplateIssue `json:"issues,omitempty"`
	Checks     []CheckResult   `json:"checks,omitempty"`
	Edits      []Edit          `json:"edits,omitempty"`
	Text       string          `json:"text,omitempty"` // what the edits make of the policy
	Diff       *Diff           `json:"diff,omitempty"`
	// How many items the policy already has.
	Kept int `json:"kept,omitempty"`
}

// Ready says if the template can be applied.
//
//	if plan.Ready() { /* show plan.Diff, and ask */ }
func (p *TemplatePlan) Ready() bool { return len(p.Issues) == 0 }

// Plan works out what the template adds to a policy. Comments that it writes
// are in the language, or else in English.
//
//	plan := t.Plan(draft.Text, values, tailnet, "ru")
//	if plan.Ready() {
//		draft, err = draft.Edit(plan.Edits...) // after showing plan.Diff
//	}
func (t *Template) Plan(text string, values map[string]ParamValue, tailnet *Tailnet, language string) TemplatePlan {
	out := TemplatePlan{TemplateID: t.ID}
	p, ok := newPlanner(t, text, values, tailnet)
	if !ok {
		out.Issues = []TemplateIssue{{Kind: TemplateUnreadable}}
		return out
	}
	p.language = language
	if p.headscale && t.Headscale.Supported == HeadscaleNone {
		p.issue(TemplateIssue{Kind: TemplateNotOnHeadscale})
	}
	for i := range t.Params {
		p.checkValue(&t.Params[i])
	}
	p.runChecks()
	for _, block := range t.blocks {
		p.block(block)
	}
	if p.b.err != nil {
		p.issue(TemplateIssue{Kind: TemplateUnwritable, Value: clip(p.b.err.Error(), maxText)})
	}
	if len(p.edits) == 0 && len(p.issues) == 0 {
		p.issue(TemplateIssue{Kind: TemplateNothing})
	}
	out.Issues, out.Checks, out.Kept = p.issues, p.checks, p.kept
	if !out.Ready() {
		return out
	}
	result, err := Apply(text, p.edits...)
	if err == nil {
		out.Diff, err = Compare(text, result)
	}
	if err != nil {
		out.Issues = []TemplateIssue{{Kind: TemplateUnwritable, Value: clip(err.Error(), maxText)}}
		return out
	}
	out.Edits, out.Text = p.edits, result
	return out
}

// Suggested says if a page of the visual editor offers the template in a
// slot. See TemplateSuggestion. It uses the form's defaults.
//
//	if t.Suggested("access", "empty", draft.Text, tailnet) { /* show it */ }
func (t *Template) Suggested(page, slot, text string, tailnet *Tailnet) bool {
	p, ok := newPlanner(t, text, t.Defaults(), tailnet)
	if !ok || (p.headscale && t.Headscale.Supported == HeadscaleNone) {
		return false
	}
	p.runChecks()
	return slices.ContainsFunc(t.Suggest, func(s TemplateSuggestion) bool {
		return s.Page == page && s.Slot == slot && p.holds(s.When)
	})
}

type planner struct {
	t         *Template
	b         *bindings
	file      *File
	model     *Model
	ev        *evaluator
	headscale bool
	language  string
	// Where new access rules go: to acls or grants.
	access  Section
	present map[Section]map[string]bool // the meanings of items

	issues []TemplateIssue
	checks []CheckResult
	edits  []Edit
	kept   int
}

func newPlanner(t *Template, text string, values map[string]ParamValue, tailnet *Tailnet) (*planner, bool) {
	f, issue := parse(text)
	if issue != nil {
		return nil, false
	}
	if tailnet == nil {
		tailnet = &Tailnet{}
	}
	p := &planner{
		t: t, b: &bindings{t: t, values: values}, file: f, model: f.Model(),
		ev: newEvaluator(text, tailnet), headscale: tailnet.Headscale,
		present: map[Section]map[string]bool{},
	}
	p.access = p.model.NewAccessSection(p.headscale)
	return p, true
}

// NewAccessSection says where a new access rule goes: to where the file has
// more of them. If that is the same, it is grants, or acls for Headscale,
// because older versions of it have no grants.
//
//	section := f.Model().NewAccessSection(false)
func (m *Model) NewAccessSection(headscale bool) Section {
	switch {
	case len(m.ACLs) > len(m.Grants):
		return SectionACLs
	case len(m.Grants) > len(m.ACLs):
		return SectionGrants
	case headscale:
		return SectionACLs
	}
	return SectionGrants
}

func (p *planner) issue(i TemplateIssue) {
	if !slices.Contains(p.issues, i) {
		p.issues = append(p.issues, i)
	}
}

func (p *planner) checkValue(param *TemplateParam) {
	if param.Kind == ParamBool {
		return
	}
	items := p.b.values[param.ID].Items
	if param.Required && len(items) == 0 {
		p.issue(TemplateIssue{Kind: TemplateMissing, Param: param.ID})
	}
	for i, item := range items {
		if !valueOK(param, item) || (i > 0 && !param.Multi) {
			p.issue(TemplateIssue{Kind: TemplateBadValue, Param: param.ID, Value: clip(item, maxText)})
		}
	}
}

var (
	loginFormat    = regexp.MustCompile(`^[^\s@]+@[^\s@]*$`)
	durationFormat = regexp.MustCompile(`^(\d+h)?(\d+m)?(\d+s)?$`)
)

// valueOK does not judge selectors. The form's own picker does that, as in
// Android, and the server does too.
func valueOK(p *TemplateParam, s string) bool {
	if isBlank(s) || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxParamValue || strings.ContainsFunc(s, unicode.IsControl) {
		return false
	}
	switch p.Kind {
	case ParamPort:
		return checkPorts(s) == ProblemNone
	case ParamHost:
		return isAddress(s)
	case ParamCIDR:
		return isPrefix(s)
	case ParamChoice:
		return slices.ContainsFunc(p.Options, func(o ParamOption) bool { return o.Value == s })
	case ParamText:
		switch p.Format {
		case "name":
			return genericName.MatchString(s)
		case "tag-name":
			return tagName.MatchString(s)
		case "login":
			return loginFormat.MatchString(s)
		case "duration":
			return durationFormat.MatchString(s)
		}
	}
	return true
}

// holds evaluates a condition. None always holds.
func (p *planner) holds(when string) bool {
	if when == "" {
		return true
	}
	c, err := parseCondition(when)
	if err != nil {
		p.b.fail("%w", err)
		return false
	}
	return c.eval(p.fact)
}

func (p *planner) fact(name string) bool {
	what, rest, _ := strings.Cut(name, ":")
	switch what {
	case "headscale":
		return p.headscale
	case "tailscale":
		return !p.headscale
	case "style":
		return rest == string(p.access)
	case "param":
		id, want, hasWant := strings.Cut(rest, "=")
		if hasWant {
			return slices.Contains(p.b.words(id), want)
		}
		return p.b.isSet(id)
	case "check":
		return slices.ContainsFunc(p.checks, func(c CheckResult) bool { return c.ID == rest && c.Holds })
	}
	return false
}

func (p *planner) runChecks() {
	for i := range p.t.Checks {
		k := &p.t.Checks[i]
		r := CheckResult{ID: k.ID, Note: k.Note}
		switch k.Kind {
		case "access-open":
			p.checkOpen(k, &r)
		case "grant-app":
			name := p.b.textFor(k.Cap)
			for j := range p.model.Grants {
				g := &p.model.Grants[j]
				if slices.ContainsFunc(g.App, func(a App) bool { return a.Name == name }) {
					r.Paths = append(r.Paths, g.Origin.Path)
				}
			}
			r.Holds = len(r.Paths) > 0
		case "node-attr":
			p.checkAttrs(k, &r)
		case "relay-devices":
			p.checkRelays(k, &r)
		}
		p.checks = append(p.checks, r)
	}
}

func (p *planner) checkOpen(k *TemplateCheck, r *CheckResult) {
	var ports PortSet
	for _, entry := range p.b.strings(k.Ports) {
		for _, spec := range splitPorts(entry) {
			set, ok := parsePorts(spec)
			if !ok {
				return
			}
			ports = ports.plus(set)
		}
	}
	r.Paths, r.Holds = p.openedBy(p.b.strings(k.Src), p.b.strings(k.Dst), ports, p.b.textFor(k.Proto))
}

func (p *planner) checkAttrs(k *TemplateCheck, r *CheckResult) {
	attrs := p.b.strings(k.Attrs)
	var found []string
	for i := range p.model.NodeAttrs {
		rule := &p.model.NodeAttrs[i]
		if slices.ContainsFunc(rule.Attr, func(a string) bool { return slices.Contains(attrs, a) }) {
			r.Paths = append(r.Paths, rule.Origin.Path)
			found = append(found, rule.Attr...)
		}
	}
	r.Holds = len(attrs) > 0 && len(missingFrom(found, attrs)) == 0
}

func (p *planner) checkRelays(k *TemplateCheck, r *CheckResult) {
	r.Relays, r.Broad = p.ev.relaysCheck(p.b.strings(k.Clients), p.b.strings(k.Relays))
	r.Holds = len(r.Relays)+len(r.Broad) > 0
}

func clientProblem(d *Device) RelayProblem {
	switch {
	case d.Shared:
		return RelayShared
	case tooOldForRelays(d.ClientVersion):
		return RelayTooOld
	}
	return ""
}

func relayProblem(d *Device) RelayProblem {
	if os := strings.ToLower(d.OS); !d.Shared && (os == "android" || os == "ios" || os == "tvos") {
		return RelayCannot
	}
	return clientProblem(d)
}

// tooOldForRelays does not judge a version that it cannot read.
func tooOldForRelays(version string) bool {
	version, _, _ = strings.Cut(version, "-")
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (major < 1 || (major == 1 && minor < 86))
}

func (p *planner) block(block value) {
	if !p.holds(block.get("when").text) {
		return
	}
	for _, f := range block.fields {
		switch {
		case slices.Contains(arraySections, f.key):
			for _, item := range f.value.items {
				if p.holds(item.get("when").text) {
					p.item(f.key, item)
				}
			}
		case f.key == string(SectionHosts):
			p.hosts(f.value)
		case f.key == string(SectionAutoApprovers):
			p.approvers(f.value)
		case slices.Contains(objectSections, f.key):
			p.lists(Section(f.key), f.value)
		}
	}
}

func (p *planner) item(section string, item value) {
	comment := p.comment(item.get("comment"))
	switch {
	case section == "access":
		p.accessRule(item, comment)
	case item.get("generate").kind != valueAbsent:
		if test, ok := p.pairTest(item); ok {
			p.add(SectionTests, test, comment)
		}
	default:
		var fields []field
		for _, f := range item.fields {
			if f.key != "when" && f.key != "comment" {
				fields = append(fields, f)
			}
		}
		p.add(Section(section), p.b.expand(object(fields...)), comment)
	}
}

func (p *planner) comment(v value) string {
	c := v.get(p.language)
	if c.kind != valueString {
		c = v.get("en")
	}
	return p.b.textFor(c.text)
}

// add adds a rule, unless the policy or this plan already has it.
func (p *planner) add(s Section, rule value, comment string) {
	if p.present[s] == nil {
		p.present[s] = map[string]bool{}
		for _, r := range p.file.rulesOf(s) {
			p.present[s][meaning(r.value)] = true
		}
	}
	n, _, issue := parseAny(rule.source())
	if issue != nil {
		p.b.fail("%w", issue)
		return
	}
	if m := meaning(n); p.present[s][m] {
		p.kept++
		return
	} else {
		p.present[s][m] = true
	}
	e := Edit{Op: EditAddRule, Section: s, Comment: comment}
	for _, f := range rule.fields {
		e.Fields = append(e.Fields, RuleField{Key: f.key, Value: json.RawMessage(f.value.source())})
	}
	p.edits = append(p.edits, e)
}

// accessRule writes a neutral rule in the way that the file uses. With via it
// is always a grant.
func (p *planner) accessRule(item value, comment string) {
	src, dst := p.b.list(item.get("src")), p.b.list(item.get("dst"))
	if len(src) == 0 || len(dst) == 0 {
		return
	}
	var ports []string
	for _, entry := range p.b.list(item.get("ports")) {
		ports = append(ports, missingFrom(ports, splitPorts(entry))...)
	}
	if len(ports) == 0 || slices.Contains(ports, "*") {
		ports = []string{"*"}
	}
	proto := p.b.textFor(item.get("proto").text)
	via, posture := p.b.list(item.get("via")), p.b.list(item.get("srcPosture"))
	if slices.Contains(dst, "autogroup:self") {
		for _, s := range sourcesWithoutOwner(src) {
			p.issue(TemplateIssue{Kind: TemplateSelfNoOwner, Value: clip(s, maxText)})
		}
	}
	if p.access == SectionACLs && len(via) == 0 {
		targets := make([]string, len(dst))
		for i, d := range dst {
			targets[i] = d + ":" + strings.Join(ports, ",")
		}
		p.add(SectionACLs, object(
			field{"action", str("accept")}, field{"src", strs(src)}, field{"dst", strs(targets)},
			field{"proto", strOrAbsent(proto)}, field{"srcPosture", strsOrAbsent(posture)},
		), comment)
		return
	}
	ip := slices.Clone(ports)
	if proto != "" {
		for i := range ip {
			ip[i] = proto + ":" + ip[i]
		}
	}
	p.add(SectionGrants, object(
		field{"src", strs(src)}, field{"dst", strs(dst)}, field{"ip", strs(ip)},
		field{"via", strsOrAbsent(via)}, field{"srcPosture", strsOrAbsent(posture)},
	), comment)
}

// pairTest makes the test that guards a new path: from the first source that
// a test can name to the first such destination. Both must have devices, if
// that is known, because Headscale refuses the test otherwise.
func (p *planner) pairTest(item value) (value, bool) {
	port := p.b.textFor(item.get("port").text)
	if _, ok := parsePort(port); !ok {
		return value{}, false
	}
	usable := func(list []string) []string {
		return slices.DeleteFunc(list, func(s string) bool {
			k := KindOf(s, nil)
			if k != SelectUser && k != SelectGroup && k != SelectTag {
				return true
			}
			if len(p.ev.tailnet.Devices) == 0 {
				return false
			}
			ids, ok := p.ev.devicesOf(s, "", true)
			return ok && len(ids) == 0
		})
	}
	src, dst := usable(p.b.list(item.get("src"))), usable(p.b.list(item.get("dst")))
	if len(src) == 0 || len(dst) == 0 {
		return value{}, false
	}
	target := dst[0] + ":" + port
	if slices.ContainsFunc(p.model.Tests, func(t Test) bool { return t.Src == src[0] && slices.Contains(t.Accept, target) }) {
		return value{}, false
	}
	return object(
		field{"src", str(src[0])}, field{"proto", strOrAbsent(p.b.textFor(item.get("proto").text))},
		field{"accept", strs([]string{target})},
	), true
}

// key expands a key. It is empty if a placeholder in it has nothing.
func (p *planner) key(s string) string {
	for _, found := range findPlaceholders(s) {
		if len(p.b.words(found.id)) == 0 {
			return ""
		}
	}
	return p.b.textFor(s)
}

func (p *planner) hosts(v value) {
	for _, f := range v.fields {
		name, address := p.key(f.key), p.b.valueFor(f.value.text).text
		if name == "" || address == "" {
			continue
		}
		i := slices.IndexFunc(p.model.Hosts, func(h Host) bool { return h.Name == name })
		switch {
		case i < 0:
			p.edits = append(p.edits, Edit{Op: EditPutHost, Name: name, Address: address})
		case p.model.Hosts[i].Address == address:
			p.kept++
		default:
			p.issue(TemplateIssue{
				Kind: TemplateConflict, Param: clip(name, maxText), Value: clip(address, maxText),
				Existing: clip(p.model.Hosts[i].Address, maxText),
			})
		}
	}
}

func (p *planner) approvers(v value) {
	a := p.model.AutoApprovers
	if a == nil {
		a = &AutoApprovers{}
	}
	add := func(k ApproverKind, name string, want, have []string) {
		switch {
		case len(want) == 0:
		case len(missingFrom(have, want)) == 0:
			p.kept++
		default:
			p.edits = append(p.edits, Edit{Op: EditExtendApprovers, Kind: k, Name: name, Values: want})
		}
	}
	for _, f := range v.fields {
		k, have := ApproverKind(f.key), a.Services
		switch k {
		case ApproveExitNode:
			add(k, "", p.b.list(f.value), a.ExitNode)
			continue
		case ApproveRoutes:
			have = a.Routes
		}
		for _, entry := range f.value.fields {
			if name := p.key(entry.key); name != "" {
				values, _ := findList(have, name)
				add(k, name, p.b.list(entry.value), values)
			}
		}
	}
}

func findList(list []NamedList, name string) ([]string, bool) {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Name == name {
			return list[i].Values, true
		}
	}
	return nil, false
}

func (p *planner) lists(s Section, v value) {
	for _, f := range v.fields {
		name := p.key(f.key)
		if name == "" {
			continue
		}
		var have []string
		found := false
		switch s {
		case SectionGroups:
			have, found = findList(p.model.Groups, name)
		case SectionTagOwners:
			have, found = findList(p.model.TagOwners, name)
		case SectionIPSets:
			have, found = findList(p.model.IPSets, name)
		case SectionPostures:
			for i := range p.model.Postures {
				if p.model.Postures[i].Name == name {
					have, found = p.model.Postures[i].Assertions, true
				}
			}
		}
		want := p.b.list(f.value)
		if found && len(missingFrom(have, want)) == 0 {
			p.kept++
			continue
		}
		p.edits = append(p.edits, Edit{Op: EditExtendNamed, Section: s, Name: name, Values: missingFrom(nil, want)})
	}
}

// openedBy returns the rules that already let each source reach each
// destination on all ports. A rule only counts if it is completely understood
// and has no other condition. Android does not look at defaultSrcPosture,
// which is one.
func (p *planner) openedBy(src, dst []string, ports PortSet, proto string) ([]Path, bool) {
	if len(src) == 0 || len(dst) == 0 || len(ports) == 0 || len(p.ev.doubts) > 0 || p.ev.defaultPosture {
		return nil, false
	}
	var out []Path
	for _, a := range src {
		for _, b := range dst {
			path, ok := p.opening(a, b, ports, proto)
			if !ok {
				return nil, false
			}
			if !slices.Contains(out, path) {
				out = append(out, path)
			}
		}
	}
	return out, true
}

func (p *planner) opening(a, b string, ports PortSet, proto string) (Path, bool) {
	covers := func(word string) bool { return p.covers(word, a) }
	for i := range p.model.ACLs {
		r := &p.model.ACLs[i]
		if understood(&r.Origin, r.Src, r.Dst).answer == Yes && len(r.SrcPosture) == 0 &&
			protoCovers(r.Proto, proto) && slices.ContainsFunc(r.Src, covers) &&
			slices.ContainsFunc(r.Dst, func(d string) bool {
				hp := SplitHostPorts(d)
				return portsCover(hp.Ports, ports) && p.reaches(hp.Host, a, b)
			}) {
			return r.Origin.Path, true
		}
	}
	for i := range p.model.Grants {
		r := &p.model.Grants[i]
		if understood(&r.Origin, r.Src, r.Dst).answer == Yes && len(r.Via)+len(r.SrcPosture) == 0 &&
			slices.ContainsFunc(r.IP, func(entry string) bool {
				name, spec := splitIP(entry)
				return protoCovers(name, proto) && portsCover(spec, ports)
			}) && slices.ContainsFunc(r.Src, covers) &&
			slices.ContainsFunc(r.Dst, func(d string) bool { return p.reaches(d, a, b) }) {
			return r.Origin.Path, true
		}
	}
	return "", false
}

// protoCovers: a rule without a protocol is for TCP, UDP and ICMP, and that is
// also what is wanted if none is named. Android takes it as every protocol.
func protoCovers(rule, want string) bool {
	if want == "" {
		return rule == ""
	}
	w, ok := protocol(want)
	return ok && matchProto(rule, w).answer == Yes
}

func portsCover(spec string, want PortSet) bool {
	set, ok := parsePorts(spec)
	return ok && len(want.minus(set)) == 0
}

// reaches says if a rule's destination has all the devices of b, where its
// source has a.
func (p *planner) reaches(host, a, b string) bool {
	if host == "*" {
		return true
	}
	if b != "autogroup:self" {
		return p.covers(host, b)
	}
	k := KindOf(a, nil)
	isPerson := a == "autogroup:member" || k == SelectUser || k == SelectGroup
	return host == b || (isPerson && p.covers(host, a))
}

// covers says if a selector has all the devices that another one stands for.
func (p *planner) covers(rule, x string) bool {
	if rule == x || rule == "*" {
		return true
	}
	k := KindOf(x, nil)
	switch {
	case rule == "autogroup:member":
		return k == SelectUser || k == SelectGroup
	case rule == "autogroup:tagged":
		return k == SelectTag
	case strings.HasPrefix(rule, "user:*@"):
		return k == SelectUser && strings.HasSuffix(strings.ToLower(x), strings.ToLower(strings.TrimPrefix(rule, "user:*")))
	case KindOf(rule, nil) != SelectGroup:
		return false
	}
	members, ok := findList(p.model.Groups, rule)
	holds := func(user string) bool {
		return slices.ContainsFunc(members, func(m string) bool { return strings.EqualFold(m, user) })
	}
	if !ok || k == SelectUser {
		return ok && holds(x)
	}
	others, ok := findList(p.model.Groups, x)
	return k == SelectGroup && ok && len(others) > 0 &&
		!slices.ContainsFunc(others, func(user string) bool { return !holds(user) })
}

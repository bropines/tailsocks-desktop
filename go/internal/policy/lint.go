package policy

// Lint checks what can be checked without the server. It uses the checks of
// Android's SelectorRules.kt, Definitions.kt, PortPresets.kt, KnownAttrs.kt and
// KnownCaps.kt (c2224f4b), which show them on the fields of its forms. Android
// has no severities, and does not look for duplicate or unused parts.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Severity says how bad a finding is.
type Severity string

const (
	// As far as is known, the server refuses the policy.
	SeverityError Severity = "error"
	// The server may take it, but it is probably not what was meant.
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
)

// LintCode says what is wrong.
type LintCode string

const (
	LintSelector         LintCode = "selector" // see Problem
	LintBadName          LintCode = "bad_name"
	LintBadAddress       LintCode = "bad_address"
	LintBadProtocol      LintCode = "bad_protocol"
	LintBadAction        LintCode = "bad_action"
	LintBadPeriod        LintCode = "bad_period"
	LintMissingField     LintCode = "missing_field"
	LintWrongType        LintCode = "wrong_type"
	LintDuplicateSection LintCode = "duplicate_section" // only the last counts, Headscale refuses it
	LintDuplicateKey     LintCode = "duplicate_key"     // the same
	LintOddCase          LintCode = "odd_case"          // the visual editor does not change it
	LintUnknownSection   LintCode = "unknown_section"
	LintUnknownField     LintCode = "unknown_field"
	LintLegacyField      LintCode = "legacy_field"     // deprecated
	LintLegacyAutogroup  LintCode = "legacy_autogroup" // autogroup:members
	LintDuplicateRule    LintCode = "duplicate_rule"
	LintDuplicateValue   LintCode = "duplicate_value"
	LintUnused           LintCode = "unused"
	LintUnownedTag       LintCode = "unowned_tag" // a device has it, but tagOwners does not
	LintMixed            LintCode = "mixed"       // both acls and grants
	LintNoAccessRules    LintCode = "no_access_rules"
	LintNotOnHeadscale   LintCode = "not_on_headscale"
	LintNoEffect         LintCode = "no_effect" // Headscale ignores it
)

// Finding is something to look at. Detail has the policy's own words.
type Finding struct {
	Severity Severity `json:"severity"`
	Code     LintCode `json:"code"`
	Problem  Problem  `json:"problem,omitempty"` // only for LintSelector
	Path     Path     `json:"path,omitempty"`
	Line     int      `json:"line,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

// maxFindings limits the result. The first ones are enough to start with.
const maxFindings = 500

// Lint checks the policy for Tailscale or Headscale. With the devices it also
// knows the tags in use. Without them it cannot say that a tag is unused. More
// says that there are more findings. Having none does not mean that the server
// accepts the policy. Only its own validation says that.
//
// Android does not know which version of Headscale has what, so neither does
// this. Grants, for example, are missing in older ones.
//
//	findings, more := f.Lint(tailnet)
func (f *File) Lint(t *Tailnet) (findings []Finding, more bool) {
	if t == nil {
		t = &Tailnet{}
	}
	m := f.Model()
	l := &linter{file: f, model: m, names: m.names(), tailnet: t}
	l.shapes()
	l.definitions()
	l.rules()
	l.duplicates()
	l.unused()
	l.headscale()
	slices.SortStableFunc(l.out, func(a, b Finding) int { return a.Line - b.Line })
	if len(l.out) > maxFindings {
		return l.out[:maxFindings], true
	}
	return l.out, false
}

type linter struct {
	file    *File
	model   *Model
	names   *names
	tailnet *Tailnet
	out     []Finding
}

func (l *linter) add(s Severity, code LintCode, p Path, detail string) {
	l.out = append(l.out, Finding{Severity: s, Code: code, Path: p, Line: l.file.Line(p), Detail: clip(detail, maxText)})
}

// problem adds a finding if there is one.
func (l *linter) problem(p Problem, at Path, word string) {
	switch p {
	case ProblemNone:
		return
	case ProblemUnknownAutogroup:
		if word == "autogroup:members" || strings.HasPrefix(word, "autogroup:members:") {
			l.add(SeverityWarning, LintLegacyAutogroup, at, word)
			return
		}
	}
	s := SeverityError
	if p == ProblemUnknownAutogroup || p == ProblemUnknownForm {
		s = SeverityWarning // It can be newer than this list.
	}
	l.add(s, LintSelector, at, word)
	l.out[len(l.out)-1].Problem = p
}

// selectors checks a field of a rule, or a list.
func (l *linter) selectors(at Path, words []string, slot Slot) {
	l.each(at, words, func(word string) Problem {
		return checkSelector(word, slot, l.names, l.tailnet.Headscale)
	})
}

func (l *linter) each(at Path, words []string, check func(string) Problem) {
	inList := false
	if n := l.file.at(at); n != nil {
		// Other values in the list would move the indexes.
		inList = n.kind == kindList && len(n.members) == len(words)
	}
	seen := map[string]bool{}
	for i, word := range words {
		p := at
		if inList {
			p = at.index(i)
		}
		l.problem(check(word), p, word)
		if seen[word] {
			l.add(SeverityWarning, LintDuplicateValue, p, word)
		}
		seen[word] = true
	}
}

func (l *linter) shapes() {
	duplicates := SeverityWarning
	if l.tailnet.Headscale {
		duplicates = SeverityError
	}
	for _, key := range l.file.root.duplicateKeys() {
		l.add(duplicates, LintDuplicateSection, PathOf(key), key)
	}
	for i := range l.file.root.members {
		m := &l.file.root.members[i]
		p := PathOf(m.key)
		s, exact := sectionOf(m.key)
		switch {
		case s == "":
			l.add(SeverityInfo, LintUnknownSection, p, m.key)
			continue
		case !exact:
			l.add(SeverityWarning, LintOddCase, p, m.key)
			continue
		case m.value.kind != sectionKinds[s] && m.value.kind != kindNull:
			l.add(SeverityError, LintWrongType, p, m.key)
		}
		if slices.Contains(ruleSections, s) && m.value.kind == kindList {
			for j := range m.value.members {
				if m.value.members[j].value.kind != kindObject {
					l.add(SeverityError, LintWrongType, p.index(j), m.key)
				}
			}
		}
	}
	for _, o := range l.model.origins() {
		for _, shape := range o.Issues {
			switch shape {
			case ShapeDuplicate:
				l.add(duplicates, LintDuplicateKey, o.Path, "")
			case ShapeOddCase:
				l.add(SeverityWarning, LintOddCase, o.Path, "")
			case ShapeLegacy:
				l.add(SeverityWarning, LintLegacyField, o.Path, "")
			default:
				l.add(SeverityError, LintWrongType, o.Path, string(shape))
			}
		}
		for _, key := range o.Extra {
			if o.Editable() {
				l.add(SeverityInfo, LintUnknownField, o.Path.join(key), key)
			}
		}
	}
	if l.file.section(SectionACLs) == nil && l.file.section(SectionGrants) == nil {
		l.add(SeverityWarning, LintNoAccessRules, "", "")
	}
	if len(l.model.ACLs) > 0 && len(l.model.Grants) > 0 {
		l.add(SeverityInfo, LintMixed, PathOf(SectionGrants), "")
	}
}

// origins returns all rules and definitions.
func (m *Model) origins() []*Origin {
	var out []*Origin
	lists := func(list []NamedList) {
		for i := range list {
			out = append(out, &list[i].Origin)
		}
	}
	lists(m.Groups)
	lists(m.TagOwners)
	lists(m.IPSets)
	for i := range m.Hosts {
		out = append(out, &m.Hosts[i].Origin)
	}
	for i := range m.Postures {
		out = append(out, &m.Postures[i].Origin)
	}
	if a := m.AutoApprovers; a != nil {
		out = append(out, &a.Origin)
		lists(a.Routes)
		lists(a.Services)
	}
	for i := range m.ACLs {
		out = append(out, &m.ACLs[i].Origin)
	}
	for i := range m.Grants {
		out = append(out, &m.Grants[i].Origin)
	}
	for i := range m.SSH {
		out = append(out, &m.SSH[i].Origin)
	}
	for i := range m.NodeAttrs {
		out = append(out, &m.NodeAttrs[i].Origin)
	}
	for i := range m.Tests {
		out = append(out, &m.Tests[i].Origin)
	}
	for i := range m.SSHTests {
		out = append(out, &m.SSHTests[i].Origin)
	}
	return out
}

func (l *linter) definitions() {
	m := l.model
	name := func(s Section, o *Origin, n string) {
		if !nameOK(s, n) {
			l.add(SeverityError, LintBadName, o.Path, n)
		}
	}
	for i := range m.Groups {
		g := &m.Groups[i]
		name(SectionGroups, &g.Origin, g.Name)
		l.selectors(g.Origin.Path, g.Values, SlotMember)
	}
	for i := range m.TagOwners {
		t := &m.TagOwners[i]
		name(SectionTagOwners, &t.Origin, t.Name)
		l.selectors(t.Origin.Path, t.Values, SlotTagOwner)
	}
	for i := range m.Hosts {
		h := &m.Hosts[i]
		name(SectionHosts, &h.Origin, h.Name)
		if h.Origin.Editable() && !isAddress(h.Address) && !isPrefix(h.Address) {
			l.add(SeverityError, LintBadAddress, h.Origin.Path, h.Address)
		}
	}
	for i := range m.IPSets {
		s := &m.IPSets[i]
		name(SectionIPSets, &s.Origin, s.Name)
		l.each(s.Origin.Path, s.Values, func(word string) Problem { return l.ipSetTarget(word, s.Name) })
	}
	for i := range m.Postures {
		name(SectionPostures, &m.Postures[i].Origin, m.Postures[i].Name)
	}
	l.selectors(PathOf(SectionDefaultPosture), m.DefaultPosture, SlotPosture)
	if a := m.AutoApprovers; a != nil {
		for i := range a.Routes {
			r := &a.Routes[i]
			if !isPrefix(r.Name) {
				l.add(SeverityError, LintBadAddress, r.Origin.Path, r.Name)
			}
			l.selectors(r.Origin.Path, r.Values, SlotApprover)
		}
		for i := range a.Services {
			s := &a.Services[i]
			if rest, ok := strings.CutPrefix(s.Name, "svc:"); !ok || !serviceName.MatchString(rest) {
				l.add(SeverityError, LintBadName, s.Origin.Path, s.Name)
			}
			l.selectors(s.Origin.Path, s.Values, SlotApprover)
		}
		l.selectors(PathOf(SectionAutoApprovers, "exitNode"), a.ExitNode, SlotApprover)
	}
}

// ipSetTarget checks "add 10.0.0.0/8", "remove host:nas" or "ipset:other".
func (l *linter) ipSetTarget(word, self string) Problem {
	target := strings.TrimSpace(word)
	if op, rest, ok := strings.Cut(target, " "); ok && (op == "add" || op == "remove") {
		target = strings.TrimSpace(rest)
	}
	host, isHost := strings.CutPrefix(target, "host:")
	switch k := KindOf(target, nil); {
	case target == "":
		return ProblemEmpty
	case isHost && !l.names.hosts[host], k == SelectIPSet && !l.names.ipsets[target]:
		return ProblemUndefined
	case target == self:
		return ProblemNotAllowedHere
	case isHost, k == SelectIPSet, k == SelectIP, k == SelectCIDR, k == SelectIPRange:
		return ProblemNone
	}
	return ProblemUnknownForm
}

func (l *linter) rules() {
	m, headscale := l.model, l.tailnet.Headscale
	// A field that could not be read was already reported.
	missing := func(o *Origin, key string, isMissing bool) {
		if isMissing && o.Editable() {
			l.add(SeverityError, LintMissingField, o.Path, key)
		}
	}
	proto := func(o *Origin, s string) {
		if _, ok := protocol(s); s != "" && !ok {
			l.add(SeverityError, LintBadProtocol, o.Path.join("proto"), s)
		}
	}
	for i := range m.ACLs {
		r := &m.ACLs[i]
		p := r.Origin.Path
		missing(&r.Origin, "src", len(r.Src) == 0)
		missing(&r.Origin, "dst", len(r.Dst) == 0)
		if r.Action != "accept" && r.Origin.Editable() {
			l.add(SeverityError, LintBadAction, p, r.Action)
		}
		proto(&r.Origin, r.Proto)
		l.selectors(p.join("src"), r.Src, SlotACLSrc)
		l.selectors(p.join("srcPosture"), r.SrcPosture, SlotPosture)
		l.each(p.join("dst"), r.Dst, func(w string) Problem { return checkACLDestination(w, l.names, headscale) })
		l.selfWithoutOwner(p, r.Src, r.Dst)
	}
	for i := range m.Grants {
		r := &m.Grants[i]
		p := r.Origin.Path
		missing(&r.Origin, "src", len(r.Src) == 0)
		missing(&r.Origin, "dst", len(r.Dst) == 0)
		missing(&r.Origin, "ip", len(r.IP)+len(r.App) == 0)
		l.selectors(p.join("src"), r.Src, SlotGrantSrc)
		l.selectors(p.join("dst"), r.Dst, SlotGrantDst)
		l.selectors(p.join("via"), r.Via, SlotGrantVia)
		l.selectors(p.join("srcPosture"), r.SrcPosture, SlotPosture)
		l.each(p.join("ip"), r.IP, checkIP)
		l.selfWithoutOwner(p, r.Src, r.Dst)
	}
	for i := range m.SSH {
		r := &m.SSH[i]
		p := r.Origin.Path
		missing(&r.Origin, "src", len(r.Src) == 0)
		missing(&r.Origin, "dst", len(r.Dst) == 0)
		missing(&r.Origin, "users", len(r.Users) == 0)
		if r.Action != "accept" && r.Action != "check" && r.Origin.Editable() {
			l.add(SeverityError, LintBadAction, p, r.Action)
		}
		if r.CheckPeriod != "" && (!periodOK(r.CheckPeriod) || (headscale && r.Action != "check")) {
			l.add(SeverityError, LintBadPeriod, p.join("checkPeriod"), r.CheckPeriod)
		}
		l.selectors(p.join("src"), r.Src, SlotSSHSrc)
		l.selectors(p.join("dst"), r.Dst, SlotSSHDst)
		l.selectors(p.join("users"), r.Users, SlotSSHUser)
		l.selectors(p.join("srcPosture"), r.SrcPosture, SlotPosture)
	}
	for i := range m.NodeAttrs {
		r := &m.NodeAttrs[i]
		missing(&r.Origin, "target", len(r.Target) == 0)
		l.selectors(r.Origin.Path.join("target"), r.Target, SlotNodeTarget)
	}
	for i := range m.Tests {
		r := &m.Tests[i]
		p := r.Origin.Path
		missing(&r.Origin, "src", r.Src == "")
		if r.Src != "" {
			l.selectors(p.join("src"), []string{r.Src}, SlotTestSrc)
		}
		proto(&r.Origin, r.Proto)
		check := func(w string) Problem { return checkTestDestination(w, l.names, headscale) }
		l.each(p.join("accept"), r.Accept, check)
		l.each(p.join("deny"), r.Deny, check)
	}
	for i := range m.SSHTests {
		r := &m.SSHTests[i]
		p := r.Origin.Path
		missing(&r.Origin, "src", r.Src == "")
		missing(&r.Origin, "dst", len(r.Dst) == 0)
		if r.Src != "" {
			l.selectors(p.join("src"), []string{r.Src}, SlotSSHTestSrc)
		}
		l.selectors(p.join("dst"), r.Dst, SlotSSHTestDst)
	}
}

// selfWithoutOwner: a device with tags belongs to nobody, so it has no "own
// devices".
func (l *linter) selfWithoutOwner(p Path, src, dst []string) {
	for _, d := range dst {
		if SplitHostPorts(d).Host != "autogroup:self" {
			continue
		}
		for _, s := range sourcesWithoutOwner(src) {
			l.problem(ProblemNotAllowedHere, p.join("src"), s)
		}
		return
	}
}

func sourcesWithoutOwner(src []string) []string {
	var out []string
	for _, s := range src {
		if s == "autogroup:tagged" || KindOf(s, nil) == SelectTag {
			out = append(out, s)
		}
	}
	return out
}

func (l *linter) duplicates() {
	for _, s := range ruleSections {
		seen := map[string]bool{}
		for _, r := range l.file.rulesOf(s) {
			m := ignoreOrder(r.value)
			if seen[m] {
				l.add(SeverityWarning, LintDuplicateRule, r.path, "")
			}
			seen[m] = true
		}
	}
}

func (l *linter) unused() {
	used := map[string]bool{}
	for _, r := range l.file.refs() {
		if r.key != nil {
			continue
		}
		word := r.value.text
		used[word] = true
		switch r.kind {
		case refPorts:
			used[SplitHostPorts(word).Host] = true
		case refIPSet:
			if _, rest, ok := strings.Cut(word, " "); ok {
				word = strings.TrimSpace(rest)
			}
			used[word] = true
			used[strings.TrimPrefix(word, "host:")] = true
		}
	}
	name := func(o *Origin, n string) {
		if !used[n] {
			l.add(SeverityInfo, LintUnused, o.Path, n)
		}
	}
	m := l.model
	for i := range m.Groups {
		name(&m.Groups[i].Origin, m.Groups[i].Name)
	}
	for i := range m.Hosts {
		name(&m.Hosts[i].Origin, m.Hosts[i].Name)
	}
	for i := range m.IPSets {
		name(&m.IPSets[i].Origin, m.IPSets[i].Name)
	}
	for i := range m.Postures {
		name(&m.Postures[i].Origin, m.Postures[i].Name)
	}
	if l.tailnet.Devices == nil {
		return // A device can have a tag that no rule uses.
	}
	var missing []string
	for i := range l.tailnet.Devices {
		d := &l.tailnet.Devices[i]
		for _, tag := range d.Tags {
			used[tag] = true
			if !d.Shared && !l.names.tags[tag] && !slices.Contains(missing, tag) {
				missing = append(missing, tag)
			}
		}
	}
	for i := range m.TagOwners {
		name(&m.TagOwners[i].Origin, m.TagOwners[i].Name)
	}
	for _, tag := range missing {
		l.add(SeverityWarning, LintUnownedTag, PathOf(SectionTagOwners), tag)
	}
}

// headscaleApps are the capabilities of tailscale.com that Headscale takes in
// a grant. Those of other domains it passes on.
var headscaleApps = []string{
	relayCap, driveCap, "tailscale.com/cap/kubernetes", "tailscale.com/cap/tsidp",
	"tailscale.com/cap/webui", "tailscale.com/cap/secrets",
}

func (l *linter) headscale() {
	if !l.tailnet.Headscale {
		return
	}
	for _, s := range []Section{SectionIPSets, SectionPostures, SectionDefaultPosture} {
		if l.file.section(s) != nil {
			l.add(SeverityError, LintNotOnHeadscale, PathOf(s), string(s))
		}
	}
	if l.file.section(SectionDERPMap) != nil {
		// Headscale has its relays in its own configuration.
		l.add(SeverityWarning, LintNotOnHeadscale, PathOf(SectionDERPMap), string(SectionDERPMap))
	}
	for i := range l.model.Grants {
		g := &l.model.Grants[i]
		for _, a := range g.App {
			if strings.Contains(a.Name, "://") || (strings.HasPrefix(a.Name, "tailscale.com/") && !slices.Contains(headscaleApps, a.Name)) {
				l.add(SeverityError, LintNotOnHeadscale, g.Origin.Path.join("app").join(a.Name), a.Name)
			}
		}
	}
	for i := range l.model.NodeAttrs {
		a := &l.model.NodeAttrs[i]
		for _, attr := range a.Attr {
			switch attr {
			case "funnel":
				l.add(SeverityError, LintNotOnHeadscale, a.Origin.Path.join("attr"), attr)
			case "disable-cache-network-maps":
				l.add(SeverityInfo, LintNoEffect, a.Origin.Path.join("attr"), attr)
			}
		}
		if len(a.App) > 0 {
			l.add(SeverityError, LintNotOnHeadscale, a.Origin.Path.join("app"), "app")
		}
		if len(a.IPPool) > 0 {
			l.add(SeverityError, LintNotOnHeadscale, a.Origin.Path.join("ipPool"), "ipPool")
		}
	}
}

var (
	lineHint  = regexp.MustCompile(`(?i)\bline\s+(\d{1,7})`)
	namedWord = regexp.MustCompile(`(?:autogroup|group|tag|ipset|posture|svc):[A-Za-z0-9._@*-]+|[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]*`)
)

// Locate finds what a message from the server is about, the most likely
// first: what is on the lines it names, and then what uses or defines a name
// in it. It returns nothing if the message says neither. (PolicyLocator.kt.)
//
//	for _, p := range f.Locate("line 12, column 3: invalid src") {
//		fmt.Println(p, f.Line(p))
//	}
func (f *File) Locate(message string) []Path {
	message = message[:min(len(message), 10_000)]
	var out []Path
	add := func(p Path) {
		if p = elementOf(p); p != "" && len(out) < maxAnswers && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, m := range lineHint.FindAllStringSubmatch(message, 20) {
		if n, _ := strconv.Atoi(m[1]); n <= len(f.lines) {
			add(f.pathOnLine(n))
		}
	}
	for _, word := range namedWord.FindAllString(message, 20) {
		word = strings.TrimRight(word, ".,:")
		for _, p := range f.Uses(word) {
			add(p)
		}
		for _, s := range append([]Section{SectionHosts}, namedSections...) {
			if f.section(s).field(word) != nil {
				add(PathOf(s, word))
			}
		}
	}
	return out
}

// pathOnLine returns the deepest member that has the first character of a
// line.
func (f *File) pathOnLine(line int) Path {
	at := f.lines.offset(line)
	for end := f.lineBreak(at); at < end && isSpace(f.text[at]); {
		at++
	}
	var p Path
	for n := f.root; n.container(); {
		i := slices.IndexFunc(n.members, func(m member) bool { return m.start() <= at && at < m.end() })
		if i < 0 {
			break
		}
		if n.kind == kindObject {
			p = p.join(n.members[i].key)
		} else {
			p = p.index(i)
		}
		n = n.members[i].value
	}
	return p
}

// elementOf cuts a path down to a rule, a definition or a section.
func elementOf(p Path) Path {
	steps, ok := p.steps()
	if !ok || len(steps) == 0 {
		return ""
	}
	depth := 1
	switch s := Section(steps[0]); {
	case s == SectionAutoApprovers && len(steps) > 1 && steps[1] != "exitNode":
		depth = 3
	case s == SectionAutoApprovers, s == SectionHosts, slices.Contains(ruleSections, s), slices.Contains(namedSections, s):
		depth = 2
	}
	var out Path
	for _, step := range steps[:min(depth, len(steps))] {
		out = out.join(step)
	}
	return out
}

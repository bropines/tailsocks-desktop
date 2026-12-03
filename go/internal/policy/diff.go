package policy

// What changed between two versions, by meaning and by line. Android only has
// the difference by line and the new risks.

import (
	"fmt"
	"slices"
	"strings"
)

// ChangeKind says what happened to an element.
type ChangeKind string

const (
	Added   ChangeKind = "added"
	Removed ChangeKind = "removed"
	Changed ChangeKind = "changed"
	// Only the order of a section changed, or that in its lists. Nothing else
	// in it did. Rules allow the same in any order, but Tailscale may look at
	// SSH rules one by one.
	Reordered ChangeKind = "reordered"
)

// Side is where an element is in one version, and what it says there.
type Side struct {
	Path Path   `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// FieldChange is a change within an element. Lists have Added and Removed, and
// anything else has Before and After. For a definition Key is empty.
type FieldChange struct {
	Key     string   `json:"key,omitempty"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Before  string   `json:"before,omitempty"`
	After   string   `json:"after,omitempty"`
	Wider   bool     `json:"wider,omitempty"`
}

// Change is a rule, definition or section that changed. Wider is a hint, not
// proof: it may allow more than before. Without it, it may still do so.
type Change struct {
	Kind    ChangeKind    `json:"kind"`
	Section string        `json:"section"`
	Name    string        `json:"name,omitempty"`
	Before  *Side         `json:"before,omitempty"`
	After   *Side         `json:"after,omitempty"`
	Fields  []FieldChange `json:"fields,omitempty"`
	Wider   bool          `json:"wider,omitempty"`
}

// Diff is what changed. Same means that it is the same policy, perhaps with
// other comments or layout. Lines shows those as well.
type Diff struct {
	Same    bool     `json:"same"`
	Changes []Change `json:"changes,omitempty"`
	// What is newly open. The page shows this first.
	Risks []Risk   `json:"risks,omitempty"`
	Lines LineDiff `json:"lines"`
	// Changed parts whose effect is not worked out. So "not wider" says
	// nothing about them.
	NotEvaluated []string `json:"notEvaluated,omitempty"`
	// Why it is unclear what one of the versions means. Then no change can be
	// trusted to be complete.
	Unclear []Reason `json:"unclear,omitempty"`
	// The server's version could not be read. Then everything counts as new.
	BeforeIssue *Issue `json:"beforeIssue,omitempty"`
}

// Compare compares the server's version with the edited one. It fails with an
// *Issue if the edited one is not a policy.
//
//	d, err := policy.Compare(serverText, draft.Text)
//	if err == nil && d.Wider() { /* show d.Risks first */ }
func Compare(before, after string) (*Diff, error) {
	g, issue := parse(after)
	if issue != nil {
		return nil, issue
	}
	d := &Diff{Lines: DiffLines(before, after)}
	unclear := func(text string) {
		for _, r := range newEvaluator(text, nil).doubts {
			if !slices.Contains(d.Unclear, r) {
				d.Unclear = append(d.Unclear, r)
			}
		}
	}
	f, issue := parse(before)
	if issue != nil {
		d.BeforeIssue = issue
		f = &File{root: &node{kind: kindObject}, lines: lineIndex{0}}
		d.Risks = newRisks(nil, g)
	} else {
		d.Same = f.Meaning() == g.Meaning()
		d.Risks = newRisks(f, g)
		unclear(before)
	}
	unclear(after)
	for _, s := range sectionNames(f, g) {
		d.compareSection(f, g, s)
	}
	return d, nil
}

// Wider says if anything may have got wider, or it is unclear.
//
//	if d.Wider() { /* ask first */ }
func (d *Diff) Wider() bool {
	return len(d.Risks)+len(d.NotEvaluated)+len(d.Unclear) > 0 || d.BeforeIssue != nil ||
		slices.ContainsFunc(d.Changes, func(c Change) bool { return c.Wider })
}

// sectionNames returns all sections, those of the new version first. A known
// one has its documented spelling.
func sectionNames(before, after *File) []string {
	var out []string
	for _, f := range []*File{after, before} {
		for i := range f.root.members {
			key := f.root.members[i].key
			if s, _ := sectionOf(key); s != "" {
				key = string(s)
			}
			if !slices.Contains(out, key) {
				out = append(out, key)
			}
		}
	}
	return out
}

// An element is what is compared: a rule, a definition, or a whole section.
type element struct {
	namedPart
	meaning string
}

func (f *File) side(e *element) *Side {
	return &Side{Path: e.path, Line: e.line, Text: clip(f.text[e.value.start:e.value.end], 2000)}
}

// setKeys are the fields of rules whose order does not matter.
var setKeys = []string{
	"src", "dst", "users", "ports", "ip", "via", "srcPosture", "acceptEnv", "target", "attr", "ipPool",
	"accept", "deny", "check", "allow",
}

// ignoreOrder is the meaning without the order of sets.
func ignoreOrder(n *node) string {
	if n.kind == kindObject {
		var b strings.Builder
		last := map[string]string{}
		var keys []string
		for i := range n.members {
			m := &n.members[i]
			if _, ok := last[m.key]; !ok {
				keys = append(keys, m.key)
			}
			last[m.key] = fieldMeaning(m.key, m.value)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b.WriteString(quote(k) + ":" + last[k] + ",")
		}
		return "{" + b.String() + "}"
	}
	return fieldMeaning("src", n)
}

func fieldMeaning(key string, n *node) string {
	if slices.Contains(setKeys, key) {
		if list, ok := stringSet(n); ok {
			return strs(list).source()
		}
	}
	return meaning(n)
}

// stringSet reads a sorted set of strings. One string is a set of one.
func stringSet(n *node) ([]string, bool) {
	if n == nil {
		return nil, true
	}
	var o Origin
	list := slices.Clone(texts(n, &o))
	slices.Sort(list)
	return slices.Compact(list), o.Editable()
}

func (f *File) elements(section string) (list []element, named bool) {
	add := func(p namedPart) { list = append(list, element{p, ignoreOrder(p.value)}) }
	s := Section(section)
	switch {
	case slices.Contains(ruleSections, s):
		for _, p := range f.rulesOf(s) {
			add(namedPart{part: p})
		}
		return list, false
	case s == SectionAutoApprovers:
		for _, e := range f.entriesOf(f.parts(s), "") {
			if e.value.kind != kindObject {
				add(e)
				continue
			}
			for _, inner := range f.entriesOf([]part{e.part}, "") {
				inner.name = e.name + ": " + inner.name
				add(inner)
			}
		}
		return list, true
	case slices.Contains(namedSections, s) || s == SectionHosts:
		for _, e := range f.entriesOf(f.parts(s), "") {
			add(e)
		}
		return list, true
	}
	for _, p := range f.parts(s) {
		add(namedPart{part: p})
	}
	return list, true
}

func (d *Diff) compareSection(f, g *File, section string) {
	before, named := f.elements(section)
	after, _ := g.elements(section)
	start := len(d.Changes)
	inOrder := true
	if named {
		d.compareNamed(f, g, section, before, after)
	} else {
		inOrder = d.compareRules(f, g, section, before, after)
	}
	wrongType := func(p part) bool {
		want, known := sectionKinds[Section(section)]
		return known && p.value.kind != want
	}
	oldParts, newParts := f.parts(Section(section)), g.parts(Section(section))
	oldMeaning, newMeaning := partsMeaning(oldParts), partsMeaning(newParts)
	switch {
	case oldMeaning == newMeaning:
		return
	case slices.ContainsFunc(oldParts, wrongType) || slices.ContainsFunc(newParts, wrongType):
		// Its elements cannot be compared. The change must still show.
		d.Changes = append(d.Changes, Change{Kind: Changed, Section: section, Wider: true})
	case len(d.Changes) == start && (len(before)+len(after) == 0 || len(oldParts) != len(newParts)):
		// An empty section was added or removed. Without any rules, that can
		// decide if the server's default applies.
		k := Added
		if len(newParts) < len(oldParts) {
			k = Removed
		}
		d.Changes = append(d.Changes, Change{Kind: k, Section: section})
	case len(d.Changes) == start || !inOrder:
		d.Changes = append(d.Changes, Change{Kind: Reordered, Section: section})
	}
	switch Section(section) {
	case SectionIPSets, SectionPostures, SectionDefaultPosture, SectionDERPMap, SectionRandomizePort,
		SectionDisableIPv4, SectionCGNATRoute, SectionExternalTailnet, SectionAttrConfig, SectionNodeAttrs:
		d.notEvaluated(section)
	}
	if s, _ := sectionOf(section); s == "" {
		d.notEvaluated(clip(section, maxText))
	}
}

func (d *Diff) notEvaluated(what string) {
	if !slices.Contains(d.NotEvaluated, what) {
		d.NotEvaluated = append(d.NotEvaluated, what)
	}
}

func partsMeaning(parts []part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(meaning(p.value) + "\n")
	}
	return b.String()
}

func (d *Diff) compareNamed(f, g *File, section string, before, after []element) {
	old, now := map[string]*element{}, map[string]*element{}
	var names []string
	for i := range after { // The last one of a name counts.
		if now[after[i].name] == nil {
			names = append(names, after[i].name)
		}
		now[after[i].name] = &after[i]
	}
	for i := range before {
		if old[before[i].name] == nil && now[before[i].name] == nil {
			names = append(names, before[i].name)
		}
		old[before[i].name] = &before[i]
	}
	for _, name := range names {
		a, b := old[name], now[name]
		c := Change{Section: section, Name: clip(name, maxText)}
		switch {
		case a == nil:
			c.Kind, c.After = Added, g.side(b)
			c.Wider = addedIsWider(section, name, f)
		case b == nil:
			c.Kind, c.Before = Removed, f.side(a)
			c.Wider = removedIsWider(Section(section))
		case a.meaning == b.meaning:
			continue
		default:
			c.Kind, c.Before, c.After = Changed, f.side(a), g.side(b)
			fc := compareField(a.value, b.value)
			fc.Wider = definitionIsWider(Section(section), &fc)
			c.Fields, c.Wider = []FieldChange{fc}, fc.Wider
		}
		d.Changes = append(d.Changes, c)
	}
}

// addedIsWider: a group, host or set opens nothing unless something used its
// name already.
func addedIsWider(section, name string, before *File) bool {
	switch Section(section) {
	case SectionTagOwners, SectionAutoApprovers, SectionExternalTailnet, SectionAttrConfig:
		return true
	case SectionGroups, SectionHosts, SectionIPSets:
		return len(before.Uses(name)) > 0
	}
	s, _ := sectionOf(section)
	return s == ""
}

func removedIsWider(s Section) bool {
	if s == SectionPostures || s == SectionDefaultPosture {
		return true
	}
	known, _ := sectionOf(string(s))
	return known == ""
}

func definitionIsWider(s Section, c *FieldChange) bool {
	switch s {
	case SectionGroups, SectionTagOwners, SectionAutoApprovers:
		return len(c.Added) > 0 || c.Before != "" || c.After != ""
	case SectionDERPMap, SectionRandomizePort, SectionDisableIPv4, SectionCGNATRoute:
		return false
	}
	// With hosts, IP sets and postures, any change can mean more.
	return true
}

func compareField(a, b *node) FieldChange {
	old, okOld := stringSet(a)
	now, okNow := stringSet(b)
	listed := func(n *node) bool { return n == nil || n.kind == kindList }
	if okOld && okNow && (listed(a) || listed(b)) {
		return FieldChange{Added: clipAll(missingFrom(old, now)), Removed: clipAll(missingFrom(now, old))}
	}
	short := func(n *node) string {
		if n == nil {
			return ""
		}
		return clip(valueOf(n).source(), maxText)
	}
	return FieldChange{Before: short(a), After: short(b)}
}

// maxPairs limits the work to find out which rule became which. Beyond it,
// rules are shown as removed and added.
const maxPairs = 40_000

// compareRules returns false if rules that stayed are in another order.
func (d *Diff) compareRules(f, g *File, section string, before, after []element) bool {
	same := map[string][]int{}
	for i := range before {
		same[before[i].meaning] = append(same[before[i].meaning], i)
	}
	pair := make([]int, len(after)) // the old rule, or -1
	used := make([]bool, len(before))
	inOrder, last := true, -1
	for j := range after {
		pair[j] = -1
		if list := same[after[j].meaning]; len(list) > 0 {
			pair[j] = list[0]
			same[after[j].meaning] = list[1:]
			used[list[0]] = true
			inOrder = inOrder && list[0] > last
			last = max(last, list[0])
		}
	}
	isSame := slices.Clone(pair)
	free := 0
	for _, u := range used {
		if !u {
			free++
		}
	}
	open := 0
	for _, p := range pair {
		if p < 0 {
			open++
		}
	}
	if free*open <= maxPairs {
		for j := range after {
			if pair[j] >= 0 {
				continue
			}
			best, score := -1, 0
			for i := range before {
				if s := alike(before[i].value, after[j].value); !used[i] && s > score {
					best, score = i, s
				}
			}
			if best >= 0 {
				pair[j], used[best] = best, true
			}
		}
	}
	for j := range after {
		switch {
		case isSame[j] >= 0:
		case pair[j] >= 0:
			d.addRuleChange(f, g, section, &before[pair[j]], &after[j])
		default:
			d.Changes = append(d.Changes, Change{
				Kind: Added, Section: section, After: g.side(&after[j]),
				// A test only guards. Anything else can open something.
				Wider: !isTest(section),
			})
			if after[j].value.field("app") != nil {
				d.notEvaluated("app")
			}
		}
	}
	for i := range before {
		if !used[i] {
			d.Changes = append(d.Changes, Change{
				Kind: Removed, Section: section, Before: f.side(&before[i]), Wider: isTest(section),
			})
		}
	}
	return inOrder
}

func isTest(section string) bool {
	return section == string(SectionTests) || section == string(SectionSSHTests)
}

// alike counts the fields that are the same. The action alone does not make a
// rule the same one.
func alike(a, b *node) int {
	if a.kind != kindObject || b.kind != kindObject {
		return 0
	}
	score := 0
	for i := range a.members {
		m := &a.members[i]
		if v := b.field(m.key); m.key != "action" && m.key != "proto" && v != nil &&
			fieldMeaning(m.key, m.value) == fieldMeaning(m.key, v) {
			score++
		}
	}
	return score
}

func (d *Diff) addRuleChange(f, g *File, section string, a, b *element) {
	c := Change{Kind: Changed, Section: section, Before: f.side(a), After: g.side(b)}
	var keys []string
	for _, n := range []*node{a.value, b.value} {
		for i := range n.members {
			if key := n.members[i].key; !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	for _, key := range keys {
		old, now := a.value.field(key), b.value.field(key)
		if (old == nil) == (now == nil) && fieldMeaning(key, old) == fieldMeaning(key, now) {
			continue
		}
		fc := compareField(old, now)
		fc.Wider = isTest(section) || fieldIsWider(key, old, &fc, b.value)
		fc.Key = clip(key, maxText)
		c.Fields = append(c.Fields, fc)
		c.Wider = c.Wider || fc.Wider
		if !slices.Contains(ruleKeys[Section(section)], key) || key == "app" {
			d.notEvaluated(fc.Key)
		}
	}
	d.Changes = append(d.Changes, c)
}

// fieldIsWider judges a change of one field of a rule.
func fieldIsWider(key string, old *node, c *FieldChange, rule *node) bool {
	had, _ := stringSet(old)
	switch key {
	case "src", "dst", "users", "ports", "ip", "target", "attr", "ipPool", "acceptEnv":
		return len(c.Added) > 0 || c.Before != "" || c.After != ""
	case "srcPosture":
		// Each one in the list is enough. If there was none, this narrows.
		return len(had) > 0 && (len(c.Added) > 0 || len(c.Removed) == len(had))
	case "via", "proto":
		return len(had) > 0
	case "action":
		return c.After != quote("check")
	case "checkPeriod":
		return rule.field("action") == nil || rule.field("action").text != "accept"
	}
	return true
}

// Text writes the difference for a terminal, what may have got wider first.
// Names in it are cut short and have no control characters.
//
//	fmt.Print(d.Text())
func (d *Diff) Text() string {
	var b strings.Builder
	if d.BeforeIssue != nil {
		fmt.Fprintf(&b, "UNCLEAR  The version on the server cannot be read: %v\n", d.BeforeIssue)
	}
	for _, r := range d.Unclear {
		fmt.Fprintf(&b, "UNCLEAR  %s %s\n", r.Code, r.Detail)
	}
	for _, r := range d.Risks {
		fmt.Fprintf(&b, "WIDER  %s: %s %s%s\n", r.Section, r.Kind, r.Detail, atLine(r.Line))
	}
	for _, wider := range []bool{true, false} {
		for i := range d.Changes {
			if c := &d.Changes[i]; c.Wider == wider {
				c.write(&b)
			}
		}
	}
	if len(d.Changes) == 0 && d.BeforeIssue == nil {
		b.WriteString("The rules and definitions are the same.\n")
	}
	if len(d.NotEvaluated) > 0 {
		fmt.Fprintf(&b, "Not evaluated: %s\n", strings.Join(d.NotEvaluated, ", "))
	}
	b.WriteString("WIDER is a hint, not proof. Anything else can also allow more than before.\n")
	fmt.Fprintf(&b, "%d lines added, %d removed\n", d.Lines.Added, d.Lines.Removed)
	return b.String()
}

func (c *Change) write(b *strings.Builder) {
	mark, side := "", c.After
	if c.Wider {
		mark = "WIDER  "
	}
	if side == nil {
		side = c.Before
	}
	line := ""
	if side != nil {
		line = atLine(side.Line)
	}
	what := clip(c.Section, maxText)
	if c.Name != "" {
		what += " " + c.Name
	}
	fmt.Fprintf(b, "%s%s: %s%s\n", mark, what, c.Kind, line)
	if side != nil && len(c.Fields) == 0 {
		fmt.Fprintf(b, "    %s\n", clip(strings.Join(strings.Fields(side.Text), " "), maxText))
	}
	for _, f := range c.Fields {
		key := f.Key
		if key != "" {
			key += ": "
		}
		for _, v := range f.Added {
			fmt.Fprintf(b, "    + %s%s\n", key, v)
		}
		for _, v := range f.Removed {
			fmt.Fprintf(b, "    - %s%s\n", key, v)
		}
		if f.Before != "" || f.After != "" {
			fmt.Fprintf(b, "    %s%s -> %s\n", key, f.Before, f.After)
		}
	}
}

func atLine(line int) string {
	if line == 0 {
		return ""
	}
	return fmt.Sprintf(" (line %d)", line)
}

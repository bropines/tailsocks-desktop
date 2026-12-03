package policy

import (
	"fmt"
	"slices"
	"strings"
)

// RiskKind says what something in the policy can open. Each has its own words
// on the page.
type RiskKind string

// Android's kinds (PolicyLint.kt, c2224f4b), with the same conditions.
const (
	RiskWildcardSource      RiskKind = "wildcard_source"
	RiskWildcardDestination RiskKind = "wildcard_destination"
	RiskDangerAll           RiskKind = "danger_all"   // autogroup:danger-all, so shared users too
	RiskSSHWildcard         RiskKind = "ssh_wildcard" // * in the sources, destinations or users
	RiskSSHRoot             RiskKind = "ssh_root"     // as root, without signing in again
	RiskApproverBroad       RiskKind = "approver_broad"
	RiskWideRoute           RiskKind = "wide_route" // IPv4 /8, IPv6 /32, or wider
	RiskFunnelBroad         RiskKind = "funnel_broad"
	RiskTestsRemoved        RiskKind = "tests_removed"
	RiskRelayBroad          RiskKind = "relay_broad"
)

// What else gets a policy wider.
const (
	RiskMemberSource RiskKind = "member_source" // autogroup:member
	RiskInternet     RiskKind = "internet"      // autogroup:internet
	RiskTagOwner     RiskKind = "tag_owner"
	RiskGroupMember  RiskKind = "group_member"
	RiskSSHAsRoot    RiskKind = "ssh_as_root" // even if it asks to sign in again
	RiskSSHNoCheck   RiskKind = "ssh_no_check"
	RiskFunnel       RiskKind = "funnel"
	RiskTaildrive    RiskKind = "taildrive"
	RiskApprover     RiskKind = "approver" // of a route, exit node or service
	RiskApp          RiskKind = "app"      // a capability, other than Taildrive's
	// There are no "acls" and no "grants" any more. Then Tailscale's default
	// applies, which allows everything.
	RiskDefaultRules RiskKind = "default_rules"
)

// Risk is something that a policy opens. Detail has the policy's own words.
type Risk struct {
	Kind    RiskKind `json:"kind"`
	Section Section  `json:"section"`
	Path    Path     `json:"path,omitempty"`
	Line    int      `json:"line,omitempty"`
	Detail  string   `json:"detail,omitempty"`
	// What makes it the same one in two versions. Detail can be cut short.
	key string
}

// broad are the selectors for all devices of a kind.
var broad = []string{"*", "autogroup:member", "autogroup:danger-all", "autogroup:tagged"}

func hasBroad(list []string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return slices.Contains(broad, s) })
}

const (
	relayCap = "tailscale.com/cap/relay"
	driveCap = "tailscale.com/cap/drive"
)

// part is a section as it is in the file. The key can be in another case, and
// it can be there more than once. For risks all of them count.
type part struct {
	path  Path
	line  int
	value *node
}

func (f *File) parts(s Section) []part {
	var out []part
	for i := range f.root.members {
		m := &f.root.members[i]
		if strings.EqualFold(m.key, string(s)) {
			out = append(out, part{PathOf(m.key), f.lines.line(m.start()), m.value})
		}
	}
	return out
}

// rulesOf returns the items of a list section.
func (f *File) rulesOf(s Section) []part {
	var out []part
	for _, p := range f.parts(s) {
		if p.value.kind != kindList {
			continue
		}
		for i := range p.value.members {
			v := p.value.members[i].value
			out = append(out, part{p.path.index(i), f.lines.line(v.start), v})
		}
	}
	return out
}

// entriesOf returns the fields of an object section, or of an object in one.
func (f *File) entriesOf(parts []part, inner string) []namedPart {
	var out []namedPart
	for _, p := range parts {
		if inner != "" {
			for _, e := range f.entriesOf([]part{p}, "") {
				if strings.EqualFold(e.name, inner) {
					out = append(out, f.entriesOf([]part{e.part}, "")...)
				}
			}
			continue
		}
		if p.value.kind != kindObject {
			continue
		}
		for i := range p.value.members {
			m := &p.value.members[i]
			out = append(out, namedPart{m.key, part{p.path.join(m.key), f.lines.line(m.start()), m.value}})
		}
	}
	return out
}

type namedPart struct {
	name string
	part
}

// words returns the strings of fields, in any case, as Go's decoder takes them.
func (p part) words(keys ...string) []string {
	var out []string
	for i := range p.value.members {
		m := &p.value.members[i]
		if slices.ContainsFunc(keys, func(k string) bool { return m.key != "" && strings.EqualFold(k, m.key) }) {
			out = append(out, texts(m.value, &Origin{})...)
		}
	}
	return out
}

func joinSorted(list []string) string {
	sorted := slices.Clone(list)
	slices.Sort(sorted)
	return strings.Join(slices.Compact(sorted), ", ")
}

// Risks returns all that the policy opens, in the order of the file. Many are
// normal: the default policy has some, too. New ones are more important, and
// Diff has those.
//
//	for _, r := range f.Risks() {
//		fmt.Println(r.Line, r.Kind, r.Detail)
//	}
func (f *File) Risks() []Risk {
	var out []Risk
	add := func(kind RiskKind, s Section, p part, detail string) {
		out = append(out, Risk{
			Kind: kind, Section: s, Path: p.path, Line: p.line, Detail: clip(detail, maxText),
			key: string(kind) + "\x00" + string(s) + "\x00" + detail,
		})
	}
	f.accessRisks(add)
	f.sshRisks(add)
	f.approverRisks(add)
	f.definitionRisks(add)
	f.attributeRisks(add)
	slices.SortStableFunc(out, func(a, b Risk) int { return a.Line - b.Line })
	return out
}

type addRisk func(kind RiskKind, s Section, p part, detail string)

func (f *File) accessRisks(add addRisk) {
	sides := func(s Section, p part, src, hosts []string, flow string) {
		if slices.Contains(src, "*") {
			add(RiskWildcardSource, s, p, flow)
		}
		if slices.Contains(hosts, "*") {
			add(RiskWildcardDestination, s, p, flow)
		}
		if slices.Contains(src, "autogroup:danger-all") || slices.Contains(hosts, "autogroup:danger-all") {
			add(RiskDangerAll, s, p, flow)
		}
		if slices.Contains(src, "autogroup:member") {
			add(RiskMemberSource, s, p, flow)
		}
		if slices.Contains(hosts, "autogroup:internet") {
			add(RiskInternet, s, p, flow)
		}
	}
	for _, p := range f.rulesOf(SectionACLs) {
		if action := p.words("action"); len(action) > 0 && strings.EqualFold(action[len(action)-1], "deny") {
			continue
		}
		src, dst := p.words("src", "users"), p.words("dst", "ports")
		hosts := make([]string, len(dst))
		for i, d := range dst {
			hosts[i] = SplitHostPorts(d).Host
		}
		sides(SectionACLs, p, src, hosts, joinSorted(src)+" → "+joinSorted(dst))
	}
	for _, p := range f.rulesOf(SectionGrants) {
		src, dst, ip := p.words("src"), p.words("dst"), p.words("ip")
		flow := joinSorted(src) + " → " + joinSorted(dst)
		if len(ip) > 0 {
			flow += " (" + joinSorted(ip) + ")"
		}
		apps := f.entriesOf([]part{p}, "app")
		relay := slices.ContainsFunc(apps, func(a namedPart) bool { return a.name == relayCap })
		// A grant for relays alone opens no connection. If it is too broad,
		// that is its own risk.
		relayOnly := relay && len(ip) == 0 && !slices.ContainsFunc(apps, func(a namedPart) bool { return a.name != relayCap })
		if !relayOnly {
			sides(SectionGrants, p, src, dst, flow)
		} else if slices.Contains(src, "autogroup:danger-all") || slices.Contains(dst, "autogroup:danger-all") {
			add(RiskDangerAll, SectionGrants, p, flow)
		}
		if relay && hasBroad(src) {
			add(RiskRelayBroad, SectionGrants, p, flow+": relay")
		}
		for _, a := range apps {
			kind := RiskApp
			switch a.name {
			case relayCap:
				continue
			case driveCap:
				kind = RiskTaildrive
			}
			add(kind, SectionGrants, p, fmt.Sprintf("%s: %s %s", flow, a.name, meaning(a.value)))
		}
	}
}

func (f *File) sshRisks(add addRisk) {
	for _, p := range f.rulesOf(SectionSSH) {
		src, dst, users := p.words("src"), p.words("dst"), p.words("users")
		action := ""
		if list := p.words("action"); len(list) > 0 {
			action = strings.ToLower(list[len(list)-1])
		}
		flow := fmt.Sprintf("%s → %s (%s)", joinSorted(src), joinSorted(dst), joinSorted(users))
		if slices.Contains(src, "*") || slices.Contains(dst, "*") || slices.Contains(users, "*") {
			add(RiskSSHWildcard, SectionSSH, p, flow)
		}
		if slices.Contains(src, "autogroup:danger-all") {
			add(RiskDangerAll, SectionSSH, p, flow)
		}
		if slices.Contains(src, "autogroup:member") {
			add(RiskMemberSource, SectionSSH, p, flow)
		}
		root := slices.Contains(users, "root")
		switch {
		case root && action == "accept":
			add(RiskSSHRoot, SectionSSH, p, flow)
		case root:
			add(RiskSSHAsRoot, SectionSSH, p, flow)
		case action != "check":
			add(RiskSSHNoCheck, SectionSSH, p, flow)
		}
	}
}

func (f *File) approverRisks(add addRisk) {
	parts := f.parts(SectionAutoApprovers)
	each := func(p part, name string, approvers []string) {
		detail := name + ": " + joinSorted(approvers)
		if hasBroad(approvers) {
			add(RiskApproverBroad, SectionAutoApprovers, p, detail)
		}
		for _, a := range approvers {
			add(RiskApprover, SectionAutoApprovers, p, name+": "+a)
		}
	}
	for _, r := range f.entriesOf(parts, "routes") {
		approvers := texts(r.value, &Origin{})
		each(r.part, r.name, approvers)
		if isWideRoute(r.name) {
			add(RiskWideRoute, SectionAutoApprovers, r.part, r.name+": "+joinSorted(approvers))
		}
	}
	for _, e := range f.entriesOf(parts, "") {
		if strings.EqualFold(e.name, "exitNode") {
			each(e.part, "exitNode", texts(e.value, &Origin{}))
		}
	}
	for _, s := range f.entriesOf(parts, "services") {
		each(s.part, s.name, texts(s.value, &Origin{}))
	}
}

// isWideRoute does not judge what is not a prefix.
func isWideRoute(s string) bool {
	p, ok := parsePrefix(s)
	return ok && ((p.Addr().Is4() && p.Bits() <= 8) || (!p.Addr().Is4() && p.Bits() <= 32))
}

func (f *File) definitionRisks(add addRisk) {
	for _, d := range []struct {
		section Section
		kind    RiskKind
	}{{SectionTagOwners, RiskTagOwner}, {SectionGroups, RiskGroupMember}} {
		for _, e := range f.entriesOf(f.parts(d.section), "") {
			for _, word := range texts(e.value, &Origin{}) {
				add(d.kind, d.section, e.part, e.name+": "+word)
			}
		}
	}
}

func (f *File) attributeRisks(add addRisk) {
	for _, p := range f.rulesOf(SectionNodeAttrs) {
		target, attrs := p.words("target"), p.words("attr")
		for _, attr := range attrs {
			kind := RiskTaildrive
			switch attr {
			case "funnel":
				kind = RiskFunnel
			case "drive:share", "drive:access":
			default:
				continue
			}
			if kind == RiskFunnel && hasBroad(target) {
				add(RiskFunnelBroad, SectionNodeAttrs, p, joinSorted(target)+": funnel")
			}
			for _, t := range target {
				add(kind, SectionNodeAttrs, p, t+": "+attr)
			}
		}
		for _, a := range f.entriesOf([]part{p}, "app") {
			add(RiskApp, SectionNodeAttrs, p, fmt.Sprintf("%s: %s %s", joinSorted(target), a.name, meaning(a.value)))
		}
	}
}

// newRisks returns the risks of after that before does not have. A rule that
// reaches further is a new one. before can be nil if it could not be read.
func newRisks(before, after *File) []Risk {
	old := map[string]bool{}
	if before != nil {
		for _, r := range before.Risks() {
			old[r.key] = true
		}
	}
	var out []Risk
	for _, r := range after.Risks() {
		if !old[r.key] {
			out = append(out, r)
		}
	}
	noRules := func(f *File) bool { return len(f.parts(SectionACLs))+len(f.parts(SectionGrants)) == 0 }
	if noRules(after) && (before == nil || !noRules(before)) {
		out = append(out, Risk{Kind: RiskDefaultRules, Section: SectionACLs})
	}
	if before == nil {
		return out
	}
	for _, s := range []Section{SectionTests, SectionSSHTests} {
		if was, now := len(before.rulesOf(s)), len(after.rulesOf(s)); now < was {
			out = append(out, Risk{
				Kind: RiskTestsRemoved, Section: s, Line: after.Line(PathOf(s)),
				Detail: fmt.Sprintf("%d → %d", was, now),
			})
		}
	}
	return out
}

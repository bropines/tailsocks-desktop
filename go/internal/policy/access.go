package policy

// Who can reach what, worked out from the text. Android asks only the server
// for this. Its ReachResolver.kt (c2224f4b) translates the server's answer,
// see preview.go.
//
// The rule for everything here: a Yes needs a rule that is completely
// understood, and a No needs that of every rule. Anything else is Unknown.

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Answer is Yes, No or Unknown. Unknown is never a kind of Yes or No.
type Answer string

const (
	Yes     Answer = "yes"
	No      Answer = "no"
	Unknown Answer = "unknown"
)

// ReasonCode says why something is not certain.
type ReasonCode string

const (
	ReasonUnparsable       ReasonCode = "unparsable"
	ReasonNoSuchDevice     ReasonCode = "no_such_device"
	ReasonBadEndpoint      ReasonCode = "bad_endpoint"
	ReasonBadQuery         ReasonCode = "bad_query"
	ReasonAmbiguousAddress ReasonCode = "ambiguous_address" // two devices have it
	ReasonFamilies         ReasonCode = "address_families"  // from IPv4 to IPv6 or back

	// About the whole file.
	ReasonUnknownSection   ReasonCode = "unknown_section"
	ReasonOddSection       ReasonCode = "odd_section" // in another spelling than documented
	ReasonDuplicateSection ReasonCode = "duplicate_section"
	ReasonWrongType        ReasonCode = "wrong_type"
	ReasonNoAccessRules    ReasonCode = "no_access_rules" // the server's default counts, not "nothing"
	ReasonAction           ReasonCode = "action"          // other than accept, it could block something

	// About a rule.
	ReasonRuleShape    ReasonCode = "rule_shape" // fields that are not understood
	ReasonPosture      ReasonCode = "posture"
	ReasonVia          ReasonCode = "via"
	ReasonApp          ReasonCode = "app"
	ReasonPorts        ReasonCode = "ports"
	ReasonProtocol     ReasonCode = "protocol"
	ReasonEmptyRule    ReasonCode = "empty_rule"
	ReasonSSHUser      ReasonCode = "ssh_user"
	ReasonSSHMixed     ReasonCode = "ssh_mixed" // both accept and check rules fit
	ReasonSSHWildcard  ReasonCode = "ssh_wildcard"
	ReasonOnHeadscale  ReasonCode = "on_headscale" // it has no such thing, or not in each version
	ReasonAutogroup    ReasonCode = "autogroup"
	ReasonUserData     ReasonCode = "user_data"   // the user's type or role is not known
	ReasonIdentity     ReasonCode = "identity"    // it is not known whose address it is
	ReasonAddresses    ReasonCode = "addresses"   // not known
	ReasonSomeAddress  ReasonCode = "one_address" // only for some of them, so ask about one
	ReasonOutside      ReasonCode = "outside"     // not a device of the tailnet
	ReasonShared       ReasonCode = "shared"      // shared between tailnets
	ReasonLogin        ReasonCode = "login"       // may be another name of the same user
	ReasonGroup        ReasonCode = "group"       // undefined, external, or with other members than users
	ReasonHost         ReasonCode = "host"        // undefined, or not one address
	ReasonPrefix       ReasonCode = "prefix"      // has bits after its length
	ReasonSelector     ReasonCode = "selector"    // IP sets, services, other tailnets, and unknown ones
	ReasonWildcard     ReasonCode = "wildcard"    // if * has this address is up to the server
	ReasonInternetOnly ReasonCode = "internet"    // only through an exit node

	// Only for what a change does. See lockout.go.
	ReasonTagOwners    ReasonCode = "tag_owners"
	ReasonApprovers    ReasonCode = "approvers"
	ReasonOption       ReasonCode = "option"
	ReasonBeforeBroken ReasonCode = "before_unparsable"
	ReasonNewCheck     ReasonCode = "new_check"    // SSH would ask to sign in again
	ReasonClosedAfter  ReasonCode = "closed_after" // and it is unknown if it was open before
	ReasonNothingKnown ReasonCode = "nothing_checked"
)

// Reason is a code for the page's own words, and what it is about. Detail is
// from the policy or the tailnet, so it is only text to show.
type Reason struct {
	Code   ReasonCode `json:"code"`
	Detail string     `json:"detail,omitempty"`
	Line   int        `json:"line,omitempty"`
}

func reason(code ReasonCode, detail string) *Reason {
	return &Reason{Code: code, Detail: clip(detail, maxText)}
}

// Query asks if From can open a connection to To. Without a protocol it is
// TCP. With SSHUser it also asks about Tailscale SSH as this user, on port 22
// if Port is 0.
type Query struct {
	From    Endpoint `json:"from"`
	To      Endpoint `json:"to"`
	Port    int      `json:"port,omitempty"`
	Proto   string   `json:"proto,omitempty"`
	SSHUser string   `json:"sshUser,omitempty"`
}

// RuleAnswer is a rule that allows the connection, or may do so.
type RuleAnswer struct {
	Path    Path     `json:"path"`
	Line    int      `json:"line"`
	Answer  Answer   `json:"answer"`
	Reasons []Reason `json:"reasons,omitempty"`
}

// Access is what the text of the policy says, and nothing else does. A
// server's own preview is a Preview, and is never put in here. NotEvaluated
// also applies to a Yes.
type Access struct {
	Answer Answer       `json:"answer"`
	Rules  []RuleAnswer `json:"rules,omitempty"`
	// Why it is unknown. A reason about one rule is with the rule.
	Reasons []Reason `json:"reasons,omitempty"`
	// SSH asks the user to sign in again.
	SSHCheck bool `json:"sshCheck,omitempty"`
	// There are more rules or reasons than these.
	More bool `json:"more,omitempty"`
}

// The most rules, and the most reasons, in one answer.
const maxAnswers = 50

// Aspect is something that decides about access but is not in the policy, or
// is never worked out here. The page shows them with every answer.
type Aspect string

// NotEvaluated returns them.
//
//	for _, a := range policy.NotEvaluated() {
//		fmt.Println("not checked:", a)
//	}
func NotEvaluated() []Aspect {
	return []Aspect{
		"device_state",    // offline, expired, not approved, Tailnet Lock
		"incoming",        // "block incoming connections", firewalls, and what runs on the port
		"routes",          // if a subnet router or exit node is there, approved and used
		"sharing",         // devices shared between tailnets
		"funnel",          // is open to the internet without any rule
		"app_permissions", // what Taildrive and others allow within a connection
		"control_server",  // its own defaults, and its version
	}
}

// Reach keeps the two sources of an answer apart. They can disagree, because
// the server knows more. There is no field that combines them.
type Reach struct {
	// From the text alone.
	Policy       Access   `json:"policy"`
	NotEvaluated []Aspect `json:"notEvaluated"`
	// What the server says, if it was asked. ServerError says why it did not
	// answer.
	Server      *Preview `json:"server,omitempty"`
	ServerError string   `json:"serverError,omitempty"`
}

// CanReach works out one connection. It never calls the server. The caller
// adds that answer to Server.
//
//	r := policy.CanReach(text, tailnet, policy.Query{
//		From: policy.Endpoint{Kind: policy.EndpointUser, Value: "alice@example.com"},
//		To:   policy.Endpoint{Kind: policy.EndpointTag, Value: "tag:web"},
//		Port: 443,
//	})
//	if r.Policy.Answer == policy.Unknown { /* show the reasons */ }
func CanReach(text string, t *Tailnet, q Query) Reach {
	return Reach{Policy: newEvaluator(text, t).access(q), NotEvaluated: NotEvaluated()}
}

// DeviceAccess says if a device can reach what WhoCanReach was asked about.
type DeviceAccess struct {
	DeviceID string `json:"deviceId"`
	Access   Access `json:"access"`
}

// WhoCanReach answers the query for each device of the tailnet, and ignores
// its From. ok is false if the devices are not known. That does not mean
// "nobody".
//
//	list, ok := policy.WhoCanReach(text, tailnet, policy.Query{
//		To: policy.Endpoint{Kind: policy.EndpointDevice, Value: "n123"}, Port: 22,
//	})
func WhoCanReach(text string, t *Tailnet, q Query) (list []DeviceAccess, ok bool) {
	if t == nil || t.Devices == nil {
		return nil, false
	}
	ev := newEvaluator(text, t)
	list = make([]DeviceAccess, 0, len(t.Devices))
	for i := range t.Devices {
		d := &t.Devices[i]
		q.From = Endpoint{Kind: EndpointDevice, Device: d}
		list = append(list, DeviceAccess{DeviceID: d.ID, Access: ev.access(q)})
	}
	return list, true
}

// A verdict is an answer and why it is unknown.
type verdict struct {
	answer  Answer
	reasons []Reason
}

func unknown(code ReasonCode, detail string) verdict {
	return verdict{Unknown, []Reason{*reason(code, detail)}}
}

func yesNo(yes bool) verdict {
	if yes {
		return verdict{answer: Yes}
	}
	return verdict{answer: No}
}

// allOf is No if one is No, whatever the others are.
func allOf(list ...verdict) verdict {
	out := verdict{answer: Yes}
	for _, v := range list {
		switch v.answer {
		case No:
			return verdict{answer: No}
		case Unknown:
			out.answer = Unknown
			out.reasons = append(out.reasons, v.reasons...)
		}
	}
	return out
}

// anyOf is Yes if one is Yes, whatever the others are. Of nothing it is No.
func anyOf(list ...verdict) verdict {
	out := verdict{answer: No}
	for _, v := range list {
		switch v.answer {
		case Yes:
			return verdict{answer: Yes}
		case Unknown:
			out.answer = Unknown
			out.reasons = append(out.reasons, v.reasons...)
		}
	}
	return out
}

type evaluator struct {
	tailnet *Tailnet
	model   *Model // nil if the text cannot be read
	names   *names
	// Why nothing can be said for certain with this file.
	doubts         []Reason
	defaultPosture bool
	parties        []*party // see deviceParties
}

func newEvaluator(text string, t *Tailnet) *evaluator {
	if t == nil {
		t = &Tailnet{}
	}
	ev := &evaluator{tailnet: t}
	f, issue := parse(text)
	if issue != nil {
		ev.doubt(ReasonUnparsable, issue.Error(), issue.Line)
		return ev
	}
	ev.model = f.Model()
	ev.names = ev.model.names()
	ev.readDoubts(f)
	return ev
}

func (ev *evaluator) doubt(code ReasonCode, detail string, line int) {
	if len(ev.doubts) < maxAnswers {
		r := reason(code, detail)
		r.Line = line
		ev.doubts = append(ev.doubts, *r)
	}
}

// readDoubts finds what could change the meaning of all rules. "grants" was
// once a section that nobody knew, so one that is not known here can allow or
// block anything.
func (ev *evaluator) readDoubts(f *File) {
	for _, key := range f.root.duplicateKeys() {
		ev.doubt(ReasonDuplicateSection, key, f.Line(PathOf(key)))
	}
	for i := range f.root.members {
		m := &f.root.members[i]
		line := f.lines.line(m.start())
		s, exact := sectionOf(m.key)
		switch {
		case s == "":
			ev.doubt(ReasonUnknownSection, m.key, line)
		case !exact:
			ev.doubt(ReasonOddSection, m.key, line)
		case m.value.kind != sectionKinds[s] && (s == SectionACLs || s == SectionGrants || s == SectionSSH ||
			s == SectionGroups || s == SectionHosts):
			ev.doubt(ReasonWrongType, m.key, line)
		}
	}
	for _, s := range []Section{SectionACLs, SectionGrants, SectionSSH} {
		list := f.section(s)
		if list == nil || list.kind != kindList {
			continue
		}
		for i := range list.members {
			if v := list.members[i].value; v.kind != kindObject {
				ev.doubt(ReasonWrongType, string(PathOf(s, i)), f.lines.line(v.start))
			}
		}
	}
	for i := range ev.model.ACLs {
		if a := &ev.model.ACLs[i]; a.Action != "accept" {
			ev.doubt(ReasonAction, a.Action, a.Origin.Line)
		}
	}
	if f.section(SectionACLs) == nil && f.section(SectionGrants) == nil {
		ev.doubt(ReasonNoAccessRules, "", 0)
	}
	// Anything but an empty list could be a posture.
	p := f.section(SectionDefaultPosture)
	ev.defaultPosture = p != nil && p.kind != kindNull && (p.kind != kindList || len(p.members) > 0)
}

func (ev *evaluator) access(q Query) Access {
	if len(ev.doubts) > 0 {
		return Access{Answer: Unknown, Reasons: slices.Clone(ev.doubts)}
	}
	from, why := ev.tailnet.party(q.From)
	if why != nil {
		return Access{Answer: Unknown, Reasons: []Reason{*why}}
	}
	to, why := ev.tailnet.party(q.To)
	if why != nil {
		return Access{Answer: Unknown, Reasons: []Reason{*why}}
	}
	proto, port, ok := protocols["tcp"], q.Port, true
	if q.Proto != "" {
		proto, ok = protocol(q.Proto)
	}
	if q.SSHUser != "" {
		if port == 0 {
			port = 22
		}
		// Tailscale SSH only answers on port 22.
		ok = ok && port == 22 && proto == protocols["tcp"]
	}
	hasPorts := usesPorts(proto)
	if !ok || port < 0 || port > maxPort || (hasPorts && port == 0) || (!hasPorts && port != 0) || from.internet {
		return Access{Answer: Unknown, Reasons: []Reason{*reason(ReasonBadQuery, "")}}
	}
	if from.outside {
		// A subnet router often sends its traffic as its own.
		return Access{Answer: Unknown, Reasons: []Reason{*reason(ReasonOutside, q.From.Value)}}
	}
	from4, from6 := from.families()
	if to4, to6 := to.families(); (!from4 || !to4) && (!from6 || !to6) {
		return Access{Answer: Unknown, Reasons: []Reason{*reason(ReasonFamilies, "")}}
	}
	out := ev.network(from, to, port, proto)
	if q.SSHUser == "" {
		return out
	}
	return both(out, ev.ssh(from, to, q.SSHUser))
}

// usesPorts is true for TCP, UDP and SCTP.
func usesPorts(proto int) bool {
	return proto == protocols["tcp"] || proto == protocols["udp"] || proto == protocols["sctp"]
}

// both is for SSH. It needs the connection and the SSH rule.
func both(network, ssh Access) Access {
	v := allOf(verdict{network.Answer, network.Reasons}, verdict{ssh.Answer, ssh.Reasons})
	out := Access{Answer: v.answer, Reasons: v.reasons, SSHCheck: ssh.SSHCheck, More: network.More || ssh.More}
	if v.answer != No {
		out.Rules = append(slices.Clone(network.Rules), ssh.Rules...)
	}
	return out
}

// answers collects what each rule says. Any of them can allow it.
type answers struct {
	out Access
}

func (a *answers) add(o *Origin, v verdict) {
	if v.answer == No {
		return
	}
	if v.answer == Yes || a.out.Answer == "" {
		a.out.Answer = v.answer
	}
	switch {
	case len(a.out.Rules) < maxAnswers:
		a.out.Rules = append(a.out.Rules, RuleAnswer{Path: o.Path, Line: o.Line, Answer: v.answer, Reasons: firstReasons(v.reasons)})
		return
	case v.answer == Yes:
		// One that allows it must not be missing from the list.
		if i := slices.IndexFunc(a.out.Rules, func(r RuleAnswer) bool { return r.Answer == Unknown }); i >= 0 {
			a.out.Rules[i] = RuleAnswer{Path: o.Path, Line: o.Line, Answer: Yes}
		}
	}
	a.out.More = true
}

func (a *answers) access() Access {
	if a.out.Answer == "" {
		a.out.Answer = No
	}
	return a.out
}

func firstReasons(list []Reason) []Reason {
	var out []Reason
	for _, r := range list {
		if len(out) < 5 && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func (ev *evaluator) network(from, to *party, port, proto int) Access {
	var a answers
	m := ev.model
	for i := range m.ACLs {
		r := &m.ACLs[i]
		if v := understood(&r.Origin, r.Src, r.Dst); v.answer != Yes {
			a.add(&r.Origin, v)
			continue
		}
		dst := make([]verdict, len(r.Dst))
		for j, word := range r.Dst {
			hp := SplitHostPorts(word)
			if hp.Ports == "" {
				// What is the host and what is the port is not clear.
				dst[j] = unknown(ReasonPorts, word)
				continue
			}
			dst[j] = allOf(ev.match(hp.Host, to, from, true), matchPorts(hp.Ports, port, proto))
		}
		a.add(&r.Origin, allOf(
			anyOf(dst...), ev.matchAny(r.Src, from, nil, false),
			matchProto(r.Proto, proto), ev.posture(r.SrcPosture),
		))
	}
	for i := range m.Grants {
		r := &m.Grants[i]
		if v := understood(&r.Origin, r.Src, r.Dst); v.answer != Yes {
			a.add(&r.Origin, v)
			continue
		}
		ip := make([]verdict, len(r.IP))
		for j, entry := range r.IP {
			name, ports := splitIP(strings.TrimSpace(entry))
			ip[j] = allOf(matchProto(name, proto), matchPorts(ports, port, proto))
		}
		conditions := []verdict{
			ev.matchAny(r.Src, from, nil, false), ev.matchAny(r.Dst, to, from, true),
			ev.posture(r.SrcPosture),
		}
		if len(r.App) > 0 {
			// The capability may come with a connection of its own. So this
			// does not depend on the ports either.
			conditions = append(conditions, unknown(ReasonApp, r.App[0].Name))
		} else if len(r.IP) == 0 {
			conditions = append(conditions, unknown(ReasonEmptyRule, "ip"))
		} else {
			conditions = append(conditions, anyOf(ip...))
		}
		if len(r.Via) > 0 {
			conditions = append(conditions, unknown(ReasonVia, strings.Join(r.Via, ", ")))
		}
		if ev.tailnet.Headscale {
			// Older versions do not have grants.
			conditions = append(conditions, unknown(ReasonOnHeadscale, string(SectionGrants)))
		}
		a.add(&r.Origin, allOf(conditions...))
	}
	return a.access()
}

func (ev *evaluator) ssh(from, to *party, user string) Access {
	var a answers
	accept, check := false, false
	for i := range ev.model.SSH {
		r := &ev.model.SSH[i]
		v := understood(&r.Origin, r.Src, r.Dst, r.Users)
		if v.answer == Yes {
			v = allOf(
				ev.matchAny(r.Src, from, nil, false), ev.matchAny(r.Dst, to, from, true),
				matchSSHUser(r.Users, user), ev.posture(r.SrcPosture),
			)
		}
		if slices.Contains(r.Src, "*") || slices.Contains(r.Dst, "*") {
			v = allOf(v, unknown(ReasonSSHWildcard, "*")) // The server refuses it.
		}
		if v.answer != No {
			switch r.Action {
			case "accept":
				accept = true
			case "check":
				check = true
			default:
				v = allOf(v, unknown(ReasonAction, r.Action))
			}
		}
		a.add(&r.Origin, v)
	}
	out := a.access()
	out.SSHCheck = check
	if accept && check && out.Answer == Yes {
		out.Answer = Unknown
		out.Reasons = append(out.Reasons, *reason(ReasonSSHMixed, ""))
	}
	return out
}

func matchSSHUser(users []string, user string) verdict {
	list := make([]verdict, len(users))
	for i, u := range users {
		switch {
		case u == "autogroup:nonroot":
			list[i] = yesNo(user != "root")
		case u == "*" || strings.Contains(u, ":"):
			list[i] = unknown(ReasonSSHUser, u)
		default:
			list[i] = yesNo(u == user)
		}
	}
	return anyOf(list...)
}

// understood comes before everything else about a rule. If it has fields that
// are not known, or a list is missing, it may say more than was read. So it
// is unknown, even if what was read does not fit.
func understood(o *Origin, lists ...[]string) verdict {
	switch {
	case !o.Editable():
		return unknown(ReasonRuleShape, string(o.Issues[0]))
	case len(o.Extra) > 0:
		return unknown(ReasonRuleShape, o.Extra[0])
	case slices.ContainsFunc(lists, func(l []string) bool { return len(l) == 0 }):
		return unknown(ReasonEmptyRule, "")
	}
	return verdict{answer: Yes}
}

func (ev *evaluator) posture(list []string) verdict {
	switch {
	case len(list) > 0:
		return unknown(ReasonPosture, strings.Join(list, ", "))
	case ev.defaultPosture:
		return unknown(ReasonPosture, string(SectionDefaultPosture))
	}
	return verdict{answer: Yes}
}

// matchProto compares a rule's protocol. Without one a rule is for TCP, UDP
// and ICMP.
func matchProto(rule string, want int) verdict {
	if rule == "" {
		if want == protocols["tcp"] || want == protocols["udp"] || want == protocols["icmp"] {
			return verdict{answer: Yes}
		}
		return unknown(ReasonProtocol, strconv.Itoa(want))
	}
	n, ok := protocol(rule)
	if !ok {
		return unknown(ReasonProtocol, rule)
	}
	return yesNo(n == want)
}

func matchPorts(spec string, port, proto int) verdict {
	set, ok := parsePorts(spec)
	switch {
	case !ok:
		return unknown(ReasonPorts, spec)
	case usesPorts(proto):
		return yesNo(set.has(port))
	case !set.all():
		return unknown(ReasonPorts, spec)
	}
	return verdict{answer: Yes}
}

// matchAny matches a list of selectors. An empty one matches nothing.
func (ev *evaluator) matchAny(words []string, p, other *party, dst bool) verdict {
	list := make([]verdict, len(words))
	for i, w := range words {
		list[i] = ev.match(w, p, other, dst)
	}
	return anyOf(list...)
}

// match says if a selector covers a party. For a destination (dst), other is
// the source, which autogroup:self needs.
func (ev *evaluator) match(word string, p, other *party, dst bool) verdict {
	k := KindOf(word, ev.names.hosts)
	if ev.tailnet.Headscale && slices.Contains(notOnHeadscale, k) {
		return unknown(ReasonOnHeadscale, word)
	}
	switch k {
	case SelectAny:
		return ev.matchWildcard(word, p, dst)
	case SelectAutogroup:
		return ev.matchAutogroup(word, p, other, dst)
	case SelectIP, SelectCIDR:
		return matchAddress(word, p)
	case SelectHost:
		return ev.matchHost(word, p)
	case SelectTag:
		return matchIdentity(word, p, func() verdict { return yesNo(slices.Contains(p.tags, word)) })
	case SelectGroup:
		return matchIdentity(word, p, func() verdict { return ev.matchGroup(word, p) })
	case SelectUser:
		return matchIdentity(word, p, func() verdict { return ev.matchUser(word, p) })
	case SelectUserDomain:
		domain, ok := strings.CutPrefix(word, "user:*@")
		return matchIdentity(word, p, func() verdict {
			switch {
			case p.login == "":
				return verdict{answer: No}
			case !ok || domain == "" || strings.Contains(domain, "@"):
				return unknown(ReasonSelector, word)
			}
			_, have, _ := strings.Cut(p.login, "@")
			return yesNo(strings.EqualFold(have, domain))
		})
	}
	return unknown(ReasonSelector, word)
}

// matchIdentity is for selectors that name users or tags. They never cover
// the internet, or an address that is not a device's.
func matchIdentity(word string, p *party, match func() verdict) verdict {
	switch {
	case p.internet || p.outside:
		return verdict{answer: No}
	case p.shared:
		return unknown(ReasonShared, word)
	case !p.identityKnown:
		return unknown(ReasonIdentity, word)
	}
	return match()
}

func (ev *evaluator) matchUser(word string, p *party) verdict {
	if p.login == "" {
		return verdict{answer: No} // It has tags.
	}
	return ev.sameUser(word, word, p.login)
}

func (ev *evaluator) sameUser(word, a, b string) verdict {
	answer := sameLogin(a, b, ev.tailnet.Headscale)
	if answer == Unknown {
		return unknown(ReasonLogin, word)
	}
	return verdict{answer: answer}
}

func (ev *evaluator) matchGroup(word string, p *party) verdict {
	if p.login == "" {
		return verdict{answer: No} // A device with tags is in no group.
	}
	var found *NamedList
	for i := range ev.model.Groups {
		if ev.model.Groups[i].Name == word {
			found = &ev.model.Groups[i]
		}
	}
	// A group of the name group:name@domain can be synced from outside, and
	// then have other members as well.
	if found == nil || !found.Origin.Editable() || strings.Contains(word, "@") {
		return unknown(ReasonGroup, word)
	}
	list := make([]verdict, len(found.Values))
	for i, member := range found.Values {
		if KindOf(member, nil) == SelectUser {
			list[i] = ev.matchUser(member, p)
		} else {
			list[i] = unknown(ReasonGroup, member)
		}
	}
	return anyOf(list...)
}

func (ev *evaluator) matchWildcard(word string, p *party, dst bool) verdict {
	switch {
	case p.shared:
		return unknown(ReasonShared, word)
	case p.stranger:
		return unknown(ReasonIdentity, word)
	case !p.internet && !p.outside:
		return verdict{answer: Yes}
	case !dst:
		return unknown(ReasonOutside, word)
	case ev.tailnet.Headscale:
		// Depends on the version: all addresses, or only those of the tailnet.
		return unknown(ReasonWildcard, word)
	}
	return verdict{answer: Yes}
}

func (ev *evaluator) matchAutogroup(word string, p, other *party, dst bool) verdict {
	name := strings.TrimPrefix(word, "autogroup:")
	switch name {
	case "internet":
		return matchInternet(word, p, dst)
	case "tagged":
		return matchIdentity(word, p, func() verdict { return yesNo(len(p.tags) > 0) })
	case "member":
		return matchIdentity(word, p, func() verdict { return ev.matchMember(word, p) })
	case "self":
		if !dst || other == nil {
			return unknown(ReasonAutogroup, word)
		}
		return matchIdentity(word, p, func() verdict {
			if p.login == "" {
				return verdict{answer: No}
			}
			return matchIdentity(word, other, func() verdict {
				if other.login == "" {
					return verdict{answer: No}
				}
				return ev.sameUser(word, p.login, other.login)
			})
		})
	}
	if slices.Contains(roles, name) {
		return matchIdentity(word, p, func() verdict { return ev.matchRole(word, name, p) })
	}
	// autogroup:shared and autogroup:danger-all depend on what is shared.
	return unknown(ReasonAutogroup, word)
}

func (ev *evaluator) matchMember(word string, p *party) verdict {
	switch {
	case p.login == "":
		return verdict{answer: No}
	case ev.tailnet.Headscale:
		return verdict{answer: Yes} // It has no other users.
	case p.user == nil:
		return unknown(ReasonUserData, word)
	case p.user.Type == "" || p.user.Type == "member":
		return verdict{answer: Yes}
	}
	return unknown(ReasonUserData, word)
}

// matchRole only says No for a plain member. Whether a role also counts as
// another one (an owner as an admin) is up to the server.
func (ev *evaluator) matchRole(word, name string, p *party) verdict {
	switch {
	case p.login == "":
		return verdict{answer: No}
	case ev.tailnet.Headscale:
		return unknown(ReasonOnHeadscale, word)
	case p.user == nil || (p.user.Type != "" && p.user.Type != "member"):
		return unknown(ReasonUserData, word)
	case p.user.Role == name:
		return verdict{answer: Yes}
	case p.user.Role == "member":
		return verdict{answer: No}
	}
	return unknown(ReasonUserData, word)
}

func matchInternet(word string, p *party, dst bool) verdict {
	switch {
	case !dst:
		return unknown(ReasonAutogroup, word)
	case p.internet:
		return verdict{answer: Yes}
	case !p.outside:
		// A device is not on the internet. But an address that may be one
		// needs an answer only if it is not in the tailnet's ranges.
		if p.identityKnown || tailnetV4.Contains(p.exact) || tailnetV6.Contains(p.exact) {
			return verdict{answer: No}
		}
		return unknown(ReasonIdentity, word)
	case p.exact.IsPrivate() || p.exact.IsLoopback() || p.exact.IsLinkLocalUnicast():
		return verdict{answer: No}
	}
	return unknown(ReasonInternetOnly, word)
}

func (ev *evaluator) matchHost(word string, p *party) verdict {
	var found *Host
	for i := range ev.model.Hosts {
		if ev.model.Hosts[i].Name == word {
			found = &ev.model.Hosts[i]
		}
	}
	if found == nil || !found.Origin.Editable() || (!isAddress(found.Address) && !isPrefix(found.Address)) {
		return unknown(ReasonHost, word)
	}
	return matchAddress(found.Address, p)
}

func matchAddress(word string, p *party) verdict {
	prefix, ok := parsePrefix(word)
	if !ok {
		a, ok := parseAddress(word)
		if !ok {
			return unknown(ReasonSelector, word)
		}
		prefix = netip.PrefixFrom(a, a.BitLen())
	}
	switch {
	case prefix != prefix.Masked() || prefix.Addr().Is4In6():
		return unknown(ReasonPrefix, word)
	case p.internet && slices.ContainsFunc(privateRanges, func(r netip.Prefix) bool { return within(prefix, r) }):
		return verdict{answer: No}
	case p.internet || (p.outside && prefix.Bits() == 0):
		return unknown(ReasonInternetOnly, word)
	case p.shared:
		return unknown(ReasonShared, word)
	case p.stranger:
		return unknown(ReasonIdentity, word)
	case p.outside || p.exact.IsValid():
		if prefix.Contains(p.exact) {
			return verdict{answer: Yes}
		}
		if !p.outside && !p.addressesKnown {
			return unknown(ReasonAddresses, word)
		}
		// It may count for the whole device if it has another address of it.
		if slices.ContainsFunc(p.addresses, prefix.Contains) {
			return unknown(ReasonSomeAddress, word)
		}
		return verdict{answer: No}
	case !p.addressesKnown:
		return unknown(ReasonAddresses, word)
	}
	n := 0
	for _, a := range p.addresses {
		if prefix.Contains(a) {
			n++
		}
	}
	switch n {
	case 0:
		return verdict{answer: No}
	case len(p.addresses):
		return verdict{answer: Yes}
	}
	return unknown(ReasonSomeAddress, word)
}

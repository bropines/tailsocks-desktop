package policy

// "What will lock you out". Android only compares the server's previews
// (PolicyPipeline.kt, c2224f4b; here ComparePreviews). This works it out from
// the two texts, and also covers SSH, exit nodes and subnet routers.

import (
	"slices"
	"strings"
)

// Outcome says what a change does to a way that is open now.
type Outcome string

const (
	// The new policy certainly allows it, and nothing else that is compared
	// here makes it unclear. NotEvaluated still applies.
	Stays Outcome = "stays"
	// It is certainly allowed now, and certainly not after the change.
	Lost Outcome = "lost"
	// Anything else.
	OutcomeUnknown Outcome = "unknown"
)

// WayKind says which way it is.
type WayKind string

const (
	WayPort     WayKind = "port"      // to this device
	WaySSH      WayKind = "ssh"       // to this device, with Tailscale SSH
	WayExitNode WayKind = "exit_node" // from this device to the internet
	WaySubnet   WayKind = "subnet"    // from this device to an address behind a router
	WayOther    WayKind = "other"     // from LockoutRequest.Others
)

// LockoutRequest says which ways matter. Before is the version on the server,
// and After is the edited one.
type LockoutRequest struct {
	Before  string   `json:"before"`
	After   string   `json:"after"`
	Tailnet *Tailnet `json:"tailnet,omitempty"`
	// This device, with its user, tags and addresses. It does not have to be
	// in Tailnet.
	Device Device `json:"device"`
	// Where the admin connects from. If it is empty or this device's own
	// address, it is another device of AdminLogin. Without that it is one of
	// this device's user. If there is neither, nothing leads to this device.
	AdminAddress string `json:"adminAddress,omitempty"`
	AdminLogin   string `json:"adminLogin,omitempty"`
	// TCP ports of this device. Without any it is 22 and 443, as in Android.
	Ports []int `json:"ports,omitempty"`
	// The user for Tailscale SSH on this device, if that is used.
	SSHUser string `json:"sshUser,omitempty"`
	// This device uses an exit node.
	ExitNode bool `json:"exitNode,omitempty"`
	// Addresses that this device reaches through subnet routers, such as that
	// of the admin's server, and their TCP ports (443 without any).
	SubnetAddresses []string `json:"subnetAddresses,omitempty"`
	SubnetPorts     []int    `json:"subnetPorts,omitempty"`
	// Other connections that must stay.
	Others []Query `json:"others,omitempty"`
}

// Way is a connection before and after the change.
type Way struct {
	Kind    WayKind  `json:"kind"`
	Query   Query    `json:"query"`
	Outcome Outcome  `json:"outcome"`
	Before  Access   `json:"before"`
	After   Access   `json:"after"`
	Reasons []Reason `json:"reasons,omitempty"`
}

// Lockout says what a change does. NotOpen are the ways that are certainly
// closed already, so they cannot be lost.
type Lockout struct {
	// Lost if any way is lost, otherwise unknown if any is unknown or there
	// is none, otherwise stays.
	Outcome      Outcome  `json:"outcome"`
	Ways         []Way    `json:"ways,omitempty"`
	NotOpen      []Way    `json:"notOpen,omitempty"`
	Reasons      []Reason `json:"reasons,omitempty"`
	NotEvaluated []Aspect `json:"notEvaluated"`
}

// CheckLockout compares the ways before and after a change. It never asks the
// server. If it can, the page also shows ComparePreviews, next to this.
//
//	l := policy.CheckLockout(policy.LockoutRequest{
//		Before: serverText, After: draft.Text, Tailnet: tailnet,
//		Device: self, AdminAddress: "100.64.0.7", SSHUser: "root",
//	})
//	if l.Outcome != policy.Stays { /* ask first */ }
func CheckLockout(r LockoutRequest) Lockout {
	out := Lockout{NotEvaluated: NotEvaluated()}
	before, after := newEvaluator(r.Before, r.Tailnet), newEvaluator(r.After, r.Tailnet)
	c := compareForLockout(r.Before, r.After)
	for _, w := range r.ways() {
		w.Before, w.After = before.access(w.Query), after.access(w.Query)
		c.decide(&w, after.tailnet)
		if w.Before.Answer == No {
			out.NotOpen = append(out.NotOpen, w)
		} else {
			out.Ways = append(out.Ways, w)
		}
	}
	has := func(o Outcome) bool {
		return slices.ContainsFunc(out.Ways, func(w Way) bool { return w.Outcome == o })
	}
	switch {
	case has(Lost):
		out.Outcome = Lost
	case has(OutcomeUnknown):
		out.Outcome = OutcomeUnknown
	case len(out.Ways) == 0:
		out.Outcome = OutcomeUnknown
		out.Reasons = append(out.Reasons, *reason(ReasonNothingKnown, ""))
	default:
		out.Outcome = Stays
	}
	return out
}

func (r *LockoutRequest) ways() []Way {
	var out []Way
	self := Endpoint{Kind: EndpointDevice, Device: &r.Device}
	if admin, ok := r.admin(); ok {
		for _, port := range portsOr(r.Ports, 22, 443) {
			out = append(out, Way{Kind: WayPort, Query: Query{From: admin, To: self, Port: port}})
		}
		if r.SSHUser != "" {
			out = append(out, Way{Kind: WaySSH, Query: Query{From: admin, To: self, SSHUser: r.SSHUser}})
		}
	}
	if r.ExitNode {
		out = append(out, Way{Kind: WayExitNode, Query: Query{From: self, To: Endpoint{Kind: EndpointInternet}, Port: 443}})
	}
	for _, a := range r.SubnetAddresses {
		for _, port := range portsOr(r.SubnetPorts, 443) {
			to := Endpoint{Kind: EndpointAddress, Value: a}
			out = append(out, Way{Kind: WaySubnet, Query: Query{From: self, To: to, Port: port}})
		}
	}
	for _, q := range r.Others {
		out = append(out, Way{Kind: WayOther, Query: q})
	}
	return out
}

func portsOr(ports []int, usual ...int) []int {
	if len(ports) == 0 {
		return usual
	}
	return ports
}

func (r *LockoutRequest) admin() (Endpoint, bool) {
	if s := strings.TrimSpace(r.AdminAddress); s != "" {
		a, ok := parseAddress(s)
		if !ok || !slices.Contains(parseAddresses(r.Device.Addresses), a.Unmap()) {
			return Endpoint{Kind: EndpointAddress, Value: s}, true
		}
	}
	login := r.AdminLogin
	if login == "" && len(r.Device.Tags) == 0 {
		login = r.Device.User
	}
	return Endpoint{Kind: EndpointUser, Value: login}, login != ""
}

// comparison is what changes besides the rules.
type comparison struct {
	broken bool // one of the texts cannot be read
	// Sections that can break a connection without any rule. They are not
	// worked out, so a change of one makes everything unknown.
	options []string
	// Who may approve exit nodes and routes changed.
	approvers bool
	before    map[string][]string // the owners of tags
	after     map[string][]string
}

func compareForLockout(beforeText, afterText string) *comparison {
	before, issueBefore := parse(beforeText)
	after, issueAfter := parse(afterText)
	if issueBefore != nil || issueAfter != nil {
		return &comparison{broken: true}
	}
	same := func(s Section) bool {
		a, b := before.section(s), after.section(s)
		return (a == nil) == (b == nil) && meaning(a) == meaning(b)
	}
	c := &comparison{
		approvers: !same(SectionAutoApprovers),
		before:    ownersOf(before), after: ownersOf(after),
	}
	for _, s := range []Section{
		SectionDERPMap, SectionRandomizePort, SectionDisableIPv4, SectionCGNATRoute,
		SectionAttrConfig, SectionExternalTailnet,
	} {
		if !same(s) {
			c.options = append(c.options, string(s))
		}
	}
	if !slices.Equal(riskyAttrs(before), riskyAttrs(after)) {
		c.options = append(c.options, string(SectionNodeAttrs))
	}
	return c
}

// harmlessAttrs do not change if a device can be reached.
var harmlessAttrs = []string{"funnel", "drive:share", "drive:access", "cache-network-maps"}

// riskyAttrs returns what nodeAttrs says besides them.
func riskyAttrs(f *File) []string {
	list := f.section(SectionNodeAttrs)
	if list == nil {
		return nil
	}
	if list.kind != kindList {
		return []string{meaning(list)}
	}
	var out []string
	for i := range list.members {
		v := list.members[i].value
		attrs, only := valueOf(v).get("attr").onlyStrings()
		if only && len(attrs) > 0 && len(v.members) == 2 && v.field("target") != nil &&
			!slices.ContainsFunc(attrs, func(a string) bool { return !slices.Contains(harmlessAttrs, a) }) {
			continue
		}
		out = append(out, meaning(v))
	}
	return out
}

// ownersOf returns the sorted owners of each tag. Those of a tag that is not
// clear are left out, as if it was not there.
func ownersOf(f *File) map[string][]string {
	out := map[string][]string{}
	for _, t := range f.namedLists(PathOf(SectionTagOwners)) {
		if t.Origin.Editable() {
			owners := append([]string{}, t.Values...)
			slices.Sort(owners)
			out[t.Name] = slices.Compact(owners)
		}
	}
	return out
}

func (c *comparison) decide(w *Way, t *Tailnet) {
	switch {
	case w.After.Answer == Unknown:
		w.Outcome = OutcomeUnknown
		w.Reasons = w.After.allReasons()
		return
	case w.After.Answer == No && w.Before.Answer == Yes:
		w.Outcome = Lost
		return
	case w.After.Answer == No:
		// Maybe it was never open. But if it was, it is lost.
		w.Outcome = OutcomeUnknown
		w.Reasons = append(w.Before.allReasons(), *reason(ReasonClosedAfter, ""))
		return
	}
	if c.broken {
		w.Reasons = append(w.Reasons, *reason(ReasonBeforeBroken, ""))
	}
	for _, o := range c.options {
		w.Reasons = append(w.Reasons, *reason(ReasonOption, o))
	}
	if w.After.SSHCheck && (!w.Before.SSHCheck || w.Before.Answer != Yes) {
		w.Reasons = append(w.Reasons, *reason(ReasonNewCheck, ""))
	}
	for _, e := range []Endpoint{w.Query.From, w.Query.To} {
		if p, _ := t.party(e); p != nil {
			w.Reasons = append(w.Reasons, c.tagReasons(p)...)
		}
	}
	if c.throughRouter(w, t) {
		// The router's tags are not known. Their owners and the approvers
		// decide if its routes stay.
		if c.approvers {
			w.Reasons = append(w.Reasons, *reason(ReasonApprovers, ""))
		}
		for _, tag := range c.changedTags() {
			w.Reasons = append(w.Reasons, *reason(ReasonTagOwners, tag))
		}
	}
	w.Outcome = Stays
	if len(w.Reasons) > 0 {
		w.Outcome = OutcomeUnknown
		w.Reasons = firstReasons(w.Reasons)
	}
}

// throughRouter is true if the way needs an exit node or a subnet router.
// Every address that is not certainly a device's could be behind one.
func (c *comparison) throughRouter(w *Way, t *Tailnet) bool {
	if w.Kind == WaySubnet || w.Kind == WayExitNode {
		return true
	}
	p, _ := t.party(w.Query.To)
	return p != nil && (p.internet || p.outside || p.stranger)
}

// tagReasons says which tags could be lost. The server may refuse a policy
// without a device's tag, or take the tag away. If its owners changed, the
// device may lose it when it signs in again.
func (c *comparison) tagReasons(p *party) []Reason {
	var out []Reason
	for _, tag := range p.tags {
		old, wasDefined := c.before[tag]
		now, isDefined := c.after[tag]
		if !wasDefined || !isDefined || !slices.Equal(old, now) {
			out = append(out, *reason(ReasonTagOwners, tag))
		}
	}
	return out
}

func (c *comparison) changedTags() []string {
	var out []string
	for tag, owners := range c.before {
		if now, ok := c.after[tag]; !ok || !slices.Equal(owners, now) {
			out = append(out, tag)
		}
	}
	slices.Sort(out)
	return out
}

func (a *Access) allReasons() []Reason {
	list := slices.Clone(a.Reasons)
	for i := range a.Rules {
		for _, r := range a.Rules[i].Reasons {
			r.Line = a.Rules[i].Line
			list = append(list, r)
		}
	}
	return firstReasons(list)
}

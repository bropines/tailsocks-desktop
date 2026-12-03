package policy

// What the words of a policy name, and where each can be used. The tables are
// those of Android's Selectors.kt, SelectorRules.kt and Definitions.kt
// (c2224f4b).

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SelectorKind says what a word in a rule names.
type SelectorKind string

const (
	SelectAny        SelectorKind = "any" // *
	SelectAutogroup  SelectorKind = "autogroup"
	SelectGroup      SelectorKind = "group"
	SelectTag        SelectorKind = "tag"
	SelectUser       SelectorKind = "user"        // alice@example.com, alice@github, or Headscale's alice@
	SelectUserDomain SelectorKind = "user-domain" // user:*@example.com
	SelectHost       SelectorKind = "host"        // a name from "hosts"
	SelectIP         SelectorKind = "ip"
	SelectCIDR       SelectorKind = "cidr"
	SelectIPRange    SelectorKind = "ip-range" // only in ipsets
	SelectIPSet      SelectorKind = "ipset"
	SelectService    SelectorKind = "service" // svc:name
	SelectPosture    SelectorKind = "posture"
	SelectLocalpart  SelectorKind = "localpart" // only in the users of SSH rules
	SelectExternal   SelectorKind = "external"  // group://tailnet/name: of another tailnet
	SelectUnknown    SelectorKind = "unknown"
)

// KindOf says what a word names. hosts are the names that the file defines.
//
//	policy.KindOf("tag:web", nil) // policy.SelectTag
func KindOf(s string, hosts map[string]bool) SelectorKind {
	for _, p := range []struct {
		prefix string
		kind   SelectorKind
	}{
		{"autogroup:", SelectAutogroup},
		{"group://", SelectExternal}, {"tag://", SelectExternal},
		{"group:", SelectGroup}, {"tag:", SelectTag}, {"ipset:", SelectIPSet},
		{"svc:", SelectService}, {"posture:", SelectPosture}, {"localpart:", SelectLocalpart},
	} {
		if strings.HasPrefix(s, p.prefix) {
			return p.kind
		}
	}
	first, second, isRange := strings.Cut(s, "-")
	switch {
	case s == "*":
		return SelectAny
	case strings.HasPrefix(s, "user:") && strings.Contains(s, "@"):
		return SelectUserDomain
	case hosts[s]:
		return SelectHost
	case isAddress(s):
		return SelectIP
	case isPrefix(s):
		return SelectCIDR
	case isRange && isAddress(strings.TrimSpace(first)) && isAddress(strings.TrimSpace(second)):
		return SelectIPRange
	case strings.Contains(s, "@"):
		return SelectUser
	}
	return SelectUnknown
}

// parseAddress reads an address without a zone. An IPv6 address can be in
// brackets.
func parseAddress(s string) (netip.Addr, bool) {
	if inner, ok := strings.CutPrefix(s, "["); ok {
		if s, ok = strings.CutSuffix(inner, "]"); !ok || !strings.Contains(s, ":") {
			return netip.Addr{}, false
		}
	}
	a, err := netip.ParseAddr(s)
	return a, err == nil && a.Zone() == ""
}

// parsePrefix reads an address with the length of its prefix.
func parsePrefix(s string) (netip.Prefix, bool) {
	address, bits, ok := strings.Cut(s, "/")
	if !ok {
		return netip.Prefix{}, false
	}
	a, ok := parseAddress(address)
	n, valid := parsePort(bits)
	if !ok || !valid || n > a.BitLen() {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(a, n), true
}

func isAddress(s string) bool { _, ok := parseAddress(s); return ok }
func isPrefix(s string) bool  { _, ok := parsePrefix(s); return ok }

// HostPorts is a destination of an ACL or a test. Ports is empty if there are
// none, or they are not ports.
type HostPorts struct {
	Host  string `json:"host"`
	Ports string `json:"ports,omitempty"`
}

var portSpec = regexp.MustCompile(`^(\*|\d{1,5}(-\d{1,5})?(,\s*\d{1,5}(-\d{1,5})?)*)$`)

// SplitHostPorts splits a destination at its last colon. An IPv6 address
// needs brackets, because its last part could be a port.
//
//	policy.SplitHostPorts("tag:web:80,443") // {"tag:web", "80,443"}
func SplitHostPorts(dst string) HostPorts {
	cut := strings.LastIndexByte(dst, ':')
	if cut <= 0 {
		return HostPorts{Host: dst}
	}
	host, ports := dst[:cut], dst[cut+1:]
	if !portSpec.MatchString(ports) || (!strings.HasPrefix(host, "[") && isAddress(dst)) {
		return HostPorts{Host: dst}
	}
	return HostPorts{host, ports}
}

// splitIP splits an "ip" entry of a grant: "*", "443", "tcp:443", "icmp:*".
func splitIP(s string) (proto, ports string) {
	if proto, ports, ok := strings.Cut(s, ":"); ok && proto != "" {
		return proto, ports
	}
	return "", s
}

// Slot is a place in the policy that takes a selector.
type Slot string

const (
	SlotACLSrc     Slot = "acl-src"
	SlotACLDst     Slot = "acl-dst" // without its ports
	SlotGrantSrc   Slot = "grant-src"
	SlotGrantDst   Slot = "grant-dst"
	SlotGrantVia   Slot = "grant-via"
	SlotSSHSrc     Slot = "ssh-src"
	SlotSSHDst     Slot = "ssh-dst"
	SlotSSHUser    Slot = "ssh-user" // a login name on the computer
	SlotNodeTarget Slot = "node-target"
	SlotTagOwner   Slot = "tag-owner"
	SlotApprover   Slot = "approver"
	SlotTestSrc    Slot = "test-src"
	SlotTestDst    Slot = "test-dst" // without its port
	SlotSSHTestSrc Slot = "ssh-test-src"
	SlotSSHTestDst Slot = "ssh-test-dst"
	SlotMember     Slot = "group-member"
	SlotPosture    Slot = "posture"
	SlotRelaySrc   Slot = "relay-src"   // who can use peer relays
	SlotRelayDst   Slot = "relay-dst"   // the peer relays
	SlotRemoteFrom Slot = "remote-from" // who manages TailSocks on other devices
	SlotRemoteTo   Slot = "remote-to"   // whose devices that are
)

var (
	accessSrc = []SelectorKind{
		SelectAny, SelectAutogroup, SelectGroup, SelectTag, SelectUser,
		SelectUserDomain, SelectHost, SelectIP, SelectCIDR, SelectIPSet,
	}
	accessDst  = append(slices.Clone(accessSrc), SelectService)
	identities = []SelectorKind{SelectAutogroup, SelectGroup, SelectTag, SelectUser}

	// slotKinds says what each place takes on Tailscale.
	slotKinds = map[Slot][]SelectorKind{
		SlotACLSrc:   accessSrc,
		SlotGrantSrc: append(slices.Clone(accessSrc), SelectExternal),
		SlotACLDst:   accessDst,
		SlotGrantDst: accessDst,
		SlotGrantVia: {SelectTag},
		SlotSSHSrc:   identities,
		SlotSSHDst:   {SelectAutogroup, SelectTag, SelectUser},
		SlotSSHUser:  {SelectAutogroup, SelectLocalpart, SelectUnknown, SelectAny},
		SlotNodeTarget: {
			SelectAny, SelectAutogroup, SelectGroup, SelectTag, SelectUser,
			SelectHost, SelectIP, SelectCIDR,
		},
		SlotTagOwner:   identities,
		SlotApprover:   identities,
		SlotTestSrc:    {SelectGroup, SelectTag, SelectUser, SelectHost, SelectIP},
		SlotTestDst:    {SelectGroup, SelectTag, SelectUser, SelectHost, SelectIP, SelectService},
		SlotSSHTestSrc: {SelectGroup, SelectTag, SelectUser},
		SlotSSHTestDst: {SelectAutogroup, SelectTag, SelectUser, SelectHost, SelectIP},
		SlotMember:     {SelectUser},
		SlotPosture:    {SelectPosture},
		SlotRelaySrc:   accessSrc,
		SlotRelayDst:   accessSrc,
		SlotRemoteFrom: identities,
		SlotRemoteTo:   identities,
	}

	notOnHeadscale = []SelectorKind{
		SelectUserDomain, SelectIPSet, SelectService, SelectPosture,
		SelectExternal, SelectIPRange, SelectLocalpart,
	}

	// roles are the autogroups that are roles of users.
	roles = []string{"admin", "owner", "it-admin", "network-admin", "billing-admin", "auditor"}

	// knownAutogroups has Headscale's too, and those of the users of SSH rules.
	knownAutogroups = append([]string{"member", "tagged", "self", "internet", "nonroot", "shared", "danger-all"}, roles...)

	forAccess = append([]string{"member", "tagged"}, roles...)

	slotAutogroups = map[Slot][]string{
		SlotACLSrc:     append([]string{"shared", "danger-all"}, forAccess...),
		SlotGrantSrc:   append([]string{"shared", "danger-all"}, forAccess...),
		SlotACLDst:     append([]string{"self", "internet"}, forAccess...),
		SlotGrantDst:   append([]string{"self", "internet"}, forAccess...),
		SlotSSHSrc:     {"member", "tagged"},
		SlotSSHDst:     {"member", "tagged", "self"},
		SlotSSHTestDst: {"member", "tagged", "self"},
		SlotSSHUser:    {"nonroot"},
		SlotNodeTarget: forAccess,
		SlotTagOwner:   forAccess,
		SlotApprover:   forAccess,
		SlotRelaySrc:   forAccess,
		SlotRelayDst:   {"member", "tagged"},
		SlotRemoteFrom: {"member"},
		SlotRemoteTo:   {"self"},
	}

	// headscaleAutogroups is Headscale's own table (policy v2).
	headscaleAutogroups = map[Slot][]string{
		SlotACLSrc:     {"member", "tagged", "danger-all"},
		SlotGrantSrc:   {"member", "tagged", "danger-all"},
		SlotACLDst:     {"internet", "member", "tagged", "self"},
		SlotGrantDst:   {"internet", "member", "tagged", "self"},
		SlotSSHSrc:     {"member", "tagged"},
		SlotSSHDst:     {"member", "tagged", "self"},
		SlotSSHTestDst: {"member", "tagged", "self"},
		SlotSSHUser:    {"nonroot"},
		SlotNodeTarget: {"member", "tagged"},
		SlotRelaySrc:   {"member", "tagged"},
		SlotRelayDst:   {"member", "tagged"},
		SlotRemoteFrom: {"member"},
		SlotRemoteTo:   {"self"},
	}
)

// Problem says why a word cannot be where it is.
type Problem string

const (
	ProblemNone           Problem = ""
	ProblemEmpty          Problem = "empty"
	ProblemNotAllowedHere Problem = "not_allowed_here"
	ProblemUndefined      Problem = "undefined"
	ProblemNotOnHeadscale Problem = "not_on_headscale"
	ProblemBadPorts       Problem = "bad_ports"
	ProblemNeedsOnePort   Problem = "needs_one_port"
	ProblemUnknownForm    Problem = "unknown_form"
	// Not among the autogroups that Android knows. It can be a newer one.
	ProblemUnknownAutogroup Problem = "unknown_autogroup"
)

// SlotKinds says which kinds of selectors a place takes.
//
//	kinds := policy.SlotKinds(policy.SlotGrantVia, false) // [tag]
func SlotKinds(slot Slot, headscale bool) []SelectorKind {
	var out []SelectorKind
	for _, k := range slotKinds[slot] {
		if !headscale || !slices.Contains(notOnHeadscale, k) {
			out = append(out, k)
		}
	}
	return out
}

// SlotAutogroups says which autogroups a place takes.
//
//	policy.SlotAutogroups(policy.SlotSSHUser, false) // [autogroup:nonroot]
func SlotAutogroups(slot Slot, headscale bool) []string {
	var out []string
	for _, name := range slotAutogroups[slot] {
		if !headscale || slices.Contains(headscaleAutogroups[slot], name) {
			out = append(out, "autogroup:"+name)
		}
	}
	return out
}

var localpart = regexp.MustCompile(`^localpart:\*@.+$`)

// CheckSelector says why a word cannot be in a place. The model says which
// names are defined.
//
//	if p := policy.CheckSelector("group:ops", policy.SlotACLSrc, m, false); p != policy.ProblemNone {
//		fmt.Println(p)
//	}
func CheckSelector(word string, slot Slot, m *Model, headscale bool) Problem {
	return checkSelector(word, slot, m.names(), headscale)
}

func checkSelector(word string, slot Slot, names *names, headscale bool) Problem {
	v := strings.TrimSpace(word)
	if v == "" {
		return ProblemEmpty
	}
	isAutogroup := strings.HasPrefix(v, "autogroup:")
	if slot == SlotSSHUser && !isAutogroup {
		switch {
		case v == "*" && headscale:
			return ProblemNotOnHeadscale
		case strings.HasPrefix(v, "localpart:") && headscale && !localpart.MatchString(v):
			return ProblemUnknownForm
		}
		return ProblemNone
	}
	if isAutogroup {
		return checkAutogroup(v, slot, headscale)
	}
	k := KindOf(v, names.hosts)
	takes := slotKinds[slot]
	switch {
	case k == SelectUnknown && slices.Contains(takes, SelectHost):
		return ProblemUndefined // A host that the file does not define yet.
	case k == SelectUnknown:
		return ProblemUnknownForm
	case !slices.Contains(takes, k):
		return ProblemNotAllowedHere
	case headscale && slices.Contains(notOnHeadscale, k):
		return ProblemNotOnHeadscale
	}
	defined := true
	switch k {
	case SelectGroup:
		// A group that is synced from outside (group:name@domain) is not
		// defined in the file.
		defined = strings.Contains(v, "@") || names.groups[v]
	case SelectTag:
		defined = names.tags[v]
	case SelectIPSet:
		defined = names.ipsets[v]
	case SelectPosture:
		defined = names.postures[v]
	case SelectExternal:
		_, rest, _ := strings.Cut(v, "://")
		alias, _, _ := strings.Cut(rest, "/")
		defined = names.external[alias]
	}
	if !defined {
		return ProblemUndefined
	}
	return ProblemNone
}

func checkAutogroup(v string, slot Slot, headscale bool) Problem {
	switch {
	case slices.Contains(SlotAutogroups(slot, headscale), v):
		return ProblemNone
	case !slices.Contains(knownAutogroups, strings.TrimPrefix(v, "autogroup:")):
		return ProblemUnknownAutogroup
	case headscale && slices.Contains(SlotAutogroups(slot, false), v):
		return ProblemNotOnHeadscale
	}
	return ProblemNotAllowedHere
}

// checkPorts checks "*", "22", "80,443" and "1000-2000".
func checkPorts(ports string) Problem {
	if _, ok := parsePorts(ports); !ok {
		return ProblemBadPorts
	}
	return ProblemNone
}

func checkACLDestination(dst string, names *names, headscale bool) Problem {
	hp := SplitHostPorts(dst)
	if hp.Ports == "" {
		return ProblemBadPorts
	}
	if p := checkSelector(hp.Host, SlotACLDst, names, headscale); p != ProblemNone {
		return p
	}
	return checkPorts(hp.Ports)
}

func checkTestDestination(dst string, names *names, headscale bool) Problem {
	hp := SplitHostPorts(dst)
	if _, ok := parsePort(hp.Ports); !ok {
		return ProblemNeedsOnePort
	}
	return checkSelector(hp.Host, SlotTestDst, names, headscale)
}

// checkIP checks an "ip" entry of a grant.
func checkIP(entry string) Problem {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return ProblemEmpty
	}
	proto, ports := splitIP(entry)
	if proto != "" {
		if _, ok := protocol(proto); !ok {
			return ProblemUnknownForm
		}
	}
	return checkPorts(ports)
}

var checkPeriod = regexp.MustCompile(`^(?:(\d{1,6})h)?(?:(\d{1,6})m)?(?:(\d{1,6})s)?$`)

// periodOK checks the checkPeriod of an SSH rule: "always", or from one
// minute to 168 hours.
func periodOK(s string) bool {
	if s == "always" {
		return true
	}
	m := checkPeriod.FindStringSubmatch(s)
	if s == "" || m == nil {
		return false
	}
	seconds := 0
	for i, unit := range []int{3600, 60, 1} {
		n, _ := strconv.Atoi(m[i+1]) // Nothing is 0.
		seconds += n * unit
	}
	return seconds >= 60 && seconds <= 168*3600
}

var (
	genericName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	tagName     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)
	serviceName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// nameOK checks the name of a definition, with its prefix.
func nameOK(s Section, name string) bool {
	switch s {
	case SectionGroups:
		rest, ok := strings.CutPrefix(name, "group:")
		return ok && genericName.MatchString(rest)
	case SectionTagOwners:
		rest, ok := strings.CutPrefix(name, "tag:")
		return ok && tagName.MatchString(rest)
	case SectionHosts:
		return genericName.MatchString(name) && !isAddress(name)
	case SectionIPSets:
		rest, ok := strings.CutPrefix(name, "ipset:")
		return ok && genericName.MatchString(rest)
	case SectionPostures:
		rest, ok := strings.CutPrefix(name, "posture:")
		return ok && genericName.MatchString(rest)
	}
	return true
}

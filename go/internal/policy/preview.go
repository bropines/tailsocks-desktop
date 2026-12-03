package policy

// The server's own preview, and what a change of it means in devices. This is
// Android's ReachResolver.kt and AccessProbe (c2224f4b), but stricter: a word
// that may cover a device stays as the server wrote it.

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// PreviewKind says what the server was asked.
type PreviewKind string

const (
	PreviewUser   PreviewKind = "user"   // what this user can reach
	PreviewIPPort PreviewKind = "ipport" // who can reach this address and port
)

// PreviewMatch is a rule that the server found, in the policy's words. Line
// is 0 if the server did not say.
type PreviewMatch struct {
	Users []string `json:"users"`
	Ports []string `json:"ports"`
	Line  int      `json:"line,omitempty"`
}

// Preview is what the server's policy preview (/acl/preview) said. It is more
// reliable than CanReach, and never mixed with it.
type Preview struct {
	Kind    PreviewKind    `json:"kind"`
	For     string         `json:"for"` // a login, or "100.64.0.1:22"
	Matches []PreviewMatch `json:"matches"`
}

// Coverage says which devices some selectors name. If there are Unresolved
// ones, there can be more devices.
type Coverage struct {
	Devices    []string `json:"devices"` // IDs
	Unresolved []string `json:"unresolved,omitempty"`
}

// Covers returns the devices that selectors name, for example for "3 devices"
// on a rule. autogroup:self needs the user's login. A selector with only one of
// a device's addresses covers that device too, so this is not about access.
//
//	c := f.Covers([]string{"group:ops", "tag:web"}, tailnet, "")
func (f *File) Covers(selectors []string, t *Tailnet, login string) Coverage {
	ev := newEvaluator(f.text, t)
	found := map[string]bool{}
	var c Coverage
	for _, word := range selectors {
		ids, ok := ev.devicesOf(word, login, true)
		if !ok {
			c.Unresolved = append(c.Unresolved, word)
			continue
		}
		for _, id := range ids {
			found[id] = true
		}
	}
	c.Devices = slices.Sorted(maps.Keys(found))
	return c
}

// devicesOf returns the devices that a selector names. ok is false if that is
// not certain for each device of the tailnet. With partly it is enough that
// one address of a device is named.
func (ev *evaluator) devicesOf(word, login string, partly bool) (ids []string, ok bool) {
	if ev.model == nil || ev.tailnet.Devices == nil {
		return nil, false
	}
	var self *party
	if login != "" {
		self = &party{identityKnown: true, login: login}
	}
	parties := ev.deviceParties()
	for i := range ev.tailnet.Devices {
		d := &ev.tailnet.Devices[i]
		v := ev.match(word, parties[i], self, true)
		switch {
		case v.answer == Yes:
			ids = append(ids, d.ID)
		case v.answer == Unknown:
			if !partly || slices.ContainsFunc(v.reasons, func(r Reason) bool { return r.Code != ReasonSomeAddress }) {
				return nil, false
			}
			ids = append(ids, d.ID)
		}
	}
	// No device is on the internet or behind a router, so there this does not
	// say what the selector covers.
	switch KindOf(word, ev.names.hosts) {
	case SelectIP, SelectCIDR, SelectHost:
		return ids, len(ids) > 0 && (partly || ev.onlyTailnet(word))
	case SelectAutogroup:
		return ids, word != "autogroup:internet"
	}
	return ids, true
}

// deviceParties are those of all devices, made once for all selectors. Finding
// their users takes long in a large tailnet.
func (ev *evaluator) deviceParties() []*party {
	if ev.parties == nil {
		users := map[string]*User{}
		for i := range ev.tailnet.Devices {
			d := &ev.tailnet.Devices[i]
			p := d.party()
			if p.login != "" {
				user, known := users[p.login]
				if !known {
					user = ev.tailnet.user(p.login)
					users[p.login] = user
				}
				p.user = user
			}
			ev.parties = append(ev.parties, p)
		}
	}
	return ev.parties
}

// onlyTailnet says if an address, prefix or host is within the addresses that
// only devices have. 10.0.0.0/8, for example, can also cover whole networks.
func (ev *evaluator) onlyTailnet(word string) bool {
	for i := range ev.model.Hosts {
		if ev.model.Hosts[i].Name == word {
			word = ev.model.Hosts[i].Address
			break
		}
	}
	if a, ok := parseAddress(word); ok {
		return tailnetV4.Contains(a) || tailnetV6.Contains(a)
	}
	p, ok := parsePrefix(word)
	return ok && (within(p, tailnetV4) || within(p, tailnetV6))
}

// LostDevice is a device that a change loses on these ports. Kept are the
// ports that stay.
type LostDevice struct {
	DeviceID string  `json:"deviceId"`
	Ports    PortSet `json:"ports"`
	Kept     PortSet `json:"kept,omitempty"`
}

// PreviewLoss is what the server's preview loses with a change. Unresolved are
// lost words of which the devices are not known here. Rewritten means that
// the words are others, but nothing is lost.
type PreviewLoss struct {
	Devices    []LostDevice `json:"devices,omitempty"`
	Unresolved []string     `json:"unresolved,omitempty"`
	Rewritten  bool         `json:"rewritten,omitempty"`
	// * went away, at least for these ports. It also covers what is not a
	// device, such as subnets and the internet. Android does not warn then.
	Wildcard PortSet `json:"wildcard,omitempty"`
}

// Lost says if there is anything to warn about.
//
//	if loss.Lost() { /* ask first */ }
func (l *PreviewLoss) Lost() bool { return len(l.Devices)+len(l.Unresolved)+len(l.Wildcard) > 0 }

// ComparePreviews says what the second preview does not have any more. Each is
// read with its own version of the policy. They must answer the same question.
// If they do not, or a text cannot be read, every lost word is unresolved.
//
//	loss := policy.ComparePreviews(previewNow, previewNew, textNow, textNew, tailnet)
func ComparePreviews(before, after Preview, beforeText, afterText string, t *Tailnet) PreviewLoss {
	var out PreviewLoss
	words := func(p *Preview) []string {
		var list []string
		for i := range p.Matches {
			if p.Kind == PreviewUser {
				list = append(list, p.Matches[i].Ports...)
			} else {
				list = append(list, p.Matches[i].Users...)
			}
		}
		return slices.Compact(slices.Sorted(slices.Values(list)))
	}
	oldWords, newWords := words(&before), words(&after)
	if before.Kind != after.Kind || before.For != after.For {
		out.Unresolved = clipAll(oldWords)
		return out
	}
	login, asked := "", allPorts()
	if before.Kind == PreviewUser {
		login = before.For
	} else if port, ok := parsePort(before.For[strings.LastIndexByte(before.For, ':')+1:]); ok {
		asked = singlePort(port)
	}
	read := func(list []string, ev *evaluator) (ports map[string]PortSet, left []string, wildcard PortSet) {
		ports = map[string]PortSet{}
		for _, word := range list {
			host, set, ok := word, asked, true
			if before.Kind == PreviewUser {
				hp := SplitHostPorts(word)
				host = hp.Host
				set, ok = parsePorts(hp.Ports)
			}
			if ok && host == "*" {
				wildcard = wildcard.plus(set)
			}
			var ids []string
			if ok {
				ids, ok = ev.devicesOf(host, login, false)
			}
			if !ok {
				left = append(left, word)
				continue
			}
			for _, id := range ids {
				ports[id] = ports[id].plus(set)
			}
		}
		return ports, left, wildcard
	}
	oldPorts, oldLeft, oldWildcard := read(oldWords, newEvaluator(beforeText, t))
	newPorts, newLeft, newWildcard := read(newWords, newEvaluator(afterText, t))
	out.Wildcard = oldWildcard.minus(newWildcard)
	for _, id := range slices.Sorted(maps.Keys(oldPorts)) {
		if lost := oldPorts[id].minus(newPorts[id]); len(lost) > 0 {
			out.Devices = append(out.Devices, LostDevice{DeviceID: id, Ports: lost, Kept: newPorts[id]})
		}
	}
	// The same unresolved word can mean less than before, if its definition
	// changed. Only fixed words are certain to mean the same.
	same := sameMeaning(before.Kind, beforeText, afterText)
	for _, word := range oldLeft {
		if !slices.Contains(newLeft, word) || !same(word) {
			out.Unresolved = append(out.Unresolved, clip(word, maxText))
		}
	}
	out.Rewritten = !out.Lost() && slices.ContainsFunc(oldWords, func(w string) bool { return !slices.Contains(newWords, w) })
	return out
}

// sameMeaning returns what says if a word means the same in both versions. A
// word that neither of them defines does.
func sameMeaning(k PreviewKind, before, after string) func(word string) bool {
	a, issueA := parse(before)
	b, issueB := parse(after)
	if issueA != nil || issueB != nil {
		return func(string) bool { return before == after }
	}
	// An IP set can be made of others, and of hosts.
	sets := sync.OnceValue(func() bool {
		return meaning(a.section(SectionIPSets)) == meaning(b.section(SectionIPSets)) &&
			meaning(a.section(SectionHosts)) == meaning(b.section(SectionHosts))
	})
	return func(word string) bool {
		if k == PreviewUser {
			word = SplitHostPorts(word).Host
		}
		for _, s := range []Section{SectionGroups, SectionHosts, SectionIPSets} {
			x, y := a.section(s).field(word), b.section(s).field(word)
			if (x == nil) != (y == nil) || (x != nil && meaning(x) != meaning(y)) {
				return false
			}
			if s == SectionIPSets && x != nil {
				return sets()
			}
		}
		return true
	}
}

func clipAll(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = clip(s, maxText)
	}
	return out
}

// PreviewAddress writes an address and port as a preview wants them.
//
//	p := policy.PreviewAddress("fd7a:115c:a1e0::1", 22) // "[fd7a:115c:a1e0::1]:22"
func PreviewAddress(address string, port int) string {
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "[") {
		address = "[" + address + "]"
	}
	return address + ":" + strconv.Itoa(port)
}

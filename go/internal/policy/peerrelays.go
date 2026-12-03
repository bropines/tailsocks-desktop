package policy

// Peer relays: devices that pass on the traffic of others if those can't
// connect directly. This is Android's PeerRelays.kt (a9dae8cc). A grant with
// the capability says who (src) can use which relays (dst). Whether a device
// is one is its own setting, which no policy has.

import (
	"encoding/json"
	"slices"
)

// RelayGrant is a grant with the capability of peer relays. Also is what else
// is in it: fields of the grant, and names of other capabilities. Without
// any, the grant is only about relays.
type RelayGrant struct {
	Grant
	Also []string
}

// RelayGrants returns those of the model in the order of the file.
func (m *Model) RelayGrants() []RelayGrant {
	var out []RelayGrant
	for i := range m.Grants {
		g := &m.Grants[i]
		if !slices.ContainsFunc(g.App, func(a App) bool { return a.Name == relayCap }) {
			continue
		}
		r := RelayGrant{Grant: *g}
		for _, field := range []struct {
			key string
			has bool
		}{{"ip", len(g.IP) > 0}, {"via", len(g.Via) > 0}, {"srcPosture", len(g.SrcPosture) > 0}} {
			if field.has {
				r.Also = append(r.Also, field.key)
			}
		}
		for _, a := range g.App {
			if a.Name != relayCap {
				r.Also = append(r.Also, a.Name)
			}
		}
		r.Also = append(r.Also, g.Origin.Extra...)
		out = append(out, r)
	}
	return out
}

// NewRelayGrant returns the fields of a grant for EditAddRule.
func NewRelayGrant(clients, relays []string) ([]RuleField, error) {
	var fields []RuleField
	for _, f := range []struct {
		key   string
		value any
	}{{"src", clients}, {"dst", relays}, {"app", map[string][]string{relayCap: {}}}} {
		raw, err := json.Marshal(f.value)
		if err != nil {
			return nil, err
		}
		fields = append(fields, RuleField{f.key, raw})
	}
	return fields, nil
}

// relayGrant finds one whose capability can be taken out exactly.
func relayGrant(f *File, p Path) (*RelayGrant, error) {
	all := f.Model().RelayGrants()
	i := slices.IndexFunc(all, func(r RelayGrant) bool { return r.Origin.Path == p })
	if i < 0 {
		return nil, refuse(EditNotFound, "no grant for relays at %s", p)
	}
	r := &all[i]
	switch {
	case !r.Origin.Editable():
		return nil, refuse(EditWrongType, "%s", p)
	case len(r.Origin.Extra) > 0:
		// Without knowing it, it isn't clear what the rest would mean.
		return nil, refuse(EditAmbiguous, "%s", clip(r.Origin.Extra[0], maxText))
	case len(f.at(p).duplicateKeys())+len(f.at(p.join("app")).duplicateKeys()) > 0:
		return nil, refuse(EditAmbiguous, "%s", p)
	}
	return r, nil
}

// removeRelays takes only the relays out of a grant. If it gives nothing
// else, all of it goes, as the server would refuse the rest.
func removeRelays(f *File, p Path) (string, error) {
	r, err := relayGrant(f, p)
	switch {
	case err != nil:
		return "", err
	case len(r.App) > 1:
		return removeAt(f.text, p.join("app").join(relayCap), true)
	case len(r.IP) > 0:
		return removeAt(f.text, p.join("app"), true)
	}
	return removeAt(f.text, p, true)
}

// splitRelays makes a grant of its own out of the relays of another one, right
// after it. Both together must allow the same as before, so the new one needs
// all the conditions. Android leaves out srcPosture and via, and then more
// devices could use the relays. Here such a grant is refused.
func splitRelays(f *File, p Path) (string, error) {
	r, err := relayGrant(f, p)
	if err != nil {
		return "", err
	}
	n := slices.IndexFunc(r.App, func(a App) bool { return a.Name == relayCap })
	switch {
	case len(r.Via) > 0:
		return "", refuse(EditAmbiguous, "via")
	case len(r.SrcPosture) > 0:
		return "", refuse(EditAmbiguous, "srcPosture")
	case len(r.App) == 1 && len(r.IP) == 0:
		return "", refuse(EditInvalid, "%s gives nothing else", p)
	case !emptyList(r.App[n].Source):
		return "", refuse(EditAmbiguous, "%s", relayCap) // something that is not known here
	}
	parent, last, _ := p.split()
	index := f.at(parent).child(last)
	text, err := removeRelays(f, p)
	if err != nil {
		return "", err
	}
	rule := object(
		field{"src", strs(r.Src)}, field{"dst", strs(r.Dst)},
		field{"app", object(field{relayCap, value{kind: valueList}})},
	)
	if text, err = insertItem(text, parent, index+1, rule, false, ""); err != nil {
		return "", err
	}
	if len(allComments(text)) != len(allComments(f.text)) {
		return "", refuse(EditSharedLine, "%s", relayCap)
	}
	return text, nil
}

func emptyList(source string) bool {
	n, _, issue := parseAny(source)
	return issue == nil && n.kind == kindList && len(n.members) == 0
}

// allComments returns those of a text that can be parsed.
func allComments(text string) []string {
	var out []string
	for at := 0; at < len(text); {
		if text[at] == '"' {
			at = max(stringEnd(text, at), at+1)
			continue
		}
		found := pieces(text, at, len(text))
		for _, p := range found {
			if at = p.end; p.comment {
				out = append(out, text[p.start:p.end])
			}
		}
		if len(found) == 0 {
			at++
		}
	}
	return out
}

// RelayNotes are the devices that take no part, as far as it is known. A
// device that is a relay and a client is only judged once. Broad are clients
// that are too many devices, see RiskRelayBroad.
//
//	notes, broad := f.RelayNotes(grant.Src, grant.Dst, tailnet)
func (f *File) RelayNotes(clients, relays []string, t *Tailnet) (notes []RelayNote, tooBroad []string) {
	return newEvaluator(f.text, t).relaysCheck(clients, relays)
}

func (ev *evaluator) relaysCheck(clients, relays []string) (notes []RelayNote, tooBroad []string) {
	for _, c := range clients {
		if slices.Contains(broad, c) {
			tooBroad = append(tooBroad, c)
		}
	}
	if len(clients) == 0 || len(relays) == 0 {
		return nil, tooBroad
	}
	covered := func(selectors []string) map[string]bool {
		all := map[string]bool{}
		for _, word := range selectors {
			ids, _ := ev.devicesOf(word, "", true)
			for _, id := range ids {
				all[id] = true
			}
		}
		return all
	}
	isRelay, isClient := covered(relays), covered(clients)
	for i := range ev.tailnet.Devices {
		d := &ev.tailnet.Devices[i]
		cannotRelay := relayProblem(d)
		problem := cannotRelay
		if isClient[d.ID] && (!isRelay[d.ID] || cannotRelay == "") {
			problem = clientProblem(d)
		} else if !isRelay[d.ID] {
			continue
		}
		if problem != "" {
			notes = append(notes, RelayNote{d.ID, problem})
		}
	}
	return notes, tooBroad
}

// PathChanges says if two versions differ in what decides how devices reach
// each other when they can't connect directly: the grants for peer relays, and
// the DERP map. Both compare the text as it is written, in any spelling, and
// not what else it uses, such as groups. If a version can't be read, they
// differ.
//
//	relays, derp := policy.PathChanges(before, after)
func PathChanges(before, after string) (relays, derp bool) {
	a, issueA := parse(before)
	b, issueB := parse(after)
	if issueA != nil || issueB != nil {
		return before != after, before != after
	}
	grants := func(f *File) (out []string) {
		for _, rule := range f.rulesOf(SectionGrants) {
			apps := f.entriesOf([]part{rule}, "app")
			if slices.ContainsFunc(apps, func(a namedPart) bool { return a.name == relayCap }) {
				out = append(out, meaning(rule.value))
			}
		}
		slices.Sort(out)
		return out
	}
	return !slices.Equal(grants(a), grants(b)), partsMeaning(a.parts(SectionDERPMap)) != partsMeaning(b.parts(SectionDERPMap))
}

package policy

// The DERP regions of a policy. This is DerpFile and setDerpRegionExcluded of
// Android's DerpRelays.kt and PolicyEdits.kt (a9dae8cc). The only edit is to
// exclude one of Tailscale's regions, or to use it again. Regions that the
// text defines itself can only be changed as text.

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// DERPKind says what the text has for a region.
type DERPKind string

const (
	DERPExcluded DERPKind = "excluded" // null: Tailscale's region is not used
	DERPOwn      DERPKind = "own"      // an object, also instead of Tailscale's
	DERPOther    DERPKind = "other"    // anything else, which only the server knows
)

// DERPLock says why no edit of the regions is possible.
type DERPLock string

const (
	DERPSpelling DERPLock = "spelling" // another spelling of derpMap
	DERPShape    DERPLock = "shape"    // something has another type than it should
	DERPTwice    DERPLock = "twice"    // it is not clear which one counts
)

// DERPRegion is a region as the text has it. Servers are only those of its own.
type DERPRegion struct {
	ID, Code, Name string
	Kind           DERPKind
	Servers        int
	Line           int
}

// DERP is what the text says about DERP. If OmitDefault is set, none of
// Tailscale's regions are used.
type DERP struct {
	Regions     []DERPRegion
	OmitDefault bool
	Lock        DERPLock
	Line        int // of the map, or 0 without one
	key         string
}

const derpOmit = "OmitDefaultRegions"

var derpOrder = []string{"HomeParams", "Regions", derpOmit}

// DERP reads the regions. Go's decoder takes the fields in any case, and so
// does this.
func (f *File) DERP() DERP {
	out := DERP{key: "Regions"}
	parts := f.parts(SectionDERPMap)
	if len(parts) == 0 {
		return out
	}
	out.Line = parts[0].line
	switch {
	case len(parts) > 1:
		out.Lock = DERPTwice
	case parts[0].path != PathOf(SectionDERPMap):
		out.Lock = DERPSpelling
	case parts[0].value.kind != kindObject:
		out.Lock = DERPShape
	}
	if out.Lock == DERPShape {
		return out
	}
	lock := func(l DERPLock) {
		if out.Lock == "" {
			out.Lock = l
		}
	}
	top := parts[len(parts)-1].value
	if omit := fieldsOf(top, derpOmit); len(omit) > 0 {
		last := omit[len(omit)-1].value
		out.OmitDefault = last.kind == kindBool && last.text == "true"
		if len(omit) > 1 {
			lock(DERPTwice)
		} else if last.kind != kindBool {
			lock(DERPShape)
		}
	}
	regions := fieldsOf(top, "Regions")
	if len(regions) == 0 {
		return out
	}
	if len(regions) > 1 {
		lock(DERPTwice)
	}
	all := regions[len(regions)-1]
	out.key = all.key
	if all.value.kind != kindObject {
		lock(DERPShape)
		return out
	}
	if len(all.value.duplicateKeys()) > 0 {
		lock(DERPTwice)
	}
	for i := range all.value.members {
		m := &all.value.members[i]
		r := DERPRegion{ID: m.key, Kind: DERPOther, Line: f.lines.line(m.start())}
		switch m.value.kind {
		case kindNull:
			r.Kind = DERPExcluded
		case kindObject:
			r.Kind = DERPOwn
			r.Code, r.Name = derpText(m.value, "RegionCode"), derpText(m.value, "RegionName")
			if nodes := fieldsOf(m.value, "Nodes"); len(nodes) > 0 && nodes[len(nodes)-1].value.kind == kindList {
				r.Servers = len(nodes[len(nodes)-1].value.members)
			}
		}
		out.Regions = append(out.Regions, r)
	}
	return out
}

// fieldsOf are those with this name, in any case.
func fieldsOf(n *node, key string) (out []*member) {
	for i := range n.members {
		if n.kind == kindObject && strings.EqualFold(n.members[i].key, key) {
			out = append(out, &n.members[i])
		}
	}
	return out
}

func derpText(n *node, key string) string {
	found := fieldsOf(n, key)
	if len(found) == 0 || found[len(found)-1].value.kind != kindString {
		return ""
	}
	return strings.TrimSpace(found[len(found)-1].value.text)
}

// Region returns what the text has for a region.
func (d *DERP) Region(id string) (DERPRegion, bool) {
	i := slices.IndexFunc(d.Regions, func(r DERPRegion) bool { return r.ID == id })
	if i < 0 {
		return DERPRegion{}, false
	}
	return d.Regions[i], true
}

// OwnServing is how many regions of the text itself have servers.
func (d *DERP) OwnServing() (n int) {
	for _, r := range d.Regions {
		if r.Kind == DERPOwn && r.Servers > 0 {
			n++
		}
	}
	return n
}

// setRegion excludes a region, or uses it again.
func setRegion(f *File, id string, exclude bool) (string, error) {
	if n, err := strconv.Atoi(id); err != nil || n <= 0 || strconv.Itoa(n) != id {
		return "", refuse(EditInvalid, "%s", clip(id, maxText))
	}
	d := f.DERP()
	if d.Lock != "" {
		return "", refuse(EditAmbiguous, "%s", SectionDERPMap)
	}
	old, has := d.Region(id)
	switch {
	case has && old.Kind != DERPExcluded:
		return "", refuse(EditWrongType, "%s", id)
	case has == exclude:
		return f.text, nil
	case exclude:
		return excludeRegion(f.text, d.key, id)
	}
	in := PathOf(SectionDERPMap)
	text, err := removeAt(f.text, in.join(d.key).join(id), true)
	if err != nil {
		return "", err
	}
	// What an exclusion adds goes with it, but not if it has a comment.
	for _, p := range []Path{in.join(d.key), in} {
		next, err := removeEmpty(text, p)
		if err != nil || next == text {
			return text, err
		}
		text = next
	}
	return text, nil
}

func excludeRegion(text, key, id string) (string, error) {
	in, empty := PathOf(SectionDERPMap), value{kind: valueObject}
	text, err := ensureSection(text, SectionDERPMap, empty)
	if err != nil {
		return "", err
	}
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	if f.at(in.join(key)) == nil {
		if text, err = putField(text, in, key, empty, derpOrder); err != nil {
			return "", err
		}
		if f, err = readForEdit(text); err != nil {
			return "", err
		}
	}
	order := []string{id}
	for _, m := range f.at(in.join(key)).members {
		order = append(order, m.key)
	}
	number := func(id string) int {
		n, err := strconv.Atoi(id)
		if err != nil {
			return int(^uint(0) >> 1)
		}
		return n
	}
	slices.SortFunc(order, func(a, b string) int { return cmp.Or(cmp.Compare(number(a), number(b)), cmp.Compare(a, b)) })
	return putField(text, in.join(key), id, value{kind: valueRaw, text: "null"}, order)
}

// removeEmpty removes an object with nothing in it, not even a comment, and
// without one around it.
func removeEmpty(text string, p Path) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c, i := f.memberAt(p)
	if c == nil {
		return text, nil
	}
	v, around := c.members[i].value, f.commentsOf(c, i)
	if v.kind != kindObject || len(v.members) > 0 || hasComment(text, v.openAt()+1, v.closeAt()) ||
		around.note != "" || around.header != "" || around.trailing != "" {
		return text, nil
	}
	return removeAt(text, p, false)
}

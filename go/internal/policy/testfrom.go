package policy

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// TestFrom returns the fields of a test that a rule of acls or grants allows
// what it allows now, for one of its sources and one port of each destination.
// Like Android's PolicyEdits.testFrom (a9dae8cc), it takes the first ones that
// a test can name, and port 22 if all are allowed.
//
// A test cannot name conditions of a device. Android ignores them, and then
// the server would refuse such a test. Here there is none, and doubt says why:
// the field that is in the way, or "rule".
//
//	fields, doubt := f.TestFrom(policy.PathOf(policy.SectionACLs, 0), false)
func (f *File) TestFrom(p Path, headscale bool) (fields []RuleField, doubt string) {
	m := f.Model()
	var o *Origin
	var src, posture, hosts, specs []string
	var proto string
	if i := slices.IndexFunc(m.ACLs, func(a ACL) bool { return a.Origin.Path == p }); i >= 0 {
		a := &m.ACLs[i]
		o, src, posture, proto = &a.Origin, a.Src, a.SrcPosture, a.Proto
		if a.Action != "accept" {
			return nil, "action"
		}
		for _, dst := range a.Dst {
			hp := SplitHostPorts(dst)
			hosts, specs = append(hosts, hp.Host), append(specs, hp.Ports)
		}
	} else if i := slices.IndexFunc(m.Grants, func(g Grant) bool { return g.Origin.Path == p }); i >= 0 {
		g := &m.Grants[i]
		o, src, posture = &g.Origin, g.Src, g.SrcPosture
		if len(g.Via) > 0 {
			return nil, "via"
		}
		n := slices.IndexFunc(g.IP, func(entry string) bool {
			proto, ports := splitIP(entry)
			return testable(proto) && firstPort(ports) > 0
		})
		if n < 0 {
			return nil, "ip"
		}
		var ports string
		proto, ports = splitIP(g.IP[n])
		for _, host := range g.Dst {
			hosts, specs = append(hosts, host), append(specs, ports)
		}
	} else {
		return nil, "rule"
	}

	switch {
	case !o.Editable():
		return nil, "rule"
	case len(o.Extra) > 0:
		return nil, clip(o.Extra[0], maxText)
	case len(posture) > 0:
		return nil, "srcPosture"
	case f.section(SectionDefaultPosture) != nil:
		return nil, string(SectionDefaultPosture)
	case !testable(proto):
		return nil, "proto"
	}
	names := m.names()
	n := slices.IndexFunc(src, func(s string) bool { return checkSelector(s, SlotTestSrc, names, headscale) == ProblemNone })
	if n < 0 {
		return nil, "src"
	}
	var accept []string
	for i, host := range hosts {
		if port := firstPort(specs[i]); port > 0 {
			target := host + ":" + strconv.Itoa(port)
			if isAddress(host) {
				target = PreviewAddress(host, port) // with brackets for IPv6
			}
			if checkTestDestination(target, names, headscale) == ProblemNone && !slices.Contains(accept, target) {
				accept = append(accept, target)
			}
		}
	}
	if len(accept) == 0 {
		return nil, "dst"
	}
	field := func(key string, v any) {
		raw, err := json.Marshal(v)
		if err == nil { // strings can always be written
			fields = append(fields, RuleField{Key: key, Value: raw})
		}
	}
	field("src", src[n])
	if proto != "" {
		field("proto", proto)
	}
	field("accept", accept)
	return fields, ""
}

func testable(proto string) bool { return slices.Contains([]string{"", "tcp", "udp"}, proto) }

// firstPort is the first one that is listed, 22 for all of them, or 0.
func firstPort(spec string) int {
	all, ok := parsePorts(spec)
	if !ok {
		return 0
	}
	if all.all() {
		return 22
	}
	first, _, _ := strings.Cut(spec, ",")
	first, _, _ = strings.Cut(first, "-")
	port, _ := parsePort(first)
	return port
}

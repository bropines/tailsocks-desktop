package policy

import (
	"slices"
	"strconv"
	"strings"
)

// PortRange is a range of ports with both ends in it.
type PortRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// PortSet is a set of ports, as sorted ranges that do not touch. (Android's
// PortSet in ReachResolver.kt, c2224f4b.)
type PortSet []PortRange

const maxPort = 65535

func allPorts() PortSet          { return PortSet{{0, maxPort}} }
func singlePort(p int) PortSet   { return PortSet{{p, p}} }
func (s PortSet) all() bool      { return len(s) == 1 && s[0] == PortRange{0, maxPort} }
func (s PortSet) has(p int) bool { return len(singlePort(p).minus(s)) == 0 }

// parsePorts reads "*", "22", "80,443" and "1000-2000".
func parsePorts(spec string) (PortSet, bool) {
	spec = strings.TrimSpace(spec)
	if spec == "*" {
		return allPorts(), true
	}
	var out PortSet
	for part := range strings.SplitSeq(spec, ",") {
		first, last, isRange := strings.Cut(part, "-")
		a, ok := parsePort(first)
		b := a
		if ok && isRange {
			b, ok = parsePort(last)
		}
		if !ok || a > b {
			return nil, false
		}
		out = append(out, PortRange{a, b})
	}
	return mergePorts(out), true
}

// parsePort takes only digits, not "+22", which strconv would take too.
func parsePort(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 5 || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	p, err := strconv.Atoi(s)
	return p, err == nil && p <= maxPort
}

func mergePorts(ranges PortSet) PortSet {
	sorted := slices.Clone(ranges)
	slices.SortFunc(sorted, func(a, b PortRange) int { return a.First - b.First })
	var out PortSet
	for _, r := range sorted {
		if n := len(out); n > 0 && r.First <= out[n-1].Last+1 {
			out[n-1].Last = max(out[n-1].Last, r.Last)
		} else {
			out = append(out, r)
		}
	}
	return out
}

func (s PortSet) plus(other PortSet) PortSet {
	return mergePorts(append(slices.Clone(s), other...))
}

func (s PortSet) minus(other PortSet) PortSet {
	left := s
	for _, cut := range other {
		var next PortSet
		for _, r := range left {
			if cut.Last < r.First || cut.First > r.Last {
				next = append(next, r)
				continue
			}
			if r.First < cut.First {
				next = append(next, PortRange{r.First, cut.First - 1})
			}
			if cut.Last < r.Last {
				next = append(next, PortRange{cut.Last + 1, r.Last})
			}
		}
		left = next
	}
	return left
}

// String writes the ports as a policy does.
//
//	policy.PortSet{{22, 22}, {80, 90}}.String() // "22,80-90"
func (s PortSet) String() string {
	if s.all() {
		return "*"
	}
	parts := make([]string, len(s))
	for i, r := range s {
		parts[i] = strconv.Itoa(r.First)
		if r.First != r.Last {
			parts[i] += "-" + strconv.Itoa(r.Last)
		}
	}
	return strings.Join(parts, ",")
}

// splitPorts makes "80, 443" into its parts.
func splitPorts(ports string) []string {
	var out []string
	for part := range strings.SplitSeq(ports, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// protocols are the names that a rule can use, and their IANA numbers.
var protocols = map[string]int{
	"icmp": 1, "igmp": 2, "ipv4": 4, "ip-in-ip": 4, "tcp": 6, "egp": 8, "igp": 9, "udp": 17,
	"gre": 47, "esp": 50, "ah": 51, "sctp": 132,
}

// protocol returns the number of a protocol that is given as a name or number.
func protocol(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if n, ok := protocols[s]; ok {
		return n, true
	}
	n, ok := parsePort(s)
	return n, ok && n <= 255
}

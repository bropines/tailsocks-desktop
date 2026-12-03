package netask

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

const name = "headscale.example."

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

func ips(s ...string) (out []netip.Addr) {
	for _, a := range s {
		out = append(out, ip(a))
	}
	return out
}

func header(owner string, t dnsmessage.Type) dnsmessage.ResourceHeader {
	return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(owner), Type: t, Class: dnsmessage.ClassINET, TTL: 1}
}

func a(owner, addr string) dnsmessage.Resource {
	return dnsmessage.Resource{Header: header(owner, dnsmessage.TypeA), Body: &dnsmessage.AResource{A: ip(addr).As4()}}
}

func aaaa(owner, addr string) dnsmessage.Resource {
	return dnsmessage.Resource{Header: header(owner, dnsmessage.TypeAAAA), Body: &dnsmessage.AAAAResource{AAAA: ip(addr).As16()}}
}

func cname(owner, to string) dnsmessage.Resource {
	return dnsmessage.Resource{Header: header(owner, dnsmessage.TypeCNAME), Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName(to)}}
}

// answer is a good one with these records. change may spoil it.
func answer(t testing.TB, change func(*dnsmessage.Message), records ...dnsmessage.Resource) []byte {
	t.Helper()
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 7, Response: true, RecursionDesired: true, RecursionAvailable: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
		Answers:   records,
	}
	if change != nil {
		change(&m)
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBuild(t *testing.T) {
	b, err := build(513, name, dnsmessage.TypeAAAA)
	if err != nil {
		t.Fatal(err)
	}
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil {
		t.Fatal(err)
	}
	if m.ID != 513 || m.Response || !m.RecursionDesired || len(m.Questions) != 1 || len(m.Answers)+len(m.Additionals) != 0 ||
		m.Questions[0].Name.String() != name || m.Questions[0].Type != dnsmessage.TypeAAAA {
		t.Errorf("%+v", m)
	}
}

// What does not answer our question is not an answer at all, so a packet of
// somebody else cannot end the wait for the real one.
func TestNotOurs(t *testing.T) {
	good := answer(t, nil, a(name, "192.168.1.5"))
	if r, err := parse(good, 7, name, dnsmessage.TypeA); err != nil || !slices.Equal(r.addrs, ips("192.168.1.5")) {
		t.Fatalf("a good answer: %+v, %v", r, err)
	}
	if r, err := parse(good, 7, strings.ToUpper(name), dnsmessage.TypeA); err != nil || len(r.addrs) != 1 {
		t.Errorf("the case of the letters: %+v, %v", r, err)
	}
	for what, msg := range map[string][]byte{
		"nothing": {}, "a part of the header": good[:11], "a part of the question": good[:20],
		"another ID":         answer(t, func(m *dnsmessage.Message) { m.ID = 8 }, a(name, "192.168.1.5")),
		"a question":         answer(t, func(m *dnsmessage.Message) { m.Response = false }),
		"another opcode":     answer(t, func(m *dnsmessage.Message) { m.OpCode = 4 }),
		"no question":        answer(t, func(m *dnsmessage.Message) { m.Questions = nil }, a(name, "192.168.1.5")),
		"two questions":      answer(t, func(m *dnsmessage.Message) { m.Questions = append(m.Questions, m.Questions[0]) }),
		"another name":       answer(t, func(m *dnsmessage.Message) { m.Questions[0].Name = dnsmessage.MustNewName("other.example.") }),
		"another type":       answer(t, func(m *dnsmessage.Message) { m.Questions[0].Type = dnsmessage.TypeAAAA }),
		"another class":      answer(t, func(m *dnsmessage.Message) { m.Questions[0].Class = dnsmessage.ClassCHAOS }),
		"its first 12 bytes": good[:12],
	} {
		if _, err := parse(msg, 7, name, dnsmessage.TypeA); !errors.Is(err, errNotOurs) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

func TestParse(t *testing.T) {
	many := make([]dnsmessage.Resource, maxRecords+1)
	for i := range many {
		many[i] = a("other.example.", "192.0.2.1")
	}
	var chain, tooLong []dnsmessage.Resource
	at := name
	for i := range maxCNAMEs + 1 {
		next := fmt.Sprintf("n%d.example.", i)
		tooLong = append(tooLong, cname(at, next))
		at = next
	}
	chain = append(slices.Clone(tooLong[:maxCNAMEs]), a(fmt.Sprintf("n%d.example.", maxCNAMEs-1), "192.0.2.9"))
	tooLong = append(tooLong, a(at, "192.0.2.9"))
	rcode := func(c dnsmessage.RCode) func(*dnsmessage.Message) {
		return func(m *dnsmessage.Message) { m.RCode = c }
	}
	for what, tt := range map[string]struct {
		msg  []byte
		want []netip.Addr
		ok   bool
	}{
		"private, carrier and public": {answer(t, nil, a(name, "10.0.0.1"), a(name, "100.64.0.9"), a(name, "192.0.2.1")),
			ips("10.0.0.1", "100.64.0.9", "192.0.2.1"), true},
		"another name's address": {answer(t, nil, a("other.example.", "192.0.2.1")), nil, true},
		"another type":           {answer(t, nil, aaaa(name, "2001:db8::1")), nil, true},
		"no address is usable": {answer(t, nil, a(name, "127.0.0.1"), a(name, "0.0.0.0"), a(name, "0.1.2.3"), a(name, "169.254.1.1"),
			a(name, "224.0.0.1"), a(name, "255.255.255.255"), a(name, "240.0.0.1"), a(name, "100.100.100.100")), nil, true},
		"the same twice":     {answer(t, nil, a(name, "192.0.2.1"), a(name, "192.0.2.1")), ips("192.0.2.1"), true},
		"an alias":           {answer(t, nil, cname(name, "a.example."), a("A.Example.", "192.0.2.1")), ips("192.0.2.1"), true},
		"an alias out of it": {answer(t, nil, cname(name, "a.example."), a("b.example.", "192.0.2.1")), nil, true},
		"the longest chain":  {answer(t, nil, chain...), ips("192.0.2.9"), true},
		"no such name":       {answer(t, rcode(dnsmessage.RCodeNameError)), nil, true},

		"a chain that is too long": {answer(t, nil, tooLong...), nil, false},
		"a loop":                   {answer(t, nil, cname(name, "a.example."), cname("a.example.", name)), nil, false},
		"a loop to itself":         {answer(t, nil, cname(name, name)), nil, false},
		"two aliases":              {answer(t, nil, cname(name, "a.example."), cname(name, "b.example."), a("a.example.", "192.0.2.1")), nil, false},
		"an alias and an address":  {answer(t, nil, cname(name, "a.example."), a(name, "192.0.2.1")), nil, false},
		"too many records":         {answer(t, nil, many...), nil, false},
		"a refusal":                {answer(t, rcode(dnsmessage.RCodeRefused), a(name, "192.0.2.1")), nil, false},
		"a failure":                {answer(t, rcode(dnsmessage.RCodeServerFailure)), nil, false},
		"a part of a record":       {answer(t, nil, a(name, "192.0.2.1"))[:45], nil, false}, // of 51
	} {
		r, err := parse(tt.msg, 7, name, dnsmessage.TypeA)
		if (err == nil) != tt.ok || errors.Is(err, errNotOurs) || r.truncated || !slices.Equal(r.addrs, tt.want) {
			t.Errorf("%s: %+v, %v", what, r, err)
		}
	}

	// Nothing of an answer that was cut off is used.
	cut := answer(t, func(m *dnsmessage.Message) { m.Truncated = true }, a(name, "192.0.2.1"))
	if r, err := parse(cut, 7, name, dnsmessage.TypeA); err != nil || !r.truncated || len(r.addrs) > 0 {
		t.Errorf("a part of an answer: %+v, %v", r, err)
	}
	six := answer(t, func(m *dnsmessage.Message) { m.Questions[0].Type = dnsmessage.TypeAAAA },
		aaaa(name, "2001:db8::1"), aaaa(name, "fe80::1"), aaaa(name, "::1"), aaaa(name, "::ffff:192.0.2.1"), aaaa(name, "fd7a:115c:a1e0::53"), aaaa(name, "fd00::1"))
	if r, err := parse(six, 7, name, dnsmessage.TypeAAAA); err != nil || !slices.Equal(r.addrs, ips("2001:db8::1", "fd00::1")) {
		t.Errorf("IPv6: %+v, %v", r, err)
	}
}

// Whatever arrives, it does not panic, and only usable addresses come out,
// and not too many.
func FuzzParse(f *testing.F) {
	for _, b := range [][]byte{
		nil, {0, 7}, answer(f, nil, a(name, "192.0.2.1")),
		answer(f, nil, cname(name, "a.example."), a("a.example.", "192.0.2.1")),
		answer(f, nil, cname(name, name)),
		answer(f, func(m *dnsmessage.Message) { m.Truncated = true }),
	} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, typ := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
			r, err := parse(b, 7, name, typ)
			if len(r.addrs) > MaxAddresses || (err != nil || r.truncated) && len(r.addrs) > 0 {
				t.Errorf("%+v, %v", r, err)
			}
			for _, x := range r.addrs {
				if !Usable(x) || x.Is6() != (typ == dnsmessage.TypeAAAA) {
					t.Errorf("%v came out of a question of the type %v", x, typ)
				}
			}
		}
	})
}

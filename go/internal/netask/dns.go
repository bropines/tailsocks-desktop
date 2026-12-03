package netask

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	maxUDP     = 1232 // without EDNS a server may only send 512
	maxTCP     = 4096
	maxRecords = 64
	maxCNAMEs  = 8
)

// build returns the question for one type. It asks for recursion, as every
// client of a network's DNS does.
func build(id uint16, name string, t dnsmessage.Type) ([]byte, error) {
	n, err := dnsmessage.NewName(name)
	if err != nil {
		return nil, err
	}
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: n, Type: t, Class: dnsmessage.ClassINET}},
	}
	return m.Pack()
}

// result is an answer to exactly our question.
type result struct {
	addrs     []netip.Addr // none if the name has none of this type
	truncated bool         // ask again over TCP; addrs is empty
}

// errNotOurs is for a packet that does not answer the question. It may come
// from somebody else, so the wait goes on.
var errNotOurs = errors.New("this is not the answer to our question")

// parse reads an answer. Every other error than errNotOurs is the server's
// own, and another server is asked.
func parse(msg []byte, id uint16, name string, t dnsmessage.Type) (r result, err error) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || !h.Response || h.ID != id || h.OpCode != 0 {
		return r, errNotOurs
	}
	qs, err := p.AllQuestions()
	if err != nil || len(qs) != 1 || !strings.EqualFold(qs[0].Name.String(), name) ||
		qs[0].Type != t || qs[0].Class != dnsmessage.ClassINET {
		return r, errNotOurs
	}
	switch {
	case h.Truncated:
		return result{truncated: true}, nil
	case h.RCode == dnsmessage.RCodeNameError:
		return r, nil
	case h.RCode != dnsmessage.RCodeSuccess:
		return r, fmt.Errorf("the DNS server answered with the code %d", h.RCode)
	}

	aliases, addrs := map[string]string{}, map[string][]netip.Addr{}
	for n := 0; ; n++ {
		rh, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			break
		}
		if err != nil {
			return r, errors.New("the answer is damaged")
		}
		if n == maxRecords {
			return r, errors.New("the answer has too many records")
		}
		owner := strings.ToLower(rh.Name.String())
		switch {
		case rh.Class == dnsmessage.ClassINET && rh.Type == dnsmessage.TypeCNAME:
			c, err := p.CNAMEResource()
			if err != nil {
				return r, errors.New("the answer is damaged")
			}
			if _, dup := aliases[owner]; dup {
				return r, errors.New("the answer has two aliases for one name")
			}
			aliases[owner] = strings.ToLower(c.CNAME.String())
		case rh.Class == dnsmessage.ClassINET && rh.Type == t && t == dnsmessage.TypeA:
			a, err := p.AResource()
			if err != nil {
				return r, errors.New("the answer is damaged")
			}
			addrs[owner] = append(addrs[owner], netip.AddrFrom4(a.A))
		case rh.Class == dnsmessage.ClassINET && rh.Type == t && t == dnsmessage.TypeAAAA:
			a, err := p.AAAAResource()
			if err != nil {
				return r, errors.New("the answer is damaged")
			}
			addrs[owner] = append(addrs[owner], netip.AddrFrom16(a.AAAA))
		default:
			if err := p.SkipAnswer(); err != nil {
				return r, errors.New("the answer is damaged")
			}
		}
	}

	// Only what this answer itself leads to from the name counts.
	at := strings.ToLower(name)
	for range maxCNAMEs + 1 {
		next, alias := aliases[at]
		found := addrs[at]
		switch {
		case alias && len(found) > 0:
			return r, errors.New("the answer has an alias and addresses for one name")
		case !alias:
			for _, a := range found {
				if Usable(a) && !slices.Contains(r.addrs, a) && len(r.addrs) < MaxAddresses {
					r.addrs = append(r.addrs, a)
				}
			}
			return r, nil
		}
		at = next
	}
	return r, errors.New("the answer has too many aliases")
}

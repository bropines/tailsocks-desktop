// Package netask is the one question that tailsocks-lookup may ask the current
// network's DNS: the addresses of one name. The TUN service (tunservice)
// starts that program and shares this package with it. docs/TUN.md has the
// design. Nothing here changes the system, and only Ask uses the network.
//
// What comes from the network is not trusted, and neither side trusts the
// other more than it must: the program checks the question, and the service
// checks the answer again.
package netask

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	// Limit is when the program ends by itself, whatever happens. The service
	// ends it a little later, and what the block lets out for it ends after
	// Life even if the service is gone.
	Limit = 8 * time.Second
	Life  = 12 * time.Second

	MaxServers   = 3
	MaxAddresses = 8
	// MaxLine is for the question and for the answer, one line each.
	MaxLine = 4096

	// Mark is what the program's sockets have on Linux, and the block lets
	// them out by it. Only CAP_NET_ADMIN can set it. It must never match
	// tailscaled's mark (0x80000/0xff0000): the rule for that has no port.
	Mark = 0x54000053
)

// Network is the real network outside our tunnel, as the service found it.
type Network struct {
	Interface string       // its name
	Index     int          // its number
	LUID      uint64       // on Windows
	Addrs     []netip.Addr // the addresses of this interface
	Servers   []netip.Addr // its DNS servers, 1 to MaxServers, without zones
	Own       []netip.Addr // all addresses of this computer
}

// Question is what the service writes to the program, as one line.
type Question struct {
	Name      string       `json:"name"` // absolute, see CheckName
	Servers   []netip.Addr `json:"servers"`
	Interface string       `json:"interface"`
	Index     int          `json:"index"`
	Addrs     []netip.Addr `json:"addrs"`
}

// Answer is what the program writes back, as one line.
type Answer struct {
	Addresses []netip.Addr `json:"addresses,omitempty"`
	// Error says why there are none. It is from this package, never text
	// from the network.
	Error string `json:"error,omitempty"`
}

// NewQuestion makes one from what the service knows, and checks it.
func NewQuestion(host string, n Network) (q Question, err error) {
	q = Question{
		Name: strings.ToLower(strings.TrimSuffix(host, ".")) + ".", Servers: n.Servers,
		Interface: n.Interface, Index: n.Index, Addrs: n.Addrs,
	}
	return q, q.check()
}

// Line is the question as it is sent.
func (q Question) Line() ([]byte, error) {
	b, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	if len(b) >= MaxLine {
		return nil, errors.New("the question is too long")
	}
	return append(b, '\n'), nil
}

// ParseQuestion is for the program. line may end with a newline.
func ParseQuestion(line []byte) (q Question, err error) {
	if err := strict(line, &q); err != nil {
		return Question{}, fmt.Errorf("not a question: %w", err)
	}
	if err := q.check(); err != nil {
		return Question{}, err
	}
	return q, nil
}

func (q Question) check() error {
	if err := CheckName(q.Name); err != nil {
		return err
	}
	if n := len(q.Servers); n == 0 || n > MaxServers {
		return fmt.Errorf("%d DNS servers, not 1 to %d", n, MaxServers)
	}
	for _, s := range q.Servers {
		if !serverOK(s) {
			return fmt.Errorf("%v cannot be a DNS server here", s)
		}
	}
	if q.Interface == "" || len(q.Interface) > 256 || q.Index <= 0 {
		return errors.New("the network interface is not given")
	}
	return nil
}

// ParseAnswer is for the service. It takes exactly one line and nothing after
// it, and only addresses that Usable accepts and that are not in own.
func ParseAnswer(out []byte, own []netip.Addr) ([]netip.Addr, error) {
	if len(out) > MaxLine {
		return nil, errors.New("the answer is too long")
	}
	line, ok := bytes.CutSuffix(out, []byte("\n"))
	if !ok || bytes.IndexByte(line, '\n') >= 0 {
		return nil, errors.New("the answer is not one line")
	}
	var a Answer
	if err := strict(line, &a); err != nil {
		return nil, fmt.Errorf("the answer cannot be read: %w", err)
	}
	if len(a.Addresses) > MaxAddresses || len(a.Addresses) > 0 && a.Error != "" {
		return nil, errors.New("the answer makes no sense")
	}
	var good []netip.Addr
	for _, ip := range a.Addresses {
		if !Usable(ip) {
			return nil, fmt.Errorf("the answer has the address %v, which cannot be used", ip)
		}
		if !slices.Contains(own, ip) && !slices.Contains(good, ip) {
			good = append(good, ip)
		}
	}
	switch {
	case len(good) > 0:
		return good, nil
	case a.Error != "":
		return nil, fmt.Errorf("the network's DNS has no usable answer: %.200q", a.Error)
	}
	return nil, errors.New("the network's DNS has no usable answer")
}

// strict reads exactly one JSON value without unknown fields.
func strict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("something follows it")
	}
	return nil
}

// CheckName accepts an absolute name of ordinary letters, digits, "-" and "_".
// One without a dot inside is normal: it is a Docker name. An address is none.
func CheckName(name string) error {
	host, absolute := strings.CutSuffix(name, ".")
	if !absolute || host == "" || len(name) > 254 {
		return fmt.Errorf("%.80q is not an absolute name", name)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return fmt.Errorf("%.80q is an address", name)
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return fmt.Errorf("%.80q is not a name", name)
		}
		for _, c := range []byte(label) {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
				return fmt.Errorf("%.80q has other characters than a plain name", name)
			}
		}
	}
	return nil
}

var (
	// MagicDNS is our own resolver, or an official client's.
	MagicDNS4 = netip.MustParseAddr("100.100.100.100")
	MagicDNS6 = netip.MustParseAddr("fd7a:115c:a1e0::53")

	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
	reserved    = netip.MustParsePrefix("240.0.0.0/4") // with the broadcast address
	// Windows names three of these as the DNS servers of an adapter that has
	// none. Nobody has such addresses any more.
	siteLocal = netip.MustParsePrefix("fec0::/10")
)

// ordinary is true for what one host of a network can have.
func ordinary(a netip.Addr) bool {
	return a.IsValid() && !a.Is4In6() && a.Zone() == "" && !a.IsUnspecified() && !a.IsLoopback() && !a.IsMulticast() &&
		!thisNetwork.Contains(a) && !reserved.Contains(a) && !siteLocal.Contains(a) && a != MagicDNS4 && a != MagicDNS6
}

// Usable reports whether a control server may be at a. Private addresses are
// normal for Headscale, and so are those of the carrier (100.64.0.0/10).
func Usable(a netip.Addr) bool { return ordinary(a) && !a.IsLinkLocalUnicast() }

// serverOK also allows link-local addresses: many routers announce only that
// one for DNS over IPv6.
func serverOK(a netip.Addr) bool { return ordinary(a) }

package tunwin

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"github.com/bropines/tailsocks-desktop/go/internal/wfpblock"
)

const lookupPath = `C:\Program Files\TailSocks\tailsocks-lookup.exe`

// lookupComputer also has what only a lookup needs.
type lookupComputer struct {
	*computer
	open              bool
	program           string
	luid              uint64
	servers           []netip.Addr
	openErr, closeErr error
	ran               []string // the programs of RunLookup
	asked             uint64   // the tunnel's number that Networks got
	links             []netask.Link
	dns               map[int][]netip.Addr
	routes            []netask.Route
	networksErr       error
}

func (c *lookupComputer) OpenLookup(program string, luid uint64, servers []netip.Addr) error {
	if c.openErr != nil {
		return c.openErr
	}
	c.open, c.program, c.luid, c.servers = true, program, luid, servers
	return nil
}

func (c *lookupComputer) CloseLookup() error {
	if c.closeErr == nil {
		c.open = false
	}
	return c.closeErr
}

func (c *lookupComputer) State() (wfpblock.State, error) {
	s, err := c.computer.State()
	s.Lookup = c.open
	return s, err
}

func (c *lookupComputer) Networks(tunnel uint64) ([]netask.Link, map[int][]netip.Addr, []netask.Route, error) {
	c.asked = tunnel
	return c.links, c.dns, c.routes, c.networksErr
}

func (c *lookupComputer) RunLookup(_ context.Context, path string, question []byte) ([]byte, error) {
	c.ran = append(c.ran, path)
	return question, nil
}

func newLookup(t *testing.T) (*System, *lookupComputer) {
	c := &lookupComputer{computer: newComputer()}
	c.read = disk(map[string]Security{lookupPath: installed})
	return NewSystem(exe, `C:\ProgramData\TailSocks\Service`, c, c, t.Logf), c
}

func TestProfiles(t *testing.T) {
	s, _ := newLookup(t)
	if got := s.Profiles("anybody"); got != `C:\ProgramData\TailSocks\profile-data` {
		t.Errorf("%q", got)
	}
}

// The DNS servers are those in the settings of the real adapter. What TUN, a
// VPN and Hyper-V have set on theirs does not count.
func TestNetwork(t *testing.T) {
	s, c := newLookup(t)
	ip, prefix := netip.MustParseAddr, netip.MustParsePrefix
	c.computer.luid = 99
	c.links = []netask.Link{
		{Name: "TailSocks", Index: 20, LUID: 99, Tunnel: true, Addrs: []netip.Addr{ip("100.101.1.1")}},
		{Name: "vEthernet (Default Switch)", Index: 30, LUID: 30, Addrs: []netip.Addr{ip("172.20.0.1")}},
		{Name: "Wi-Fi", Index: 12, LUID: 12, Real: true, Addrs: []netip.Addr{ip("192.168.1.20"), ip("fe80::20")}},
	}
	c.dns = map[int][]netip.Addr{
		20: {ip("100.100.100.100")},
		30: {ip("172.20.0.53")},
		12: {ip("192.168.1.1"), ip("fec0:0:0:ffff::1")},
	}
	c.routes = []netask.Route{
		{Dst: prefix("0.0.0.0/0"), Index: 20, Metric: 5},
		{Dst: prefix("0.0.0.0/0"), Index: 30, Metric: 10},
		{Dst: prefix("0.0.0.0/0"), Index: 12, Metric: 50},
	}
	n, err := s.Network()
	if err != nil || n.Interface != "Wi-Fi" || n.Index != 12 || n.LUID != 12 || c.asked != 99 ||
		!slices.Equal(n.Servers, []netip.Addr{ip("192.168.1.1")}) || !slices.Contains(n.Own, ip("172.20.0.1")) {
		t.Errorf("%+v, %v, tunnel %d", n, err, c.asked)
	}
	// The router is behind a subnet route of the tailnet.
	c.routes = append(c.routes, netask.Route{Dst: prefix("192.168.1.0/24"), Index: 20})
	if n, err := s.Network(); err == nil {
		t.Errorf("a server behind the tunnel: %v", n.Servers)
	}
	c.routes = c.routes[:3]
	for what, change := range map[string]func(){
		"the tunnel is not known": func() { c.luidErr = errors.New("Windows says no") },
		"nothing can be listed":   func() { c.networksErr = errors.New("Windows says no") },
		"only vEthernet":          func() { c.routes = c.routes[:2] },
	} {
		routes := c.routes
		change()
		if n, err := s.Network(); err == nil {
			t.Errorf("%s: %+v", what, n)
		}
		c.luidErr, c.networksErr, c.routes = nil, nil, routes
	}
}

func TestLookup(t *testing.T) {
	s, c := newLookup(t)
	n := netask.Network{LUID: 12, Servers: []netip.Addr{netip.MustParseAddr("192.168.1.1")}}
	blocking := func(when string, want bool) {
		t.Helper()
		if on, _, err := s.Blocking(); err != nil || on != want {
			t.Errorf("%s: the block is %v, %v", when, on, err)
		}
	}
	if err := s.OpenLookup(false, n); err == nil || c.open {
		t.Error("it was opened without the block")
	}
	if err := s.Block(false); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenLookup(false, n); err != nil || !c.open {
		t.Fatal(err)
	}
	if c.program != lookupPath || c.luid != 12 || !slices.Equal(c.servers, n.Servers) {
		t.Errorf("%s, %d, %v", c.program, c.luid, c.servers)
	}
	blocking("open", true)
	if out, err := s.RunLookup(t.Context(), []byte("question")); err != nil || string(out) != "question" || !slices.Equal(c.ran, []string{lookupPath}) {
		t.Errorf("%q, %v, %q", out, err, c.ran)
	}
	if err := s.CloseLookup(false); err != nil || c.open {
		t.Fatal(err)
	}
	blocking("closed", true)

	// What does not go away makes the block not whole.
	if err := s.OpenLookup(false, n); err != nil {
		t.Fatal(err)
	}
	c.closeErr = errors.New("Windows says no")
	if err := s.CloseLookup(false); err == nil {
		t.Error("no error")
	}
	blocking("a leftover", false)
	c.closeErr, c.open = nil, false

	// The whole block again, or none, ends it.
	for what, f := range map[string]func() error{"Block": func() error { return s.Block(false) }, "Unblock": s.Unblock} {
		if err := errors.Join(s.Block(false), s.OpenLookup(false, n), f()); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if s.looking {
			t.Errorf("%s does not end the lookup", what)
		}
		c.open = false
	}

	// It cannot be opened.
	if err := s.Block(false); err != nil {
		t.Fatal(err)
	}
	c.openErr = errors.New("Windows says no")
	if err := s.OpenLookup(false, n); err == nil || s.looking {
		t.Errorf("%v, looking %v", err, s.looking)
	}
}

// A program that a user can replace is neither let out nor started.
func TestLookupProgram(t *testing.T) {
	for what, read := range map[string]func(string) (Security, error){
		"missing":          disk(nil),
		"made by a user":   disk(map[string]Security{lookupPath: userMade}),
		"in a user's path": disk(map[string]Security{lookupPath: installed, `C:\Program Files\TailSocks`: userMade}),
	} {
		s, c := newLookup(t)
		if err := s.Block(false); err != nil {
			t.Fatal(err)
		}
		c.read = read
		if err := s.OpenLookup(false, netask.Network{LUID: 12}); err == nil || c.open {
			t.Errorf("%s: it is let out", what)
		}
		if _, err := s.RunLookup(t.Context(), nil); err == nil || len(c.ran) != 0 {
			t.Errorf("%s: it is started", what)
		} else if !strings.Contains(err.Error(), "only administrators") {
			t.Errorf("%s: %v", what, err)
		}
	}
}

package server

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/proxy"
	"tailscale.com/tailcfg"
	"tailscale.com/types/dnstype"
)

// testDNS answers every question over UDP and TCP, with 192.0.2.7 or with an
// error.
type testDNS struct {
	addr    string
	asked   atomic.Int32
	onlyTCP atomic.Bool // no answers over UDP

	mu    sync.Mutex
	names []string // of all questions, in order
}

// since returns the names asked after the first n questions.
func (d *testDNS) since(n int) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.names[n:])
}

func newDNS(t *testing.T, rcode dnsmessage.RCode) *testDNS {
	t.Helper()
	return newDNSAnswering(t, rcode, [4]byte{192, 0, 2, 7})
}

// newDNSAnswering is newDNS with another address in the answers.
func newDNSAnswering(t *testing.T, rcode dnsmessage.RCode, ip [4]byte) *testDNS {
	t.Helper()
	// The same port for both, UDP first: Windows may refuse a UDP port that is
	// asked for by number (ports it keeps for itself, or filters of other
	// programs), but not one that it chose.
	var ln net.Listener
	var pc net.PacketConn
	for try := 0; ; try++ {
		var err error
		if pc, err = net.ListenPacket("udp", "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		if ln, err = net.Listen("tcp", pc.LocalAddr().String()); err == nil {
			break
		}
		pc.Close()
		if try == 20 {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { ln.Close(); pc.Close() })
	d := &testDNS{addr: ln.Addr().String()}
	answer := func(b []byte) []byte {
		var m dnsmessage.Message
		if m.Unpack(b) != nil || len(m.Questions) != 1 {
			return nil
		}
		d.mu.Lock()
		d.names = append(d.names, m.Questions[0].Name.String())
		d.mu.Unlock()
		d.asked.Add(1)
		m.Response, m.RCode, m.Additionals = true, rcode, nil
		if q := m.Questions[0]; rcode == dnsmessage.RCodeSuccess && q.Type == dnsmessage.TypeA {
			m.Answers = []dnsmessage.Resource{{
				Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1},
				Body:   &dnsmessage.AResource{A: ip},
			}}
		}
		out, _ := m.Pack()
		return out
	}
	go func() {
		b := make([]byte, 4096)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			if !d.onlyTCP.Load() {
				pc.WriteTo(answer(b[:n]), from)
			}
		}
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if b, err := readTCP(c); err == nil {
					writeTCP(c, answer(b))
				}
			}()
		}
	}()
	return d
}

func readTCP(c io.Reader) ([]byte, error) {
	var n uint16
	if err := binary.Read(c, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(c, b)
	return b, err
}

func writeTCP(c io.Writer, b []byte) error {
	_, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...))
	return err
}

// askTailscaled asks the resolver of tailscaled, 100.100.100.100, as a program
// behind the account's SOCKS5 proxy would.
func askTailscaled(t *testing.T, a protocol.Account, name string) dnsmessage.Message {
	t.Helper()
	d, err := proxy.SOCKS5("tcp", a.SocksAddr, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	c, err := d.(proxy.ContextDialer).DialContext(ctx, "tcp", "100.100.100.100:53")
	if err != nil {
		t.Fatalf("no connection to 100.100.100.100 through the proxy: %v", err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(15 * time.Second))
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 1, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
	}
	b, err := m.Pack()
	if err == nil {
		err = writeTCP(c, b)
	}
	if err == nil {
		b, err = readTCP(c)
	}
	if err == nil {
		err = m.Unpack(b)
	}
	if err != nil {
		t.Fatalf("100.100.100.100 gave no answer: %v", err)
	}
	return m
}

func tailnetDNS(d *testDNS) *tailcfg.DNSConfig {
	return &tailcfg.DNSConfig{
		Proxied: true, Domains: []string{"test.ts.net"},
		Resolvers:    []*dnstype.Resolver{{Addr: d.addr}},
		ExtraRecords: []tailcfg.DNSRecord{{Name: "nas.test.ts.net", Value: "100.64.1.1"}},
	}
}

// A program that asks tailscaled's resolver through the proxy gets the rescue,
// unless it is off.
func TestDNSRescue(t *testing.T) {
	bad, good := newDNS(t, dnsmessage.RCodeServerFailure), newDNS(t, dnsmessage.RCodeSuccess)
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = tailnetDNS(bad)
	root := tempRoot(t)
	// Our own list has no ports, and a test cannot use 53.
	startEnv(t, root, plainEnviron(), "TS_DNS_FALLBACK="+good.addr)
	c := connect(t, root)
	a := c.add("a", controlURL)
	c.start(a.ID)
	a = c.login(a.ID)
	if m := askTailscaled(t, a, "nas.test.ts.net."); m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 1 {
		t.Errorf("a name in the tailnet: %v", m.GoString())
	}
	if good.asked.Load()+bad.asked.Load() != 0 {
		t.Error("a name in the tailnet was asked outside")
	}
	if m := askTailscaled(t, a, "site.invalid."); m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 1 {
		t.Errorf("with the rescue: %v", m.GoString())
	}
	rescued, failed := good.asked.Load(), bad.asked.Load()
	if rescued == 0 || failed == 0 {
		t.Errorf("the tailnet's DNS was asked %d times, the rescue %d", failed, rescued)
	}

	off := true
	c.control(protocol.ControlParams{ID: a.ID, DNSRescueOff: &off})
	a = c.newUp(a)
	if m := askTailscaled(t, a, "other.invalid."); m.RCode != dnsmessage.RCodeServerFailure {
		t.Errorf("without the rescue: %v", m.GoString())
	}
	if bad.asked.Load() == failed {
		t.Error("without the rescue: the tailnet's DNS was not asked")
	}
	// The process before may have repeated its question late. Every other name
	// comes from the one without the rescue.
	for _, name := range good.since(int(rescued)) {
		if name != "site.invalid." {
			t.Errorf("without the rescue: its server was asked for %q", name)
		} else {
			t.Log("a late question of the process before")
		}
	}
}

// TestDNSThroughSOCKS5: with a SOCKS5 proxy for control, tailscaled's resolver
// asks other servers over TCP through that proxy, see useRoutesOff, unless the
// user has chosen that they are asked directly. With the kill switch nothing
// may get there in either case.
func TestDNSThroughSOCKS5(t *testing.T) {
	dns := newDNS(t, dnsmessage.RCodeSuccess)
	dns.onlyTCP.Store(true) // UDP goes directly, and its answer could come first
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = tailnetDNS(dns)
	p := newSOCKS5(t, "", "")
	root := tempRoot(t)
	startEnv(t, root, plainEnviron(), "TS_DNS_FALLBACK="+dns.addr)
	c := connect(t, root)
	a := c.add("a", controlURL)
	address := "socks5://" + p.addr
	c.control(protocol.ControlParams{ID: a.ID, Proxy: &address})
	c.start(a.ID)
	a = c.login(a.ID)
	askTailscaled(t, a, "site.invalid.")
	known := p.asked(dns.addr)
	if known == 0 {
		t.Errorf("CONTROL: the DNS server was not asked through the proxy (%s), so this shows nothing", p)
	}
	yes, no := true, false
	restart := func(direct *bool) {
		old := a.PID
		c.control(protocol.ControlParams{ID: a.ID, DNSWithoutControlProxy: direct})
		a = c.until("a new process", a.ID, func(b protocol.Account) bool { return up(b) && b.PID != old })
	}
	restart(&yes)
	direct := dns.asked.Load()
	askTailscaled(t, a, "direct.invalid.")
	if dns.asked.Load() == direct || p.asked(dns.addr) != known {
		t.Errorf("asked directly: %d questions, the proxy was asked for %s", dns.asked.Load()-direct, p)
	}
	restart(&no)
	askTailscaled(t, a, "again.invalid.")
	if n := p.asked(dns.addr); n == known {
		t.Errorf("turned off again: the proxy was not asked (%s)", p)
	} else {
		known = n
	}
	restart(&yes) // the kill switch must not depend on it

	// The exit node is not there. The kill switch allows this computer's own
	// addresses, so the DNS server here still answers, but not through the
	// proxy. A server elsewhere would be refused. Direct questions would go
	// through SOCKS5, so they are off even if they are allowed.
	gone, on := "nMissing9CNTRL", true
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, ExitNode: &gone}, nil)
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &on, KillSwitchDNS: &on}, nil)
	b := c.until("a new process", a.ID, func(b protocol.Account) bool {
		return up(b) && b.PID != a.PID && b.ExitNode == gone
	})
	before := dns.asked.Load()
	askTailscaled(t, b, "other.invalid.")
	if dns.asked.Load() == before || p.asked(dns.addr) != known {
		t.Errorf("with the kill switch: %d questions, the proxy was asked for %s", dns.asked.Load()-before, p)
	}
	p.noUserTraffic(t, b)
}

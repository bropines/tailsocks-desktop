package server

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
)

// bridgeAsk sends one question to the bridge over UDP and returns the answer.
func bridgeAsk(t *testing.T, listen, name string) dnsmessage.Message {
	t.Helper()
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 77, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("udp", listen)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Write(b); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("the bridge did not answer: %v", err)
	}
	var got dnsmessage.Message
	if err := got.Unpack(buf[:n]); err != nil {
		t.Fatal(err)
	}
	return got
}

// The bridge, with a real tailscaled that is connected to a local control
// server: the names of the tailnet and the rest come from tailscaled's
// resolver through the account's SOCKS5 proxy. If the account is stopped, the
// answer is SERVFAIL, and no server is asked by the bridge.
func TestDNSBridge(t *testing.T) {
	dns := newDNS(t, dnsmessage.RCodeSuccess)
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = tailnetDNS(dns)
	root := tempRoot(t)
	startEnv(t, root, plainEnviron(), "TS_DNS_FALLBACK="+dns.addr)
	c := connect(t, root)
	if c.snap.DNSBridge == nil || c.snap.DNSBridge.State != protocol.DNSBridgeOff || c.snap.DNSBridge.Port != protocol.DNSBridgeDefaultPort {
		t.Fatalf("the bridge is not off at the start: %+v", c.snap.DNSBridge)
	}
	a := c.add("a", controlURL)
	c.start(a.ID) // it runs, but is not logged in: not connected

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	var view protocol.DNSBridge
	c.must(protocol.MethodDNSBridgeSet, protocol.DNSBridgeParams{On: new(true), Account: &a.ID, Port: &port}, &view)
	listen := "127.0.0.1:" + strconv.Itoa(port)
	if view.State != protocol.DNSBridgeOn || view.Listen != listen || view.Outside {
		t.Fatalf("%+v", view)
	}
	// A tailscaled that is not connected has no routes, and its proxy could
	// connect directly. So the bridge does not use it.
	if m := bridgeAsk(t, listen, "site.invalid."); m.RCode != dnsmessage.RCodeServerFailure || len(m.Answers) != 0 {
		t.Errorf("an account that is not connected: %v", m.GoString())
	}
	if dns.asked.Load() != 0 {
		t.Error("something was asked while the account was not connected")
	}
	// The layer refuses by itself, before the proxy is asked: tailscaled
	// would also fail, but that must not be what this relies on.
	c.until("the first failure", a.ID, func(protocol.Account) bool { return c.snap.DNSBridge != nil && c.snap.DNSBridge.Failures >= 1 })
	if got := c.snap.DNSBridge; !strings.Contains(got.Problem, "not connected") {
		t.Errorf("the bridge did not refuse an account that is not connected: %+v", got)
	}
	a = c.login(a.ID)

	if m := bridgeAsk(t, listen, "nas.test.ts.net."); m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 1 || m.ID != 77 ||
		m.Answers[0].Body.(*dnsmessage.AResource).A != [4]byte{100, 64, 1, 1} {
		t.Errorf("a name in the tailnet: %v", m.GoString())
	}
	before := dns.asked.Load()
	if m := bridgeAsk(t, listen, "site.invalid."); m.RCode != dnsmessage.RCodeSuccess || len(m.Answers) != 1 || dns.asked.Load() == before {
		t.Errorf("another name: %v, the tailnet's server was asked %d times", m.GoString(), dns.asked.Load()-before)
	}
	c.until("the counters", a.ID, func(protocol.Account) bool { return c.snap.DNSBridge != nil && c.snap.DNSBridge.Queries >= 3 })
	if got := c.snap.DNSBridge; got.State != protocol.DNSBridgeOn || got.Failures != 1 { // only the one while it was not connected
		t.Errorf("%+v", got)
	}

	// A user's stop is final: the bridge does not wake the account, and does
	// not ask anybody else.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
	c.until("stopped", a.ID, func(b protocol.Account) bool { return b.Process == protocol.ProcessStopped })
	asked := dns.asked.Load()
	if m := bridgeAsk(t, listen, "site.invalid."); m.RCode != dnsmessage.RCodeServerFailure || len(m.Answers) != 0 {
		t.Errorf("an account that is stopped: %v", m.GoString())
	}
	if dns.asked.Load() != asked {
		t.Error("the bridge got an answer from somebody while the account was stopped")
	}
	if b := c.until("still stopped", a.ID, func(protocol.Account) bool { return true }); b.Process != protocol.ProcessStopped {
		t.Errorf("the account is %s", b.Process)
	}
	c.until("the failure", a.ID, func(protocol.Account) bool { return c.snap.DNSBridge != nil && c.snap.DNSBridge.Failures >= 2 })
	if got := c.snap.DNSBridge; !strings.Contains(got.Problem, "stopped") || got.State != protocol.DNSBridgeOn {
		t.Errorf("%+v", got)
	}

	// Turned off, nothing listens, and the choices stay.
	c.must(protocol.MethodDNSBridgeSet, protocol.DNSBridgeParams{On: new(false)}, &view)
	if view.State != protocol.DNSBridgeOff || view.Port != port || view.Account != a.ID {
		t.Errorf("%+v", view)
	}
	if conn, err := net.DialTimeout("tcp", listen, time.Second); err == nil {
		conn.Close()
		t.Error("it still listens")
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodDNSBridgeSet, protocol.DNSBridgeParams{})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodDNSBridgeSet, protocol.DNSBridgeParams{Account: new("nobody")})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodDNSBridgeSet, protocol.DNSBridgeParams{Address: new("example.com")})
}

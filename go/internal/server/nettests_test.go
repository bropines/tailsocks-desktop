package server

import (
	"net/netip"
	"runtime"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/tailcfg"
)

func (c *conn) ping(id, node string) (p protocol.Ping) {
	c.t.Helper()
	c.must(protocol.MethodAccountPing, protocol.DeviceParams{ID: id, Node: node}, &p)
	return p
}

func TestPing(t *testing.T) {
	t.Parallel() // it waits for an answer that does not come
	n := newNetwork(t)
	c, one, two := n.c, n.one, n.two.Self.ID
	p := c.ping(one.ID, two)
	// Between two programs on one computer the answer can come within one step
	// of Windows' clock. Then it took 0 ms, and both have said that it came.
	if p.Status != protocol.PingAnswered || p.LatencyMS < 0 || p.LatencyMS == 0 && runtime.GOOS != "windows" || p.Error != "" {
		t.Fatalf("the first ping: %+v", p)
	}
	switch p.Path {
	case protocol.PathDirect:
		if _, err := netip.ParseAddrPort(p.Addr); err != nil {
			t.Errorf("the direct way: %v", err)
		}
	case protocol.PathRelay:
		if p.Addr != "test" { // the region's code
			t.Errorf("the way is %+v", p)
		}
	default:
		t.Errorf("the way is %+v", p)
	}

	ask := func(node string) protocol.DeviceParams { return protocol.DeviceParams{ID: one.ID, Node: node} }
	for _, node := range []string{"none", "", one.Self.ID} {
		c.wantCode(protocol.CodeState, protocol.MethodAccountPing, ask(node))
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountPing, protocol.DeviceParams{ID: "none", Node: two})

	// Nobody has the key of this device, but it is in the network map.
	address := func(n *tailcfg.Node, ip string) {
		n.Addresses = []netip.Prefix{netip.MustParsePrefix(ip + "/32")}
		n.AllowedIPs = n.Addresses
	}
	silent := fakeNode(t, n.ctl, "silent.example.ts.net.", func(n *tailcfg.Node) { address(n, "100.90.0.1") })
	mullvad := fakeNode(t, n.ctl, "se-got-wg-001.mullvad.ts.net.", func(n *tailcfg.Node) {
		address(n, "100.90.0.2")
		n.IsWireGuardOnly = true
	})
	c.until("the new devices", one.ID, func(a protocol.Account) bool {
		// At first they have other addresses.
		return slices.Contains(peerOf(a, silent).IPs, "100.90.0.1") && slices.Contains(peerOf(a, mullvad).IPs, "100.90.0.2")
	})
	if p := c.ping(one.ID, mullvad); p != (protocol.Ping{Status: protocol.PingImpossible}) {
		t.Errorf("a device with another WireGuard: %+v", p)
	}
	if p := c.ping(one.ID, silent); p != (protocol.Ping{Status: protocol.PingNoAnswer}) {
		t.Errorf("a device that does not answer: %+v", p)
	}
	// The control server has sent no profile of its owner.
	var d protocol.Device
	c.must(protocol.MethodAccountDevice, ask(silent), &d)
	if d.NodeKey == "" || d.User != "" {
		t.Errorf("more about a device without a profile: %+v", d)
	}

	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: new(false)}, nil)
	c.until("disconnected", one.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	for _, method := range []string{protocol.MethodAccountNetcheck, protocol.MethodAccountDNS} {
		c.wantCode(protocol.CodeState, method, protocol.AccountParams{ID: one.ID})
		c.wantCode(protocol.CodeNotFound, method, protocol.AccountParams{ID: "none"})
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountPing, ask(two))
	c.wantCode(protocol.CodeState, protocol.MethodAccountDNSQuery, protocol.DNSQueryParams{ID: one.ID, Name: "site.invalid"})
}

// The real tailscaled writes its report into its log. This finds out when it
// does that in another way, or is built without its log or the debug API.
func TestNetcheck(t *testing.T) {
	ctl, controlURL := localControl(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	a := c.add("a", controlURL)
	c.wantCode(protocol.CodeState, protocol.MethodAccountNetcheck, protocol.AccountParams{ID: a.ID})
	c.start(a.ID)
	a = c.login(a.ID)
	check := func() (n protocol.Netcheck) {
		t.Helper()
		c.must(protocol.MethodAccountNetcheck, protocol.AccountParams{ID: a.ID}, &n)
		return n
	}
	n := check()
	if n.Status != protocol.NetcheckDone || n.At == 0 || n.UDP == nil || !*n.UDP || n.IPv4 == nil || !*n.IPv4 {
		t.Fatalf("the report: %+v", n)
	}
	if _, err := netip.ParseAddr(n.PublicV4); err != nil { // what the test server saw
		t.Errorf("the public address: %v", err)
	}
	// When STUN completes within one step of Windows' clock, netcheck records
	// 0 and logConciseReport omits it from derpdist=, leaving LatencyMS nil.
	if len(n.Relays) != len(ctl.DERPMap.Regions) || n.Relays[0].Code != "test" || !n.Relays[0].Home ||
		n.Relays[0].LatencyMS == nil && runtime.GOOS != "windows" || n.Relays[0].LatencyMS != nil && *n.Relays[0].LatencyMS < 0 {
		t.Errorf("the relays: %+v", n.Relays)
	}
	if (n.MTU > 0) != (n.Interface != "") || (n.MTU > 0) != (n.MTUNeeded > 0) {
		t.Errorf("the interface: %q, %d, %d", n.Interface, n.MTU, n.MTUNeeded)
	}
	if again := check(); again.At != n.At {
		t.Errorf("at once there was a new report, at %d and not %d", again.At, n.At)
	}
}

// No name goes out before all reasons to ask the user are accepted.
func TestDNSQuery(t *testing.T) {
	dns := newDNS(t, dnsmessage.RCodeSuccess)
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = tailnetDNS(dns)
	root := tempRoot(t)
	startEnv(t, root, plainEnviron(), "TS_DNS_FALLBACK="+dns.addr)
	c := connect(t, root)
	a := c.add("a", controlURL)
	c.start(a.ID)
	a = c.login(a.ID)

	var info protocol.DNS
	c.must(protocol.MethodAccountDNS, protocol.AccountParams{ID: a.ID}, &info)
	if !info.MagicDNS || info.Off || info.Records != 1 || info.Proxies != protocol.ProxyDNSTailscaled ||
		!slices.Equal(info.Servers, []protocol.DNSServer{{Addr: dns.addr}}) || !slices.Equal(info.Search, []string{"test.ts.net"}) {
		t.Errorf("the DNS of the network: %+v", info)
	}
	for _, p := range []protocol.DNSQueryParams{{Name: ""}, {Name: "a b"}, {Name: "site.invalid", Type: "ALL"}} {
		p.ID = a.ID
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountDNSQuery, p)
	}

	look := func(name string, accept ...string) (answer protocol.DNSAnswer) {
		t.Helper()
		c.must(protocol.MethodAccountDNSQuery, protocol.DNSQueryParams{ID: a.ID, Name: name, Accept: accept}, &answer)
		return answer
	}
	asks := func(what string, want, accept []string) {
		t.Helper()
		before := dns.asked.Load()
		answer := look("question.invalid", accept...)
		if !slices.Equal(answer.Ask, want) || answer.Code != "" || answer.Servers != nil {
			t.Errorf("%s: %+v, want the question %q", what, answer, want)
		}
		if dns.asked.Load() != before {
			t.Errorf("%s: the name went out before the question", what)
		}
	}
	asks("no exit node", []string{protocol.DNSLeavesNoExit}, nil)
	asks("another reason", []string{protocol.DNSLeavesNoExit}, []string{protocol.DNSLeavesDirect})

	before := dns.asked.Load()
	answer := look("site.invalid", protocol.DNSLeavesNoExit)
	if answer.Code != "NOERROR" || len(answer.Records) != 1 || answer.Records[0].Value != "192.0.2.7" || answer.At == 0 {
		t.Errorf("the answer: %+v", answer)
	}
	if !slices.Equal(answer.Servers, []protocol.DNSServer{{Addr: dns.addr}}) || dns.asked.Load() == before {
		t.Errorf("the servers: %+v, %d questions", answer.Servers, dns.asked.Load()-before)
	}
	known := dns.asked.Load()
	if answer := look("nas.test.ts.net", protocol.DNSLeavesNoExit); len(answer.Records) != 1 || answer.Records[0].Value != "100.64.1.1" {
		t.Errorf("a name in the tailnet: %+v", answer)
	}
	for _, name := range dns.since(int(known)) {
		if name == "nas.test.ts.net." {
			t.Error("a name in the tailnet was asked outside")
		}
	}

	gone, on, off := "nMissing9CNTRL", true, false
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, ExitNode: &gone}, nil)
	c.until("the exit node", a.ID, func(b protocol.Account) bool { return b.ExitNode == gone })
	asks("no kill switch", []string{protocol.DNSLeavesNoSwitch}, []string{protocol.DNSLeavesNoExit})

	restart := func(o protocol.OptionsParams) {
		t.Helper()
		o.ID = a.ID
		old := a.PID
		c.must(protocol.MethodAccountOptions, o, nil)
		a = c.until("a new process", a.ID, func(b protocol.Account) bool { return up(b) && b.PID != old && b.ExitNode == gone })
	}
	restart(protocol.OptionsParams{KillSwitch: &on, KillSwitchDNS: &on})
	asks("a direct question is allowed", []string{protocol.DNSLeavesDirect}, []string{protocol.DNSLeavesNoExit, protocol.DNSLeavesNoSwitch})
	c.must(protocol.MethodAccountDNS, protocol.AccountParams{ID: a.ID}, &info)
	if info.Proxies != protocol.ProxyDNSTailscaled || len(info.Backup) == 0 {
		t.Errorf("what the proxies do with the kill switch: %+v", info)
	}
	// The kill switch allows this computer's own addresses, so here the
	// server may answer. What matters is that there is no question.
	restart(protocol.OptionsParams{KillSwitchDNS: &off})
	if answer := look("protected.invalid"); len(answer.Ask) != 0 || answer.Code == "" {
		t.Errorf("with the kill switch and an exit node: %+v", answer)
	}
}

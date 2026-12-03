package server

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tstest/integration/testcontrol"
)

// Like server_test.go: the real tailscaled and a test control server.

// changeNode changes what the control server says about a node.
func changeNode(t *testing.T, ctl *testcontrol.Server, id string, change func(n *tailcfg.Node)) {
	t.Helper()
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == id {
			change(n)
			ctl.UpdateNode(n)
			return
		}
	}
	t.Fatalf("the control server has no node %s", id)
}

// fakeNode adds a device that does not run, and returns its ID.
func fakeNode(t *testing.T, ctl *testcontrol.Server, name string, change func(n *tailcfg.Node)) string {
	t.Helper()
	ctl.AddFakeNode()
	for _, n := range ctl.AllNodes() {
		if n.Name == "" && !n.Hostinfo.Valid() {
			n.Name, n.Online = name, new(true)
			n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux"}).View() // without it tailscaled panics
			change(n)
			ctl.UpdateNode(n)
			return string(n.StableID)
		}
	}
	t.Fatal("no node was added")
	return ""
}

func offersExit(n *tailcfg.Node) {
	n.AllowedIPs = append(n.AllowedIPs, tsaddr.AllIPv4(), tsaddr.AllIPv6())
}

// peerOf returns a device of an account, or an empty one.
func peerOf(a protocol.Account, id string) (n protocol.Node) {
	if at := slices.IndexFunc(a.Peers, func(n protocol.Node) bool { return n.ID == id }); at >= 0 {
		n = a.Peers[at]
	}
	return n
}

func (c *conn) traffic(id, node string) protocol.DeviceTraffic {
	c.t.Helper()
	var t protocol.Traffic
	c.must(protocol.MethodAccountTraffic, protocol.AccountParams{ID: id}, &t)
	for _, d := range t.Devices {
		if d.ID == node {
			return d
		}
	}
	return protocol.DeviceTraffic{Path: protocol.PathIdle}
}

// untilTraffic asks as often as the layer answers with something new.
func (c *conn) untilTraffic(what, id, node string, limit time.Duration, ok func(protocol.DeviceTraffic) bool) protocol.DeviceTraffic {
	c.t.Helper()
	var last protocol.DeviceTraffic
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(time.Second) {
		if last = c.traffic(id, node); ok(last) {
			return last
		}
	}
	c.t.Fatalf("%s: never came, the last was %+v", what, last)
	return last
}

// network is two accounts that see each other, and a page that the first one
// can get from the second one.
type network struct {
	ctl      *testcontrol.Server
	root     string
	c        *conn
	one, two protocol.Account
	page     string
	get      func() error
}

const pageSize = 300_000

func newNetwork(t *testing.T, env ...string) *network {
	t.Helper()
	n := &network{}
	var controlURL string
	n.ctl, controlURL = control(t)
	n.root = tempRoot(t)
	start(t, n.root, env...)
	n.c = connect(t, n.root)
	one, two := n.c.add("one", controlURL), n.c.add("two", controlURL)
	for _, a := range []protocol.Account{one, two} {
		n.c.start(a.ID)
		n.c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
	}
	n.two = n.c.until("two is up", two.ID, up)
	n.one = n.c.until("one sees two", one.ID, func(a protocol.Account) bool { return up(a) && len(a.Peers) == 1 })

	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(bytes.Repeat([]byte("x"), pageSize))
	}))
	t.Cleanup(web.Close)
	_, port, _ := net.SplitHostPort(web.Listener.Addr().String())
	n.page = "http://" + net.JoinHostPort(n.two.Self.IPs[0], port)
	tr := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: n.one.HTTPAddr})}
	t.Cleanup(tr.CloseIdleConnections)
	n.get = func() error {
		res, err := (&http.Client{Transport: tr, Timeout: 20 * time.Second}).Get(n.page)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return n
}

func TestTraffic(t *testing.T) {
	t.Parallel() // it waits until the devices are idle
	n := newNetwork(t)
	c, one, two := n.c, n.one, n.two.Self.ID

	if d := c.traffic(one.ID, two); d.Path != protocol.PathIdle {
		t.Errorf("before the first connection the way is %+v", d)
	}
	if err := n.get(); err != nil {
		t.Fatal(err)
	}
	isDirect := func(d protocol.DeviceTraffic) bool {
		n.get()
		return d.Path == protocol.PathDirect
	}
	d := c.untilTraffic("a direct way", one.ID, two, 30*time.Second, isDirect)
	if _, err := netip.ParseAddrPort(d.Addr); err != nil || d.Rx < pageSize || d.Tx <= 0 || d.Tx >= d.Rx {
		t.Errorf("the direct way is %+v, %v", d, err)
	}
	other := c.traffic(n.two.ID, one.Self.ID)
	if other.Tx < pageSize || other.Rx <= 0 {
		t.Errorf("the other side has %+v", other)
	}

	// Traffic is no change: it sends no snapshots.
	time.Sleep(3 * time.Second) // what still comes from the beginning
	c.account(one.ID)
	before := connect(t, n.root).snap.Seq
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if err := n.get(); err != nil {
			t.Fatal(err)
		}
		c.traffic(one.ID, two)
	}
	if changes := connect(t, n.root).snap.Seq - before; changes > 2 {
		t.Errorf("10 seconds of traffic made %d new snapshots", changes)
	}

	// tailscaled goes on knowing the address, but this device is idle.
	was := c.untilTraffic("idle", one.ID, two, 90*time.Second, func(d protocol.DeviceTraffic) bool {
		return d.Path == protocol.PathIdle
	})
	if was.Addr != "" || was.Rx < d.Rx || was.Tx < d.Tx {
		t.Errorf("idle: %+v, while it was direct: %+v", was, d)
	}

	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: new(false)}, nil)
	c.until("disconnected", one.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	c.wantCode(protocol.CodeState, protocol.MethodAccountTraffic, protocol.AccountParams{ID: one.ID})
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	c.wantCode(protocol.CodeState, protocol.MethodAccountTraffic, protocol.AccountParams{ID: one.ID})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountTraffic, protocol.AccountParams{ID: "none"})
}

func TestTrafficThroughRelay(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, "TS_DEBUG_ALWAYS_USE_DERP=1")
	if err := n.get(); err != nil {
		t.Fatal(err)
	}
	d := n.c.untilTraffic("a way through the relay", n.one.ID, n.two.Self.ID, 20*time.Second, func(d protocol.DeviceTraffic) bool {
		n.get()
		return d.Path != protocol.PathIdle && d.Rx >= pageSize
	})
	if d.Path != protocol.PathRelay || d.Addr != "test" { // the region's code
		t.Errorf("the way is %+v", d)
	}
}

func TestDevices(t *testing.T) {
	t.Parallel()
	n := newNetwork(t)
	c, one, two := n.c, n.one, n.two.Self.ID
	p := peerOf(one, two)
	if p.Owner != n.two.User || p.Owner == one.User || p.Owner == "" || p.LastSeen != 0 || p.Expired || p.Shared != "" {
		t.Errorf("the other device is %+v, its user is %q", p, n.two.User)
	}

	var dev protocol.Device
	for _, id := range []string{two, one.Self.ID} {
		dev = protocol.Device{}
		c.must(protocol.MethodAccountDevice, protocol.DeviceParams{ID: one.ID, Node: id}, &dev)
		if dev.OSVersion == "" || dev.Version == "" {
			t.Errorf("more about %s: %+v", id, dev)
		}
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountDevice, protocol.DeviceParams{ID: one.ID, Node: "none"})

	// It goes offline. The test control server does not see that by itself.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: n.two.ID}, nil)
	seen, expiry := time.Now().Add(-time.Hour), time.Now().Add(-time.Minute)
	changeNode(t, n.ctl, two, func(n *tailcfg.Node) {
		n.Online, n.LastSeen, n.KeyExpiry = new(false), &seen, expiry
		n.Expired = true // not by the time: this control server lives in 2020
		n.Tags = []string{"tag:server"}
		n.Hostinfo = (&tailcfg.Hostinfo{OS: "android", App: "tailsocks"}).View()
	})
	a := c.until("offline", one.ID, func(a protocol.Account) bool { return peerOf(a, two).LastSeen != 0 })
	p = peerOf(a, two)
	if p.Online || p.LastSeen != seen.Unix() || p.KeyExpiry-expiry.Unix() > 1 || expiry.Unix()-p.KeyExpiry > 1 {
		t.Errorf("the offline device is %+v, seen %d, expired %d", p, seen.Unix(), expiry.Unix())
	}
	if p.Owner != "" || !slices.Equal(p.Tags, []string{"tag:server"}) || p.App != "tailsocks" || p.OS != "android" {
		t.Errorf("the device with a tag is %+v", p)
	}
	c.until("expired", one.ID, func(a protocol.Account) bool { return peerOf(a, two).Expired })

	// Back online, the old time is gone.
	changeNode(t, n.ctl, two, func(n *tailcfg.Node) { n.Online = new(true) })
	c.until("online", one.ID, func(a protocol.Account) bool {
		p := peerOf(a, two)
		return p.Online && p.LastSeen == 0
	})

	out := fakeNode(t, n.ctl, "guest.other.ts.net.", func(n *tailcfg.Node) {
		n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux", ShareeNode: true}).View()
	})
	in := fakeNode(t, n.ctl, "shared.other.ts.net.", func(n *tailcfg.Node) { n.Sharer = 1 })
	a = c.until("shared devices", one.ID, func(a protocol.Account) bool { return len(a.Peers) == 3 })
	if a, b := peerOf(a, in), peerOf(a, out); a.Shared != protocol.SharedIn || b.Shared != protocol.SharedOut {
		t.Errorf("the shared devices are %+v and %+v", a, b)
	}
}

func TestSuggestedExitNode(t *testing.T) {
	ctl, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one := c.add("one", controlURL)
	ask := protocol.AccountParams{ID: one.ID}
	c.wantCode(protocol.CodeState, protocol.MethodAccountSuggest, ask)
	c.start(one.ID)
	c.wantCode(protocol.CodeState, protocol.MethodAccountSuggest, ask)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID}, nil)
	c.until("one is up", one.ID, up)

	suggest := func() (s protocol.Suggestion) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			c.must(protocol.MethodAccountSuggest, ask, &s)
			if s.Status != protocol.SuggestNotReady || time.Now().After(end) {
				return s
			}
		}
	}
	// An exit node that is only offered, but not recommended.
	plain := fakeNode(t, ctl, "plain.example.ts.net.", offersExit)
	c.until("an exit node", one.ID, func(a protocol.Account) bool { return peerOf(a, plain).ExitNodeOption })
	if s := suggest(); s != (protocol.Suggestion{Status: protocol.SuggestNone}) {
		t.Errorf("without a recommended exit node: %+v", s)
	}

	best := fakeNode(t, ctl, "best.example.ts.net.", func(n *tailcfg.Node) {
		offersExit(n)
		n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux", Location: &tailcfg.Location{Country: "Germany", City: "Berlin"}}).View()
		ctl.SetNodeCapMap(n.Key, tailcfg.NodeCapMap{nodecap.SuggestExitNode: nil})
	})
	c.until("the best exit node", one.ID, func(a protocol.Account) bool { return peerOf(a, best).ExitNodeOption })
	s := suggest()
	if want := (protocol.Suggestion{
		Status: protocol.SuggestFound, ID: best, Name: "best.example.ts.net",
		Country: "Germany", City: "Berlin", Rule: protocol.RuleNearest,
	}); s != want {
		t.Errorf("the suggestion is %+v, want %+v", s, want)
	}
	if a := c.account(one.ID); a.ExitNode != "" {
		t.Errorf("a suggestion has selected %q", a.ExitNode)
	}

	// With the kill switch, and an exit node that is missing. So every request
	// to the internet must be refused, and not just get no answer.
	old := c.account(one.ID).PID
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitch: new(true)}, nil)
	c.until("the kill switch", one.ID, func(a protocol.Account) bool {
		return up(a) && a.PID != old && a.Options.KillSwitch && peerOf(a, plain).ExitNodeOption
	})
	kept := "nMissing9CNTRL"
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &kept}, nil)
	selected := func(id string) func(protocol.Account) bool {
		return func(a protocol.Account) bool { return a.ExitNode == id }
	}
	a := c.until("the missing exit node", one.ID, selected(kept))

	// Between the suggestion and the choice the device changes. The choice
	// fails, the old exit node stays selected, and nothing goes around it.
	try := func(what, id, why string) {
		t.Helper()
		msg := c.wantCode(protocol.CodeState, protocol.MethodAccountUseExitNode, protocol.DeviceParams{ID: one.ID, Node: id})
		if !bytes.Contains([]byte(msg), []byte(why)) {
			t.Errorf("%s: the error is %q", what, msg)
		}
		time.Sleep(500 * time.Millisecond)
		if d := connect(t, root).account(one.ID); d.ExitNode != kept {
			t.Errorf("%s: the exit node is %q", what, d.ExitNode)
		}
	}
	changeNode(t, ctl, best, func(n *tailcfg.Node) { n.Online = new(false) })
	c.until("offline", one.ID, func(a protocol.Account) bool { return !peerOf(a, best).Online })
	try("offline", best, "offline")
	changeNode(t, ctl, best, func(n *tailcfg.Node) { n.Online, n.AllowedIPs = new(true), slices.Clone(n.Addresses) })
	c.until("not offered", one.ID, func(a protocol.Account) bool { return !peerOf(a, best).ExitNodeOption })
	try("not offered", best, "not offered")
	try("gone", "nGone9CNTRL", "not in the network")
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountUseExitNode, protocol.DeviceParams{ID: one.ID})
	if !blocked(t, l, a) {
		t.Error("after the failed choices the kill switch does not refuse a request")
	}

	changeNode(t, ctl, best, offersExit)
	c.until("offered again", one.ID, func(a protocol.Account) bool { return peerOf(a, best).ExitNodeOption })
	c.must(protocol.MethodAccountUseExitNode, protocol.DeviceParams{ID: one.ID, Node: best}, nil)
	c.until("the best exit node is selected", one.ID, selected(best))
}

// A client that only makes a call does not need the accounts.
func TestBriefHello(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	connect(t, root).add("one", "")
	for _, p := range []protocol.HelloParams{{Brief: true}, {Brief: true, Events: true}, {}} {
		var h protocol.HelloResult
		p.Protocol = protocol.Version
		open(t, root).must(protocol.MethodHello, p, &h)
		want := 1
		if p.Brief && !p.Events {
			want = 0
		}
		if h.Snapshot.Accounts == nil || len(h.Snapshot.Accounts) != want {
			t.Errorf("%+v: the accounts are %+v", p, h.Snapshot.Accounts)
		}
	}
}

package server

import (
	"bytes"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tka"
	"tailscale.com/types/key"
)

// untilLock asks until the answer is right.
func (c *conn) untilLock(what, id string, ok func(protocol.Lock) bool) (l protocol.Lock) {
	c.t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		l = protocol.Lock{}
		c.must(protocol.MethodAccountLock, protocol.AccountParams{ID: id}, &l)
		if ok(l) {
			return l
		}
	}
	c.t.Fatalf("%s: never came, the last was %+v", what, l)
	return l
}

// The real tailscaled with a lock that only this test turns on. It is like
// TestTailnetLock of Tailscale's own integration tests.
func TestTailnetLock(t *testing.T) {
	ctl, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one := c.add("one", controlURL)
	ask := protocol.AccountParams{ID: one.ID}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountLock, protocol.AccountParams{ID: "none"})
	c.wantCode(protocol.CodeState, protocol.MethodAccountLock, ask)
	c.start(one.ID)
	c.wantCode(protocol.CodeState, protocol.MethodAccountLock, ask)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID}, nil)
	one = c.until("one is up", one.ID, up)

	state := func(want string) func(protocol.Lock) bool {
		return func(l protocol.Lock) bool { return l.State == want }
	}
	// This control server offers no lock at first, like Headscale.
	if got := c.untilLock("unavailable", one.ID, state(protocol.LockUnavailable)); got.Key == "" || got.NodeKey == "" {
		t.Errorf("without the lock: %+v", got)
	}
	for _, n := range ctl.AllNodes() {
		ctl.SetNodeCapMap(n.Key, tailcfg.NodeCapMap{nodecap.TailnetLock: nil})
	}
	c.untilLock("off", one.ID, state(protocol.LockOff))

	lc := localClient(t, l, one.ID)
	st, err := lc.TailnetLockStatus(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	trusted := []tka.Key{{Kind: tka.Key25519, Public: st.PublicKey.Verifier(), Votes: 1}}
	off := [][]byte{tka.DisablementKDF(bytes.Repeat([]byte{1}, 32))}
	if _, err := lc.TailnetLockInit(t.Context(), trusted, off, nil); err != nil {
		t.Fatal(err)
	}
	// It comes after the lock, so nobody has signed it.
	id := fakeNode(t, ctl, "new.example.ts.net.", func(*tailcfg.Node) {})
	got := c.untilLock("a device that waits", one.ID, func(l protocol.Lock) bool {
		return l.Signed && len(l.Waiting) == 1
	})
	w := got.Waiting[0]
	if got.State != protocol.LockOn || !got.Trusted || len(got.Keys) != 1 || !got.Keys[0].Own || got.Keys[0].Key != got.Key {
		t.Errorf("with the lock: %+v", got)
	}
	if w.ID != id || w.Name != "new.example.ts.net" || len(got.Refused) != 0 {
		t.Errorf("the device that waits is %+v, refused are %+v", w, got.Refused)
	}
	if p := peerOf(c.account(one.ID), id); p.ID != "" {
		t.Errorf("a device without a signature is in the network: %+v", p)
	}

	sign := protocol.LockSignParams{ID: one.ID, Node: w.ID, Key: w.Key}
	for _, change := range []func(*protocol.LockSignParams){
		func(p *protocol.LockSignParams) { p.Key = "" },
		func(p *protocol.LockSignParams) { p.Key = w.Key[:len(w.Key)-2] },
		func(p *protocol.LockSignParams) { p.Key = got.Key }, // of the lock, not of a device
		func(p *protocol.LockSignParams) { p.Node = "" },
	} {
		p := sign
		change(&p)
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLockSign, p)
	}
	other := sign
	other.Key = key.NewNode().Public().String()
	c.wantCode(protocol.CodeState, protocol.MethodAccountLockSign, other)
	var after protocol.Lock // a new one: what is missing in the answer would keep its value
	c.must(protocol.MethodAccountLock, ask, &after)
	if len(after.Waiting) != 1 {
		t.Fatalf("a refused request has signed something: %+v", after)
	}

	c.must(protocol.MethodAccountLockSign, sign, nil)
	c.untilLock("nobody waits", one.ID, func(l protocol.Lock) bool { return len(l.Waiting) == 0 && len(l.Refused) == 0 })
	c.until("the signed device", one.ID, func(a protocol.Account) bool { return peerOf(a, id).ID == id })
	c.wantCode(protocol.CodeState, protocol.MethodAccountLockSign, sign) // it waits no longer
}

func TestWhoIs(t *testing.T) {
	n := newNetwork(t)
	c, id := n.c, n.one.ID
	who := func(addr string) (w protocol.WhoIs) {
		t.Helper()
		c.must(protocol.MethodAccountWhoIs, protocol.WhoIsParams{ID: id, Addr: addr}, &w)
		return w
	}
	for _, addr := range []string{n.two.Self.IPs[0], n.two.Self.IPs[0] + ":80"} {
		if w := who(addr); !w.Found || w.Node != n.two.Self.ID || w.User != n.two.User || len(w.IPs) == 0 {
			t.Errorf("%s is %+v", addr, w)
		}
	}
	if w := who("192.0.2.1"); w.Found || w.Node != "" {
		t.Errorf("nobody is %+v", w)
	}
	for _, addr := range []string{"", "phone", "100.64.0.1:", "100.64.0.0/10", "http://100.64.0.1"} {
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountWhoIs, protocol.WhoIsParams{ID: id, Addr: addr})
	}

	var d protocol.Device
	c.must(protocol.MethodAccountDevice, protocol.DeviceParams{ID: id, Node: n.two.Self.ID}, &d)
	if d.User != n.two.User || d.NodeKey == "" || len(d.Capabilities) == 0 || len(d.Routes) != 0 {
		t.Errorf("more about the device: %+v", d)
	}
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: id}, nil)
	c.wantCode(protocol.CodeState, protocol.MethodAccountWhoIs, protocol.WhoIsParams{ID: id, Addr: "192.0.2.1"})
}

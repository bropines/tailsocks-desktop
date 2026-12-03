package server

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// A paired device is only reached as a device of the tailnet. Another exit
// node changes nothing about that, with the kill switch too. If the tailnet's
// policy hides the device, or gives its address to another one, nothing is sent.
func TestRemoteStaysInTheTailnet(t *testing.T) {
	ctl, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	device := &remotetest.Device{Name: "tv", Class: "owner", Script: map[string][]remotetest.Reply{}}
	site := httptest.NewServer(device)
	defer site.Close()
	l.s.cfg.RemotePort = netip.MustParseAddrPort(site.Listener.Addr().String()).Port() // nothing runs yet

	one, two := c.add("one", controlURL), c.add("two", controlURL)
	for _, a := range []protocol.Account{one, two} {
		c.start(a.ID)
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	}
	two = c.until("two is up", two.ID, up)
	tv := two.Self.ID
	device.Do(func(d *remotetest.Device) { d.Node = tv })
	exit := fakeNode(t, ctl, "exit.example.ts.net.", offersExit) // it does not run
	one = c.until("one sees both", one.ID, func(a protocol.Account) bool {
		return up(a) && peerOf(a, tv).ID != "" && peerOf(a, exit).ExitNodeOption
	})

	ask := func() protocol.RemoteState {
		t.Helper()
		var s protocol.RemoteState
		c.must(protocol.MethodRemoteStatus, protocol.DeviceParams{ID: one.ID, Node: tv}, &s)
		return s
	}
	reached := func(what string) {
		t.Helper()
		var s protocol.RemoteState
		for range 5 { // right after a start the device may not be reachable
			if s = ask(); s.Refused == nil || s.Refused.Code != protocol.RemoteUnreachable {
				break
			}
		}
		if s.Status == nil {
			t.Fatalf("%s: %+v", what, s.Refused)
		}
	}
	device.Show("123456")
	var paired protocol.RemotePair
	for range 5 {
		paired = protocol.RemotePair{}
		c.must(protocol.MethodRemotePair, protocol.RemotePairParams{ID: one.ID, Node: tv, Code: "123456"}, &paired)
		if paired.Refused == nil || paired.Refused.Unknown { // a person would not repeat that either
			break
		}
	}
	if paired.Device == nil {
		t.Fatalf("pairing: %+v", paired.Refused)
	}
	reached("without an exit node")

	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &exit}, nil)
	one = c.until("the exit node is selected", one.ID, func(a protocol.Account) bool { return a.ExitNode == exit })
	reached("with an exit node that does not run")
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitch: new(true)}, nil)
	one = restarted(c, one)
	one = c.until("one sees the device again", one.ID, func(a protocol.Account) bool { return up(a) && peerOf(a, tv).ID != "" })
	reached("with the kill switch too")

	// The policy hides the device.
	var self key.NodePublic
	var hidden *tailcfg.Node
	for _, n := range ctl.AllNodes() {
		switch string(n.StableID) {
		case one.Self.ID:
			self = n.Key
		case tv:
			hidden = n
		}
	}
	if self.IsZero() || hidden == nil {
		t.Fatal("the control server does not know the devices")
	}
	if !ctl.AddRawMapResponse(self, &tailcfg.MapResponse{PeersRemoved: []tailcfg.NodeID{hidden.ID}}) {
		t.Fatal("the account is not connected to the control server")
	}
	c.until("the device is hidden", one.ID, func(a protocol.Account) bool { return peerOf(a, tv).ID == "" })
	device.Requests()
	refused := func(what string) {
		t.Helper()
		if s := ask(); s.Refused == nil || s.Refused.Code != protocol.RemoteNoPeer {
			t.Errorf("%s: %+v, %+v", what, s.Status, s.Refused)
		}
		if got := device.Requests(); got != nil {
			t.Errorf("%s: the device was asked %q", what, got)
		}
	}
	refused("hidden")

	// Its address and its name now belong to another device, which is the same
	// machine, so that whatever were sent would really arrive.
	other := hidden.Clone()
	other.ID, other.StableID = hidden.ID+1000, "nREUSED"
	if !ctl.AddRawMapResponse(self, &tailcfg.MapResponse{PeersChanged: []*tailcfg.Node{other}}) {
		t.Fatal("the account is not connected to the control server")
	}
	c.until("another device has the address", one.ID, func(a protocol.Account) bool {
		n := peerOf(a, "nREUSED")
		return len(n.IPs) > 0 && n.IPs[0] == two.Self.IPs[0]
	})
	refused("reused")

	var f protocol.RemoteForget
	c.must(protocol.MethodRemoteForget, protocol.DeviceParams{ID: one.ID, Node: tv}, &f)
	if f.Unconfirmed == nil || f.Unconfirmed.Code != protocol.RemoteNoPeer || f.Unconfirmed.Unknown {
		t.Errorf("forget: %+v", f.Unconfirmed)
	}
	if got := device.Requests(); got != nil {
		t.Errorf("forget: the device was asked %q", got)
	}
	c.until("forgotten here", one.ID, func(a protocol.Account) bool { return a.RemotePaired == 0 })
}

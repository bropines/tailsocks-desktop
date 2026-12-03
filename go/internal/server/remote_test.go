package server

import (
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

// The real tailscaled of one account leads to a device behind another one.
func TestRemoteManagement(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	device := &remotetest.Device{Name: "tv", Class: "owner", Script: map[string][]remotetest.Reply{}}
	site := httptest.NewServer(device)
	defer site.Close()
	l.s.cfg.RemotePort = netip.MustParseAddrPort(site.Listener.Addr().String()).Port() // nothing runs yet

	one, two := c.add("one", controlURL), c.add("two", controlURL)
	var p protocol.RemoteProbe
	c.must(protocol.MethodRemoteProbe, protocol.DeviceParams{ID: one.ID, Node: "nTV"}, &p)
	if p.Refused == nil || p.Refused.Code != protocol.RemoteNotConnected {
		t.Errorf("an account that does not run: %+v", p)
	}
	for _, a := range []protocol.Account{one, two} {
		c.start(a.ID)
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	}
	two = c.until("two is up", two.ID, up)
	one = c.until("one sees two", one.ID, func(a protocol.Account) bool { return up(a) && len(a.Peers) == 1 })
	tv := two.Self.ID
	device.Do(func(d *remotetest.Device) { d.Node = tv })

	probe := func(what string) {
		t.Helper()
		for range 5 { // right after a start the device may not be reachable
			p = protocol.RemoteProbe{}
			if c.must(protocol.MethodRemoteProbe, protocol.DeviceParams{ID: one.ID, Node: tv}, &p); p.Refused == nil {
				break
			}
		}
		if p.Refused != nil || p.Name != "tv" {
			t.Fatalf("%s: %+v, %+v", what, p, p.Refused)
		}
	}
	probe("without a password")
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGenerate}, nil)
	one = restarted(c, one)
	probe("with a password")

	pair := func() {
		t.Helper()
		device.Show("123456")
		var got protocol.RemotePair
		c.must(protocol.MethodRemotePair, protocol.RemotePairParams{ID: one.ID, Node: tv, Code: "123456"}, &got)
		if got.Device == nil || got.Device.Node != tv {
			t.Fatalf("pairing: %+v", got.Refused)
		}
		c.until("paired", one.ID, func(a protocol.Account) bool { return a.RemotePaired == 1 })
	}
	pair()
	var list protocol.RemoteList
	c.must(protocol.MethodRemoteList, protocol.AccountParams{ID: one.ID}, &list)
	if len(list.Devices) != 1 || list.Devices[0].Node != tv {
		t.Errorf("the list: %+v", list)
	}
	// Each account has its own.
	c.must(protocol.MethodRemoteList, protocol.AccountParams{ID: two.ID}, &list)
	if len(list.Devices) != 0 {
		t.Errorf("the other account has %+v", list)
	}
	var f protocol.RemoteForget
	c.must(protocol.MethodRemoteForget, protocol.DeviceParams{ID: one.ID, Node: tv}, &f)
	if f.Unconfirmed != nil {
		t.Errorf("not confirmed: %+v", f.Unconfirmed)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodRemoteList, protocol.AccountParams{ID: "none"})

	pair()
	c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: one.ID}, nil)
	c.until("logged out", one.ID, func(a protocol.Account) bool { return a.RemotePaired == 0 })
	if files, err := filepath.Glob(filepath.Join(root, "accounts", one.ID, "remote", "*")); err != nil || len(files) != 0 {
		t.Errorf("after the logout there are still %q, %v", files, err)
	}
	for _, request := range device.Requests() {
		if len(request) > 3 && request[:3] == "BAD" {
			t.Error(request)
		}
	}
}

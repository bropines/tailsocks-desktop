package server

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// What the real tailscaled does with the options of a node.
func TestNodeOptions(t *testing.T) {
	ctl, controlURL := localControl(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	a := loggedIn(c, "a", controlURL)
	set := func(p protocol.NodeOptionsParams) {
		t.Helper()
		p.ID = a.ID
		c.must(protocol.MethodSetNodeOptions, p, nil)
	}
	get := func() (o protocol.NodeOptions) {
		t.Helper()
		c.must(protocol.MethodNodeOptions, protocol.AccountParams{ID: a.ID}, &o)
		return o
	}
	o := get()
	if !o.Profile || !o.Known || o.ExitNode || len(o.Routes) != 0 || len(o.Tags) != 0 || o.AppConnector || o.Relay != nil || o.Posture || o.SSH {
		t.Fatalf("not everything is off: %+v", o)
	}

	on, off, nets := true, false, "198.51.100.0/24"
	set(protocol.NodeOptionsParams{ExitNode: &on, Routes: &nets})
	if o = get(); !o.ExitNode || !o.ExitNodeWaiting || !slices.Equal(o.Routes, []string{nets}) || !slices.Equal(o.RoutesWaiting, o.Routes) {
		t.Errorf("before the approval: %+v", o)
	}
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == a.Self.ID {
			ctl.SetSubnetRoutes(n.Key, []netip.Prefix{
				netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0"), netip.MustParsePrefix(nets),
			})
		}
	}
	for end := time.Now().Add(20 * time.Second); (o.ExitNodeWaiting || len(o.RoutesWaiting) > 0) && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		o = get()
	}
	if o.ExitNodeWaiting || len(o.RoutesWaiting) > 0 {
		t.Errorf("after the approval: %+v", o)
	}

	// This test server has no rules for SSH. tailscaled would refuse
	// everything else with it, so it must stay off.
	c.wantCode(protocol.CodeState, protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: a.ID, SSH: &on})
	var res protocol.ExtraArgsResult
	c.must(protocol.MethodExtraArgs, protocol.ExtraArgsParams{ID: a.ID, Args: "--no-advertise-exit-node --shields-up --ssh"}, &res)
	if !slices.Equal(res.Applied, []string{"--no-advertise-exit-node", "--shields-up"}) || len(res.Problems) != 1 {
		t.Errorf("the arguments: %+v", res)
	}
	if o = get(); o.SSH || o.ExitNode || !slices.Equal(o.Routes, []string{nets}) {
		t.Errorf("after the arguments: %+v", o)
	}
	if b := c.until("the shields", a.ID, func(b protocol.Account) bool { return b.Prefs.ShieldsUp }); b.PID != a.PID {
		t.Errorf("tailscaled was restarted: %d, was %d", b.PID, a.PID)
	}

	wrong := "0.0.0.0/0"
	c.wantCode(protocol.CodeBadRequest, protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: a.ID, Routes: &wrong, ExitNode: &off})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: a.ID})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodExtraArgs, protocol.ExtraArgsParams{ID: a.ID, Args: " "})
	c.wantCode(protocol.CodeNotFound, protocol.MethodNodeOptions, protocol.AccountParams{ID: "none"})

	// The saved network map.
	c.must(protocol.MethodClearNetmapCache, protocol.AccountParams{ID: a.ID}, nil)
	c.wantCode(protocol.CodeBadRequest, protocol.MethodSetNetmapCache, protocol.NetmapCacheParams{ID: a.ID})
	c.must(protocol.MethodSetNetmapCache, protocol.NetmapCacheParams{ID: a.ID, Off: &on}, nil)
	b := c.newUp(a)
	var cache protocol.NetmapCache
	c.must(protocol.MethodNetmapCache, protocol.AccountParams{ID: a.ID}, &cache)
	if !b.Options.NetmapCacheOff || !cache.Known || cache.Allowed || cache.Problem != "" {
		t.Errorf("turned off: %+v, %+v", b.Options, cache)
	}
	if o = get(); !slices.Equal(o.Routes, []string{nets}) {
		t.Errorf("after a restart: %+v", o)
	}
}

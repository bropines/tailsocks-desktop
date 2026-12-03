package server

import (
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
)

// managedPair makes one account an owner's device that manages the other. It
// has agreed to everything that is offered.
func managedPair(t *testing.T, c *conn, one, peer protocol.Account) {
	t.Helper()
	page := func() (p protocol.ManagedPage) {
		t.Helper()
		c.must(protocol.MethodManagedPage, protocol.ManagedPageParams{ID: one.ID}, &p)
		return p
	}
	offered := page().Offers.Same
	c.must(protocol.MethodManagedSet, protocol.ManagedSetParams{ID: one.ID, On: true, Rights: &offered}, nil)
	c.until("it is open", one.ID, func(a protocol.Account) bool { return a.Managed.State == protocol.ManagedOpen })
	var code protocol.ManagedCode
	c.must(protocol.MethodManagedCode, protocol.ManagedNewCodeParams{ID: one.ID, Rights: &offered}, &code)
	var pair protocol.RemotePair
	for range 5 { // right after a start the device may not be reachable
		pair = protocol.RemotePair{}
		c.must(protocol.MethodRemotePair, protocol.RemotePairParams{ID: peer.ID, Node: one.Self.ID, Code: code.Code}, &pair)
		if pair.Refused == nil || pair.Refused.Code != protocol.RemoteUnreachable {
			break
		}
	}
	if pair.Device == nil || pair.Device.Class != protocol.RemoteOwner {
		t.Fatalf("the pairing: %+v, %+v", pair.Device, pair.Refused)
	}
}

// An exit node that a device chooses is undone in a real tailscaled, to
// exactly what was there before. It is undone by the user, by the next layer,
// and after the daemon has started again too. With the kill switch the device
// cannot turn one off.
func TestManagedChange(t *testing.T) {
	ctl, controlURL := localControl(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	exit := fakeNode(t, ctl, "exit.example.ts.net.", offersExit) // it does not run
	var user tailcfg.UserID
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == one.Self.ID {
			user = n.User
		}
	}
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == peer.Self.ID {
			n.User = user // now both are the user's own
			ctl.UpdateNode(n)
		}
	}
	lc := localClient(t, l, one.ID)
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		who, err := lc.WhoIs(t.Context(), peer.Self.IPs[0])
		if err == nil && who.Node.User == user {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("it is not the same user: %+v, %v", who, err)
		}
	}
	c.until("one sees the exit node", one.ID, func(a protocol.Account) bool { return peerOf(a, exit).ExitNodeOption })
	managedPair(t, c, one, peer)

	type choice struct {
		id   tailcfg.StableNodeID
		ip   netip.Addr
		auto ipn.ExitNodeExpression
	}
	is := func() choice {
		t.Helper()
		p, err := lc.GetPrefs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return choice{p.ExitNodeID, p.ExitNodeIP, p.AutoExitNode}
	}
	ask := func(to string) protocol.RemoteChanged {
		t.Helper()
		var choices protocol.RemoteChoices
		c.must(protocol.MethodRemoteChoices, protocol.DeviceParams{ID: peer.ID, Node: one.Self.ID}, &choices)
		if choices.Refused != nil || !choices.Guarded ||
			!slices.ContainsFunc(choices.ExitNodes, func(n protocol.RemoteChoice) bool { return n.ID == exit && n.Online }) {
			t.Fatalf("what can be chosen: %+v, %+v", choices, choices.Refused)
		}
		was := ""
		if choices.Current != nil {
			was = choices.Current.ID
		}
		var got protocol.RemoteChanged
		c.must(protocol.MethodRemoteChange, protocol.RemoteChangeParams{
			ID: peer.ID, Node: one.Self.ID, What: protocol.RemoteSetExitNode, Value: to, Was: was, Guarded: true,
		}, &got)
		return got
	}
	chosen := choice{id: tailcfg.StableNodeID(exit)}
	change := func() string {
		t.Helper()
		got := ask(exit)
		if got.Refused != nil || got.Guard == nil || is() != chosen {
			t.Fatalf("the change: %+v, %+v, %+v", got.Guard, got.Refused, is())
		}
		return got.Guard.ID
	}
	closed := func(what string) {
		t.Helper()
		c.until(what, one.ID, func(a protocol.Account) bool { return a.Managed.Change == nil })
	}

	waiting := choice{"auto:any", netip.Addr{}, "any"}
	olds := map[string]choice{
		"none": {}, "an ID": {id: "nMissing9CNTRL"}, "an IP": {ip: netip.MustParseAddr("100.64.99.99")}, "auto that waits": waiting,
	}
	set := func(v choice) {
		t.Helper()
		mp := &ipn.MaskedPrefs{
			Prefs:         ipn.Prefs{ExitNodeID: v.id, ExitNodeIP: v.ip, AutoExitNode: v.auto},
			ExitNodeIDSet: true, ExitNodeIPSet: true, AutoExitNodeSet: v.auto != "",
		}
		if _, err := lc.EditPrefs(t.Context(), mp); err != nil || is() != v {
			t.Fatalf("the control: %+v is %+v, %v", v, is(), err)
		}
	}
	for name, old := range olds {
		set(old)
		id := change()
		if err := c.call(protocol.MethodManagedUndo, protocol.ManagedChangeParams{ID: one.ID, Change: id}, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := is(); got != old {
			t.Errorf("%s: undone to %+v, not to %+v", name, got, old)
		}
		closed(name)
	}

	// The daemon starts again, and then the layer without it. Neither the
	// next layer nor the undo starts it: only the user does.
	set(waiting)
	change()
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	a := c.until("the change waits", one.ID, func(a protocol.Account) bool { return a.Managed.Change != nil })
	if a.Process != protocol.ProcessStopped || a.Managed.Change.Left != 0 || a.Managed.Change.Old != "auto:any" {
		t.Errorf("a stopped account: %s, %+v", a.Process, a.Managed.Change)
	}
	if err := c.call(protocol.MethodManagedUndo, protocol.ManagedChangeParams{ID: one.ID, Change: a.Managed.Change.ID}, nil); err == nil {
		t.Error("it was undone without the account")
	}
	if a = c.until("still stopped", one.ID, func(a protocol.Account) bool { return a.Managed.Change != nil && a.Managed.Change.Waits }); a.Process != protocol.ProcessStopped {
		t.Errorf("the undo has started it: %s", a.Process)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil) // it is still logged in
	closed("after the user's start")
	lc = localClient(t, l, one.ID)
	if got := is(); got != waiting {
		t.Errorf("after a restart of both: %+v", got)
	}
	c.until("peer is up", peer.ID, up)
	c.until("one is up", one.ID, func(a protocol.Account) bool { return up(a) && a.Managed.State == protocol.ManagedOpen })

	// Only the layer.
	set(olds["an IP"])
	change()
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	closed("after a restart of the layer")
	lc = localClient(t, l, one.ID)
	if got := is(); got != olds["an IP"] {
		t.Errorf("after a restart of the layer: %+v", got)
	}
	c.until("peer is up again", peer.ID, up)
	one = c.until("one is up again", one.ID, func(a protocol.Account) bool { return up(a) && a.Managed.State == protocol.ManagedOpen })

	// Settings. The networks need full control, and are not all that is
	// offered.
	setting := func(key, was, to string, guarded bool) (got protocol.RemoteChanged) {
		t.Helper()
		c.must(protocol.MethodRemoteChange, protocol.RemoteChangeParams{
			ID: peer.ID, Node: one.Self.ID, What: protocol.RemoteSetSetting, Key: key, Value: to, Was: was, Guarded: guarded,
		}, &got)
		return got
	}
	prefs := func() *ipn.Prefs {
		t.Helper()
		p, err := lc.GetPrefs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	undo := func(got protocol.RemoteChanged) {
		t.Helper()
		if got.Refused != nil || got.Guard == nil {
			t.Fatalf("the setting: %+v, %+v", got.Guard, got.Refused)
		}
		c.must(protocol.MethodManagedUndo, protocol.ManagedChangeParams{ID: one.ID, Change: got.Guard.ID}, nil)
		closed("the setting")
	}
	// None of them restarts the account, opens it to the local network, or
	// shares a folder.
	account := func() protocol.Account {
		t.Helper()
		return c.until("the account", one.ID, func(a protocol.Account) bool { return a.Managed.Change == nil })
	}
	start := account()
	before := prefs()
	got := setting("accept_dns", strconv.FormatBool(before.CorpDNS), strconv.FormatBool(!before.CorpDNS), true)
	if now := prefs(); now.CorpDNS == before.CorpDNS {
		t.Errorf("the DNS of the tailnet was not changed: %+v", got.Refused)
	}
	undo(got)
	const nets = "10.9.0.0/16,192.168.7.0/24"
	if got := setting("advertise_routes", "", nets, false); got.Refused == nil || got.Refused.Code != protocol.RemoteNeedsFull {
		t.Errorf("networks without full control: %+v", got.Refused)
	}
	set(choice{}) // tailscaled cannot use and offer one at the same time
	on, off := true, false
	c.must(protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: one.ID, ExitNode: &on}, nil)
	var page protocol.ManagedPage
	c.must(protocol.MethodManagedPage, protocol.ManagedPageParams{ID: one.ID}, &page)
	c.must(protocol.MethodManagedAccess, protocol.ManagedAccessParams{ID: one.ID, Full: &on, Rights: &page.Offers.Full}, nil)
	offered := prefs().AdvertiseRoutes
	got = setting("advertise_routes", "", nets, false)
	if now := prefs().AdvertiseRoutes; len(offered) != 2 || len(now) != 4 {
		t.Errorf("the networks: %v, %v, %+v", offered, now, got.Refused)
	}
	undo(got)
	if now := prefs(); now.CorpDNS != before.CorpDNS || !slices.Equal(now.AdvertiseRoutes, offered) {
		t.Errorf("after both were undone: %v, %v", now.CorpDNS, now.AdvertiseRoutes)
	}
	if end := account(); end.PID != start.PID || end.PID == 0 || end.Options != start.Options ||
		!reflect.DeepEqual(end.LAN, start.LAN) || !reflect.DeepEqual(end.Sharing, start.Sharing) || len(prefs().DriveShares) != 0 {
		t.Errorf("the changes of a device did more: %+v, %+v", start, end)
	}
	c.must(protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: one.ID, ExitNode: &off}, nil)

	// An address is not read while this computer is an app connector, but it
	// is still offered. So nothing says that it was undone.
	address := netip.MustParsePrefix("10.9.9.9/32")
	got = setting("advertise_routes", "", address.String(), false)
	if got.Guard == nil || !slices.Contains(prefs().AdvertiseRoutes, address) {
		t.Fatalf("the address: %+v, %v", got.Refused, prefs().AdvertiseRoutes)
	}
	c.must(protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: one.ID, AppConnector: &on}, nil)
	undoAddress := protocol.ManagedChangeParams{ID: one.ID, Change: got.Guard.ID}
	if err := c.call(protocol.MethodManagedUndo, undoAddress, nil); err == nil || !slices.Contains(prefs().AdvertiseRoutes, address) {
		t.Errorf("with the app connector: %v, %v", err, prefs().AdvertiseRoutes)
	}
	c.until("its reason", one.ID, func(a protocol.Account) bool { return a.Managed.Change != nil && a.Managed.Change.Problem != "" })
	c.must(protocol.MethodSetNodeOptions, protocol.NodeOptionsParams{ID: one.ID, AppConnector: &off}, nil) // and the address with it
	if err := c.call(protocol.MethodManagedUndo, undoAddress, nil); err != nil || len(prefs().AdvertiseRoutes) > 0 {
		t.Errorf("without it: %v, %v", err, prefs().AdvertiseRoutes)
	}
	closed("the address")

	// The user chooses the same one, so it stays. Then the kill switch.
	set(choice{})
	id := change()
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &exit}, nil)
	closed("the user's choice")
	if err := c.call(protocol.MethodManagedUndo, protocol.ManagedChangeParams{ID: one.ID, Change: id}, nil); err == nil || is() != chosen {
		t.Errorf("the user's choice was undone: %v, %+v", err, is())
	}
	for _, on := range []bool{true, false} {
		c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitch: &on}, nil)
		one = restarted(c, one)
		c.until("open with the kill switch", one.ID, func(a protocol.Account) bool { return up(a) && a.Managed.State == protocol.ManagedOpen })
		c.until("it sees the exit node", one.ID, func(a protocol.Account) bool { return peerOf(a, exit).ExitNodeOption })
		got := ask("")
		if on && (got.Refused == nil || got.Refused.Code != protocol.RemoteForbidden || is() != chosen) {
			t.Errorf("turned off with the kill switch: %+v, %+v", got.Refused, is())
		}
		if !on && (got.Refused != nil || got.Guard == nil || is() != choice{}) {
			t.Errorf("the control: %+v, %+v", got.Refused, is())
		}
		if !on {
			break
		}
		// The local network was open beside this exit node. Another client
		// chooses another one, and that stays closed until it is the same
		// again.
		lan := func(to bool) {
			t.Helper()
			mp := &ipn.MaskedPrefs{Prefs: ipn.Prefs{ExitNodeAllowLANAccess: to}, ExitNodeAllowLANAccessSet: true}
			if _, err := lc.EditPrefs(t.Context(), mp); err != nil {
				t.Fatal(err)
			}
		}
		undo := func(id string) error {
			return c.call(protocol.MethodManagedUndo, protocol.ManagedChangeParams{ID: one.ID, Change: id}, nil)
		}
		lan(true)
		off := setting("exit_node_lan_access", "true", "false", true)
		if off.Refused != nil || off.Guard == nil || prefs().ExitNodeAllowLANAccess {
			t.Fatalf("the local network: %+v, %+v", off.Refused, off.Guard)
		}
		set(olds["an ID"])
		if err := undo(off.Guard.ID); err == nil || prefs().ExitNodeAllowLANAccess || is() != olds["an ID"] {
			t.Errorf("it was opened beside another exit node: %v, %+v", err, is())
		}
		c.until("its reason", one.ID, func(a protocol.Account) bool { return a.Managed.Change != nil && a.Managed.Change.Problem != "" })
		set(chosen)
		if err := undo(off.Guard.ID); err != nil || !prefs().ExitNodeAllowLANAccess {
			t.Errorf("the control: %v", err)
		}
		closed("the local network")
		lan(false)
		// None was chosen with the kill switch too. What was turned off for it
		// is kept by tailscaled, and only until the next change.
		set(choice{})
		id := change()
		if err := undo(id); err != nil || is() != (choice{}) {
			t.Errorf("back to none: %v, %+v", err, is())
		}
		if prior := prefs().InternalExitNodePrior; prior != chosen.id {
			t.Errorf("tailscaled has turned off %q, not %q", prior, chosen.id)
		}
		closed("back to none")
		set(choice{})
		if prior := prefs().InternalExitNodePrior; prior != "" {
			t.Errorf("after another change: %q", prior)
		}
		set(chosen)
	}
}

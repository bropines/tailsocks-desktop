package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/lanaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

// One change with all three parts of the choice, and "no automatic choice" is
// never sent, see selectExitNode.
func TestManagedEdit(t *testing.T) {
	ip := netip.MustParseAddr("100.64.0.9")
	for _, tt := range []struct {
		v    managed.Value
		want ipn.Prefs
		auto bool
	}{
		{managed.Value{}, ipn.Prefs{}, false},
		{managed.Value{Node: "nA"}, ipn.Prefs{ExitNodeID: "nA"}, false},
		{managed.Value{IP: ip.String()}, ipn.Prefs{ExitNodeIP: ip}, false},
		{managed.Value{Node: "nA", Auto: "any"}, ipn.Prefs{ExitNodeID: "nA", AutoExitNode: "any"}, true},
		{managed.Value{Node: "auto:any", Auto: "any"}, ipn.Prefs{ExitNodeID: "auto:any", AutoExitNode: "any"}, true},
		{managed.Value{Auto: "any"}, ipn.Prefs{ExitNodeID: "auto:any", AutoExitNode: "any"}, true},
	} {
		var mp ipn.MaskedPrefs
		if err := managedEdit(&mp, new(ipn.Prefs), managed.KeyExitNode, tt.v); err != nil {
			t.Fatal(err)
		}
		if !mp.Prefs.Equals(&tt.want) || !mp.ExitNodeIDSet || !mp.ExitNodeIPSet || mp.AutoExitNodeSet != tt.auto {
			t.Errorf("%+v: %s", tt.v, mp.Pretty())
		}
		if got, err := managedValue(&tt.want, managed.KeyExitNode); err != nil || got != tt.v && tt.v.Node+tt.v.IP != "" {
			t.Errorf("read again: %+v, %v", got, err)
		}
	}
	var mp ipn.MaskedPrefs
	for _, key := range []string{"kill_switch", "shields_up", "full_control", ""} {
		if err := managedEdit(&mp, new(ipn.Prefs), key, managed.Value{Text: "false"}); err == nil || !mp.IsEmpty() {
			t.Errorf("another setting, %q: %v, %s", key, err, mp.Pretty())
		}
		if v, err := managedValue(new(ipn.Prefs), key); err == nil {
			t.Errorf("%q can be read: %+v", key, v)
		}
	}
	if err := managedEdit(&mp, new(ipn.Prefs), managed.KeyExitNode, managed.Value{IP: "nonsense"}); err == nil {
		t.Error("a wrong IP")
	}
}

// Each setting changes only itself, and is read back as what was written.
func TestManagedEditSettings(t *testing.T) {
	prefixes := func(list ...string) (out []netip.Prefix) {
		for _, text := range list {
			out = append(out, netip.MustParsePrefix(text))
		}
		return out
	}
	for _, tt := range []struct {
		key, text string
		now, want ipn.Prefs // want is what the edit sets
	}{
		{managed.KeyDNS, "false", ipn.Prefs{CorpDNS: true}, ipn.Prefs{}},
		{managed.KeyDNS, "true", ipn.Prefs{}, ipn.Prefs{CorpDNS: true}},
		{managed.KeyRoutes, "true", ipn.Prefs{}, ipn.Prefs{RouteAll: true}},
		{managed.KeyRoutes, "false", ipn.Prefs{RouteAll: true}, ipn.Prefs{}},
		{managed.KeyLAN, "true", ipn.Prefs{}, ipn.Prefs{ExitNodeAllowLANAccess: true}},
		{managed.KeyLAN, "false", ipn.Prefs{ExitNodeAllowLANAccess: true}, ipn.Prefs{}},
		{
			managed.KeyOfferExit, "true", ipn.Prefs{AdvertiseRoutes: prefixes("10.0.0.0/8")},
			ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "10.0.0.0/8", "::/0")},
		},
		{
			managed.KeyOfferExit, "false", ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "::/0", "10.0.0.0/8")},
			ipn.Prefs{AdvertiseRoutes: prefixes("10.0.0.0/8")},
		},
		{
			managed.KeyOfferNets, "10.1.0.0/16,192.168.5.0/24", ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "::/0", "10.0.0.0/8")},
			ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "10.1.0.0/16", "192.168.5.0/24", "::/0")},
		},
		{
			managed.KeyOfferNets, "", ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "::/0", "10.0.0.0/8")},
			ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0", "::/0")},
		},
	} {
		var mp ipn.MaskedPrefs
		if err := managedEdit(&mp, &tt.now, tt.key, managed.Value{Text: tt.text}); err != nil {
			t.Errorf("%s=%s: %v", tt.key, tt.text, err)
			continue
		}
		after := tt.now
		after.ApplyEdits(&mp)
		if !mp.Prefs.Equals(&tt.want) || !after.Equals(&tt.want) {
			t.Errorf("%s=%s: %s", tt.key, tt.text, mp.Pretty())
		}
		if got, err := managedValue(&after, tt.key); err != nil || got != (managed.Value{Text: tt.text}) {
			t.Errorf("%s=%s is read back as %+v, %v", tt.key, tt.text, got, err)
		}
	}
	connector := ipn.Prefs{AppConnector: ipn.AppConnectorPrefs{Advertise: true}}
	half := ipn.Prefs{AdvertiseRoutes: prefixes("0.0.0.0/0")}
	for _, tt := range []struct {
		name, text string
		now        ipn.Prefs
		ok         bool
	}{
		{"half of the internet", "10.0.0.0/8", half, false},
		{"all of it", "0.0.0.0/0", ipn.Prefs{}, false},
		{"one address of an app connector", "10.0.0.5/32", connector, false},
		{"a network of an app connector", "10.0.0.0/8", connector, true},
		{"one address", "10.0.0.5/32", ipn.Prefs{}, true},
	} {
		var mp ipn.MaskedPrefs
		if err := managedEdit(&mp, &tt.now, managed.KeyOfferNets, managed.Value{Text: tt.text}); (err == nil) != tt.ok || mp.IsEmpty() == tt.ok {
			t.Errorf("%s: %v, %s", tt.name, err, mp.Pretty())
		}
	}
	for _, key := range managedKeys {
		var mp ipn.MaskedPrefs
		if err := managedEdit(&mp, new(ipn.Prefs), key, managed.Value{Text: "nonsense"}); err == nil || !mp.IsEmpty() {
			t.Errorf("%s=nonsense: %v", key, err)
		}
	}
}

func TestManagedOffers(t *testing.T) {
	var st ipnstate.Status
	p := &ipn.Prefs{AdvertiseRoutes: []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0"), netip.MustParsePrefix("10.0.0.0/8"),
	}}
	if o := managedOffers(p, &st); !o.ExitNode.On || o.ExitNode.Approved || len(o.Routes) != 1 || o.Routes[0].Approved {
		t.Errorf("nothing is known to be approved: %+v", o)
	}
	allowed := views.SliceOf(p.AdvertiseRoutes[1:])
	st.Self = &ipnstate.PeerStatus{AllowedIPs: &allowed}
	if o := managedOffers(p, &st); !o.ExitNode.Approved || o.Routes[0] != (managed.OfferedRoute{CIDR: "10.0.0.0/8", Approved: true}) {
		t.Errorf("approved: %+v", o)
	}
	if o := managedOffers(new(ipn.Prefs), &st); o.ExitNode.On || len(o.Routes) > 0 {
		t.Errorf("nothing: %+v", o)
	}
}

// Every setting that devices can change is the user's once the user changes
// it, also to the same value. Nothing else is.
func TestManagedTakenKeys(t *testing.T) {
	f := newFakeAPI(t)
	yes, nets := true, "10.0.0.0/8"
	for name, tt := range map[string]struct {
		do   func()
		keys []string
	}{
		"DNS":               {func() { f.i.managedTaken(&ipn.MaskedPrefs{CorpDNSSet: true}) }, []string{managed.KeyDNS}},
		"routes":            {func() { f.i.managedTaken(&ipn.MaskedPrefs{RouteAllSet: true}) }, []string{managed.KeyRoutes}},
		"LAN":               {func() { f.i.managedTaken(&ipn.MaskedPrefs{ExitNodeAllowLANAccessSet: true}) }, []string{managed.KeyLAN}},
		"the exit node":     {func() { f.i.managedTaken(&ipn.MaskedPrefs{AutoExitNodeSet: true}) }, []string{managed.KeyExitNode}},
		"offering itself":   {func() { f.i.managedNodeTaken(protocol.NodeOptionsParams{ExitNode: &yes}) }, []string{managed.KeyOfferExit}},
		"offering networks": {func() { f.i.managedNodeTaken(protocol.NodeOptionsParams{Routes: &nets}) }, []string{managed.KeyOfferNets}},
		"the same networks": {func() {
			if err := f.i.SetNodeOptions(t.Context(), protocol.NodeOptionsParams{ID: f.i.acc.ID, Routes: new("")}); err != nil {
				t.Error(err)
			}
		}, []string{managed.KeyOfferNets}},
		"something else": {func() {
			f.i.managedTaken(&ipn.MaskedPrefs{HostnameSet: true, ShieldsUpSet: true, AdvertiseRoutesSet: true, WantRunningSet: true})
			f.i.managedNodeTaken(protocol.NodeOptionsParams{SSH: &yes})
		}, nil},
	} {
		for _, key := range append([]string{managed.KeyExitNode}, managedKeys...) {
			f.openChange(t, key)
			tt.do()
			want := slices.Contains(tt.keys, key)
			if got := f.i.View().Managed.Change == nil; got != want {
				t.Errorf("%s, a change of %s: taken %v", name, key, got)
			}
		}
	}
}

// Whatever devices change, and whatever of it is undone: nothing starts or
// restarts the account, so nothing can get a lanGrant, see lan.go. Nothing
// else is asked of tailscaled, above all nothing about shared folders, and no
// other setting is in an edit. All of the account's own settings stay too.
func TestManagedOpensNothingElse(t *testing.T) {
	f := newFakeAPI(t)
	edits, asked, allowed := 0, []string{}, []string{
		"ExitNodeIDSet", "ExitNodeIPSet", "AutoExitNodeSet", "CorpDNSSet", "RouteAllSet", "ExitNodeAllowLANAccessSet", "AdvertiseRoutesSet",
	}
	var prefs ipn.Prefs
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := r.Method + " " + r.URL.RequestURI()
		asked = append(asked, call)
		switch call {
		case "PATCH /localapi/v0/prefs":
			body, err := io.ReadAll(r.Body)
			var mp ipn.MaskedPrefs
			var names map[string]any
			if err = errors.Join(err, json.Unmarshal(body, &mp), json.Unmarshal(body, &names)); err != nil {
				t.Error(err)
			}
			for name, value := range names {
				if strings.HasSuffix(name, "Set") && value == true && !slices.Contains(allowed, name) {
					t.Errorf("a device changes %s", name)
				}
			}
			if mp.DriveSharesSet || mp.WantRunningSet {
				t.Errorf("a device changes %s", mp.Pretty())
			}
			edits++
			prefs.ApplyEdits(&mp)
		case "GET /localapi/v0/prefs":
		case "POST /localapi/v0/debug?action=break-derp-conns", "POST /localapi/v0/debug?action=restun":
			return
		case "POST /localapi/v0/set-use-exit-node-enabled?enabled=false":
			prefs.InternalExitNodePrior, prefs.ExitNodeID, prefs.AutoExitNode = prefs.ExitNodeID, "", ""
		default:
			t.Errorf("a device makes the layer ask for %q", call)
		}
		json.NewEncoder(w).Encode(prefs)
	}))
	defer srv.Close()
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	// Its proxies are open to the local network until the next start.
	open := lanaddr.Address{Interface: "en0", Addr: netip.MustParseAddr("192.168.1.5")}
	f.i.acc.Options = account.Options{LAN: "en0 192.168.1.5", ProxyAuth: "x"}
	f.i.lan = lan{lanTold: lanTold{addrs: []lanaddr.Address{open}}}
	before, options := f.i.lan, f.i.acc
	h := managedHost{f.i}
	for _, tt := range []struct {
		key string
		all []managed.Value
	}{
		{managed.KeyExitNode, []managed.Value{{Node: "nA"}, {}, {IP: "100.64.0.9"}, {Node: "auto:any", Auto: "any"}}},
		{managed.KeyDNS, []managed.Value{{Text: "true"}, {Text: "false"}}},
		{managed.KeyRoutes, []managed.Value{{Text: "true"}, {Text: "false"}}},
		{managed.KeyLAN, []managed.Value{{Text: "true"}, {Text: "false"}}},
		{managed.KeyOfferExit, []managed.Value{{Text: "true"}, {Text: "false"}}},
		{managed.KeyOfferNets, []managed.Value{{Text: "10.0.0.0/8"}, {Text: ""}}},
	} {
		for _, v := range tt.all {
			had := edits
			unlock, err := h.Lock(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got, err := h.Write(t.Context(), tt.key, v, nil); err != nil || got.Value != v || edits != had+1 {
				t.Errorf("%s: %+v is %+v, %v, after %d edits", tt.key, v, got, err, edits-had)
			}
			unlock()
			if f.i.done != nil {
				t.Fatalf("%s: %+v has started the account, so it could get a grant", tt.key, v)
			}
		}
	}
	if err := h.ReconnectRelays(t.Context()); err != nil || len(asked) < 2*edits {
		t.Errorf("the relays: %v, %q", err, asked)
	}
	// An undo to none, which says what it has turned off.
	prefs.ExitNodeID = "nX"
	if got, err := h.ClearExitNode(t.Context(), nil); err != nil || got.Value != (managed.Value{}) || got.Exit != got.Value || got.Last != (managed.Value{Node: "nX"}) {
		t.Errorf("turned off: %+v, %v", got, err)
	}
	// Neither a start nor a stop, which is how a grant would be used.
	if f.i.done != nil || f.i.cancel != nil || f.i.View().Process != protocol.ProcessRunning {
		t.Errorf("the account was started or stopped: %s", f.i.View().Process)
	}
	if !reflect.DeepEqual(f.i.lan, before) || !reflect.DeepEqual(f.i.acc, options) {
		t.Errorf("the account has changed: %+v, %+v", f.i.lan, f.i.acc)
	}
	for _, key := range []string{"taildrive_enabled", "taildrive_proxy_enabled", "open_socks", "lan", "lan_return", "restart", "reconnect"} {
		if _, err := h.Write(t.Context(), key, managed.Value{Text: "true"}, nil); err == nil {
			t.Errorf("%s can be changed", key)
		}
	}
}

// Everything that says what a value means is read together with it, whichever
// setting it is.
func TestManagedState(t *testing.T) {
	var p ipn.Prefs
	var o account.Options
	want := managed.Around{Protection: managedProtection(o)}
	for _, step := range []func(){
		func() {},
		func() { p.ExitNodeID, want.Exit.Node = "nA", "nA" },
		func() { p.AutoExitNode, want.Exit.Auto = "any", "any" },
		func() { p.ExitNodeIP, want.Exit.IP = netip.MustParseAddr("100.64.0.9"), "100.64.0.9" },
		func() { p.ExitNodeAllowLANAccess, want.LAN = true, true },
		func() { p.RouteAll, want.Routes = true, true },
		func() { p.CorpDNS, want.DNS = true, true },
		func() { p.ShieldsUp, want.Shields = true, true },
		func() {
			p.AdvertiseRoutes = []netip.Prefix{
				netip.MustParsePrefix("10.9.9.9/32"), netip.MustParsePrefix("::/0"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("0.0.0.0/0"),
			}
			want.Nets = "10.0.0.0/8,10.9.9.9/32"
		},
		func() { p.AppConnector.Advertise, want.Connector = true, true }, // Nets still has the address
	} {
		step()
		for _, key := range append([]string{managed.KeyExitNode}, managedKeys...) {
			value, err := managedValue(&p, key)
			got, stateErr := managedState(&p, o, key)
			if err != nil || stateErr != nil || got.Value != value || got.Around != want || got.Last != (managed.Value{}) {
				t.Errorf("%s: %+v, not %+v, %+v; %v, %v", key, got, value, want, err, stateErr)
			}
		}
	}
	if got, err := managedState(&p, o, managed.KeyOfferNets); err != nil || got.Text != "10.0.0.0/8" {
		t.Errorf("the value with the connector: %q, %v", got.Text, err)
	}
	for prior, want := range map[tailcfg.StableNodeID]managed.Value{
		"nB": {Node: "nB"}, "auto:any": {Node: "auto:any", Auto: "any"},
	} {
		p.InternalExitNodePrior = prior
		if got, err := managedState(&p, o, managed.KeyDNS); err != nil || got.Last != want {
			t.Errorf("turned off: %+v, not %+v, %v", got.Last, want, err)
		}
	}
	if _, err := managedState(&p, o, "kill_switch"); err == nil {
		t.Error("another setting")
	}
}

// Settings from a file can change what the kill switch does too. That never
// keeps a device's change for good, but says that it is not as before. See
// TestUndoTable for what that means.
func TestRestoreKeepsTheRecord(t *testing.T) {
	for name, change := range map[string]func(s *backup.Settings){
		"the kill switch":    func(s *backup.Settings) { s.KillSwitch = !s.KillSwitch },
		"its DNS":            func(s *backup.Settings) { s.KillSwitchDNS = true },
		"its CGNAT":          func(s *backup.Settings) { s.KillSwitchCGNAT = true },
		"its search domains": func(s *backup.Settings) { s.KillSwitchSearch = true },
		"its networks":       func(s *backup.Settings) { s.KillSwitchAllow = "10.0.0.0/8" },
		"":                   func(s *backup.Settings) { s.Strict = !s.Strict },
	} {
		protection := func(i *Instance) string {
			t.Helper()
			s, err := managedState(new(ipn.Prefs), i.options(), managed.KeyLAN)
			if err != nil {
				t.Fatal(err)
			}
			return s.Protection
		}
		_, i, store, after := restoreCase(t)
		after = backup.StateOf(i.acc)
		after.ProxyAuth, after.ControlProxyPassword = login("old"), "old"
		change(&after.Settings)
		f := &fakeAPI{i: i}
		f.openChange(t, managed.KeyLAN)
		before := protection(i)
		if warning, err := restoreInto(i, store, after); err != nil || warning != nil {
			t.Errorf("%s: %v, %v", name, warning, err)
		}
		file := filepath.Join(i.cfg.Dir(i.acc.ID), "managed-change.json")
		if _, err := os.Stat(file); err != nil || i.View().Managed.Change == nil {
			t.Errorf("%q: the change is not open any more: %v", name, err)
		}
		if changed := protection(i) != before; changed != (name != "") {
			t.Errorf("%q: the protection has changed: %v", name, changed)
		}
	}
}

// What is not saved takes nothing.
func TestOptionsNotSavedTakeNothing(t *testing.T) {
	for _, saved := range []error{errors.New("the disk is full"), nil} {
		f := newFakeAPI(t)
		f.openChange(t, managed.KeyLAN)
		err := f.i.SetOptions(func(o *account.Options) { o.KillSwitch = true }, func(account.Options) error {
			if f.i.View().Managed.Change == nil {
				t.Error("it is taken before it is saved")
			}
			return saved
		})
		if !errors.Is(err, saved) || (f.i.View().Managed.Change == nil) != (saved == nil) {
			t.Errorf("saved %v: %v, %+v", saved == nil, err, f.i.View().Managed.Change)
		}
	}
}

// An undo that has waited goes on as soon as the account is connected, also
// without any pairing, and not before.
func TestManagedReady(t *testing.T) {
	f := newFakeAPI(t)
	var mu sync.Mutex // for the rest
	st := ipnstate.Status{BackendState: "Starting", HaveNodeKey: true, Self: &ipnstate.PeerStatus{ID: "nSELF"}}
	prefs, asked := ipn.Prefs{ControlURL: "https://one.example"}, 0
	mux := http.NewServeMux()
	answer := func(pattern string, do func(r *http.Request) any) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			json.NewEncoder(w).Encode(do(r))
		})
	}
	answer("GET /localapi/v0/profiles/current", func(*http.Request) any { return ipn.LoginProfile{ID: "p1"} })
	answer("GET /localapi/v0/profiles/", func(*http.Request) any { return []ipn.LoginProfile{{ID: "p1"}} })
	answer("GET /localapi/v0/status", func(*http.Request) any { asked++; return st })
	answer("GET /localapi/v0/prefs", func(*http.Request) any { return prefs })
	answer("PATCH /localapi/v0/prefs", func(r *http.Request) any {
		var mp ipn.MaskedPrefs
		if err := json.NewDecoder(r.Body).Decode(&mp); err != nil {
			t.Error(err)
		}
		prefs.ApplyEdits(&mp)
		return prefs
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	now := func() (int, ipnstate.Status) {
		mu.Lock()
		defer mu.Unlock()
		return asked, st
	}
	f.openRecord(t, `{"version":1,"id":"g1","key":"accept_routes","right":"x","old":{"text":"true"},"new":{"text":"false"},`+
		`"made":true,"identity":{"account":"0123456789ab","node":"nSELF","control":"https://one.example"},`+
		`"profile":"p1","killSwitch":1,"nodeId":"nPHONE","class":"owner","tokenSha256":"x"}`)
	if err := f.i.ManagedUndo(t.Context(), "g1"); err == nil || !strings.Contains(err.Error(), "Starting") {
		t.Errorf("not connected: %v", err)
	}
	if c := f.i.View().Managed.Change; c == nil || !c.Waits || c.Problem != "" {
		t.Errorf("not connected: %+v", c)
	}
	before, starting := now()
	f.i.managedReady(&starting)
	time.Sleep(50 * time.Millisecond)
	if after, _ := now(); after != before {
		t.Errorf("it was tried again without a connection: %d times", after-before)
	}
	mu.Lock()
	st.BackendState = "Running"
	mu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	refresh, done := make(chan struct{}, 1), make(chan struct{})
	refresh <- struct{}{}
	go func() { f.i.refreshLoop(ctx, refresh); close(done) }()
	defer func() { cancel(); <-done }()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		// The kill switch is not known, and this would open something, so it
		// is now a problem for the user. It does not wait any more.
		if c := f.i.View().Managed.Change; c != nil && !c.Waits && strings.Contains(c.Problem, "kill switch") {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("it still waits: %+v", f.i.View().Managed.Change)
		}
	}
}

// openChange is one that an earlier layer has left.
func (f *fakeAPI) openChange(t *testing.T, key string) {
	t.Helper()
	f.openRecord(t, `{"version":1,"id":"g1","key":"`+key+`","right":"x","old":{"text":"a"},"new":{"text":"b"},`+
		`"profile":"p1","killSwitch":1,"nodeId":"nPHONE","class":"owner","tokenSha256":"x"}`)
}

func (f *fakeAPI) openRecord(t *testing.T, record string) {
	t.Helper()
	dir := f.i.cfg.Dir(f.i.acc.ID)
	if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "managed-change.json"), []byte(record), 0o600)); err != nil {
		t.Fatal(err)
	}
	f.i.managing.m.Close()
	f.i.managing = managing{}
	f.i.openManaged()
	t.Cleanup(f.i.managing.m.Close)
	if f.i.View().Managed.Change == nil {
		t.Fatal("the control: there is no change")
	}
}

// Off is only if the daemon that runs and the record for the next one say so.
func TestManagedSwitch(t *testing.T) {
	f := managedRig(t)
	if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	me := proc.ID{PID: 7, Started: "then"}
	on := account.Options{KillSwitch: true}
	for _, tt := range []struct {
		name     string
		runs     proc.ID
		file     any
		recorded account.Options
		want     managed.Switch
	}{
		{"off", me, process{ID: me}, account.Options{}, managed.SwitchOff},
		{"the daemon has it", me, process{ID: me, Options: on}, account.Options{}, managed.SwitchOn},
		{"the next one has it", me, process{ID: me}, on, managed.SwitchOn},
		{"both", me, process{ID: me, Options: on}, on, managed.SwitchOn},
		{"no daemon", proc.ID{}, process{ID: me}, account.Options{}, managed.SwitchUnknown},
		{"the record of another one", me, process{ID: proc.ID{PID: 8, Started: "then"}}, account.Options{}, managed.SwitchUnknown},
		{"its number was used again", me, process{ID: proc.ID{PID: 7, Started: "now"}}, account.Options{}, managed.SwitchUnknown},
		{"damaged", me, "x", account.Options{}, managed.SwitchUnknown},
	} {
		b, err := json.Marshal(tt.file)
		if err == nil {
			err = os.WriteFile(f.i.pidFile(), b, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
		f.i.id, f.i.acc.Options = tt.runs, tt.recorded
		if got := (managedHost{f.i}).Switch(); got != tt.want {
			t.Errorf("%s: %v, not %v", tt.name, got, tt.want)
		}
	}
	f.i.acc.Options = account.Options{}
	if err := os.Remove(f.i.pidFile()); err != nil {
		t.Fatal(err)
	}
	if got := (managedHost{f.i}).Switch(); got != managed.SwitchUnknown {
		t.Errorf("without a record: %v", got)
	}
}

// Nothing is done while another operation runs, for an account that does not
// run, or when the layer ends.
func TestManagedLock(t *testing.T) {
	f := managedRig(t)
	h := managedHost{f.i}
	f.i.op.Lock()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if _, err := h.Lock(ctx); !errors.Is(err, ErrState) || errors.Is(err, managed.ErrStopped) {
		t.Errorf("while another operation runs: %v", err)
	}
	f.i.op.Unlock()
	unlock, err := h.Lock(t.Context())
	if err != nil || f.i.op.TryLock() {
		t.Fatalf("it does not have the lock: %v", err)
	}
	unlock()
	for name, change := range map[string]func(){
		"stopped": func() { f.i.view.Process = protocol.ProcessStopped },
		"left":    func() { f.i.view.Process, f.i.left = protocol.ProcessRunning, true },
	} {
		change()
		if _, err := h.Lock(t.Context()); !errors.Is(err, managed.ErrStopped) {
			t.Errorf("%s: %v", name, err)
		}
		if !f.i.op.TryLock() {
			t.Fatalf("%s: the lock stays", name)
		}
		f.i.op.Unlock()
	}
}

// Every operation of the user that changes the exit node or the kill switch
// ends the undo: for the exit node before anything is changed, and for the
// kill switch once it is saved. The others do not.
func TestManagedTaken(t *testing.T) {
	const record = `{"version":1,"id":"g1","key":"exit_node","right":"exit_node.set","old":{"node":"nA"},"new":{"node":"nB"},` +
		`"profile":"p1","killSwitch":1,"nodeId":"nPHONE","class":"owner","tokenSha256":"x"}`
	exit, yes := "nB", true
	options := func(change func(o *account.Options)) func(f *fakeAPI) error {
		return func(f *fakeAPI) error {
			return f.i.SetOptions(change, func(account.Options) error { f.before(); return nil })
		}
	}
	for name, tt := range map[string]struct {
		do    func(f *fakeAPI) error
		taken bool
	}{
		"choosing it":        {func(f *fakeAPI) error { return f.i.Set(t.Context(), protocol.SetParams{ExitNode: &exit}) }, true},
		"none":               {func(f *fakeAPI) error { return f.i.Set(t.Context(), protocol.SetParams{ExitNode: new("")}) }, true},
		"using it":           {func(f *fakeAPI) error { return f.i.UseExitNode(t.Context(), exit) }, true},
		"the kill switch":    {options(func(o *account.Options) { o.KillSwitch = true }), true},
		"its DNS":            {options(func(o *account.Options) { o.KillSwitchDNS = true }), true},
		"its search domains": {options(func(o *account.Options) { o.KillSwitchSearch = true }), true},
		"its CGNAT":          {options(func(o *account.Options) { o.KillSwitchCGNAT = true }), true},
		"its networks":       {options(func(o *account.Options) { o.KillSwitchAllow = "10.0.0.0/8" }), true},
		"another option":     {options(func(o *account.Options) { o.DNSRescueOff = true }), false},
		"connecting":         {func(f *fakeAPI) error { return f.i.Set(t.Context(), protocol.SetParams{Connected: new(false)}) }, false},
		"the name":           {func(f *fakeAPI) error { return f.i.SetPrefs(t.Context(), protocol.PrefsParams{ShieldsUp: &yes}) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
				key.NewNode().Public(): {ID: tailcfg.StableNodeID(exit), ExitNodeOption: true, Online: true},
			}
			dir := f.i.cfg.Dir(f.i.acc.ID)
			file := filepath.Join(dir, "managed-change.json")
			if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(file, []byte(record), 0o600)); err != nil {
				t.Fatal(err)
			}
			f.i.managing.m.Close()
			f.i.managing = managing{}
			f.i.openManaged()
			defer f.i.managing.m.Close()
			if c := f.i.View().Managed.Change; c == nil || c.ID != "g1" {
				t.Fatalf("the control: %+v", c)
			}
			f.before = func() {
				if _, err := os.Stat(file); tt.taken && err == nil && !strings.HasPrefix(name, "the kill") && !strings.HasPrefix(name, "its") {
					t.Error("it was changed before the undo had ended")
				}
			}
			changed := false
			check := f.before
			f.before = func() { changed = true; check() }
			err := tt.do(f)
			if tt.taken && !changed {
				t.Error("nothing was changed, so the order is not checked")
			}
			if _, gone := os.Stat(file); tt.taken != os.IsNotExist(gone) || tt.taken != (f.i.View().Managed.Change == nil) {
				t.Errorf("%v, %v, %+v", err, gone, f.i.View().Managed.Change)
			}
			if tt.taken && err != nil {
				t.Error(err)
			}
		})
	}
}

// Only those that are offered, with names that are safe to show.
func TestManagedExitNodes(t *testing.T) {
	f := managedRig(t)
	f.mux.HandleFunc("/localapi/v0/suggest-exit-node", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"ID":"nB","Name":"b"}`))
	})
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "nB", DNSName: "berlin.example.", ExitNodeOption: true, Online: true},
		key.NewNode().Public(): {ID: "nA", HostName: "am\nster‮dam", ExitNodeOption: true, ExitNode: true, Location: &tailcfg.Location{Country: "NL", City: "A"}},
		key.NewNode().Public(): {ID: "nC", DNSName: "other.example.", Online: true},
		key.NewNode().Public(): {DNSName: "noid.example.", ExitNodeOption: true},
	}
	got, err := managedHost{f.i}.ExitNodes(t.Context())
	want := []managed.ExitNode{
		{ID: "nA", Name: "amsterdam", Selected: true, Country: "NL", City: "A"},
		{ID: "nB", Name: "berlin", Online: true, Suggested: true},
	}
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("%+v, %v", got, err)
	}
	f.status.BackendState = "Stopped"
	if _, err := (managedHost{f.i}).ExitNodes(t.Context()); err == nil {
		t.Error("not connected")
	}
}

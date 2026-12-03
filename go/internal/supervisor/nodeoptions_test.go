package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/types/views"
)

func prefixes(list ...string) (out []netip.Prefix) {
	for _, p := range list {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

func TestNodeOptionsSayWhatIsApproved(t *testing.T) {
	port := uint16(0)
	p := ipn.NewPrefs()
	p.AdvertiseRoutes = prefixes("0.0.0.0/0", "::/0", "10.0.0.0/8", "192.0.2.7/32")
	p.AdvertiseTags, p.RelayServerPort, p.RunSSH = []string{"tag:a"}, &port, true

	// Without a network map nothing is known about the server.
	o := nodeOptions(p, &ipnstate.Status{Self: &ipnstate.PeerStatus{}})
	if !o.ExitNode || !slices.Equal(o.Routes, []string{"10.0.0.0/8", "192.0.2.7/32"}) || o.Relay == nil || *o.Relay != 0 || !o.SSH {
		t.Errorf("not what tailscaled has: %+v", o)
	}
	if o.Known || o.ExitNodeWaiting || o.RoutesWaiting != nil || o.SSHRefused {
		t.Errorf("without a network map: %+v", o)
	}

	self := &ipnstate.PeerStatus{InNetworkMap: true}
	allowed := views.SliceOf(prefixes("0.0.0.0/0", "10.0.0.0/8"))
	tags := views.SliceOf([]string{"tag:b"})
	self.AllowedIPs, self.Tags = &allowed, &tags
	self.CapMap = tailcfg.NodeCapMap{nodecap.DisableRelayServer: nil}
	o = nodeOptions(p, &ipnstate.Status{Self: self})
	if !o.Known || !o.ExitNodeWaiting || !slices.Equal(o.RoutesWaiting, []string{"192.0.2.7/32"}) ||
		!slices.Equal(o.TagsNow, []string{"tag:b"}) || !o.RelayRefused || !o.SSHRefused {
		t.Errorf("with a network map: %+v", o)
	}
	allowed = views.SliceOf(p.AdvertiseRoutes)
	self.CapMap = tailcfg.NodeCapMap{nodecap.SSH: nil}
	o = nodeOptions(p, &ipnstate.Status{Self: self})
	if o.ExitNodeWaiting || o.RoutesWaiting != nil || o.RelayRefused || o.SSHRefused {
		t.Errorf("with everything allowed: %+v", o)
	}

	// Only the app connector adds single addresses by itself.
	p.AppConnector.Advertise = true
	if o = nodeOptions(p, &ipnstate.Status{}); o.Learned != 1 || !slices.Equal(o.Routes, []string{"10.0.0.0/8"}) {
		t.Errorf("with the app connector: %+v", o)
	}
}

func TestChangeNode(t *testing.T) {
	yes, no, none, nets := true, false, "", "fd00::/8, 10.0.0.0/8"
	for _, tt := range []struct {
		what   string
		now    []string
		conn   bool
		change protocol.NodeOptionsParams
		want   []string // nil for no change of the routes
	}{
		{"offer the internet", []string{"10.0.0.0/8"}, false, protocol.NodeOptionsParams{ExitNode: &yes}, []string{"0.0.0.0/0", "10.0.0.0/8", "::/0"}},
		{"offer it no more", []string{"0.0.0.0/0", "::/0", "10.0.0.0/8"}, false, protocol.NodeOptionsParams{ExitNode: &no}, []string{"10.0.0.0/8"}},
		{"half of it", []string{"0.0.0.0/0"}, false, protocol.NodeOptionsParams{ExitNode: &no}, []string{}},
		{"nothing new", []string{"::/0", "0.0.0.0/0"}, false, protocol.NodeOptionsParams{ExitNode: &yes}, nil},
		{"subnets", []string{"0.0.0.0/0", "::/0", "192.0.2.0/24"}, false, protocol.NodeOptionsParams{Routes: &nets}, []string{"0.0.0.0/0", "10.0.0.0/8", "::/0", "fd00::/8"}},
		{"no subnets", []string{"10.0.0.0/8"}, false, protocol.NodeOptionsParams{Routes: &none}, []string{}},
		{"what was learned stays", []string{"10.0.0.0/8", "192.0.2.7/32"}, true, protocol.NodeOptionsParams{Routes: &none}, []string{"192.0.2.7/32"}},
		{"the same subnets", []string{"192.0.2.7/32", "fd00::/8", "10.0.0.0/8"}, true, protocol.NodeOptionsParams{Routes: &nets}, nil},
		{"no connector", []string{"10.0.0.0/8", "192.0.2.7/32"}, true, protocol.NodeOptionsParams{AppConnector: &no}, []string{"10.0.0.0/8"}},
		{"a connector", []string{"10.0.0.0/8", "192.0.2.7/32"}, false, protocol.NodeOptionsParams{AppConnector: &yes}, nil},
		{"others", []string{"10.0.0.0/8"}, false, protocol.NodeOptionsParams{SSH: &yes, Posture: &yes}, nil},
	} {
		now := &ipn.Prefs{AdvertiseRoutes: prefixes(tt.now...)}
		now.AppConnector.Advertise = tt.conn
		var mp ipn.MaskedPrefs
		if err := changeNode(&mp, now, tt.change); err != nil {
			t.Errorf("%s: %v", tt.what, err)
		}
		if mp.AdvertiseRoutesSet != (tt.want != nil) || !slices.Equal(texts(mp.AdvertiseRoutes), tt.want) && tt.want != nil {
			t.Errorf("%s: %v, want %v", tt.what, mp.AdvertiseRoutes, tt.want)
		}
	}
}

func TestCheckNodeOptions(t *testing.T) {
	text := func(s string) *string { return &s }
	for _, p := range []protocol.NodeOptionsParams{
		{Routes: text("")}, {Routes: text("10.0.0.0/8 fd00::/8;192.0.2.1/32")},
		{Tags: text("")}, {Tags: text("eng,tag:server")},
		{Relay: text("")}, {Relay: text("0")}, {Relay: text(" 65535 ")},
	} {
		if err := CheckNodeOptions(p); err != nil {
			t.Errorf("%s: %v", asJSON(t, p), err)
		}
	}
	for _, p := range []protocol.NodeOptionsParams{
		{}, {ID: "a"},
		{Routes: text("10.0.0.1/8")}, {Routes: text("10.0.0.1")}, {Routes: text("nas")},
		{Routes: text("0.0.0.0/0,::/0")}, {Routes: text("10.0.0.0/8 ::/0")},
		{Tags: text("eng,tag:1bad")}, {Tags: text("user:me")},
		{Relay: text("65536")}, {Relay: text("-1")}, {Relay: text("any")},
	} {
		if err := CheckNodeOptions(p); err == nil {
			t.Errorf("%s was taken", asJSON(t, p))
		}
	}
	if tags, err := parseTags("eng, tag:server eng"); err != nil || !slices.Equal(tags, []string{"tag:eng", "tag:server"}) {
		t.Errorf("the tags are %q, %v", tags, err)
	}
}

func TestWhatWorksOnEachSystem(t *testing.T) {
	for goos, want := range map[string][2]bool{"linux": {true, false}, "darwin": {true, false}, "windows": {false, true}} {
		if got := [2]bool{canSSH(goos), canPosture(goos)}; got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}

// fakePrefs is a tailscaled that keeps its settings.
type fakePrefs struct {
	i *Instance

	mu      sync.Mutex
	prefs   *ipn.Prefs
	profile ipn.LoginProfile
	status  ipnstate.Status
	refuse  string // why it changes nothing, or ""
	edits   int
	debug   []string // actions
	failing bool     // of the actions
}

func newFakePrefs(t *testing.T) *fakePrefs {
	t.Helper()
	f := &fakePrefs{
		prefs: ipn.NewPrefs(), profile: ipn.LoginProfile{ID: "p1"},
		status: ipnstate.Status{BackendState: "Running", Self: &ipnstate.PeerStatus{InNetworkMap: true}},
	}
	mux := http.NewServeMux()
	locked := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			h(w, r)
		}
	}
	mux.HandleFunc("/localapi/v0/status", locked(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(f.status)
	}))
	mux.HandleFunc("/localapi/v0/profiles/current", locked(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(f.profile)
	}))
	mux.HandleFunc("/localapi/v0/profiles/", locked(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode([]ipn.LoginProfile{f.profile})
	}))
	mux.HandleFunc("/localapi/v0/prefs", locked(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			var mp ipn.MaskedPrefs
			if err := json.NewDecoder(r.Body).Decode(&mp); err != nil {
				t.Error(err)
			}
			if f.refuse != "" {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": f.refuse})
				return
			}
			f.edits++
			f.prefs.ApplyEdits(&mp)
		}
		json.NewEncoder(w).Encode(f.prefs)
	}))
	mux.HandleFunc("/localapi/v0/debug", locked(func(w http.ResponseWriter, r *http.Request) {
		f.debug = append(f.debug, r.FormValue("action"))
		if f.failing {
			http.Error(w, "the reason", http.StatusForbidden)
		}
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	i, err := New(&Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}}, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	i.view.Process, i.view.State, i.view.PID = protocol.ProcessRunning, "Running", 1
	f.i = i
	return f
}

func (f *fakePrefs) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// SSH must be certain to be allowed before it is turned on: otherwise
// tailscaled would refuse everything after it.
func TestSSHOnlyIfTheTailnetAllowsIt(t *testing.T) {
	f := newFakePrefs(t)
	yes, no := true, false
	on, off := protocol.NodeOptionsParams{SSH: &yes}, protocol.NodeOptionsParams{SSH: &no}
	refused := func(when, goos string) {
		t.Helper()
		if err := f.i.canTurnOn(t.Context(), on, goos); !errors.Is(err, ErrState) {
			t.Errorf("%s: %v", when, err)
		}
		if err := f.i.canTurnOn(t.Context(), off, goos); err != nil {
			t.Errorf("%s: it cannot be turned off: %v", when, err)
		}
	}
	refused("without the rules", "linux")
	f.set(func() { f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.SSH: nil} })
	for _, goos := range []string{"linux", "darwin"} {
		if err := f.i.canTurnOn(t.Context(), on, goos); err != nil {
			t.Errorf("%s: %v", goos, err)
		}
	}
	refused("on Windows", "windows")
	f.set(func() { f.status.Self.InNetworkMap = false })
	refused("without a network map", "linux")
	f.set(func() { f.status.Self.InNetworkMap, f.status.BackendState = true, "Stopped" })
	refused("disconnected", "linux")
	if err := f.i.canTurnOn(t.Context(), protocol.NodeOptionsParams{Posture: &yes}, "darwin"); !errors.Is(err, ErrState) {
		t.Errorf("serial numbers on macOS: %v", err)
	}

	// If it stops being allowed, the other errors say what to do.
	f.set(func() { f.refuse = "Unable to enable local Tailscale SSH server; not enabled on Tailnet." })
	none := ""
	for what, err := range map[string]error{
		"disconnecting": f.i.Set(t.Context(), protocol.SetParams{Connected: &no}),
		"the exit node": f.i.Set(t.Context(), protocol.SetParams{ExitNode: &none}),
		"a setting":     f.i.SetPrefs(t.Context(), protocol.PrefsParams{ShieldsUp: &yes}),
	} {
		if err == nil || !strings.Contains(err.Error(), "Turn it off") || !strings.Contains(err.Error(), "not enabled on Tailnet") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := f.i.SetNodeOptions(t.Context(), off); err == nil || strings.Contains(err.Error(), "Turn it off") {
		t.Errorf("turning it off: %v", err)
	}
}

func TestSetNodeOptions(t *testing.T) {
	f := newFakePrefs(t)
	yes, nets, port := true, "10.0.0.0/8", "40000"
	if err := f.i.SetNodeOptions(t.Context(), protocol.NodeOptionsParams{ExitNode: &yes, Routes: &nets, Relay: &port}); err != nil {
		t.Fatal(err)
	}
	o, err := f.i.NodeOptions(t.Context())
	if err != nil || !o.Profile || !o.ExitNode || !o.ExitNodeWaiting || !slices.Equal(o.Routes, []string{nets}) || *o.Relay != 40000 {
		t.Errorf("%+v, %v", o, err)
	}
	// The same routes are no change, which the app connector would notice.
	if err := f.i.SetNodeOptions(t.Context(), protocol.NodeOptionsParams{Routes: &nets}); err != nil || f.edits != 1 {
		t.Errorf("the same again: %v, %d changes", err, f.edits)
	}

	// The extra arguments only close, and keep the rest.
	res, err := f.i.ExtraArgs(t.Context(), "--advertise-exit-node=false --relay-server-port= --ssh")
	if err != nil || len(res.Applied) != 2 || len(res.Problems) != 1 {
		t.Errorf("%+v, %v", res, err)
	}
	if o, err = f.i.NodeOptions(t.Context()); err != nil || o.ExitNode || o.Relay != nil || o.SSH || !slices.Equal(o.Routes, []string{nets}) {
		t.Errorf("after the arguments: %+v, %v", o, err)
	}

	// Without a login tailscaled would forget the change.
	f.set(func() { f.profile = ipn.LoginProfile{} })
	if err := f.i.SetNodeOptions(t.Context(), protocol.NodeOptionsParams{ExitNode: &yes}); !errors.Is(err, ErrState) {
		t.Errorf("without a login: %v", err)
	}
	if o, err = f.i.NodeOptions(t.Context()); err != nil || o.Profile || o.ExitNode {
		t.Errorf("without a login: %+v, %v", o, err)
	}
	f.i.view.Process = protocol.ProcessStopped
	if _, err := f.i.NodeOptions(t.Context()); !errors.Is(err, ErrState) {
		t.Errorf("stopped: %v", err)
	}
}

func TestNetmapCache(t *testing.T) {
	if got := netmapCache(&ipnstate.Status{}); got != (protocol.NetmapCache{}) {
		t.Errorf("without a device: %+v", got)
	}
	if got := netmapCache(&ipnstate.Status{Self: &ipnstate.PeerStatus{Online: true}}); got != (protocol.NetmapCache{}) {
		t.Errorf("without a network map: %+v", got)
	}
	f := newFakePrefs(t)
	f.set(func() { f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.CacheNetworkMaps: nil} })
	look := func(want protocol.NetmapCache) {
		t.Helper()
		if got, err := f.i.NetmapCache(t.Context()); err != nil || got != want {
			t.Errorf("%+v, %v, want %+v", got, err, want)
		}
	}
	look(protocol.NetmapCache{Known: true, Allowed: true, WithoutControl: true})

	// While it is on, a new connection deletes nothing.
	f.i.dropNetmapCache(t.Context(), f.i.options())
	if len(f.debug) != 0 {
		t.Errorf("tailscaled was asked for %q", f.debug)
	}
	if err := f.i.ClearNetmapCache(t.Context()); err != nil || !slices.Equal(f.debug, []string{"clear-netmap-cache"}) {
		t.Errorf("%v, tailscaled was asked for %q", err, f.debug)
	}

	// Turned off, the old one is deleted. If that fails, it can be seen.
	f.i.acc.Options.NetmapCacheOff = true
	f.set(func() { f.failing = true })
	f.i.dropNetmapCache(t.Context(), f.i.options())
	if got, err := f.i.NetmapCache(t.Context()); err != nil || !strings.Contains(got.Problem, "the reason") || len(f.debug) != 2 {
		t.Errorf("%+v, %v, tailscaled was asked for %q", got, err, f.debug)
	}
	if err := f.i.ClearNetmapCache(t.Context()); err == nil {
		t.Error("a click says nothing about the failure")
	}
	f.set(func() { f.failing = false })
	f.i.dropNetmapCache(t.Context(), f.i.options())
	look(protocol.NetmapCache{Known: true, Allowed: true, WithoutControl: true})
}

package supervisor

import (
	"context"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

func derpMap(codesAndNames ...string) *tailcfg.DERPMap {
	m := &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{}}
	for n := 0; n < len(codesAndNames); n += 2 {
		id := tailcfg.DERPRegionID(n + 1)
		m.Regions[id] = &tailcfg.DERPRegion{RegionID: id, RegionCode: codesAndNames[n], RegionName: codesAndNames[n+1]}
	}
	return m
}

func TestNamesOfRelays(t *testing.T) {
	m := derpMap("fra", "Frankfurt", "ams", " Amster\ndam ", "own", "own", "none", "", "", "No code",
		"two", "One", "two", "Other", "same", "Same", "same", "Same", "long", strings.Repeat("é", 500))
	m.Regions[999] = nil
	want := map[string]string{
		"fra": "Frankfurt", "ams": "Amster dam", "own": "", "none": "", "two": "", "same": "Same",
		"long": strings.Repeat("é", protocol.MaxPlaceText),
	}
	for range 20 { // the order of a map differs
		if got := namesOfRelays(m); !maps.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if got := namesOfRelays(nil); len(got) != 0 {
		t.Errorf("without a map: %q", got)
	}
}

// withRelays only answers with the map of the relays, or with an error if it
// is nil. Nothing else may be asked for the names.
func withRelays(t *testing.T, m **tailcfg.DERPMap) (f *fakeAPI, asked *atomic.Int32) {
	t.Helper()
	f, asked = newFakeAPI(t), new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/derpmap" {
			t.Errorf("asked %s", r.URL.Path)
		}
		asked.Add(1)
		if *m == nil {
			http.Error(w, "no netmap", http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(*m)
	}))
	t.Cleanup(srv.Close)
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	return f, asked
}

func TestRelayName(t *testing.T) {
	var m *tailcfg.DERPMap
	f, asked := withRelays(t, &m)
	want := func(code, name string, questions int32) {
		t.Helper()
		if got := f.i.relayName(t.Context(), code); got != name || asked.Load() != questions {
			t.Errorf("%q: %q after %d questions, want %q after %d", code, got, asked.Load(), name, questions)
		}
	}
	old := func(age time.Duration) { f.i.relays.at = time.Now().Add(-age) }
	want("", "", 0)
	want("fra", "", 1)
	m = derpMap("fra", "Frankfurt")
	want("fra", "", 1) // not again at once
	old(relayNamesAgain)
	want("fra", "Frankfurt", 2)
	want("new", "", 2)
	old(relayNamesAgain)
	want("fra", "Frankfurt", 2)
	want("new", "", 3)
	m = nil
	old(relayNamesFor)
	want("fra", "Frankfurt", 4) // what was known stays
	f.i.update(func(v *protocol.Account) { v.PID++ })
	want("fra", "", 5) // but not for another tailscaled
}

// A relay without a name is no error: the rest of the answer comes.
func TestTrafficWithoutNames(t *testing.T) {
	f := newFakeAPI(t) // it does not know the question for the map
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "busy", Relay: "fra", Active: true},
	}
	got, err := f.i.Traffic(t.Context())
	if err != nil || len(got.Devices) != 1 || got.Devices[0].Addr != "fra" || got.Devices[0].RelayName != "" {
		t.Errorf("got %+v, %v", got, err)
	}
	f.i.relays.at, f.i.relays.pid = time.Now(), f.i.View().PID
	f.i.relays.got = map[string]string{"fra": "Frankfurt"}
	f.i.traffic.at = time.Time{}
	got, err = f.i.Traffic(t.Context())
	if err != nil || len(got.Devices) != 1 || got.Devices[0].RelayName != "Frankfurt" {
		t.Errorf("got %+v, %v", got, err)
	}
	l := f.i.Live(t.Context(), true)
	if l.Network == nil || l.Network.RelayName != "" {
		t.Errorf("without its own relay: %+v", l.Network)
	}
	f.status.Self.Relay = "fra"
	if l := f.i.Live(t.Context(), true); l.Network == nil || l.Network.RelayName != "Frankfurt" {
		t.Errorf("its own relay: %+v", l.Network)
	}
}

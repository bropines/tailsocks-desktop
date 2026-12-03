package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/feature"
	"tailscale.com/ipn/ipnlocal"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/types/key"
)

func TestWay(t *testing.T) {
	for _, c := range []struct {
		p          ipnstate.PeerStatus
		path, addr string
	}{
		{ipnstate.PeerStatus{}, protocol.PathIdle, ""},
		// What is left from before, and the region, which is always there.
		{ipnstate.PeerStatus{Relay: "fra", CurAddr: "192.0.2.1:1", PeerRelay: "192.0.2.2:2:vni:3"}, protocol.PathIdle, ""},
		{ipnstate.PeerStatus{Active: true, Relay: "fra", CurAddr: "192.0.2.1:1"}, protocol.PathDirect, "192.0.2.1:1"},
		{ipnstate.PeerStatus{Active: true, Relay: "fra", CurAddr: "[2001:db8::1]:1"}, protocol.PathDirect, "[2001:db8::1]:1"},
		{ipnstate.PeerStatus{Active: true, Relay: "fra", PeerRelay: "192.0.2.2:2:vni:3"}, protocol.PathPeerRelay, "192.0.2.2:2"},
		{ipnstate.PeerStatus{Active: true, Relay: "fra"}, protocol.PathRelay, "fra"},
		{ipnstate.PeerStatus{Active: true}, protocol.PathUnknown, ""},
	} {
		if path, addr := way(&c.p); path != c.path || addr != c.addr {
			t.Errorf("%+v: %s %q, want %s %q", c.p, path, addr, c.path, c.addr)
		}
	}
}

func TestPriority(t *testing.T) {
	for _, c := range []struct {
		location *tailcfg.Location
		want     int
	}{
		{nil, 0},
		{&tailcfg.Location{Country: "Sweden"}, 0},
		{&tailcfg.Location{Country: "Sweden", Priority: 70}, 70},
		{&tailcfg.Location{Priority: -5}, 0},
	} {
		if n := peer(&ipnstate.Status{}, &ipnstate.PeerStatus{Location: c.location}); n.Priority != c.want {
			t.Errorf("%+v: %d, want %d", c.location, n.Priority, c.want)
		}
	}
}

func TestForeign(t *testing.T) {
	for _, c := range []struct {
		name, suffix string
		want         bool
	}{
		{"pc.tail1.ts.net", "tail1.ts.net", false},
		{"pc.tail1.ts.net", "tail2.ts.net", true},
		{"pc.mytail1.ts.net", "tail1.ts.net", true},
		{"de-ber-wg-001.mullvad.ts.net", "tail1.ts.net", false},
		{"pc", "tail1.ts.net", false},                   // has no name in the DNS
		{"pc.tail1.ts.net", "", false},                  // nothing is known
		{"pc.other.example", "home.example", false},     // Headscale
		{"pc.tail1.ts.net", "home.example", false},      // the same
		{"hello.ts.net.example", "tail1.ts.net", false}, // another domain
	} {
		if got := foreign(c.name, c.suffix); got != c.want {
			t.Errorf("foreign(%q, %q) = %v", c.name, c.suffix, got)
		}
	}
}

// fakeAPI is a tailscaled that only answers the LocalAPI.
type fakeAPI struct {
	other    *httptest.Server // see answerWith
	i        *Instance
	statuses atomic.Int32
	mu       sync.Mutex // for the rest
	status   ipnstate.Status
	suggest  http.HandlerFunc
	edits    []string
	before   func() // each edit
	prefs    string // the answer to a GET of the prefs, "{}" if empty
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{status: ipnstate.Status{BackendState: "Running", Self: &ipnstate.PeerStatus{}}}
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		f.statuses.Add(1)
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(f.status)
	})
	mux.HandleFunc("/localapi/v0/suggest-exit-node", func(w http.ResponseWriter, r *http.Request) { f.suggest(w, r) })
	mux.HandleFunc("/localapi/v0/prefs", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.edits = append(f.edits, fmt.Sprint(r.Method, " ", body))
		f.mu.Unlock()
		if r.Method == http.MethodPatch && f.before != nil {
			f.before()
		}
		f.mu.Lock()
		answer := cmp.Or(f.prefs, "{}")
		f.mu.Unlock()
		fmt.Fprint(w, answer)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}}
	i, err := New(cfg, account.Account{ID: "0123456789ab"})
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

func TestTrafficIsLimited(t *testing.T) {
	f := newFakeAPI(t)
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "quiet", Relay: "fra"},
		key.NewNode().Public(): {ID: "idle", Relay: "fra", RxBytes: 1},
		key.NewNode().Public(): {ID: "busy", Relay: "fra", Active: true},
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			got, err := f.i.Traffic(t.Context())
			if err != nil || len(got.Devices) != 2 {
				t.Errorf("got %+v, %v", got, err)
			}
		})
	}
	// An operation such as a login does not stop it, and it stops none.
	f.i.op.Lock()
	wg.Wait()
	f.i.op.Unlock()
	if n := f.statuses.Load(); n != 1 {
		t.Errorf("50 questions asked tailscaled %d times", n)
	}
	// What the last process said is wrong for a new one, and nothing is
	// current without a connection.
	f.i.update(func(v *protocol.Account) { v.PID++ })
	f.i.Traffic(t.Context())
	f.i.update(func(v *protocol.Account) { v.State = "Stopped" })
	f.mu.Lock()
	f.status.BackendState = "Stopped"
	f.mu.Unlock()
	if _, err := f.i.Traffic(t.Context()); !errors.Is(err, ErrState) || f.statuses.Load() != 3 {
		t.Errorf("after the changes: %v, tailscaled was asked %d times", err, f.statuses.Load())
	}
}

func TestSuggestion(t *testing.T) {
	f := newFakeAPI(t)
	fails := func(code int, err error) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		}
	}
	finds := func(r apitype.ExitNodeSuggestionResponse) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(r) }
	}
	found := protocol.Suggestion{Status: protocol.SuggestFound, ID: "n1", Name: "a.example", Rule: protocol.RuleNearest}
	byPriority := found
	byPriority.Rule = protocol.RulePriority
	for _, c := range []struct {
		answer http.HandlerFunc
		caps   tailcfg.NodeCapMap
		want   protocol.Suggestion
	}{
		{fails(500, ipnlocal.ErrNoPreferredDERP), nil, protocol.Suggestion{Status: protocol.SuggestNotReady}},
		{fails(500, ipnlocal.ErrNoNetMap), nil, protocol.Suggestion{Status: protocol.SuggestNotReady}},
		{func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, feature.ErrUnavailable.Error(), http.StatusNotImplemented)
		}, nil, protocol.Suggestion{Status: protocol.SuggestUnavailable}},
		{finds(apitype.ExitNodeSuggestionResponse{}), nil, protocol.Suggestion{Status: protocol.SuggestNone}},
		{finds(apitype.ExitNodeSuggestionResponse{ID: "n1", Name: "a.example."}), nil, found},
		{finds(apitype.ExitNodeSuggestionResponse{ID: "n1", Name: "a.example."}),
			tailcfg.NodeCapMap{nodecap.TrafficSteering: nil}, byPriority},
	} {
		f.suggest = c.answer
		f.status.Self.CapMap = c.caps
		if got, err := f.i.SuggestExitNode(t.Context()); err != nil || got != c.want {
			t.Errorf("got %+v, %v, want %+v", got, err, c.want)
		}
	}
	f.suggest = fails(500, errors.New("a new reason"))
	if _, err := f.i.SuggestExitNode(t.Context()); err == nil || !strings.Contains(err.Error(), "a new reason") {
		t.Errorf("an unknown error became %v", err)
	}

	// It takes long. Meanwhile an operation such as a stop is possible.
	release := make(chan struct{})
	f.suggest = func(http.ResponseWriter, *http.Request) { <-release }
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	ended := make(chan error)
	go func() {
		_, err := f.i.SuggestExitNode(ctx)
		ended <- err
	}()
	time.Sleep(100 * time.Millisecond)
	if !f.i.op.TryLock() {
		t.Error("a suggestion that takes long holds the account")
	} else {
		f.i.op.Unlock()
	}
	if err := <-ended; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a suggestion that takes too long ended with %v", err)
	}
	close(release)
	if len(f.edits) != 0 {
		t.Errorf("the suggestions have changed settings: %v", f.edits)
	}
}

// Changing the exit node is one change. Two would have a moment without any.
func TestUseExitNodeIsOneChange(t *testing.T) {
	f := newFakeAPI(t)
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {ID: "good", ExitNodeOption: true, Online: true},
		key.NewNode().Public(): {ID: "offline", ExitNodeOption: true},
		key.NewNode().Public(): {ID: "", ExitNodeOption: true, Online: true},
	}
	for _, id := range []string{"offline", "gone", ""} {
		if err := f.i.UseExitNode(t.Context(), id); !errors.Is(err, ErrState) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if len(f.edits) != 0 {
		t.Fatalf("a refused choice has changed settings: %v", f.edits)
	}
	if err := f.i.UseExitNode(t.Context(), "good"); err != nil {
		t.Fatal(err)
	}
	if len(f.edits) != 1 || !strings.HasPrefix(f.edits[0], "PATCH ") || !strings.Contains(f.edits[0], "ExitNodeID:good") {
		t.Errorf("the changes are %v", f.edits)
	}
}

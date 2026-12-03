package supervisor

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

func TestDERPIsOnlyReadFromTheRightAccount(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	status := ipnstate.Status{BackendState: "Running", Self: &ipnstate.PeerStatus{ID: "nMe", Relay: "fra"}}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/localapi/v0/derpmap":
			json.NewEncoder(w).Encode(tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{4: {RegionID: 4}}})
		case "/localapi/v0/status":
			json.NewEncoder(w).Encode(status)
		default:
			t.Errorf("%s", r.URL)
		}
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	i, err := New(&Config{Root: t.TempDir(), Logf: func(string, ...any) {}, OnChange: func() {}}, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.drop.Close)
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", api.Listener.Addr().String())
	}
	if relays, _, err := i.DERP(t.Context()); err == nil || relays != nil || asked != nil {
		t.Errorf("a stopped account: %v, %v, %v", relays, err, asked)
	}
	i.view.Process, i.view.State, i.view.Self = protocol.ProcessRunning, "Running", &protocol.Node{ID: "nMe"}
	relays, st, err := i.DERP(t.Context())
	if err != nil || len(relays.Regions) != 1 || st.Self.Relay != "fra" {
		t.Errorf("%v, %v, %v", relays, st, err)
	}
	// It measures nothing, and changes nothing.
	if !slices.Equal(asked, []string{"GET /localapi/v0/derpmap", "GET /localapi/v0/status"}) {
		t.Errorf("%v", asked)
	}
	for name, other := range map[string]ipnstate.Status{
		"another device": {BackendState: "Running", Self: &ipnstate.PeerStatus{ID: "nOther"}},
		"no device":      {BackendState: "Running"},
		"not connected":  {BackendState: "NeedsLogin", Self: &ipnstate.PeerStatus{ID: "nMe"}},
	} {
		mu.Lock()
		status = other
		mu.Unlock()
		if relays, _, err := i.DERP(t.Context()); err == nil || relays != nil {
			t.Errorf("%s: %v", name, relays)
		}
	}
}

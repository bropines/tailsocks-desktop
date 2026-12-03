package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"tailscale.com/ipn"
)

// A device's write carries the condition to tailscaled (patch 99l): the
// profile, the node and every setting that managed.State is made of. What has
// changed since managed has read it is refused before anything is sent, and
// tailscaled's refusal is managed.ErrChanged. A tailscaled without the patch
// makes the write without it, which the log says.
func TestManagedWriteIf(t *testing.T) {
	f := newFakeAPI(t)
	var mu sync.Mutex
	prefs := ipn.Prefs{ControlURL: "http://127.0.0.1:1", CorpDNS: true, ExitNodeID: "nA"}
	var conds []*ipn.PrefsIf
	edits := 0
	old, refuse := false, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var cond *ipn.PrefsIf
		if text := r.Header.Get(ipn.PrefsIfHeader); text != "" && !old {
			cond = new(ipn.PrefsIf)
			if err := json.Unmarshal([]byte(text), cond); err != nil {
				t.Error(err)
			}
			conds = append(conds, cond)
			w.Header().Set(ipn.PrefsIfAnswer, "checked")
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /localapi/v0/prefs":
		case "PATCH /localapi/v0/prefs":
			if refuse && cond != nil {
				w.WriteHeader(http.StatusPreconditionFailed)
				fmt.Fprintf(w, `{"Error":%q}`, ipn.ErrPrefsChanged.Error()+" (CorpDNS)")
				return
			}
			var mp ipn.MaskedPrefs
			if err := json.NewDecoder(r.Body).Decode(&mp); err != nil {
				t.Error(err)
			}
			edits++
			prefs.ApplyEdits(&mp)
		case "POST /localapi/v0/set-use-exit-node-enabled?enabled=false":
			edits++
			prefs.InternalExitNodePrior, prefs.ExitNodeID = prefs.ExitNodeID, ""
		default:
			t.Errorf("asked %s %s", r.Method, r.URL)
		}
		json.NewEncoder(w).Encode(prefs)
	}))
	defer srv.Close()
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	var logged []string
	f.i.cfg.Logf = func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		logged = append(logged, fmt.Sprintf(format, a...))
	}
	h := managedHost{f.i}
	ctx := t.Context()
	read := func() *managed.Cond {
		s, err := h.Read(ctx, managed.KeyLAN)
		if err != nil {
			t.Fatal(err)
		}
		return &managed.Cond{Profile: "p1", Identity: managed.Identity{Node: "nSELF", Control: "http://127.0.0.1:1"}, State: s}
	}

	cond := read()
	if got, err := h.Write(ctx, managed.KeyLAN, managed.Value{Text: "true"}, cond); err != nil || got.Value.Text != "true" {
		t.Fatalf("the condition holds: %+v, %v", got, err)
	}
	c := conds[len(conds)-1]
	if c.Profile != "p1" || c.Node != "nSELF" || !c.Prefs.CorpDNSSet || !c.Prefs.CorpDNS || !c.Prefs.ExitNodeIDSet || c.Prefs.ExitNodeID != "nA" ||
		!c.Prefs.ControlURLSet || !c.Prefs.ShieldsUpSet || !c.Prefs.AdvertiseRoutesSet || !c.Prefs.ExitNodeAllowLANAccessSet || c.Prefs.ExitNodeAllowLANAccess {
		t.Errorf("the condition: %+v", c)
	}

	// Another client has changed DNS since it was read: nothing is sent.
	cond = read()
	mu.Lock()
	prefs.CorpDNS, edits = false, 0
	mu.Unlock()
	if _, err := h.Write(ctx, managed.KeyLAN, managed.Value{Text: "false"}, cond); !errors.Is(err, managed.ErrChanged) || edits != 0 {
		t.Errorf("changed before: %v, %d edits", err, edits)
	}
	// ... or in tailscaled's own step.
	cond = read()
	mu.Lock()
	refuse = true
	mu.Unlock()
	if _, err := h.Write(ctx, managed.KeyLAN, managed.Value{Text: "false"}, cond); !errors.Is(err, managed.ErrChanged) || !errors.Is(err, ipn.ErrPrefsChanged) || edits != 0 {
		t.Errorf("refused by tailscaled: %v, %d edits", err, edits)
	}
	mu.Lock()
	refuse = false
	mu.Unlock()

	// The exit node is turned off with the same condition.
	cond = read()
	cond.State.Value = cond.State.Exit
	if got, err := h.ClearExitNode(ctx, cond); err != nil || got.Value != (managed.Value{}) || got.Last != (managed.Value{Node: "nA"}) {
		t.Errorf("turned off: %+v, %v", got, err)
	}

	// An old tailscaled: as before, and the log says so.
	mu.Lock()
	old = true
	mu.Unlock()
	if got, err := h.Write(ctx, managed.KeyLAN, managed.Value{Text: "false"}, read()); err != nil || got.Value.Text != "false" {
		t.Errorf("old tailscaled: %+v, %v", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(logged) != 1 || !strings.Contains(logged[0], "patch 99l") {
		t.Errorf("the log: %q", logged)
	}
}

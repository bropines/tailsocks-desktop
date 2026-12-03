package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tka"
	"tailscale.com/types/key"
)

// Many cases are from core/TailnetLockTest.kt of the Android app (commit
// c2224f4be8167e51864d451da36895bbd815b58b).

// answerWith makes the tailscaled of f answer these paths of the LocalAPI, and
// its status.
func (f *fakeAPI) answerWith(t *testing.T, paths map[string]http.HandlerFunc) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(f.status)
	})
	for path, answer := range paths {
		mux.HandleFunc("/localapi/v0/"+path, answer)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// The client keeps its connections, and after its first request it keeps
	// Dial too. Without these two lines it would go on asking an earlier one.
	srv.Config.SetKeepAlivesEnabled(false)
	f.other = srv
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", f.other.Listener.Addr().String())
	}
}

func lockKey(k key.NLPublic) ipnstate.TKAKey {
	return ipnstate.TKAKey{Kind: "25519", Key: k, Votes: 1}
}

func lockPeer(id, name string, kind tka.SigKind) *ipnstate.TKAPeer {
	return &ipnstate.TKAPeer{
		Name: name, StableID: tailcfg.StableNodeID(id), NodeKey: key.NewNode().Public(),
		NodeKeySignature: tka.NodeKeySignature{SigKind: kind},
	}
}

func TestLockView(t *testing.T) {
	own, other, node := key.NewNLPrivate().Public(), key.NewNLPrivate().Public(), key.NewNode().Public()
	st := func(change func(*ipnstate.TailnetLockStatus)) protocol.Lock {
		s := &ipnstate.TailnetLockStatus{
			Enabled: true, PublicKey: own, NodeKey: &node, NodeKeySigned: true,
			TrustedKeys: []ipnstate.TKAKey{lockKey(other), lockKey(own)},
		}
		change(s)
		return lockView(s, true)
	}
	l := st(func(s *ipnstate.TailnetLockStatus) {
		s.TrustedKeys[0].Metadata = map[string]string{"purpose": "pre-auth key"}
	})
	if l.State != protocol.LockOn || !l.Signed || !l.Trusted || l.NodeKey != node.String() {
		t.Errorf("a device that can sign: %+v", l)
	}
	if !strings.HasPrefix(l.Key, "tlpub:") || l.Key != own.CLIString() {
		t.Errorf("the own key is %q", l.Key)
	}
	if want := []protocol.LockKey{
		{Key: other.CLIString(), Votes: 1, Auth: true}, {Key: own.CLIString(), Votes: 1, Own: true},
	}; !slices.Equal(l.Keys, want) {
		t.Errorf("the keys are %+v, want %+v", l.Keys, want)
	}

	l = st(func(s *ipnstate.TailnetLockStatus) { s.TrustedKeys, s.NodeKeySigned = s.TrustedKeys[:1], false })
	if l.Trusted || l.Signed {
		t.Errorf("a device that is locked out: %+v", l)
	}
	// A zero key is no key, not even if it is "trusted".
	l = st(func(s *ipnstate.TailnetLockStatus) {
		s.PublicKey = key.NLPublic{}
		s.TrustedKeys = []ipnstate.TKAKey{lockKey(key.NLPublic{})}
	})
	if l.Trusted || l.Key != "" || l.Keys[0].Own {
		t.Errorf("without a key: %+v", l)
	}

	// Without the lock nobody waits and nobody can sign, whatever is left.
	off := &ipnstate.TailnetLockStatus{
		PublicKey: own, TrustedKeys: []ipnstate.TKAKey{lockKey(own)},
		FilteredPeers: []*ipnstate.TKAPeer{lockPeer("n1", "a.", tka.SigInvalid)},
	}
	for offered, state := range map[bool]string{true: protocol.LockOff, false: protocol.LockUnavailable} {
		l = lockView(off, offered)
		if l.State != state || l.Trusted || l.Waiting != nil || l.Keys != nil || l.Key != own.CLIString() {
			t.Errorf("offered %v: %+v", offered, l)
		}
	}
}

func TestLockOffered(t *testing.T) {
	for _, c := range []struct {
		self ipnstate.PeerStatus
		want bool
	}{
		{ipnstate.PeerStatus{}, false}, // Headscale
		{ipnstate.PeerStatus{CapMap: tailcfg.NodeCapMap{nodecap.Funnel: nil}}, false},
		{ipnstate.PeerStatus{CapMap: tailcfg.NodeCapMap{nodecap.TailnetLock: nil}}, true},
		{ipnstate.PeerStatus{Capabilities: []nodecap.Cap{nodecap.TailnetLock}}, true},
	} {
		if got := lockOffered(&c.self); got != c.want {
			t.Errorf("%+v: %v", c.self, got)
		}
	}
}

// Names are not to be trusted, and there may be very many devices.
func TestLockDevices(t *testing.T) {
	s := &ipnstate.TailnetLockStatus{Enabled: true, FilteredPeers: []*ipnstate.TKAPeer{
		nil,
		lockPeer("n2", "b.example.ts.net.", tka.SigInvalid),
		lockPeer("n1", "a\x1b\u202e.example.ts.net.", tka.SigInvalid),
		lockPeer("n3", "", tka.SigDirect),
		lockPeer("n4", "z", tka.SigRotation),
		lockPeer("", "no ID", tka.SigInvalid),
		{Name: "no key", StableID: "n5"},
	}}
	names := func(all []protocol.LockDevice) (out []string) {
		for _, d := range all {
			out = append(out, d.Name)
		}
		return out
	}
	l := lockView(s, true)
	if got, want := names(l.Waiting), []string{`a\x1b\u202e.example.ts.net`, "b.example.ts.net"}; !slices.Equal(got, want) {
		t.Errorf("waiting: %q, want %q", got, want)
	}
	if got, want := names(l.Refused), []string{"n3", "no ID", "no key", "z"}; !slices.Equal(got, want) {
		t.Errorf("refused: %q, want %q", got, want)
	}
	if l.Waiting[1].ID != "n2" || l.Waiting[1].Key != s.FilteredPeers[1].NodeKey.String() {
		t.Errorf("the device is %+v", l.Waiting[1])
	}

	s.FilteredPeers = nil
	for n := range lockMost + 3 {
		s.FilteredPeers = append(s.FilteredPeers, lockPeer(fmt.Sprint("n", n), "a", tka.SigInvalid))
	}
	if l = lockView(s, true); len(l.Waiting) != lockMost || l.More != 3 {
		t.Errorf("%d are waiting and %d are left out", len(l.Waiting), l.More)
	}
}

// lockAPI is a tailscaled with a lock, and what it was asked to sign.
func lockAPI(t *testing.T) (f *fakeAPI, st *ipnstate.TailnetLockStatus, signed *[]string) {
	own := key.NewNLPrivate().Public()
	st = &ipnstate.TailnetLockStatus{
		Enabled: true, PublicKey: own, TrustedKeys: []ipnstate.TKAKey{lockKey(own)},
		FilteredPeers: []*ipnstate.TKAPeer{
			lockPeer("nNew", "new.", tka.SigInvalid), lockPeer("nOld", "old.", tka.SigRotation),
		},
	}
	f, signed = newFakeAPI(t), new([]string)
	f.answerWith(t, map[string]http.HandlerFunc{
		"tka/status": func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(st) },
		"tka/sign": func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				NodeKey        string
				RotationPublic []byte
			}
			json.NewDecoder(r.Body).Decode(&body)
			if r.Method != http.MethodPost || !bytes.Equal(body.RotationPublic, make([]byte, 32)) {
				t.Errorf("%s with %x, want what the CLI sends", r.Method, body.RotationPublic)
			}
			*signed = append(*signed, body.NodeKey)
		},
	})
	return f, st, signed
}

func TestLockSignsOnlyWhatWaits(t *testing.T) {
	f, st, signed := lockAPI(t)
	wait, old := st.FilteredPeers[0], st.FilteredPeers[1]
	refused := func(what, id string, k key.NodePublic) {
		t.Helper()
		if err := f.i.LockSign(t.Context(), id, k); !errors.Is(err, ErrState) {
			t.Errorf("%s: %v", what, err)
		}
	}
	refused("another key", "nNew", key.NewNode().Public())
	refused("the key of another device", "nNew", old.NodeKey)
	refused("another device", "nOther", wait.NodeKey)
	refused("a signature that is not accepted", "nOld", old.NodeKey)
	trusted := st.TrustedKeys
	st.TrustedKeys = []ipnstate.TKAKey{lockKey(key.NewNLPrivate().Public())}
	refused("without a trusted key", "nNew", wait.NodeKey)
	st.TrustedKeys, st.Enabled = trusted, false
	refused("without the lock", "nNew", wait.NodeKey)
	st.Enabled, f.status.BackendState = true, "Stopped"
	refused("without a connection", "nNew", wait.NodeKey)
	f.status.BackendState = "Running"
	f.i.view.Process = protocol.ProcessStopped
	refused("without tailscaled", "nNew", wait.NodeKey)
	f.i.view.Process = protocol.ProcessRunning
	if len(*signed) != 0 {
		t.Fatalf("signed although it was refused: %q", *signed)
	}

	if err := f.i.LockSign(t.Context(), "nNew", wait.NodeKey); err != nil {
		t.Fatal(err)
	}
	if want := []string{wait.NodeKey.String()}; !slices.Equal(*signed, want) {
		t.Errorf("signed %q, want %q", *signed, want)
	}
}

// What is not known is an error, and never "off".
func TestLockErrors(t *testing.T) {
	f, st, _ := lockAPI(t)
	if l, err := f.i.Lock(t.Context()); err != nil || l.State != protocol.LockOn || len(l.Waiting) != 1 {
		t.Errorf("%+v, %v", l, err)
	}
	// A login under way holds nobody up.
	f.i.op.Lock()
	if _, err := f.i.Lock(t.Context()); err != nil {
		t.Error(err)
	}
	f.i.op.Unlock()

	f.status.BackendState = "Starting"
	if _, err := f.i.Lock(t.Context()); !errors.Is(err, ErrState) {
		t.Errorf("without a connection: %v", err)
	}
	f.status.BackendState = "Running"
	fails := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "the reason", code) }
	}
	for _, status := range []http.HandlerFunc{
		fails(http.StatusForbidden), fails(http.StatusNotFound),
		func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "null") },
		func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") },
	} {
		f.answerWith(t, map[string]http.HandlerFunc{"tka/status": status})
		if l, err := f.i.Lock(t.Context()); err == nil || l.State != "" {
			t.Errorf("%+v, %v", l, err)
		}
	}

	// The reason of tailscaled is in the error.
	f.answerWith(t, map[string]http.HandlerFunc{
		"tka/status": func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(st) },
		"tka/sign":   fails(http.StatusInternalServerError),
	})
	err := f.i.LockSign(t.Context(), "nNew", st.FilteredPeers[0].NodeKey)
	if err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Errorf("a signature that failed: %v", err)
	}

	// The client leaves while the control server does not answer.
	ctx, cancel := context.WithCancel(t.Context())
	f.answerWith(t, map[string]http.HandlerFunc{
		"tka/status": func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(st) },
		"tka/sign": func(_ http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body) // only then does it see that the client leaves
			cancel()
			<-r.Context().Done()
		},
	})
	err = f.i.LockSign(ctx, "nNew", st.FilteredPeers[0].NodeKey)
	if err == nil || !strings.Contains(err.Error(), "not known whether") {
		t.Errorf("a signature without an answer: %v", err)
	}
}

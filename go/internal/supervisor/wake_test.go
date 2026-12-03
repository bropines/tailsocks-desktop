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
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// fakeWake is a tailscaled with two peers, whose LocalAPI connects to a fake
// peerAPI. Everything is on this computer.
type fakeWake struct {
	i      *Instance
	mu     sync.Mutex
	status ipnstate.Status
	code   int
	body   string
	forms  []string // what the peerAPI was sent
	dialed []string // what tailscaled was asked to connect to
	self   bool     // "Dial-Self"
}

const peerIP = "100.64.0.7"

func newFakeWake(t *testing.T) *fakeWake {
	t.Helper()
	ip := netip.MustParseAddr(peerIP)
	f := &fakeWake{code: http.StatusOK, body: `{"SentTo":["eth0"],"Errors":null}`}
	f.status = ipnstate.Status{
		BackendState: "Running", CurrentTailnet: &ipnstate.TailnetStatus{Name: "me@example.com"},
		Self: &ipnstate.PeerStatus{ID: "nSelf", InNetworkMap: true},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{},
	}
	peer := &ipnstate.PeerStatus{
		ID: "nPeer", Online: true, TailscaleIPs: []netip.Addr{ip},
		PeerAPIURL: []string{"http://" + peerIP + ":4242", "http://[fd7a::7]:4242"},
		CapMap:     tailcfg.NodeCapMap{},
	}
	f.status.Peer[key.NewNode().Public()] = peer
	f.status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{ID: "nOff", Online: false, TailscaleIPs: []netip.Addr{ip}, PeerAPIURL: peer.PeerAPIURL}
	f.status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{ID: "nNone", Online: true, TailscaleIPs: []netip.Addr{ip}}
	f.status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{ID: "nElse", Online: true, TailscaleIPs: []netip.Addr{ip}, PeerAPIURL: []string{"http://203.0.113.9:4242"}}

	pa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		f.forms = append(f.forms, r.Method+" "+r.URL.Path+" mac="+r.PostForm.Get("mac"))
		code, body := f.code, f.body
		f.mu.Unlock()
		w.WriteHeader(code)
		io.WriteString(w, body)
	}))
	t.Cleanup(pa.Close)

	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(f.status)
	})
	mux.HandleFunc("/localapi/v0/dial", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.dialed = append(f.dialed, r.Header.Get("Dial-Host")+":"+r.Header.Get("Dial-Port"))
		self := f.self
		f.mu.Unlock()
		if self {
			w.Header().Set("Dial-Self", "true")
			return
		}
		out, err := net.Dial("tcp", pa.Listener.Addr().String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer out.Close()
		w.Header().Set("Upgrade", "ts-dial")
		w.Header().Set("Connection", "upgrade")
		w.WriteHeader(http.StatusSwitchingProtocols)
		in, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer in.Close()
		buffered.Flush()
		done := make(chan struct{}, 2)
		go func() { io.Copy(in, out); done <- struct{}{} }()
		go func() { io.Copy(out, buffered); done <- struct{}{} }()
		<-done
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)

	cfg := &Config{Root: t.TempDir(), Logf: func(string, ...any) {}, OnChange: func() {}}
	i, err := New(cfg, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.drop.Close)
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", api.Listener.Addr().String())
	}
	i.view.Process, i.view.State = protocol.ProcessRunning, "Running"
	f.i = i
	return f
}

func (f *fakeWake) answer(code int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.code, f.body, f.forms, f.dialed = code, body, nil, nil
}

func TestWakeAsksTheNodeThroughItsPeerAPI(t *testing.T) {
	f := newFakeWake(t)
	res, err := f.i.Wake(context.Background(), "nPeer", "00:11:22:33:44:55")
	if err != nil || res.State != protocol.WakeSent || len(res.SentTo) != 1 || res.SentTo[0] != "eth0" {
		t.Fatalf("%+v, %v", res, err)
	}
	if len(f.forms) != 1 || f.forms[0] != "POST /v0/wol mac=00:11:22:33:44:55" {
		t.Errorf("the peerAPI was sent %v", f.forms)
	}
	if len(f.dialed) != 1 || f.dialed[0] != peerIP+":4242" {
		t.Errorf("tailscaled connected to %v", f.dialed)
	}
}

func TestWakeSaysWhatTheNodeSaid(t *testing.T) {
	for name, tc := range map[string]struct {
		code  int
		body  string
		state string
	}{
		"nothing sent":   {200, `{"SentTo":null,"Errors":["no route"]}`, protocol.WakeNotSent},
		"refused":        {403, "no WoL access\n", protocol.WakeRefused},
		"not supported":  {404, "404 page not found", protocol.WakeUnsupported},
		"a server error": {500, "failed to get interfaces state", protocol.WakeUnknown},
		"not understood": {200, "<html>", protocol.WakeUnknown},
	} {
		f := newFakeWake(t)
		f.answer(tc.code, tc.body)
		res, err := f.i.Wake(context.Background(), "nPeer", "00:11:22:33:44:55")
		if err != nil || res.State != tc.state {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
		if tc.state != protocol.WakeSent && res.Detail == "" && len(res.Errors) == 0 {
			t.Errorf("%s: no reason", name)
		}
	}
}

func TestWakeNeedsAnOnlineOtherNodeWithAPeerAPI(t *testing.T) {
	f := newFakeWake(t)
	for node, want := range map[string]error{"nSelf": ErrState, "nOff": ErrState, "nMissing": ErrState, "": ErrState} {
		if _, err := f.i.Wake(context.Background(), node, "00:11:22:33:44:55"); !errors.Is(err, want) {
			t.Errorf("%q: %v", node, err)
		}
	}
	// No peerAPI of its own address: not supported, and never a connection.
	for _, node := range []string{"nNone", "nElse"} {
		res, err := f.i.Wake(context.Background(), node, "00:11:22:33:44:55")
		if err != nil || res.State != protocol.WakeUnsupported {
			t.Errorf("%s: %+v, %v", node, res, err)
		}
	}
	if len(f.dialed) != 0 || len(f.forms) != 0 {
		t.Errorf("it connected: %v %v", f.dialed, f.forms)
	}
	// tailscaled says that the address is its own computer.
	f.mu.Lock()
	f.self = true
	f.mu.Unlock()
	res, err := f.i.Wake(context.Background(), "nPeer", "00:11:22:33:44:55")
	if err != nil || res.State != protocol.WakeUnknown || !strings.Contains(res.Detail, "this computer") || len(f.forms) != 0 {
		t.Errorf("%+v, %v, %v", res, err, f.forms)
	}
}

func TestParseMAC(t *testing.T) {
	for in, want := range map[string]string{
		"00:11:22:33:44:55": "00:11:22:33:44:55", "AA-BB-CC-DD-EE-FF": "aa:bb:cc:dd:ee:ff",
		"0011.2233.4455": "00:11:22:33:44:55", " 00:11:22:33:44:55 ": "00:11:22:33:44:55",
	} {
		if got, err := ParseMAC(in); err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{
		"", "00:11:22:33:44", "00:11:22:33:44:55:66", "zz:11:22:33:44:55", "00:11:22:33:44:55&x=1",
		"00:00:5e:00:53:01:00:00", "0:1:2:3:4:5\n",
	} {
		if got, err := ParseMAC(in); err == nil {
			t.Errorf("%q is taken: %q", in, got)
		}
	}
}

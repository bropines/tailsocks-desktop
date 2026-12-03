package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
	"tailscale.com/ipn/ipnstate"
)

const tv = "nTV"

// remoteRig is an account whose tailscaled and proxy are fakes, and a device
// behind that proxy.
type remoteRig struct {
	i      *Instance
	device *remotetest.Device
	target string // where the device really is

	logMu sync.Mutex
	logs  strings.Builder

	mu       sync.Mutex // for the rest
	status   ipnstate.Status
	control  string
	whois    func(w http.ResponseWriter) // instead of the device
	onDial   func()                      // after the proxy was asked to connect
	connects []string

	sent atomic.Int64 // bytes that the proxy got for the device
}

func (r *remoteRig) set(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f()
}

func (r *remoteRig) log() string {
	r.logMu.Lock()
	defer r.logMu.Unlock()
	return r.logs.String()
}

func newRemoteRig(t *testing.T) *remoteRig {
	t.Helper()
	r := &remoteRig{
		device:  &remotetest.Device{Node: tv, Name: "living-room-tv", Class: "owner", Code: "123456", Script: map[string][]remotetest.Reply{}},
		status:  ipnstate.Status{BackendState: "Running", HaveNodeKey: true, Self: &ipnstate.PeerStatus{ID: "nSELF"}},
		control: "https://one.example",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		r.set(func() { json.NewEncoder(w).Encode(r.status) })
	})
	mux.HandleFunc("/localapi/v0/prefs", func(w http.ResponseWriter, _ *http.Request) {
		r.set(func() { json.NewEncoder(w).Encode(map[string]any{"ControlURL": r.control}) })
	})
	mux.HandleFunc("/localapi/v0/whois", func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.whois != nil {
			r.whois(w)
			return
		}
		if req.FormValue("addr") != "100.64.0.7" {
			http.Error(w, "no match", http.StatusNotFound)
			return
		}
		belongsTo(tv)(w)
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	target := httptest.NewServer(r.device)
	t.Cleanup(target.Close)
	r.target = target.Listener.Addr().String()

	cfg := &Config{Root: t.TempDir(), OnChange: func() {}}
	cfg.Logf = func(format string, a ...any) {
		r.logMu.Lock()
		defer r.logMu.Unlock()
		fmt.Fprintf(&r.logs, format+"\n", a...)
	}
	acc := account.Account{ID: "0123456789ab"}
	if err := os.MkdirAll(cfg.Dir(acc.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	i, err := New(cfg, acc)
	if err != nil {
		t.Fatal(err)
	}
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", api.Listener.Addr().String())
	}
	i.view.Process, i.view.State, i.view.PID = protocol.ProcessRunning, "Running", 1
	i.view.SocksAddr = r.proxy(t, target.Listener.Addr().String())
	i.view.Peers = []protocol.Node{
		{ID: "nOTHER", IPs: []string{"100.64.0.9"}},
		{ID: tv, IPs: []string{"fd7a:115c:a1e0::7", "100.64.0.7"}},
	}
	r.i = i
	return r
}

func belongsTo(node string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		json.NewEncoder(w).Encode(map[string]any{"Node": map[string]string{"StableID": node}})
	}
}

// proxy is a SOCKS5 proxy that connects whatever it is asked for to target, as
// tailscaled's would also do outside the tailnet. It returns its address.
func (r *remoteRig) proxy(t *testing.T, target string) string {
	t.Helper()
	f := newSocksFake(t, &socksFake{})
	f.connect = func(asked string) (net.Conn, error) {
		out, err := net.Dial("tcp", target)
		if err != nil {
			return nil, err
		}
		r.set(func() { r.connects = append(r.connects, "CONNECT "+asked) })
		return countingConn{out, &r.sent}, nil
	}
	f.onConnect = func() {
		r.set(func() {
			if r.onDial != nil {
				r.onDial()
			}
		})
	}
	return f.Addr
}

// countingConn counts what is sent to the device.
type countingConn struct {
	net.Conn
	n *atomic.Int64
}

func (c countingConn) Write(b []byte) (int, error) {
	c.n.Add(int64(len(b)))
	return c.Conn.Write(b)
}

type counter struct{ n *atomic.Int64 }

func (c counter) Write(b []byte) (int, error) {
	c.n.Add(int64(len(b)))
	return len(b), nil
}

func (r *remoteRig) pair(t *testing.T) {
	t.Helper()
	r.device.Show("123456")
	got := r.i.RemotePair(t.Context(), protocol.RemotePairParams{Node: tv, Code: "123456"})
	if got.Refused != nil || got.Device == nil || got.Device.Node != tv || got.Device.Class != "owner" || got.Device.Since == 0 || got.Device.Until != 0 {
		t.Fatalf("pairing: %+v, %+v", got.Device, got.Refused)
	}
	r.device.Requests()
	r.set(func() { r.connects = nil })
	r.sent.Store(0)
}

func refusedWith(t *testing.T, what string, got *protocol.RemoteRefusal, code string) {
	t.Helper()
	if got == nil || got.Code != code {
		t.Errorf("%s: got %+v, want %s", what, got, code)
	}
}

func TestRemotePairings(t *testing.T) {
	r := newRemoteRig(t)
	r.i.op.Lock() // an operation such as a login does not stop it
	if p := r.i.RemoteProbe(t.Context(), tv); p.Refused != nil || !p.Pairing || p.Name != "living-room-tv" {
		t.Fatalf("probe: %+v", p)
	}
	r.set(func() {
		if len(r.connects) != 1 || r.connects[0] != "CONNECT 100.64.0.7:28115" {
			t.Errorf("the proxy was asked for %q", r.connects)
		}
	})
	got := r.i.RemotePair(t.Context(), protocol.RemotePairParams{Node: tv, Code: "000000"})
	refusedWith(t, "a wrong code", got.Refused, protocol.RemoteWrong)
	if got.AttemptsLeft == nil || *got.AttemptsLeft != 4 {
		t.Errorf("attempts left: %v", got.AttemptsLeft)
	}
	r.pair(t)
	r.i.op.Unlock()
	if l := r.i.RemoteList(); len(l.Devices) != 1 || l.Devices[0].Name != "living-room-tv" || r.i.View().RemotePaired != 1 {
		t.Errorf("the list: %+v", l)
	}
	b, err := json.Marshal([]any{r.i.View(), r.i.RemoteList()})
	log := strings.ReplaceAll(r.log(), r.i.acc.ID, "") // the code is also a part of this ID
	if err != nil || strings.Contains(string(b)+log, remotetest.Token) || strings.Contains(log, "123456") {
		t.Errorf("a secret is in the snapshot, the list or the log: %v", err)
	}

	// The token is deleted whatever the device says, and it is not hidden if
	// the device was not told.
	r.device.Do(func(d *remotetest.Device) { d.Script["POST /v1/unpair"] = []remotetest.Reply{{}} })
	f, err := r.i.RemoteForget(t.Context(), tv)
	if refusedWith(t, "no answer", f.Unconfirmed, protocol.RemoteUnreachable); err != nil || !f.Unconfirmed.Unknown {
		t.Errorf("forget: %+v, %v", f.Unconfirmed, err)
	}
	if got := r.device.Requests(); len(got) != 1 || r.i.View().RemotePaired != 0 {
		t.Errorf("asked %q, and %d are left", got, r.i.View().RemotePaired)
	}
	r.pair(t)
	if f, err := r.i.RemoteForget(t.Context(), tv); err != nil || f.Unconfirmed != nil || r.i.View().RemotePaired != 0 {
		t.Errorf("forget: %+v, %v", f, err)
	}
	r.device.Do(func(d *remotetest.Device) {
		if d.Paired {
			t.Error("the device still has the pairing")
		}
	})

	// Also without a connection.
	r.pair(t)
	r.set(func() { r.status.BackendState = "Stopped" })
	f, err = r.i.RemoteForget(t.Context(), tv)
	if refusedWith(t, "not connected", f.Unconfirmed, protocol.RemoteNotConnected); err != nil || r.i.View().RemotePaired != 0 || r.device.Requests() != nil {
		t.Errorf("forget: %v", err)
	}
}

// The proxy would also connect outside the tailnet. If the address is not
// certainly the paired device's, not one byte goes through it.
func TestRemoteSendsNothingToAnotherAddress(t *testing.T) {
	notFound := func(w http.ResponseWriter) { http.Error(w, "no match", http.StatusNotFound) }
	broken := func(w http.ResponseWriter) { http.Error(w, "broken", http.StatusInternalServerError) }
	for _, c := range []struct {
		what   string
		change func(r *remoteRig) // with r.mu
		code   string
	}{
		{"nobody's", func(r *remoteRig) { r.whois = notFound }, protocol.RemoteMoved},
		{"another device's", func(r *remoteRig) { r.whois = belongsTo("nOTHER") }, protocol.RemoteMoved},
		{"not known", func(r *remoteRig) { r.whois = broken }, protocol.RemoteNotConnected},
		{"disconnected", func(r *remoteRig) { r.status.BackendState = "Stopped" }, protocol.RemoteNotConnected},
		{"no identity", func(r *remoteRig) { r.status.Self = nil }, protocol.RemoteNotConnected},
	} {
		for _, after := range []bool{false, true} {
			r := newRemoteRig(t)
			r.pair(t)
			if after {
				r.set(func() { r.onDial = func() { c.change(r) } })
			} else {
				r.set(func() { c.change(r) })
			}
			f, err := r.i.RemoteForget(t.Context(), tv)
			if err != nil {
				t.Errorf("%s: %v", c.what, err)
			}
			refusedWith(t, c.what, f.Unconfirmed, c.code)
			if f.Unconfirmed != nil && f.Unconfirmed.Unknown {
				t.Errorf("%s: nothing was sent, so nothing is unknown", c.what)
			}
			r.set(func() {
				if connected := len(r.connects) > 0; connected != after {
					t.Errorf("%s, after connecting %v: the proxy was asked for %q", c.what, after, r.connects)
				}
			})
			if n := r.sent.Load(); n != 0 || r.device.Requests() != nil {
				t.Errorf("%s, after connecting %v: %d bytes went through the proxy", c.what, after, n)
			}
		}
	}
}

// There is no other way out than the account's own proxy. Here the device
// could also be reached directly, and through a proxy of the environment.
func TestRemoteOnlyUsesTheAccountsProxy(t *testing.T) {
	r := newRemoteRig(t)
	target := netip.MustParseAddrPort(r.target)
	r.i.cfg.RemotePort = target.Port()
	r.set(func() { r.whois = belongsTo(tv) })
	r.i.update(func(v *protocol.Account) { v.Peers[1].IPs = []string{target.Addr().String()} })
	r.pair(t)
	if got := r.i.RemoteStatus(t.Context(), tv); got.Refused != nil {
		t.Fatalf("through the proxy: %+v", got.Refused)
	}
	r.set(func() {
		if len(r.connects) != 1 || r.connects[0] != "CONNECT "+r.target {
			t.Errorf("the proxy was asked for %q", r.connects)
		}
	})
	r.device.Requests()

	proxy := r.i.View().SocksAddr
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(name, "http://"+proxy)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	r.i.update(func(v *protocol.Account) { v.SocksAddr = ln.Addr().String() })
	refusedWith(t, "without the proxy", r.i.RemoteStatus(t.Context(), tv).Refused, protocol.RemoteUnreachable)
	refusedWith(t, "without the proxy", r.i.RemoteProbe(t.Context(), tv).Refused, protocol.RemoteUnreachable)
	if got := r.device.Requests(); got != nil {
		t.Errorf("the device was asked another way: %q", got)
	}
}

// With another identity the IDs mean other devices.
func TestRemoteTokenStaysWithItsIdentity(t *testing.T) {
	for what, change := range map[string]func(r *remoteRig){
		"another device":         func(r *remoteRig) { r.status.Self.ID = "nNEWSELF" },
		"another control server": func(r *remoteRig) { r.control = "https://two.example" },
	} {
		r := newRemoteRig(t)
		r.pair(t)
		r.set(func() { change(r) })
		f, err := r.i.RemoteForget(t.Context(), tv)
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
		refusedWith(t, what, f.Unconfirmed, protocol.RemoteNotPaired)
		if r.sent.Load() != 0 || r.i.View().RemotePaired != 0 {
			t.Errorf("%s: %d bytes were sent, %d are left", what, r.sent.Load(), r.i.View().RemotePaired)
		}

		// Between the first check and the first byte.
		r = newRemoteRig(t)
		r.pair(t)
		r.set(func() { r.onDial = func() { change(r) } })
		f, _ = r.i.RemoteForget(t.Context(), tv)
		refusedWith(t, what, f.Unconfirmed, protocol.RemoteNotConnected)
		if r.sent.Load() != 0 {
			t.Errorf("%s: %d bytes were sent", what, r.sent.Load())
		}
	}
}

// The tokens are deleted as soon as tailscaled says so, without a request. A
// connection that is only away keeps them.
func TestRemotePairingsFollowTheLogin(t *testing.T) {
	for _, c := range []struct {
		what   string
		change func(r *remoteRig)
		left   int
	}{
		{"nothing", func(*remoteRig) {}, 1},
		{"disconnected", func(r *remoteRig) { r.status.BackendState = "Stopped" }, 1},
		{"starting", func(r *remoteRig) { r.status.BackendState, r.status.Self = "Starting", nil }, 1},
		{"the key has expired", func(r *remoteRig) { r.status.BackendState = "NeedsLogin" }, 1},
		{"logged out", func(r *remoteRig) { r.status.BackendState, r.status.HaveNodeKey = "NeedsLogin", false }, 0},
		{"logged in again", func(r *remoteRig) { r.status.Self.ID = "nNEWSELF" }, 0},
	} {
		r := newRemoteRig(t)
		r.pair(t)
		r.set(func() { c.change(r) })
		st, err := r.i.lc.Status(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		r.i.pairingsFollow(t.Context(), st)
		files, _ := filepath.Glob(filepath.Join(r.i.cfg.Dir(r.i.acc.ID), "remote", "*"))
		if n := r.i.View().RemotePaired; n != c.left || len(files) != c.left {
			t.Errorf("%s: %d pairings and the files %q, want %d", c.what, n, files, c.left)
		}
		if r.sent.Load() != 0 {
			t.Errorf("%s: a device was asked", c.what)
		}
	}
}

// A token that could not be kept is given back, and deleted here.
func TestRemotePairingIsGivenBack(t *testing.T) {
	r := newRemoteRig(t)
	dir := filepath.Join(r.i.cfg.Dir(r.i.acc.ID), "remote")
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // no folder can be there
		t.Fatal(err)
	}
	got := r.i.RemotePair(t.Context(), protocol.RemotePairParams{Node: tv, Code: "123456"})
	refusedWith(t, "not saved", got.Refused, protocol.RemoteNotStored)
	if got.Device != nil || got.Refused.Message == "" || strings.Contains(got.Refused.Message, remotetest.Token) {
		t.Errorf("got %+v", got.Refused)
	}
	if asked := r.device.Requests(); len(asked) != 2 || asked[1] != "POST /v1/unpair" {
		t.Errorf("asked %q", asked)
	}
}

// One that logs out while the device answers.
func TestRemoteLogoutDuringPairing(t *testing.T) {
	r := newRemoteRig(t)
	body, err := json.Marshal(map[string]any{"token": remotetest.Token, "class": "owner", "left": -1, "nodeId": tv})
	if err != nil {
		t.Fatal(err)
	}
	logsOut := remotetest.Reply{Status: http.StatusOK, Body: string(body)}
	r.device.Do(func(d *remotetest.Device) {
		d.Script["POST /v1/pair"] = []remotetest.Reply{logsOut}
		d.Asked = func(route string) {
			if route == "POST /v1/pair" {
				r.set(func() { r.status.BackendState, r.status.HaveNodeKey = "NeedsLogin", false })
			}
		}
	})
	got := r.i.RemotePair(t.Context(), protocol.RemotePairParams{Node: tv, Code: "123456"})
	refusedWith(t, "logged out meanwhile", got.Refused, protocol.RemoteNotStored)
	if !got.Refused.Unknown || r.i.View().RemotePaired != 0 {
		t.Errorf("got %+v, and %d pairings", got.Refused, r.i.View().RemotePaired)
	}
}

var _ remote.Tailnet = (*remoteTailnet)(nil)

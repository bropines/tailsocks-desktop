package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// localAPI is a LocalAPI on 127.0.0.1. All that could make a real tailscaled
// contact Tailscale, also with broken code, is only tested with this one.
type localAPI struct {
	addr string

	mu      sync.Mutex
	dialErr error
	dials   int
	asked   []string          // "METHOD path" of all that changes something
	bodies  map[string]string // the last one of each
	auth    []string          // Authorization headers
	fail    map[string]string // the answer, or "drop", for "METHOD path"
	st      ipnstate.Status
	prefs   ipn.Prefs
	profile ipn.LoginProfile
}

func newLocalAPI(t *testing.T) *localAPI {
	a := &localAPI{fail: map[string]string{}, bodies: map[string]string{}}
	s := httptest.NewServer(a)
	t.Cleanup(s.Close)
	a.addr = s.Listener.Addr().String()
	return a
}

func (a *localAPI) DialNode(ctx context.Context) (net.Conn, error) {
	a.mu.Lock()
	a.dials++
	err := a.dialErr
	a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", a.addr)
}

func (a *localAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path := strings.TrimPrefix(r.URL.Path, "/localapi/v0")
	what := r.Method + " " + path
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Header.Get("Authorization") != "" {
		a.auth = append(a.auth, what)
	}
	if r.Method != "GET" {
		a.asked = append(a.asked, what)
		a.bodies[what] = string(body)
	}
	switch fail := a.fail[what]; fail {
	case "":
	case "drop":
		panic(http.ErrAbortHandler)
	default:
		http.Error(w, fail, http.StatusInternalServerError)
		return
	}
	answer := func(v any) { json.NewEncoder(w).Encode(v) }
	switch what {
	case "GET /status":
		answer(a.st)
	case "GET /prefs", "PATCH /prefs":
		answer(a.prefs)
	case "GET /profiles/current":
		answer(a.profile)
	case "GET /profiles/":
		answer([]ipn.LoginProfile{a.profile})
	case "PUT /profiles/":
		w.WriteHeader(http.StatusCreated)
	case "GET /suggest-exit-node":
		answer(map[string]string{"ID": "nOnline"})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *localAPI) took() (asked []string, dials int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	asked, dials = a.asked, a.dials
	a.asked, a.dials = nil, 0
	return asked, dials
}

func (a *localAPI) wantAsked(t *testing.T, what string, want ...string) {
	t.Helper()
	if got, _ := a.took(); !slices.Equal(got, want) {
		t.Errorf("%s: tailscaled was asked for %q, want %q", what, got, want)
	}
}

func ownedTUN() *fakeTUN {
	return &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: working()}) }}
}

func newTestNode(t *testing.T) (*tunNode, *localAPI) {
	a := newLocalAPI(t)
	return newTUNNode(&tun{ownedTUN()}, a), a
}

func wantError(t *testing.T, what string, err error, code, text string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: it worked", what)
	} else if e := asError(err); e.Code != code || !strings.Contains(e.Message, text) {
		t.Errorf("%s: %+v, want the code %s and %q", what, e, code, text)
	}
}

// loggedIn has exit nodes of all kinds.
func (a *localAPI) loggedIn(server string) {
	peer := func(id string, offers, online bool) *ipnstate.PeerStatus {
		return &ipnstate.PeerStatus{ID: tailcfg.StableNodeID(id), DNSName: id + ".example.", ExitNodeOption: offers, Online: online}
	}
	a.st = ipnstate.Status{BackendState: "Running", HaveNodeKey: true, Peer: map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): peer("nOnline", true, true),
		key.NewNode().Public(): peer("nOffline", true, false),
		key.NewNode().Public(): peer("nPlain", false, true),
	}}
	a.prefs = ipn.Prefs{ControlURL: server, WantRunning: true}
	a.profile = ipn.LoginProfile{ID: "p1"}
}

// Right after TUN was turned on, its tailscaled may not answer yet. The wait
// only reads, and a change is still made once.
func TestTUNNodeWaitsForTailscaled(t *testing.T) {
	n, a := newTestNode(t)
	a.loggedIn("http://home.lan")
	if n.wait != tunReadyLimit {
		t.Errorf("it waits for %v", n.wait)
	}
	a.dialErr = fs.ErrNotExist
	time.AfterFunc(350*time.Millisecond, func() {
		a.mu.Lock()
		a.dialErr = nil
		a.mu.Unlock()
	})
	off := false
	if err := n.connect(t.Context(), protocol.TUNConnectParams{Connected: &off}); err != nil {
		t.Errorf("it did not wait: %v", err)
	}
	a.wantAsked(t, "after the wait", "PATCH /prefs")

	// It ends, and nothing was asked for.
	a.dialErr, n.wait = fs.ErrNotExist, 300*time.Millisecond
	wantError(t, "it never answers", n.connect(t.Context(), protocol.TUNConnectParams{Connected: &off}), protocol.CodeTUNNoConnect, "cannot connect")
	if asked, dials := a.took(); len(asked) != 0 || dials < 2 {
		t.Errorf("it never answers: %q, %d dials", asked, dials)
	}
}

// Only the socket of TUN's tailscaled is used: never the official client's,
// its token, or the real one if the service is another one.
func TestTUNNodeSocket(t *testing.T) {
	a := newLocalAPI(t)
	a.dialErr = &net.OpError{Op: "dial", Err: fs.ErrNotExist}
	n := newTUNNode(&tun{ownedTUN()}, a)
	n.wait = 0
	if !n.lc.UseSocketOnly || !n.lc.OmitAuth || n.lc.Dial == nil || n.lc.Socket != tunDaemonSocket {
		// And not go on: such a client would ask the official app's files.
		t.Fatalf("the client may use something else: %+v", n.lc)
	}
	if tr, ok := n.lc.Transport.(*http.Transport); !ok || !tr.DisableKeepAlives || tr.Proxy != nil || tr.DialContext == nil {
		t.Error("the client keeps connections, or can use a proxy")
	}
	folder := func(path string) string { return path[:strings.LastIndexAny(path, `/\`)] } // also of a pipe
	if folder(tunDaemonSocket) != folder(tunSocket) || tunDaemonSocket == tunSocket {
		t.Errorf("%s is not where the service's socket is", tunDaemonSocket)
	}
	got := n.read(t.Context())
	if !strings.Contains(got.Problem, "cannot connect to TUN's tailscaled") || strings.Contains(got.Problem, "Failed to connect to local Tailscale daemon") {
		t.Errorf("the problem is %q", got.Problem)
	}
	if _, dials := a.took(); dials == 0 {
		t.Error("the host was not used")
	}
	wantError(t, "no socket", n.connect(t.Context(), protocol.TUNConnectParams{Connected: new(bool)}), protocol.CodeTUNNoConnect, "cannot connect")

	// Without connecting: broken code must not use this computer's real one.
	if h := nodeHost(ownedTUN(), nil); h != (noTUNNode{}) {
		t.Errorf("another service has the tailscaled %T", h)
	}
	if h := nodeHost(tunHost{}, nil); h != (tunHost{}) {
		t.Errorf("CONTROL: the real service has the tailscaled %T", h)
	}
	if newTUNNode(nil, a) != nil {
		t.Error("without the preview there is something that could connect")
	}

	// CONTROL: requests arrive, without the official client's token.
	a.dialErr = nil
	if got := n.read(t.Context()); got.Problem != "" {
		t.Errorf("the problem is %q", got.Problem)
	}
	if len(a.auth) != 0 {
		t.Errorf("an Authorization header in %q", a.auth)
	}
}

func tunNodeCalls() map[string]any {
	server, id := "http://127.0.0.1:1", ""
	return map[string]any{
		protocol.MethodTUNNode:     empty{},
		protocol.MethodTUNLogin:    protocol.TUNLoginParams{ControlURL: &server},
		protocol.MethodTUNConnect:  protocol.TUNConnectParams{Connected: new(bool)},
		protocol.MethodTUNExitNode: protocol.TUNExitNodeParams{ID: &id},
		protocol.MethodTUNLogout:   empty{},
	}
}

// If the preview is off, if this user is not certainly the owner, or if TUN
// does not run, nothing even connects to tailscaled.
func TestTUNNodeOwner(t *testing.T) {
	status := func(change func(s *tunservice.Status)) string {
		s := *working()
		change(&s)
		return says(tunservice.Response{Status: &s})
	}
	const on = "TAILSOCKS_TUN_PREVIEW=1"
	for name, c := range map[string]struct {
		environ, user, answer, code string
	}{
		"no preview":     {"TAILSOCKS_TUN_PREVIEW=0", "1000", status(func(*tunservice.Status) {}), protocol.CodeState},
		"another user":   {on, "1001", status(func(*tunservice.Status) {}), protocol.CodeTUNNotOwner},
		"a shorter ID":   {on, "100", status(func(*tunservice.Status) {}), protocol.CodeTUNNotOwner},
		"no owner":       {on, "1000", status(func(s *tunservice.Status) { s.Owner = "" }), protocol.CodeTUNNotOwner},
		"user not known": {on, "", status(func(*tunservice.Status) {}), protocol.CodeTUNNotOwner},
		"stopped":        {on, "1000", status(func(s *tunservice.Status) { s.State = "stopped" }), protocol.CodeTUNNotRunning},
		"waiting":        {on, "1000", status(func(s *tunservice.Status) { s.State = "waiting" }), protocol.CodeTUNNotRunning},
		"a new state":    {on, "1000", status(func(s *tunservice.Status) { s.State = "new" }), protocol.CodeTUNNotRunning},
		"no state":       {on, "1000", says(tunservice.Response{}), protocol.CodeTUNNotRunning},
		"hangs up":       {on, "1000", "", protocol.CodeTUNNoConnect},
	} {
		t.Run(name, func(t *testing.T) {
			a := newLocalAPI(t)
			f := &fakeTUN{user: c.user, answer: func(tunservice.Request) string { return c.answer }}
			client := startTUNNode(t, t.TempDir(), f, a, c.environ)
			for method, params := range tunNodeCalls() {
				client.wantCode(c.code, method, params)
			}
			if asked, dials := a.took(); dials != 0 {
				t.Errorf("%d connections to tailscaled, %q", dials, asked)
			}
		})
	}

	// CONTROL: for the owner all of them connect.
	a := newLocalAPI(t)
	a.loggedIn("http://127.0.0.1:1")
	client := startTUNNode(t, t.TempDir(), ownedTUN(), a, on)
	for method, params := range tunNodeCalls() {
		client.call(method, params, nil)
		if _, dials := a.took(); dials == 0 {
			t.Errorf("%s: no connection", method)
		}
	}
}

func startTUNNode(t *testing.T, root string, f TUNHost, a TUNNodeHost, environ string) *conn {
	t.Helper()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var err error
	l.s, err = New(Options{
		Root: root, Tailscaled: tailscaled(t), Version: "test", Logf: l.log.logf, Env: []string{"TS_DISABLE_PORTMAPPER=1"},
		Environ: []string{environ}, TUN: f, TUNNode: a,
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() {
		if strings.Contains(l.log.String(), testKey) {
			t.Error("the key is in the layer's log")
		}
		l.close(t)
	})
	return connect(t, root)
}

// A login always names its server, and never one that the profile does not
// have. Nothing here is a real tailscaled: one of the servers is Tailscale's.
func TestTUNLoginServer(t *testing.T) {
	n, a := newTestNode(t)
	a.st = ipnstate.Status{BackendState: "NeedsLogin"}
	for name, server := range map[string]*string{
		"missing": nil, "empty": new(""), "a name": new("Tailscale"), "no scheme": new("headscale.lan"),
		"another scheme": new("ftp://headscale.lan"), "no host": new("http://"),
	} {
		wantError(t, name, n.login(t.Context(), protocol.TUNLoginParams{ControlURL: server}), protocol.CodeBadRequest, "")
		if asked, dials := a.took(); dials != 0 {
			t.Errorf("%s: tailscaled was asked for %q", name, asked)
		}
	}
	sent := func() (o ipn.Options) {
		t.Helper()
		if err := json.Unmarshal([]byte(a.bodies["POST /start"]), &o); err != nil || o.UpdatePrefs == nil {
			t.Fatalf("%v: %s", err, a.bodies["POST /start"])
		}
		return o
	}
	for server, want := range map[string]string{
		protocol.TUNTailscale: ipn.DefaultControlURL, "http://headscale:8080": "http://headscale:8080",
		"http://100.64.0.5": "http://100.64.0.5", "http://nas.local": "http://nas.local", "https://h.example.com": "https://h.example.com",
	} {
		if err := n.login(t.Context(), protocol.TUNLoginParams{ControlURL: &server}); err != nil {
			t.Errorf("%s: %v", server, err)
		}
		a.wantAsked(t, server, "POST /start", "POST /login-interactive")
		p := sent().UpdatePrefs
		if p.ControlURL != want || !p.WantRunning || p.LoggedOut || p.RouteAll || p.ForceDaemon != (runtime.GOOS == "windows") {
			t.Errorf("%s: the prefs are %+v", server, p)
		}
	}

	// There is a profile, or only a key of one.
	const home = "http://headscale.lan:8080"
	for _, c := range []struct {
		name, profile, has, login string
		key, ok                   bool
	}{
		{"the same one", "p1", home, home, true, true},
		{"the same one with a slash", "p1", home, home + "/", true, true},
		{"the old name of Tailscale's", "p1", "https://login.tailscale.com", protocol.TUNTailscale, true, true},
		{"none means Tailscale's", "p1", "", protocol.TUNTailscale, true, true},
		{"Tailscale's instead", "p1", home, protocol.TUNTailscale, true, false},
		{"another one instead of Tailscale's", "p1", "", home, true, false},
		{"another one", "p1", home, "http://other.lan", false, false},
		{"another one, not saved yet", "", home, "http://other.lan", true, false},
		{"another one, during the first login", "", home, "http://other.lan", false, true},
	} {
		a.profile = ipn.LoginProfile{ID: ipn.ProfileID(c.profile)}
		a.prefs = ipn.Prefs{ControlURL: c.has, Hostname: "kept", RouteAll: true}
		a.st = ipnstate.Status{BackendState: "NeedsLogin", HaveNodeKey: c.key}
		err := n.login(t.Context(), protocol.TUNLoginParams{ControlURL: &c.login})
		if !c.ok {
			wantError(t, c.name, err, protocol.CodeState, "Log out first")
			a.wantAsked(t, c.name)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		a.wantAsked(t, c.name, "POST /start", "POST /login-interactive")
		if p := sent().UpdatePrefs; p.Hostname != "kept" || p.RouteAll != (c.profile != "") {
			t.Errorf("%s: the other settings changed: %+v", c.name, p)
		}
	}

	a.st = ipnstate.Status{BackendState: "Running", HaveNodeKey: true}
	server := home
	a.prefs.ControlURL = server
	wantError(t, "already connected", n.login(t.Context(), protocol.TUNLoginParams{ControlURL: &server}), protocol.CodeState, "needs no login")
	a.wantAsked(t, "already connected")
	another := "http://another.lan"
	wantError(t, "connected to another server", n.login(t.Context(), protocol.TUNLoginParams{ControlURL: &another}), protocol.CodeState, "Log out first")
	a.wantAsked(t, "connected to another server")
}

const testKey = "tskey-auth-kSecretOfThisTest11CNTRL-abcdefgh"

// The key only goes to tailscaled. Whatever that answers, the key is in no
// error, no status and, see startTUNNode, not in the layer's log.
func TestTUNLoginKey(t *testing.T) {
	// One without a known form too, like Headscale's old ones.
	for _, secret := range []string{testKey, "0123456789abcdef-secret"} {
		a := newLocalAPI(t)
		a.st = ipnstate.Status{BackendState: "NeedsLogin", Health: []string{"register: the key " + testKey + " is not valid"}}
		a.fail["POST /start"] = "the key " + secret + " is not valid"
		client := startTUNNode(t, t.TempDir(), ownedTUN(), a, "TAILSOCKS_TUN_PREVIEW=1")
		server := "http://127.0.0.1:1"
		login := protocol.TUNLoginParams{ControlURL: &server, AuthKey: secret}
		if msg := client.wantCode(protocol.CodeFailed, protocol.MethodTUNLogin, login); !strings.Contains(msg, "is not valid") {
			t.Errorf("the reason is lost: %q", msg)
		}
		if !strings.Contains(a.bodies["POST /start"], secret) {
			t.Error("CONTROL: the key did not arrive")
		}
		var node protocol.TUNNode
		client.must(protocol.MethodTUNNode, empty{}, &node)
		if node.Health == nil || len(*node.Health) != 1 || !strings.Contains((*node.Health)[0], "is not valid") {
			t.Errorf("the warnings are %v", node.Health)
		}
		a.fail["GET /prefs"] = "about " + testKey
		client.must(protocol.MethodTUNNode, empty{}, &node)
		if !strings.Contains(node.Problem, "about") {
			t.Errorf("the problem is %q", node.Problem)
		}
		if raw := client.raw.String(); strings.Contains(raw, secret) || strings.Contains(raw, testKey) {
			t.Errorf("the key was sent back: %s", raw)
		}
	}
}

// Without a profile and without a server that a login has set, connecting
// would go to Tailscale. A logout that was cut short is finished instead.
func TestTUNConnect(t *testing.T) {
	n, a := newTestNode(t)
	yes, no := true, false
	wantError(t, "nothing", n.connect(t.Context(), protocol.TUNConnectParams{}), protocol.CodeBadRequest, "missing")
	a.st = ipnstate.Status{BackendState: "NeedsLogin"}
	wantError(t, "no server", n.connect(t.Context(), protocol.TUNConnectParams{Connected: &yes}), protocol.CodeState, "log in first")
	a.fail["GET /profiles/current"] = "its words"
	wantError(t, "not known", n.connect(t.Context(), protocol.TUNConnectParams{Connected: &yes}), protocol.CodeFailed, "its words")
	a.wantAsked(t, "refused")
	delete(a.fail, "GET /profiles/current")

	a.loggedIn("")
	a.st.BackendState, a.prefs.LoggedOut = "Stopped", true
	wantError(t, "cut short", n.connect(t.Context(), protocol.TUNConnectParams{Connected: &yes}), protocol.CodeState, "log in again")
	a.wantAsked(t, "cut short", "DELETE /profiles/p1")

	for _, c := range []struct {
		name string
		to   *bool
		set  func()
	}{
		{"disconnect without a login", &no, func() { a.prefs, a.profile = ipn.Prefs{}, ipn.LoginProfile{} }},
		{"during a login", &yes, func() { a.prefs, a.profile = ipn.Prefs{ControlURL: ipn.DefaultControlURL}, ipn.LoginProfile{} }},
		{"with a profile", &yes, func() { a.loggedIn("") }},
	} {
		c.set()
		if err := n.connect(t.Context(), protocol.TUNConnectParams{Connected: c.to}); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		a.wantAsked(t, c.name, "PATCH /prefs")
		var mp ipn.MaskedPrefs
		if err := json.Unmarshal([]byte(a.bodies["PATCH /prefs"]), &mp); err != nil || !mp.WantRunningSet || mp.WantRunning != *c.to || mp.ExitNodeIDSet {
			t.Errorf("%s: %v, %+v", c.name, err, mp)
		}
	}
}

// Only a node that can be used now can be selected, and only after the login.
// None can always be selected.
func TestTUNExitNode(t *testing.T) {
	n, a := newTestNode(t)
	try := func(id *string, lan *bool) error {
		return n.exitNode(t.Context(), protocol.TUNExitNodeParams{ID: id, AllowLAN: lan})
	}
	wantError(t, "nothing", try(nil, nil), protocol.CodeBadRequest, "nothing to change")
	online, none, yes := "nOnline", "", true
	for _, c := range []struct {
		name, id, text string
		set            func()
	}{
		{"offline", "nOffline", "is offline now", nil},
		{"not offered", "nPlain", "not offered", nil},
		{"gone", "nGone", "not in the network", nil},
		{"before the login", online, "log in first", func() { a.profile = ipn.LoginProfile{} }},
		{"not connected", online, "not connected", func() { a.st.BackendState = "Stopped" }},
		{"needs a new login", online, "not connected", func() { a.st.BackendState = "NeedsLogin" }},
	} {
		a.loggedIn("")
		if c.set != nil {
			c.set()
		}
		wantError(t, c.name, try(&c.id, &yes), protocol.CodeState, c.text)
		a.wantAsked(t, c.name)
	}
	a.loggedIn("")
	a.profile = ipn.LoginProfile{}
	wantError(t, "the local network before the login", try(nil, &yes), protocol.CodeState, "log in first")
	a.wantAsked(t, "the local network before the login")

	for _, c := range []struct {
		name       string
		id         *string
		lan        *bool
		idSet, set bool
	}{
		{"none, before the login", &none, nil, true, false},
		{"one", &online, nil, true, false},
		{"one with the local network", &online, &yes, true, true},
		{"only the local network", nil, &yes, false, true},
	} {
		if c.name != "none, before the login" {
			a.loggedIn("")
		}
		if err := try(c.id, c.lan); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		a.wantAsked(t, c.name, "PATCH /prefs")
		var mp ipn.MaskedPrefs
		if err := json.Unmarshal([]byte(a.bodies["PATCH /prefs"]), &mp); err != nil {
			t.Fatal(err)
		}
		if mp.ExitNodeIDSet != c.idSet || mp.ExitNodeIPSet != c.idSet || mp.AutoExitNodeSet || // see selectExitNode

			c.id != nil && string(mp.ExitNodeID) != *c.id ||
			mp.ExitNodeAllowLANAccessSet != c.set || mp.ExitNodeAllowLANAccess != c.set || mp.WantRunningSet {
			t.Errorf("%s: %+v", c.name, mp)
		}
	}

	// tailscaled ends instead of using an exit node without the block, and
	// then it is not known what happened.
	a.loggedIn("")
	a.fail["PATCH /prefs"] = "drop"
	wantError(t, "it ended", try(&online, nil), protocol.CodeTUNUnclear, "")
}

func TestTUNLogout(t *testing.T) {
	for _, c := range []struct {
		name        string
		set         func(a *localAPI)
		asked       []string
		unconfirmed string
		code, text  string
	}{
		{"confirmed", func(*localAPI) {}, []string{"POST /logout"}, "", "", ""},
		{"not confirmed", func(a *localAPI) { a.fail["POST /logout"] = "its words" },
			[]string{"POST /logout", "DELETE /profiles/p1"}, "its words", "", ""},
		{"not confirmed and not deleted", func(a *localAPI) {
			a.fail["POST /logout"], a.fail["DELETE /profiles/p1"] = "its words", "no space"
		}, []string{"POST /logout", "DELETE /profiles/p1"}, "", protocol.CodeFailed, "log out again"},
		{"not saved yet", func(a *localAPI) {
			a.profile, a.fail["POST /logout"] = ipn.LoginProfile{}, "its words"
		}, []string{"POST /logout", "PUT /profiles/"}, "its words", "", ""},
		{"a profile without a key", func(a *localAPI) { a.st.HaveNodeKey = false }, []string{"DELETE /profiles/p1"}, "", "", ""},
		{"logged out", func(a *localAPI) { a.st.HaveNodeKey, a.profile = false, ipn.LoginProfile{} }, nil, "", protocol.CodeState, "already"},
		{"not known", func(a *localAPI) { a.fail["GET /profiles/current"] = "its words" }, nil, "", protocol.CodeFailed, "its words"},
	} {
		n, a := newTestNode(t)
		a.loggedIn("")
		c.set(a)
		unconfirmed, err := n.logout(t.Context())
		if c.code != "" {
			wantError(t, c.name, err, c.code, c.text)
		} else if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if (unconfirmed == "") != (c.unconfirmed == "") || !strings.Contains(unconfirmed, c.unconfirmed) {
			t.Errorf("%s: unconfirmed is %q", c.name, unconfirmed)
		}
		a.wantAsked(t, c.name, c.asked...)
	}
}

// What cannot be read is unknown, never "none", empty or "no".
func TestTUNNodeUnknown(t *testing.T) {
	n, a := newTestNode(t)
	a.loggedIn("")
	a.prefs.ExitNodeID = "nOnline"
	all := n.read(t.Context())
	if all.Problem != "" || all.State != "Running" || all.Profile != "saved" || all.ControlURL == nil || *all.ControlURL != "" ||
		all.Health == nil || all.Exit.AllowLAN == nil || *all.Exit.AllowLAN {
		t.Errorf("CONTROL: %+v", all)
	}
	if want := []protocol.TUNExitNode{
		{ID: "nOffline", Name: "nOffline.example"}, {ID: "nOnline", Name: "nOnline.example", Online: true, Suggested: true},
	}; all.ExitNodes == nil || !reflect.DeepEqual(*all.ExitNodes, want) {
		t.Errorf("the exit nodes are %+v", all.ExitNodes)
	}
	for _, c := range []struct {
		fail string
		ok   func(v protocol.TUNNode) bool
	}{
		{"GET /status", func(v protocol.TUNNode) bool {
			return v.State == "" && v.ExitNodes == nil && v.Health == nil && v.Self == nil &&
				v.Exit.Status == "selected" && v.Exit.Peer == "unknown" && v.Profile == "saved"
		}},
		{"GET /prefs", func(v protocol.TUNNode) bool {
			return v.Exit == (protocol.TUNExit{Status: "unknown"}) && v.ControlURL == nil && v.State == "Running" && v.ExitNodes != nil
		}},
		{"GET /profiles/current", func(v protocol.TUNNode) bool { return v.Profile == "unknown" && v.Exit.Status == "selected" }},
		{"GET /suggest-exit-node", func(v protocol.TUNNode) bool {
			return v.Problem == "its words" && v.ExitNodes != nil && !(*v.ExitNodes)[1].Suggested
		}},
	} {
		a.fail = map[string]string{c.fail: "its words"}
		got := n.read(t.Context())
		if c.fail == "GET /suggest-exit-node" {
			if got.Problem != "" {
				t.Errorf("%s: %q", c.fail, got.Problem)
			}
			got.Problem = "its words"
		}
		if !strings.Contains(got.Problem, "its words") || !c.ok(got) {
			t.Errorf("%s: %+v", c.fail, got)
		}
	}
	a.fail = map[string]string{}

	for name, c := range map[string]struct {
		set  func()
		want protocol.TUNExit
	}{
		"none":        {func() {}, protocol.TUNExit{Status: "none"}},
		"online":      {func() { a.prefs.ExitNodeID = "nOnline" }, protocol.TUNExit{Status: "selected", ID: "nOnline", Name: "nOnline.example", Peer: "online"}},
		"offline":     {func() { a.prefs.ExitNodeID = "nOffline" }, protocol.TUNExit{Status: "selected", ID: "nOffline", Name: "nOffline.example", Peer: "offline"}},
		"not offered": {func() { a.prefs.ExitNodeID = "nPlain" }, protocol.TUNExit{Status: "selected", ID: "nPlain", Name: "nPlain.example", Peer: "gone"}},
		"gone":        {func() { a.prefs.ExitNodeID = "nGone" }, protocol.TUNExit{Status: "selected", ID: "nGone", Peer: "gone"}},
		"automatic":   {func() { a.prefs.AutoExitNode = "any" }, protocol.TUNExit{Status: "selected", Peer: "unknown"}},
		"not connected": {func() { a.prefs.ExitNodeID, a.st.BackendState = "nOnline", "Stopped" },
			protocol.TUNExit{Status: "selected", ID: "nOnline", Peer: "unknown"}},
	} {
		a.loggedIn("")
		c.set()
		got := n.read(t.Context())
		if got.Exit.AllowLAN = nil; got.Exit != c.want {
			t.Errorf("%s: %+v, want %+v", name, got.Exit, c.want)
		}
		if (got.ExitNodes != nil) != (a.st.BackendState == "Running") {
			t.Errorf("%s: the exit nodes are %v", name, got.ExitNodes)
		}
	}

	// Before the login no server is chosen, which is not Tailscale's.
	a.st, a.prefs, a.profile = ipnstate.Status{BackendState: "NeedsLogin"}, ipn.Prefs{}, ipn.LoginProfile{}
	if got := n.read(t.Context()); got.ControlURL != nil || got.Profile != "none" || got.ExitNodes != nil {
		t.Errorf("before the login: %+v", got)
	}
}

// accountNode is the tailscaled of an account, with userspace networking. It
// stands in for TUN's: no test may start one with TUN.
type accountNode struct{ root, id string }

func (a *accountNode) DialNode(ctx context.Context) (net.Conn, error) {
	if a.id == "" {
		return nil, errors.New("there is no account yet")
	}
	path, err := ipc.Path(a.root, a.id)
	if err != nil {
		return nil, err
	}
	return ipc.Dial(ctx, path)
}

func TestTUNNodeRealTailscaled(t *testing.T) {
	ctl, controlURL := control(t)
	ctl.RequireAuth = true
	_, otherURL := control(t)
	root := tempRoot(t)
	folder, err := Folder(root)
	if err != nil {
		t.Fatal(err)
	}
	host := &accountNode{root: folder}
	c := startTUNNode(t, root, ownedTUN(), host, "TAILSOCKS_TUN_PREVIEW=1")
	acc := c.add("stands in for TUN", controlURL)
	c.start(acc.ID)
	host.id = acc.ID

	var last protocol.TUNNode
	until := func(what string, ok func(v protocol.TUNNode) bool) protocol.TUNNode {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			last = protocol.TUNNode{}
			c.must(protocol.MethodTUNNode, empty{}, &last)
			if ok(last) {
				return last
			}
			if time.Now().After(end) {
				t.Fatalf("%s: never came: %+v", what, last)
			}
		}
	}
	v := until("needs a login", func(v protocol.TUNNode) bool { return v.State == "NeedsLogin" })
	if v.Profile != "none" || v.ControlURL != nil || v.Exit.Status != "none" || v.ExitNodes != nil || v.Problem != "" {
		t.Errorf("before the login: %+v", v)
	}
	exit, none := fakeNode(t, ctl, "exit.example.ts.net.", offersExit), ""
	c.wantCode(protocol.CodeState, protocol.MethodTUNExitNode, protocol.TUNExitNodeParams{ID: &exit})
	if v = until("still none", func(v protocol.TUNNode) bool { return true }); v.Exit.Status != "none" {
		t.Errorf("before the login an exit node was selected: %+v", v.Exit)
	}

	// The second login gets another link, and the first one is then old.
	login := protocol.TUNLoginParams{ControlURL: &controlURL}
	c.must(protocol.MethodTUNLogin, login, nil)
	link := until("a link", func(v protocol.TUNNode) bool { return v.LoginURL != "" }).LoginURL
	if !strings.HasPrefix(link, controlURL) {
		t.Errorf("the link %s is not of %s", link, controlURL)
	}
	c.must(protocol.MethodTUNLogin, login, nil)
	link = until("another link", func(v protocol.TUNNode) bool { return v.LoginURL != "" && v.LoginURL != link }).LoginURL
	if !ctl.CompleteAuth(link) {
		t.Fatalf("the control server does not know %s", link)
	}
	v = until("connected with an exit node", func(v protocol.TUNNode) bool {
		return v.State == "Running" && v.Self != nil && v.Profile == "saved" && v.ExitNodes != nil && len(*v.ExitNodes) == 1
	})
	if v.LoginURL != "" || *v.ControlURL != controlURL || v.User == "" || len(v.Self.IPs) == 0 || (*v.ExitNodes)[0].ID != exit {
		t.Errorf("after the login: %+v", v)
	}
	c.wantCode(protocol.CodeState, protocol.MethodTUNLogin, protocol.TUNLoginParams{ControlURL: &otherURL})

	// An exit node with the local network, offline, gone, and none.
	c.must(protocol.MethodTUNExitNode, protocol.TUNExitNodeParams{ID: &exit, AllowLAN: new(true)}, nil)
	until("the exit node", func(v protocol.TUNNode) bool {
		return v.Exit.ID == exit && v.Exit.Peer == "online" && *v.Exit.AllowLAN
	})
	changeNode(t, ctl, exit, func(n *tailcfg.Node) { n.Online = new(false) })
	until("it is offline", func(v protocol.TUNNode) bool { return v.Exit.ID == exit && v.Exit.Peer == "offline" })
	c.wantCode(protocol.CodeState, protocol.MethodTUNExitNode, protocol.TUNExitNodeParams{ID: &exit})
	c.must(protocol.MethodTUNExitNode, protocol.TUNExitNodeParams{ID: &none}, nil)
	until("no exit node", func(v protocol.TUNNode) bool { return v.Exit.Status == "none" && *v.Exit.AllowLAN })

	for _, on := range []bool{false, true} {
		c.must(protocol.MethodTUNConnect, protocol.TUNConnectParams{Connected: &on}, nil)
		until(fmt.Sprintf("connected %v", on), func(v protocol.TUNNode) bool { return (v.State == "Running") == on })
	}

	// After the logout the exit node, the server and the profile are gone.
	changeNode(t, ctl, exit, func(n *tailcfg.Node) { n.Online = new(true) })
	until("it is online", func(v protocol.TUNNode) bool {
		return v.ExitNodes != nil && len(*v.ExitNodes) == 1 && (*v.ExitNodes)[0].Online
	})
	c.must(protocol.MethodTUNExitNode, protocol.TUNExitNodeParams{ID: &exit}, nil)
	var out protocol.LogoutResult
	c.must(protocol.MethodTUNLogout, empty{}, &out)
	v = until("logged out", func(v protocol.TUNNode) bool { return v.State == "NeedsLogin" })
	if out.Unconfirmed != "" || v.Profile != "none" || v.ControlURL != nil || v.Exit.Status != "none" || v.Self != nil {
		t.Errorf("after the logout (%q): %+v", out.Unconfirmed, v)
	}
	c.wantCode(protocol.CodeState, protocol.MethodTUNLogout, empty{})
	// Now another server may be chosen.
	c.must(protocol.MethodTUNLogin, protocol.TUNLoginParams{ControlURL: &otherURL, AuthKey: testKey}, nil)
	v = until("logged in to the other server", func(v protocol.TUNNode) bool { return v.State == "Running" && v.Profile == "saved" })
	if *v.ControlURL != otherURL {
		t.Errorf("the server is %q", *v.ControlURL)
	}
	if strings.Contains(c.raw.String(), testKey) {
		t.Error("the key was sent back")
	}
}

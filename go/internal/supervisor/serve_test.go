package supervisor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/types/views"
)

const servePC = "pc.example.ts.net"

// fakeServe is a tailscaled with a serve config, and with Tailscale's rules
// for HTTPS and Funnel.
type fakeServe struct {
	i      *Instance
	mux    *http.ServeMux
	mu     sync.Mutex // for the rest
	status ipnstate.Status
	prefs  ipn.Prefs
	config string // JSON
	writes int
	// before runs before a write, as if another program was faster.
	before func()
	refuse string // the answer to a write
	// refusePrefs is the answer to a change of the settings.
	refusePrefs string
	edits       int // of the settings
}

func newFakeServe(t *testing.T, config string) *fakeServe {
	t.Helper()
	f := &fakeServe{config: config, status: ipnstate.Status{
		BackendState: "Running", CertDomains: []string{servePC},
		Self: &ipnstate.PeerStatus{DNSName: servePC + ".", CapMap: tailcfg.NodeCapMap{
			nodecap.HTTPS: nil, nodecap.Funnel: nil, nodecap.FileSharing: nil,
			nodecap.FunnelPorts + "?ports=443,8443": nil,
		}},
	}}
	etag := func() string {
		sum := sha256.Sum256([]byte(f.config))
		return hex.EncodeToString(sum[:])
	}
	mux := http.NewServeMux()
	f.mux = mux
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		json.NewEncoder(w).Encode(f.status)
	})
	mux.HandleFunc("/localapi/v0/prefs", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method == http.MethodPatch {
			if f.refusePrefs != "" {
				http.Error(w, f.refusePrefs, http.StatusBadRequest)
				return
			}
			var mp ipn.MaskedPrefs
			if err := json.NewDecoder(r.Body).Decode(&mp); err != nil || !mp.AdvertiseServicesSet {
				t.Errorf("another setting was changed: %v, %v", mp.Pretty(), err)
			}
			f.prefs.AdvertiseServices = mp.AdvertiseServices
			f.edits++
		}
		json.NewEncoder(w).Encode(f.prefs)
	})
	mux.HandleFunc("GET /localapi/v0/serve-config", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Etag", etag())
		w.Write([]byte(f.config))
	})
	mux.HandleFunc("POST /localapi/v0/serve-config", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.before != nil {
			f.before()
		}
		if f.refuse != "" {
			http.Error(w, f.refuse, http.StatusUnauthorized)
			return
		}
		if r.Header.Get("If-Match") != etag() {
			http.Error(w, "etag mismatch", http.StatusPreconditionFailed)
			return
		}
		var sc ipn.ServeConfig
		if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
			t.Error(err)
		}
		b, err := json.Marshal(sc)
		if err != nil {
			t.Error(err)
		}
		f.config = string(b)
		f.writes++
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.i = newFakeAPI(t).i
	f.i.cfg.Environ = []string{} // not the one of the tests
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	f.i.cfg.ports.Store(&[]int{1055, 1056})
	return f
}

func (f *fakeServe) plan(t *testing.T, c protocol.ServeChange) protocol.ServePlan {
	t.Helper()
	p, err := f.i.ServePlan(t.Context(), c)
	if err != nil {
		t.Fatalf("%+v: %v", c, err)
	}
	return p
}

// change does all of what the plan says.
func (f *fakeServe) change(t *testing.T, c protocol.ServeChange) protocol.ServePlan {
	t.Helper()
	p := f.plan(t, c)
	if err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: c, ETag: p.ETag, Accept: p.Risks}); err != nil {
		t.Fatalf("%+v: %v", c, err)
	}
	return p
}

func (f *fakeServe) entries(t *testing.T) []protocol.ServeEntry {
	t.Helper()
	e := f.i.Exposure(t.Context())
	if e.Serve == nil {
		t.Fatalf("the config is not known: %q", e.ServeProblem)
	}
	return e.Serve.Entries
}

func codeOf(err error) string {
	var e *protocol.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func addresses(all []protocol.ServeEntry) (out []string) {
	for _, e := range all {
		out = append(out, e.Address)
	}
	return out
}

// Everything that a program can have written, in one config. All of it is
// shown, and a change of one entry leaves the rest exactly as it was.
const serveMany = `{
	"TCP": {"443": {"HTTPS": true}, "80": {"HTTP": true}, "5432": {"TCPForward": "db.lan:5432", "ProxyProtocol": 2},
		"8443": {"TCPForward": "127.0.0.1:9", "TerminateTLS": "pc.example.ts.net"}, "81": {"HTTP": true}},
	"Web": {
		"pc.example.ts.net:443": {"Handlers": {
			"/": {"Proxy": "http://127.0.0.1:3000", "AcceptAppCaps": ["example.com/cap/a"]},
			"/files/": {"Path": "/srv"}, "/old": {"Redirect": "301:https://example.com"}}},
		"old.example.ts.net:443": {"Handlers": {"/": {"Text": "hello"}}},
		"pc.example.ts.net:80": {"Handlers": {"/": {"Proxy": "unix:/run/app.sock"}}},
		"pc.example.ts.net:99": {"Handlers": {"/": {"Text": "nobody listens"}}}},
	"Services": {"svc:web": {"TCP": {"443": {"TCPForward": "127.0.0.1:4"}}}, "svc:net": {"Tun": true}},
	"AllowFunnel": {"pc.example.ts.net:443": true, "pc.example.ts.net:80": false, "pc.example.ts.net:10000": true},
	"Foreground": {"session1": {"TCP": {"8080": {"HTTP": true}},
		"Web": {"pc.example.ts.net:8080": {"Handlers": {"/": {"Proxy": "http://127.0.0.1:5"}}}}}}
}`

func decodeServe(t *testing.T, s string) (sc ipn.ServeConfig) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), &sc); err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestServeShowsEverything(t *testing.T) {
	f := newFakeServe(t, serveMany)
	got := f.entries(t)
	find := func(address, target string) protocol.ServeEntry {
		t.Helper()
		n := slices.IndexFunc(got, func(e protocol.ServeEntry) bool { return e.Address == address && e.Target == target })
		if n < 0 {
			t.Fatalf("%s is missing in %+v", address, got)
		}
		return got[n]
	}
	if len(got) != 13 {
		t.Errorf("%d entries: %q", len(got), addresses(got))
	}
	if e := find("https://pc.example.ts.net/", "http://127.0.0.1:3000"); !e.Internet || e.Kind != protocol.ServeProxy || e.Path != "/" || e.Port != 443 || e.Fixed != "" {
		t.Errorf("the public one: %+v", e)
	}
	if e := find("https://old.example.ts.net/", "hello"); !e.OtherName || !e.Internet || e.Host != "old.example.ts.net" {
		t.Errorf("another name: %+v", e)
	}
	if e := find("https://pc.example.ts.net/files/", "/srv"); e.Kind != protocol.ServeFile {
		t.Errorf("files: %+v", e)
	}
	if e := find("http://pc.example.ts.net/", "unix:/run/app.sock"); e.Internet || e.Listen != protocol.ServeHTTP {
		t.Errorf("Funnel is off there: %+v", e)
	}
	if e := find("pc.example.ts.net:5432", "db.lan:5432"); e.Kind != protocol.ServeForward || e.Listen != protocol.ServeTCP || e.Path != "" {
		t.Errorf("TCP: %+v", e)
	}
	if e := find("pc.example.ts.net:8443", "127.0.0.1:9"); e.Listen != protocol.ServeTLS {
		t.Errorf("TLS: %+v", e)
	}
	if e := find("http://pc.example.ts.net:81/", ""); e.Kind != protocol.ServeNothing {
		t.Errorf("a port without anything: %+v", e)
	}
	if e := find("pc.example.ts.net:99", "nobody listens"); !e.Unused {
		t.Errorf("without a port: %+v", e)
	}
	if e := find("pc.example.ts.net:10000", ""); !e.Unused || !e.Internet {
		t.Errorf("Funnel that is left: %+v", e)
	}
	if e := find("http://pc.example.ts.net:8080/", "http://127.0.0.1:5"); e.Fixed != protocol.ServeForeground {
		t.Errorf("another program: %+v", e)
	}
	if e := find("web.example.ts.net:443", "127.0.0.1:4"); e.Fixed != protocol.ServeService || e.Internet {
		t.Errorf("a Service: %+v", e)
	}
	if e := find("net.example.ts.net", ""); e.Kind != protocol.ServeTun || e.Fixed != protocol.ServeService {
		t.Errorf("all of a Service: %+v", e)
	}
	f.config = `{"TCP":{"1":{"TCPForward":"` + strings.Repeat("a", 1000) + `"}}}`
	if e := f.entries(t)[0]; len([]rune(e.Target)) > webMaxText+1 {
		t.Errorf("a target of %d characters", len(e.Target))
	}
}

func TestServeChangesOnlyOneEntry(t *testing.T) {
	for _, tt := range []struct {
		what   string
		change protocol.ServeChange
		want   func(sc *ipn.ServeConfig)
	}{
		{
			"one path", protocol.ServeChange{Action: protocol.ServeRemove, Port: 443, Host: servePC, Path: "/old"},
			func(sc *ipn.ServeConfig) { delete(sc.Web["pc.example.ts.net:443"].Handlers, "/old") },
		},
		{
			// The port goes on for the paths of this name, and so does Funnel.
			"the last path of a name", protocol.ServeChange{Action: protocol.ServeRemove, Port: 443, Host: "old.example.ts.net", Path: "/"},
			func(sc *ipn.ServeConfig) { delete(sc.Web, "old.example.ts.net:443") },
		},
		{
			"the last path of a port", protocol.ServeChange{Action: protocol.ServeRemove, Port: 80, Host: servePC, Path: "/"},
			func(sc *ipn.ServeConfig) {
				delete(sc.Web, "pc.example.ts.net:80")
				delete(sc.TCP, 80)
				delete(sc.AllowFunnel, "pc.example.ts.net:80")
			},
		},
		{
			"TCP", protocol.ServeChange{Action: protocol.ServeRemove, Port: 5432},
			func(sc *ipn.ServeConfig) { delete(sc.TCP, 5432) },
		},
		{
			"what is left of Funnel", protocol.ServeChange{Action: protocol.ServeRemove, Port: 10000},
			func(sc *ipn.ServeConfig) { delete(sc.AllowFunnel, "pc.example.ts.net:10000") },
		},
		{
			"Funnel", protocol.ServeChange{Action: protocol.ServeFunnelOff, Port: 443},
			func(sc *ipn.ServeConfig) { delete(sc.AllowFunnel, "pc.example.ts.net:443") },
		},
		{
			"all", protocol.ServeChange{Action: protocol.ServeRemoveAll},
			func(sc *ipn.ServeConfig) { sc.TCP, sc.Web, sc.AllowFunnel = nil, nil, nil },
		},
		{
			"a new one", protocol.ServeChange{Action: protocol.ServeAdd, Port: 8081, Listen: protocol.ServeHTTP, Path: "/app", Target: "3001"},
			func(sc *ipn.ServeConfig) {
				sc.TCP[8081] = &ipn.TCPPortHandler{HTTP: true}
				sc.Web["pc.example.ts.net:8081"] = &ipn.WebServerConfig{Handlers: map[string]*ipn.HTTPHandler{"/app": {Proxy: "http://localhost:3001"}}}
			},
		},
		{
			// The options that another program has set stay.
			"the same one again", protocol.ServeChange{Action: protocol.ServeAdd, Port: 5432, Listen: protocol.ServeTCP, Target: "db.lan:5432"},
			func(*ipn.ServeConfig) {},
		},
		{
			"the same path again", protocol.ServeChange{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Target: "127.0.0.1:3000"},
			func(*ipn.ServeConfig) {},
		},
	} {
		f := newFakeServe(t, serveMany)
		f.change(t, tt.change)
		want, got := decodeServe(t, serveMany), decodeServe(t, f.config)
		tt.want(&want)
		a, _ := json.Marshal(want)
		b, _ := json.Marshal(got)
		if string(a) != string(b) || f.writes != 1 {
			t.Errorf("%s, %d writes:\ngot  %s\nwant %s", tt.what, f.writes, b, a)
		}
	}
}

// A change that another program made is never overwritten.
func TestServeConflict(t *testing.T) {
	add := protocol.ServeChange{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Target: "3000"}
	const other = `{"TCP":{"5":{"TCPForward":"127.0.0.1:5"}}}`
	for _, duringWrite := range []bool{false, true} {
		f := newFakeServe(t, "null")
		p := f.plan(t, add)
		if duringWrite {
			f.before = func() { f.config = other }
		} else {
			f.config = other
		}
		err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: add, ETag: p.ETag, Accept: p.Risks})
		if codeOf(err) != protocol.CodeServeChanged || f.writes != 0 || f.config != other {
			t.Errorf("during the write %v: %v, %d writes, %s", duringWrite, err, f.writes, f.config)
		}
	}

	// And nothing is done without the user's yes to everything.
	f := newFakeServe(t, "null")
	p := f.plan(t, add)
	if want := []string{protocol.ServeRiskTailnet, protocol.ServeRiskCertificate}; !slices.Equal(p.Risks, want) {
		t.Fatalf("the risks are %q, want %q", p.Risks, want)
	}
	for _, accept := range [][]string{nil, p.Risks[:1], p.Risks[1:]} {
		err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: add, ETag: p.ETag, Accept: accept})
		if codeOf(err) != protocol.CodeServeChanged || f.writes != 0 {
			t.Errorf("accepted %q: %v, %d writes", accept, err, f.writes)
		}
	}
	if err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: add, Accept: p.Risks}); codeOf(err) != protocol.CodeServeChanged {
		t.Errorf("without a version: %v", err)
	}
	f.refuse = "must be root"
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: add, ETag: p.ETag, Accept: p.Risks})
	if err == nil || !strings.Contains(err.Error(), "must be root") {
		t.Errorf("tailscaled refused, but the error is %v", err)
	}
}

// What this layer does not know is kept by not writing at all.
func TestServeUnknownParts(t *testing.T) {
	for _, config := range []string{
		`{"New":{"a":1},"TCP":{"5":{"TCPForward":"127.0.0.1:5"}}}`,
		`{"TCP":{"5":{"TCPForward":"127.0.0.1:5","New":1}}}`,
	} {
		f := newFakeServe(t, config)
		e := f.i.Exposure(t.Context())
		if e.Serve == nil || e.Serve.Fixed != protocol.ServeFixedUnknown || len(e.Serve.Entries) != 1 {
			t.Errorf("%s: %+v", config, e.Serve)
		}
		for _, c := range []protocol.ServeChange{{Action: protocol.ServeRemoveAll}, {Action: protocol.ServeRemove, Port: 5}} {
			if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeFixed {
				t.Errorf("%s: %+v: %v", config, c, err)
			}
		}
	}
	f := newFakeServe(t, `{"TCP": []}`)
	if e := f.i.Exposure(t.Context()); e.Serve != nil || e.ServeProblem == "" || e.Node == nil {
		t.Errorf("not readable is not empty: %+v", e)
	}
}

// A closed proxy must not be opened by Serve, however its address is written.
func TestServeNeverLeadsToOurProxies(t *testing.T) {
	f := newFakeServe(t, `{"TCP":{"443":{"HTTPS":true},"7":{"TCPForward":"127.0.0.1:1055"},
			"8":{"TCPForward":"[::]:1055"},"9":{"TCPForward":"[::%1]:1055"},"8443":{"HTTPS":true}},
		"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Proxy":"1056"}}},
			"pc.example.ts.net:8443":{"Handlers":{"/":{"Proxy":"http://[::]:1056"}}}}}`)
	for _, target := range []string{
		"1055", "1056", "localhost:1055", "LOCALHOST.:1055", "a.localhost:1055", "127.0.0.1:1055", "127.1:1055", "2130706433:1055",
		"0.0.0.0:1055", "[::ffff:127.0.0.1]:1055",
		"[::]:1055", // on Windows Go connects to 127.0.0.1 for it
	} {
		for _, listen := range []string{protocol.ServeHTTP, protocol.ServeTCP} {
			c := protocol.ServeChange{Action: protocol.ServeAdd, Port: 8000, Listen: listen, Target: target}
			if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeOwnProxy {
				t.Errorf("%s to %s: %v", listen, target, err)
			}
		}
	}
	// The URL has the zone as %25, and a TCP target has it as it is.
	for listen, target := range map[string]string{protocol.ServeHTTP: "http://[::%251]:1055", protocol.ServeTCP: "tcp://[::%251]:1055"} {
		c := protocol.ServeChange{Action: protocol.ServeAdd, Port: 8000, Listen: listen, Target: target}
		if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeOwnProxy {
			t.Errorf("%s to %s: %v", listen, target, err)
		}
	}
	// CONTROL: these are other programs.
	for _, target := range []string{"1057", "[::1]:1055", "nas.lan:1055"} {
		f.plan(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 8000, Listen: protocol.ServeTCP, Target: target})
	}
	// Nor to a TailCat tunnel of ours: Serve connects from here, so no policy
	// stops it.
	tunnel := protocol.ServeChange{Action: protocol.ServeAdd, Port: 8000, Listen: protocol.ServeTCP, Target: "1057"}
	f.i.cfg.AlsoClosed = func() []int { return []int{1057} }
	if _, err := f.i.ServePlan(t.Context(), tunnel); codeOf(err) != protocol.CodeServeOwnProxy {
		t.Errorf("a TailCat tunnel: %v", err)
	}
	f.i.cfg.AlsoClosed = nil
	// Nor to a WebDAV proxy, also one that is off.
	f.plan(t, tunnel) // CONTROL
	accounts, ports := f.i.cfg.Accounts, f.i.cfg.ports.Load()
	f.i.cfg.Accounts = func() []account.Account {
		return []account.Account{{ID: "other", Settings: account.Settings{DrivePort: 1057}}}
	}
	if err := f.i.cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.i.ServePlan(t.Context(), tunnel); codeOf(err) != protocol.CodeServeOwnProxy {
		t.Errorf("a WebDAV proxy: %v", err)
	}
	f.i.cfg.Accounts = accounts
	f.i.cfg.ports.Store(ports)
	// Those that another program has made are shown, and stay off the internet.
	for _, e := range f.entries(t) {
		if !e.OwnProxy {
			t.Errorf("it leads to our proxy: %+v", e)
		}
	}
	for _, c := range []protocol.ServeChange{
		{Action: protocol.ServeFunnelOn, Port: 443},
		{Action: protocol.ServeFunnelOn, Port: 8443},
		{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Path: "/app", Target: "3000", Funnel: true},
	} {
		if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeOwnProxy {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestServeFunnel(t *testing.T) {
	const web = `{"TCP":{"443":{"HTTPS":true},"9":{"HTTPS":true},"80":{"HTTP":true}},"Web":{
		"pc.example.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:3000"},"/b":{"Path":"/srv"}}},
		"pc.example.ts.net:9":{"Handlers":{"/":{"Text":"x"}}},
		"pc.example.ts.net:80":{"Handlers":{"/":{"Text":"x"}}}}}`
	// It opens the whole port, so all that is on it is named.
	f := newFakeServe(t, web)
	p := f.change(t, protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: 443})
	if want := []string{"https://pc.example.ts.net/", "https://pc.example.ts.net/b"}; !slices.Equal(addresses(p.Opens), want) {
		t.Errorf("it opens %q, want %q", addresses(p.Opens), want)
	}
	if !slices.Equal(p.Risks, []string{protocol.ServeRiskInternet}) || len(p.Closes) != 0 {
		t.Errorf("the plan: %+v", p)
	}
	if !decodeServe(t, f.config).AllowFunnel["pc.example.ts.net:443"] {
		t.Errorf("Funnel is not on: %s", f.config)
	}
	// What is added there is on the internet too, also without asking for it.
	p = f.plan(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Path: "/c", Target: "3001"})
	if !slices.Contains(p.Risks, protocol.ServeRiskInternet) || len(p.Opens) != 1 || !p.Opens[0].Internet {
		t.Errorf("a path on a public port: %+v", p)
	}
	// So is the first one on a port where Funnel was left on.
	f.config = `{"AllowFunnel":{"pc.example.ts.net:5":true}}`
	p = f.plan(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 5, Listen: protocol.ServeTCP, Target: "3001"})
	if !slices.Contains(p.Risks, protocol.ServeRiskInternet) {
		t.Errorf("Funnel was left on: %+v", p)
	}

	for _, tt := range []struct {
		what, blocked string
		change        func(f *fakeServe)
	}{
		{"shields up", protocol.FunnelShieldsUp, func(f *fakeServe) { f.prefs.ShieldsUp = true }},
		{"no HTTPS", protocol.FunnelNoHTTPS, func(f *fakeServe) { delete(f.status.Self.CapMap, nodecap.HTTPS) }},
		{"no certificate", protocol.FunnelNoHTTPS, func(f *fakeServe) { f.status.CertDomains = nil }},
		{"no attribute", protocol.FunnelNoAccess, func(f *fakeServe) { delete(f.status.Self.CapMap, nodecap.Funnel) }},
		{"Headscale", protocol.FunnelServer, func(f *fakeServe) {
			f.i.acc.ControlURL, f.status.Self.CapMap = "http://headscale.lan:8080", nil
		}},
		{"other ports", protocol.FunnelNoPorts, func(f *fakeServe) {
			delete(f.status.Self.CapMap, nodecap.FunnelPorts+"?ports=443,8443")
			f.status.Self.CapMap[nodecap.FunnelPorts+"?ports=9"] = nil
		}},
	} {
		f := newFakeServe(t, web)
		tt.change(f)
		if got := f.i.Exposure(t.Context()).Serve.Funnel; got.Blocked != tt.blocked || len(got.Ports) > 0 {
			t.Errorf("%s: %+v", tt.what, got)
		}
		if _, err := f.i.ServePlan(t.Context(), protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: 443}); codeOf(err) != protocol.CodeServeFunnel {
			t.Errorf("%s: %v", tt.what, err)
		}
	}
	f = newFakeServe(t, web)
	if got := f.i.Exposure(t.Context()).Serve.Funnel; !reflect.DeepEqual(got, protocol.ServeFunnel{Ports: []uint16{443, 8443}}) {
		t.Errorf("possible: %+v", got)
	}
	for _, port := range []uint16{9, 80, 1} { // not allowed, not HTTPS, not there
		if _, err := f.i.ServePlan(t.Context(), protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: port}); codeOf(err) != protocol.CodeServeFunnel {
			t.Errorf("port %d: %v", port, err)
		}
	}
}

// As in Android and in "tailscale funnel --tls-terminated-tcp", but never for
// plain TCP, and with the same question.
func TestServeFunnelWithTLS(t *testing.T) {
	const tls = `{"TCP":{"443":{"TCPForward":"localhost:5432","TerminateTLS":"pc.example.ts.net"},
		"8443":{"TCPForward":"localhost:5433"}}}`
	f := newFakeServe(t, tls)
	on := protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: 443}
	p := f.plan(t, on)
	if !slices.Equal(p.Risks, []string{protocol.ServeRiskInternet}) || len(p.Opens) != 1 || !p.Opens[0].Internet || p.Opens[0].Address != "pc.example.ts.net:443" {
		t.Errorf("the plan: %+v", p)
	}
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: on, ETag: p.ETag})
	if codeOf(err) != protocol.CodeServeChanged || f.writes != 0 {
		t.Errorf("without a yes to the internet: %v, %d writes", err, f.writes)
	}
	f.change(t, on)
	if got := decodeServe(t, f.config).AllowFunnel; len(got) != 1 || !got["pc.example.ts.net:443"] {
		t.Errorf("Funnel is on for %v", got)
	}

	// In one step with the entry.
	f = newFakeServe(t, "null")
	add := protocol.ServeChange{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeTLS, Target: "5432", Funnel: true}
	if p := f.change(t, add); !slices.Contains(p.Risks, protocol.ServeRiskInternet) || f.writes != 1 {
		t.Errorf("a new one: %+v, %d writes", p, f.writes)
	}

	f = newFakeServe(t, tls)
	old := newFakeServe(t, strings.ReplaceAll(tls, servePC, "old.example.ts.net"))
	own := newFakeServe(t, strings.ReplaceAll(tls, "5432", "1055"))
	for _, tt := range []struct {
		what string
		f    *fakeServe
		c    protocol.ServeChange
		code string
	}{
		{"plain TCP", f, protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: 8443}, protocol.CodeServeFunnel},
		{"new plain TCP", f, protocol.ServeChange{Action: protocol.ServeAdd, Port: 8443, Listen: protocol.ServeTCP, Target: "1", Funnel: true}, protocol.CodeServeFunnel},
		{"a port that the network does not allow", f, protocol.ServeChange{Action: protocol.ServeAdd, Port: 9, Listen: protocol.ServeTLS, Target: "1", Funnel: true}, protocol.CodeServeFunnel},
		{"another name", old, on, protocol.CodeServeFunnel},
		{"our proxy", own, on, protocol.CodeServeOwnProxy},
	} {
		if _, err := tt.f.i.ServePlan(t.Context(), tt.c); codeOf(err) != tt.code {
			t.Errorf("%s: %v, want %s", tt.what, err, tt.code)
		}
	}
}

func TestServeRisks(t *testing.T) {
	add := func(f *fakeServe, target string) protocol.ServePlan {
		return f.plan(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 80, Listen: protocol.ServeHTTP, Target: target})
	}
	for target, elsewhere := range map[string]bool{
		"3000": false, "http://127.9.9.9:80": false, "[::1]:80": false, "a.localhost:80": false,
		"nas.lan": true, "192.168.1.5:80": true, "https://example.com/app": true, "https+insecure://10.0.0.1": true,
	} {
		p := add(newFakeServe(t, "null"), target)
		if got := slices.Contains(p.Risks, protocol.ServeRiskElsewhere); got != elsewhere || p.Proxy != "" {
			t.Errorf("%s: %+v", target, p)
		}
	}

	// tailscaled also connects to its targets through a SOCKS5 proxy.
	for _, tt := range []struct {
		what, control, inUse string
		env                  []string
		target, want         string
	}{
		{"chosen", "socks5://me@proxy.lan:1080", "", nil, "127.0.0.1:3000", "socks5://proxy.lan:1080"},
		{"chosen, HTTP", "http://proxy.lan:1080", "", nil, "127.0.0.1:3000", ""},
		{"none", "none", "", []string{"ALL_PROXY=socks5://env.lan:1"}, "3000", ""},
		{"environment", "", "", []string{"ALL_PROXY=socks5://me:secret@env.lan:1"}, "localhost:3000", "socks5://env.lan:1"},
		{"environment, an address", "", "", []string{"ALL_PROXY=socks5://env.lan:1"}, "127.0.0.1:3000", ""},
		{"environment, excepted", "", "", []string{"ALL_PROXY=socks5://env.lan:1", "NO_PROXY=localhost"}, "localhost:3000", ""},
		{"environment, HTTP", "", "", []string{"HTTPS_PROXY=http://env.lan:1"}, "localhost:3000", ""},
		{"earlier environment", "", "socks5h://was.lan:1", nil, "localhost:3000", "socks5h://was.lan:1"},
		{"earlier environment, an address", "", "socks5h://was.lan:1", nil, "127.0.0.1:3000", ""},
	} {
		f := newFakeServe(t, "null")
		f.i.acc.Options.ControlProxy = tt.control
		f.i.proxy = &tt.inUse
		if tt.env != nil {
			f.i.cfg.Environ = tt.env
		}
		p := add(f, tt.target)
		if p.Proxy != tt.want || slices.Contains(p.Risks, protocol.ServeRiskProxy) != (tt.want != "") {
			t.Errorf("%s: %+v, want %q", tt.what, p, tt.want)
		}
	}

	// With ByeDPI no other proxy counts, and it has its own exceptions.
	const byeDPI = "socks5://127.0.0.1:4080"
	for _, tt := range []struct{ what, control, inUse, target, want string }{
		{"a saved SOCKS5 proxy", "socks5://proxy.lan:1080", byeDPI, "https://example.com", byeDPI},
		{"a saved SOCKS5 proxy, here", "socks5://proxy.lan:1080", byeDPI, "127.0.0.1:3000", ""},
		{"a saved none", "none", byeDPI, "https://example.com", byeDPI},
		{"a saved HTTP proxy", "http://proxy.lan:1080", byeDPI, "https://example.com", byeDPI},
		{"no saved proxy, a port", "", byeDPI, "3000", ""},
		// Then the control server is reached without it, but nothing else.
		{"a private control server", "", "", "https://example.com", byeDPI},
	} {
		f := newFakeServe(t, "null")
		f.i.acc.Options.ControlProxy, f.i.acc.Options.ByeDPIPort = tt.control, 4080
		f.i.proxy = &tt.inUse
		if p := add(f, tt.target); p.Proxy != tt.want || slices.Contains(p.Risks, protocol.ServeRiskProxy) != (tt.want != "") {
			t.Errorf("ByeDPI and %s: %+v, want %q", tt.what, p, tt.want)
		}
	}

	f := newFakeServe(t, `{"TCP":{"80":{"HTTP":true}},"Web":{"pc.example.ts.net:80":{"Handlers":{"/a":{"Text":"old"}}}}}`)
	p := f.plan(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 80, Listen: protocol.ServeHTTP, Path: "/a/", Text: "new"})
	// tailscaled takes /a and /a/ for the same.
	if !slices.Equal(p.Risks, []string{protocol.ServeRiskTailnet, protocol.ServeRiskReplaces}) || len(p.Closes) != 1 || p.Closes[0].Target != "old" {
		t.Errorf("it replaces /a: %+v", p)
	}
	p = f.plan(t, protocol.ServeChange{Action: protocol.ServeRemoveAll})
	if len(p.Risks) != 0 || len(p.Opens) != 0 || len(p.Closes) != 1 {
		t.Errorf("removing opens nothing: %+v", p)
	}
}

func TestServeRefuses(t *testing.T) {
	const config = `{"TCP":{"80":{"HTTP":true}},"Foreground":{"s":{"TCP":{"8080":{"HTTP":true}}}}}`
	web := func(target string) protocol.ServeChange {
		return protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeHTTP, Target: target}
	}
	tcp := func(target string) protocol.ServeChange {
		return protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeTCP, Target: target}
	}
	path := func(at string) protocol.ServeChange {
		c := web("3000")
		c.Path = at
		return c
	}
	both := web("3000")
	both.Text = "text"
	text := tcp("")
	text.Text = "text"
	long := web("")
	long.Text = strings.Repeat("x", protocol.ServeMaxText+1)
	public := web("3000")
	public.Funnel = true
	used, theirs, ssh, none, secure := web("3000"), web("3000"), web("3000"), web("3000"), web("3000")
	used.Port, used.Listen = 80, protocol.ServeTCP
	theirs.Port, ssh.Port, none.Port, secure.Listen = 8080, 22, 0, protocol.ServeHTTPS
	withPath := tcp("3000")
	withPath.Path = "/a"
	unknown := web("3000")
	unknown.Listen = "udp"
	for _, tt := range []struct {
		c    protocol.ServeChange
		code string
	}{
		{web(""), protocol.CodeServeTarget}, {both, protocol.CodeServeTarget}, {text, protocol.CodeServeTarget}, {long, protocol.CodeServeTarget},
		{web("unix:/run/a.sock"), protocol.CodeServeTarget}, {web("/srv"), protocol.CodeServeTarget}, {web("file:///srv"), protocol.CodeServeTarget},
		{web(`C:\srv`), protocol.CodeServeTarget}, {web("ftp://a"), protocol.CodeServeTarget}, {web("http://a:b@c"), protocol.CodeServeTarget},
		{web("localhost"), protocol.CodeServeTarget}, {web("localhost:0"), protocol.CodeServeTarget}, {web("localhost:70000"), protocol.CodeServeTarget},
		{web("localhost:1/?a"), protocol.CodeServeTarget}, {web("http://a b"), protocol.CodeServeTarget}, {web("http://"), protocol.CodeServeTarget},
		{tcp("localhost"), protocol.CodeServeTarget}, {tcp("localhost:1/a"), protocol.CodeServeTarget}, {tcp("http://localhost:1"), protocol.CodeServeTarget},
		{path("a"), protocol.CodeServeListen}, {path("/a/../b"), protocol.CodeServeListen}, {path("//a"), protocol.CodeServeListen},
		{path("/a?b"), protocol.CodeServeListen}, {path("/a\n"), protocol.CodeServeListen}, {withPath, protocol.CodeServeListen},
		{used, protocol.CodeServeListen}, {ssh, protocol.CodeServeListen}, {none, protocol.CodeServeListen}, {unknown, protocol.CodeServeListen},
		{theirs, protocol.CodeServeFixed}, {secure, protocol.CodeServeHTTPS}, {public, protocol.CodeServeFunnel},
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 81}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 8080}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 80, Host: servePC, Path: "/"}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: protocol.ServeFunnelOff, Port: 80}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: "new", Port: 80}, protocol.CodeBadRequest},
	} {
		f := newFakeServe(t, config)
		f.prefs.RunSSH, f.status.CertDomains = true, nil
		if _, err := f.i.ServePlan(t.Context(), tt.c); codeOf(err) != tt.code || err.Error() == "" {
			t.Errorf("%+v: %v, want %s", tt.c, err, tt.code)
		}
	}
	f := newFakeServe(t, config)
	f.status.Self.DNSName = ""
	if _, err := f.i.ServePlan(t.Context(), web("3000")); codeOf(err) != protocol.CodeServeListen {
		t.Errorf("without a name: %v", err)
	}
}

func TestParseTarget(t *testing.T) {
	for _, tt := range [][3]string{
		{protocol.ServeHTTP, " 3000 ", "http://localhost:3000"},
		{protocol.ServeHTTP, "127.0.0.1:3000", "http://127.0.0.1:3000"},
		{protocol.ServeHTTPS, "https+insecure://localhost:3000/app", "https+insecure://localhost:3000/app"},
		{protocol.ServeHTTP, "my_docker-1:80/a", "http://my_docker-1:80/a"},
		{protocol.ServeTCP, "5432", "localhost:5432"},
		{protocol.ServeTCP, "tcp://[fd00::1]:5432", "[fd00::1]:5432"},
	} {
		if got, err := parseTarget(tt[0], tt[1]); err != nil || got != tt[2] {
			t.Errorf("%s %s: %q, %v, want %q", tt[0], tt[1], got, err, tt[2])
		}
	}
}

func TestExposedNode(t *testing.T) {
	f := newFakeServe(t, "null")
	f.prefs = ipn.Prefs{
		RunSSH: true, RunWebClient: true, RelayServerPort: new(uint16), AdvertiseServices: []string{"svc:a"},
		AdvertiseRoutes: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.168.1.0/24"), tsaddr.AllIPv4(), tsaddr.AllIPv6(),
		},
	}
	f.prefs.AppConnector.Advertise = true
	allowed := views.SliceOf([]netip.Prefix{netip.MustParsePrefix("100.64.0.1/32"), netip.MustParsePrefix("10.0.0.0/8")})
	f.status.Self.AllowedIPs = &allowed
	e := f.i.Exposure(t.Context())
	want := &protocol.ExposedNode{
		Routes: []string{"10.0.0.0/8", "192.168.1.0/24"}, RoutesWaiting: []string{"192.168.1.0/24"},
		ExitNode: true, ExitNodeWaiting: true, SSH: true, Taildrop: true,
		More: []string{protocol.ExposedWebClient, protocol.ExposedAppConnector, protocol.ExposedPeerRelay, protocol.ExposedServices},
	}
	if !reflect.DeepEqual(e.Node, want) {
		t.Errorf("got  %+v\nwant %+v", e.Node, want)
	}
	if e.Serve == nil || len(e.Serve.Entries) != 0 || e.Serve.Entries == nil || e.Serve.Host != servePC || !e.Serve.HTTPS {
		t.Errorf("nothing is shared, and that is known: %+v", e.Serve)
	}

	// One default route is an offer too. It waits if any of those that are
	// offered is not approved.
	v4, v6, lan := tsaddr.AllIPv4(), tsaddr.AllIPv6(), netip.MustParsePrefix("10.0.0.0/8")
	for _, tt := range []struct {
		offered, allowed []netip.Prefix
		offers, waits    bool
	}{
		{[]netip.Prefix{v4}, nil, true, true},
		{[]netip.Prefix{v4}, []netip.Prefix{v6}, true, true},
		{[]netip.Prefix{v4}, []netip.Prefix{v4}, true, false},
		{[]netip.Prefix{v6, lan}, []netip.Prefix{v6}, true, false},
		{[]netip.Prefix{v4, v6}, []netip.Prefix{v4}, true, true},
		{[]netip.Prefix{v6, v4}, []netip.Prefix{v4}, true, true},
		{[]netip.Prefix{v4, v6}, []netip.Prefix{v4, v6}, true, false},
		{[]netip.Prefix{lan}, []netip.Prefix{v4, v6}, false, false},
	} {
		allowed := views.SliceOf(tt.allowed)
		f.mu.Lock()
		f.prefs.AdvertiseRoutes, f.status.Self.AllowedIPs = tt.offered, &allowed
		f.mu.Unlock()
		if n := f.i.Exposure(t.Context()).Node; n == nil || n.ExitNode != tt.offers || n.ExitNodeWaiting != tt.waits {
			t.Errorf("offered %v, allowed %v: %+v", tt.offered, tt.allowed, n)
		}
	}

	// Without a connection nothing is known, also not that there is nothing.
	for _, change := range []func(f *fakeServe){
		func(f *fakeServe) { f.status.BackendState = "Stopped" },
		func(f *fakeServe) { f.i.view.Process = protocol.ProcessStopped },
		func(f *fakeServe) { f.status.Self = nil },
	} {
		f := newFakeServe(t, "null")
		change(f)
		if e := f.i.Exposure(t.Context()); e.Serve != nil || e.Node != nil || e.ServeProblem == "" || e.NodeProblem == "" {
			t.Errorf("not connected: %+v", e)
		}
		if _, err := f.i.ServePlan(t.Context(), protocol.ServeChange{Action: protocol.ServeRemoveAll}); err == nil {
			t.Error("a plan without a connection")
		}
	}
}

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/server"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// tunDaemon stands in for TUN's tailscaled, on 127.0.0.1.
type tunDaemon struct {
	addr string

	mu      sync.Mutex
	asked   []string
	bodies  string
	st      ipnstate.Status
	profile ipn.LoginProfile
	prefs   ipn.Prefs
}

func (d *tunDaemon) DialNode(ctx context.Context) (net.Conn, error) {
	var n net.Dialer
	return n.DialContext(ctx, "tcp", d.addr)
}

func (d *tunDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	d.mu.Lock()
	defer d.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/localapi/v0")
	if r.Method != "GET" {
		d.asked = append(d.asked, r.Method+" "+path)
		d.bodies += string(body)
	}
	switch {
	case path == "/status":
		json.NewEncoder(w).Encode(d.st)
	case path == "/prefs":
		json.NewEncoder(w).Encode(d.prefs)
	case path == "/profiles/current":
		json.NewEncoder(w).Encode(d.profile)
	case path == "/profiles/":
		json.NewEncoder(w).Encode([]ipn.LoginProfile{})
	case path == "/suggest-exit-node":
		w.Write([]byte("{}"))
	case path == "/login-interactive":
		d.st.AuthURL = "https://login.example/first"
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (d *tunDaemon) want(t *testing.T, requests ...string) {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Equal(d.asked, requests) {
		t.Errorf("tailscaled was asked for %q, want %q", d.asked, requests)
	}
	d.asked = nil
}

func TestTUNNodeCommands(t *testing.T) {
	old := tunPoll
	tunPoll = 10 * time.Millisecond
	defer func() { tunPoll = old }()
	c := newCLI(t)
	for _, args := range [][]string{
		{"tun", "node"}, {"tun", "connect"}, {"tun", "disconnect", "--yes"}, {"tun", "logout", "--yes"},
		{"tun", "exit-node"}, {"tun", "login", "--control-url", "tailscale"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off") // and does not start it
	}

	d := &tunDaemon{}
	web := httptest.NewServer(d)
	defer web.Close()
	d.addr = web.Listener.Addr().String()
	service := new(tunService)
	service.set(tunservice.Status{State: "running", Enabled: true, Owner: "1000", OnFailure: "block", Block: "off"}, nil)
	s, err := server.New(server.Options{
		Root: c.o.Root, Tailscaled: layertest.Program, Version: "test", Logf: func(string, ...any) {},
		Environ: []string{"TAILSOCKS_TUN_PREVIEW=1"}, TUN: service, TUNNode: d,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	defer func() {
		s.Close()
		<-done
	}()

	// The login needs its server, and shows the link. The server here is
	// never asked: tailscaled is not a real one.
	d.st.BackendState = "NeedsLogin"
	c.fails(exitUsage, []string{"tun", "login"}, "--control-url is missing")
	c.fails(exitFailed, []string{"tun", "login", "--control-url", "headscale"}, "http://")
	c.fails(exitUsage, []string{"tun", "login", "--control-url", "tailscale", "--auth-key", "tskey-x"}, "auth-key")
	d.want(t)
	c.fails(exitFailed, []string{"tun", "login", "--control-url", "http://127.0.0.1:1", "--timeout", "1s"}, "NeedsLogin", "goes on")
	d.want(t, "POST /start", "POST /login-interactive")

	d.mu.Lock()
	d.profile, d.prefs = ipn.LoginProfile{ID: "p1"}, ipn.Prefs{ControlURL: "http://127.0.0.1:1"}
	peer := func(id, name string, online bool) *ipnstate.PeerStatus {
		return &ipnstate.PeerStatus{ID: tailcfg.StableNodeID(id), DNSName: name, ExitNodeOption: true, Online: online}
	}
	d.st = ipnstate.Status{BackendState: "Running", HaveNodeKey: true, Peer: map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): peer("n1", "berlin.example.", true),
		key.NewNode().Public(): peer("n2", "same.one.", true),
		key.NewNode().Public(): peer("n3", "same.two.", false),
	}}
	d.mu.Unlock()
	c.ok([]string{"tun", "node"}, "Running", "http://127.0.0.1:1", "berlin.example (n1), online", "Exit node: none")
	var n protocol.TUNNode
	if err := json.Unmarshal([]byte(c.ok([]string{"tun", "node", "--json"})), &n); err != nil || n.State != "Running" {
		t.Errorf("%v: %+v", err, n)
	}
	c.ok([]string{"tun", "exit-node"}, "berlin.example")

	// What goes directly needs --yes, and nothing is asked before.
	for _, args := range [][]string{{"tun", "disconnect"}, {"tun", "exit-node", "none"}, {"tun", "logout"}} {
		c.fails(exitUsage, args, "real address", "--yes")
	}
	c.fails(exitUsage, []string{"tun", "exit-node", "--lan", "on"}, "local network directly", "--yes")
	c.fails(exitUsage, []string{"tun", "exit-node", "berlin", "--lan", "on"}, "local network directly", "--yes")
	c.fails(exitUsage, []string{"tun", "exit-node", "--lan", "x"}, "on or off")
	c.fails(exitFailed, []string{"tun", "exit-node", "paris"}, "there is no exit node")
	c.fails(exitFailed, []string{"tun", "exit-node", "same"}, "use the ID")
	c.fails(exitFailed, []string{"tun", "exit-node", "n3"}, "offline")
	d.want(t)

	for _, args := range [][]string{
		{"tun", "connect"}, {"tun", "disconnect", "--yes"}, {"tun", "exit-node", "berlin"}, {"tun", "exit-node", "none", "--yes"},
		{"tun", "exit-node", "--lan", "off"}, {"tun", "exit-node", "n1", "--lan", "on", "--yes"},
	} {
		c.ok(args, "TUN's tailscaled: Running")
		d.want(t, "PATCH /prefs")
	}
	if !strings.Contains(d.bodies, `"ExitNodeID":"n1"`) {
		t.Errorf("n1 was not selected: %s", d.bodies)
	}
	c.ok([]string{"tun", "logout", "--yes"}, "logged out")
	d.want(t, "POST /logout")

	service.set(tunservice.Status{State: "running", Owner: "1001", Block: "off"}, nil)
	c.fails(exitFailed, []string{"tun", "connect"}, "TUN belongs to user 1001", "tailsocks tun status")
	service.set(tunservice.Status{State: "stopped", Owner: "1000", Block: "off"}, nil)
	c.fails(exitFailed, []string{"tun", "logout", "--yes"}, "does not run", "tailsocks tun on")
	d.want(t)
}

func TestTUNNodeText(t *testing.T) {
	unknown := tunNodeText(protocol.TUNNode{Profile: "new", Exit: protocol.TUNExit{Status: "new"}, Problem: "its words"})
	for _, want := range []string{
		"tailscaled: NOT KNOWN", "Login: NOT KNOWN", "Control server: NOT KNOWN", "Exit node: NOT KNOWN",
		"beside an exit node: NOT KNOWN", "Warnings: NOT KNOWN", "not known until TUN is connected", "its words",
	} {
		if !strings.Contains(unknown, want) {
			t.Errorf("%q is not in\n%s", want, unknown)
		}
	}
	if strings.Contains(unknown, "none") {
		t.Errorf("what is not known is \"none\" in\n%s", unknown)
	}
	for peer, want := range map[string]string{"online": "online", "offline": "OFFLINE", "gone": "NOT AVAILABLE", "unknown": "not known", "new": "not known"} {
		if text := tunNodeText(protocol.TUNNode{Exit: protocol.TUNExit{Status: "selected", ID: "n1", Peer: peer}}); !strings.Contains(text, "Exit node: n1, ") || !strings.Contains(text, want) {
			t.Errorf("%s: %q is not in\n%s", peer, want, text)
		}
	}
	for _, text := range []string{tunNodeUsage, tunNoExitAsks, tunLANAsks, tunDisconnectAsks, tunLogoutAsks, unknown} {
		if strings.Contains(strings.ToLower(text), "kill switch") {
			t.Errorf("all systems have this text: %s", text)
		}
	}
	printable(t, tunNodeText(protocol.TUNNode{
		State: evil, LoginURL: evil, Profile: "saved", ControlURL: new(evil), User: evil, Tailnet: evil,
		Self:      &protocol.Node{Name: evil, IPs: []string{evil}},
		Exit:      protocol.TUNExit{Status: "selected", ID: evil, Name: evil},
		ExitNodes: &[]protocol.TUNExitNode{{ID: evil, Name: evil}}, Health: &[]string{evil}, Problem: evil,
	}))
}

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// A Headscale that only one account can reach: it is at a name that only its
// tailnet has. Whatever does not go through an account's proxy would use the
// proxy of the environment, which counts it. All of it is on this computer.
func TestAdminUsesOnlyTheProxyOfItsAccount(t *testing.T) {
	const name, key = "headscale-of-two.internal", "hskey-api-AbCdEfGh1234-examplesecretexample"
	var asked, wrongKey atomic.Int32
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Path != "/version" && r.Header.Get("Authorization") != "Bearer "+key {
			wrongKey.Add(1)
		}
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("the proxy's password got to the server")
		}
		if r.URL.Path == "/version" {
			io.WriteString(w, `{"version":"v0.29.4"}`)
			return
		}
		io.WriteString(w, `{"nodes":[{"id":"1","givenName":"nas"}]}`)
	}))
	defer site.Close()
	around := newHTTPProxy(t, "", "")

	ctl, controlURL := localControl(t)
	root := tempRoot(t)
	startEnv(t, root, plainEnviron("HTTP_PROXY=http://"+around.addr))
	c := connect(t, root)
	one, two, other := c.add("one", controlURL), c.add("two", controlURL), c.add("other", controlURL)
	for _, a := range []protocol.Account{one, two, other} {
		c.start(a.ID)
		if a.ID != other.ID { // that one only runs
			c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
		}
	}
	two = c.until("two is up", two.ID, up)
	changeNode(t, ctl, two.Self.ID, func(n *tailcfg.Node) { n.Name = name + "." })
	one = c.until("one sees the name of two", one.ID, func(a protocol.Account) bool {
		return up(a) && len(a.Peers) == 1 && a.Peers[0].Name == name
	})
	c.until("other needs a login", other.ID, func(a protocol.Account) bool { return a.State == "NeedsLogin" })

	url := "http://" + name + ":" + port(site.Listener.Addr().String())
	var profiles protocol.AdminProfiles
	profile := ""
	via := func(account string) {
		t.Helper()
		c.must(protocol.MethodAdminProfileSave, protocol.AdminProfileParams{
			Profile: profile, Name: "Test", Kind: protocol.AdminHeadscale, URL: url, Via: account,
		}, &profiles)
		profile = profiles.Profiles[0].ID
	}
	devices := func() (protocol.AdminDevices, error) {
		var out protocol.AdminDevices
		err := c.call(protocol.MethodAdminDevices, protocol.AdminListParams{Profile: profile, Refresh: true}, &out)
		return out, err
	}
	works := func(what string) {
		t.Helper()
		before := asked.Load()
		var out protocol.AdminDevices
		var err error
		for range 5 { // right after a start the device may not be reachable
			if out, err = devices(); err == nil {
				break
			}
		}
		if err != nil || len(out.Devices) != 1 || out.Devices[0].Name != "nas" || asked.Load() == before {
			t.Fatalf("%s: %+v, %v, the server was asked %d times", what, out, err, asked.Load()-before)
		}
	}
	// refused needs the reason, so a timeout is none.
	refused := func(what, reason string) {
		t.Helper()
		before := asked.Load()
		_, err := devices()
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %v, want %q", what, err, reason)
		}
		if n := asked.Load() - before; n != 0 {
			t.Errorf("%s: the server was asked %d times", what, n)
		}
	}
	direct := func() int { return around.asked(url) }

	via(one.ID)
	c.must(protocol.MethodAdminSecret, protocol.AdminSecretParams{Profile: profile, Secret: key}, &profiles)
	works("through the account")
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGenerate}, nil)
	one = restarted(c, one)
	works("with a password, after a restart")

	// Account one could still reach the server, and it must not help. The
	// other one is refused before its proxy is asked, which could otherwise
	// look up the name outside of this computer.
	via(other.ID)
	refused("through the other account", "its state is NeedsLogin")

	via(one.ID)
	works("through the account again")
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: new(false)}, nil)
	c.until("disconnected", one.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	refused("not connected", "its state is Stopped")
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	refused("stopped", "tailscaled is stopped")
	if n := direct(); n != 0 {
		t.Errorf("%d requests went around the accounts: %s", n, around)
	}
	if n := wrongKey.Load(); n != 0 {
		t.Errorf("%d requests had no right key", n)
	}

	// CONTROL: a direct connection is what the proxy of the environment sees.
	via("")
	if _, err := devices(); err != nil {
		t.Errorf("a direct connection: %v", err)
	}
	if direct() == 0 {
		t.Error("the proxy of the environment has not seen a direct connection, so it proves nothing")
	}
	if strings.Contains(c.raw.String(), "examplesecret") {
		t.Error("the key is in an answer")
	}
}

// What the console knows about TUN's own device.
func TestAdminKnowsTheDeviceOfTUN(t *testing.T) {
	if got := (adminHost{&Server{}}).TUN(t.Context()); got != nil {
		t.Errorf("without TUN: %+v", got)
	}
	n, a := newTestNode(t)
	h := adminHost{&Server{tunNode: n}}
	a.loggedIn("http://home.lan")
	ip := netip.MustParseAddr("100.64.0.9")
	a.st.TailscaleIPs = []netip.Addr{ip}
	a.st.Self = &ipnstate.PeerStatus{ID: "nTun", DNSName: "pc.example.", TailscaleIPs: a.st.TailscaleIPs}
	a.prefs.ExitNodeID = "nOnline"
	got := h.TUN(t.Context())
	if got == nil || got.ID != "" || got.Name != "TUN" || got.Self == nil || got.Self.ID != "nTun" || got.AnyServer ||
		got.ExitNode != "nOnline" || got.Prefs == nil || got.ControlURL != "http://home.lan" {
		b, _ := json.Marshal(got)
		t.Errorf("%s", b)
	}

	// None is known. One without an ID can be any device.
	a.prefs.ExitNodeID = ""
	if got := h.TUN(t.Context()); got == nil || got.Prefs == nil || got.ExitNode != "" {
		t.Errorf("no exit node: %+v", got)
	}
	a.prefs.ExitNodeIP = ip
	if got := h.TUN(t.Context()); got == nil || got.Prefs != nil {
		t.Errorf("an exit node without an ID: %+v", got)
	}

	// What cannot be read is not known, and never "none".
	unsure := func(what string) {
		t.Helper()
		if got := h.TUN(t.Context()); got == nil || got.Self != nil || got.Prefs != nil || !got.AnyServer {
			t.Errorf("%s: %+v", what, got)
		}
	}
	a.fail["GET /status"], a.fail["GET /prefs"] = "the reason", "the reason"
	unsure("without an answer")
	status := working()
	host := &fakeTUN{user: "1000", answer: func(tunservice.Request) string {
		return says(tunservice.Response{Status: status})
	}}
	n.service = &tun{host}
	status.State = "stopped"
	unsure("TUN does not run")
	status.State, status.Owner = "running", "1001"
	unsure("the TUN of another user")
	host.dialErr = errors.New("refused")
	unsure("a busy service")
	host.dialErr = fs.ErrNotExist
	if got := h.TUN(t.Context()); got != nil {
		t.Errorf("there is no service: %+v", got)
	}
}

func TestAdminHostNeedsTheAccount(t *testing.T) {
	_, err := (adminHost{&Server{}}).Dial(context.Background(), "gone", "127.0.0.1:1")
	if err == nil || asError(err).Code != protocol.CodeNotFound {
		t.Errorf("%v", err)
	}
}

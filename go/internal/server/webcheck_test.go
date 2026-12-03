package server

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
)

// The real tailscaled of one account opens the page of another one.
func TestWebCheck(t *testing.T) {
	ctl, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	var asked, followed atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Add(1) }))
	defer other.Close()
	var host atomic.Value
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		host.Store(r.Host + r.URL.Path + fmt.Sprint(r.Header["Proxy-Authorization"]))
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer site.Close()
	u, _ := url.Parse(site.URL)
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	l.s.cfg.WebPort = port // nothing runs yet

	one, two := c.add("one", controlURL), c.add("two", controlURL)
	check := func(id, node string) (w protocol.WebCheck) {
		t.Helper()
		c.must(protocol.MethodAccountWebCheck, protocol.DeviceParams{ID: id, Node: node}, &w)
		return w
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountWebCheck, protocol.DeviceParams{ID: one.ID, Node: "x"})
	for _, a := range []protocol.Account{one, two} {
		c.start(a.ID)
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	}
	two = c.until("two is up", two.ID, up)
	// A name in the tailnet, so that it also shows that names work.
	const name = "web-of-two.example.test"
	changeNode(t, ctl, two.Self.ID, func(n *tailcfg.Node) { n.Name = name + "." })
	one = c.until("one sees the name of two", one.ID, func(a protocol.Account) bool {
		return up(a) && len(a.Peers) == 1 && a.Peers[0].Name == name
	})

	want := protocol.WebCheck{
		URL: fmt.Sprintf("http://%s:%d/", name, port), Result: protocol.WebAnswered, Status: http.StatusFound, Redirect: other.URL,
	}
	ask := func(what string) {
		t.Helper()
		var got protocol.WebCheck
		before := asked.Load()
		for range 5 { // right after a start the device may not be reachable
			if got = check(one.ID, two.Self.ID); got.Result == protocol.WebAnswered {
				break
			}
		}
		if got != want || asked.Load() != before+1 || host.Load() != strings.TrimPrefix(want.URL, "http://")+"[]" {
			t.Errorf("%s: got %+v, want %+v; the page was asked %d times, the last was %v", what, got, want, asked.Load()-before, host.Load())
		}
	}
	ask("a page")

	// Only other devices of the tailnet can be chosen.
	for _, node := range []string{"", "x", one.Self.ID, name, u.Host} {
		c.wantCode(protocol.CodeState, protocol.MethodAccountWebCheck, protocol.DeviceParams{ID: one.ID, Node: node})
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountWebCheck, protocol.DeviceParams{ID: "none", Node: two.Self.ID})

	// With a password, which is not in the answer. And an address if the
	// control server gives no name, even if the owner calls the device so.
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGenerate}, nil)
	one = restarted(c, one)
	ask("with a password")
	site.Close()
	// Over SOCKS5 tailscaled says only "general failure" for a refused
	// connection (its HTTP proxy said why). The check still fails with a
	// reason, but cannot tell "refused" from other failures: a core limit.
	if got := check(one.ID, two.Self.ID); got.Result != protocol.WebFailed || !strings.Contains(got.Error, "SOCKS server failure") {
		t.Errorf("after the page has ended: %+v", got)
	}
	changeNode(t, ctl, two.Self.ID, func(n *tailcfg.Node) { n.Name = "" })
	c.until("no name", one.ID, func(a protocol.Account) bool { return len(a.Peers) == 1 && a.Peers[0].Name != name })
	got := check(one.ID, two.Self.ID)
	if at, err := url.Parse(got.URL); err != nil || at.Hostname() != two.Self.IPs[0] || !isTailnet(at.Hostname()) {
		t.Errorf("without a name it opened %q, want %s", got.URL, two.Self.IPs[0])
	}

	// Not connected, the proxy would connect directly.
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: new(false)}, nil)
	c.until("disconnected", one.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	c.wantCode(protocol.CodeState, protocol.MethodAccountWebCheck, protocol.DeviceParams{ID: one.ID, Node: two.Self.ID})
	if n := followed.Load(); n != 0 {
		t.Errorf("a redirect was followed %d times", n)
	}
}

func isTailnet(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && !ip.IsLoopback() && net.ParseIP(host) != nil
}

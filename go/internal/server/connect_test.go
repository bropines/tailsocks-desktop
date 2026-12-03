package server

import (
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Without a profile, so before the first login and after a logout, the control
// server of tailscaled is Tailscale's own. An account of another server must
// never ask that one, whatever it is told. The proxy notices each attempt, and
// connects to this computer instead of what it is asked for.
func TestConnectOnlyToItsServer(t *testing.T) {
	ctl, controlURL := localControl(t)
	p := newHTTPProxy(t, "", "")
	root := tempRoot(t)
	startEnv(t, root, plainEnviron("HTTP_PROXY=http://"+p.addr, "HTTPS_PROXY=http://"+p.addr))
	c := connect(t, root)
	yes, no := true, false
	a := c.add("one", controlURL)
	c.start(a.ID)
	on := protocol.SetParams{ID: a.ID, Connected: &yes}
	refused := func(when string) {
		t.Helper()
		c.wantCode(protocol.CodeState, protocol.MethodAccountSet, on)
		time.Sleep(2 * time.Second) // time to ask a server
		if now := c.account(a.ID); now.LoginURL != "" {
			t.Errorf("%s: there is the link %q for a login", when, now.LoginURL)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		for target := range p.targets {
			if strings.Contains(target, "tailscale.com") {
				t.Errorf("%s: it asked %s", when, target)
			}
		}
	}
	refused("before the first login")

	ctl.RequireAuth = true
	login := func() {
		t.Helper()
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
		first := c.until("the link", a.ID, func(a protocol.Account) bool { return a.LoginURL != "" }).LoginURL
		// During the login its server is set, so this still works. tailscaled
		// then begins again, with a new key and a new link.
		c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, Connected: &no}, nil)
		c.must(protocol.MethodAccountSet, on, nil)
		link := c.until("a new link", a.ID, func(a protocol.Account) bool {
			return a.LoginURL != "" && a.LoginURL != first
		}).LoginURL
		if !strings.HasPrefix(link, controlURL+"/") || !ctl.CompleteAuth(link) {
			t.Fatalf("the link is %s, and the server is %s", link, controlURL)
		}
		a = c.until("up", a.ID, up)
	}
	login()
	// With a profile it connects as always.
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, Connected: &no}, nil)
	c.until("disconnected", a.ID, func(a protocol.Account) bool { return a.State == "Stopped" })
	c.must(protocol.MethodAccountSet, on, nil)
	c.until("connected again", a.ID, up)

	c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: a.ID}, nil)
	c.until("logged out", a.ID, loggedOut)
	refused("after a logout")
	killDaemon(t, a.PID)
	c.until("it runs again", a.ID, func(b protocol.Account) bool { return loggedOut(b) && b.PID != a.PID })
	refused("after a logout and a restart")
	login()
}

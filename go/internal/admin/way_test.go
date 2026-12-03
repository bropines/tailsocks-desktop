package admin

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func guarded(id, exitNode string) protocol.Account {
	return protocol.Account{
		ID: id, Name: "Account " + id, ExitNode: exitNode, Prefs: &protocol.Prefs{},
		Options: protocol.Options{KillSwitch: true},
	}
}

func TestGuards(t *testing.T) {
	unknown := guarded("unknown", "")
	unknown.Prefs = nil // it does not run, or has not said it yet
	blocking := guarded("blocking", "")
	blocking.KillSwitch = &protocol.KillSwitch{Blocking: true}
	off := guarded("off", "nExit")
	off.Options.KillSwitch = false
	var found []string
	for _, g := range guards([]protocol.Account{guarded("on", "nExit"), guarded("none", ""), unknown, blocking, off}) {
		found = append(found, g.ID)
	}
	same(t, "guards", found, []string{"on", "unknown", "blocking"})
}

// Nothing goes around a protected exit node without a yes to exactly that.
func TestKillSwitchAsksFirst(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, oneDevice)
	get := func() error {
		_, err := c.devices(true)
		return err
	}
	if err := get(); err != nil || c.profile().Ask != nil {
		t.Fatalf("without a kill switch: %v", err)
	}
	connected := len(c.direct)
	c.api.paths()

	// The connection from before is still open, but it is not used.
	c.host.set(guarded("one", "nExit"))
	wantCode(t, get(), protocol.CodeAdminAsk)
	if len(c.direct) != connected || len(c.api.paths()) != 0 {
		t.Fatal("it was sent before the answer")
	}
	ask := c.profile().Ask
	if ask == nil || ask.Plain {
		t.Fatalf("%+v", ask)
	}
	same(t, "guards", ask.Guards, []protocol.AdminGuard{{ID: "one", Name: "Account one"}})
	_, err := c.Allow(c.id, "another question")
	wantCode(t, err, protocol.CodeAdminChanged)
	wantCode(t, get(), protocol.CodeAdminAsk)
	if _, err := c.Allow(c.id, ask.Key); err != nil || c.profile().Ask != nil {
		t.Fatalf("%v, %+v", err, c.profile())
	}
	if err := get(); err != nil {
		t.Fatal(err)
	}

	// One more account is another question.
	c.host.set(guarded("one", "nExit"), guarded("two", "nOther"))
	wantCode(t, get(), protocol.CodeAdminAsk)
	if _, err := c.Allow(c.id, ask.Key); err == nil {
		t.Error("the old answer was taken")
	}

	// The proxy of a protected account needs no question. A direct
	// connection is never the way out if that fails.
	c.Console.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Error("it connected directly")
		return nil, errors.New("not directly")
	}
	via := func(account string) {
		t.Helper()
		p := protocol.AdminProfileParams{Profile: c.id, Name: "Test", Kind: kindToken, Via: account}
		if _, err := c.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	via("two")
	if err := get(); err != nil || len(c.host.via) != 1 || c.host.via[0] != "two api.tailscale.com:443" {
		t.Errorf("%v, %v", err, c.host.via)
	}
	works := c.host.to
	c.Console.mu.Lock()
	c.sessions[c.id].conns.close()
	c.Console.mu.Unlock()
	c.host.to = func(context.Context) (net.Conn, error) { return nil, errors.New("the account is stopped") }
	err = get()
	wantCode(t, err, protocol.CodeAdminNoAnswer)
	if !strings.Contains(err.Error(), "the account is stopped") {
		t.Errorf("%v", err)
	}
	c.host.to = works

	// Another account leaves this computer past the protected ones.
	c.host.set(guarded("one", "nExit"), guarded("two", ""))
	wantCode(t, get(), protocol.CodeAdminAsk)
	c.host.set(guarded("one", "nExit"))
	wantCode(t, get(), protocol.CodeState) // "two" is gone
	if p := c.profile(); p.Problem == "" || p.Ask != nil {
		t.Errorf("%+v", p)
	}
}

func TestPlainHTTPAsksOnlyOnTheInternet(t *testing.T) {
	for url, want := range map[string]bool{
		"http://203.0.113.5:8080":     true,
		"http://headscale.example":    true,
		"https://headscale.example":   false,
		"http://192.168.1.5":          false,
		"http://hs.example.ts.net":    false,
		"http://headscale:8080":       false,
		"http://127.0.0.1:8080/hs":    false,
		"http://[fd7a:115c:a1e0::1]/": false,
	} {
		c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, URL: url})
		if ask := c.profile().Ask; (ask != nil) != want || ask != nil && !ask.Plain {
			t.Errorf("%s: %+v", url, ask)
		}
		if !want {
			continue
		}
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeAdminAsk)
		if len(c.api.paths()) != 0 {
			t.Error("the key was sent before the answer")
		}
	}
	// A server on this computer is no way out of it.
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, URL: "http://localhost:8080"})
	c.host.set(guarded("one", "nExit"))
	if ask := c.profile().Ask; ask != nil {
		t.Errorf("%+v", ask)
	}
}

func TestProxyOfTheEnvironment(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
	for _, tt := range []struct {
		env, shown string
		problem    bool
		plain      bool
	}{
		{env: ""},
		{env: "HTTPS_PROXY=http://proxy.lan:3128"}, // for https only
		{env: "HTTP_PROXY=http://me:secret@proxy.lan:3128", shown: "http://proxy.lan:3128"},
		{env: "all_proxy=socks5h://proxy.example:1080", shown: "socks5h://proxy.example:1080", plain: true},
		{env: "HTTP_PROXY=http://proxy.lan:3128 NO_PROXY=.lan"},
		{env: "HTTP_PROXY=gopher://me:secret@x", problem: true},
	} {
		c.environ = strings.Fields(tt.env)
		p := c.profile()
		plain := p.Ask != nil && p.Ask.Plain
		if p.Proxy != tt.shown || (p.Problem != "") != tt.problem || plain != tt.plain || strings.Contains(text(t, p), "me:secret") {
			t.Errorf("%s: %+v", tt.env, p)
		}
	}
	c.environ = []string{"HTTP_PROXY=gopher://me:secret@x"}
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeState)
	if len(c.direct) != 0 {
		t.Error("it connected without the proxy")
	}
}

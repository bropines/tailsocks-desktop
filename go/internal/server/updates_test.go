package server

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The layer asks only when a client wants it. The package update tests the
// answers. Here nothing is ever connected.
func TestUpdates(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron("ALL_PROXY=socks5h://me:secret@proxy.lan:1080"))
	var dialed atomic.Int32
	l.s.updates.Dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		dialed.Add(1)
		return nil, errors.New("no way to " + addr)
	}
	c := connect(t, root)
	const proxy = "socks5h://proxy.lan:1080"
	var p protocol.UpdateProxy
	c.must(protocol.MethodUpdateProxy, protocol.UpdateProxyParams{}, &p)
	if p != (protocol.UpdateProxy{Proxy: proxy, Source: protocol.UpdateSourceEnv}) {
		t.Errorf("the proxy: %+v", p)
	}
	if n := dialed.Load(); n != 0 {
		t.Errorf("it connected %d times before it was asked to", n)
	}
	var u protocol.UpdateCheck
	c.must(protocol.MethodUpdateCheck, protocol.UpdateParams{Version: "0.1.0"}, &u)
	if u.Result != protocol.UpdateFailed || !strings.Contains(u.Error, "no way to proxy.lan:1080") || u.Proxy != proxy || dialed.Load() != 1 {
		t.Errorf("the check: %+v, it connected %d times", u, dialed.Load())
	}
	if strings.Contains(c.raw.String()+l.log.String(), "secret") {
		t.Error("the proxy's password got out")
	}
}

// The way through an account uses its SOCKS5 port, with or without the HTTP proxy, and says why it cannot.
func TestUpdateThroughAccount(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("route", "")
	if _, err := l.s.accountProxy("nobody"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("no account: %v", err)
	}
	var stored account.Account
	for _, x := range l.s.store.List() {
		if x.ID == a.ID {
			stored = x
		}
	}
	got, err := l.s.accountProxy(a.ID)
	if stored.Enabled {
		if want := "socks5h://127.0.0.1:" + strconv.Itoa(stored.SocksPort); err != nil || got != want {
			t.Errorf("%q, %v, want %q", got, err, want)
		}
	} else if err == nil || !strings.Contains(err.Error(), "turned off") || got != "" {
		t.Errorf("%q, %v", got, err)
	}
	var p protocol.UpdateProxy
	route := &protocol.UpdateRoute{Mode: protocol.UpdateRouteAccount, Account: "nobody"}
	c.must(protocol.MethodUpdateProxy, protocol.UpdateProxyParams{Route: route}, &p)
	if p.Proxy != "" || !strings.Contains(p.Error, "does not exist") {
		t.Errorf("through nobody: %+v", p)
	}
}

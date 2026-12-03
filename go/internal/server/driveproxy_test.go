package server

import (
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// It is open as long as the layer, with the same port and password each time,
// and gone with its account. No account is started.
func TestDriveProxy(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a, other := c.add("a", ""), c.add("b", "")
	yes := true
	c.wantCode(protocol.CodeBadRequest, protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: a.ID})
	c.wantCode(protocol.CodeNotFound, protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: "none", On: &yes})
	c.wantCode(protocol.CodeState, protocol.MethodDriveProxyLogin, protocol.AccountParams{ID: a.ID})
	if p := c.account(a.ID).DriveProxy; p == nil || p.State != protocol.DriveProxyOff {
		t.Fatalf("at first: %+v", p)
	}

	c.must(protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: a.ID, On: &yes}, nil)
	opened := c.until("open", a.ID, func(a protocol.Account) bool { return a.DriveProxy.State == protocol.DriveProxyOpen }).DriveProxy
	var login protocol.ProxyAuth
	c.must(protocol.MethodDriveProxyLogin, protocol.AccountParams{ID: a.ID}, &login)
	status := func(password string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, "http://"+opened.Addr, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(login.User, password)
		resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := status("wrong"); got != http.StatusUnauthorized {
		t.Errorf("with a wrong password: %d", got)
	}
	if got := status(login.Password); got != http.StatusServiceUnavailable {
		t.Errorf("without tailscaled: %d", got)
	}

	// No setting of any account opens its port to a tailnet.
	_, port, err := net.SplitHostPort(opened.Addr)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{a.ID, other.ID} {
		why := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountSettings, protocol.SettingsParams{ID: id, OpenPorts: &port})
		if !strings.Contains(why, "WebDAV") {
			t.Errorf("the reason: %s", why)
		}
	}

	l.close(t)
	if conn, err := net.Dial("tcp", opened.Addr); err == nil {
		conn.Close()
		t.Error("it is open without a layer")
	}
	startEnv(t, root, plainEnviron())
	c = connect(t, root)
	next := c.until("open again", a.ID, func(a protocol.Account) bool { return a.DriveProxy.State == protocol.DriveProxyOpen })
	if next.DriveProxy.Addr != opened.Addr {
		t.Errorf("its address was %s and is %s", opened.Addr, next.DriveProxy.Addr)
	}
	if got := status(login.Password); got != http.StatusServiceUnavailable {
		t.Errorf("with the password of the last layer: %d", got)
	}
	// If its own proxy counted as another program, this would be an error.
	c.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: a.ID}, nil)
	if conn, err := net.Dial("tcp", opened.Addr); err == nil {
		conn.Close()
		t.Error("it is open without its account")
	}
}

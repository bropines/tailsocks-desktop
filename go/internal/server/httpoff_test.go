package server

import (
	"net"
	"strconv"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A new account has no HTTP proxy, keeps its port, and gets that same port
// back when the proxy is turned on. SOCKS5 is not touched.
func TestNewAccountHasNoHTTPProxy(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	var a protocol.Account
	c.must(protocol.MethodAccountAdd, protocol.AddParams{Name: "one", ControlURL: "http://127.0.0.1:1"}, &a)
	if a.HTTPAddr != "" || !a.Options.HTTPOff || a.HTTPPort == 0 || a.SocksAddr == "" {
		t.Fatalf("a new account: %+v", a)
	}
	port := a.HTTPPort
	for _, off := range []bool{false, true} {
		c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, HTTPOff: &off}, nil)
		got := c.until("the account", a.ID, func(x protocol.Account) bool { return x.Options.HTTPOff == off })
		want := ""
		if !off {
			want = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		}
		if got.HTTPAddr != want || got.HTTPPort != port || got.Options.HTTPOff != off || got.SocksAddr != a.SocksAddr {
			t.Errorf("off=%v: %+v", off, got)
		}
	}
}

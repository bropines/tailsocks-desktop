package server

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestPACServesAndKeepsPort(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", "http://127.0.0.1:1")
	domains := []string{"example.test"}
	c.must(protocol.MethodSetPAC, protocol.PACParams{ID: a.ID, On: new(true), Domains: &domains}, nil)
	var view protocol.PAC
	c.must(protocol.MethodPAC, protocol.AccountParams{ID: a.ID}, &view)
	if view.State != "open" || !strings.HasPrefix(view.URL, "http://127.0.0.1:") {
		t.Fatalf("PAC: %+v", view)
	}
	url := view.URL
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "example.test") || !strings.Contains(string(body), "SOCKS5 "+a.SocksAddr) {
		t.Fatalf("PAC does not name its domain and proxy: %s", body)
	}
	c.must(protocol.MethodSetPAC, protocol.PACParams{ID: a.ID, On: new(false)}, nil)
	view = protocol.PAC{}
	c.must(protocol.MethodPAC, protocol.AccountParams{ID: a.ID}, &view)
	if view.On || view.URL != url || view.State != "off" {
		t.Fatalf("off: %+v", view)
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/proxy.pac")
	blocked, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	if err := c.call(protocol.MethodSetPAC, protocol.PACParams{ID: a.ID, On: new(true)}, nil); err == nil {
		t.Fatal("occupied PAC port was accepted")
	}
	view = protocol.PAC{}
	c.must(protocol.MethodPAC, protocol.AccountParams{ID: a.ID}, &view)
	if view.URL != url || view.State != "failed" || view.Problem == "" {
		t.Fatalf("occupied: %+v", view)
	}
	blocked.Close()
	l.s.checkPAC()
	view = protocol.PAC{}
	c.must(protocol.MethodPAC, protocol.AccountParams{ID: a.ID}, &view)
	if view.State != "open" || view.URL != url {
		t.Fatalf("retry: %+v", view)
	}
	l.close(t)
	restarted := start(t, root)
	restarted.s.checkPAC()
	c2 := connect(t, root)
	view = protocol.PAC{}
	c2.must(protocol.MethodPAC, protocol.AccountParams{ID: a.ID}, &view)
	if view.State != "open" || view.URL != url {
		t.Fatalf("after restart: %+v", view)
	}
}

// PAC names SOCKS5, unless the proxies have a password: a file holds none and
// browsers have no SOCKS5 login, so HTTP is named, or the file is refused.
func TestPACProxyChoice(t *testing.T) {
	for _, tt := range []struct {
		httpOff, password bool
		want              string // "" is an error
	}{
		{true, false, "SOCKS5 127.0.0.1:1055"},
		{false, false, "SOCKS5 127.0.0.1:1055"},
		{false, true, "PROXY 127.0.0.1:1056"},
		{true, true, ""},
	} {
		a := account.Account{SocksPort: 1055, HTTPPort: 1056}
		a.Options.HTTPOff = tt.httpOff
		if tt.password {
			a.Options.ProxyAuth = "rev"
		}
		script, err := pacScript(a, account.Settings{PACDomains: "example.com"})
		switch {
		case tt.want == "" && err == nil:
			t.Errorf("%+v: a PAC file with a script that cannot log in: %s", tt, script)
		case tt.want != "" && (err != nil || !strings.Contains(script, tt.want)):
			t.Errorf("%+v: %v\n%s", tt, err, script)
		case tt.want == "" && !strings.Contains(err.Error(), "HTTP proxy"):
			t.Errorf("the reason must say what to turn on: %v", err)
		}
	}
}

package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// nowhere is a public address that nothing can connect to, not even by sending
// a packet. But a testProxy connects to this computer instead, and no name is
// looked up. So it shows whether a proxy is used.
const nowhere = "255.255.255.255"

// TestOwnProxyOfRunning: a daemon uses a proxy of the environment, and only
// then that becomes a proxy of one of our accounts. The next layer must not
// let it go on.
func TestOwnProxyOfRunning(t *testing.T) {
	for _, tt := range []struct {
		scheme string
		new    func(t *testing.T, user, password string) *testProxy
		vars   []string
	}{
		{"http", newHTTPProxy, []string{"HTTP_PROXY", "HTTPS_PROXY"}},
		{"socks5", newSOCKS5, []string{"ALL_PROXY"}},
	} {
		t.Run(tt.scheme, func(t *testing.T) {
			t.Parallel()
			const password = "password-of-the-proxy"
			_, controlURL := localControl(t)
			p := tt.new(t, "me", password)
			var vars []string
			for _, name := range tt.vars {
				vars = append(vars, name+"="+tt.scheme+"://me:"+password+"@"+p.addr)
			}
			environ := plainEnviron(vars...)
			root := tempRoot(t)
			l := startEnv(t, root, environ)
			c := connect(t, root)
			other := c.add("other", "")
			a := c.add("a", "http://"+nowhere+":"+port(controlURL))
			c.start(a.ID)
			a = c.login(a.ID)
			// This is also the proof that another proxy is used as before.
			asked := p.grows(t, "control", controlURL, 0)
			inUse := tt.scheme + "://" + p.addr
			if a.ControlProxyInUse == nil || *a.ControlProxyInUse != inUse || a.ControlProxyIgnored != nil {
				t.Errorf("a proxy that is not ours: in use %v, ignored %q", a.ControlProxyInUse, a.ControlProxyIgnored)
			}
			l.close(t)

			path := filepath.Join(root, "accounts.json")
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			old := port(other.HTTPAddr)
			if !strings.Contains(string(b), old) {
				t.Fatalf("no port %s in %s", old, b)
			}
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(b), old, port(p.addr))), 0o600); err != nil {
				t.Fatal(err)
			}
			l2 := startEnv(t, root, environ)
			c2 := connect(t, root)
			got := c2.until("a new process has tried it directly", a.ID, func(now protocol.Account) bool {
				return now.PID != 0 && now.PID != a.PID && now.ControlProblem != nil
			})
			if got.ControlProxyInUse == nil || *got.ControlProxyInUse != "" || !slices.Equal(got.ControlProxyIgnored, []string{inUse}) {
				t.Errorf("our proxy: in use %v, ignored %q", got.ControlProxyInUse, got.ControlProxyIgnored)
			}
			if !strings.Contains(l2.log.String(), "ignored") || !strings.Contains(l2.log.String(), inUse) {
				t.Error("the layer's log does not say it")
			}
			if n := p.asked(controlURL); n != asked {
				t.Errorf("our own proxy was asked %d times more", n-asked)
			}
			if strings.Contains(c.raw.String()+c2.raw.String()+l.log.String()+l2.log.String(), password) {
				t.Error("the proxy's password is in a message or the layer's log")
			}
		})
	}
}

// TestOwnProxyLoop: the environment has the proxies of the account itself.
func TestOwnProxyLoop(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	_, controlURL := localControl(t)
	a := c.add("a", "http://"+nowhere+":"+port(controlURL))
	l.close(t)

	l = startEnv(t, root, plainEnviron("http_proxy="+a.HTTPAddr, "HTTPS_PROXY=http://"+a.HTTPAddr+"/", "ALL_PROXY=socks5h://"+a.SocksAddr))
	c = connect(t, root)
	want := []string{"http://" + a.HTTPAddr, "socks5h://" + a.SocksAddr}
	check := func(a protocol.Account) {
		t.Helper()
		if a.ControlProxyInUse == nil || *a.ControlProxyInUse != "" || !slices.Equal(a.ControlProxyIgnored, want) {
			t.Errorf("in use %v, ignored %q, want none and %q", a.ControlProxyInUse, a.ControlProxyIgnored, want)
		}
	}
	check(c.until("what the next start will do", a.ID, func(protocol.Account) bool { return true }))
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	a = c.until("it has tried", a.ID, func(a protocol.Account) bool { return a.ControlProblem != nil })
	check(a)
	b, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(a.ID), "logs", "tailscaled.log"))
	if err != nil || !strings.Contains(string(b), nowhere) {
		t.Errorf("this checks nothing: tailscaled never tried it, %v", err)
	}
	if strings.Contains(string(b), "using proxy") || strings.Contains(string(b), "http-proxy:") {
		t.Error("the account connects through itself")
	}
	l.close(t)

	// The next layer knows it from the process, not from its own variables.
	startEnv(t, root, plainEnviron())
	again := connect(t, root).until("found again", a.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessRunning })
	if again.PID != a.PID {
		t.Error("a daemon without a loop was restarted")
	}
	check(again)
}

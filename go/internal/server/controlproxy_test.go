package server

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/proxy"
	"tailscale.com/net/socks5"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

// testProxy is a SOCKS5 or HTTP proxy that counts what it is asked for. Every
// name leads to this computer, so nothing is looked up.
type testProxy struct {
	ln   net.Listener
	addr string

	mu      sync.Mutex
	targets map[string]int
	denied  int // wrong or no password, only for HTTP
}

func newTestProxy(t *testing.T) *testProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return &testProxy{ln: ln, addr: ln.Addr().String(), targets: map[string]int{}}
}

func (p *testProxy) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	p.mu.Lock()
	p.targets[addr]++
	p.mu.Unlock()
	var d net.Dialer
	return d.DialContext(ctx, "tcp", "127.0.0.1:"+port(addr))
}

func port(addr string) string { return addr[strings.LastIndexByte(addr, ':')+1:] }

// asked is how often the proxy was asked for something on the port of addr.
func (p *testProxy) asked(addr string) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for target, count := range p.targets {
		if port(target) == port(addr) {
			n += count
		}
	}
	return n
}

func (p *testProxy) String() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return fmt.Sprintf("%v, denied %d", maps.Clone(p.targets), p.denied)
}

func newSOCKS5(t *testing.T, user, password string) *testProxy {
	p := newTestProxy(t)
	s := &socks5.Server{Logf: logger.Discard, Dialer: p.dial, Username: user, Password: password}
	go s.Serve(p.ln)
	return p
}

func newHTTPProxy(t *testing.T, user, password string) *testProxy {
	p := newTestProxy(t)
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user != "" && r.Header.Get("Proxy-Authorization") != want {
			p.mu.Lock()
			p.denied++
			p.mu.Unlock()
			w.Header().Set("Proxy-Authenticate", `Basic realm="test"`)
			http.Error(w, "no", http.StatusProxyAuthRequired)
			return
		}
		d, err := p.dial(r.Context(), "tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer d.Close()
		c, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		if r.Method == http.MethodConnect {
			io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		} else {
			// One request for each connection, so that an upgrade works too.
			r.Header.Del("Proxy-Authorization")
			if r.Header.Get("Upgrade") == "" {
				r.Header.Set("Connection", "close")
			}
			r.Write(d)
		}
		go func() {
			io.Copy(d, buf)
			d.Close()
		}()
		io.Copy(c, d)
	})}
	t.Cleanup(func() { s.Close() })
	go s.Serve(p.ln)
	return p
}

// noUserTraffic checks that the account's SOCKS5 and HTTP proxies make a
// user's connection without p. Nothing can connect to the address, not even
// by sending a packet. But p would connect to this computer instead.
func (p *testProxy) noUserTraffic(t *testing.T, a protocol.Account) {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the user's request came through the control proxy")
	}))
	defer site.Close()
	target := "255.255.255.255:" + port(site.Listener.Addr().String())
	d, err := proxy.SOCKS5("tcp", a.SocksAddr, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := d.Dial("tcp", target); err == nil {
		c.Close()
		t.Error("SOCKS5 made a connection")
	} else if !strings.Contains(err.Error(), "SOCKS server failure") {
		t.Errorf("the account's SOCKS5 proxy did not try it: %v", err)
	}
	c := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: a.HTTPAddr}), DisableKeepAlives: true,
	}}
	r, err := c.Get("http://" + target)
	if err != nil {
		t.Fatalf("the account's HTTP proxy does not answer: %v", err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusBadGateway {
		t.Errorf("the account's HTTP proxy: %s", r.Status)
	}
	if n := p.asked(target); n != 0 {
		t.Errorf("the user's traffic went through the control proxy %d times", n)
	}
}

// plainEnviron is our environment without any proxy, and with the variables.
func plainEnviron(vars ...string) (env []string) {
	for _, s := range os.Environ() {
		name, _, _ := strings.Cut(s, "=")
		if !strings.HasSuffix(strings.ToUpper(name), "_PROXY") {
			env = append(env, s)
		}
	}
	return append(env, vars...)
}

func startEnv(t *testing.T, root string, environ []string, env ...string) *layer {
	t.Helper()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var err error
	l.s, err = New(Options{
		Root: root, Tailscaled: tailscaled(t), Version: "test", Logf: l.log.logf,
		Env: append([]string{"TS_DISABLE_PORTMAPPER=1"}, env...), Environ: environ,
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() {
		logs, _ := filepath.Glob(filepath.Join(root, "accounts", "*", "logs", "tailscaled.log"))
		for _, path := range logs {
			b, _ := os.ReadFile(path)
			if strings.Contains(string(b), "DetectCaptivePortal") {
				t.Errorf("%s: tailscaled asked public servers, see localControl", path)
			}
			if t.Failed() {
				t.Logf("%s:\n%s", path, b[max(0, len(b)-6000):])
			}
		}
		if t.Failed() {
			t.Logf("layer log:\n%s", l.log)
		}
		l.close(t)
	})
	return l
}

// localControl is control, but a problem does not make tailscaled look for a
// captive portal: that asks controlplane.tailscale.com and other public
// servers. It only does so in the state Running, and then it has a network
// map with this attribute, perhaps a stored one.
func localControl(t *testing.T) (*testcontrol.Server, string) {
	integ.Need(t)
	t.Helper()
	c, controlURL := control(t)
	c.DefaultNodeCapabilities = &tailcfg.NodeCapMap{nodecap.DisableCaptivePortalDetection: nil}
	return c, controlURL
}

// derp gives the relay's port, and sets a name that only a proxy understands.
func derp(ctl *testcontrol.Server, name string) (addr string) {
	for _, r := range ctl.DERPMap.Regions {
		for _, n := range r.Nodes {
			if name != "" {
				n.HostName = name
			}
			addr = fmt.Sprintf(":%d", n.DERPPort)
		}
	}
	return addr
}

func (c *conn) control(p protocol.ControlParams) {
	c.t.Helper()
	c.must(protocol.MethodAccountControl, p, nil)
}

func (c *conn) login(id string) protocol.Account {
	c.t.Helper()
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: id, AuthKey: "any"}, nil)
	return c.until("up", id, up)
}

// newUp waits for a new process that is up.
func (c *conn) newUp(old protocol.Account) protocol.Account {
	c.t.Helper()
	return c.until("a new process is up", old.ID, func(a protocol.Account) bool { return up(a) && a.PID != old.PID })
}

func killDaemon(t *testing.T, pid int) {
	t.Helper()
	p, err := os.FindProcess(pid)
	if err == nil {
		err = p.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
}

// grows waits until p was asked for addr more often than before.
func (p *testProxy) grows(t *testing.T, what, addr string, before int) int {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if n := p.asked(addr); n > before {
			return n
		}
	}
	t.Fatalf("%s did not go through the proxy: %s", what, p)
	return 0
}

// The control server is at 0.0.0.0 here, which is this computer. Windows itself
// connects nowhere for it, but Go takes loopback then, so tailscaled does too.
func TestControlProxy(t *testing.T) {
	for _, tt := range []struct {
		scheme, user, password string
		new                    func(t *testing.T, user, password string) *testProxy
	}{
		{"socks5", "", "", newSOCKS5},
		{"socks5h", "me@home", "p:a/s@s%w?o#rd-of-this-test", newSOCKS5},
		{"http", "", "", newHTTPProxy},
		{"http", "me@home", "p:a/s@s%w?o#rd-of-this-test", newHTTPProxy},
	} {
		t.Run(tt.scheme+" "+tt.user, func(t *testing.T) {
			t.Parallel()
			ctl, controlURL := localControl(t)
			name := ""
			if tt.scheme == "http" {
				name = "derp.invalid"
			}
			relay := derp(ctl, name)
			server := strings.TrimPrefix(controlURL, "http://")
			// A loopback address would never go through an HTTP proxy.
			controlURL = "http://0.0.0.0:" + port(server)
			p, system := tt.new(t, tt.user, tt.password), newHTTPProxy(t, "", "")
			// The system's settings must never win against the account's.
			environ := plainEnviron("HTTP_PROXY=http://"+system.addr, "HTTPS_PROXY=http://"+system.addr, "NO_PROXY=*", "no_proxy=*")

			root := tempRoot(t)
			l := startEnv(t, root, environ)
			c := connect(t, root)
			one, two := c.add("one", controlURL), c.add("two", controlURL)
			address := &url.URL{Scheme: tt.scheme, Host: p.addr}
			if tt.user != "" {
				address.User = url.UserPassword(tt.user, tt.password)
			}
			full := address.String()
			c.control(protocol.ControlParams{ID: one.ID, Proxy: &full})
			c.start(one.ID)
			one = c.login(one.ID)
			inUse := tt.scheme + "://" + p.addr
			if one.ControlProxyInUse == nil || *one.ControlProxyInUse != inUse || one.Options.ControlProxyPassword != (tt.password != "") {
				t.Errorf("the account: %+v, in use %v", one.Options, one.ControlProxyInUse)
			}
			nControl := p.grows(t, "control", server, 0)
			nRelay := p.grows(t, "the relay", relay, 0)
			p.noUserTraffic(t, one)

			// The other account has its own setting. Private addresses do not
			// go through the system's proxy, so it is connected directly.
			c.start(two.ID)
			two = c.login(two.ID)
			if n := p.asked(server); n != nControl {
				t.Errorf("the second account used the first one's proxy: %s", p)
			}
			if two.ControlProxyInUse == nil || *two.ControlProxyInUse != "" || two.Options.ControlProxy != "" {
				t.Errorf("the second account: %+v, %v", two.Options, two.ControlProxyInUse)
			}

			// The same again restarts nothing.
			c.control(protocol.ControlParams{ID: one.ID, Proxy: &full})
			if a := c.until("one", one.ID, func(protocol.Account) bool { return true }); a.PID != one.PID {
				t.Error("a change that changes nothing restarted the daemon")
			}

			// The daemon crashes.
			killDaemon(t, one.PID)
			one = c.newUp(one)
			nControl = p.grows(t, "control after a crash", server, nControl)
			nRelay = p.grows(t, "the relay after a crash", relay, nRelay)

			// The layer ends. The next one has another environment, finds the
			// daemon, and knows what it uses.
			l.close(t)
			l2 := startEnv(t, root, plainEnviron())
			c2 := connect(t, root)
			if a := c2.until("found again", one.ID, up); a.PID != one.PID || a.ControlProxyInUse == nil || *a.ControlProxyInUse != inUse {
				t.Errorf("after a restart of the layer: %+v, in use %v", a, a.ControlProxyInUse)
			}
			// Both end at once.
			l2.close(t)
			killDaemon(t, one.PID)
			l3 := startEnv(t, root, environ)
			c3 := connect(t, root)
			one = c3.newUp(one)
			p.grows(t, "control after a crash of both", server, nControl)
			p.grows(t, "the relay after a crash of both", relay, nRelay)
			p.noUserTraffic(t, one)

			if tt.password != "" {
				said := c.raw.String() + c2.raw.String() + c3.raw.String() + l.log.String() + l2.log.String() + l3.log.String()
				noSecret(t, root, tt.user, tt.password, said)
			}

			// No proxy at all. Then the password is deleted too.
			c3.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
			nControl = p.asked(server)
			none := "none"
			c3.control(protocol.ControlParams{ID: one.ID, Proxy: &none})
			c3.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
			one = c3.newUp(one)
			if one.Options.ControlProxy != none || one.Options.ControlProxyPassword || one.ControlProxyInUse == nil || *one.ControlProxyInUse != "" {
				t.Errorf("none: %+v, %v", one.Options, one.ControlProxyInUse)
			}
			if secrets, _ := filepath.Glob(filepath.Join(root, "accounts", one.ID, "control-proxy-*")); len(secrets) != 0 {
				t.Errorf("the password is still there: %q", secrets)
			}
			if n := p.asked(server); n != nControl {
				t.Errorf("there should be no proxy, but it was asked: %s", p)
			}
			if n := system.asked(server); n != 0 {
				t.Errorf("the system's proxy was used: %s", system)
			}
		})
	}
}

// noSecret looks for the password, also as it is in an address and in a
// header, in what was said and in all files except its own one.
func noSecret(t *testing.T, root, user, secret, said string) {
	t.Helper()
	header := base64.StdEncoding.EncodeToString([]byte(user + ":" + secret))
	forms := []string{secret, strings.TrimPrefix(url.UserPassword("", secret).String(), ":"), header[:14]}
	has := func(s string) bool {
		for _, form := range forms {
			if strings.Contains(s, form) {
				return true
			}
		}
		return false
	}
	if has(said) {
		t.Error("a message or the layer's log has the password")
	}
	own, found := 0, ""
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		own, found = 0, "" // the log is covered within seconds
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			// Windows lets nobody read the layer's lock file. It is empty.
			if err != nil || !d.Type().IsRegular() || path == filepath.Join(root, "lock") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), "control-proxy-") {
				own++
				fi, err := os.Stat(path)
				if err != nil {
					return err
				}
				if string(b) != secret {
					t.Errorf("%s does not have the password", path)
				}
				// On Windows these bits say nothing about who may read it.
				if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
					t.Errorf("%s: %v", path, fi.Mode())
				}
			} else if has(string(b)) {
				found = path
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if found == "" {
			break
		}
	}
	if found != "" {
		t.Errorf("%s has the password", found)
	}
	if own != 1 {
		t.Errorf("%d files for the password, want 1", own)
	}
}

func TestSystemControlProxy(t *testing.T) {
	const password = "password-of-the-system"
	for _, scheme := range []string{"http", "socks5"} {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()
			ctl, controlURL := localControl(t)
			server := strings.TrimPrefix(controlURL, "http://")
			relay := derp(ctl, "")
			var p *testProxy
			var environ []string
			if scheme == "http" {
				derp(ctl, "derp.invalid")
				p = newHTTPProxy(t, "me", password)
				full := "http://me:" + password + "@" + p.addr
				environ = plainEnviron("HTTP_PROXY="+full, "HTTPS_PROXY="+full)
			} else {
				p = newSOCKS5(t, "me", password)
				environ = plainEnviron("ALL_PROXY=socks5://me:" + password + "@" + p.addr)
			}
			root := tempRoot(t)
			l := startEnv(t, root, environ)
			c := connect(t, root)

			// A public one is asked through the proxy, as before. With SOCKS5
			// tailscaled would have to look up the name.
			a := c.add("public", "http://control.invalid:"+port(server))
			if a.ControlProxyInUse == nil || *a.ControlProxyInUse != scheme+"://"+p.addr {
				t.Errorf("the system's proxy is not shown: %v", a.ControlProxyInUse)
			}
			if scheme == "http" {
				c.start(a.ID)
				a = c.login(a.ID)
				p.grows(t, "control", server, 0)
				p.grows(t, "the relay", relay, 0)
				p.noUserTraffic(t, a)
				c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
				b, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(a.ID), "logs", "tailscaled.log"))
				if err != nil || strings.Contains(string(b), password) {
					t.Errorf("the system's password is in tailscaled's log, %v", err)
				}
				// Patch 90: tailscaled itself leaves out both, so there is
				// nothing for the layer or patch 66 to cover.
				if !strings.Contains(string(b), "http://redacted@"+p.addr) || strings.Contains(string(b), "//me:") {
					t.Error("tailscaled's log does not have the proxy without its name and password")
				}
			}

			// A private one is not.
			before := p.asked(server)
			private := c.add("private", "http://0.0.0.0:"+port(server))
			c.start(private.ID)
			private = c.login(private.ID)
			if n := p.asked(server); n != before || private.ControlProxyInUse == nil || *private.ControlProxyInUse != "" {
				t.Errorf("a private control server was asked through the system's proxy: %s, in use %v", p, private.ControlProxyInUse)
			}
			p.noUserTraffic(t, private)
			if strings.Contains(c.raw.String()+l.log.String(), password) {
				t.Error("the system's password is in a message or the layer's log")
			}
		})
	}
}

func TestControlParams(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("a", "")
	str := func(s string) *string { return &s }
	const secret = "secret-of-this-test"
	wrong := func(p protocol.ControlParams) {
		t.Helper()
		p.ID = a.ID
		if m := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountControl, p); strings.Contains(m, secret) {
			t.Errorf("the error has the password: %s", m)
		}
	}
	wrong(protocol.ControlParams{})
	wrong(protocol.ControlParams{Proxy: str("proxy:1080")})
	wrong(protocol.ControlParams{Proxy: str("http://me:" + secret + "#@proxy:80")})
	wrong(protocol.ControlParams{Password: str(secret)}) // there is no proxy
	wrong(protocol.ControlParams{Proxy: str("http://proxy:80"), Password: str(secret)})
	wrong(protocol.ControlParams{DNSServers: str("dns.example")})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountControl, protocol.ControlParams{ID: "none", Proxy: str("")})

	view := func() protocol.Account { return l.s.instances[a.ID].View() }
	if o := view().Options; o != (protocol.Options{}) {
		t.Errorf("a refused change was made: %+v", o)
	}
	yes := true
	c.control(protocol.ControlParams{
		ID: a.ID, Proxy: str("http://me@127.0.0.1:1"), Password: str(secret),
		DNSServers: str("9.9.9.9 ::ffff:192.168.1.1"), DNSRescueOff: &yes, DNSWithoutControlProxy: &yes,
	})
	want := protocol.Options{
		ControlProxy: "http://me@127.0.0.1:1", ControlProxyPassword: true,
		DNSServers: "9.9.9.9,192.168.1.1", DNSRescueOff: true, DNSWithoutControlProxy: true,
	}
	if o := view().Options; o != want {
		t.Errorf("%+v, want %+v", o, want)
	}
	noSecret(t, root, "me", secret, c.raw.String()+l.log.String())

	// Without the password nothing is started: it must not become a direct
	// connection.
	secrets, _ := filepath.Glob(filepath.Join(root, "accounts", a.ID, "control-proxy-*"))
	if len(secrets) != 1 {
		t.Fatalf("%q", secrets)
	}
	if err := os.Remove(secrets[0]); err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	b := c.until("a reason", a.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessWaiting })
	if b.PID != 0 || !strings.Contains(b.Problem, "password") {
		t.Errorf("%+v", b)
	}
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)

	// Another address never gets the old password.
	c.control(protocol.ControlParams{ID: a.ID, Password: str(secret)})
	c.control(protocol.ControlParams{ID: a.ID, Proxy: str("http://me@127.0.0.1:2")})
	if o := view().Options; o.ControlProxyPassword || o.DNSServers != want.DNSServers {
		t.Errorf("%+v", o)
	}
	if secrets, _ := filepath.Glob(filepath.Join(root, "accounts", a.ID, "control-proxy-*")); len(secrets) != 0 {
		t.Errorf("the password is still there: %q", secrets)
	}
}

package admin

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	socksAt       = "proxy.example:1080"
	socksPassword = "pass word/Example?1"
)

// fakeSocks is a SOCKS5 proxy on this computer, which connects everything to
// the fake API.
type fakeSocks struct {
	to     func(context.Context) (net.Conn, error)
	mu     sync.Mutex
	refuse bool
	logins []string // "name password", or "" without them
	asked  []string // host:port
}

func (f *fakeSocks) serve(conn net.Conn) {
	defer conn.Close()
	read := func(n int) []byte {
		b := make([]byte, n)
		if _, err := io.ReadFull(conn, b); err != nil {
			return make([]byte, n)
		}
		return b
	}
	methods := read(int(read(2)[1]))
	login := ""
	if bytes.IndexByte(methods, 2) >= 0 {
		_, _ = conn.Write([]byte{5, 2})
		name := string(read(int(read(2)[1])))
		login = name + " " + string(read(int(read(1)[0])))
		_, _ = conn.Write([]byte{1, 0})
	} else {
		_, _ = conn.Write([]byte{5, 0})
	}
	host := ""
	switch kind := read(4)[3]; kind {
	case 1:
		host = net.IP(read(4)).String()
	case 3:
		host = string(read(int(read(1)[0])))
	case 4:
		host = net.IP(read(16)).String()
	}
	port := binary.BigEndian.Uint16(read(2))
	f.mu.Lock()
	f.logins = append(f.logins, login)
	f.asked = append(f.asked, net.JoinHostPort(host, itoa(port)))
	refuse := f.refuse
	f.mu.Unlock()
	if refuse {
		_, _ = conn.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	api, err := f.to(context.Background())
	if err != nil {
		return
	}
	defer api.Close()
	_, _ = conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	go func() {
		_, _ = io.Copy(api, conn)
		api.Close()
	}()
	_, _ = io.Copy(conn, api)
}

func itoa(n uint16) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (f *fakeSocks) seen() (logins, asked []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	logins, asked = f.logins, f.asked
	f.logins, f.asked = nil, nil
	return logins, asked
}

func (c *console) socksParams(address, user string) protocol.AdminProfileParams {
	p := c.profile()
	return protocol.AdminProfileParams{
		Profile: c.id, Name: p.Name, Kind: p.Kind, URL: p.URL, Writable: p.Writable,
		Via: protocol.AdminViaSocks, SocksAddress: address, SocksUser: user,
	}
}

func (c *console) saveSocks(address, user string) {
	c.t.Helper()
	if _, err := c.Save(c.socksParams(address, user)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *console) socksPassword(address, user, password string) error {
	_, err := c.SetSocksPassword(protocol.AdminSocksPasswordParams{
		Profile: c.id, Address: address, User: user, Password: password,
	})
	return err
}

// socksConsole only lets the layer itself connect to the proxy.
func socksConsole(t *testing.T, p protocol.AdminProfileParams) (*console, *fakeSocks) {
	t.Helper()
	c := newConsole(t, p)
	f := &fakeSocks{to: c.host.to}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	c.Console.dial = func(ctx context.Context, _, addr string) (net.Conn, error) {
		c.mu.Lock()
		c.direct = append(c.direct, addr)
		c.mu.Unlock()
		if addr != socksAt {
			t.Errorf("it connected to %s, around the proxy", addr)
			return nil, errors.New("not around the proxy")
		}
		return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
	}
	c.host.to = func(context.Context) (net.Conn, error) {
		t.Error("it connected through an account")
		return nil, errors.New("not through an account")
	}
	return c, f
}

func TestAddressesOfASocksProxy(t *testing.T) {
	for raw, want := range map[string]string{
		" Proxy.LAN:1080 ":       "proxy.lan:1080",
		"socks5://proxy.lan:080": "proxy.lan:80",
		"socks5h://127.0.0.1:9":  "127.0.0.1:9",
		"[FD7A:115C::1]:1080":    "[fd7a:115c::1]:1080",
		"headscale:1":            "headscale:1",
		"100.64.0.1:65535":       "100.64.0.1:65535",
		"nas.example.ts.net.:1":  "nas.example.ts.net.:1",
	} {
		if got, err := checkSocks(raw); err != nil || got != want {
			t.Errorf("%q: %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{
		"proxy.lan", "proxy.lan:", "proxy.lan:0", "proxy.lan:65536", "proxy.lan:-1", "proxy.lan:http", ":1080", "",
		"me:topsecret@proxy.lan:1080", "socks5://me:topsecret@proxy.lan:1080", "http://topsecret:80",
		"topsecret/x:1", "top secret:1", "topsecret\n:1", "[fe80::1%topsecret]:1", "topsecret?x:1", "-topsecret:1",
	} {
		_, err := checkSocks(raw)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestEverythingGoesThroughTheSocksProxy(t *testing.T) {
	c, f := socksConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, oneDevice)
	// Neither the variables nor NO_PROXY change that.
	c.environ = []string{"HTTPS_PROXY=http://other.example:3128", "ALL_PROXY=http://other.example:3128", "NO_PROXY=*"}
	c.saveSocks(" socks5://PROXY.example:1080", "")
	if p := c.profile(); p.SocksAddress != socksAt || p.Proxy != "socks5://"+socksAt || p.Problem != "" || p.Ask != nil || !p.Secret {
		t.Fatalf("%+v", p)
	}
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	logins, asked := f.seen()
	same(t, "logins", logins, []string{""})
	same(t, "asked", asked, []string{"api.tailscale.com:443"}) // the proxy looks up the name
	same(t, "connections", c.direct, []string{socksAt})

	// If the proxy fails, nothing else is tried, for a read or a change.
	for name, fail := range map[string]func(){
		"it refuses": func() { f.refuse = true },
		"it is not there": func() {
			c.Console.dial = func(_ context.Context, _, addr string) (net.Conn, error) {
				if addr != socksAt {
					t.Errorf("it connected to %s", addr)
				}
				return nil, errors.New("connection refused")
			}
		},
	} {
		c.Console.mu.Lock()
		c.sessions[c.id].conns.close()
		c.Console.mu.Unlock()
		c.api.paths()
		fail()
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeAdminNoAnswer)
		if paths := c.api.paths(); len(paths) != 0 {
			t.Errorf("%s: %q", name, paths)
		}
	}
}

// Also a server on this computer is only reached through the proxy, so its
// kill switch question stays.
func TestAServerOnThisComputerIsNoExceptionFromTheProxy(t *testing.T) {
	c, f := socksConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, URL: "http://localhost:8080"})
	c.saveSocks(socksAt, "")
	c.host.set(guarded("one", "nExit"))
	c.api.ok("GET /version", recorded(t, "v029/version"))
	c.api.ok("GET /api/v1/node", `{"nodes":[]}`)
	ask := c.profile().Ask
	if ask == nil || len(ask.Guards) != 1 {
		t.Fatalf("%+v", ask)
	}
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeAdminAsk)
	if len(c.direct) != 0 {
		t.Fatalf("it connected to %q before the answer", c.direct)
	}
	if _, err := c.Allow(c.id, ask.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	if _, asked := f.seen(); len(asked) == 0 || asked[0] != "localhost:8080" {
		t.Errorf("%q", asked)
	}
}

// The answer is only for one proxy. Also one on this computer can lead past
// the exit node.
func TestAnotherSocksProxyIsAnotherQuestion(t *testing.T) {
	c, _ := socksConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.host.set(guarded("one", "nExit"))
	direct := c.profile().Ask
	if direct == nil {
		t.Fatal("there is no question")
	}
	keys := map[string]string{direct.Key: "direct"}
	for _, proxy := range [][2]string{
		{socksAt, ""}, {socksAt, "me"}, {"other.example:1080", ""}, {socksAt[:len(socksAt)-1] + "1", ""}, {"127.0.0.1:1080", ""},
	} {
		c.saveSocks(proxy[0], proxy[1])
		if proxy[1] != "" {
			if err := c.socksPassword(proxy[0], proxy[1], socksPassword); err != nil {
				t.Fatal(err)
			}
		}
		for key, old := range keys {
			if _, err := c.Allow(c.id, key); err == nil {
				t.Errorf("%q takes the answer for %s", proxy, old)
			}
		}
		ask := c.profile().Ask
		if ask == nil || len(ask.Guards) != 1 {
			t.Fatalf("%q: %+v", proxy, ask)
		}
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeAdminAsk)
		if _, err := c.Allow(c.id, ask.Key); err != nil {
			t.Fatal(err)
		}
		keys[ask.Key] = proxy[0] + " " + proxy[1]
	}
	if len(c.direct) != 0 {
		t.Errorf("it connected to %q", c.direct)
	}
	// http to a private server, but past a proxy on the internet.
	h, _ := socksConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
	h.saveSocks(socksAt, "")
	if ask := h.profile().Ask; ask == nil || !ask.Plain {
		t.Errorf("%+v", ask)
	}
}

func TestThePasswordOfTheSocksProxy(t *testing.T) {
	c, f := socksConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, oneDevice)
	c.saveSocks(socksAt, "me")
	noPassword := func(when string) {
		t.Helper()
		before := len(c.direct)
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeState)
		if p := c.profile(); p.SocksPassword || !strings.Contains(p.Problem, "password") || len(c.direct) != before {
			t.Errorf("%s: %+v, %q", when, p, c.direct)
		}
	}
	set := func() {
		t.Helper()
		if err := c.socksPassword(socksAt, "me", socksPassword); err != nil || !c.profile().SocksPassword {
			t.Fatalf("%v, %+v", err, c.profile())
		}
	}
	noPassword("at first")
	set()
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	logins, _ := f.seen()
	same(t, "logins", logins, []string{"me " + socksPassword})

	// It stays if only something else changes. The token stays in any case.
	p := c.socksParams(socksAt, "me")
	p.Name = "Another name"
	if _, err := c.Save(p); err != nil || !c.profile().SocksPassword {
		t.Errorf("%v, %+v", err, c.profile())
	}
	// It is never for another proxy or name, also not after the old one is
	// back.
	for _, other := range [][2]string{{"other.example:1080", "me"}, {socksAt, "you"}, {socksAt, ""}} {
		set()
		c.saveSocks(other[0], other[1])
		if c.profile().SocksPassword || !c.profile().Secret {
			t.Errorf("%q: %+v", other, c.profile())
		}
		c.saveSocks(socksAt, "me")
		noPassword(other[0] + " " + other[1])
	}
	set()
	direct := c.socksParams("", "")
	direct.Via = ""
	if _, err := c.Save(direct); err != nil {
		t.Fatal(err)
	}
	c.saveSocks(socksAt, "me")
	noPassword("after a direct connection")
	set()
	if err := c.socksPassword(socksAt, "me", ""); err != nil {
		t.Fatal(err)
	}
	noPassword("removed")

	// What was typed for another proxy is not kept.
	for _, other := range [][2]string{{"other.example:1080", "me"}, {socksAt, "you"}} {
		wantCode(t, c.socksPassword(other[0], other[1], socksPassword), protocol.CodeAdminChanged)
		noPassword("typed for another one")
	}
	for _, wrong := range []string{strings.Repeat("x", maxSocksText+1), "topsecret\n", "topsecret\xff"} {
		if err := c.socksPassword(socksAt, "me", wrong); err == nil || strings.Contains(err.Error(), "topsecret") {
			t.Errorf("%.20q: %v", wrong, err)
		}
	}
	set()
	if _, err := c.Remove(c.id); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.secrets.Get(socksSecret(c.id)); got != "" {
		t.Error("the password is still there without its profile")
	}
}

func TestThePasswordIsInNoFileAnswerOrError(t *testing.T) {
	c, f := socksConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	c.saveSocks(socksAt, "me")
	if err := c.socksPassword(socksAt, "me", socksPassword); err != nil {
		t.Fatal(err)
	}
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	w, err := c.way(s.p, nil)
	if err != nil || !strings.Contains(w.key(), "pass%20word") {
		t.Fatalf("%v, the test does not see the password", err)
	}
	all := []string{text(t, c.profile()), w.shown, s.noAnswer(errors.New("failed: "+w.proxy.String()+" "+socksPassword), "", false).Error()}
	f.refuse = true
	_, err = c.devices(true)
	all = append(all, err.Error())
	// A change that was sent once, and is then in the journal.
	f.refuse = false
	c.api.ok("GET /api/v2/device/nA", `{"nodeId":"nA","name":"a.x","authorized":false}`)
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceApprove, Targets: []string{"nA"}})
	f.refuse = true
	all = append(all, text(t, c.apply(preview.Plan)), text(t, c.Journal()))
	err = filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		all = append(all, string(b))
		return err
	})
	if err != nil || len(all) < 7 {
		t.Fatalf("%d texts, %v", len(all), err)
	}
	for _, text := range all {
		for _, secret := range []string{"pass word", "pass%20word", "pass+word", "Example?1", "Example%3F1"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q is in %s", secret, text)
			}
		}
	}
}

// What an older version leaves of such a profile never becomes a direct
// connection.
func TestASocksProxyThatIsLostStopsOnlyItsProfile(t *testing.T) {
	if viaSocks == "" || len(viaSocks) == 12 {
		t.Fatal("this could be a direct connection or an account")
	}
	c, _ := socksConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.saveSocks(socksAt, "me")
	stored, err := os.ReadFile(c.profilesFile())
	if err != nil {
		t.Fatal(err)
	}
	var fields []map[string]any
	if err := json.Unmarshal(stored, &fields); err != nil || fields[0]["via"] != viaSocks || fields[0]["socks_address"] != socksAt {
		t.Fatalf("%s, %v", stored, err)
	}
	delete(fields[0], "socks_address")
	delete(fields[0], "socks_user")
	fields = append(fields, map[string]any{"id": "other", "name": "Other", "kind": kindToken})
	if err := os.WriteFile(c.profilesFile(), []byte(text(t, fields)), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Console.mu.Lock()
	c.forget(c.id)
	c.loaded = false
	c.Console.mu.Unlock()
	all, err := c.Profiles()
	if err != nil || len(all.Profiles) != 2 || all.Profiles[1].Problem != "" {
		t.Fatalf("%+v, %v", all, err)
	}
	if problem := all.Profiles[0].Problem; !strings.Contains(problem, "address") {
		t.Errorf("%q", problem)
	}
	_, err = c.devices(true)
	wantCode(t, err, protocol.CodeState)

	// An older app does not send the address, and cannot save it like that.
	if _, err := c.Save(protocol.AdminProfileParams{Profile: c.id, Name: "New", Kind: kindToken, Via: protocol.AdminViaSocks}); err == nil {
		t.Error("it was saved without its proxy")
	}
	if len(c.direct) != 0 {
		t.Errorf("it connected to %q", c.direct)
	}
}

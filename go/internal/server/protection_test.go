package server

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// askHTTP sends one request, or a request for a tunnel, to the HTTP proxy.
func askHTTP(t *testing.T, proxy, method, target string, auth *protocol.ProxyAuth) int {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxy, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	header := ""
	if auth != nil {
		header = "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(auth.User+":"+auth.Password)) + "\r\n"
	}
	fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: x\r\n%s\r\n", method, target, header)
	res, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: method})
	if err != nil {
		t.Fatal(err)
	}
	if why := res.Header.Get("Tailscale-Connect-Error"); why != "" {
		t.Logf("the HTTP proxy says: %s", why)
	}
	return res.StatusCode
}

// askSOCKS connects to target through the SOCKS5 proxy. It answers with the
// codes of HTTP: 407, 502 if the proxy cannot connect, or 200.
func askSOCKS(t *testing.T, proxy, target string, auth *protocol.ProxyAuth) int {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxy, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	// answer sends b and returns the second byte of the answer.
	answer := func(b []byte) byte {
		t.Helper()
		if _, err := c.Write(b); err != nil {
			t.Fatal(err)
		}
		var a [2]byte
		if _, err := io.ReadFull(c, a[:]); err != nil {
			t.Fatal(err)
		}
		return a[1]
	}
	method := byte(0)
	if auth != nil {
		method = 2
	}
	if got := answer([]byte{5, 1, method}); got != method {
		if got != 0xff {
			t.Fatalf("the SOCKS5 proxy wants method %d, offered was %d", got, method)
		}
		return http.StatusProxyAuthRequired
	}
	if auth != nil {
		b := append([]byte{1, byte(len(auth.User))}, auth.User...)
		b = append(append(b, byte(len(auth.Password))), auth.Password...)
		if answer(b) != 0 {
			return http.StatusProxyAuthRequired
		}
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	b := append([]byte{5, 1, 0, 1}, net.ParseIP(host).To4()...)
	if answer(append(b, byte(n>>8), byte(n))) != 0 {
		return http.StatusBadGateway
	}
	return http.StatusOK
}

// wantAccess tries every way through the account's two proxies to target, an
// address of another node.
func wantAccess(t *testing.T, what string, a protocol.Account, target string, auth *protocol.ProxyAuth, ok bool) {
	t.Helper()
	want := http.StatusProxyAuthRequired
	if ok {
		want = http.StatusOK
	}
	for _, way := range []struct {
		name string
		ask  func() int
	}{
		{"an HTTP request", func() int { return askHTTP(t, a.HTTPAddr, http.MethodGet, "http://"+target+"/", auth) }},
		{"an HTTP tunnel", func() int { return askHTTP(t, a.HTTPAddr, http.MethodConnect, target, auth) }},
		{"SOCKS5", func() int { return askSOCKS(t, a.SocksAddr, target, auth) }},
	} {
		got := way.ask()
		// After a start the other node may not be reachable at once. Never
		// try again after another answer.
		for end := time.Now().Add(20 * time.Second); (got == 500 || got == 502) && ok && time.Now().Before(end); got = way.ask() {
			time.Sleep(200 * time.Millisecond)
		}
		if got != want {
			t.Errorf("%s: %s got %d, want %d", what, way.name, got, want)
		}
	}
}

// restarted waits for another process than the old one, connected again.
func restarted(c *conn, old protocol.Account) protocol.Account {
	c.t.Helper()
	return c.until("a new process", old.ID, func(a protocol.Account) bool { return up(a) && a.PID != old.PID })
}

func running(c *conn, id string) protocol.Account {
	c.t.Helper()
	return c.until("running", id, func(a protocol.Account) bool { return a.Process == protocol.ProcessRunning })
}

// passwordFiles are the account's files with passwords.
func passwordFiles(t *testing.T, l *layer, id string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(l.s.cfg.Dir(id), "proxy-auth", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestProxyAuth(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	// Only this connection asks for passwords. Nothing else may get them.
	asking := func() *conn {
		g := open(t, root)
		g.must(protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "test"}, nil)
		return g
	}
	g := asking()
	conns, layers := []*conn{c}, []*layer{l}
	secrets := map[string]bool{}
	get := func(id string) *protocol.ProxyAuth {
		t.Helper()
		var a protocol.ProxyAuth
		g.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: id, Action: protocol.ProxyAuthGet}, &a)
		secrets[a.Password] = true
		return &a
	}
	change := func(p protocol.ProxyAuthParams) {
		t.Helper()
		if p.Password != "" {
			secrets[p.Password] = true
		}
		c.must(protocol.MethodAccountProxyAuth, p, nil)
	}
	next := func() { // the next layer
		t.Helper()
		l = start(t, root)
		c, g = connect(t, root), asking()
		conns, layers = append(conns, c), append(layers, l)
	}

	node := func(name string) protocol.Account {
		t.Helper()
		a := c.add(name, controlURL)
		c.start(a.ID)
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
		return c.until(name+" is up", a.ID, up)
	}
	one, two, web := node("one"), node("two"), node("web")
	site := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer site.Close()
	onWeb := func(addr, local string) string { // the port of a local address, on another one
		_, port, err := net.SplitHostPort(local)
		if err != nil {
			t.Fatal(err)
		}
		return net.JoinHostPort(addr, port)
	}
	target := onWeb(web.Self.IPs[0], site.Listener.Addr().String())

	wantAccess(t, "without a password", one, target, nil, true)
	c.wantCode(protocol.CodeState, protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGet})

	// Each account has its own password, for both of its proxies.
	change(protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGenerate})
	change(protocol.ProxyAuthParams{ID: two.ID, Action: protocol.ProxyAuthSet, User: "имя", Password: "two:п@роль/ €"})
	oldOne := one
	one, two = restarted(c, one), restarted(c, two)
	if one.SocksAddr != oldOne.SocksAddr || one.HTTPAddr != oldOne.HTTPAddr || !one.Options.ProxyAuth || !two.Options.ProxyAuth {
		t.Errorf("after the password: %+v, before: %+v", one, oldOne)
	}
	auth1, auth2 := get(one.ID), get(two.ID)
	if auth1.User != "tailsocks" || !regexp.MustCompile(`^[A-Za-z0-9]{26}$`).MatchString(auth1.Password) {
		t.Errorf("the generated user name is %q, and its password has %d bytes", auth1.User, len(auth1.Password))
	}
	wrong := &protocol.ProxyAuth{User: auth1.User, Password: "wrong"}
	wantAccess(t, "one, no password", one, target, nil, false)
	wantAccess(t, "one, a wrong one", one, target, wrong, false)
	wantAccess(t, "one, that of two", one, target, auth2, false)
	wantAccess(t, "one, its own", one, target, auth1, true)
	wantAccess(t, "two, no password", two, target, nil, false)
	wantAccess(t, "two, that of one", two, target, auth1, false)
	wantAccess(t, "two, its own", two, target, auth2, true)
	// A device in the tailnet does not even get the question, see reach.go.
	if answersPeer(t, web, onWeb(one.Self.IPs[0], one.HTTPAddr), helloHTTP) {
		t.Error("a device in the tailnet reaches the proxy")
	}

	// A change touches only this account and leaves one private file.
	change(protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthSet, User: "me", Password: "the-second-password"})
	one = restarted(c, one)
	second := get(one.ID)
	wantAccess(t, "one, its first password", one, target, auth1, false)
	wantAccess(t, "one, no password after the change", one, target, nil, false)
	wantAccess(t, "one, its second password", one, target, second, true)
	if b := running(c, two.ID); b.PID != two.PID {
		t.Errorf("the change of one restarted two: %d, was %d", b.PID, two.PID)
	}
	files := passwordFiles(t, l, one.ID)
	if len(files) != 1 {
		t.Fatalf("the files with passwords: %v, want one", files)
	}
	if fi, err := os.Stat(files[0]); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the password's file: %v, %v", fi, err)
	}

	// tailscaled crashes.
	kill(t, one.PID)
	one = restarted(c, one)
	wantAccess(t, "after a crash, no password", one, target, nil, false)
	wantAccess(t, "after a crash, the right one", one, target, second, true)

	// The layer crashes before it has recorded a new password: nothing has
	// changed, and the daemons are found. Then after that but before the
	// restart: the daemon must not go on with the old password.
	write := func(rev string, a protocol.ProxyAuth) string {
		t.Helper()
		secrets[a.Password] = true
		path := filepath.Join(filepath.Dir(files[0]), rev)
		b, err := json.Marshal(a)
		if err == nil {
			err = account.WriteFile(path, b)
		}
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	l.close(t)
	stray := write("NOTRECORDED", protocol.ProxyAuth{User: "me", Password: "never-recorded"})
	next()
	if b1, b2 := running(c, one.ID), running(c, two.ID); b1.PID != one.PID || b2.PID != two.PID {
		t.Errorf("the daemons were restarted: %d and %d, were %d and %d", b1.PID, b2.PID, one.PID, two.PID)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Errorf("a password that was never recorded is still there: %v", err)
	}
	wantAccess(t, "found again, no password", one, target, nil, false)
	wantAccess(t, "found again, the right one", one, target, second, true)

	l.close(t)
	third := protocol.ProxyAuth{User: "me", Password: "the-third-password"}
	write("RECORDED", third)
	if err := l.s.store.SetOptions(one.ID, account.Options{ProxyAuth: "RECORDED"}); err != nil {
		t.Fatal(err)
	}
	next()
	one = restarted(c, one)
	wantAccess(t, "after the crash of the layer, the old password", one, target, second, false)
	wantAccess(t, "after the crash of the layer, the new one", one, target, &third, true)
	if b := running(c, two.ID); b.PID != two.PID {
		t.Errorf("two was restarted: %d, was %d", b.PID, two.PID)
	}

	// What cannot work is refused without repeating it, and changes nothing.
	for _, p := range []protocol.ProxyAuthParams{
		{Action: protocol.ProxyAuthSet, User: "me"},
		{Action: protocol.ProxyAuthSet, Password: "bad-secret"},
		{Action: protocol.ProxyAuthSet, User: "a:b", Password: "bad-secret"},
		{Action: protocol.ProxyAuthSet, User: "me", Password: "bad-secret\n"},
		{Action: protocol.ProxyAuthSet, User: "me", Password: "bad-secret" + strings.Repeat("я", 123)},
		{Action: protocol.ProxyAuthGenerate, User: "a:b"},
		{Action: protocol.ProxyAuthGenerate, Password: "bad-secret"},
		{Action: protocol.ProxyAuthClear, Password: "bad-secret"},
		{Action: protocol.ProxyAuthGet, User: "me"},
		{Action: "bad-secret"},
		{},
	} {
		p.ID = one.ID
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountProxyAuth, p)
	}
	secrets["bad-secret"] = true
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: "none", Action: protocol.ProxyAuthGet})
	if b := running(c, one.ID); b.PID != one.PID {
		t.Errorf("a refused change restarted the daemon: %d, was %d", b.PID, one.PID)
	}

	// The password is in its file and nowhere else.
	noSecrets := func(text, where string) {
		t.Helper()
		for s := range secrets {
			if strings.Contains(text, s) || strings.Contains(text, url.QueryEscape(s)) {
				t.Errorf("%s holds a password", where)
			}
		}
	}
	for _, path := range regularFiles(t, root) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(filepath.Dir(path)) != "proxy-auth" {
			noSecrets(string(b), path)
		} else if !strings.Contains(string(b), third.Password) && !strings.Contains(string(b), auth2.Password) {
			t.Errorf("%s has none of the passwords that are in use", path)
		}
	}
	for _, l := range layers {
		noSecrets(l.log.String(), "the layer's log")
	}
	for _, c := range conns {
		noSecrets(c.raw.String(), "what the layer sends without being asked for the password")
	}
	if !strings.Contains(g.raw.String(), "snapshot") || len(secrets) < 5 {
		t.Errorf("this test looks for too little: %d passwords", len(secrets))
	}
	if runtime.GOOS != "windows" {
		args, err := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(one.PID)).Output()
		if err != nil || !strings.Contains(string(args), "--socks5-server") {
			t.Fatalf("the arguments of tailscaled: %q, %v", args, err)
		}
		noSecrets(string(args), "the arguments of tailscaled")
	}

	// The password is wanted but gone: no proxy at all, and the reason is
	// shown. A new password helps.
	for _, path := range passwordFiles(t, l, one.ID) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	kill(t, one.PID)
	b := c.until("the reason", one.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessWaiting && strings.Contains(a.Problem, "proxy password")
	})
	if !b.Options.ProxyAuth || dials(b.SocksAddr) || dials(b.HTTPAddr) {
		t.Errorf("without its password the account is %+v, or a proxy is open", b)
	}
	change(protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthGenerate, User: "me"})
	one = restarted(c, one)
	fourth := get(one.ID)
	if fourth.User != "me" || fourth.Password == auth1.Password {
		t.Errorf("the generated user name is %q, or the password came twice", fourth.User)
	}
	wantAccess(t, "repaired, no password", one, target, nil, false)
	wantAccess(t, "repaired, the new one", one, target, fourth, true)

	// Changed while it is stopped.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	change(protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthSet, User: "me", Password: "the-fifth-password"})
	if dials(one.HTTPAddr) {
		t.Error("a new password started a stopped account")
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	one = c.until("one is up again", one.ID, up)
	wantAccess(t, "changed while stopped, the old one", one, target, fourth, false)
	wantAccess(t, "changed while stopped, the new one", one, target, get(one.ID), true)

	// Without a password again. Nothing is left of the old one.
	change(protocol.ProxyAuthParams{ID: one.ID, Action: protocol.ProxyAuthClear})
	one = restarted(c, one)
	wantAccess(t, "removed", one, target, nil, true)
	if files := passwordFiles(t, l, one.ID); one.Options.ProxyAuth || len(files) != 0 {
		t.Errorf("after the password was removed: %+v and %v", one.Options, files)
	}

	// Removing the account deletes its password.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: two.ID}, nil)
	c.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: two.ID}, nil)
	for _, path := range regularFiles(t, root) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		noSecrets(string(b), path)
	}
}

// Without the layer's lock file, which Windows lets nobody read. It is empty.
func regularFiles(t *testing.T, root string) (files []string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && path != filepath.Join(root, "lock") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// tailscaled itself refuses credentials that its HTTP proxy cannot use. The
// layer never passes such on, so this test does.
func TestUnusableProxyAuth(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", controlURL)
	l.s.cfg.Env = append(l.s.cfg.Env, "TS_SOCKS5_USER=a:b", "TS_SOCKS5_PASS=the-password") // nothing runs yet
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	a = c.until("the reason", a.ID, func(a protocol.Account) bool { return strings.Contains(a.Problem, "colon") })
	if a.Process == protocol.ProcessRunning || dials(a.SocksAddr) || dials(a.HTTPAddr) {
		t.Errorf("a proxy is open, or the daemon runs: %+v", a)
	}
	if strings.Contains(c.raw.String()+l.log.String(), "the-password") {
		t.Error("the password is in a message or in the log")
	}
}

func TestKillSwitchState(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", controlURL)
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	a = c.until("up", a.ID, up)
	if a.KillSwitch != nil {
		t.Errorf("the switch is off, but its state is %+v", a.KillSwitch)
	}
	exitNode := func(id string) {
		t.Helper()
		c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, ExitNode: &id}, nil)
	}
	on, off := true, false
	exitNode("nMissing9CNTRL")
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &on}, nil)
	a = c.until("known and not blocking", a.ID, func(b protocol.Account) bool {
		return up(b) && b.PID != a.PID && b.KillSwitch != nil && *b.KillSwitch == protocol.KillSwitch{}
	})
	if !blocked(t, l, a) {
		t.Error("the kill switch has not refused a request")
	}
	isBlocking := func(b protocol.Account) bool { return b.KillSwitch != nil && b.KillSwitch.Blocking }
	c.until("blocking", a.ID, isBlocking)

	// A new layer learns it at once, although nothing changes.
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	if b := c.until("blocking, found again", a.ID, isBlocking); b.PID != a.PID {
		t.Errorf("the daemon was restarted: %d, was %d", b.PID, a.PID)
	}

	exitNode("")
	c.until("no longer blocking", a.ID, func(b protocol.Account) bool { return b.KillSwitch != nil && !b.KillSwitch.Blocking })
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
	if b := c.until("stopped", a.ID, func(b protocol.Account) bool { return b.Process == protocol.ProcessStopped }); b.KillSwitch != nil {
		t.Errorf("nothing runs, but the state is %+v", b.KillSwitch)
	}
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &off}, nil)
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	if b := c.until("up without the switch", a.ID, up); b.KillSwitch != nil {
		t.Errorf("the switch is off again, but its state is %+v", b.KillSwitch)
	}
}

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

// These tests run the real tailscaled against Tailscale's own test control
// server, all on localhost. No real tailnet is used.
//
// Make another test parallel only if none of this is true. Go runs all the
// others before the parallel ones, so nothing here runs next to them.
// TestControlProblem measures time too, but its limits are wide, and parallel
// subtests of a test that is not parallel run only next to each other.
//   - It checks who can connect, or that something does not get out: the
//     policies, relays, flows, proxies, control proxies, DNS, the kill switch.
//   - It measures time or memory, or must do something in a short time. A
//     check that nothing happens for a while may miss it if all is slow.
//   - It checks that a port of an account is free after its daemon has ended,
//     or chooses ports. Another test could get that port.
//   - It changes the environment, the folder or a package variable.

func tailscaled(t *testing.T) string {
	t.Helper()
	integ.Need(t)
	path := os.Getenv("TAILSOCKS_TAILSCALED")
	if path == "" {
		name := "tailscaled"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path = filepath.Join("..", "..", "..", "build", "bin", runtime.GOOS+"-"+runtime.GOARCH, name)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%v; run scripts/build-daemon.sh or set TAILSOCKS_TAILSCALED", err)
	}
	return path
}

func control(t *testing.T) (*testcontrol.Server, string) {
	t.Helper()
	integ.Need(t)
	c := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard}
	c.HTTPTestServer = httptest.NewUnstartedServer(c)
	c.HTTPTestServer.Start()
	t.Cleanup(c.HTTPTestServer.Close)
	return c, c.HTTPTestServer.URL
}

type layer struct {
	s    *Server
	done chan error
	log  *logBuf
}

type logBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuf) logf(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(&l.b, format+"\n", a...)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func start(t *testing.T, root string, env ...string) *layer {
	t.Helper()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var err error
	l.s, err = New(Options{
		Root: root, Tailscaled: tailscaled(t), Version: "test", Build: "20261201021800", Logf: l.log.logf,
		Env: append(env, "TS_DISABLE_PORTMAPPER=1"), Managed: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("layer log:\n%s", l.log)
		}
		l.close(t)
	})
	return l
}

func (l *layer) close(t *testing.T) {
	t.Helper()
	l.s.Close()
	l.wait(t)
}

func (l *layer) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-l.done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
		l.done <- nil
	case <-time.After(40 * time.Second):
		t.Fatal("the layer does not end")
	}
}

// tempRoot is a folder whose daemons are stopped at the end in any case.
func tempRoot(t *testing.T) string {
	root := t.TempDir()
	t.Cleanup(func() {
		logs, _ := filepath.Glob(filepath.Join(root, "accounts", "*", "logs", "tailscaled.log*"))
		for _, path := range logs {
			b, _ := os.ReadFile(path)
			if strings.Contains(string(b), "DetectCaptivePortal") {
				t.Errorf("%s: tailscaled asked public servers; it must be built with scripts/build-tags.sh", path)
			}
			if t.Failed() {
				t.Logf("the end of %s:\n%s", path, b[max(0, len(b)-8000):])
			}
		}
		// ByeDPI outlives the layer too. It comes last, as in stopLocked.
		files, _ := filepath.Glob(filepath.Join(root, "accounts", "*", "process.json"))
		byeDPIs, _ := filepath.Glob(filepath.Join(root, "accounts", "*", "byedpi.json"))
		for _, f := range append(files, byeDPIs...) {
			var id proc.ID
			b, err := os.ReadFile(f)
			if err == nil {
				err = json.Unmarshal(b, &id)
			}
			if err == nil && id.PID > 0 {
				err = id.Stop(5 * time.Second)
			}
			if err != nil {
				t.Errorf("stopping the process of %s: %v", f, err)
			}
		}
		noByeDPILeft(t, root)
		portsInTests.free(t)
	})
	return root
}

// noByeDPILeft fails if a ByeDPI of these accounts still answers after all
// processes were ended. It does not look at byedpi.json, which may be lost. It
// ends nothing: it does not know the process.
func noByeDPILeft(t *testing.T, root string) {
	t.Helper()
	store, err := account.Open(root)
	if err != nil {
		t.Logf("NOT CHECKED whether a ByeDPI is left: %v", err)
		return
	}
	for _, a := range store.List() {
		if port := a.Options.ByeDPIPort; port != 0 {
			if c, err := net.DialTimeout("tcp", at(port), time.Second); err == nil {
				c.Close()
				t.Errorf("a ByeDPI of %s is left, or something else answers on its port %d", a.Name, port)
			}
		}
	}
}

// conn is a client that always receives, like the app, also while its test
// does something else. Otherwise events could fill the socket, and the end of
// the layer would wait for writeTimeout. TestClientThatDoesNotRead is about
// such a client. What was received waits, all of it and in its order.
type conn struct {
	t    *testing.T
	c    net.Conn
	got  *received
	in   *bufio.Scanner // of got
	id   uint64
	snap protocol.Snapshot
	raw  strings.Builder // everything of the layer that the test has read
}

// received reads a connection to its end. Read gives the same as the
// connection would, also the error after the limit.
type received struct {
	mu    sync.Mutex
	more  chan struct{} // closed and replaced when b or err changes
	b     []byte
	err   error // after b
	limit time.Time
}

func receive(c io.Reader) *received {
	r := &received{more: make(chan struct{})}
	go func() {
		for b := make([]byte, 64<<10); ; {
			n, err := c.Read(b)
			r.mu.Lock()
			r.b, r.err = append(r.b, b[:n]...), err
			close(r.more)
			r.more = make(chan struct{})
			r.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return r
}

func (r *received) Read(p []byte) (int, error) {
	for {
		r.mu.Lock()
		more, left := r.more, time.Until(r.limit)
		if left <= 0 {
			r.mu.Unlock()
			return 0, os.ErrDeadlineExceeded
		}
		if len(r.b) > 0 {
			n := copy(p, r.b)
			r.b = r.b[n:]
			r.mu.Unlock()
			return n, nil
		}
		err := r.err
		r.mu.Unlock()
		if err != nil {
			return 0, err
		}
		select {
		case <-more:
		case <-time.After(left):
		}
	}
}

func (r *received) setLimit(limit time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limit = limit
}

func open(t *testing.T, root string) *conn {
	t.Helper()
	root, err := Folder(root)
	if err != nil {
		t.Fatal(err)
	}
	path, err := ipc.Path(root, "layer")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := ipc.Dial(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	got := receive(c)
	in := bufio.NewScanner(got)
	in.Buffer(nil, protocol.MaxMessage)
	return &conn{t: t, c: c, got: got, in: in}
}

func connect(t *testing.T, root string) *conn {
	t.Helper()
	c := open(t, root)
	var h protocol.HelloResult
	c.must(protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "test", Events: true}, &h)
	c.snap = h.Snapshot
	return c
}

func (c *conn) read(limit time.Time) (m protocol.Message, ok bool) {
	c.t.Helper()
	c.got.setLimit(limit)
	if !c.in.Scan() {
		return m, false
	}
	c.raw.Write(c.in.Bytes())
	if err := json.Unmarshal(c.in.Bytes(), &m); err != nil {
		c.t.Fatalf("not a message: %v", err)
	}
	if m.Event == protocol.EventSnapshot {
		if m.Snapshot.Seq < c.snap.Seq {
			c.t.Errorf("snapshot %d came after %d", m.Snapshot.Seq, c.snap.Seq)
		}
		c.snap = *m.Snapshot
	}
	return m, true
}

func (c *conn) call(method string, params, result any) error {
	c.t.Helper()
	c.id++
	p, err := json.Marshal(params)
	if err != nil {
		c.t.Fatal(err)
	}
	b, _ := json.Marshal(protocol.Request{ID: c.id, Method: method, Params: p})
	if _, err := c.c.Write(append(b, '\n')); err != nil {
		c.t.Fatal(err)
	}
	limit := time.Now().Add(30 * time.Second)
	for {
		m, ok := c.read(limit)
		if !ok {
			c.t.Fatalf("%s: no answer: %v", method, c.in.Err())
		}
		switch {
		case m.Event != "":
		case m.ID != c.id:
			c.t.Fatalf("%s: answer to %d, want %d", method, m.ID, c.id)
		case m.Error != nil:
			return m.Error
		case result != nil:
			if err := json.Unmarshal(m.Result, result); err != nil {
				c.t.Fatal(err)
			}
			return nil
		default:
			return nil
		}
	}
}

func (c *conn) must(method string, params, result any) {
	c.t.Helper()
	if err := c.call(method, params, result); err != nil {
		c.t.Fatalf("%s: %v", method, err)
	}
}

func (c *conn) wantCode(code, method string, params any) string {
	c.t.Helper()
	err := c.call(method, params, nil)
	var e *protocol.Error
	if !errors.As(err, &e) || e.Code != code || e.Message == "" {
		c.t.Errorf("%s: got %v, want an error with code %s and a message", method, err, code)
		return ""
	}
	return e.Message
}

func (c *conn) until(what, id string, ok func(protocol.Account) bool) protocol.Account {
	c.t.Helper()
	limit := time.Now().Add(60 * time.Second)
	for {
		var last protocol.Account
		for _, a := range c.snap.Accounts {
			if a.ID == id {
				if last = a; ok(a) {
					return a
				}
			}
		}
		if _, more := c.read(limit); !more {
			c.t.Fatalf("%s: never came, the account is %+v: %v", what, last, c.in.Err())
		}
	}
}

func (c *conn) add(name, url string) protocol.Account {
	c.t.Helper()
	var a protocol.Account
	c.must(protocol.MethodAccountAdd, protocol.AddParams{Name: name, ControlURL: url}, &a)
	if a.HTTPAddr != "" || a.HTTPPort == 0 || !a.Options.HTTPOff {
		c.t.Fatalf("a new account must have the HTTP proxy off and its port kept: %+v", a)
	}
	// Most tests are about both proxies. TestNewAccountHasNoHTTPProxy is about the default.
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, HTTPOff: new(false)}, nil)
	a.Options.HTTPOff, a.HTTPAddr = false, net.JoinHostPort("127.0.0.1", strconv.Itoa(a.HTTPPort))
	for !portsInTests.take(c.t, a) {
		c.t.Logf("a parallel test has a port of %s or %s, so %s gets others", a.SocksAddr, a.HTTPAddr, name)
		c.must(protocol.MethodAccountPorts, protocol.PortsParams{ID: a.ID, Socks: new(int), HTTP: new(int)}, &a)
	}
	return a
}

// portsInTests are the ports of the accounts that conn.add has made in the
// tests that run now. Layers choose ports at random, and a port is only free
// until its daemon listens. So two parallel tests could choose the same one.
// Without parallel tests nobody else has one, and this changes nothing.
var portsInTests = testPorts{of: map[string]*testing.T{}}

type testPorts struct {
	mu sync.Mutex
	of map[string]*testing.T // by address
}

// take returns false, and takes nothing, if another test has one of the ports.
func (p *testPorts) take(t *testing.T, a protocol.Account) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, addr := range []string{a.SocksAddr, a.HTTPAddr} {
		if other := p.of[addr]; other != nil && other != t {
			return false
		}
	}
	p.of[a.SocksAddr], p.of[a.HTTPAddr] = t, t
	return true
}

// free is for when the daemons of a test have ended.
func (p *testPorts) free(t *testing.T) {
	p.mu.Lock()
	defer p.mu.Unlock()
	maps.DeleteFunc(p.of, func(_ string, owner *testing.T) bool { return owner == t })
}

func TestPortsInTests(t *testing.T) {
	p := testPorts{of: map[string]*testing.T{}}
	account := func(socks, http string) protocol.Account { return protocol.Account{SocksAddr: socks, HTTPAddr: http} }
	one, two := new(testing.T), new(testing.T)
	if !p.take(one, account("1", "2")) || !p.take(one, account("2", "3")) {
		t.Error("a test cannot take its own ports")
	}
	if p.take(two, account("4", "3")) || p.take(two, account("1", "5")) {
		t.Error("another test gets a port that is taken")
	}
	if !p.take(two, account("4", "5")) {
		t.Error("what was refused has taken a port")
	}
	p.free(one)
	if !p.take(two, account("1", "3")) || p.take(one, account("4", "6")) {
		t.Error("not exactly the ports of the ended test are free")
	}
}

func (c *conn) start(id string) protocol.Account {
	c.t.Helper()
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: id}, nil)
	return c.until("NeedsLogin", id, func(a protocol.Account) bool { return a.State == "NeedsLogin" })
}

func up(a protocol.Account) bool {
	return a.Process == protocol.ProcessRunning && a.State == "Running" && a.Self != nil
}

func dials(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err == nil {
		c.Close()
	}
	return err == nil
}

func TestAccounts(t *testing.T) {
	const key = "tskey-auth-secret-of-this-test"
	ctl1, url1 := control(t)
	ctl1.RequireAuth = true
	ctl2, url2 := control(t)
	ctl2.RequireAuthKey = key
	ctl2.AddFakeNode()
	root := tempRoot(t)
	l1 := start(t, root)
	c := connect(t, root)

	one, two := c.add("one", url1), c.add("two", url2)
	ports := map[string]bool{one.SocksAddr: true, one.HTTPAddr: true, two.SocksAddr: true, two.HTTPAddr: true}
	if len(ports) != 4 {
		t.Fatalf("the accounts share ports: %v", ports)
	}
	c.start(one.ID)
	c.start(two.ID)

	// One with a link, two with a key.
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID}, nil)
	a := c.until("the login link", one.ID, func(a protocol.Account) bool { return a.LoginURL != "" })
	if !ctl1.CompleteAuth(a.LoginURL) {
		t.Fatalf("the control server does not know the link %s", a.LoginURL)
	}
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: two.ID, AuthKey: key}, nil)
	a1 := c.until("one is up", one.ID, up)
	a2 := c.until("two is up with its peer", two.ID, func(a protocol.Account) bool { return up(a) && len(a.Peers) == 1 })
	if a1.LoginURL != "" || a1.User == "" || len(a1.Self.IPs) == 0 || len(a1.Peers) != 0 {
		t.Errorf("account one is wrong: %+v", a1)
	}
	if a1.PID == a2.PID || ctl1.NumNodes() != 1 || ctl2.NumNodes() != 2 {
		t.Errorf("the accounts are mixed: PIDs %d and %d, nodes %d and %d", a1.PID, a2.PID, ctl1.NumNodes(), ctl2.NumNodes())
	}
	for p := range ports {
		if !dials(p) {
			t.Errorf("no proxy on %s", p)
		}
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID})

	// Settings of one do not touch the other.
	exit, off, on := "nExit", false, true
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &exit}, nil)
	c.until("the exit node", one.ID, func(a protocol.Account) bool { return a.ExitNode == exit })
	none := ""
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &none, Connected: &off}, nil)
	c.until("one is off", one.ID, func(a protocol.Account) bool { return a.ExitNode == "" && a.State == "Stopped" })
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID}) // off is not logged out
	if b := c.until("two", two.ID, func(protocol.Account) bool { return true }); !up(b) || b.ExitNode != "" {
		t.Errorf("a setting of one changed two: %+v", b)
	}
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: &on}, nil)
	c.until("one is up again", one.ID, up)

	// A crash: a new process, the same node.
	kill(t, a1.PID)
	b1 := c.until("one after the crash", one.ID, func(a protocol.Account) bool { return up(a) && a.PID != a1.PID })
	if b1.Self.ID != a1.Self.ID || b1.Self.IPs[0] != a1.Self.IPs[0] || b1.SocksAddr != a1.SocksAddr || ctl1.NumNodes() != 1 {
		t.Errorf("after the crash the node changed: %+v, was %+v", b1.Self, a1.Self)
	}

	// The layer goes, the daemons stay, and the next layer finds them.
	l1.close(t)
	if !dials(one.SocksAddr) || !dials(two.HTTPAddr) {
		t.Error("a proxy ended with the layer")
	}
	l2 := start(t, root)
	d := connect(t, root)
	for _, want := range []protocol.Account{b1, a2} {
		if got := d.until("found again", want.ID, up); got.PID != want.PID {
			t.Errorf("account %s has process %d, want the old one %d", got.Name, got.PID, want.PID)
		}
	}
	d.wantCode(protocol.CodeState, protocol.MethodAccountRemove, protocol.AccountParams{ID: one.ID})

	// A stopped account stays stopped, also after a restart of the layer.
	d.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	d.until("one is stopped", one.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessStopped && a.PID == 0 })
	if dials(one.SocksAddr) {
		t.Error("the proxy still answers after the stop")
	}
	d.wantCode(protocol.CodeState, protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, Connected: &on})
	l2.close(t)
	l3 := start(t, root)
	e := connect(t, root)
	e.until("two is up", two.ID, up)
	if a := e.until("one", one.ID, func(protocol.Account) bool { return true }); a.Process != protocol.ProcessStopped {
		t.Errorf("the stopped account is %s after a restart", a.Process)
	}

	// Removing deletes the keys.
	dir := l3.s.cfg.Dir(one.ID)
	if _, err := os.Stat(filepath.Join(dir, "state", "tailscaled.state")); err != nil {
		t.Errorf("this test looks for the keys in the wrong place: %v", err)
	}
	e.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: one.ID}, nil)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there after the removal: %v", err)
	}
	e.wantCode(protocol.CodeNotFound, protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID})

	// Shutdown with the daemons answers first. The account stays enabled.
	e.must(protocol.MethodShutdown, protocol.ShutdownParams{StopAccounts: true}, nil)
	l3.wait(t)
	if dials(two.SocksAddr) {
		t.Error("a daemon still runs after the full shutdown")
	}
	// Only this test server wants the key again from a node that it knows.
	ctl2.NumNodes() // takes its lock, so the change below is no race
	ctl2.RequireAuthKey = ""
	l4 := start(t, root)
	f := connect(t, root)
	f.until("two starts again by itself", two.ID, func(a protocol.Account) bool { return up(a) && a.PID != a2.PID })
	f.must(protocol.MethodShutdown, protocol.ShutdownParams{StopAccounts: true}, nil)
	l4.wait(t) // a running daemon replaces its files while they are read below

	// The key is nowhere: not in messages, logs or files.
	texts := map[string]string{"messages": c.raw.String() + d.raw.String() + e.raw.String() + f.raw.String(), "layer log": l1.log.String()}
	files := 0
	err := filepath.WalkDir(root, func(path string, de os.DirEntry, err error) error {
		if err != nil || !de.Type().IsRegular() || de.Name() == "lock" {
			return err
		}
		b, err := os.ReadFile(path)
		texts[path] = string(b)
		files++
		return err
	})
	if err != nil || files < 4 {
		t.Errorf("read only %d files: %v", files, err)
	}
	for where, text := range texts {
		if strings.Contains(text, key) {
			t.Errorf("the auth key is in %s", where)
		}
	}
}

// An account recorded as stopped has no daemon after a start of the layer,
// even if the last layer died before it could stop it.
func TestStopIsFinished(t *testing.T) {
	_, url := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", url)
	c.start(a.ID)
	l.close(t)
	if err := l.s.store.SetEnabled(a.ID, false); err != nil {
		t.Fatal(err)
	}
	if !dials(a.SocksAddr) {
		t.Fatal("the daemon must still run here")
	}
	start(t, root)
	if dials(a.SocksAddr) {
		t.Error("the account is stopped, but its daemon runs")
	}
}

func TestProblemsAreVisible(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", "http://127.0.0.1:1")

	ln, err := net.Listen("tcp", a.HTTPAddr)
	if err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	_, port, _ := net.SplitHostPort(a.HTTPAddr)
	got := c.until("the busy port", a.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessWaiting })
	if !strings.Contains(got.Problem, port) || got.HTTPAddr != a.HTTPAddr {
		t.Errorf("the problem does not name port %s, or the port changed: %+v", port, got)
	}
	ln.Close()
	c.until("a start once the port is free", a.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessRunning && a.Problem == ""
	})

	// Not knowing which process runs must neither start nor stop anything.
	l.close(t)
	pid := filepath.Join(l.s.cfg.Dir(a.ID), "process.json")
	good, err := os.ReadFile(pid)
	if err == nil {
		err = os.WriteFile(pid, []byte("{"), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	l = start(t, root)
	c = connect(t, root)
	c.until("the unreadable process.json", a.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessFailed && strings.Contains(a.Problem, "process.json")
	})
	c.wantCode(protocol.CodeFailed, protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID})
	if !dials(a.SocksAddr) {
		t.Error("the daemon was ended although it was not known")
	}
	if err := os.WriteFile(pid, good, 0o600); err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
}

// Clients learn that the layer ends on purpose, and even a client of another
// version can end it.
func TestShutdownWithoutHello(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	open(t, root).must(protocol.MethodShutdown, protocol.ShutdownParams{}, nil)
	last := ""
	for {
		m, ok := c.read(time.Now().Add(5 * time.Second))
		if !ok {
			break
		}
		last = m.Event
	}
	if last != protocol.EventShutdown || c.in.Err() != nil {
		t.Errorf("the last event is %q (%v), want %q and then the end", last, c.in.Err(), protocol.EventShutdown)
	}
	l.wait(t)
}

// The next layer waits for one that is ending, as after an update.
func TestLayerThatEnds(t *testing.T) {
	root := tempRoot(t)
	f, err := lock.Take(filepath.Join(root, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(500*time.Millisecond, func() { f.Close() })
	start(t, root)
	connect(t, root)
}

// The user's stop is final: a layer that was started before the stop and
// waited for the folder must not take it over after the layer that had it has
// ended. This is the sequence of two programs that start a layer at once and a
// "shutdown" that comes right after the winner listens.
func TestLayerThatWaitedAfterStop(t *testing.T) {
	root := tempRoot(t)
	spawned := time.Now() // the loser starts first, before the winner and the stop
	paused, resume := make(chan struct{}), make(chan struct{})
	type result struct {
		s   *Server
		err error
	}
	loser := make(chan result, 1)
	go func() {
		s, err := New(Options{Root: root, Tailscaled: tailscaled(t), Logf: t.Logf, Spawned: spawned,
			BeforeLock: func() { close(paused); <-resume }}) // too late to see the winner listen
		loser <- result{s, err}
	}()
	<-paused
	l := start(t, root) // the winner
	open(t, root).must(protocol.MethodShutdown, protocol.ShutdownParams{}, nil)
	l.wait(t)
	close(resume) // now the lock is free: the loser takes it
	r := <-loser
	if r.s != nil {
		r.s.Close()
		t.Fatal("a layer that was started before the user's stop took the folder after it")
	}
	if !errors.Is(r.err, ErrStopped) {
		t.Fatalf("the late layer ended with %v, want %v", r.err, ErrStopped)
	}
	if listens(mustPath(t, root)) {
		t.Fatal("something listens after the user's stop")
	}
	// A start that is later than the stop works, with the mark still there.
	start(t, root)
	connect(t, root)
}

func mustPath(t *testing.T, root string) string {
	t.Helper()
	root, err := Folder(root)
	if err != nil {
		t.Fatal(err)
	}
	path, err := ipc.Path(root, "layer")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// All ways to write the same folder give one name, and so one socket.
func TestFolderHasOneName(t *testing.T) {
	base := t.TempDir()
	real, link := filepath.Join(base, "real", "sub"), filepath.Join(base, "link")
	if err := os.MkdirAll(real, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("no right to make links: %v", err) // a normal Windows user
	}
	t.Chdir(link)
	t.Setenv("PWD", link) // as a shell sets it after "cd link"
	want, err := Folder(real)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".", link} {
		if got, err := Folder(name); err != nil || got != want {
			t.Errorf("Folder(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestProtocol(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	began := time.Now()
	if _, err := New(Options{Root: root, Tailscaled: tailscaled(t), Logf: t.Logf}); !errors.Is(err, lock.ErrHeld) {
		t.Errorf("a second layer in the same folder: %v, want %v", err, lock.ErrHeld)
	}
	// A waiting one would take over after an intended end.
	if d := time.Since(began); d > lockWait/2 {
		t.Errorf("the second layer waited %v for a layer that works", d)
	}
	if _, err := New(Options{Root: t.TempDir(), Tailscaled: filepath.Join(root, "none"), Logf: t.Logf}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without tailscaled: %v", err)
	}

	open(t, root).wantCode(protocol.CodeBadRequest, protocol.MethodAccountAdd, protocol.AddParams{Name: "x"})
	c := open(t, root)
	msg := c.wantCode(protocol.CodeProtocol, protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version + 1})
	if !strings.Contains(msg, "restart") {
		t.Errorf("the message does not say what to do: %q", msg)
	}
	// The app must know which of the two is newer, whatever else has changed.
	if want := `"layer":{"version":"test","build":"20261201021800"}`; !strings.Contains(c.raw.String(), want) {
		t.Errorf("a wrong protocol is answered with %s, want %s in it", c.raw.String(), want)
	}
	if _, ok := c.read(time.Now().Add(5 * time.Second)); ok || c.in.Err() != nil {
		t.Errorf("the connection stays open after a wrong version: %v", c.in.Err())
	}

	c = connect(t, root)
	if want := `,"build":"20261201021800","capabilities":["agents","tun_preview"]}`; !strings.Contains(c.raw.String(), want) {
		t.Errorf("hello is answered with %s, want %s in it", c.raw.String(), want)
	}
	c.wantCode(protocol.CodeBadRequest, "no.such.method", struct{}{})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountAdd, map[string]any{"name": "x", "typo": 1})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountAdd, protocol.AddParams{Name: " "})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountAdd, protocol.AddParams{Name: "x", ControlURL: "ftp://x"})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountStart, protocol.AccountParams{ID: "../.."})
	if msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLogin, map[string]any{"id": 1, "auth_key": "secret"}); strings.Contains(msg, "secret") {
		t.Errorf("the error repeats the key: %q", msg)
	}
	if len(c.snap.Accounts) != 0 {
		t.Errorf("a bad request made an account: %+v", c.snap.Accounts)
	}

	// A line that is too long gets an answer, not silence.
	c = connect(t, root)
	go c.c.Write([]byte(strings.Repeat("x", protocol.MaxRequest+1)))
	m, ok := c.read(time.Now().Add(5 * time.Second))
	if !ok || m.Error == nil || m.Error.Code != protocol.CodeBadRequest {
		t.Errorf("a line that is too long: %+v, %v", m, c.in.Err())
	}
}

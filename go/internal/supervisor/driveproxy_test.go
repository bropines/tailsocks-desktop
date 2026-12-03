package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// davWorld is an account whose LocalAPI leads to a Taildrive of this test.
type davWorld struct {
	t      *testing.T
	f      *fakeDrive
	i      *Instance
	mu     sync.Mutex
	saved  account.Account // as accounts.json would have it
	fail   error           // why a change cannot be recorded
	got    []*http.Request // what reached Taildrive
	answer http.HandlerFunc
}

func newDAVWorld(t *testing.T) *davWorld {
	t.Helper()
	w := &davWorld{t: t, f: newFakeDrive(t)}
	w.i = w.f.i
	w.saved = account.Account{ID: w.i.acc.ID}
	w.i.cfg.Accounts = func() []account.Account {
		w.mu.Lock()
		defer w.mu.Unlock()
		return []account.Account{w.saved}
	}
	t.Cleanup(w.i.cfg.Close)
	t.Cleanup(w.i.leaveDriveProxy)
	w.i.webdav.closeFirst = w.i.cfg.UpdateReach
	// Instead of the fake's Taildrive, to see whole requests.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.got = append(w.got, r)
		answer := w.answer
		w.mu.Unlock()
		if answer != nil {
			answer(rw, r)
		}
	})}
	go server.Serve(ln)
	t.Cleanup(func() { server.Close() })
	w.f.change(func() { w.f.dav = ln.Addr().String() })
	return w
}

func (w *davWorld) record(s account.Settings) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail != nil && s != w.saved.Settings {
		return w.fail
	}
	w.saved.Settings = s
	return nil
}

func freeTestPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func (w *davWorld) set(c DriveProxyChange) error {
	return w.i.SetDriveProxy(c, func() (int, error) { return freeTestPort(w.t), nil }, w.record)
}

func (w *davWorld) on() (url, password string) {
	w.t.Helper()
	yes := true
	if err := w.set(DriveProxyChange{On: &yes}); err != nil {
		w.t.Fatal(err)
	}
	p := w.i.View().DriveProxy
	login, err := w.i.DriveProxyLogin()
	if err != nil || !p.On || p.State != protocol.DriveProxyOpen || login.User != "tailsocks" || len(login.Password) < 20 {
		w.t.Fatalf("%+v, %v", p, err)
	}
	if host, _, err := net.SplitHostPort(p.Addr); host != "127.0.0.1" || err != nil {
		w.t.Fatalf("it listens on %s", p.Addr)
	}
	return "http://" + p.Addr, login.Password
}

func (w *davWorld) requests() []*http.Request {
	w.mu.Lock()
	defer w.mu.Unlock()
	got := w.got
	w.got = nil
	return got
}

// ask sends a request without following redirects.
func ask(t *testing.T, method, url, password string, header ...string) (code int, body string, answer http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if password != "" {
		req.SetBasicAuth("tailsocks", password)
	}
	for n := 0; n < len(header); n += 2 {
		req.Header.Set(header[n], header[n+1])
	}
	transport := &http.Transport{DisableKeepAlives: true}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b), resp.Header
}

var davWrites = []string{"PUT", "DELETE", "MKCOL", "COPY", "MOVE", "PROPPATCH", "LOCK", "UNLOCK"}

func TestDriveProxyIsOffAndAlwaysHasAPassword(t *testing.T) {
	w := newDAVWorld(t)
	if p := w.i.View().DriveProxy; p.On || p.State != protocol.DriveProxyOff || p.Addr != "" || p.ReadOnly {
		t.Errorf("at first it is %+v", p)
	}
	if _, err := w.i.DriveProxyLogin(); !errors.Is(err, ErrState) {
		t.Errorf("there is a password already: %v", err)
	}
	url, password := w.on()
	for _, wrong := range []string{"", password + "x", password[1:], strings.ToLower(password)} {
		for _, method := range append([]string{"GET", "OPTIONS", "PROPFIND", "TRACE"}, davWrites...) {
			code, _, header := ask(t, method, url+"/me@example.com/nas", wrong)
			if code != http.StatusUnauthorized || !strings.HasPrefix(header.Get("WWW-Authenticate"), "Basic ") {
				t.Errorf("%s with %q: %d, %v", method, wrong, code, header)
			}
		}
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("", password)
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without the name: %v, %v", resp, err)
	} else {
		resp.Body.Close()
	}
	if got := w.requests(); len(got) != 0 {
		t.Errorf("%d requests without the password reached Taildrive", len(got))
	}
	// It is in no file but its own, and in no snapshot.
	view, err := json.Marshal(w.i.View())
	if err != nil || strings.Contains(string(view), password) {
		t.Errorf("the snapshot has the password, %v", err)
	}
	found := 0
	err = filepath.Walk(w.i.cfg.Root, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), password) {
			found++
			if filepath.Dir(path) != w.i.driveProxyDir() || !windows && fi.Mode().Perm() != 0o600 {
				t.Errorf("the password is in %s, %v", path, fi.Mode())
			}
		}
		return err
	})
	if found != 1 || err != nil {
		t.Errorf("the password is in %d files, %v", found, err)
	}
}

// Whatever a request says, it only reaches the account's own Taildrive, and
// nobody there gets the password.
func TestDriveProxyReachesOnlyTaildriveAndKeepsItsPassword(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	withLogin := strings.Replace(url, "http://", "http://tailsocks:"+password+"@", 1)
	for _, method := range append([]string{"GET", "HEAD", "OPTIONS", "PROPFIND"}, davWrites...) {
		code, _, _ := ask(t, method, url+"/me@example.com/nas/a%20b%2Fc?q", password,
			"Cookie", "secret", "Proxy-Authorization", "Basic secret", "Depth", "1",
			"Destination", withLogin+"/me@example.com/nas/to%20here")
		got := w.requests()
		if code != http.StatusOK || len(got) != 1 {
			t.Fatalf("%s: %d, %d requests", method, code, len(got))
		}
		r := got[0]
		if r.Method != method || r.Host != "100.100.100.100:8080" || r.RequestURI != "/me@example.com/nas/a%20b%2Fc?q" {
			t.Errorf("%s: it was %s %s at %s", method, r.Method, r.RequestURI, r.Host)
		}
		if to := r.Header.Get("Destination"); to != "http://100.100.100.100:8080/me@example.com/nas/to%20here" {
			t.Errorf("%s: the destination is %q", method, to)
		}
		if all := fmt.Sprint(r.Header); strings.Contains(all, password) || strings.Contains(all, "ecret") ||
			r.Header.Get("Authorization") != "" || r.Header.Get("Depth") != "1" {
			t.Errorf("%s: the headers are %s", method, all)
		}
	}
	for _, method := range []string{"POST", "TRACE", "SEARCH", "PATCH"} {
		if code, _, _ := ask(t, method, url, password); code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, code)
		}
	}
	// As a client asks a proxy.
	login := "Authorization: " + basic(password)
	for _, tt := range []struct{ line, header, want string }{
		{"CONNECT example.com:443", login, "405"},
		{"GET http://example.com/x", login, "200"},
		{"GET /", login + "\r\nUpgrade: ts-dial\r\nConnection: upgrade", "200"},
		{"OPTIONS *", "X: y", "401"},
	} {
		c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(c, tt.line+" HTTP/1.1\r\nHost: example.com\r\n"+tt.header+"\r\nConnection: close\r\n\r\n")
		b, _ := io.ReadAll(c)
		c.Close()
		if !strings.HasPrefix(string(b), "HTTP/1.1 "+tt.want) {
			t.Errorf("%s: %.100q", tt.line, b)
		}
	}
	for _, r := range w.requests() {
		if r.Host != "100.100.100.100:8080" || r.Method != "GET" || r.Header.Get("Upgrade") != "" {
			t.Errorf("%s %s at %s, %v", r.Method, r.RequestURI, r.Host, r.Header)
		}
	}
}

func basic(password string) string {
	r := &http.Request{Header: http.Header{}}
	r.SetBasicAuth("tailsocks", password)
	return r.Header.Get("Authorization")
}

func TestDriveProxyReadOnly(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	yes, no := true, false
	if err := w.set(DriveProxyChange{ReadOnly: &yes}); err != nil {
		t.Fatal(err)
	}
	for _, method := range davWrites {
		if code, body, _ := ask(t, method, url+"/a", password); code != http.StatusForbidden || !strings.Contains(body, "read-only") {
			t.Errorf("%s: %d, %s", method, code, body)
		}
	}
	if got := w.requests(); len(got) != 0 {
		t.Errorf("%d requests reached Taildrive", len(got))
	}
	for _, method := range []string{"GET", "HEAD", "PROPFIND"} {
		if code, _, _ := ask(t, method, url+"/a", password); code != http.StatusOK {
			t.Errorf("%s: %d", method, code)
		}
	}
	if _, _, h := ask(t, "OPTIONS", url, password); h.Get("DAV") != "1" || strings.Contains(h.Get("Allow"), "PUT") {
		t.Errorf("it offers %v", h)
	}
	if err := w.set(DriveProxyChange{ReadOnly: &no}); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := ask(t, "PUT", url+"/a", password); code != http.StatusOK {
		t.Errorf("not read-only any more: %d", code)
	}
}

// The port and the password only change if the user wants it, and the old
// ones are over at once.
func TestDriveProxyKeepsItsPortAndPassword(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	no := false
	if err := w.set(DriveProxyChange{On: &no}); err != nil {
		t.Fatal(err)
	}
	if p := w.i.View().DriveProxy; p.On || p.State != protocol.DriveProxyOff || "http://"+p.Addr != url {
		t.Errorf("turned off: %+v", p)
	}
	if c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://")); err == nil {
		c.Close()
		t.Error("it is still open")
	}
	if again, same := w.on(); again != url || same != password {
		t.Errorf("turned on again: %s instead of %s", again, url)
	}

	// The next layer has the same ones. A file that a crash has left goes.
	w.i.leaveDriveProxy()
	stale := filepath.Join(w.i.driveProxyDir(), "STALE")
	if err := os.WriteFile(stale, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	next, err := New(w.i.cfg, w.saved)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.drop.Close)
	t.Cleanup(next.leaveDriveProxy)
	next.webdav.closeFirst = next.cfg.UpdateReach
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an old password: %v", err)
	}
	next.OpenDriveProxy()
	until(t, next, "open", func(v protocol.Account) bool { return v.DriveProxy.State == protocol.DriveProxyOpen })
	if code, body, _ := ask(t, "GET", url, password); code != http.StatusServiceUnavailable || !strings.Contains(body, "stopped") {
		t.Errorf("while its account is stopped: %d, %s", code, body)
	}

	w.i = next
	if err := w.set(DriveProxyChange{NewPassword: true}); err != nil {
		t.Fatal(err)
	}
	login, err := next.DriveProxyLogin()
	if err != nil || login.Password == password {
		t.Fatalf("no new password: %v", err)
	}
	if code, _, _ := ask(t, "GET", url, password); code != http.StatusUnauthorized {
		t.Errorf("with the old password: %d", code)
	}
	files, err := os.ReadDir(next.driveProxyDir())
	if len(files) != 1 || err != nil {
		t.Errorf("the passwords are %v, %v", files, err)
	}
	if err := w.set(DriveProxyChange{NewPort: true}); err != nil {
		t.Fatal(err)
	}
	if p := next.View().DriveProxy; "http://"+p.Addr == url || p.State != protocol.DriveProxyOpen {
		t.Errorf("with a new port: %+v", p)
	}
	if c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://")); err == nil {
		c.Close()
		t.Error("the old port is still open")
	}
}

// As Android's TestStopDriveProxyCutsATransferInFlight.
func TestDriveProxyCutsWhatIsGoingOn(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	ended := make(chan struct{})
	w.mu.Lock()
	w.answer = func(rw http.ResponseWriter, r *http.Request) {
		io.WriteString(rw, "half")
		rw.(http.Flusher).Flush()
		<-r.Context().Done()
		close(ended)
	}
	w.mu.Unlock()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("tailsocks", password)
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadFull(resp.Body, make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	no := false
	if err := w.set(DriveProxyChange{On: &no}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err == nil {
		t.Error("half of a file looks whole")
	}
	<-ended
}

// Nothing listens before every tailnet is kept out, and the errors are shown.
func TestDriveProxyStaysClosedIfSomethingIsWrong(t *testing.T) {
	w := newDAVWorld(t)
	yes := true
	failed := func(what, why string, err error) {
		t.Helper()
		p := w.i.View().DriveProxy
		if err == nil || !strings.Contains(err.Error(), why) || !p.On || p.State != protocol.DriveProxyFailed || !strings.Contains(p.Problem, why) {
			t.Errorf("%s: %v, %+v", what, err, p)
		}
		if p.Addr != "" && what != "another program" {
			if c, err := net.Dial("tcp", p.Addr); err == nil {
				c.Close()
				t.Errorf("%s: it is open", what)
			}
		}
	}

	w.fail = errors.New("no space")
	if err := w.set(DriveProxyChange{On: &yes}); err == nil || w.i.View().DriveProxy.On {
		t.Errorf("not recorded: %v, %+v", err, w.i.View().DriveProxy)
	}
	if files, _ := os.ReadDir(w.i.driveProxyDir()); len(files) != 0 {
		t.Errorf("a password that nobody needs stays: %v", files)
	}
	w.fail = nil

	// The policy cannot be written: something else is in its place.
	policy := w.i.cfg.reachFile(w.i.acc.ID)
	if err := os.MkdirAll(filepath.Join(policy, "full"), 0o700); err != nil {
		t.Fatal(err)
	}
	failed("no policy", "not certain", w.set(DriveProxyChange{On: &yes}))
	if err := os.RemoveAll(policy); err != nil {
		t.Fatal(err)
	}
	w.on()
	b, err := os.ReadFile(policy)
	if err != nil || !strings.Contains(string(b), fmt.Sprintf("close tcp %d\n", w.saved.Settings.DrivePort)) {
		t.Errorf("the policy does not close the port: %s, %v", b, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	taken := func() (int, error) { return ln.Addr().(*net.TCPAddr).Port, nil }
	failed("another program", "in use", w.i.SetDriveProxy(DriveProxyChange{NewPort: true}, taken, w.record))
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	w.on() // once more, at the same port

	if err := os.Remove(filepath.Join(w.i.driveProxyDir(), w.saved.Settings.DriveAuth)); err != nil {
		t.Fatal(err)
	}
	readOnly := true // so it is opened again
	failed("no password", "make a new one", w.set(DriveProxyChange{ReadOnly: &readOnly}))
	if err := w.set(DriveProxyChange{NewPassword: true}); err != nil {
		t.Fatal(err)
	}
	if p := w.i.View().DriveProxy; p.State != protocol.DriveProxyOpen {
		t.Errorf("with a new password: %+v", p)
	}
}

func TestDriveProxySaysWhy(t *testing.T) {
	w := newDAVWorld(t)
	url, password := w.on()
	w.mu.Lock()
	w.answer = func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) } // as without drive:access
	w.mu.Unlock()
	if code, _, _ := ask(t, "GET", url, password); code != http.StatusBadGateway {
		t.Errorf("a closed connection: %d", code)
	}
	w.f.change(func() { w.f.status.Self.CapMap = nil })
	if code, body, _ := ask(t, "GET", url, password); code != http.StatusServiceUnavailable || !strings.Contains(body, "drive:access") {
		t.Errorf("no attribute: %d, %s", code, body)
	}
	// What tailscaled does not connect itself is not connected at all.
	w.f.change(func() {
		w.f.self = "192.0.2.1:8080"
		w.f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.TaildriveAccess: nil}
	})
	if code, body, _ := ask(t, "GET", url, password); code != http.StatusBadGateway || !strings.Contains(body, "does not go around it") {
		t.Errorf("Dial-Self: %d, %s", code, body)
	}
	w.i.update(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if code, body, _ := ask(t, "GET", url, password); code != http.StatusServiceUnavailable || !strings.Contains(body, "stopped") {
		t.Errorf("a stopped account: %d, %s", code, body)
	}
}

// Every policy closes its port, also while it is off, and no setting opens it.
func TestTheTailnetsNeverReachTheDriveProxy(t *testing.T) {
	a := account.Account{ID: "a", SocksPort: 1, HTTPPort: 2, Settings: account.Settings{DrivePort: 5}}
	b := account.Account{ID: "b", SocksPort: 3, HTTPPort: 4, Settings: account.Settings{DrivePort: 6, DriveOn: true}}
	for _, s := range []account.Settings{
		{}, {OpenSocks: true, OpenHTTP: true, OpenUDP: true}, {Strict: true, OpenPorts: "5,6,7", OpenSocks: true},
	} {
		s.DrivePort = 5
		own := a
		own.Settings = s
		policy, err := reachPolicy([]account.Account{own, b}, own, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, port := range []int{5, 6} {
			text := string(policy)
			if !strings.Contains(text, fmt.Sprintf("close tcp %d\n", port)) || strings.Contains(text, fmt.Sprintf("open tcp %d\n", port)) {
				t.Errorf("%+v leaves %d open:\n%s", s, port, text)
			}
		}
	}
	// Serve and the control server's proxy know it as one of ours.
	cfg := &Config{Root: t.TempDir(), Logf: t.Logf, Accounts: func() []account.Account { return []account.Account{a, b} }}
	if err := cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	for target, own := range map[string]bool{"http://127.0.0.1:5": true, "localhost:6": true, "http://127.0.0.1:7": false} {
		if leadsToOwn(target, cfg.proxyPorts()) != own {
			t.Errorf("%s leads to one of ours: want %v", target, own)
		}
	}
}

// The real wait: a tailscaled may still trust what it has read before. Until
// that is over, nothing listens.
func TestDriveProxyWaitsForEveryPolicy(t *testing.T) {
	w := newDAVWorld(t)
	w.i.webdav.closeFirst = nil
	began, yes, done := time.Now(), true, make(chan error, 1)
	go func() { done <- w.set(DriveProxyChange{On: &yes}) }()
	// Without the wait it may already be open when we look.
	until(t, w.i, "it begins", func(v protocol.Account) bool {
		return v.DriveProxy.State == protocol.DriveProxyStarting || v.DriveProxy.State == protocol.DriveProxyOpen
	})
	if c, err := net.Dial("tcp", w.i.View().DriveProxy.Addr); err == nil {
		c.Close()
		t.Error("it is open before every tailscaled follows its policy")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took < reachDelay {
		t.Errorf("a changed policy was waited for only %v", took)
	}
	if p := w.i.View().DriveProxy; p.State != protocol.DriveProxyOpen {
		t.Errorf("after the wait: %+v", p)
	}
}

// After Leave nothing opens it any more, also what was about to.
func TestTheDriveProxyEndsWithTheLayer(t *testing.T) {
	w := newDAVWorld(t)
	url, _ := w.on()
	w.i.Leave()
	w.i.OpenDriveProxy()
	w.i.webdav.op.Lock() // perhaps after it, and perhaps before it
	err := w.i.applyDriveProxy()
	w.i.webdav.op.Unlock()
	if err != nil {
		t.Error(err)
	}
	if c, err := net.Dial("tcp", strings.TrimPrefix(url, "http://")); err == nil {
		c.Close()
		t.Error("it is open")
	}
}

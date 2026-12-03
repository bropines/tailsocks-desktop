package managed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The cases are those of Android's appctr/remote_*_test.go, and those of what
// is different here.

const (
	phone   = "100.64.0.2" // of the user
	friend  = "100.64.0.3" // of somebody else
	server4 = "100.64.0.1" // ours
)

// fakeHost is a tailscaled.
type fakeHost struct {
	mu      sync.Mutex
	callers map[string]Caller // by address
	self    Self
	selfErr error
	status  Status
	onWhoIs func() // called without mu

	fakeSettings // see change_test.go
}

func (h *fakeHost) set(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f()
}

func (h *fakeHost) change(addr string, f func(c *Caller)) {
	h.set(func() {
		c := h.callers[addr]
		f(&c)
		h.callers[addr] = c
	})
}

func (h *fakeHost) WhoIs(_ context.Context, addr netip.Addr) (Caller, error) {
	h.mu.Lock()
	c, ok := h.callers[addr.String()]
	hook := h.onWhoIs
	h.mu.Unlock()
	if hook != nil { // after the answer, so it can be old
		hook()
	}
	if !ok {
		return c, errUnknown
	}
	return c, nil
}

func (h *fakeHost) Self(context.Context) (Self, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.self, h.selfErr
}

func (h *fakeHost) Status(context.Context) (Status, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status, nil
}

type fakeClock struct {
	mu   sync.Mutex
	now  time.Time
	boot string
	up   time.Duration
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Boot() (string, time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.boot, c.up
}

func (c *fakeClock) set(f func(c *fakeClock)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(c)
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now, c.up = c.now.Add(d), c.up+d
}

// pipes is what tailscaled hands over.
type pipes struct {
	out   chan net.Conn
	ended chan struct{}
	once  sync.Once
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case c := <-p.out:
		return c, nil
	case <-p.ended:
		return nil, net.ErrClosed
	}
}

func (p *pipes) Close() error {
	p.once.Do(func() { close(p.ended) })
	return nil
}

func (p *pipes) Addr() net.Addr { return &net.TCPAddr{} }

func (p *pipes) dial(from string) (net.Conn, error) {
	ours, theirs := net.Pipe()
	select {
	case p.out <- &conn{Conn: ours, peer: netip.AddrPortFrom(netip.MustParseAddr(from), 40000)}:
		return theirs, nil
	case <-p.ended:
		return nil, errors.New("refused")
	}
}

type rig struct {
	t      testing.TB
	dir    string
	host   *fakeHost
	clock  *fakeClock
	m      *Manager
	ln     *pipes
	served chan error
	code   string
}

func newRig(t testing.TB) *rig {
	t.Helper()
	r := &rig{
		t: t, dir: t.TempDir(), code: "123456",
		clock: &fakeClock{now: time.Unix(1_800_000_000, 0), boot: "boot-1", up: time.Hour},
		host: &fakeHost{
			callers: map[string]Caller{
				phone:   {Node: "nPHONE", Key: "nodekey:1", User: 1, Login: "me@example.com", Name: "my-phone"},
				friend:  {Node: "nFRIEND", Key: "nodekey:2", User: 2, Login: "bob@example.com", Name: "bobs-phone"},
				server4: {Node: "nSELF", Key: "nodekey:0", User: 1, Name: "pc"},
			},
			self:   Self{Identity: Identity{"0123456789ab", "nSELF", "https://one.example"}, User: 1, Name: "pc", DNSName: "pc.example"},
			status: Status{State: "Running", Version: "1.2.3", AppVersion: "0.9", OS: "Linux", KeyExpiry: 1_900_000_000},

			fakeSettings: newSettings(),
		},
	}
	// Without a file it would be off.
	if err := os.WriteFile(r.path(), []byte(`{"version":1,"pairings":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r.start(true)
	t.Cleanup(func() { r.m.Close(); <-r.served })
	return r
}

func (r *rig) path() string { return filepath.Join(r.dir, "managed.json") }

func (r *rig) start(on bool) {
	if r.m != nil {
		r.m.Close() // the last layer tries no write again
	}
	r.m = open(r.dir, on, r.host, r.clock, func() {}, r.t.Logf)
	r.m.newCode = func() string { return r.code }
	// The tests of the limits have their own.
	r.m.global, r.m.perNode, r.m.pairs = newLimiter(1e6, 1e6), newLimiter(1e6, 1e6), newLimiter(1e6, 1e6)
	r.serve()
}

func (r *rig) serve() {
	ln, served := &pipes{out: make(chan net.Conn), ended: make(chan struct{})}, make(chan error, 1)
	r.ln, r.served = ln, served
	go func() { served <- r.m.Serve(context.Background(), ln); close(served) }()
}

// restart is a new layer.
func (r *rig) restart() {
	r.m.Close()
	<-r.served
	r.start(true)
}

// offThenOn is after a start that could not trust the file, so it is off
// although accounts.json says on. The user turns it on again.
func (r *rig) offThenOn() {
	r.t.Helper()
	if err := <-r.served; !errors.Is(err, errOff) || r.m.View().On {
		r.t.Errorf("it is on: %v", err)
	}
	r.m.On()
	r.serve()
}

type reply struct {
	status int
	err    error
	body   map[string]any
	raw    string
}

func (a reply) is(status int, word string) bool {
	return a.err == nil && a.status == status && (word == "" || a.body["error"] == word)
}

func (r *rig) want(what string, a reply, status int, word string) {
	r.t.Helper()
	if !a.is(status, word) {
		r.t.Errorf("%s: %d, %v, %s; want %d %s", what, a.status, a.err, a.raw, status, word)
	}
}

func send(c net.Conn, method, path, token, body string, change func(*http.Request)) (a reply) {
	c.SetDeadline(time.Now().Add(10 * time.Second))
	req, err := http.NewRequest(method, "http://"+server4+":28115"+path, strings.NewReader(body))
	if err != nil {
		return reply{err: err}
	}
	req.Header.Set("X-Tailsocks-Remote", "2")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if change != nil {
		change(req)
	}
	sent := make(chan error, 1)
	go func() { sent <- req.Write(c) }() // an answer can come before all is sent
	a.status, a.body, a.raw, a.err = receive(c, req)
	if a.err != nil {
		c.Close()
		<-sent
	}
	return a
}

func (r *rig) call(from, method, path, token, body string) reply {
	return r.callWith(from, method, path, token, body, nil)
}

func (r *rig) callWith(from, method, path, token, body string, change func(*http.Request)) reply {
	c, err := r.ln.dial(from)
	if err != nil {
		return reply{err: err}
	}
	defer c.Close()
	return send(c, method, path, token, body, func(req *http.Request) {
		req.Close = true
		if change != nil {
			change(req)
		}
	})
}

// showCode waits for Serve, which begins on its own.
func (r *rig) showCode() protocol.ManagedCode {
	r.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		c, err := r.m.Code(context.Background(), nil)
		if err == nil {
			return c
		}
		if time.Now().After(end) {
			r.t.Fatal(err)
		}
	}
}

func pairBody(code string) string { return fmt.Sprintf(`{"code":%q}`, code) }

func (r *rig) pair(from string) string {
	r.t.Helper()
	code := r.showCode().Code
	a := r.call(from, "POST", "/v1/pair", "", pairBody(code))
	r.want("pairing", a, 200, "")
	token, _ := a.body["token"].(string)
	if len(token) < 40 {
		r.t.Fatalf("no token: %s", a.raw)
	}
	r.code = map[string]string{"123456": "234567", "234567": "345678"}[r.code]
	return token
}

func (r *rig) ops() (ops []string) {
	for _, e := range r.m.Page("").Events {
		ops = append(ops, e.Op+" "+e.Detail)
	}
	return ops
}

func (r *rig) logged(op string) bool {
	return slices.ContainsFunc(r.ops(), func(s string) bool { return strings.HasPrefix(s, op) })
}

func TestPair(t *testing.T) {
	r := newRig(t)
	r.want("no code yet", r.call(phone, "POST", "/v1/pair", "", pairBody("123456")), 403, "closed")
	if a := r.call(phone, "GET", "/v1/hello", "", ""); a.body["pairing"] != false || a.body["nodeId"] != "nSELF" {
		t.Errorf("hello: %s", a.raw)
	}
	c := r.showCode()
	if c.QR != "tsremote:1?c=123456&h=pc&n=nSELF" || c.Left != 600 {
		t.Errorf("the code: %+v", c)
	}
	if a := r.call(phone, "GET", "/v1/hello", "", ""); a.body["pairing"] != true {
		t.Errorf("hello with a code: %s", a.raw)
	}
	mine := r.pair(phone)
	r.want("the same code again", r.call(friend, "POST", "/v1/pair", "", pairBody("123456")), 409, "used")
	theirs := r.pair(friend)

	p := r.m.Page("")
	if len(p.Devices) != 2 || p.Devices[0].Class != "owner" || p.Devices[0].Left != -1 ||
		p.Devices[1].Class != "guest" || p.Devices[1].Left != 24*60*60 {
		t.Errorf("the devices: %+v", p.Devices)
	}
	if v := r.m.View(); v.Paired != 2 || len(v.Notices) != 2 || v.Notices[0].Op != protocol.ManagedPaired || v.Notices[0].Name != "bobs-phone" {
		t.Errorf("the view: %+v", v)
	}
	// Only hashes are on the disk, and only for the user.
	b, err := os.ReadFile(r.path())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(mine)) || bytes.Contains(b, []byte(theirs)) || !bytes.Contains(b, []byte(hashToken(mine))) {
		t.Error("the file does not have only the hashes")
	}
	if fi, err := os.Stat(r.path()); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v, %v", fi.Mode(), err)
	}

	// A new layer knows the pairings, and no code.
	r.showCode()
	r.restart()
	r.want("after a restart", r.call(phone, "GET", "/v1/status", mine, ""), 200, "")
	r.want("a guest after a restart", r.call(friend, "GET", "/v1/status", theirs, ""), 200, "")
	if a := r.call(phone, "GET", "/v1/hello", "", ""); a.body["pairing"] != false {
		t.Errorf("a code has come back: %s", a.raw)
	}
	// Pairing again ends the old token.
	r.code = "345678"
	again := r.pair(phone)
	r.want("the old token", r.call(phone, "GET", "/v1/status", mine, ""), 401, "unauthorized")
	r.want("the new token", r.call(phone, "GET", "/v1/status", again, ""), 200, "")
}

// Wrong codes are counted for all devices together. What cannot be a code is
// no guess.
func TestWrongCodes(t *testing.T) {
	r := newRig(t)
	c := r.showCode()
	for _, body := range []string{"", `{}`, pairBody("12345"), pairBody("12345x"), pairBody("１２３４５６")} {
		r.want(body, r.call(phone, "POST", "/v1/pair", "", body), 400, "bad_request")
	}
	for left, from := range map[int]string{4: phone} {
		a := r.call(from, "POST", "/v1/pair", "", pairBody("000000"))
		if !a.is(403, "wrong") || a.body["attemptsLeft"] != float64(left) {
			t.Errorf("the first wrong one: %s", a.raw)
		}
	}
	for range 3 {
		r.want("wrong", r.call(friend, "POST", "/v1/pair", "", pairBody("000000")), 403, "wrong")
	}
	if w := r.m.Page(c.ID).Window; w == nil || w.AttemptsLeft != 1 || w.LastWrong != "bobs-phone" {
		t.Errorf("the window: %+v", w)
	}
	r.want("the last one", r.call(phone, "POST", "/v1/pair", "", pairBody("000000")), 403, "locked")
	r.want("the right one is too late", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 403, "closed")
	if p := r.m.Page(c.ID); p.Window != nil || p.Ended == nil || p.Ended.Result != protocol.ManagedCodeLocked || len(p.Devices) != 0 {
		t.Errorf("the page: %+v", p)
	}
	if v := r.m.View(); len(v.Notices) != 1 || v.Notices[0].Op != protocol.ManagedPairLocked || v.Code {
		t.Errorf("the view: %+v", v)
	}
}

func TestCodeTime(t *testing.T) {
	r := newRig(t)
	c := r.showCode()
	r.clock.advance(codeTime - time.Second)
	if w := r.m.Page(c.ID).Window; w == nil || w.Left != 1 {
		t.Fatalf("the window: %+v", w)
	}
	// Setting the clock back does not make it longer.
	r.clock.mu.Lock()
	r.clock.now = r.clock.now.Add(-time.Hour)
	r.clock.mu.Unlock()
	r.clock.advance(time.Second)
	r.want("too late", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 403, "closed")
}

// The code ends if its page does not ask for it any more, and another page
// does not keep it.
func TestCodeLease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		synctest.Wait()
		c, err := r.m.Code(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for range 10 {
			time.Sleep(leaseTime - time.Second)
			if r.m.Page(c.ID).Window == nil {
				t.Fatal("it has ended while its page was open")
			}
		}
		time.Sleep(leaseTime - time.Second)
		if r.m.Page("another").Window != nil || r.m.Page("").Window != nil {
			t.Error("another page sees it")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if v := r.m.View(); v.Code {
			t.Error("it can still be used")
		}
		r.m.Hide(c.ID) // nothing
		r.m.Close()
	})
}

func TestFull(t *testing.T) {
	r := newRig(t)
	for n := range maxPairings {
		r.m.store.put(pairing{Node: fmt.Sprintf("n%d", n), Class: "owner", Hash: noHash})
	}
	r.m.store.data.Identity = r.host.self.Identity
	c := r.showCode()
	r.want("full", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 409, "full")
	if err := r.m.Remove("n0"); err != nil {
		t.Fatal(err)
	}
	r.want("the code can still be used", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 200, "")
}

// A pairing is only for the device, user, class, account, node and server that
// it was made for.
func TestBinding(t *testing.T) {
	ok := func(*rig) {}
	for _, tt := range []struct {
		name, from string
		change     func(r *rig)
		status     int
		word, log  string
		gone       bool // the pairing too
	}{
		{"the control", phone, ok, 200, "", "", false},
		{"another device", friend, ok, 401, "unauthorized", "", false},
		{"nobody", "100.64.0.99", ok, 0, "", "", false},
		{"this node", server4, ok, 0, "", "", false},
		{"another user", phone, func(r *rig) { r.host.change(phone, func(c *Caller) { c.User = 7 }) }, 401, "unauthorized", "denied user_changed", false},
		{"tags", phone, func(r *rig) { r.host.change(phone, func(c *Caller) { c.Tagged = true }) }, 401, "unauthorized", "denied class_lost: owner", false},
		{"shared", phone, func(r *rig) { r.host.change(phone, func(c *Caller) { c.Shared = true }) }, 401, "unauthorized", "denied class_lost: owner", false},
		{"our tags", phone, func(r *rig) { r.host.set(func() { r.host.self.Tagged = true }) }, 401, "unauthorized", "denied class_lost: owner", false},
		{"not connected", phone, func(r *rig) { r.host.set(func() { r.host.selfErr = errUnknown }) }, 0, "", "", false},
		{"no key", phone, func(r *rig) { r.host.change(phone, func(c *Caller) { c.Key = "" }) }, 0, "", "", false},
		{"we are another node", phone, func(r *rig) { r.host.set(func() { r.host.self.Node = "nNEW" }) }, 401, "unauthorized", "reset another_node", true},
		{"another server", phone, func(r *rig) { r.host.set(func() { r.host.self.Control = "https://two.example" }) }, 401, "unauthorized", "reset another_node", true},
		{"another account", phone, func(r *rig) { r.host.set(func() { r.host.self.Account = "ba9876543210" }) }, 401, "unauthorized", "reset another_node", true},
		{"logged out", phone, func(r *rig) { r.m.Clear(); <-r.served; r.serve() }, 401, "unauthorized", "reset logged_out", true},
		{"removed", phone, func(r *rig) { r.m.Remove("nPHONE") }, 401, "unauthorized", "revoked", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			token := r.pair(phone)
			tt.change(r)
			a := r.call(tt.from, "GET", "/v1/status", token, "")
			if tt.status == 0 {
				if a.err == nil {
					t.Errorf("an answer: %s", a.raw)
				}
			} else {
				r.want("the status", a, tt.status, tt.word)
			}
			if tt.log != "" && !r.logged(tt.log) {
				t.Errorf("%q is not in the journal: %q", tt.log, r.ops())
			}
			if gone := r.m.View().Paired == 0; gone != tt.gone {
				t.Errorf("the pairing is gone: %v", gone)
			}
			b, err := os.ReadFile(r.path())
			if err != nil || bytes.Contains(b, []byte(hashToken(token))) == tt.gone {
				t.Errorf("the hash on the disk, gone %v, %v", tt.gone, err)
			}
		})
	}
}

func TestTokens(t *testing.T) {
	r := newRig(t)
	token := r.pair(phone)
	for _, wrong := range []string{"", "x", token[1:], token + "x", hashToken(token), strings.Repeat("a", 200)} {
		r.want(wrong, r.call(phone, "GET", "/v1/status", wrong, ""), 401, "unauthorized")
		r.want(wrong, r.call(phone, "POST", "/v1/unpair", wrong, ""), 401, "unauthorized")
	}
	// One entry of one device, however often it tries.
	if n := len(slices.DeleteFunc(r.ops(), func(s string) bool { return s != "denied wrong_token" })); n != 1 {
		t.Errorf("%d entries in the journal", n)
	}
	r.want("the right one", r.call(phone, "GET", "/v1/status", token, ""), 200, "")
	r.want("the end", r.call(phone, "POST", "/v1/unpair", token, "{}"), 200, "")
	r.want("after the end", r.call(phone, "GET", "/v1/status", token, ""), 401, "unauthorized")
	if !r.logged("unpaired") {
		t.Errorf("the journal: %q", r.ops())
	}
}

// The key of a device, and who we are, cannot change on an open connection.
func TestSameConnection(t *testing.T) {
	for name, change := range map[string]func(h *fakeHost){
		"its key": func(h *fakeHost) { h.change(phone, func(c *Caller) { c.Key = "nodekey:9" }) },
		"its ID":  func(h *fakeHost) { h.change(phone, func(c *Caller) { c.Node = "nFRIEND" }) },
		"us":      func(h *fakeHost) { h.set(func() { h.self.Control = "https://two.example" }) },
		"nothing": nil,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			token := r.pair(phone)
			c, err := r.ln.dial(phone)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			r.want("before", send(c, "GET", "/v1/status", token, "", nil), 200, "")
			if change == nil { // the control
				r.want("again", send(c, "GET", "/v1/status", token, "", nil), 200, "")
				return
			}
			change(r.host)
			r.want("after", send(c, "GET", "/v1/status", token, "", nil), 403, "forbidden")
		})
	}
}

// What tailscaled has said before an off or a logout is not used after it,
// also if it is on again by then.
func TestOldAnswers(t *testing.T) {
	for name, change := range map[string]func(m *Manager){
		"off and on": func(m *Manager) { m.mu.Lock(); m.epoch++; m.mu.Unlock() }, // and its connection lives
		"off":        func(m *Manager) { m.mu.Lock(); m.on = false; m.mu.Unlock() },
		"nothing":    func(*Manager) {},
	} {
		for _, path := range []string{"/v1/hello", "/v1/status", "/v1/pair", "/v1/unpair", "/v1/identify"} {
			t.Run(name+path, func(t *testing.T) {
				r := newRig(t)
				token := r.pair(phone)
				code := r.showCode().Code
				c, err := r.ln.dial(phone)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				r.want("before", send(c, "GET", "/v1/status", token, "", nil), 200, "")
				r.host.set(func() { r.host.onWhoIs = func() { change(r.m) } })
				method, body := "GET", ""
				if path != "/v1/hello" && path != "/v1/status" {
					method, body = "POST", "{}"
				}
				if path == "/v1/pair" {
					body = pairBody(code)
				}
				a := send(c, method, path, token, body, nil)
				if name == "nothing" {
					r.want("the control", a, 200, "")
				} else {
					r.want("after", a, 503, "unavailable")
					if r.m.store.find("nPHONE") == nil || r.m.store.find("nPHONE").Hash != hashToken(token) {
						t.Error("the pairing has changed")
					}
				}
			})
		}
	}
}

// Off ends what is open, and nothing new begins, also not one that has waited
// since before.
func TestOff(t *testing.T) {
	r := newRig(t)
	token := r.pair(phone)
	code := r.showCode()
	c, err := r.ln.dial(phone)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r.want("before", send(c, "GET", "/v1/status", token, "", nil), 200, "")
	old := r.ln
	r.m.Off()
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("the connection goes on: %v", err)
	}
	if err := <-r.served; !errors.Is(err, errOff) {
		t.Errorf("Serve: %v", err)
	}
	if _, err := old.dial(phone); err == nil {
		t.Error("a new connection")
	}
	if v := r.m.View(); v.On || v.Code || v.Paired != 1 {
		t.Errorf("the view: %+v", v)
	}
	if _, err := r.m.Code(context.Background(), nil); err == nil {
		t.Error("a code while it is off")
	}
	r.serve()
	if err := <-r.served; !errors.Is(err, errOff) {
		t.Errorf("Serve while it is off: %v", err)
	}
	before, cancel := context.WithCancel(context.Background())
	cancel()
	r.m.On()
	if err := r.m.Serve(before, &pipes{ended: make(chan struct{})}); !errors.Is(err, errOff) {
		t.Errorf("Serve from before: %v", err)
	}
	r.serve()
	r.want("on again", r.call(phone, "GET", "/v1/status", token, ""), 200, "")
	r.want("the old code", r.call(phone, "POST", "/v1/pair", "", pairBody(code.Code)), 403, "closed")
}

func TestEnd(t *testing.T) {
	r := newRig(t)
	token := r.pair(phone)
	if err := r.m.End(); err != nil {
		t.Fatal(err)
	}
	<-r.served
	r.start(true) // even if the next one is on
	r.want("after it", r.call(phone, "GET", "/v1/status", token, ""), 401, "unauthorized")
	if !r.logged("revoked_all") {
		t.Errorf("the journal: %q", r.ops())
	}
	if err := r.m.End(); err != nil {
		t.Errorf("again: %v", err)
	}
	<-r.served
	r.m.On()
	r.serve()
}

// A grant that is not on the disk does not exist.
func TestGrantNotSaved(t *testing.T) {
	r := newRig(t)
	r.code = "111111"
	c := r.showCode()
	path := r.path()
	r.m.mu.Lock()
	r.m.store.path = filepath.Join(r.dir, "missing", "managed.json")
	r.m.mu.Unlock()
	r.want("not saved", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 500, "unavailable")
	if v := r.m.View(); v.Paired != 0 || v.Unsaved == "" || len(v.Notices) != 0 {
		t.Errorf("the view: %+v", v)
	}
	r.m.mu.Lock()
	r.m.store.path = path
	r.m.mu.Unlock()
	r.want("the code can still be used", r.call(phone, "POST", "/v1/pair", "", pairBody(c.Code)), 200, "")
	if v := r.m.View(); v.Unsaved != "" {
		t.Errorf("the view: %+v", v)
	}
}

// A removal holds even if nothing can be written, and is owed until it is.
func TestRemovalNotSaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	r := newRig(t)
	token := r.pair(phone)
	lock := func(file, dir os.FileMode) {
		t.Helper()
		if err := errors.Join(os.Chmod(r.dir, 0o700), os.Chmod(r.path(), file), os.Chmod(r.dir, dir)); err != nil {
			t.Fatal(err)
		}
	}
	lock(0o400, 0o500)
	t.Cleanup(func() { os.Chmod(r.dir, 0o700) })
	if err := r.m.Remove("nPHONE"); err == nil {
		t.Error("no error")
	}
	r.want("refused now", r.call(phone, "GET", "/v1/status", token, ""), 401, "unauthorized")
	if v := r.m.View(); v.Unsaved == "" || r.m.Empty() {
		t.Errorf("the view: %+v", v)
	}
	if err := r.m.End(); err == nil {
		t.Error("the end: no error")
	}
	<-r.served
	// A new layer does not trust what it cannot write either.
	r.start(true)
	r.offThenOn()
	r.want("a new layer", r.call(phone, "GET", "/v1/status", token, ""), 401, "unauthorized")
	lock(0o600, 0o700)
	if err := r.m.End(); err != nil {
		t.Error(err)
	}
	b, err := os.ReadFile(r.path())
	if err != nil || bytes.Contains(b, []byte(hashToken(token))) {
		t.Errorf("it is still on the disk, %v", err)
	}
	// Without a new file, the old one is written over.
	r.m.On()
	<-r.served
	r.serve()
	r.code = "222222"
	token = r.pair(phone)
	lock(0o600, 0o500)
	if err := r.m.Remove("nPHONE"); err != nil {
		t.Errorf("written over: %v", err)
	}
	if b, err := os.ReadFile(r.path()); err != nil || bytes.Contains(b, []byte(hashToken(token))) {
		t.Errorf("not written over: %v", err)
	}
}

func TestDamagedFile(t *testing.T) {
	for name, damage := range map[string]func(b []byte) []byte{
		"not JSON":       func([]byte) []byte { return []byte("\x00 no") },
		"empty":          func([]byte) []byte { return nil },
		"cut short":      func(b []byte) []byte { return b[:len(b)/2] },
		"a new version":  func(b []byte) []byte { return bytes.Replace(b, []byte(`"version": 1`), []byte(`"version": 2`), 1) },
		"other pairings": func([]byte) []byte { return []byte(`{"version":1,"pairings":"all"}`) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			token := r.pair(phone)
			b, err := os.ReadFile(r.path())
			if err == nil {
				err = os.WriteFile(r.path(), damage(b), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			r.restart()
			r.offThenOn()
			r.want("the old token", r.call(phone, "GET", "/v1/status", token, ""), 401, "unauthorized")
			if v := r.m.View(); v.Paired != 0 || len(v.Notices) != 1 || v.Notices[0].Op != protocol.ManagedReset {
				t.Errorf("the view: %+v", v)
			}
			if _, err := os.Stat(r.path() + ".corrupt"); err != nil {
				t.Error(err)
			}
		})
	}
}

// Pairings that are not whole are left out, also a guest without an end.
func TestDamagedPairings(t *testing.T) {
	good := pairing{Node: "nA", Class: "owner", Hash: noHash}
	all := []pairing{good, good}
	for _, f := range []func(p *pairing){
		func(p *pairing) { p.Node = "" },
		func(p *pairing) { p.Node = "n/../x" },
		func(p *pairing) { p.Class = "admin" },
		func(p *pairing) { p.Hash = "12" },
		func(p *pairing) { p.Class = "guest" },
		func(p *pairing) { p.Expires = -1 },
	} {
		p := good
		p.Node = fmt.Sprintf("n%d", len(all))
		f(&p)
		all = append(all, p)
	}
	b, err := json.Marshal(data{Version: storeVersion, Pairings: all})
	if err != nil {
		t.Fatal(err)
	}
	s := &store{clock: &fakeClock{}}
	if err := s.decode(b); err != nil || len(s.data.Pairings) != 1 || s.data.Pairings[0] != good {
		t.Errorf("%+v, %v", s.data.Pairings, err)
	}
}

func TestGuestTime(t *testing.T) {
	r := newRig(t)
	token := r.pair(friend)
	left := func(what string, want time.Duration) {
		t.Helper()
		if d := r.m.Page("").Devices; len(d) != 1 || d[0].Left != int64(want/time.Second) {
			t.Fatalf("%s: %+v, want %v", what, d, want)
		}
	}
	date := func(d time.Duration) {
		r.clock.mu.Lock()
		r.clock.now = r.clock.now.Add(d)
		r.clock.mu.Unlock()
	}
	r.clock.advance(time.Hour)
	left("an hour later", 23*time.Hour)
	date(-100 * time.Hour)
	left("with the date set back", 23*time.Hour)
	date(100 * time.Hour)
	r.want("a write", r.call(friend, "GET", "/v1/status", token, ""), 200, "")

	// The computer was off for two hours.
	boot := func(id string, off time.Duration) {
		r.clock.mu.Lock()
		r.clock.boot, r.clock.up, r.clock.now = id, time.Minute, r.clock.now.Add(off)
		r.clock.mu.Unlock()
		r.restart()
	}
	boot("boot-2", 2*time.Hour)
	left("after another start", 21*time.Hour)
	// With a date from before it was paired it gets nothing more.
	r.want("a write", r.call(friend, "POST", "/v1/identify", token, "{}"), 200, "")
	boot("boot-3", -100*time.Hour)
	left("after a start with a wrong date", 21*time.Hour)
	r.clock.advance(21*time.Hour - time.Second)
	r.want("the last second", r.call(friend, "GET", "/v1/status", token, ""), 200, "")
	r.clock.advance(time.Second)
	r.want("too late", r.call(friend, "GET", "/v1/status", token, ""), 401, "unauthorized")
	if !r.logged("expired") {
		t.Errorf("the journal: %q", r.ops())
	}
}

func TestForm(t *testing.T) {
	r := newRig(t)
	token := r.pair(phone)
	for _, tt := range []struct {
		name, method, path, body string
		change                   func(*http.Request)
		status                   int
	}{
		{"the control", "GET", "/v1/status", "", nil, 200},
		{"a browser", "GET", "/v1/status", "", func(q *http.Request) { q.Header.Set("Origin", "null") }, 403},
		{"a name", "GET", "/v1/status", "", func(q *http.Request) { q.Host = "pc.example:28115" }, 403},
		{"an IPv6 address", "GET", "/v1/status", "", func(q *http.Request) { q.Host = "[fd7a:115c:a1e0::1]:28115" }, 200},
		{"another path", "GET", "/v1/stop", "", nil, 404},
		{"another method", "POST", "/v1/status", "{}", nil, 405},
		{"a form", "POST", "/v1/unpair", "a=b", func(q *http.Request) { q.Header.Set("Content-Type", "text/plain") }, 415},
		{"an unknown field", "POST", "/v1/identify", `{"name":"another"}`, nil, 400},
		{"two objects", "POST", "/v1/identify", `{}{}`, nil, 400},
		{"too long", "POST", "/v1/identify", `{}` + strings.Repeat(" ", maxBody), nil, 413},
	} {
		if a := r.callWith(phone, tt.method, tt.path, token, tt.body, tt.change); a.status != tt.status {
			t.Errorf("%s: %d, %v, %s; want %d", tt.name, a.status, a.err, a.raw, tt.status)
		}
	}
	if r.logged("identify") || r.m.View().Paired != 1 {
		t.Errorf("a refused request has done something: %q", r.ops())
	}
}

// Every route for every class, and what the status says about it.
func TestRights(t *testing.T) {
	everybody, guests := []string{"/v1/hello", "/v1/pair"}, []string{"/v1/status", "/v1/identify", "/v1/unpair"}
	for _, class := range []string{"", "guest", "owner"} {
		for _, route := range routes {
			if route.handle != nil && route.op != "" && !slices.Contains(firstRights, route.op) {
				continue // see TestAgreement
			}
			t.Run(class+route.path, func(t *testing.T) {
				r := newRig(t)
				from, token := phone, ""
				switch class {
				case "guest":
					from = friend
					token = r.pair(from)
				case "owner":
					token = r.pair(from)
				}
				body := ""
				if route.method == "POST" {
					body = "{}"
				}
				a := r.call(from, route.method, route.path, token, body)
				switch {
				case route.path == "/v1/pair":
					r.want("it needs a code", a, 400, "bad_request")
				case slices.Contains(everybody, route.path):
					r.want("everybody", a, 200, "")
				case class == "":
					r.want("without a pairing", a, 401, "unauthorized")
				case slices.Contains(guests, route.path):
					r.want("a guest", a, 200, "")
				default:
					if a.status != 403 || a.body["message"] == nil || !r.logged("denied op_never: "+route.op) {
						t.Errorf("it is %d, %s, %q", a.status, a.raw, r.ops())
					}
				}
			})
		}
	}
}

func TestStatus(t *testing.T) {
	r := newRig(t)
	token := r.pair(friend)
	r.host.set(func() {
		r.host.status.Health = slices.Repeat([]string{"a\x1b[2Jb" + strings.Repeat("x", 400)}, 12)
		r.host.status.ExitNode = &ExitNode{ID: "nEXIT", Name: "exit", Selected: true}
	})
	a := r.call(friend, "GET", "/v1/status", token, "")
	var got statusAnswer
	if err := json.Unmarshal([]byte(a.raw), &got); err != nil {
		t.Fatalf("%v: %s", err, a.raw)
	}
	if !slices.Equal(got.You.Can, []string{opStatus, opUnpair, opIdentify}) || got.You.Class != "guest" || got.You.Left != 24*60*60 ||
		got.Level != "basic" || !slices.Equal(got.Caps, []string{"oneway", "suggest", "can", "device", "guard", "identify", "relays", "advertise", "elevate"}) {
		t.Errorf("the rights: %s", a.raw)
	}
	if !got.Running || got.Node != "nSELF" || got.ExitNode == nil || got.ExitNode.Online || got.Device != (device{"Linux", "proxy", 1_900_000_000}) {
		t.Errorf("the state: %s", a.raw)
	}
	if len(got.Health) != 10 || len(got.Health[0]) != 300 || strings.ContainsRune(got.Health[0], '\x1b') {
		t.Errorf("the warnings: %q", got.Health)
	}
	if strings.Contains(a.raw, token) || strings.Contains(a.raw, hashToken(token)) {
		t.Error("the token is in it")
	}
}

func TestNotices(t *testing.T) {
	r := newRig(t)
	r.host.change(phone, func(c *Caller) { c.Name = "a‮b" + strings.Repeat("x", 100) })
	token := r.pair(phone)
	r.want("identify", r.call(phone, "POST", "/v1/identify", token, "{}"), 200, "")
	n := r.m.View().Notices
	if len(n) != 2 || n[0].Op != protocol.ManagedIdentify || len(n[0].Name) != maxName || strings.Contains(n[0].Name, "‮") {
		t.Fatalf("the notices: %+v", n)
	}
	if err := r.m.Seen(n[1].ID, nil); err != nil {
		t.Fatal(err)
	}
	r.restart()
	if left := r.m.View().Notices; len(left) != 1 || left[0] != n[0] {
		t.Errorf("after a restart: %+v", left)
	}
	if err := r.m.Seen(1<<40, nil); err != nil { // not one that is still to come
		t.Fatal(err)
	}
	r.want("identify again", r.call(phone, "POST", "/v1/identify", token, "{}"), 200, "")
	if left := r.m.View().Notices; len(left) != 1 {
		t.Errorf("a new one: %+v", left)
	}
	if !r.logged("paired") {
		t.Error("the journal has lost it")
	}
	for range 2 * maxEvents {
		r.m.store.add(protocol.ManagedEvent{Op: protocol.ManagedPaired})
	}
	if events, notices := len(r.m.Page("").Events), len(r.m.View().Notices); events != maxEvents || notices != maxNotices {
		t.Errorf("%d events, %d notices", events, notices)
	}
}

func TestLimits(t *testing.T) {
	r := newRig(t)
	set := func(global, perNode, pairs *limiter) {
		r.m.global, r.m.perNode, r.m.pairs = global, perNode, pairs
	}
	many := func() *limiter { return newLimiter(1e6, 1e6) }
	hello := func(from string) reply { return r.call(from, "GET", "/v1/hello", "", "") }

	set(many(), newLimiter(0, 2), many())
	hello(phone)
	hello(phone)
	r.want("one device", hello(phone), 429, "slow_down")
	r.want("another device", hello(friend), 200, "")
	set(newLimiter(0, 1), many(), many())
	hello(phone)
	r.want("all", hello(friend), 429, "slow_down")
	set(many(), many(), newLimiter(0, 1))
	r.showCode()
	r.want("a pairing", r.call(phone, "POST", "/v1/pair", "", pairBody("000000")), 403, "wrong")
	r.want("the next one", r.call(phone, "POST", "/v1/pair", "", pairBody("000000")), 429, "slow_down")
	if got := open(t.TempDir(), false, r.host, r.clock, func() {}, t.Logf); got.global.burst != 80 || got.global.rate != 40 ||
		got.perNode.burst != 24 || got.perNode.rate != 8 || got.pairs.burst != 3 || got.pairs.rate != 1 {
		t.Error("the limits are not Android's")
	}

	l := newLimiter(0, 1)
	for n := range 3 * limiterKeys {
		l.allow(fmt.Sprint(n))
	}
	if len(l.buckets) > limiterKeys {
		t.Errorf("%d keys", len(l.buckets))
	}
}

// No device takes the places of the others.
func TestConnections(t *testing.T) {
	r := newRig(t)
	r.showCode() // so it serves
	var open []net.Conn
	for range maxConnsPerNode {
		c, err := r.ln.dial(phone)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		r.want("one of them", send(c, "GET", "/v1/hello", "", "", nil), 200, "")
		open = append(open, c)
	}
	if a := r.call(phone, "GET", "/v1/hello", "", ""); a.err == nil {
		t.Errorf("one too many: %s", a.raw)
	}
	r.want("another device", r.call(friend, "GET", "/v1/hello", "", ""), 200, "")
	open[0].Close()
	for end := time.Now().Add(10 * time.Second); !r.call(phone, "GET", "/v1/hello", "", "").is(200, ""); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("its place is not free again")
		}
	}
}

func TestSystemClock(t *testing.T) {
	id, up := systemClock{}.Boot()
	again, later := systemClock{}.Boot()
	if id == "" || id != again || up <= 0 || later < up {
		t.Errorf("%q %v, then %q %v", id, up, again, later)
	}
}

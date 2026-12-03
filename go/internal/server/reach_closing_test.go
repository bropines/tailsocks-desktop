package server

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// session is a connection that stays open between the steps of a test.
type session struct {
	net.Conn
	in *bufio.Reader
}

func dialSession(t *testing.T, addr string) *session {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &session{c, bufio.NewReader(c)}
}

// connect asks the HTTP proxy at the other end for a tunnel to target.
func (s *session) connect(target string) bool {
	s.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(s, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	res, err := http.ReadResponse(s.in, &http.Request{Method: http.MethodConnect})
	return err == nil && res.StatusCode == http.StatusOK
}

// get asks for url, and returns the status, or 0 if there is no answer. After
// connect it asks the site itself, otherwise the proxy.
func (s *session) get(url string) int {
	s.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(s, "GET %s HTTP/1.1\r\nHost: x\r\n\r\n", url)
	res, err := http.ReadResponse(s.in, nil)
	if err != nil {
		return 0
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

// greet is the start of SOCKS5, up to its request.
func (s *session) greet() bool {
	s.SetDeadline(time.Now().Add(20 * time.Second))
	io.WriteString(s, helloSOCKS)
	var b [2]byte
	_, err := io.ReadFull(s.in, b[:])
	return err == nil && b[1] == 0
}

// socks asks for a connection to dest, and reports whether there is one.
func (s *session) socks(dest string) bool {
	host, port, _ := net.SplitHostPort(dest)
	n, _ := strconv.Atoi(port)
	s.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(s, "\x05\x01\x00\x03%c%s%s", len(host), host, []byte{byte(n >> 8), byte(n)})
	var b [4]byte
	if _, err := io.ReadFull(s.in, b[:]); err != nil || b[1] != 0 {
		return false
	}
	rest := 6
	if b[3] == 4 {
		rest = 18
	}
	_, err := io.CopyN(io.Discard, s.in, int64(rest))
	return err == nil
}

// ended waits for the other end to close the connection. What comes before
// that does not matter.
func (s *session) ended(limit time.Duration) bool {
	s.SetDeadline(time.Now().Add(limit))
	_, err := io.Copy(io.Discard, s.in)
	return !errors.Is(err, os.ErrDeadlineExceeded)
}

// countingSite answers on this computer, and counts the requests that it gets
// at its own address instead of through a device in the tailnet.
func countingSite(t *testing.T) (addr string, secret *atomic.Int32) {
	secret = new(atomic.Int32)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/secret" {
			secret.Add(1)
		}
		io.WriteString(w, "a service")
	}))
	t.Cleanup(s.Close)
	return s.Listener.Addr().String(), secret
}

// Closing the proxies ends what devices in the tailnet do with them, and
// never lets them get to this computer. Programs here are not disturbed.
func TestClosingEndsPeers(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	web, secret := countingSite(t)
	// An open proxy does not connect to this computer, so its clients get to
	// the site through the node of the peer.
	outside := atPort(t, peer.Self.IPs[0], web)
	secretURL := "http://" + web + "/secret"
	on, off := true, false
	set := func(to *bool) {
		t.Helper()
		c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: one.ID, OpenSocks: to, OpenHTTP: to}, nil)
	}
	set(&on)
	time.Sleep(1500 * time.Millisecond) // tailscaled trusts the old ones for a second

	type client struct {
		name            string
		httpAddr, socks func() *session
	}
	clients := []client{
		{"a program here", func() *session { return dialSession(t, one.HTTPAddr) }, func() *session { return dialSession(t, one.SocksAddr) }},
	}
	// In both address families: the proxies see 127.0.0.1 for both.
	for _, ip := range one.Self.IPs {
		through := func(addr string) func() *session {
			return func() *session {
				t.Helper()
				s := dialSession(t, peer.HTTPAddr)
				if !s.connect(atPort(t, ip, addr)) {
					t.Fatalf("the open proxy is not reachable at %s", ip)
				}
				return s
			}
		}
		clients = append(clients, client{"a device at " + ip, through(one.HTTPAddr), through(one.SocksAddr)})
	}

	type state struct {
		name                              string
		here                              bool
		kept, keptLater, greeted, waiting *session
		tunnels                           map[string]*session
	}
	var states []state
	for i, cl := range clients {
		st := state{name: cl.name, here: i == 0, tunnels: map[string]*session{}}
		st.kept, st.keptLater = cl.httpAddr(), cl.httpAddr()
		for _, s := range []*session{st.kept, st.keptLater} {
			if got := s.get("http://" + outside + "/"); got != 200 {
				t.Fatalf("%s: HTTP: %d", cl.name, got)
			}
		}
		tunnel := cl.httpAddr()
		if !tunnel.connect(outside) {
			t.Fatalf("%s: no tunnel", cl.name)
		}
		st.tunnels["CONNECT"] = tunnel
		socks := cl.socks()
		if !socks.greet() || !socks.socks(outside) {
			t.Fatalf("%s: SOCKS5 does not connect", cl.name)
		}
		st.tunnels["SOCKS5"] = socks
		for name, s := range st.tunnels {
			if got := s.get("/"); got != 200 {
				t.Fatalf("%s: the %s tunnel gives %d", st.name, name, got)
			}
		}
		states = append(states, st)
	}
	// Last, because the proxy waits only ten seconds for the request.
	for i := range states {
		st := &states[i]
		st.greeted, st.waiting = clients[i].socks(), clients[i].socks()
		if !st.greeted.greet() || !st.waiting.greet() {
			t.Fatalf("%s: SOCKS5 does not answer", st.name)
		}
	}

	// At once, perhaps before tailscaled has read the change. While it is open,
	// the proxy refuses this computer to everybody.
	set(&off)
	for _, st := range states {
		if st.here {
			continue
		}
		if got := st.kept.get(secretURL); got == 200 {
			t.Errorf("%s: at once, a kept connection leads to this computer", st.name)
		}
		if st.greeted.socks(web) {
			t.Errorf("%s: at once, a SOCKS5 connection leads to this computer", st.name)
		}
	}
	time.Sleep(3 * time.Second)
	for _, st := range states {
		if st.here {
			// The site is now allowed for programs on this computer.
			if got := st.keptLater.get("http://" + web + "/"); got != 200 {
				t.Errorf("%s: a kept connection gives %d", st.name, got)
			}
			if !st.waiting.socks(web) || st.waiting.get("/") != 200 {
				t.Errorf("%s: a SOCKS5 connection from before does not work", st.name)
			}
			for name, s := range st.tunnels {
				if got := s.get("/"); got != 200 {
					t.Errorf("%s: the %s tunnel gives %d", st.name, name, got)
				}
			}
			continue
		}
		if got := st.keptLater.get(secretURL); got == 200 {
			t.Errorf("%s: later, a kept connection leads to this computer", st.name)
		}
		if st.waiting.socks(web) {
			t.Errorf("%s: later, a SOCKS5 connection leads to this computer", st.name)
		}
		for name, s := range st.tunnels {
			if !s.ended(3 * time.Second) {
				t.Errorf("%s: the %s tunnel is still there", st.name, name)
			}
		}
		for name, s := range map[string]*session{"HTTP": st.keptLater, "SOCKS5": st.waiting} {
			if !s.ended(3 * time.Second) {
				t.Errorf("%s: the %s connection is still there", st.name, name)
			}
		}
	}
	if n := secret.Load(); n != 0 {
		t.Errorf("this computer got %d requests of the device", n)
	}
	if a := c.account(one.ID); a.PID != one.PID {
		t.Errorf("tailscaled was restarted: %d, was %d", a.PID, one.PID)
	}
}

// The HTTP proxy keeps a program's connection to this computer, but never uses
// it for a device in the tailnet.
func TestKeptConnectionIsNotForPeers(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	web, secret := countingSite(t)
	url := "http://" + web + "/secret"
	if got := dialSession(t, one.HTTPAddr).get(url); got != 200 || secret.Load() != 1 {
		t.Fatalf("a program here: %d, %d requests", got, secret.Load())
	}
	on := true
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: one.ID, OpenHTTP: &on}, nil)
	time.Sleep(1500 * time.Millisecond)
	s := dialSession(t, peer.HTTPAddr)
	if !s.connect(atPort(t, one.Self.IPs[0], one.HTTPAddr)) {
		t.Fatal("the open proxy is not reachable")
	}
	if got := s.get(url); got == 200 || got == 0 || secret.Load() != 1 {
		t.Errorf("a device in the tailnet: %d, %d requests, want a refusal and 1", got, secret.Load())
	}
}

// To a proxy, a device in another account's tailnet looks like a local
// program. Once the port is closed, the daemon that forwards the device's
// connection ends it. The test opens the port by hand: the layer never does.
func TestFlowsOfAnotherAccountEnd(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one := loggedIn(c, "one", controlURL)
	other, device := loggedIn(c, "other", otherURL), loggedIn(c, "device", otherURL)
	web, secret := countingSite(t)
	echo := udpEcho(t)
	ip := other.Self.IPs[0]
	to := func(addr string) *session { return dialSession(t, device.HTTPAddr) }
	open := func(addr string) *session {
		s := to(addr)
		if !s.connect(atPort(t, ip, addr)) {
			return nil
		}
		return s
	}

	file := filepath.Join(l.s.cfg.Dir(other.ID), "tailnet-reach")
	policy, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	write := func(b []byte) {
		t.Helper()
		if err := account.WriteFile(file, b); err != nil {
			t.Fatal(err)
		}
	}
	var direct, socks, kept *session
	// The control: this service stays open all the time.
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if direct = open(web); direct != nil && direct.get("/") == 200 {
			break
		}
		direct = nil
	}
	if direct == nil {
		t.Fatal("the device does not reach this computer")
	}
	if s := open(one.SocksAddr); s != nil && s.greet() {
		t.Fatal("the proxy of another account is open")
	}

	write([]byte("mode default\n"))
	time.Sleep(1500 * time.Millisecond)
	if socks, kept = open(one.SocksAddr), open(one.HTTPAddr); socks == nil || kept == nil {
		t.Fatal("the opened port is not reachable, so the rest would prove nothing")
	}
	if !socks.greet() || !socks.socks(web) || socks.get("/secret") != 200 || kept.get("http://"+web+"/secret") != 200 {
		t.Fatal("the proxy does not take the device for a local program: the rest would prove nothing")
	}
	before := secret.Load()

	write(policy)
	time.Sleep(3 * time.Second) // read within a second, ended within another
	if got := kept.get("http://" + web + "/secret"); got != 0 {
		t.Errorf("the kept connection to the HTTP proxy of another account gives %d", got)
	}
	if !socks.ended(time.Second) {
		t.Error("the SOCKS5 connection through another account is still there")
	}
	if n := secret.Load(); n != before {
		t.Errorf("this computer got %d more requests", n-before)
	}
	if s := open(one.SocksAddr); s != nil && s.greet() {
		t.Error("a new connection reaches the proxy of another account")
	}
	if got := direct.get("/"); got != 200 {
		t.Errorf("the connection to another program gives %d: it must stay", got)
	}

	// The same for UDP. Without its file, the relay looks like any other port.
	_, relay := associate(t, one)
	name := l.s.cfg.Root + "/udp-relays/" + one.ID + "." + strconv.Itoa(int(relay.Port()))
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	_, out := associate(t, device)
	u, at := udpSocket(t, out), netip.AddrPortFrom(netip.MustParseAddr(ip), relay.Port())
	if !echoesTo(u, at, datagram(echo, []byte("before")), 5*time.Second) {
		t.Fatal("the old flow does not work, so the rest would prove nothing")
	}
	if err := os.WriteFile(name, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	if echoesTo(u, at, datagram(echo, []byte("after")), 3*time.Second) {
		t.Error("the old UDP flow through another account still works")
	}
}

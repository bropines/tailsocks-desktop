package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/tailscale/tailcat"
	"golang.org/x/net/proxy"
	"tailscale.com/envknob"
	"tailscale.com/net/netcheck"
	"tailscale.com/syncs"
	"tailscale.com/tailcfg"
	"tailscale.com/tstest/integration"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// All of these tests stay on this computer: the relay, STUN and the list of
// relays are here. The test program links parts of tailscaled that
// tailsocks-cat does not have. As in tailcat's own tests, they must not ask
// the router or the internet.
func TestMain(m *testing.M) {
	envknob.Setenv("IN_TS_TEST", "true")
	envknob.Setenv("TS_DISABLE_PORTMAPPER", "1")
	netcheck.HookStartCaptivePortalDetection.SetForTest(func(context.Context, *netcheck.Client, *tailcfg.DERPMap, tailcfg.DERPRegionID, func(bool)) (<-chan struct{}, func()) {
		return syncs.ClosedChan(), func() {}
	})
	cat.LockWait = 0
	os.Exit(m.Run())
}

const limit = 30 * time.Second

func localRelay(t *testing.T) *tailcfg.DERPRegion {
	integ.Need(t)
	t.Helper()
	return integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1").Regions[1]
}

// site is a local list of relays.
func site(t *testing.T, region *tailcfg.DERPRegion) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(&tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{region.RegionID: region, 7: nil}})
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// echo answers each connection with its name and what it gets.
func echo(t *testing.T, name string) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.WriteString(c, name+" ")
				io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// freePort is free for a moment.
func freePort(t *testing.T) int {
	integ.Need(t)
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func privateText(t *testing.T) string {
	t.Helper()
	text, err := key.NewNode().MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// begin starts a tunnel in this process.
func begin(t *testing.T, c cat.Config) *hub {
	t.Helper()
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	h := newHub(cat.Status{State: cat.StateStarting})
	end, err := start(c, h, func(err error) { t.Errorf("the tunnel gave up: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return h
}

// until waits for changes of the state, and for nothing else.
func until(t *testing.T, h *hub, what string, ok func(st cat.Status) bool) cat.Status {
	t.Helper()
	late := time.After(limit)
	for {
		st, changed := h.get()
		if ok(st) {
			return st
		}
		select {
		case <-changed:
		case <-late:
			t.Fatalf("%s: never came, it is %+v", what, st)
		}
	}
}

// ask says hello, closes its side, and returns all of the answer. It only
// ends if both sides pass that on.
func ask(conn net.Conn) (string, error) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(limit))
	if _, err := io.WriteString(conn, "hello"); err != nil {
		return "", err
	}
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return "", errors.New("this is no TCP connection")
	}
	if err := tcp.CloseWrite(); err != nil {
		return "", err
	}
	b, err := io.ReadAll(conn)
	return string(b), err
}

func askPort(t *testing.T, port int) string {
	t.Helper()
	conn, err := net.Dial("tcp", local(port))
	if err != nil {
		t.Fatal(err)
	}
	text, err := ask(conn)
	if err != nil {
		t.Errorf("port %d: %v", port, err)
	}
	return text
}

// library is a server with the library alone, for the tests of the client.
func library(t *testing.T, region *tailcfg.DERPRegion, to map[uint16]int) string {
	t.Helper()
	s := &tailcat.Server{Region: region, Logf: logger.Discard, OnTCP: func(port uint16) func(net.Conn) {
		target, ok := to[port]
		if !ok {
			return nil
		}
		return func(c net.Conn) {
			out, err := net.Dial("tcp", local(target))
			if err != nil {
				c.Close()
				return
			}
			tailcat.ProxyConns(c, out)
		}
	}}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return string(s.TailcatAddr())
}

func TestClient(t *testing.T) {
	address := library(t, localRelay(t), map[uint16]int{80: echo(t, "eighty"), 81: echo(t, "eighty-one")})
	same, other, socks := freePort(t), freePort(t), freePort(t)
	h := begin(t, cat.Config{
		Kind: cat.Client, Key: privateText(t), Address: address,
		Forwards: []cat.Forward{{Listen: same, Port: 80}, {Listen: other, Port: 81}},
		Socks:    socks, SocksUser: "user", SocksPassword: "password",
	})
	until(t, h, "connected", func(st cat.Status) bool { return st.State == cat.StateConnected && st.Error == "" })
	if got := askPort(t, same); got != "eighty hello" {
		t.Errorf("the first forward: %q", got)
	}
	if got := askPort(t, other); got != "eighty-one hello" {
		t.Errorf("the second forward: %q", got)
	}
	st := until(t, h, "both are counted and closed", func(st cat.Status) bool { return st.Served == 2 && st.Active == 0 })
	if st.State != cat.StateConnected {
		t.Errorf("the state: %+v", st)
	}
	until(t, h, "a path", func(st cat.Status) bool { return st.Path == cat.PathDirect || st.Path == cat.PathRelay })

	dial := func(auth *proxy.Auth, addr string) (string, error) {
		d, err := proxy.SOCKS5("tcp", local(socks), auth, proxy.Direct)
		if err != nil {
			return "", err
		}
		conn, err := d.Dial("tcp", addr)
		if err != nil {
			return "", err
		}
		// The connection of this package hides CloseWrite, so read what
		// comes before any question.
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(limit))
		b := make([]byte, len("eighty "))
		_, err = io.ReadFull(conn, b)
		return string(b), err
	}
	right := &proxy.Auth{User: "user", Password: "password"}
	// An address that is cut off must fail without asking DNS.
	for _, host := range []string{serverName, address[:100]} {
		got, err := dial(right, net.JoinHostPort(host, "80"))
		if (host == serverName) != (err == nil && got == "eighty ") {
			t.Errorf("SOCKS5 to %.20s: %q, %v", host, got, err)
		}
	}
	for _, auth := range []*proxy.Auth{nil, {User: "user", Password: "x"}, {User: "x", Password: "password"}} {
		if got, err := dial(auth, serverName+":80"); err == nil {
			t.Errorf("SOCKS5 with %+v: %q", auth, got)
		}
	}
	// The error of the second one is this one, not that of a lookup.
	if st, _ := h.get(); strings.Contains(st.Error, "looked up") || strings.Contains(st.Error, address[:20]) {
		t.Errorf("the state: %+v", st)
	}
}

// UDP is not supported, and the client never learns a port.
func TestSocksWithoutUDP(t *testing.T) {
	socks := freePort(t)
	begin(t, cat.Config{
		Kind: cat.Client, Key: privateText(t), Address: library(t, localRelay(t), nil),
		Socks: socks, SocksUser: "u", SocksPassword: "p",
	})
	conn, err := net.Dial("tcp", local(socks))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(limit))
	reply := func(send string, size int) []byte {
		t.Helper()
		b := make([]byte, size)
		if _, err := io.WriteString(conn, send); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(conn, b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	if b := reply("\x05\x01\x02", 2); b[1] != 2 {
		t.Fatalf("the proxy does not ask for a password: %v", b)
	}
	if b := reply("\x01\x01u\x01p", 2); b[1] != 0 {
		t.Fatalf("the password: %v", b)
	}
	if b := reply("\x05\x03\x00\x01\x00\x00\x00\x00\x00\x00", 2); b[1] == 0 {
		t.Errorf("UDP was allowed: %v", b)
	}
	if rest, err := io.ReadAll(conn); err != nil || bytes.ContainsFunc(rest, func(r rune) bool { return r > 4 }) {
		t.Errorf("the answer may have a port: %v, %v", rest, err)
	}
}

// All ports or none, and nothing stays open after an error.
func TestClientPorts(t *testing.T) {
	address := library(t, localRelay(t), nil)
	busy := echo(t, "busy")
	first := freePort(t)
	c := cat.Config{
		Kind: cat.Client, Key: privateText(t), Address: address,
		Forwards: []cat.Forward{{Listen: first, Port: 1}, {Listen: busy, Port: 2}},
	}
	end, err := start(c, newHub(cat.Status{}), func(error) {})
	if err == nil {
		end()
		t.Fatal("it started without one of its ports")
	}
	if !strings.Contains(err.Error(), strconv.Itoa(busy)) {
		t.Errorf("the error does not name the port: %v", err)
	}
	ln, err := net.Listen("tcp", local(first))
	if err != nil {
		t.Fatalf("the first port is still open: %v", err)
	}
	ln.Close()
}

// The same cases as in Android: a server that does not answer is no error of
// the process, and the reason has nothing of the address.
func TestNoAnswer(t *testing.T) {
	ping, retry := pingLimit, retryEvery
	pingLimit, retryEvery = 20*time.Millisecond, time.Millisecond
	t.Cleanup(func() { pingLimit, retryEvery = ping, retry })
	region := localRelay(t)
	k, err := create(t.Context(), cat.LookupRequest{Map: site(t, region)})
	if err != nil {
		t.Fatal(err)
	}
	h := begin(t, cat.Config{
		Kind: cat.Client, Key: privateText(t), Address: k.Address, Relay: k.Relay,
		Forwards: []cat.Forward{{Listen: freePort(t), Port: 1}},
	})
	st := until(t, h, "no answer", func(st cat.Status) bool { return st.State == cat.StateNoAnswer })
	if st.Error != "" || st.Path != "" {
		t.Errorf("the state: %+v", st)
	}
}

func TestWhy(t *testing.T) {
	const name = "a-site-that-somebody-visits.example"
	dns := &net.DNSError{Err: "no such host", Name: name, Server: "192.0.2.1:53"}
	target := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 7), Port: 443}
	for _, err := range []error{
		dns,
		fmt.Errorf("dial: %w", dns),
		&net.OpError{Op: "dial", Net: "tcp", Addr: target, Err: errors.New("connection refused")},
	} {
		got := why(err)
		if got == "" || strings.Contains(got, name) || strings.Contains(got, "192.0.2") {
			t.Errorf("%v becomes %q", err, got)
		}
	}
}

// Create and Lookup ask exactly the given site. Read asks nobody, and neither
// does a tunnel, which has the details of its relay already.
func TestAddress(t *testing.T) {
	region := localRelay(t)
	url := site(t, region)
	k, err := create(t.Context(), cat.LookupRequest{Map: url})
	if err != nil {
		t.Fatal(err)
	}
	if k.Relay == nil || k.Relay.RegionID != region.RegionID || !strings.HasPrefix(k.PSK, "psk:") || !strings.HasPrefix(k.Private, "privkey:") {
		t.Error("the new identity is not complete")
	}
	info, err := readAddress(k.Address)
	if err != nil || info.Region != 1 || info.Relay != nil {
		t.Fatalf("a short address: %+v, %v", info, err)
	}
	if _, err := fullAddress(k.Address, nil); err == nil {
		t.Error("the library would have to look for the relay")
	}
	found, err := lookup(t.Context(), cat.LookupRequest{Region: info.Region, Map: url})
	if err != nil || len(found.Nodes) != 1 || !cat.Insecure(found) {
		t.Fatalf("the relay: %+v, %v", found, err)
	}
	full, err := fullAddress(k.Address, found)
	if err != nil {
		t.Fatal(err)
	}
	info, err = readAddress(string(full))
	if err != nil || info.Region != 0 || info.Relay == nil || info.Relay.Nodes[0].DERPPort != region.Nodes[0].DERPPort || !cat.Insecure(info.Relay) {
		t.Errorf("a full address: %+v, %v", info, err)
	}
	for _, missing := range []int64{0, 2, 7} {
		if r, err := lookup(t.Context(), cat.LookupRequest{Region: missing, Map: url}); err == nil {
			t.Errorf("relay %d: %+v", missing, r)
		}
	}
	for _, wrong := range []string{
		"", "tc", "tcx", "x" + k.Address, k.Address + "!", k.Address[:40], strings.Repeat("t", cat.MaxAddress+1),
		"tc" + strings.Repeat("_", cat.MaxAddress-2),
	} {
		info, err := readAddress(wrong)
		if err == nil {
			t.Errorf("%.20q: %+v", wrong, info)
		} else if len(wrong) > 10 && strings.Contains(err.Error(), wrong[:10]) {
			t.Errorf("the error has a part of the address: %v", err)
		}
	}
	if _, err := lookup(t.Context(), cat.LookupRequest{Region: 1, Map: noMap}); err == nil {
		t.Error("the library can ask somebody without a site")
	}
}

// A redirect must not lead to a site that no question has named.
func TestOnlyTheNamedSite(t *testing.T) {
	var asked bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		io.WriteString(w, "{}")
	}))
	defer other.Close()
	named := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer named.Close()
	_, err := lookup(t.Context(), cat.LookupRequest{Region: 1, Map: named.URL})
	if asked || err == nil || !strings.Contains(err.Error(), "another site") {
		t.Errorf("asked %v, %v", asked, err)
	}
}

// Without a whole Config there is no listener and no connection, and only one
// process can have the tunnel.
func TestTunnelNeedsItsConfig(t *testing.T) {
	dir := t.TempDir()
	socket, err := ipc.Path(dir, "cat-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := tunnel(dir, socket, strings.NewReader("")); err == nil {
		t.Error("it ran without a Config")
	}
	secret := privateText(t)
	half := fmt.Sprintf(`{"kind": "client", "key": %q, "address": "tc`, secret)
	for _, text := range []string{half, half + `"}`, `{"kind": "server", "key": "` + secret + `"}`} {
		err := tunnel(dir, socket, strings.NewReader(text))
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("a wrong Config: %v", err)
		}
	}
	if c, err := ipc.Dial(t.Context(), socket); err == nil {
		c.Close()
		t.Error("it listened without a Config")
	}
	l, err := lock.Take(filepath.Join(dir, cat.LockName))
	if err != nil {
		t.Fatalf("the lock outlives the tunnel: %v", err)
	}
	defer l.Close()
	if err := tunnel(dir, socket, strings.NewReader("{}")); err == nil || !strings.Contains(err.Error(), "another process") {
		t.Errorf("with the lock of another process: %v", err)
	}
}

// Everybody who connects gets the state now and then each change.
func TestHub(t *testing.T) {
	dir := t.TempDir()
	socket, err := ipc.Path(dir, "cat-test")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ipc.Listen(socket)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(cat.Status{PID: 42, State: cat.StateStarting})
	done := make(chan error, 1)
	go func() { done <- h.serve(ln) }()
	conn, err := ipc.Dial(t.Context(), socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(limit))
	in := json.NewDecoder(conn)
	var st cat.Status
	if err := in.Decode(&st); err != nil || st != (cat.Status{PID: 42, State: cat.StateStarting}) {
		t.Fatalf("%+v, %v", st, err)
	}
	h.set(func(st *cat.Status) { st.State = cat.StateConnected })
	if err := in.Decode(&st); err != nil || st.State != cat.StateConnected {
		t.Errorf("%+v, %v", st, err)
	}
	ln.Close()
	if err := <-done; err == nil {
		t.Error("the end of the listener is no error")
	}
}

func TestRunHasNoOtherCommands(t *testing.T) {
	for _, args := range [][]string{
		nil, {"serve"}, {cat.Run}, {cat.Run, "--dir=x"}, {cat.Run, "x", "--socket=y"}, {cat.Read, "x"}, {"tc" + strings.Repeat("a", 40)},
	} {
		var out bytes.Buffer
		if err := run(args, strings.NewReader("{}"), &out); err == nil || out.Len() > 0 {
			t.Errorf("%q: %q, %v", args, &out, err)
		}
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(b)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// The library writes addresses and keys to its log. CONTROL: it really does,
// if it gets one. In a tunnel nothing of that comes out.
func TestNothingIsLogged(t *testing.T) {
	all := new(lockedBuffer)
	log.SetOutput(all)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	region := localRelay(t)
	address := library(t, region, nil)
	text := privateText(t)
	h := begin(t, cat.Config{Kind: cat.Client, Key: text, Address: address, Forwards: []cat.Forward{{Listen: freePort(t), Port: 1}}})
	until(t, h, "connected", func(st cat.Status) bool { return st.State == cat.StateConnected })
	if got := all.String(); strings.Contains(got, "nodekey:") || strings.Contains(got, text) || strings.Contains(got, address[:30]) {
		t.Errorf("there is a secret in the log:\n%s", got)
	}

	logged := make(chan string, 10000)
	control := &tailcat.Client{Server: tailcat.Addr(address), DERPMapURL: noMap, Logf: func(format string, a ...any) {
		select {
		case logged <- fmt.Sprintf(format, a...):
		default:
		}
	}}
	if _, err := control.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	control.Close()
	found := false
	for len(logged) > 0 {
		line := <-logged
		found = found || strings.Contains(line, "nodekey:")
		if got := cat.Clean(line); strings.Contains(got, "nodekey:") {
			t.Errorf("Clean leaves %q", got)
		}
	}
	if !found {
		t.Error("CONTROL: the library has not logged a key, so this test shows nothing")
	}
}

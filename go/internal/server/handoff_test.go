package server

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"golang.org/x/net/proxy"
)

// tailscaled hands the connections of remote management over to the layer
// (patches/desktop/99f), and a program that listens on the same port of this
// computer, which could be another user's, never gets a byte of them.
func TestHandOff(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	const local = "127.0.0.1:28115"
	if remote.Port != netip.MustParseAddrPort(local).Port() {
		t.Fatal("it is another port")
	}

	// The program. It answers, and counts what it gets.
	ln, err := net.Listen("tcp4", local)
	if err != nil {
		t.Skipf("NOT CHECKED, another program has the port: %v", err)
	}
	defer ln.Close()
	var got atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				b := make([]byte, 4096)
				n, _ := conn.Read(b)
				got.Add(int64(n))
				io.WriteString(conn, "the program")
			}()
		}
	}()
	asks := func() bool {
		t.Helper()
		for _, ip := range one.Self.IPs {
			if !answersPeer(t, peer, atPort(t, ip, local), helloHTTP) {
				return false
			}
		}
		return true
	}
	program := func(what string) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			got.Store(0)
			if asks() && got.Load() > 0 {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("%s: the control: the program gets nothing", what)
			}
		}
	}
	refused := func(what string) {
		t.Helper()
		got.Store(0)
		for _, ip := range one.Self.IPs {
			if answersPeer(t, peer, atPort(t, ip, local), helloHTTP) {
				t.Errorf("%s: something answers at %s", what, ip)
			}
		}
		if n := got.Load(); n != 0 {
			t.Errorf("%s: the program has got %d bytes", what, n)
		}
	}
	program("before")

	file := filepath.Join(l.s.cfg.Dir(one.ID), "tailnet-reach")
	policy, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := account.WriteFile(file, append(policy, "close tcp 28115\n"...)); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); asks(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the port is not closed")
		}
	}
	refused("closed, before anybody listens")

	socks, err := proxy.SOCKS5("tcp", peer.SocksAddr, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	dial := socks.(proxy.ContextDialer).DialContext

	// listen answers with the address of the peer.
	lc := localClient(t, l, one.ID)
	listen := func() *managed.Listener {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			handed, err := managed.Listen(t.Context(), lc)
			if err == nil {
				t.Cleanup(func() { handed.Close() })
				s := &http.Server{ReadHeaderTimeout: 2 * time.Second, IdleTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					io.WriteString(w, "from "+r.RemoteAddr)
				})}
				go s.Serve(handed)
				return handed
			}
			// The last one may not be over yet.
			if !errors.Is(err, managed.ErrTaken) || time.Now().After(end) {
				t.Fatal(err)
			}
		}
	}
	handed := func(what string) {
		t.Helper()
		got.Store(0)
		for n, ip := range one.Self.IPs {
			web := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}}
			res, err := web.Get("http://" + atPort(t, ip, local))
			if err != nil {
				t.Fatalf("%s: %s: %v", what, ip, err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			from, addrErr := netip.ParseAddrPort(strings.TrimPrefix(string(body), "from "))
			if err != nil || addrErr != nil || from.Addr().String() != peer.Self.IPs[n] {
				t.Errorf("%s: %s answers %q, %v; want %s", what, ip, body, err, peer.Self.IPs[n])
			}
		}
		if n := got.Load(); n != 0 {
			t.Errorf("%s: the program has got %d bytes", what, n)
		}
	}
	first := listen()
	handed("listening")
	if _, err := managed.Listen(t.Context(), lc); !errors.Is(err, managed.ErrTaken) {
		t.Errorf("a second one: %v", err)
	}
	if other, err := managed.Listen(t.Context(), localClient(t, l, peer.ID)); err != nil {
		t.Errorf("another account: %v", err)
	} else {
		handed("another account listens too")
		other.Close()
	}

	// Open connections end with the listener, and no new one gets anywhere.
	conn, err := dial(t.Context(), "tcp", atPort(t, one.Self.IPs[0], local))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	if n, err := conn.Read(make([]byte, 4096)); n == 0 || err != nil {
		t.Fatalf("the control: an open connection: %d, %v", n, err)
	}
	first.Close()
	if n, err := conn.Read(make([]byte, 1)); n != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("an open connection goes on: %d, %v", n, err)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		next, err := managed.Listen(t.Context(), lc) // so the first one is over
		if err == nil {
			next.Close()
			break
		}
		if time.Now().After(end) {
			t.Fatal(err)
		}
	}
	refused("after the listener")
	again := listen() // CONTROL: it can begin again
	handed("listening again")

	// The deadlines of the server work: a peer that is silent is cut off.
	silent, err := dial(t.Context(), "tcp", atPort(t, one.Self.IPs[0], local))
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	silent.SetDeadline(time.Now().Add(20 * time.Second))
	if n, err := silent.Read(make([]byte, 1)); n != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a silent peer is not cut off: %d, %v", n, err)
	}
	again.Close()
	refused("after the second listener")

	if err := account.WriteFile(file, policy); err != nil {
		t.Fatal(err)
	}
	program("afterwards")
}

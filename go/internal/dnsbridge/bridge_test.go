package dnsbridge

import (
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A fake resolver that knows one tailnet name.
func tailnetResolver(q []byte) []byte { return reply(q, 1) }

// The query path, over both UDP and TCP: the answer is the resolver's, the
// resolver is asked at its own address through the proxy, and the only thing
// that was ever dialed is the proxy.
func TestQueryPath(t *testing.T) {
	for _, via := range []string{"udp", "tcp"} {
		t.Run(via, func(t *testing.T) {
			socks := newFakeSocks(t, tailnetResolver)
			var rec recorder
			b := start(t, Config{Route: routeTo(socks, "a"), Dial: rec.dial})
			q := query(0x1234, "host.tailnet.ts.net", 0)
			var got []byte
			if via == "udp" {
				got = askUDP(t, b.Addr(), q)
			} else {
				got = askTCP(t, b.TCPAddr(), q)[0]
			}
			if rcode(got) != 0 || answers(got) != 1 || got[0] != 0x12 || got[1] != 0x34 {
				t.Fatalf("answer %x", got)
			}
			targets, _, stray := socks.seen()
			if !slices.Equal(targets, []string{wantResolver}) || len(stray) != 0 {
				t.Errorf("the proxy was asked for %v", targets)
			}
			if dials := rec.all(); !slices.Equal(dials, []string{"tcp " + socks.addr()}) {
				t.Errorf("dialed %v, not only the proxy", dials)
			}
			if st := b.Stats(); st.Queries != 1 || st.Failures != 0 {
				t.Errorf("%+v", st)
			}
		})
	}
}

// Several queries on one TCP connection are answered in turn.
func TestTCPKeepsTheConnection(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	b := start(t, Config{Route: routeTo(socks, "a")})
	got := askTCP(t, b.TCPAddr(), query(1, "a.ts.net", 0), query(2, "b.ts.net", 0), query(3, "c.ts.net", 0))
	for n, a := range got {
		if a[1] != byte(n+1) || answers(a) != 1 {
			t.Errorf("answer %d: %x", n, a)
		}
	}
}

// Whatever is wrong with the account, the answer is SERVFAIL and nobody else
// is asked. The recorder sees every connection that the bridge makes.
func TestFailsClosed(t *testing.T) {
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := dead.Addr().String()
	dead.Close() // nobody listens there now
	silent := newFakeSocks(t, func([]byte) []byte { return nil })
	refusing := newFakeSocks(t, tailnetResolver)
	refusing.user, refusing.pass = "tailsocks", "right" // but the bridge has no password
	wrongLogin := newFakeSocks(t, tailnetResolver)
	wrongLogin.user, wrongLogin.pass = "tailsocks", "right"

	for _, c := range []struct {
		what  string
		route func() (Route, error)
		proxy string // the one address that may be dialed
	}{
		{"account stopped", func() (Route, error) { return Route{}, net.ErrClosed }, ""},
		{"proxy not there", func() (Route, error) { return Route{Proxy: deadAddr, Key: "a"}, nil }, deadAddr},
		{"resolver closes", routeTo(silent, "a"), silent.addr()},
		{"password refused", func() (Route, error) {
			return Route{Proxy: wrongLogin.addr(), Login: Login{User: "tailsocks", Password: "wrong"}, Key: "a"}, nil
		}, wrongLogin.addr()},
		{"no password sent", routeTo(refusing, "a"), refusing.addr()},
	} {
		t.Run(c.what, func(t *testing.T) {
			var rec recorder
			b := start(t, Config{Route: c.route, Dial: rec.dial, Timeout: 2 * time.Second})
			for _, got := range [][]byte{
				askUDP(t, b.Addr(), query(7, "host.tailnet.ts.net", 0)),
				askTCP(t, b.TCPAddr(), query(8, "host.tailnet.ts.net", 0))[0],
			} {
				if rcode(got) != rcodeServFail || answers(got) != 0 || got[0] != 0 {
					t.Errorf("answer %x", got)
				}
			}
			for _, d := range rec.all() {
				if d != "tcp "+c.proxy {
					t.Errorf("dialed %q, which is not the proxy", d)
				}
			}
			if st := b.Stats(); st.Failures != 2 || st.LastProblem == "" {
				t.Errorf("%+v", st)
			}
		})
	}
}

// With a password the proxy is logged in to.
func TestProxyPassword(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	socks.user, socks.pass = "tailsocks", "right"
	b := start(t, Config{Route: func() (Route, error) {
		return Route{Proxy: socks.addr(), Login: Login{User: "tailsocks", Password: "right"}, Key: "a"}, nil
	}})
	if got := askUDP(t, b.Addr(), query(1, "a.ts.net", 0)); rcode(got) != 0 || answers(got) != 1 {
		t.Errorf("%x", got)
	}
}

// Junk is not answered: nobody could be told what is wrong.
func TestNotAQuery(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	b := start(t, Config{Route: routeTo(socks, "a")})
	c, err := net.Dial("udp", b.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("hello"))
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, err := c.Read(make([]byte, 100)); err == nil {
		t.Errorf("got %d bytes", n)
	}
	if _, conns, _ := socks.seen(); conns != 0 || b.Stats().Queries != 0 {
		t.Error("junk was sent on")
	}
}

// An answer over 512 bytes, or over what the client says it takes, is cut and
// marked, so that the client asks again over TCP, which gets all of it.
func TestTruncation(t *testing.T) {
	socks := newFakeSocks(t, func(q []byte) []byte { return reply(q, 60) }) // about 1000 bytes
	b := start(t, Config{Route: routeTo(socks, "a")})
	for _, c := range []struct {
		what string
		edns int
		cut  bool
	}{
		{"no EDNS", 0, true},
		{"EDNS 512", 512, true},
		{"EDNS 700", 700, true},
		{"EDNS 1232", 1232, false},
		{"EDNS 4096", 4096, false},
		{"EDNS 100 is taken as 512", 100, true},
	} {
		got := askUDP(t, b.Addr(), query(9, "big.ts.net", c.edns))
		if truncated(got) != c.cut || c.cut && (answers(got) != 0 || len(got) > classicUDP) || !c.cut && answers(got) != 60 {
			t.Errorf("%s: truncated %v, %d answers, %d bytes", c.what, truncated(got), answers(got), len(got))
		}
		if rcode(got) != 0 || got[1] != 9 {
			t.Errorf("%s: %x", c.what, got[:12])
		}
	}
	if got := askTCP(t, b.TCPAddr(), query(9, "big.ts.net", 0))[0]; truncated(got) || answers(got) != 60 {
		t.Errorf("TCP: truncated %v, %d answers", truncated(got), answers(got))
	}
}

// The port is busy for UDP or for TCP: it says so with the address, and
// nothing stays open.
func TestBusyPort(t *testing.T) {
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	_, port, _ := net.SplitHostPort(udp.LocalAddr().String())
	listen := "127.0.0.1:" + port
	if _, err := Start(Config{Listen: listen, Route: func() (Route, error) { return Route{}, nil }}); err == nil ||
		!strings.Contains(err.Error(), listen) || !strings.Contains(err.Error(), "UDP") {
		t.Errorf("UDP busy: %v", err)
	}

	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	_, port, _ = net.SplitHostPort(tcp.Addr().String())
	listen = "127.0.0.1:" + port
	if _, err := Start(Config{Listen: listen, Route: func() (Route, error) { return Route{}, nil }}); err == nil ||
		!strings.Contains(err.Error(), listen) || !strings.Contains(err.Error(), "TCP") {
		t.Errorf("TCP busy: %v", err)
	}
	// The UDP socket that was opened first is closed again.
	again, err := net.ListenPacket("udp", listen)
	if err != nil {
		t.Errorf("UDP stayed open after the failure: %v", err)
	} else {
		again.Close()
	}
}

// Connections are reused for a short time, and only for the same process of
// the account. A stopped account keeps none.
func TestPool(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	var key atomic.Value
	key.Store("1")
	var stopped atomic.Bool
	b := start(t, Config{Idle: 300 * time.Millisecond, Route: func() (Route, error) {
		if stopped.Load() {
			return Route{}, net.ErrClosed
		}
		return Route{Proxy: socks.addr(), Key: key.Load().(string)}, nil
	}})
	conns := func() int { _, n, _ := socks.seen(); return n }
	for range 3 {
		askUDP(t, b.Addr(), query(1, "a.ts.net", 0))
	}
	if conns() != 1 {
		t.Errorf("%d connections for 3 queries in a row", conns())
	}
	key.Store("2") // the account's tailscaled was restarted
	askUDP(t, b.Addr(), query(1, "a.ts.net", 0))
	if conns() != 2 {
		t.Errorf("%d connections after a restart", conns())
	}
	time.Sleep(450 * time.Millisecond) // idle for too long
	askUDP(t, b.Addr(), query(1, "a.ts.net", 0))
	if conns() != 3 {
		t.Errorf("%d connections after the idle time", conns())
	}
	stopped.Store(true)
	if got := askUDP(t, b.Addr(), query(1, "a.ts.net", 0)); rcode(got) != rcodeServFail {
		t.Errorf("%x", got)
	}
	b.mu.Lock()
	left := len(b.pool)
	b.mu.Unlock()
	if left != 0 {
		t.Errorf("%d connections are kept for a stopped account", left)
	}
}

// A connection that the other side has closed while it was idle costs no
// query: the bridge makes a new one.
func TestStaleConnection(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	b := start(t, Config{Route: routeTo(socks, "a")})
	askUDP(t, b.Addr(), query(1, "a.ts.net", 0))
	// Close what the bridge keeps, from the proxy's side.
	b.mu.Lock()
	for _, p := range b.pool {
		p.conn.Close()
	}
	b.mu.Unlock()
	if got := askUDP(t, b.Addr(), query(2, "a.ts.net", 0)); rcode(got) != 0 || answers(got) != 1 {
		t.Errorf("%x", got)
	}
}

// Close ends the listeners and what is open to the proxy.
func TestClose(t *testing.T) {
	socks := newFakeSocks(t, tailnetResolver)
	b, err := Start(Config{Listen: "127.0.0.1:0", Route: routeTo(socks, "a")})
	if err != nil {
		t.Fatal(err)
	}
	addr := b.TCPAddr()
	askUDP(t, b.Addr(), query(1, "a.ts.net", 0))
	b.Close()
	b.Close() // twice is fine
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		t.Error("it still listens")
	}
}

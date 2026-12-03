package server

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// associate opens a UDP relay of an account's SOCKS5 proxy. The relay ends
// with the connection that it returns.
func associate(t *testing.T, a protocol.Account) (control net.Conn, relay netip.AddrPort) {
	t.Helper()
	c, err := net.DialTimeout("tcp", a.SocksAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second))
	var b [10]byte
	c.Write([]byte{5, 1, 0})
	if _, err := io.ReadFull(c, b[:2]); err != nil || b[1] != 0 {
		t.Fatalf("SOCKS5 greeting: %v, %v", b, err)
	}
	c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := io.ReadFull(c, b[:]); err != nil || b[1] != 0 || b[3] != 1 {
		t.Fatalf("UDP ASSOCIATE: %v, %v", b, err)
	}
	c.SetDeadline(time.Time{})
	return c, netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), uint16(b[8])<<8|uint16(b[9]))
}

// datagram is data for a target, as a relay expects it.
func datagram(target netip.AddrPort, data []byte) []byte {
	b := []byte{0, 0, 0, 1}
	if target.Addr().Is6() {
		b[3] = 4
	}
	b = append(b, target.Addr().AsSlice()...)
	return append(append(b, byte(target.Port()>>8), byte(target.Port())), data...)
}

// udpSocket sends only to a relay, always from the same port.
func udpSocket(t *testing.T, relay netip.AddrPort) *net.UDPConn {
	t.Helper()
	c, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(relay))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// echoes is echoesTo from a new socket. A relay takes only one, so the next
// one needs another relay.
func echoes(t *testing.T, relay, target netip.AddrPort, data []byte, limit time.Duration) bool {
	t.Helper()
	return echoesTo(udpSocket(t, relay), target, data, limit)
}

// echoesTo sends data to target through the relay of c until an answer ends
// with it. An answer to something older may still come, so the data should be new.
func echoesTo(c *net.UDPConn, target netip.AddrPort, data []byte, limit time.Duration) bool {
	b := make([]byte, 4096)
	for end := time.Now().Add(limit); time.Now().Before(end); {
		c.Write(datagram(target, data))
		c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		if n, err := c.Read(b); err == nil && bytes.HasSuffix(b[:n], data) {
			return true
		}
	}
	return false
}

// udpEcho is another program's UDP service on this computer.
func udpEcho(t *testing.T) netip.AddrPort {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		b := make([]byte, 4096)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			pc.WriteTo(b[:n], from)
		}
	}()
	return netip.MustParseAddrPort(pc.LocalAddr().String())
}

// SOCKS5 opens a UDP port for each client that asks. By default no device in
// the tailnet may use it, also not that of an account in another tailnet. The
// device always sends first, when the port is still open to anyone's place.
func TestUDPRelaysClosedToTailnet(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer, other := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL), loggedIn(c, "other", otherURL)

	echo := udpEcho(t) // it stays reachable
	via := func() netip.AddrPort {
		_, out := associate(t, peer)
		return out
	}
	for _, a := range []protocol.Account{one, other} {
		_, relay := associate(t, a)
		for _, s := range one.Self.IPs {
			ip := netip.MustParseAddr(s)
			if !echoes(t, via(), netip.AddrPortFrom(ip, echo.Port()), []byte("hello"), 20*time.Second) {
				t.Fatalf("another UDP service of this computer is not reachable at %v", ip)
			}
			inner := datagram(echo, []byte("through the relay"))
			if echoes(t, via(), netip.AddrPortFrom(ip, relay.Port()), inner, 3*time.Second) {
				t.Errorf("the tailnet uses the UDP relay of %s at %v", a.Name, ip)
			}
		}
		// The control: the relay works for this computer.
		if !echoes(t, relay, echo, []byte("local"), 5*time.Second) {
			t.Errorf("the UDP relay of %s does not work", a.Name)
		}
	}

	// Why patch 52 stays: the same without the files that stand for the relays.
	// The check of the senders is enough inside one account, but it takes a
	// device in another account's tailnet for a local program.
	ip := netip.MustParseAddr(one.Self.IPs[0])
	for _, tt := range []struct {
		a       protocol.Account
		reached bool
	}{{one, false}, {other, true}} {
		_, relay := associate(t, tt.a)
		file := l.s.cfg.Root + "/udp-relays/" + tt.a.ID + "." + strconv.Itoa(int(relay.Port()))
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		inner := datagram(echo, []byte("without the file"))
		if got := echoes(t, via(), netip.AddrPortFrom(ip, relay.Port()), inner, 5*time.Second); got != tt.reached {
			t.Errorf("without its file, the tailnet reaches the relay of %s: %v, want %v", tt.a.Name, got, tt.reached)
		}
	}
}

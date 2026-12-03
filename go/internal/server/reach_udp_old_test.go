package server

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// associateWith is associate for a proxy with a password.
func associateWith(t *testing.T, a protocol.Account, user, password string) (relay netip.AddrPort) {
	t.Helper()
	c, err := net.DialTimeout("tcp", a.SocksAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second))
	var b [10]byte
	c.Write([]byte{5, 1, 2})
	if _, err := io.ReadFull(c, b[:2]); err != nil || b[1] != 2 {
		t.Fatalf("SOCKS5 does not ask for the password: %v, %v", b, err)
	}
	auth := append([]byte{1, byte(len(user))}, user...)
	c.Write(append(append(auth, byte(len(password))), password...))
	if _, err := io.ReadFull(c, b[:2]); err != nil || b[1] != 0 {
		t.Fatalf("the password was refused: %v, %v", b, err)
	}
	c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := io.ReadFull(c, b[:]); err != nil || b[1] != 0 || b[3] != 1 {
		t.Fatalf("UDP ASSOCIATE: %v, %v", b, err)
	}
	c.SetDeadline(time.Time{})
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), uint16(b[8])<<8|uint16(b[9]))
}

// A device in the tailnet opens UDP flows to ports that are not relays yet.
// One of them then becomes the relay of a client that gave the password. Patch
// 52 decides only when a flow begins, so the relay must not take the device's
// datagrams. From a device in the same account's tailnet it takes none, not
// even before the client has sent something. One in another account's tailnet
// looks like a local program. The port that the client uses stops it, and its
// own daemon ends the old flow within about two seconds. Only before both can
// it take the client's place, which is not tested here: it is the known gap.
func TestUDPRelayOldFlow(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	other, otherPeer := loggedIn(c, "other", otherURL), loggedIn(c, "other peer", otherURL)
	const user, password = "user", "password-of-this-test"
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{
		ID: one.ID, Action: protocol.ProxyAuthSet, User: user, Password: password,
	}, nil)
	one = restarted(c, one)
	relay := func(t *testing.T) netip.AddrPort { return associateWith(t, one, user, password) }
	t.Run("the same account", func(t *testing.T) { oldFlow(t, relay, one, peer, true, 0) })
	t.Run("another account", func(t *testing.T) { oldFlow(t, relay, other, otherPeer, false, 0) })
	t.Run("another account, when its flow has ended", func(t *testing.T) {
		oldFlow(t, relay, other, otherPeer, true, 3*time.Second)
	})
}

// oldFlow sends from a peer, through flows to node's address that are older
// than the relay. With first, it also sends before the client, after a pause.
func oldFlow(t *testing.T, relayOf func(*testing.T) netip.AddrPort, node, peer protocol.Account, first bool, pause time.Duration) {
	ip := netip.MustParseAddr(node.Self.IPs[0])
	listen := func() *net.UDPConn {
		t.Helper()
		pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	addr := func(pc *net.UDPConn) netip.AddrPort { return pc.LocalAddr().(*net.UDPAddr).AddrPort() }
	read := func(pc *net.UDPConn, limit time.Duration) (string, *net.UDPAddr) {
		b := make([]byte, 4096)
		pc.SetReadDeadline(time.Now().Add(limit))
		n, from, err := pc.ReadFromUDP(b)
		if err != nil {
			return "", nil
		}
		return string(b[:n]), from
	}

	// The device sends through its own SOCKS5 proxy, always from the same
	// socket, so each target is one flow. We hold the ports while the flows
	// begin: nothing goes to another program, and each flow is seen to work.
	_, out := associate(t, peer)
	device := udpSocket(t, out)
	const ports = 300
	held, flows := make([]*net.UDPConn, ports), map[uint16]bool{}
	for i := range held {
		held[i] = listen()
	}
	for _, pc := range held {
		target, ok := netip.AddrPortFrom(ip, addr(pc).Port()), false
		for end := time.Now().Add(20 * time.Second); !ok && time.Now().Before(end); {
			device.Write(datagram(target, []byte("open")))
			got, _ := read(pc, 300*time.Millisecond)
			ok = got == "open"
		}
		if !ok {
			t.Fatalf("no flow to %v", target)
		}
		flows[target.Port()] = true
	}
	for _, pc := range held {
		pc.Close()
	}

	// The relay's port is random, so it may take some tries.
	var relay netip.AddrPort
	tries := 0
	for ; tries < 600 && !flows[relay.Port()]; tries++ {
		relay = relayOf(t)
	}
	if !flows[relay.Port()] {
		t.Skipf("NOT CHECKED: none of %d relays got one of the %d ports", tries, ports)
	}
	t.Logf("relay number %d has a port with an old flow", tries)

	client, target := udpSocket(t, relay), listen()
	old := netip.AddrPortFrom(ip, relay.Port())
	attack := func(when string) {
		t.Helper()
		device.Write(datagram(old, datagram(addr(target), []byte("from the tailnet "+when))))
		if got, _ := read(target, 3*time.Second); got != "" {
			t.Errorf("%s: a device in the tailnet uses the relay without the password: %q", when, got)
		}
	}
	if first {
		time.Sleep(pause)
		attack("before the client")
	}
	client.Write(datagram(addr(target), []byte("question")))
	got, from := read(target, 10*time.Second)
	if got != "question" {
		t.Fatalf("the client's relay does not work: %q", got)
	}
	attack("after the client")

	if _, err := target.WriteToUDP([]byte("answer"), from); err != nil {
		t.Fatal(err)
	}
	if got, _ := read(client, 3*time.Second); !bytes.HasSuffix([]byte(got), []byte("answer")) {
		t.Errorf("the client got %q instead of its answer", got)
	}
	if got, _ := read(device, 3*time.Second); bytes.HasSuffix([]byte(got), []byte("answer")) {
		t.Error("the device in the tailnet got the client's answer")
	}
}

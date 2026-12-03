package server

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// associateFrom asks the SOCKS5 proxy at target for a UDP relay, from the node
// of a peer. It returns the address that the proxy names, as a client such as
// hev uses it, or the zero AddrPort if there is none.
func associateFrom(t *testing.T, peer protocol.Account, target string) (relay netip.AddrPort) {
	t.Helper()
	c, err := net.DialTimeout("tcp", peer.HTTPAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	b := make([]byte, 4096)
	if n, err := c.Read(b); err != nil || !strings.Contains(string(b[:n]), " 200") {
		return relay
	}
	io.WriteString(c, helloSOCKS)
	if _, err := io.ReadFull(c, b[:2]); err != nil || b[1] != 0 {
		return relay
	}
	c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := io.ReadFull(c, b[:4]); err != nil || b[1] != 0 {
		return relay
	}
	ip := b[4:8]
	if b[3] == 4 {
		ip = b[4:20]
	}
	port := b[4+len(ip) : 6+len(ip)]
	if _, err := io.ReadFull(c, b[4:6+len(ip)]); err != nil {
		return relay
	}
	c.SetDeadline(time.Time{})
	addr, _ := netip.AddrFromSlice(ip)
	return netip.AddrPortFrom(addr, uint16(port[0])<<8|uint16(port[1]))
}

// With SOCKS5 open to the tailnet, its devices can use UDP, but each only its
// own. Relays of local programs and of other accounts stay closed, with the
// protection and without. All of it ends when the proxy is closed.
func TestUDPOpenToTailnet(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer, stranger := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL), loggedIn(c, "stranger", controlURL)
	other := loggedIn(c, "other", otherURL)
	ip, socks := netip.MustParseAddr(one.Self.IPs[0]), atPort(t, one.Self.IPs[0], one.SocksAddr)
	echo := udpEcho(t)
	// The open proxy does not connect to this computer, so it gets there
	// through the node of the peer.
	outside := netip.AddrPortFrom(netip.MustParseAddr(peer.Self.IPs[0]), echo.Port())
	at := func(port uint16) netip.AddrPort { return netip.AddrPortFrom(ip, port) }
	from := func(a protocol.Account) *net.UDPConn {
		t.Helper()
		_, out := associate(t, a)
		return udpSocket(t, out)
	}
	set := func(p protocol.SettingsParams) {
		t.Helper()
		p.ID = one.ID
		// A new client has only the new events. The tests of UDP take long.
		c.c.Close()
		c = connect(t, root)
		c.must(protocol.MethodAccountSettings, p, nil)
		time.Sleep(1500 * time.Millisecond) // tailscaled trusts the old ones for a second
	}
	const works, not = 20 * time.Second, 3 * time.Second
	on, off := true, false

	// The control: both devices reach another UDP service here, so a closed
	// relay is not just a path that does not work yet.
	for _, a := range []protocol.Account{peer, stranger} {
		if !echoesTo(from(a), at(echo.Port()), []byte("control"), works) {
			t.Fatalf("%s does not reach this computer", a.Name)
		}
	}
	if relay := associateFrom(t, peer, socks); relay.IsValid() {
		t.Fatalf("a closed proxy has opened the relay %v", relay)
	}
	relay := func() netip.AddrPort {
		t.Helper()
		relay := associateFrom(t, peer, socks)
		if !relay.IsValid() {
			t.Fatal("the open proxy opens no relay for a device in the tailnet")
		}
		return relay
	}
	set(protocol.SettingsParams{OpenSocks: &on})
	// The client sends to the address that it is given, in both families.
	if len(one.Self.IPs) != 2 {
		t.Fatalf("the node needs an IPv4 and an IPv6 address, it has %v", one.Self.IPs)
	}
	for _, s := range one.Self.IPs {
		given := associateFrom(t, peer, atPort(t, s, one.SocksAddr))
		if given.Addr() != netip.MustParseAddr(s) {
			t.Errorf("a client at %s is told to send to %v", s, given)
		} else if !echoesTo(from(peer), given, datagram(outside, []byte("through "+s)), works) {
			t.Errorf("a client cannot use UDP at %v", given)
		}
	}
	client, own := from(peer), relay()
	if !echoesTo(client, own, datagram(outside, []byte("the client")), works) {
		t.Fatal("a device in the tailnet cannot use UDP through the open proxy")
	}
	if echoesTo(client, own, datagram(echo, []byte("to this computer")), not) {
		t.Error("the open proxy's UDP leads to this computer")
	}

	// othersClosed checks what neither setting may open. The peer sends before
	// the clients of these relays.
	othersClosed := func(when string) {
		t.Helper()
		for _, a := range []protocol.Account{one, other} {
			_, theirs := associate(t, a)
			for _, target := range []netip.AddrPort{outside, echo} {
				inner := datagram(target, []byte(when+" to "+target.String()))
				if echoesTo(from(peer), at(theirs.Port()), inner, not) {
					t.Errorf("%s: the tailnet uses the relay of a local program, account %s", when, a.Name)
				}
				if echoesTo(client, own, datagram(theirs, inner), not) {
					t.Errorf("%s: the open proxy leads to the relay of %s", when, a.Name)
				}
			}
		}
	}
	othersClosed("protected")
	// unused sends to a new relay before its client, and returns whether it
	// reached its target.
	unused := func(sender *net.UDPConn, text string, limit time.Duration) bool {
		fresh := relay()
		if sender == nil { // a program on this computer
			local := netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), fresh.Port())
			return echoes(t, local, outside, []byte(text), limit)
		}
		return echoesTo(sender, fresh, datagram(outside, []byte(text)), limit)
	}
	if unused(from(stranger), "stranger", not) {
		t.Error("another device uses the client's relay")
	}
	if unused(nil, "local", not) {
		t.Error("a program on this computer uses the relay of a device in the tailnet")
	}

	// Off means off, for this account alone, and it is kept.
	set(protocol.SettingsParams{OpenUDP: &on})
	if a := connect(t, root).account(one.ID); !a.Settings.OpenUDP || a.PID != one.PID {
		t.Errorf("%+v, process %d, was %d", a.Settings, a.PID, one.PID)
	}
	if !unused(from(stranger), "stranger, off", works) {
		t.Error("the protection is off, but another device is still stopped")
	}
	othersClosed("not protected")
	if a := connect(t, root).account(other.ID); a.Settings.OpenUDP {
		t.Error("the protection of another account is off too")
	}
	set(protocol.SettingsParams{OpenUDP: &off})
	if unused(from(stranger), "stranger, on again", not) {
		t.Error("the protection is on again, but another device uses the relay")
	}

	// In strict mode the relays cannot be listed.
	set(protocol.SettingsParams{Strict: &on})
	if unused(from(peer), "strict", not) {
		t.Error("a relay is reachable in strict mode")
	}
	set(protocol.SettingsParams{Strict: &off})

	// The proxy is closed, and could connect to this computer again. But the
	// client's association ends, and so does its flow.
	if !echoesTo(client, own, datagram(outside, []byte("before closing")), works) {
		t.Fatal("the client's session has ended, so the rest would prove nothing")
	}
	set(protocol.SettingsParams{OpenSocks: &off, OpenUDP: &on})
	_, theirs := associate(t, other)
	for _, inner := range [][]byte{
		datagram(outside, []byte("closed, outside")),
		datagram(echo, []byte("closed, this computer")),
		datagram(theirs, datagram(echo, []byte("closed, another account"))),
	} {
		if echoesTo(client, own, inner, not) {
			t.Errorf("the proxy is closed, but the device still uses it: %q", inner)
		}
	}
	if relay := associateFrom(t, peer, socks); relay.IsValid() {
		t.Errorf("the proxy is closed, but it has opened the relay %v", relay)
	}
}

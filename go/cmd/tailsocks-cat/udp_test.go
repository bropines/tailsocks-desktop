package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"tailscale.com/types/key"
)

// loopbackRefusesUDP says whether a datagram to a closed UDP port on the
// loopback comes back as an error, which the silent port of TestUDP needs.
func loopbackRefusesUDP(t *testing.T) bool {
	t.Helper()
	closed, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := closed.LocalAddr().String()
	closed.Close()
	c, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for range 3 {
		c.Write([]byte("anyone?"))
		c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if _, err := c.Read(make([]byte, 16)); err != nil && !os.IsTimeout(err) {
			return true
		}
	}
	return false
}

// udpEcho answers each datagram with its name and the datagram.
func udpEcho(t *testing.T, name string) (port int) {
	t.Helper()
	pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := pc.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			pc.WriteToUDPAddrPort(append([]byte(name+" "), buf[:n]...), from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

// freeUDP is free for a moment.
func freeUDP(t *testing.T) int {
	integ.Need(t)
	t.Helper()
	pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

// askUDP sends hello from a socket of its own until an answer comes, or wait
// has passed: the first datagrams may wait for the tunnel.
func askUDP(t *testing.T, port int, wait time.Duration) string {
	t.Helper()
	conn, err := net.Dial("udp", local(port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	end := time.Now().Add(wait)
	buf := make([]byte, 2048)
	for time.Now().Before(end) {
		conn.Write([]byte("hello"))
		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if n, err := conn.Read(buf); err == nil {
			return string(buf[:n])
		}
	}
	return ""
}

func publicOf(t *testing.T, private string) string {
	t.Helper()
	var k key.NodePrivate
	if err := k.UnmarshalText([]byte(private)); err != nil {
		t.Fatal(err)
	}
	return k.Public().String()
}

// Our client reaches a listed UDP port through our server, and no other one.
// A listed port where nothing listens is an error of the server.
func TestUDP(t *testing.T) {
	served, other, silent := udpEcho(t, "served"), udpEcho(t, "other"), freeUDP(t)
	tcp := echo(t, "tcp")
	s, address := serverConfig(t, tcp)
	private := privateText(t)
	s.UDPPorts, s.Access, s.Allow = []int{served, silent}, cat.Listed, []string{publicOf(t, private)}
	server := begin(t, s)
	until(t, server, "it serves", func(st cat.Status) bool { return st.State == cat.StateServing })

	here, wrong, quiet, same := freeUDP(t), freeUDP(t), freeUDP(t), freePort(t)
	client := begin(t, cat.Config{
		Kind: cat.Client, Key: private, Address: address, Relay: s.Relay,
		Forwards:    []cat.Forward{{Listen: same, Port: tcp}},
		UDPForwards: []cat.Forward{{Listen: here, Port: served}, {Listen: wrong, Port: other}, {Listen: quiet, Port: silent}, {Listen: same, Port: served}},
	})
	until(t, client, "connected", func(st cat.Status) bool { return st.State == cat.StateConnected })
	if got := askUDP(t, here, limit); got != "served hello" {
		t.Fatalf("the served UDP port: %q", got)
	}
	if got := askUDP(t, same, limit); got != "served hello" || askPort(t, same) != "tcp hello" {
		t.Errorf("TCP and UDP on the same port: %q", got)
	}
	until(t, server, "the flows are counted", func(st cat.Status) bool { return st.Served >= 3 && st.Clients == 1 })

	// CONTROL: the other port answers here, but not through the server.
	if askUDP(t, other, 5*time.Second) != "other hello" {
		t.Fatal("CONTROL: the other port does not answer")
	}
	if got := askUDP(t, wrong, 3*time.Second); got != "" {
		t.Errorf("a UDP port that is not listed: %q", got)
	}
	if st, _ := server.get(); st.Error != "" {
		t.Errorf("CONTROL: an error before the silent port: %+v", st)
	}
	askUDP(t, quiet, 2*time.Second)
	if !loopbackRefusesUDP(t) {
		// Some Windows systems (the hosted runners, a PC with a network filter
		// driver) do not give the ICMP message "port unreachable" on the
		// loopback, so the server cannot see that nothing listens. The Windows
		// kit in a virtual machine runs this part.
		t.Log("NOT CHECKED: the error of a silent UDP port: this system says nothing about a closed UDP port on the loopback")
		return
	}
	st := until(t, server, "the error", func(st cat.Status) bool { return st.Error != "" })
	if !strings.Contains(st.Error, "UDP port "+strconv.Itoa(silent)) || st.State != cat.StateServing {
		t.Errorf("the state: %+v", st)
	}
}

// A UDP port of the library's filter only exists with a port of ours.
func TestNewServerUDP(t *testing.T) {
	c, _ := serverConfig(t, 22)
	c.Access = cat.Anyone
	s, err := newServer(c, &server{ports: c.Ports})
	if err != nil || s.OnUDP != nil || s.ServedUDPPorts != nil {
		t.Fatalf("UDP without UDP ports: %v", err)
	}
	c.Ports, c.UDPPorts = nil, []int{53, 51820}
	srv := &server{udpPorts: c.UDPPorts}
	if s, err = newServer(c, srv); err != nil {
		t.Fatal(err)
	}
	if len(s.ServedUDPPorts) != 2 || len(s.ServedTCPPorts) != 0 || s.ServedTCPPorts == nil || s.OnUDPForward != nil {
		t.Errorf("the filter: %v, %v", s.ServedUDPPorts, s.ServedTCPPorts)
	}
	for port, want := range map[uint16]bool{53: true, 51820: true, 0: false, 22: false, 54: false} {
		if got := s.OnUDP(port) != nil; got != want {
			t.Errorf("UDP port %d is served: %v", port, got)
		}
	}
}

// All ports or none, also with one of UDP.
func TestClientUDPPorts(t *testing.T) {
	busy, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.LocalAddr().(*net.UDPAddr).Port
	first, tcp := freeUDP(t), freePort(t)
	c := cat.Config{
		Kind: cat.Client, Key: privateText(t), Address: library(t, localRelay(t), nil),
		Forwards:    []cat.Forward{{Listen: tcp, Port: 1}},
		UDPForwards: []cat.Forward{{Listen: first, Port: 1}, {Listen: port, Port: 2}},
	}
	end, err := start(c, newHub(cat.Status{}), func(error) {})
	if err == nil {
		end()
		t.Fatal("it started without one of its ports")
	}
	if !strings.Contains(err.Error(), "UDP port "+strconv.Itoa(port)) {
		t.Errorf("the error does not name the port: %v", err)
	}
	pc, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(local(first))))
	if err != nil {
		t.Fatalf("the first UDP port is still open: %v", err)
	}
	pc.Close()
	ln, err := net.Listen("tcp", local(tcp))
	if err != nil {
		t.Fatalf("the TCP port is open: %v", err)
	}
	ln.Close()
}

// socksUDP does a UDP ASSOCIATE and returns the TCP connection and the port
// of the proxy for the datagrams.
func socksUDP(t *testing.T, socks int) (net.Conn, int) {
	t.Helper()
	conn, err := net.Dial("tcp", local(socks))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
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
	reply("\x05\x01\x02", 2)
	if b := reply("\x01\x01u\x01p", 2); b[1] != 0 {
		t.Fatalf("the password: %v", b)
	}
	b := reply("\x05\x03\x00\x01\x00\x00\x00\x00\x00\x00", 10)
	if b[1] != 0 || b[3] != 1 || !bytes.Equal(b[4:8], []byte{127, 0, 0, 1}) {
		t.Fatalf("UDP ASSOCIATE: %v", b)
	}
	return conn, int(binary.BigEndian.Uint16(b[8:]))
}

// SOCKS5 takes UDP on 127.0.0.1. Its port is closed to the tailnets, by a
// file, before the client learns it, and opened again after the client.
func TestSocksUDP(t *testing.T) {
	served := udpEcho(t, "served")
	s, address := serverConfig(t)
	private := privateText(t)
	s.UDPPorts, s.Access, s.Allow = []int{served}, cat.Listed, []string{publicOf(t, private)}
	begin(t, s)
	socks, dir := freePort(t), t.TempDir()
	prefix := filepath.Join(dir, "tailcat-0123.")
	h := begin(t, cat.Config{
		Kind: cat.Client, Key: private, Address: address, Relay: s.Relay,
		Socks: socks, SocksUser: "u", SocksPassword: "p", UDPRelays: prefix,
	})
	until(t, h, "connected", func(st cat.Status) bool { return st.State == cat.StateConnected })

	conn, port := socksUDP(t, socks)
	file := prefix + strconv.Itoa(port)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the port was given out before it was closed to the tailnets: %v", err)
	}
	udp, err := net.Dial("udp", local(port))
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	// RSV, FRAG, a name, its port, then the data.
	datagram := append([]byte{0, 0, 0, 3, byte(len(serverName))}, serverName...)
	datagram = binary.BigEndian.AppendUint16(datagram, uint16(served))
	datagram = append(datagram, "hello"...)
	buf, got := make([]byte, 2048), ""
	for end := time.Now().Add(limit); got == "" && time.Now().Before(end); {
		udp.Write(datagram)
		udp.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if n, err := udp.Read(buf); err == nil {
			got = string(buf[:n])
		}
	}
	if !strings.HasSuffix(got, "served hello") {
		t.Errorf("through SOCKS5: %q", got)
	}
	conn.Close()
	for end := time.Now().Add(limit); ; {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the file stays after the client has gone")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A port given out again before its last user is done stays closed.
func TestUDPRelays(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "tailcat-x.")
	r := &udpRelays{prefix: prefix}
	first, err := r.opened(4000)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.opened(4000)
	if err != nil {
		t.Fatal(err)
	}
	exists := func() bool { _, err := os.Stat(prefix + "4000"); return err == nil }
	first()
	first() // once only
	if !exists() {
		t.Error("the port was opened while it is still in use")
	}
	second()
	if exists() {
		t.Error("the port stays closed after its last user")
	}
	if _, err := (&udpRelays{}).opened(4000); err == nil {
		t.Error("UDP without the files")
	}
	if _, err := r.opened(4001); err != nil || !func() bool { _, err := os.Stat(prefix + "4001"); return err == nil }() {
		t.Fatal(err)
	}
	r.closeAll()
	if _, err := os.Stat(prefix + "4001"); !os.IsNotExist(err) {
		t.Errorf("the end of the tunnel leaves a file: %v", err)
	}
	if _, err := r.opened(4002); err == nil {
		t.Error("a port was given out after the end")
	}
}

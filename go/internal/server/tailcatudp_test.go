package server

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/types/key"
)

// catUDPEcho answers each datagram with "echo " and the datagram.
func catUDPEcho(t *testing.T) int {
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
			pc.WriteToUDPAddrPort(append([]byte("echo "), buf[:n]...), from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

// askUDP returns the first answer to datagrams sent to addr, or "".
func askUDP(addr string, datagram []byte) string {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return ""
	}
	defer conn.Close()
	buf := make([]byte, 2048)
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		conn.Write(datagram)
		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		if n, err := conn.Read(buf); err == nil {
			return string(buf[:n])
		}
	}
	return ""
}

// relayFiles are those of a tunnel in the folder that every daemon reads.
func relayFiles(ct *catTest, id string) []string {
	files, _ := filepath.Glob(filepath.Join(ct.root, "udp-relays", "tailcat-"+id+".*"))
	return files
}

// One of our tunnels serves a UDP port of this computer, and another one
// forwards to it and reaches it through SOCKS5, with the real program on both
// sides. The ports are closed to the tailnets in UDP too.
func TestTailcatUDP(t *testing.T) {
	ct := newCatTest(t)
	l, c := ct.layer(noTUN())
	acc := c.add("Home", "http://127.0.0.1:1")
	policyFile := filepath.Join(l.s.cfg.Dir(acc.ID), "tailnet-reach")
	if err := os.MkdirAll(filepath.Dir(policyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	target, here, socks := catUDPEcho(t), localPort(t), localPort(t)

	settings := protocol.TailcatSettings{Name: "This computer", Kind: protocol.TailcatServer, UDPPorts: strconv.Itoa(target), Access: protocol.TailcatListed}
	server := c.save(settings)
	c.must(protocol.MethodTailcatCreate, protocol.TailcatParams{ID: server}, nil)
	tunnel := c.untilTunnel("it has an address", server, func(t protocol.TailcatTunnel) bool { return t.Address })
	if !slices.Equal(tunnel.UDPTargets, []string{at(target)}) || len(tunnel.Targets) != 0 {
		t.Errorf("the server: %+v", tunnel)
	}
	var address, public, proxy protocol.TailcatSecret
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyAddress}, &address)
	client := c.save(protocol.TailcatSettings{
		Name: "Client", Kind: protocol.TailcatClient, Address: address.Text, UDPForwards: strconv.Itoa(here) + ":" + strconv.Itoa(target), Socks: socks,
	})
	var got protocol.TailcatSettings
	c.must(protocol.MethodTailcatGet, protocol.TailcatParams{ID: client}, &got)
	if got.UDPForwards != strconv.Itoa(here)+":"+strconv.Itoa(target) || got.Forwards != "" {
		t.Errorf("the client's settings: %+v", got)
	}
	policy, err := os.ReadFile(policyFile)
	for _, line := range []string{"close tcp " + strconv.Itoa(here), "close udp " + strconv.Itoa(here), "close udp " + strconv.Itoa(socks)} {
		if err != nil || !strings.Contains(string(policy), line+"\n") {
			t.Errorf("the policy has no %q: %v\n%s", line, err, policy)
		}
	}
	if strings.Contains(string(policy), "udp "+strconv.Itoa(target)+"\n") {
		t.Error("another program's UDP port is closed to the tailnets")
	}
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: client, What: protocol.TailcatCopyKey}, &public)
	settings.ID, settings.Allow = server, public.Text
	c.save(settings)
	p := c.plan(server)
	if !slices.Equal(p.UDPTargets, []string{at(target)}) {
		t.Errorf("the server's plan: %+v", p)
	}
	c.must(protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: server, Token: p.Token}, nil)
	c.untilTunnel("it serves", server, is(protocol.TailcatServing))

	c.startTunnel(client) // for the lookup
	c.untilTunnel("the client asks about its relay", client, is(protocol.TailcatAsk))
	q := c.plan(client)
	if len(q.Forwards) != 1 || q.Forwards[0] != (protocol.TailcatForward{From: at(here), To: strconv.Itoa(target), UDP: true}) {
		t.Errorf("the client's plan: %+v", q)
	}
	c.must(protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: client, Token: q.Token}, nil)
	c.untilTunnel("the client is connected", client, is(protocol.TailcatConnected))
	if answer := askUDP(at(here), []byte("hello")); answer != "echo hello" {
		t.Fatalf("through the UDP forward: %q", answer)
	}
	c.untilTunnel("it is counted", server, func(t protocol.TailcatTunnel) bool { return t.Served > 0 })

	// SOCKS5 with its password: UDP ASSOCIATE, then a datagram to the server.
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: client, What: protocol.TailcatCopySocks}, &proxy)
	u, err := url.Parse(proxy.Text)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	conn, port := catAssociate(t, socks, u.User.Username(), password)
	files := relayFiles(ct, client)
	if len(files) != 1 || !strings.HasSuffix(files[0], "."+strconv.Itoa(port)) {
		t.Errorf("the UDP port %d of SOCKS5 is not closed to the tailnets: %v", port, files)
	}
	datagram := append([]byte{0, 0, 0, 3, byte(len("server.tailcat"))}, "server.tailcat"...)
	datagram = binary.BigEndian.AppendUint16(datagram, uint16(target))
	if answer := askUDP(at(port), append(datagram, "hi"...)); !strings.HasSuffix(answer, "echo hi") {
		t.Errorf("through SOCKS5: %q", answer)
	}
	conn.Close()
	eventually(t, "the file goes with the client", func() bool { return len(relayFiles(ct, client)) == 0 })

	// What a crash leaves, the next start deletes. A stop leaves nothing.
	c.must(protocol.MethodTailcatStop, protocol.TailcatParams{ID: client}, nil)
	c.untilTunnel("it is stopped", client, is(protocol.TailcatStopped))
	left := filepath.Join(ct.root, "udp-relays", "tailcat-"+client+".9")
	if err := os.WriteFile(left, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.startTunnel(client)
	c.untilTunnel("the client is connected again", client, is(protocol.TailcatConnected))
	if len(relayFiles(ct, client)) != 0 {
		t.Error("what a crash has left stays")
	}
	c.must(protocol.MethodTailcatStop, protocol.TailcatParams{ID: client}, nil)
	c.untilTunnel("it is stopped", client, is(protocol.TailcatStopped))
	if answer := askUDPOnce(at(here)); answer != "" {
		t.Errorf("after the stop: %q", answer)
	}
}

// askUDPOnce waits a little for one answer.
func askUDPOnce(addr string) string {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return ""
	}
	defer conn.Close()
	conn.Write([]byte("x"))
	conn.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 2048)
	n, _ := conn.Read(buf)
	return string(buf[:n])
}

// catAssociate does a UDP ASSOCIATE, and returns its connection and port.
func catAssociate(t *testing.T, socks int, user, password string) (net.Conn, int) {
	t.Helper()
	conn, err := net.Dial("tcp", at(socks))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	reply := func(send []byte, size int) []byte {
		t.Helper()
		b := make([]byte, size)
		if _, err := conn.Write(send); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(conn, b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	reply([]byte{5, 1, 2}, 2)
	auth := append(append([]byte{1, byte(len(user))}, user...), byte(len(password)))
	if b := reply(append(auth, password...), 2); b[1] != 0 {
		t.Fatalf("the password: %v", b)
	}
	b := reply([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}, 10)
	if b[1] != 0 || !bytes.Equal(b[4:8], []byte{127, 0, 0, 1}) {
		t.Fatalf("UDP ASSOCIATE: %v", b)
	}
	return conn, int(binary.BigEndian.Uint16(b[8:]))
}

func TestReadTailcatUDP(t *testing.T) {
	client := protocol.TailcatSettings{Name: "C", Kind: protocol.TailcatClient, Forwards: "53", UDPForwards: "53 5353:53"}
	got, err := readTailcat(client)
	if err != nil || got.UDPForwards != "53, 5353:53" || !slices.Equal(got.Listens(), []int{53, 5353}) {
		t.Errorf("%+v, %v", got, err)
	}
	one := key.NewNode().Public().String()
	server := protocol.TailcatSettings{Name: "S", Kind: protocol.TailcatServer, UDPPorts: "51820 53", Access: protocol.TailcatListed, Allow: one}
	if got, err := readTailcat(server); err != nil || got.UDPPorts != "53, 51820" || got.Ports != "" || len(got.Listens()) != 0 ||
		!slices.Equal(got.AllTargets(), []int{53, 51820}) {
		t.Errorf("%+v, %v", got, err)
	}
	for n, p := range []protocol.TailcatSettings{
		{Name: "C", Kind: protocol.TailcatClient, UDPForwards: "0"},
		{Name: "C", Kind: protocol.TailcatClient, UDPForwards: "53 53:54"},
		{Name: "C", Kind: protocol.TailcatClient, UDPForwards: "1080", Socks: 1080},
		{Name: "C", Kind: protocol.TailcatClient, UDPForwards: "53", UDPPorts: "53"},
		{Name: "S", Kind: protocol.TailcatServer, UDPPorts: "x", Access: protocol.TailcatAnyone},
		{Name: "S", Kind: protocol.TailcatServer, UDPForwards: "53", Ports: "53", Access: protocol.TailcatAnyone},
	} {
		if got, err := readTailcat(p); err == nil {
			t.Errorf("wrong %d: %+v", n, got)
		}
	}
}

// A UDP port counts like a TCP one: no tunnel listens where another one
// listens or leads, and no server leads to a port of ours.
func TestTailcatUDPPorts(t *testing.T) {
	ct := newCatTest(t)
	l, c := ct.layer(noTUN())
	a := c.add("Home", "")
	_, text, _ := net.SplitHostPort(a.SocksAddr)
	proxyPort, _ := strconv.Atoi(text)
	listens, target := localPort(t), localPort(t)
	old := account.Tailcat{ID: account.NewID(), Name: "Old", Kind: cat.Client, UDPForwards: strconv.Itoa(listens)}
	out := account.Tailcat{ID: account.NewID(), Name: "Out", Kind: cat.Server, UDPPorts: strconv.Itoa(target), Access: cat.Anyone}
	l.s.mu.Lock()
	err := l.s.putTailcat(old)
	if err == nil {
		err = l.s.putTailcat(out)
	}
	l.s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for port, want := range map[int]string{proxyPort: "Home", listens: "Old", target: "Out"} {
		for _, n := range []account.Tailcat{{UDPForwards: strconv.Itoa(port) + ":1"}, {Forwards: strconv.Itoa(port) + ":1"}} {
			n.ID = account.NewID()
			if err := l.s.checkTailcat(n); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("port %d: %v, want %q", port, err, want)
			}
		}
	}
	for port, want := range map[int]string{proxyPort: "Home", listens: "Old"} {
		n := account.Tailcat{ID: account.NewID(), Kind: cat.Server, UDPPorts: strconv.Itoa(port)}
		if err := l.s.checkTailcat(n); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("a server for UDP port %d: %v, want %q", port, err, want)
		}
	}
	if msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPorts, protocol.PortsParams{ID: a.ID, HTTP: &listens}); !strings.Contains(msg, "Old") {
		t.Errorf("an account at the UDP port of a tunnel: %s", msg)
	}
}

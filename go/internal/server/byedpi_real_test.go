package server

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/byedpitest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// layerArgs are exactly the layer's arguments with the built-in profile.
func layerArgs(port int) []string {
	return account.ByeDPIArgs(port, false, strings.Fields(account.DefaultByeDPI))
}

// runByeDPI starts the real one without the layer. It returns its address and
// its log.
func runByeDPI(t *testing.T, program string, args func(port int) []string) (address, log string) {
	t.Helper()
	number := localPort(t)
	address = at(number)
	log = filepath.Join(t.TempDir(), "byedpi.log")
	f, err := os.Create(log)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() // ByeDPI has its own handle
	c := exec.Command(program, args(number)...)
	c.Env, c.Stderr = plainEnviron(), f
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Process.Kill()
		c.Wait()
	})
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		conn, err := net.Dial("tcp", address)
		if err == nil {
			conn.Close()
			return address, log
		}
		if time.Now().After(end) {
			t.Fatalf("ByeDPI does not listen: %v", err)
		}
	}
}

// udpCode is the answer to a request for UDP.
func udpCode(t *testing.T, address string) byte {
	t.Helper()
	c, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	var b [10]byte
	c.Write([]byte{5, 1, 0})
	if _, err := io.ReadFull(c, b[:2]); err != nil || b[1] != 0 {
		t.Fatalf("SOCKS5 greeting: %v, %v", b, err)
	}
	c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := io.ReadFull(c, b[:]); err != nil {
		t.Fatalf("UDP ASSOCIATE: %v, %v", b, err)
	}
	return b[1]
}

// Why the layer always starts ByeDPI with -U. Without it the account's own
// tailnet, and that of another account, use the UDP port that it opens for a
// local program. Its number is random, so no policy closes it.
func TestRealByeDPIUDP(t *testing.T) {
	program := byedpitest.Program(t)
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	yes := true
	one := c.add("one", controlURL)
	c.must(protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: one.ID, On: &yes, Program: &program}, nil)
	c.start(one.ID)
	one = c.login(one.ID)
	peer := loggedIn(c, "peer", controlURL)
	other, otherPeer := loggedIn(c, "other", otherURL), loggedIn(c, "other peer", otherURL)

	if code := udpCode(t, one.ByeDPI.Addr); code != 7 {
		t.Errorf("the layer's ByeDPI answers %d to a request for UDP, want 7: not supported", code)
	}

	// The control: the same arguments without -U.
	address, _ := runByeDPI(t, program, func(port int) []string {
		return slices.DeleteFunc(layerArgs(port), func(s string) bool { return s == "-U" })
	})
	echo := udpEcho(t)
	for _, tt := range []struct{ node, device protocol.Account }{{one, peer}, {other, otherPeer}} {
		ip := netip.MustParseAddr(tt.node.Self.IPs[0])
		_, out := associate(t, tt.device)
		if !echoes(t, out, netip.AddrPortFrom(ip, echo.Port()), []byte("hello"), 20*time.Second) {
			t.Fatalf("another UDP service of this computer is not reachable through %s", tt.node.Name)
		}
		_, relay := associate(t, protocol.Account{SocksAddr: address})
		_, out = associate(t, tt.device)
		inner := datagram(echo, []byte("through ByeDPI"))
		if !echoes(t, out, netip.AddrPortFrom(ip, relay.Port()), inner, 10*time.Second) {
			t.Errorf("without -U the tailnet of %s does not use the UDP port: is -U still needed?", tt.node.Name)
		}
	}
}

// The control server and the relay (DERP) are reached through the real one
// with the layer's arguments. The layer never sends anything for this
// computer through ByeDPI, so here it is the account's SOCKS5 proxy for the
// control server. tailscaled uses both in the same way.
func TestRealByeDPIControlAndDERP(t *testing.T) {
	program := byedpitest.Program(t)
	ctl, controlURL := localControl(t)
	relay, server := derp(ctl, ""), strings.TrimPrefix(controlURL, "http://")
	address, log := runByeDPI(t, program, func(port int) []string {
		return append(layerArgs(port), "-x1") // it writes down its connections
	})
	if code := udpCode(t, address); code != 7 {
		t.Errorf("UDP: %d, want 7", code)
	}
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("a", "http://0.0.0.0:"+port(server))
	proxy := "socks5://" + address
	c.control(protocol.ControlParams{ID: a.ID, Proxy: &proxy})
	c.start(a.ID)
	a = c.login(a.ID)
	if a.ControlProxyInUse == nil || *a.ControlProxyInUse != proxy {
		t.Errorf("in use: %v", a.ControlProxyInUse)
	}

	// wait looks for a line with both texts.
	wait := func(what, path, first, end string) {
		t.Helper()
		var text []byte
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
			var err error
			if text, err = os.ReadFile(path); err != nil {
				t.Fatal(err)
			}
			for line := range bytes.Lines(text) {
				if s := string(bytes.TrimSpace(line)); strings.Contains(s, first) && strings.HasSuffix(s, end) {
					return
				}
			}
		}
		t.Errorf("%s: there is no line with %q and %q:\n%s", what, first, end, text[max(0, len(text)-2000):])
	}
	wait("control", log, "new conn:", ":"+port(server))
	wait("the relay", log, "new conn:", ":"+port(relay))
	daemon := filepath.Join(root, "accounts", a.ID, "logs", "tailscaled.log")
	wait("tailscaled and the relay", daemon, "magicsock: derp-1 connected", "connGen=1")
}

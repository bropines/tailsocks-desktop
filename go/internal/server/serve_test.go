package server

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// readsPeer is what the target answers to a device in the tailnet, or "".
func readsPeer(t *testing.T, from protocol.Account, target, send string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", from.HTTPAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	b := make([]byte, 4096)
	n, err := conn.Read(b)
	if line, _, _ := strings.Cut(string(b[:n]), "\r\n"); err != nil || !strings.Contains(line, " 200") {
		return ""
	}
	io.WriteString(conn, send)
	answer, _ := io.ReadAll(conn)
	return string(answer)
}

func (c *conn) exposure(id string) (e protocol.Exposure) {
	c.t.Helper()
	c.must(protocol.MethodAccountExposure, protocol.AccountParams{ID: id}, &e)
	if e.Serve == nil || e.Node == nil {
		c.t.Fatalf("what is shared is not known: %+v", e)
	}
	return e
}

func (c *conn) changeServe(change protocol.ServeChange) {
	c.t.Helper()
	var p protocol.ServePlan
	c.must(protocol.MethodAccountServePlan, change, &p)
	c.must(protocol.MethodAccountServeApply, protocol.ServeApplyParams{Change: change, ETag: p.ETag, Accept: p.Risks}, nil)
}

// With userspace networking another device reaches what is shared, and a real
// tailscaled keeps what it is told, with its version.
func TestServe(t *testing.T) {
	ctl, controlURL := control(t)
	ctl.MagicDNSDomain = "test.ts.net" // Serve needs a name
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	web := service(t)

	free := func() uint16 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		return uint16(ln.Addr().(*net.TCPAddr).Port)
	}
	httpPort, tcpPort := free(), free()
	e := c.exposure(one.ID)
	if len(e.Serve.Entries) != 0 || !strings.HasSuffix(e.Serve.Host, ".test.ts.net") {
		t.Fatalf("at first: %+v", e.Serve)
	}
	add := func(listen string, port uint16, target string) protocol.ServeChange {
		return protocol.ServeChange{ID: one.ID, Action: protocol.ServeAdd, Listen: listen, Port: port, Target: target}
	}
	// A plan that is not about the config any more changes nothing.
	var old protocol.ServePlan
	c.must(protocol.MethodAccountServePlan, add(protocol.ServeTCP, 1, web), &old)
	c.changeServe(add(protocol.ServeHTTP, httpPort, web))
	c.wantCode(protocol.CodeServeChanged, protocol.MethodAccountServeApply, protocol.ServeApplyParams{
		Change: add(protocol.ServeTCP, 1, web), ETag: old.ETag, Accept: old.Risks,
	})
	c.changeServe(add(protocol.ServeTCP, tcpPort, web))
	for _, own := range []string{one.SocksAddr, peer.HTTPAddr} {
		c.wantCode(protocol.CodeServeOwnProxy, protocol.MethodAccountServePlan, add(protocol.ServeTCP, 1, own))
	}
	// This server gives no certificates, as Headscale.
	c.wantCode(protocol.CodeServeHTTPS, protocol.MethodAccountServePlan, add(protocol.ServeHTTPS, 443, web))
	if e = c.exposure(one.ID); len(e.Serve.Entries) != 2 {
		t.Fatalf("after two: %+v", e.Serve.Entries)
	}

	at := func(port uint16) string { return net.JoinHostPort(one.Self.IPs[0], strconv.Itoa(int(port))) }
	get := fmt.Sprintf("GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", e.Serve.Host)
	shared := func(when string) {
		t.Helper()
		for _, port := range []uint16{httpPort, tcpPort} {
			got := ""
			for end := time.Now().Add(20 * time.Second); !strings.Contains(got, "a service") && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				got = readsPeer(t, peer, at(port), get)
			}
			if !strings.Contains(got, "a service") {
				t.Errorf("%s: %s answers %q", when, at(port), got)
			}
		}
	}
	shared("at first")

	// Strict mode is about the ports of this computer. What the user shares
	// with Serve stays reachable.
	yes := true
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: one.ID, Strict: &yes}, nil)
	open := true
	for end := time.Now().Add(20 * time.Second); open && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		open = answersPeer(t, peer, atPort(t, one.Self.IPs[0], web), helloHTTP)
	}
	if open {
		t.Fatal("the strict mode does not apply")
	}
	shared("in strict mode")

	// It is still there after a stop, but not after a logout.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	var stopped protocol.Exposure
	c.must(protocol.MethodAccountExposure, protocol.AccountParams{ID: one.ID}, &stopped)
	if stopped.Serve != nil || stopped.ServeProblem == "" {
		t.Errorf("while it is stopped nothing is known: %+v", stopped)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	c.until("up again", one.ID, func(a protocol.Account) bool { return up(a) && a.PID != one.PID })
	if e = c.exposure(one.ID); len(e.Serve.Entries) != 2 {
		t.Errorf("after a restart: %+v", e.Serve.Entries)
	}
	c.changeServe(protocol.ServeChange{ID: one.ID, Action: protocol.ServeRemove, Port: tcpPort})
	if e = c.exposure(one.ID); len(e.Serve.Entries) != 1 || e.Serve.Entries[0].Port != httpPort {
		t.Errorf("after one was removed: %+v", e.Serve.Entries)
	}
	c.must(protocol.MethodAccountLogout, protocol.AccountParams{ID: one.ID}, nil)
	c.until("logged out", one.ID, func(a protocol.Account) bool { return a.State == "NeedsLogin" })
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID, AuthKey: "any"}, nil)
	c.until("logged in again", one.ID, up)
	if e = c.exposure(one.ID); len(e.Serve.Entries) != 0 {
		t.Errorf("after a logout and a new login: %+v", e.Serve.Entries)
	}
}

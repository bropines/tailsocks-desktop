package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// loggedIn adds an account and connects it.
func loggedIn(c *conn, name, controlURL string) protocol.Account {
	c.t.Helper()
	a := c.add(name, controlURL)
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	return c.until(name+" is up", a.ID, up)
}

// atPort is the port of a local address, on another host.
func atPort(t *testing.T, host, local string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(local)
	if err != nil {
		t.Fatal(err)
	}
	return net.JoinHostPort(host, port)
}

// answersPeer reports whether anything at target answers what is sent to it
// from the node of an account. A tunnel that opens is not enough: it may open
// and then be reset.
func answersPeer(t *testing.T, from protocol.Account, target, send string) bool {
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
	if err != nil {
		t.Fatalf("the HTTP proxy of %s: %v", from.Name, err)
	}
	if line, _, _ := strings.Cut(string(b[:n]), "\r\n"); !strings.Contains(line, " 200") {
		return false
	}
	if _, err := io.WriteString(conn, send); err != nil {
		return false
	}
	n, _ = conn.Read(b)
	return n > 0
}

const (
	helloSOCKS = "\x05\x01\x00"
	helloHTTP  = "GET / HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"
)

// wantClosed checks that a device in the tailnet reaches another service of
// this computer through node's addresses, but no proxy of any account.
func wantClosed(t *testing.T, when string, peer, node protocol.Account, service string, accounts ...protocol.Account) {
	t.Helper()
	if len(node.Self.IPs) != 2 {
		t.Fatalf("the node needs an IPv4 and an IPv6 address, it has %v", node.Self.IPs)
	}
	for _, ip := range node.Self.IPs {
		// The control, also for Q7. Without it a closed proxy proves nothing.
		target, ok := atPort(t, ip, service), false
		for end := time.Now().Add(20 * time.Second); !ok && time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			ok = answersPeer(t, peer, target, helloHTTP)
		}
		if !ok {
			t.Fatalf("%s: another service of this computer is not reachable at %s", when, target)
		}
		for _, a := range accounts {
			for _, p := range []struct{ name, addr, hello string }{
				{"SOCKS5", a.SocksAddr, helloSOCKS},
				{"HTTP", a.HTTPAddr, helloHTTP},
			} {
				if !dials(p.addr) {
					t.Errorf("%s: the %s proxy of %s does not listen", when, p.name, a.Name)
				}
				if target := atPort(t, ip, p.addr); answersPeer(t, peer, target, p.hello) {
					t.Errorf("%s: the tailnet reaches the %s proxy of %s at %s", when, p.name, a.Name, target)
				}
			}
		}
	}
}

func service(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "a service") }))
	t.Cleanup(s.Close)
	return s.Listener.Addr().String()
}

func TestProxiesClosedToTailnet(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t) // another tailnet
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer, other := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL), loggedIn(c, "other", otherURL)
	web := service(t)
	wantClosed(t, "at first", peer, one, web, one, peer, other)

	// A new account, while the others run.
	late := loggedIn(c, "late", otherURL)
	wantClosed(t, "with a new account", peer, one, web, one, peer, other, late)

	// Without a layer, and with the next one.
	l.close(t)
	wantClosed(t, "without a layer", peer, one, web, one, other, late)
	start(t, root)
	c = connect(t, root)
	for _, a := range []protocol.Account{one, peer, other, late} {
		if b := running(c, a.ID); b.PID != a.PID {
			t.Errorf("%s was restarted: %d, was %d", a.Name, b.PID, a.PID)
		}
	}
	wantClosed(t, "with the next layer", peer, one, web, one, other, late)
}

// A policy that cannot be used closes everything and says so. It comes back by
// itself, and a daemon that never had one is started again.
func TestReachPolicyProblems(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	web := service(t)
	wantClosed(t, "at first", peer, one, web, one, peer)

	file := filepath.Join(l.s.cfg.Dir(one.ID), "tailnet-reach")
	policy, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(file); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the policy's file: %v, %v", fi, err)
	}
	if err := account.WriteFile(file, []byte("damaged\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond) // longer than the old one is trusted
	for _, addr := range []string{one.SocksAddr, peer.SocksAddr} {
		if answersPeer(t, peer, atPort(t, one.Self.IPs[0], addr), helloSOCKS) {
			t.Errorf("without a policy the tailnet reaches the proxy %s", addr)
		}
	}
	if answersPeer(t, peer, atPort(t, one.Self.IPs[0], web), helloHTTP) {
		t.Error("without a policy a port is open, so a proxy of another account would be too")
	}
	warned := func(a protocol.Account) bool {
		return slices.ContainsFunc(a.Health, func(h protocol.Health) bool {
			return h.Code == "tailsocks-tailnet-reach" && strings.Contains(h.Text, "no mode line")
		})
	}
	c.until("the reason", one.ID, warned)

	// The next layer repairs it and keeps the daemon.
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	if b := c.until("no reason any more", one.ID, func(a protocol.Account) bool { return up(a) && !warned(a) }); b.PID != one.PID {
		t.Errorf("the daemon was restarted: %d, was %d", b.PID, one.PID)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != string(policy) {
		t.Errorf("the repaired policy is %q, %v", b, err)
	}
	wantClosed(t, "repaired", peer, one, web, one, peer)

	// A daemon from before this feature.
	l.close(t)
	pid := filepath.Join(l.s.cfg.Dir(one.ID), "process.json")
	var p map[string]any
	b, err := os.ReadFile(pid)
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err != nil || p["reach"] == nil {
		t.Fatalf("%s: %s, %v", pid, b, err)
	}
	delete(p, "reach")
	if b, err = json.Marshal(p); err == nil {
		err = account.WriteFile(pid, b)
	}
	if err != nil {
		t.Fatal(err)
	}
	l = start(t, root)
	c = connect(t, root)
	restarted(c, one)

	// An account whose proxies cannot be closed everywhere does not start.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(file, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	a := c.until("the reason", one.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessWaiting && strings.Contains(a.Problem, "cannot be closed to the tailnet")
	})
	if dials(a.SocksAddr) || dials(a.HTTPAddr) {
		t.Errorf("a proxy is open without a policy: %+v", a)
	}
	// The account says that its settings for the tailnet are not confirmed.
	// Nothing can be read or taken away there, so nothing is certain.
	a = c.until("not confirmed", one.ID, func(a protocol.Account) bool { return a.Reach != nil })
	if a.Reach.State != protocol.ReachMayBeOpen || !strings.Contains(a.Reach.Reason, "tailnet-reach") {
		t.Errorf("the account has %+v", a.Reach)
	}
	if b := c.account(peer.ID); b.Reach != nil {
		t.Errorf("an account whose policy is written has %+v", b.Reach)
	}
	// The layer writes it by itself once it can, and the account starts.
	if err := os.RemoveAll(file); err != nil {
		t.Fatal(err)
	}
	c.until("confirmed again, and running", one.ID, func(a protocol.Account) bool { return a.Reach == nil && up(a) })
	if b, err := os.ReadFile(file); err != nil || string(b) != string(policy) {
		t.Errorf("the policy that was written by itself is %q, %v", b, err)
	}
}

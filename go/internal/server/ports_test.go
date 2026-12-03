package server

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// freePorts are free now, and none of the accounts has or had them.
func freePorts(t *testing.T, l *layer, n int) (ports []int) {
	integ.Need(t)
	t.Helper()
	for len(ports) < n {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		port := ln.Addr().(*net.TCPAddr).Port
		is := func(a account.Account) bool { return a.SocksPort == port || a.HTTPPort == port }
		was := func(c account.ClosedPort) bool { return c.Port == port }
		if !slices.ContainsFunc(l.s.accounts(), is) && !slices.ContainsFunc(l.s.closedPorts(), was) {
			ports = append(ports, port)
		}
	}
	return ports
}

func onLoopback(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// startsOf counts the daemons that this layer has started for an account.
func startsOf(l *layer, id string) int {
	return strings.Count(l.log.String(), "account "+id+": started process")
}

// wantMoved checks an account that runs with other ports: the old ones are
// not used, and all of them are closed to the tailnets of all accounts.
func wantMoved(t *testing.T, when string, l *layer, old, now, other protocol.Account) {
	t.Helper()
	if !dials(now.SocksAddr) || !dials(now.HTTPAddr) {
		t.Errorf("%s: no proxies at %s and %s", when, now.SocksAddr, now.HTTPAddr)
	}
	for _, addr := range []string{old.SocksAddr, old.HTTPAddr} {
		if addr != now.SocksAddr && addr != now.HTTPAddr && dials(addr) {
			t.Errorf("%s: something still listens on %s", when, addr)
		}
	}
	for _, id := range []string{now.ID, other.ID} {
		b, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(id), "tailnet-reach"))
		for _, addr := range []string{old.SocksAddr, old.HTTPAddr, now.SocksAddr, now.HTTPAddr} {
			if err != nil || !strings.Contains(string(b), "close tcp "+port(addr)+"\n") {
				t.Errorf("%s: %s is not closed to the tailnet of %s: %v\n%s", when, addr, id, err, b)
			}
		}
	}
}

func TestAccountPorts(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := loggedIn(c, "one", controlURL), loggedIn(c, "two", controlURL)
	first := one
	set := func(id string, socks, http *int) (a protocol.Account) {
		t.Helper()
		c.must(protocol.MethodAccountPorts, protocol.PortsParams{ID: id, Socks: socks, HTTP: http}, &a)
		return a
	}
	refused := func(socks, http *int, texts ...string) {
		t.Helper()
		why := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPorts, protocol.PortsParams{ID: one.ID, Socks: socks, HTTP: http})
		for _, text := range texts {
			if !strings.Contains(why, text) {
				t.Errorf("no %q in %q", text, why)
			}
		}
		if now := c.account(one.ID); now.PID != one.PID || now.SocksAddr != one.SocksAddr || now.HTTPAddr != one.HTTPAddr {
			t.Errorf("%s: the account is %+v", why, now)
		}
	}
	number := func(addr string) int {
		n, err := strconv.Atoi(port(addr))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// What is refused changes nothing.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	busy, low, otherPort := number(ln.Addr().String()), 80, number(two.HTTPAddr)
	refused(nil, nil, "nothing to change")
	refused(&busy, nil, strconv.Itoa(busy), "in use")
	refused(nil, &low, "80", "1024")
	refused(&otherPort, nil, strconv.Itoa(otherPort), `"two"`)
	ln.Close()
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountPorts, protocol.PortsParams{ID: "nobody", Socks: &busy})

	// One operation and one restart. The other account is not touched.
	ports := freePorts(t, l, 3)
	before := startsOf(l, one.ID)
	if got := set(one.ID, &ports[0], &ports[1]); got.SocksAddr != onLoopback(ports[0]) || got.HTTPAddr != onLoopback(ports[1]) {
		t.Errorf("the answer: %+v", got)
	}
	now := restarted(c, one)
	wantMoved(t, "changed", l, one, now, two)
	if n := startsOf(l, one.ID) - before; n != 1 || c.account(two.ID).PID != two.PID {
		t.Errorf("%d starts, the other account: process %d, was %d", n, c.account(two.ID).PID, two.PID)
	}
	if now.Self.ID != one.Self.ID {
		t.Errorf("the node is %s, was %s", now.Self.ID, one.Self.ID)
	}
	one = now
	if got := set(one.ID, &ports[0], nil); got.PID != one.PID {
		t.Errorf("the same port restarted the account: %+v", got)
	}

	// They change places.
	set(one.ID, &ports[1], &ports[0])
	now = restarted(c, one)
	wantMoved(t, "changed places", l, one, now, two)
	one = now
	if askSOCKS(t, one.SocksAddr, "127.0.0.1:1", nil) == 0 || askHTTP(t, one.HTTPAddr, "GET", "http://127.0.0.1:1/", nil) == 0 {
		t.Error("these are not the proxies that they should be")
	}

	// Back to the first ones, which are in closed_ports for this account.
	firstSocks, firstHTTP := number(first.SocksAddr), number(first.HTTPAddr)
	if code := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPorts, protocol.PortsParams{ID: two.ID, HTTP: &firstHTTP}); !strings.Contains(code, `"one"`) {
		t.Errorf("another account's old port: %s", code)
	}
	set(one.ID, &firstSocks, &firstHTTP)
	now = restarted(c, one)
	wantMoved(t, "back again", l, one, now, two)
	one = now

	// Automatic ports, only because the user asks.
	zero := 0
	set(one.ID, &zero, &zero)
	now = restarted(c, one)
	wantMoved(t, "automatic", l, one, now, two)
	one = now

	// Two clients want the same port for two accounts. One of them gets it.
	errs := make(chan error, 1)
	c2 := connect(t, root)
	go func() {
		errs <- c2.call(protocol.MethodAccountPorts, protocol.PortsParams{ID: two.ID, Socks: &ports[2]}, nil)
	}()
	err = c.call(protocol.MethodAccountPorts, protocol.PortsParams{ID: one.ID, Socks: &ports[2]}, nil)
	if err2 := <-errs; (err == nil) == (err2 == nil) || !strings.Contains(errors.Join(err, err2).Error(), strconv.Itoa(ports[2])) {
		t.Errorf("two accounts and one port: %v and %v", err, err2)
	}

	// Two clients change the same account: one after the other. Both ports
	// are what they asked for, and one tailscaled runs.
	running(c, one.ID)
	more := freePorts(t, l, 2)
	go func() {
		errs <- c2.call(protocol.MethodAccountPorts, protocol.PortsParams{ID: one.ID, Socks: &more[0]}, nil)
	}()
	err = c.call(protocol.MethodAccountPorts, protocol.PortsParams{ID: one.ID, HTTP: &more[1]}, nil)
	if err := errors.Join(err, <-errs); err != nil {
		t.Fatal(err)
	}
	one = c.until("both changes", one.ID, func(a protocol.Account) bool {
		return up(a) && a.SocksAddr == onLoopback(more[0]) && a.HTTPAddr == onLoopback(more[1]) && dials(a.SocksAddr) && dials(a.HTTPAddr)
	})

	// A stopped account does not start.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	before = startsOf(l, one.ID)
	set(one.ID, &firstSocks, nil)
	if got := c.account(one.ID); got.Process != protocol.ProcessStopped || startsOf(l, one.ID) != before || dials(onLoopback(firstSocks)) {
		t.Errorf("a stopped account: %+v", got)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	c.until("the start", one.ID, func(a protocol.Account) bool { return up(a) && dials(onLoopback(firstSocks)) })
}

// The layer crashes between every two steps after the ports were recorded.
// The next one has the new ports and starts the account exactly once.
func TestPortsAfterACrash(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := loggedIn(c, "one", controlURL), loggedIn(c, "two", controlURL)
	for step, when := range []string{
		"after the ports were recorded",
		"after the policies were written",
		"after the old daemon has ended",
		"after its record was deleted",
	} {
		ports := freePorts(t, l, 2)
		l.close(t)
		// What SetPorts does up to this step, with another process's eyes.
		folder := l.s.cfg.Root
		store, err := account.Open(folder)
		if err == nil {
			err = store.SetPorts(one.ID, account.Ports{Socks: ports[0], HTTP: ports[1]}, func(int) error { return nil })
		}
		if err != nil {
			t.Fatal(err)
		}
		if step >= 1 {
			cfg := &supervisor.Config{Root: folder, Accounts: store.List, Closed: store.Closed, Logf: t.Logf}
			err := cfg.UpdateReach()
			cfg.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if step >= 2 {
			kill(t, one.PID)
			for end := time.Now().Add(10 * time.Second); dials(one.HTTPAddr); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("the daemon does not end")
				}
			}
		} else if !dials(one.HTTPAddr) {
			t.Fatalf("%s: this checks nothing, the old daemon has ended", when)
		}
		if step >= 3 {
			if err := os.Remove(filepath.Join(l.s.cfg.Dir(one.ID), "process.json")); err != nil {
				t.Fatal(err)
			}
		}

		l = start(t, root)
		c = connect(t, root)
		now := restarted(c, one)
		if now.SocksAddr != onLoopback(ports[0]) || now.HTTPAddr != onLoopback(ports[1]) {
			t.Errorf("%s: the ports are %s and %s, want %v", when, now.SocksAddr, now.HTTPAddr, ports)
		}
		wantMoved(t, when, l, one, now, two)
		if n := startsOf(l, one.ID); n != 1 {
			t.Errorf("%s: %d starts", when, n)
		}
		if other := c.until("the other account", two.ID, up); other.PID != two.PID {
			t.Errorf("%s: the other account was restarted", when)
		}
		one = now
	}

	// After the last step there is nothing to do.
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	if now := c.until("found", one.ID, up); now.PID != one.PID || startsOf(l, one.ID) != 0 {
		t.Errorf("a finished change was repeated: process %d, was %d", now.PID, one.PID)
	}
}

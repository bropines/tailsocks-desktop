package main

import (
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestDNSBridgeAccount(t *testing.T) {
	one, two := protocol.Account{ID: "a1", Name: "one"}, protocol.Account{ID: "a2", Name: "two"}
	snap := protocol.Snapshot{Accounts: []protocol.Account{one, two}}
	if _, err := dnsBridgeAccount(snap, ""); err == nil {
		t.Error("two accounts and none chosen")
	}
	if got, err := dnsBridgeAccount(snap, "two"); err != nil || got.ID != "a2" {
		t.Errorf("%v %v", got, err)
	}
	snap.DNSBridge = &protocol.DNSBridge{Account: "a2"}
	if got, err := dnsBridgeAccount(snap, ""); err != nil || got.ID != "a2" {
		t.Errorf("the one it has: %v %v", got, err)
	}
	snap.DNSBridge.Account = "gone"
	if _, err := dnsBridgeAccount(snap, ""); err == nil {
		t.Error("an account that is gone is taken")
	}
	snap.Accounts = snap.Accounts[:1]
	if got, err := dnsBridgeAccount(snap, ""); err != nil || got.ID != "a1" {
		t.Errorf("the only one: %v %v", got, err)
	}
}

func TestPrintDNSBridge(t *testing.T) {
	snap := protocol.Snapshot{Accounts: []protocol.Account{{ID: "a1", Name: "work\x1b[2J"}}}
	show := func(v *protocol.DNSBridge) string {
		var b strings.Builder
		printDNSBridge(&b, snap, v)
		return b.String()
	}
	on := &protocol.DNSBridge{On: true, Account: "a1", Address: "127.0.0.1", Port: 1053, State: protocol.DNSBridgeOn,
		Listen: "127.0.0.1:1053", Queries: 5, Failures: 2, Problem: "the account is stopped"}
	out := show(on)
	for _, part := range []string{"listening at 127.0.0.1:1053", "work", "127.0.0.1:1053", "5, 2 of them failed", "the account is stopped"} {
		if !strings.Contains(out, part) {
			t.Errorf("%q is not in:\n%s", part, out)
		}
	}
	if strings.Contains(out, "\x1b") || strings.Contains(out, "Warning") {
		t.Errorf("%q", out)
	}
	on.Outside, on.Address = true, "192.168.1.5"
	if out := show(on); !strings.Contains(out, "no password") {
		t.Errorf("no warning for an address outside:\n%s", out)
	}
	if out := show(&protocol.DNSBridge{On: true, State: protocol.DNSBridgeError, Address: "127.0.0.1", Port: 1053, Problem: "port busy"}); !strings.Contains(out, "not listening") || !strings.Contains(out, "port busy") {
		t.Error(out)
	}
	if out := show(&protocol.DNSBridge{State: "new"}); !strings.Contains(out, "not known (new)") {
		t.Error(out)
	}
	if out := show(nil); !strings.Contains(out, "older") {
		t.Error(out)
	}
}

// The command against the real layer. The account is not logged in, so the
// bridge only has to listen, and to say that it cannot answer.
func TestDNSBridgeCommand(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.add("one", url)
	c.add("two", url)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	p := strconv.Itoa(port)

	c.ok([]string{"dns-bridge"}, "off", "127.0.0.1:1053")
	c.fails(2, []string{"dns-bridge", "status", "--port", p}, "dns-bridge takes")
	c.fails(2, []string{"dns-bridge", "maybe"}, "dns-bridge takes")
	c.fails(2, []string{"dns-bridge", "on"}, "more than one account")
	c.fails(1, []string{"dns-bridge", "on", "--account", "nobody"}, "nobody")
	c.fails(1, []string{"dns-bridge", "on", "--account", "one", "--port", "70000"}, "port")
	c.ok([]string{"dns-bridge", "on", "--account", "one", "--port", p}, "listening at 127.0.0.1:"+p, "one")
	c.ok([]string{"dns-bridge", "status"}, "listening at 127.0.0.1:"+p, "one")
	c.ok([]string{"dns-bridge", "on", "--account", "two"}, "listening at 127.0.0.1:"+p, "two") // the port stays
	// Busy: it says why, and what is saved stays.
	ln, err = net.Listen("tcp", "127.0.0.1:"+p)
	if err == nil {
		c.ok([]string{"dns-bridge", "off"}, "off")
		c.fails(1, []string{"dns-bridge", "on"}, p, "dns-bridge status")
		c.ok([]string{"dns-bridge", "status"}, "not listening", p)
		ln.Close()
	}
	c.ok([]string{"dns-bridge", "on"}, "listening at 127.0.0.1:"+p)
	c.ok([]string{"dns-bridge", "off"}, "off", p)
}

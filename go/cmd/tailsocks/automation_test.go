package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

func TestToggleAndRestart(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.fails(exitNotRunning, []string{"toggle", "one"}, "TailSocks is off")
	id := c.add("one", url)

	// A user's stop is final.
	c.fails(exitFailed, []string{"restart", "one"}, "stopped", "tailsocks start "+id)
	if a := c.account(id); a.Process != protocol.ProcessStopped {
		t.Fatalf("a restart has started it: %s", a.Process)
	}
	c.ok([]string{"toggle", "one"}, "one: needs login")
	before := c.account(id)
	c.ok([]string{"restart", "one"}, "one: needs login")
	after := c.account(id)
	if after.Process != protocol.ProcessRunning || after.PID == before.PID || after.SocksAddr != before.SocksAddr {
		t.Errorf("after the restart: %+v, before: %+v", after, before)
	}
	c.ok([]string{"toggle", "one"}, "one: stopped")

	// With TailSocks off, toggle does not guess and starts nothing.
	c.ok([]string{"start", "one"})
	c.ok([]string{"shutdown"})
	c.fails(exitNotRunning, []string{"toggle", "one"}, "TailSocks is off")
	c.fails(exitNotRunning, []string{"status"}, "TailSocks is off")
	c.ok([]string{"stop", "one"}, "one: stopped")
}

// Ctrl+C between the two steps may not leave the account stopped.
func TestRestartGoesOnAfterCtrlC(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	id := c.add("one", url)
	c.ok([]string{"start", "one"})
	before := c.account(id)
	conn, err := client.Connect(t.Context(), client.Options{Root: c.o.Root, Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a := &app{ctx: ctx, out: &bytes.Buffer{}, errOut: &bytes.Buffer{}, opt: c.o}
	if err := a.stopAndStart(conn, before); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := c.run("", "restart", "one"); code != 0 {
		t.Fatalf("%d: %s%s", code, out, errOut) // it runs, or this would refuse it
	}
	if now := c.account(id); now.PID == before.PID || now.Process != protocol.ProcessRunning {
		t.Errorf("%+v", now)
	}
}

func TestNoSuggestion(t *testing.T) {
	for status, want := range map[string]string{
		protocol.SuggestNone: "recommends none", protocol.SuggestNotReady: "try again later",
		protocol.SuggestUnavailable: "cannot recommend", "new": `"new"`, "": "no recommendation",
	} {
		if got := noSuggestion(status); !strings.Contains(got, want) {
			t.Errorf("%q: %q", status, got)
		}
	}
}

func TestBestExitNodeAndTailnetDNS(t *testing.T) {
	ctl, url := layertest.Control(t)
	c := newCLI(t)
	id := c.add("one", url)
	c.fails(exitFailed, []string{"tailnet-dns", "one"}, "stopped")
	c.ok([]string{"start", "one"})
	c.fails(exitFailed, []string{"tailnet-dns", "one", "off"})
	c.ok([]string{"login", "one"}, "connected")

	c.ok([]string{"tailnet-dns", "one"}, "tailnet-dns on")
	c.ok([]string{"tailnet-dns", "one", "off"}, "tailnet-dns off")
	if a := c.account(id); a.Prefs == nil || !a.Prefs.TailnetDNSOff {
		t.Errorf("after off: %+v", a.Prefs)
	}
	c.ok([]string{"tailnet-dns", "one", "on"}, "tailnet-dns on")
	c.fails(exitUsage, []string{"tailnet-dns", "one", "maybe"}, "on")

	// Only offered, not recommended: nothing changes.
	addExit := func(name string, recommended bool) string {
		t.Helper()
		ctl.AddFakeNode()
		for _, n := range ctl.AllNodes() {
			if n.Name == "" {
				n = n.Clone()
				n.Name, n.Online = name, new(true)
				n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux"}).View()
				n.AllowedIPs = append(n.AllowedIPs, tsaddr.AllIPv4(), tsaddr.AllIPv6())
				if recommended {
					n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux", Location: &tailcfg.Location{Country: "Germany", City: "Berlin"}}).View()
					ctl.SetNodeCapMap(n.Key, tailcfg.NodeCapMap{nodecap.SuggestExitNode: nil})
				}
				ctl.UpdateNode(n)
				return string(n.StableID)
			}
		}
		t.Fatal("no node was added")
		return ""
	}
	plain := addExit("plain.example.ts.net.", false)
	waitPeers(t, c, id, 1)
	c.ok([]string{"exit-node", "one", plain}, "plain")
	// Until the relays are measured, the reason is another one. Nothing may
	// change either way.
	if code, _, errOut := c.run("", "exit-node", "one", "best"); code != exitFailed || !strings.Contains(errOut, "not changed") {
		t.Errorf("without a recommendation: %d, %s", code, errOut)
	}
	if got := c.account(id).ExitNode; got != plain {
		t.Errorf("without a recommendation it chose %q", got)
	}

	best := addExit("berlin.example.ts.net.", true)
	waitPeers(t, c, id, 2)
	for end := time.Now().Add(40 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		code, out, errOut := c.run("", "exit-node", "one", "best")
		if code == 0 && strings.Contains(out, "berlin.example.ts.net") {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%d: %s%s", code, out, errOut)
		}
	}
	if got := c.account(id).ExitNode; got != best {
		t.Errorf("the exit node is %q, want %q", got, best)
	}
}

// The account stays stopped, so nothing runs as ByeDPI here.
func TestByeDPICommand(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.fails(exitNotRunning, []string{"byedpi", "one", "on"}, "TailSocks is off")
	id := c.add("one", url)
	c.ok([]string{"byedpi", "one"}, "byedpi:", "off", "the built-in ones")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := client.Connect(t.Context(), client.Options{Root: c.o.Root, Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Call(t.Context(), protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: id, Program: &exe}, nil); err != nil {
		t.Fatal(err)
	}

	// It says what would run, also with other flags, and changes nothing.
	for _, args := range [][]string{{"byedpi", "one", "on"}, {"byedpi", "one", "on", "--flags", "-d1"}} {
		code, out, errOut := c.run("", args...)
		if code != exitUsage || !strings.Contains(out, clean(exe)) || !strings.Contains(out, "does not know or check") ||
			!strings.Contains(out, "without a password") || !strings.Contains(errOut, "--yes") {
			t.Errorf("%q: %d, %s%s", args, code, out, errOut)
		}
	}
	if o := c.account(id).Options; o.ByeDPI || o.ByeDPIFlags != "" {
		t.Fatalf("it was changed without --yes: %+v", o)
	}
	c.ok([]string{"byedpi", "one", "--flags", "-s1 -d3+s"}, "-s1 -d3+s")
	c.ok([]string{"byedpi", "one", "on", "--yes"}, "byedpi:", "on")
	a := c.account(id)
	if !a.Options.ByeDPI || a.Options.ByeDPIProgram != exe || a.Options.ByeDPIFlags != "-s1 -d3+s" || a.Process != protocol.ProcessStopped {
		t.Errorf("after on: %+v, %s", a.Options, a.Process)
	}
	c.ok([]string{"byedpi", "one", "off", "--flags", ""}, "off", "the built-in ones")
	if o := c.account(id).Options; o.ByeDPI || o.ByeDPIFlags != "" || o.ByeDPIProgram != exe {
		t.Errorf("after off: %+v", o)
	}
}

func TestByeDPIRows(t *testing.T) {
	acc := protocol.Account{ByeDPI: &protocol.ByeDPI{State: "new", BuiltIn: true, Ignored: []string{"-x"}, Problem: "why"}}
	acc.Options.ByeDPIFlags = "-x"
	got := table(byedpiRows(acc))
	for _, want := range []string{"not known", "built-in", "not used:", "-x", "problem:", "why"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

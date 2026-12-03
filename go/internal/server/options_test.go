package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// blocked asks for a site through the account's HTTP proxy and says whether
// the kill switch has refused it. With the switch on the request never leaves
// tailscaled, so call it only then.
func blocked(t *testing.T, l *layer, a protocol.Account) bool {
	t.Helper()
	proxy := &url.URL{Scheme: "http", Host: a.HTTPAddr}
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	r, err := c.Get("http://192.0.2.1/") // an address for documentation, nobody has it
	if err != nil {
		t.Fatalf("the proxy does not answer: %v", err)
	}
	r.Body.Close()
	log := filepath.Join(l.s.cfg.Dir(a.ID), "logs", "tailscaled.log")
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "exit node kill switch: blocking") {
			return r.StatusCode == http.StatusBadGateway
		}
	}
	return false
}

func TestOptions(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := c.add("one", controlURL), c.add("two", controlURL)
	c.start(one.ID)
	c.start(two.ID)
	for _, a := range []protocol.Account{one, two} {
		c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	}
	a1 := c.until("one is up", one.ID, up)
	a2 := c.until("two is up", two.ID, up)
	gone := "nMissing9CNTRL"
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one.ID, ExitNode: &gone}, nil)
	c.until("the exit node", one.ID, func(a protocol.Account) bool { return a.ExitNode == gone })

	// A change restarts only this account's daemon, and it is the same node.
	on, off := true, false
	set := func(p protocol.OptionsParams) { c.t.Helper(); c.must(protocol.MethodAccountOptions, p, nil) }
	set(protocol.OptionsParams{ID: one.ID, KillSwitch: &on})
	b1 := c.until("one has a new process", one.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessRunning && a.PID != a1.PID && a.ExitNode == gone && a.Options.KillSwitch
	})
	if b := c.until("two", two.ID, func(protocol.Account) bool { return true }); b.PID != a2.PID || b.Options.KillSwitch {
		t.Errorf("the change touched the other account: %+v", b)
	}
	if b1.SocksAddr != a1.SocksAddr || b1.HTTPAddr != a1.HTTPAddr {
		t.Errorf("the proxy addresses changed: %+v, were %+v", b1, a1)
	}
	if !blocked(t, l, b1) {
		t.Error("the kill switch is on, but it has not refused a request")
	}

	// The same value restarts nothing.
	set(protocol.OptionsParams{ID: one.ID, KillSwitch: &on})
	if b := c.until("one", one.ID, func(protocol.Account) bool { return true }); b.PID != b1.PID {
		t.Errorf("a change that changes nothing restarted the daemon: %d, was %d", b.PID, b1.PID)
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountOptions, protocol.OptionsParams{ID: "none", KillSwitch: &on})

	// A layer that dies between recording and restarting leaves a daemon with
	// the old options. The next layer must not take it for a right one.
	l.close(t)
	if err := l.s.store.SetOptions(one.ID, account.Options{KillSwitch: true, KillSwitchCGNAT: true}); err != nil {
		t.Fatal(err)
	}
	l = start(t, root)
	c = connect(t, root)
	d1 := c.until("a daemon with the recorded options", one.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessRunning && a.ExitNode == gone
	})
	if d1.PID == b1.PID || !d1.Options.KillSwitchCGNAT {
		t.Errorf("the daemon with the old options goes on: %+v, was %d", d1, b1.PID)
	}
	if d2 := c.until("two is found again", two.ID, up); d2.PID != a2.PID {
		t.Errorf("a daemon with the right options was restarted: %d, was %d", d2.PID, a2.PID)
	}

	// Stopped, it is only recorded, and it survives the next start.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, KillSwitchCGNAT: &off}, nil)
	s1 := c.until("the new options", one.ID, func(a protocol.Account) bool { return !a.Options.KillSwitchCGNAT })
	if s1.Process != protocol.ProcessStopped || !s1.Options.KillSwitch {
		t.Errorf("a stopped account: %+v", s1)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil)
	e1 := c.until("one runs again", one.ID, func(a protocol.Account) bool { return a.Process == protocol.ProcessRunning })
	l.close(t)
	start(t, root)
	if f1 := connect(t, root).until("found with the right options", one.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessRunning
	}); f1.PID != e1.PID {
		t.Errorf("the daemon was restarted without a reason: %d, was %d", f1.PID, e1.PID)
	}

	// LAN wrong-password pause is on by default and can be toggled in Options.
	if f1 := connect(t, root).until("lan delay defaults on", one.ID, func(protocol.Account) bool { return true }); f1.Options.LANAuthDelayOff {
		t.Fatalf("LANAuthDelayOff = true by default: %+v", f1.Options)
	}
	c = connect(t, root)
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, LANAuthDelayOff: &on}, nil)
	if g1 := c.until("lan delay off stored", one.ID, func(a protocol.Account) bool { return a.Options.LANAuthDelayOff }); !g1.Options.LANAuthDelayOff {
		t.Fatalf("LANAuthDelayOff was not saved: %+v", g1.Options)
	}
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: one.ID, LANAuthDelayOff: &off}, nil)
	if g2 := c.until("lan delay restored", one.ID, func(a protocol.Account) bool { return !a.Options.LANAuthDelayOff }); g2.Options.LANAuthDelayOff {
		t.Fatalf("LANAuthDelayOff stayed true: %+v", g2.Options)
	}
}

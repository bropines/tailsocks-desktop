package server

import (
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
)

// The tailnet's DNS really is what 100.100.100.100 asks, and only with the
// setting. Its names inside the tailnet do not depend on it.
func TestTailnetDNSAndLAN(t *testing.T) {
	dns := newDNS(t, dnsmessage.RCodeSuccess)
	ctl, controlURL := localControl(t)
	ctl.DNSConfig = tailnetDNS(dns)
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("a", controlURL)
	// No fallback may answer instead, or ask anyone outside this computer.
	off, on := true, true
	c.control(protocol.ControlParams{ID: a.ID, DNSRescueOff: &off})
	c.start(a.ID)
	a = c.login(a.ID)
	if a.Prefs == nil || *a.Prefs != (protocol.Prefs{Hostname: a.Prefs.Hostname}) {
		t.Fatalf("not the defaults: %+v", a.Prefs)
	}
	askTailscaled(t, a, "site.invalid.")
	asked := dns.asked.Load()
	if asked == 0 {
		t.Fatal("the tailnet's DNS was not asked")
	}

	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: a.ID, ExitNodeLAN: &on, TailnetDNSOff: &off}, nil)
	b := c.until("the new settings", a.ID, func(b protocol.Account) bool {
		return b.Prefs != nil && b.Prefs.ExitNodeLAN && b.Prefs.TailnetDNSOff
	})
	if b.PID != a.PID {
		t.Errorf("tailscaled was restarted: %d, was %d", b.PID, a.PID)
	}
	if m := askTailscaled(t, b, "other.invalid."); m.RCode == dnsmessage.RCodeSuccess {
		t.Errorf("without the tailnet's DNS: %v", m.GoString())
	}
	if m := askTailscaled(t, b, "nas.test.ts.net."); len(m.Answers) != 1 {
		t.Errorf("a name in the tailnet: %v", m.GoString())
	}
	// askTailscaled uses TCP, so forwarder.send races UDP and TCP with no
	// delay; the losing leg of "site.invalid." can still reach the server
	// after asked was read.
	for _, name := range dns.since(int(asked)) {
		if name != "site.invalid." {
			t.Errorf("without the tailnet's DNS: it was asked for %q", name)
		} else {
			t.Log("a late question from before")
		}
	}

	// They survive a crash, and can be taken back.
	kill(t, b.PID)
	d := c.until("after the crash", a.ID, func(d protocol.Account) bool {
		return up(d) && d.PID != b.PID && d.Prefs != nil && d.Prefs.ExitNodeLAN && d.Prefs.TailnetDNSOff
	})
	no := false
	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: a.ID, ExitNodeLAN: &no, TailnetDNSOff: &no}, nil)
	d = c.until("taken back", a.ID, func(d protocol.Account) bool {
		return up(d) && !d.Prefs.ExitNodeLAN && !d.Prefs.TailnetDNSOff
	})
	before := dns.asked.Load()
	askTailscaled(t, d, "third.invalid.")
	if !slices.Contains(dns.since(int(before)), "third.invalid.") {
		t.Error("the tailnet's DNS is on again, but it was not asked")
	}
}

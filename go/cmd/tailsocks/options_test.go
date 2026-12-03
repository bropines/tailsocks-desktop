package main

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestWantedSwitch(t *testing.T) {
	for text, want := range map[string]bool{"on": true, "off": false} {
		if got, err := wantedSwitch(text); err != nil || got == nil || *got != want {
			t.Errorf("%q: %v, %v", text, got, err)
		}
	}
	if got, err := wantedSwitch(""); got != nil || err != nil {
		t.Errorf("not given: %v, %v", got, err)
	}
	for _, text := range []string{"yes", "1", "ON"} {
		if _, err := wantedSwitch(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestOptions(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.fails(exitNotRunning, []string{"options"}, "TailSocks is off")
	c.fails(exitUsage, []string{"options", "--taildrop-watch", "maybe"}, "on")
	id := c.add("one", url)
	c.ok([]string{"options", "one"}, "search-domains:", "only matters with the kill switch", "taildrop-watch:", "off")

	// A stopped account stays stopped, and only the given option changes.
	c.ok([]string{"options", "one", "--search-domains", "on"}, "search-domains:", "on (")
	if a := c.account(id); !a.Options.KillSwitchSearch || a.Options.TaildropWatch || a.Process != protocol.ProcessStopped {
		t.Errorf("after the first change: %+v", a)
	}
	// One that runs is restarted, but only for a change.
	c.ok([]string{"start", "one"})
	before := c.account(id)
	c.ok([]string{"options", "--search-domains", "on"})
	if a := c.account(id); a.PID != before.PID {
		t.Error("it was restarted without a change")
	}
	c.ok([]string{"options", "--taildrop-watch", "on"}, "one: ")
	if a := c.account(id); !a.Options.TaildropWatch || a.Process != protocol.ProcessRunning || a.PID == before.PID {
		t.Errorf("after the second change: %+v", a)
	}

	// The DoH server for the proxies' names; "tailscale" removes it.
	c.fails(exitFailed, []string{"options", "one", "--proxy-doh", "dns.example/dns-query"}, "https://")
	doh := "https://dns.example/dns-query"
	c.ok([]string{"options", "one", "--proxy-doh", doh}, "proxy-doh:", doh)
	if a := c.account(id); a.Options.ProxyDoH != doh {
		t.Errorf("the DoH server: %+v", a.Options)
	}
	c.ok([]string{"options", "one", "--proxy-doh", "tailscale"}, "proxy-doh:", "tailscale (")
	if a := c.account(id); a.Options.ProxyDoH != "" {
		t.Errorf("back to tailscaled's DNS: %+v", a.Options)
	}
}

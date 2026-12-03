package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestLANAddresses(t *testing.T) {
	home := protocol.LANAddress{Interface: "Wi-Fi", Address: "192.168.1.5"}
	six := protocol.LANAddress{Interface: "Wi-Fi", Address: "fd12::5"}
	offers := []protocol.LANOffer{{LANAddress: home, Kind: protocol.LANPhysical}, {LANAddress: six}}
	if got, err := lanAddresses("fd12::5, 192.168.1.5,fd12::5", offers); err != nil || !slices.Equal(got, []protocol.LANAddress{six, home}) {
		t.Errorf("got %v, %v", got, err)
	}
	for _, text := range []string{"", "0.0.0.0", "192.168.1.6", "Wi-Fi", "192.168.1.5,", "192.168.1.5 fd12::5"} {
		if got, err := lanAddresses(text, offers); err == nil {
			t.Errorf("%q opens %v", text, got)
		}
	}
}

// What is not certainly open is never called open.
func TestPrintLAN(t *testing.T) {
	at := protocol.LANAddress{Interface: "Wi-Fi\x1b[2J", Address: "192.168.1.5"}
	acc := protocol.Account{Name: "one", SocksAddr: "127.0.0.1:1080", HTTPAddr: "127.0.0.1:1081"}
	show := func(s protocol.LANState) string {
		s.LANAddress = at
		acc.LAN = &protocol.LAN{Addresses: []protocol.LANState{s}, ThisComputer: true, Problem: "the problem"}
		var b strings.Builder
		printLAN(&b, acc, nil)
		return b.String()
	}
	out := show(protocol.LANState{State: protocol.LANOpen})
	for _, part := range []string{"192.168.1.5", "1080", "1081", "open, with the password", "--return): off", "--this-computer): on", "the problem"} {
		if !strings.Contains(out, part) {
			t.Errorf("%q is not in:\n%s", part, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("a control character: %q", out)
	}
	for _, s := range []protocol.LANState{
		{State: protocol.LANUnknown}, {State: "something new"}, {},
		{State: protocol.LANClosed, Why: protocol.LANWhyRestarted}, {State: protocol.LANClosed, Why: "new", Reason: "the reason"},
	} {
		if out := show(s); strings.Contains(out, "open, with") || s.Reason != "" && !strings.Contains(out, s.Reason) {
			t.Errorf("%+v:\n%s", s, out)
		}
	}
	for s, want := range map[protocol.LANState]bool{
		{State: protocol.LANUnknown}:                          true,
		{State: protocol.LANClosed, Why: "starting"}:          true,
		{State: protocol.LANClosed, Why: protocol.LANWhyPort}: false,
		{State: protocol.LANOpen}:                             false,
	} {
		if got := lanUnclear(s); got != want {
			t.Errorf("%+v: unclear %v", s, got)
		}
	}
	acc.LAN = nil
	var b strings.Builder
	printLAN(&b, acc, nil)
	if !strings.Contains(b.String(), "not known") || strings.Contains(b.String(), "are not open") {
		t.Errorf("an older layer: %s", b.String())
	}
	b.Reset()
	acc.LANKnown = true
	printLAN(&b, acc, []protocol.LANOffer{})
	if !strings.Contains(b.String(), "not open to the local network") || !strings.Contains(b.String(), "none can be opened") {
		t.Errorf("off: %s", b.String())
	}
}

// Whatever will apply to the opened addresses is named, also if it was turned
// on before, and if it is not known.
func TestLANRisks(t *testing.T) {
	const computer, reopens = "all programs of this", "open by themselves"
	yes, no := true, false
	opens := protocol.LANParams{Addresses: &[]protocol.LANAddress{{Interface: "Wi-Fi", Address: "192.168.1.5"}}}
	known := protocol.Account{Name: "one", LANKnown: true}
	with := func(l protocol.LAN) protocol.Account {
		acc := known
		acc.LAN = &l
		return acc
	}
	both := with(protocol.LAN{Return: true, ThisComputer: true})
	for name, tt := range map[string]struct {
		acc               protocol.Account
		p                 protocol.LANParams
		computer, reopens bool
		word              string
	}{
		"neither":          {known, opens, false, false, "192.168.1.5"},
		"neither, again":   {with(protocol.LAN{}), opens, false, false, "needs the password"},
		"access":           {with(protocol.LAN{ThisComputer: true}), opens, true, false, "--this-computer is on and stays on"},
		"reopening":        {with(protocol.LAN{Return: true}), opens, false, true, "--return is on and stays on"},
		"both":             {both, opens, true, true, "stays on"},
		"an older layer":   {protocol.Account{Name: "one", Settings: &protocol.Settings{}}, opens, true, true, "It is not known"},
		"turn one on":      {known, protocol.LANParams{Return: &yes}, false, true, ""},
		"turn the rest on": {known, protocol.LANParams{ThisComputer: &yes}, true, false, ""},
	} {
		got := lanRisks(tt.acc, tt.p)
		if got == "" || strings.Contains(got, computer) != tt.computer || strings.Contains(got, reopens) != tt.reopens || !strings.Contains(got, tt.word) {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	for _, p := range []protocol.LANParams{
		{Close: []string{"192.168.1.5"}}, {Addresses: &[]protocol.LANAddress{}}, {Return: &no}, {ThisComputer: &no},
	} {
		if got := lanRisks(both, p); got != "" {
			t.Errorf("%+v needs no --yes:\n%s", p, got)
		}
	}
}

// With the real layer. Nothing is opened here: there is no password.
func TestLAN(t *testing.T) {
	_, url := layertest.Control(t)
	c := newCLI(t)
	c.fails(exitNotRunning, []string{"lan"}, "TailSocks is off")
	c.fails(exitUsage, []string{"lan", "--open", "192.168.1.5", "--close"}, "lan takes one of")
	c.fails(exitUsage, []string{"lan", "--close", "--return", "on"}, "lan takes one of")
	c.fails(exitUsage, []string{"lan", "--close-address", "192.168.1.5", "--open", "192.168.1.5"}, "lan takes one of")
	c.fails(exitUsage, []string{"lan", "--return", "maybe"}, "on")
	id := c.add("one", url)
	c.ok([]string{"lan", "one"}, "not open to the local network")
	c.fails(exitFailed, []string{"lan", "one", "--open", "0.0.0.0", "--yes"}, "cannot be opened now")
	c.fails(exitUsage, []string{"lan", "one", "--this-computer", "on"}, "--yes is missing")
	c.fails(exitUsage, []string{"lan", "one", "--return", "on"}, "--yes is missing")
	c.fails(exitFailed, []string{"lan", "one", "--return", "on", "--yes"}, "not open to the local network")
	for _, yes := range [][]string{nil, {"--yes"}} {
		if _, out, _ := c.run("", append([]string{"lan", "one", "--return", "on"}, yes...)...); !strings.Contains(out, "open by themselves") {
			t.Errorf("%q does not say what opens:\n%s", yes, out)
		}
	}
	c.fails(exitFailed, []string{"lan", "one", "--close-address", "x"}, "is not an address")
	c.ok([]string{"lan", "one", "--close-address", "192.168.1.5, fd12::5"}, "not open to the local network")
	c.ok([]string{"lan", "one", "--close"}, "not open to the local network") // needs no --yes
	if a := c.account(id); a.LAN != nil {
		t.Errorf("after all this: %+v", a.LAN)
	}
}

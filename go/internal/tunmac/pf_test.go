//go:build !windows

package tunmac

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newPF(t *testing.T) (*PF, *mac) {
	m := newMac()
	return NewPF(m, t.TempDir(), m.Boot), m
}

func state(t *testing.T, p *PF) BlockState {
	t.Helper()
	st, err := p.State()
	ok(t, err)
	return st
}

func TestRules(t *testing.T) {
	closed, open := ruleLines("utun842", 842842, false), ruleLines("utun842", 842842, true)
	for name, rules := range map[string][]string{"closed": closed, "with the LAN": open} {
		if rules[0] != "pass out quick on lo0 all" || rules[1] != "pass out quick on utun842 all" {
			t.Errorf("%s: the first rules are %q", name, rules[:2])
		}
		if last := rules[len(rules)-1]; last != "block drop out quick all" {
			t.Errorf("%s: the last rule does not block everything else: %q", name, last)
		}
		for n, rule := range rules {
			// A rule without "quick" could be overruled by a later rule of
			// another program. A list would become several rules in pf, and
			// the labels could not be counted any more.
			if !strings.Contains(rule, " out quick ") || strings.ContainsAny(rule, "{}$<>") {
				t.Errorf("%s: rule %d: %q", name, n+1, rule)
			}
			// Nothing may be let in or out by a rule that an ordinary user's
			// program matches at will.
			if strings.HasPrefix(rule, "pass") && strings.Contains(rule, "proto tcp") && !strings.Contains(rule, "user 0 group 842842") {
				t.Errorf("%s: rule %d lets any program's TCP out: %q", name, n+1, rule)
			}
		}
		// On macOS every user may bind a port below 1024, so a port is no
		// proof of anything: no rule may let UDP out to any address because
		// of its ports alone.
		for n, rule := range rules {
			if strings.HasPrefix(rule, "pass") && strings.Contains(rule, "proto udp") && !strings.Contains(rule, "user 0 group 842842") &&
				!strings.Contains(rule, " to 255.255.255.255 port 67") && !strings.Contains(rule, " to ff02::1:2 port 547") {
				t.Errorf("%s: rule %d lets any program's UDP out of the local network: %q", name, n+1, rule)
			}
		}
		if !slices.Contains(rules, "pass out quick proto udp all user 0 group 842842") {
			t.Errorf("%s: tailscaled's own UDP is not let out", name)
		}
		if slices.Contains(rules, "pass out quick proto udp all user 0") || slices.ContainsFunc(rules, func(r string) bool {
			return strings.HasSuffix(r, " user 0")
		}) {
			t.Errorf("%s: every program of root is let out", name)
		}
	}
	if slices.ContainsFunc(closed, func(r string) bool { return strings.Contains(r, "192.168") || strings.Contains(r, "fe80") }) {
		t.Error("the local network is open without being asked for")
	}
	// No DNS past the tunnel: right after loopback and the tunnel, so before
	// tailscaled's own sockets and the local network. tailscaled's resolver
	// answers other programs.
	noDNS := []string{
		"block drop out quick proto tcp from any to any port 53",
		"block drop out quick proto udp from any to any port 53",
		"block drop out quick proto tcp from any to any port 853",
		"block drop out quick proto udp from any to any port 853",
	}
	for name, rules := range map[string][]string{"closed": closed, "with the LAN": open} {
		if !slices.Equal(rules[2:6], noDNS) {
			t.Errorf("%s: after the tunnel come %q, want %q", name, rules[2:6], noDNS)
		}
		// Next, nothing with the tunnel's address leaves without it: before
		// the rules for tailscaled's group and the local network.
		stray := []string{"block drop out quick inet from (utun842) to any", "block drop out quick inet6 from (utun842) to any"}
		if !slices.Equal(rules[6:8], stray) || rules[8] != "pass out quick proto tcp all user 0 group 842842" {
			t.Errorf("%s: after DNS come %q, want %q and then tailscaled's group", name, rules[6:9], stray)
		}
	}
	if !slices.Contains(open, "pass out quick inet from any to 10.0.0.0/8") || !slices.Contains(open, "pass out quick inet6 from any to fe80::/10") {
		t.Error("the local network is closed though it was asked for")
	}
	if len(open) != len(closed)+6 {
		t.Errorf("%d rules with the local network, %d without", len(open), len(closed))
	}

	a, b := newRuleset("utun842", 842842, false), newRuleset("utun842", 842842, true)
	if len(a.labels) != len(closed) || strings.Count(a.text, "\n") != len(closed)+1 {
		t.Errorf("%d labels and this text for %d rules:\n%s", len(a.labels), len(closed), a.text)
	}
	for _, line := range strings.Split(strings.TrimSpace(a.text), "\n")[1:] {
		pass := strings.HasPrefix(line, "pass ")
		if pass != strings.Contains(line, " no state label \"") || !strings.Contains(line, " label \""+labelPrefix) {
			t.Errorf("a rule that keeps state, or one without a label: %s", line)
		}
	}
	printed := func(r ruleset) []string { return strings.Split(strings.TrimSpace(r.text), "\n")[1:] }
	if !a.matches(strings.Join(printed(a), "\n")) || !a.matches("\n"+strings.Join(printed(a), "\n")+"\n\n") {
		t.Error("the rules do not match themselves")
	}
	lines := printed(a)
	for name, changed := range map[string][]string{
		"nothing":             nil,
		"the other kind":      printed(b),
		"the last one gone":   lines[:len(lines)-1],
		"the first one gone":  lines[1:],
		"one more":            append(slices.Clone(lines), "pass out quick all"),
		"one more with ours":  append(slices.Clone(lines), lines[0]),
		"another order":       append([]string{lines[1], lines[0]}, lines[2:]...),
		"a rule put in front": append([]string{"pass out quick all"}, lines...),
		"another tunnel":      printed(newRuleset("utun7", 842842, false)),
		"another group":       printed(newRuleset("utun842", 0, false)),
	} {
		if a.matches(strings.Join(changed, "\n")) {
			t.Errorf("%s: changed rules count as ours", name)
		}
	}
}

func TestInstallAndRemove(t *testing.T) {
	p, m := newPF(t)
	if st := state(t, p); st.On() || !st.Empty || !st.Referenced || st.Enabled {
		t.Fatalf("before: %+v", st)
	}
	ok(t, p.Install(false))
	if got := m.took(); got != "load, enable" { // the rules first: pf may be enabled already
		t.Errorf("calls: %s", got)
	}
	if st := state(t, p); !st.On() || st.LAN || st.Empty {
		t.Fatalf("after Install: %+v", st)
	}
	b, err := os.ReadFile(filepath.Join(p.dir, tokenFile))
	if err != nil || string(b) != `{"token":"1001","boot":"boot-1"}` {
		t.Errorf("the token file: %s, %v", b, err)
	}
	if fi, err := os.Stat(filepath.Join(p.dir, tokenFile)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the token file: %v, %v", fi, err)
	}
	// Again, and the other kind: no second reference is taken.
	ok(t, p.Install(false))
	ok(t, p.Install(true))
	if got := m.took(); got != "load, load with the LAN" {
		t.Errorf("calls: %s", got)
	}
	if st := state(t, p); !st.On() || !st.LAN {
		t.Fatalf("with the LAN: %+v", st)
	}
	ok(t, p.Remove())
	if got := m.took(); got != "unload, release" {
		t.Errorf("calls: %s", got)
	}
	if st := state(t, p); st.On() || !st.Empty || st.Enabled {
		t.Fatalf("after Remove: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(p.dir, tokenFile)); err == nil {
		t.Error("the token file stayed")
	}
	// Remove on a Mac that never had the block, as at every start of the
	// service: nothing fails though the anchor is not there.
	ok(t, p.Remove())
	if got := m.took(); got != "unload" {
		t.Errorf("calls: %s", got)
	}
	onlyOurs(t, m)
}

// What other programs do to pf, and what is ours to repair.
func TestOtherPrograms(t *testing.T) {
	t.Run("another program has pf enabled too", func(t *testing.T) {
		p, m := newPF(t)
		m.enabled, m.tokens = true, []string{"777"}
		ok(t, p.Install(false))
		ok(t, p.Remove())
		if !m.enabled || !slices.Equal(m.tokens, []string{"777"}) {
			t.Errorf("the other program's reference: enabled %v, tokens %q", m.enabled, m.tokens)
		}
		onlyOurs(t, m)
	})
	t.Run("the main ruleset is replaced", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		m.main = "block drop all\npass out quick on en0 all flags S/SA keep state\n"
		if st := state(t, p); st.On() || st.Referenced || !st.Rules {
			t.Errorf("state %+v", st)
		}
		err := p.Install(false)
		if err == nil || !strings.Contains(err.Error(), "main rules of pf") {
			t.Fatalf("Install: %v", err)
		}
		if m.main == appleMain || m.anchor == "" {
			t.Error("the other program's rules were replaced, or ours were dropped")
		}
		// Apple's own reload brings the reference back, and ours are still there.
		m.main = appleMain
		if st := state(t, p); !st.On() {
			t.Errorf("after the main ruleset came back: %+v", st)
		}
		onlyOurs(t, m)
	})
	t.Run("rules before ours", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		m.main = "scrub-anchor \"com.apple/*\" all fragment reassemble\npass out quick on en0 all\nanchor \"vpn\" all\n" + "anchor \"com.apple/*\" all\n"
		st := state(t, p)
		if st.On() || !st.InPlace() || !slices.Equal(st.Before, []string{"pass out quick on en0 all", `anchor "vpn" all`}) {
			t.Errorf("state %+v", st)
		}
		// Which of them lets traffic out is not guessed: also one that only
		// blocks makes the block "not known".
		err := p.Install(false)
		if err == nil || !strings.Contains(err.Error(), "come before ours") || !strings.Contains(err.Error(), "pass out quick on en0 all") || !strings.Contains(err.Error(), `anchor "vpn" all`) {
			t.Errorf("Install: %v", err)
		}
		m.main = "block drop in all\n" + appleMain
		if st := state(t, p); st.On() || st.Shadowed() == nil {
			t.Errorf("a rule before ours was taken for harmless: %+v", st)
		}
		if m.anchor == "" || !strings.Contains(m.main, "block drop in all") {
			t.Error("our rules were dropped, or the other program's were changed")
		}
		// CONTROL: Apple's own rules before ours only change packets.
		m.main = appleMain
		ok(t, p.Install(false))
		if st := state(t, p); !st.On() || st.Shadowed() != nil {
			t.Errorf("Apple's main ruleset: %+v", st)
		}
		onlyOurs(t, m)
	})
	t.Run("an anchor before ours", func(t *testing.T) {
		p, m := newPF(t)
		// CONTROL: Apple's own, and others that come after ours.
		m.others = []string{"000.TailSocks2", "001", "A", "zz"}
		ok(t, p.Install(false))
		if st := state(t, p); !st.On() {
			t.Errorf("anchors after ours count as before it: %+v", st)
		}
		m.others = append(m.others, "000.A", "!first")
		st := state(t, p)
		if st.On() || !st.InPlace() || !slices.Equal(st.Before, []string{`anchor "com.apple/!first"`, `anchor "com.apple/000.A"`}) {
			t.Errorf("state %+v", st)
		}
		if err := p.Install(false); err == nil || !strings.Contains(err.Error(), "com.apple/000.A") {
			t.Errorf("Install: %v", err)
		}
		// The list is not what we think it is.
		m.others, m.noList = nil, true
		if st, err := p.State(); err == nil {
			t.Errorf("a list without our anchor counts as known: %+v", st)
		}
		for _, cmd := range m.commands {
			if strings.Contains(cmd, "000.A") || strings.Contains(cmd, "*") {
				t.Errorf("the rules of another program's anchor were read: pfctl %s", cmd)
			}
		}
		onlyOurs(t, m)
	})
	t.Run("pf skips an interface", func(t *testing.T) {
		p, m := newPF(t)
		// CONTROL: our rules let out everything there anyway.
		m.skip = []string{"lo0", TunName}
		ok(t, p.Install(false))
		if st := state(t, p); !st.On() {
			t.Errorf("state %+v", st)
		}
		for _, name := range []string{"en0", "utun100", "ALL"} {
			m.skip = []string{"lo0", name}
			st := state(t, p)
			if st.On() || !st.InPlace() || !slices.Equal(st.Before, []string{"set skip on " + name}) {
				t.Errorf("%s: state %+v", name, st)
			}
			if err := p.Install(false); err == nil || !strings.Contains(err.Error(), "set skip on "+name) {
				t.Errorf("Install: %v", err)
			}
		}
		m.skip = nil
		ok(t, p.Install(false))
		m.fail = map[string]error{"-v -s Interfaces": errors.New("broken")}
		if st, err := p.State(); err == nil {
			t.Errorf("without the list of interfaces: %+v", st)
		}
		m.fail = nil
		for _, out := range []string{"", "\n  \n"} {
			if _, known := parseSkipped(out, TunName); known {
				t.Errorf("%q counts as a list", out)
			}
		}
		onlyOurs(t, m)
	})
	t.Run("pf is disabled", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		m.enabled, m.tokens = false, nil // "pfctl -d" releases every reference
		if st := state(t, p); st.On() || !st.Rules {
			t.Errorf("state %+v", st)
		}
		m.took()
		ok(t, p.Install(false))
		if got := m.took(); got != "load, enable" {
			t.Errorf("calls: %s", got)
		}
		if st := state(t, p); !st.On() || !slices.Equal(m.tokens, []string{"1002"}) {
			t.Errorf("state %+v, tokens %q", st, m.tokens)
		}
		onlyOurs(t, m)
	})
	t.Run("our rules are flushed or changed", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		ours := m.anchor
		last := strings.LastIndexByte(ours, '\n')
		for _, changed := range []string{"", ours + "\npass out quick all", "pass out quick all\n" + ours, ours[:last], ours[:last] + "\npass out quick all"} {
			m.anchor = changed
			if st := state(t, p); st.On() || st.Rules || st.Empty != (changed == "") {
				t.Errorf("state %+v with these rules:\n%s", st, changed)
			}
			ok(t, p.Install(false))
			if st := state(t, p); !st.On() || m.anchor != ours {
				t.Errorf("not repaired: %+v", st)
			}
		}
		onlyOurs(t, m)
	})
}

func TestToken(t *testing.T) {
	t.Run("from before a restart of the computer", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		// The kernel has forgotten ours, and gave the same number to another
		// program.
		m.boot, m.anchor, m.enabled, m.tokens = "boot-2", "", true, []string{"1001"}
		m.took()
		ok(t, p.Remove())
		if got := m.took(); got != "unload" || !slices.Equal(m.tokens, []string{"1001"}) {
			t.Errorf("another program's reference was released: %s, tokens %q", got, m.tokens)
		}
		ok(t, p.Install(false))
		if !slices.Equal(m.tokens, []string{"1001", "1002"}) {
			t.Errorf("tokens %q", m.tokens)
		}
		ok(t, p.Remove())
		if !slices.Equal(m.tokens, []string{"1001"}) || !m.enabled {
			t.Errorf("tokens %q, enabled %v", m.tokens, m.enabled)
		}
	})
	t.Run("it cannot be written down", func(t *testing.T) {
		m := newMac()
		p := NewPF(m, filepath.Join(t.TempDir(), "gone"), m.Boot)
		if err := p.Install(false); err == nil || !strings.Contains(err.Error(), "could not be saved") {
			t.Fatalf("Install: %v", err)
		}
		if got := m.took(); got != "load, enable, release" || len(m.tokens) != 0 || m.enabled {
			t.Errorf("a reference is held that nobody can release: %s, tokens %q", got, m.tokens)
		}
		// Getting out works without the folder.
		ok(t, p.Remove())
		if m.anchor != "" {
			t.Error("our rules stayed")
		}
	})
	t.Run("pfctl returns none", func(t *testing.T) {
		p, m := newPF(t)
		m.noToken = true
		if err := p.Install(false); err == nil || !strings.Contains(err.Error(), "did not return a token") {
			t.Fatalf("Install: %v", err)
		}
	})
	t.Run("a damaged file", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, os.WriteFile(filepath.Join(p.dir, tokenFile), []byte(`{"token":"-a x -F all","boot":"boot-1"}`), 0o600))
		ok(t, p.Remove())
		ok(t, p.Install(false))
		onlyOurs(t, m)
		if !slices.Equal(m.tokens, []string{"1001"}) {
			t.Errorf("tokens %q", m.tokens)
		}
	})
	t.Run("the computer's run is not known", func(t *testing.T) {
		p, m := newPF(t)
		ok(t, p.Install(false))
		m.bootErr = errors.New("no sysctl")
		if err := p.Remove(); err == nil {
			t.Error("a reference of an unknown run was released without a word")
		}
		if m.anchor != "" || !slices.Equal(m.tokens, []string{"1001"}) {
			t.Errorf("the rules must go and the reference must stay: tokens %q", m.tokens)
		}
	})
}

func TestPFFails(t *testing.T) {
	p, m := newPF(t)
	m.fail = map[string]error{"-a " + Anchor + " -f -": errors.New("syntax error")}
	err := p.Install(false)
	if err == nil || !strings.Contains(err.Error(), "syntax error") {
		t.Fatalf("Install: %v", err)
	}
	if m.enabled || len(m.tokens) != 0 {
		t.Error("pf was enabled though our rules are not there")
	}
	m.fail = map[string]error{"-s info": errors.New("Permission denied")}
	if _, err := p.State(); err == nil {
		t.Error("an unknown state was taken for a known one")
	}
	// The anchor cannot be read, and not because it is missing.
	m.fail = map[string]error{"-a " + Anchor + " -s rules": errors.New("Operation not permitted")}
	if _, err := p.State(); err == nil {
		t.Error("rules that cannot be read were taken for none")
	}
}

func TestParse(t *testing.T) {
	for out, want := range map[string][2]bool{
		"Status: Enabled for 0 days 00:10:00           Debug: Urgent\n": {true, true},
		"Status: Disabled                              Debug: Urgent\n": {false, true},
		"\nStatus:  Enabled\n":        {true, true},
		"Status: Unknown\n":           {false, false},
		"":                            {false, false},
		"No ALTQ support in kernel\n": {false, false},
	} {
		if enabled, ok := parseInfo(out); enabled != want[0] || ok != want[1] {
			t.Errorf("parseInfo(%q) = %v, %v", out, enabled, ok)
		}
	}
	if ok, before := parseMain(appleMain); !ok || before != nil {
		t.Errorf("Apple's main ruleset: %v, %q", ok, before)
	}
	for _, main := range []string{"", "anchor \"com.apple.internet-sharing\" all\n", "anchor \"com.apple/250.ApplicationFirewall/*\" all\n", "pass all\n"} {
		if ok, _ := parseMain(main); ok {
			t.Errorf("%q counts as a way into our anchor", main)
		}
	}
	references := "TOKENS:\nPID      Process Name                 TOKEN                    TIMESTAMP\n311      pfctl                        17361929873     0 days 00:00:07\n"
	if !held(references, "17361929873") || held(references, "1736192987") || held(references, "311x") || held("", "1") {
		t.Error("held")
	}
	for text, want := range map[string]bool{
		"pfctl: DIOCGETRULES: Invalid argument": true,
		"Anchor does not exist":                 true,
		"pfctl: Permission denied":              false,
		"":                                      false,
	} {
		if anchorMissing(text) != want {
			t.Errorf("anchorMissing(%q) = %v", text, !want)
		}
	}
}

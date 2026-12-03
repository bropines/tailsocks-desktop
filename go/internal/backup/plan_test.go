package backup

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func anyPorts(string) error { return nil }

var auth = &protocol.ProxyAuth{User: "user", Password: "secret"}

func find(changes []protocol.BackupChange, key string) *protocol.BackupChange {
	for n := range changes {
		if changes[n].Key == key {
			return &changes[n]
		}
	}
	return nil
}

// weaker are the keys that need an answer.
func weaker(changes []protocol.BackupChange) (out []string) {
	for _, c := range changes {
		if c.Weaker && c.Blocked == "" {
			out = append(out, c.Key)
		}
	}
	return out
}

// protected has every protection, and nothing is open. weak is the opposite.
var (
	protected = Settings{KillSwitch: true, DNSRescueOff: true, NetmapCacheOff: true, Strict: true, StopIfOpen: true}
	weak      = Settings{
		KillSwitchDNS: true, KillSwitchCGNAT: true, KillSwitchSearch: true, KillSwitchAllow: "10.0.0.0/8",
		DNSServers: "9.9.9.9", DNSWithoutControlProxy: true, ControlProxy: "socks5://lan:1080",
		ProxyDoH:  "https://dns.example/dns-query",
		OpenSocks: true, OpenHTTP: true, OpenUDP: true, OpenPorts: "22",
	}
)

// Each weaker setting is only changed with its own yes.
func TestEachWeakerSettingNeedsItsYes(t *testing.T) {
	now := State{Settings: protected, ProxyAuth: auth}
	saved := Account{Settings: weak, ProxyAuth: &protocol.ProxyAuth{User: "other", Password: "other"}}
	changes := Changes(now, saved, false, anyPorts)
	all := weaker(changes)
	want := []string{
		"kill_switch", "kill_switch_dns", "kill_switch_cgnat", "kill_switch_search", "kill_switch_allow", "dns_servers",
		"dns_rescue_off", "proxy_doh", "dns_without_control_proxy", "control_proxy", "netmap_cache_off", "open_socks", "open_http",
		"open_udp", "strict", "open_ports", "stop_if_open", proxyPassword,
	}
	if !slices.Equal(all, want) {
		t.Fatalf("weaker are %q, want %q", all, want)
	}
	without := func(key string) []string {
		return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return s == key })
	}
	for _, key := range all {
		if next, err := Merge(now, saved, false, changes, without(key), nil); code(err) != protocol.CodeBadRequest || next != (State{}) {
			t.Errorf("%s without an answer: %v", key, err)
		}
		next, err := Merge(now, saved, false, changes, without(key), []string{key})
		if err != nil {
			t.Fatal(err)
		}
		// It stayed, and all others were changed.
		left := Changes(next, saved, false, anyPorts)
		if len(left) != 1 || left[0].Key != key {
			t.Errorf("%s with a no: %+v is left", key, left)
		}
		if _, err := Merge(now, saved, false, changes, all, []string{key}); code(err) != protocol.CodeBadRequest {
			t.Errorf("%s with a yes and a no: %v", key, err)
		}
	}
	if next, err := Merge(now, saved, false, changes, all, nil); err != nil || len(Changes(next, saved, false, anyPorts)) != 0 {
		t.Errorf("CONTROL: with every yes: %+v, %v", next, err)
	}
	for _, more := range []string{"taildrop_watch", "nothing"} {
		if _, err := Merge(now, saved, false, changes, append(slices.Clone(all), more), nil); code(err) != protocol.CodeBadRequest {
			t.Errorf("a yes for %s: %v", more, err)
		}
	}
}

// What is safer needs no answer.
func TestSaferSettingsAreChanged(t *testing.T) {
	now := State{Settings: weak, ProxyAuth: auth}
	now.Settings.DNSServers, now.Settings.ControlProxy = "", ""
	saved := Account{Settings: protected, ProxyAuth: auth}
	changes := Changes(now, saved, false, anyPorts)
	if all := weaker(changes); len(all) > 0 || len(changes) != 15 {
		t.Errorf("weaker are %q of %d", all, len(changes))
	}
	next, err := Merge(now, saved, false, changes, nil, nil)
	if err != nil || next.Settings != saved.Settings {
		t.Errorf("got %+v, %v", next, err)
	}
}

// Whatever is answered, no proxy gets open without a password.
func TestOpenProxyKeepsItsPassword(t *testing.T) {
	open, closed := Settings{OpenSocks: true, OpenHTTP: true}, Settings{}
	for _, tt := range []struct {
		what    string
		now     State
		saved   Account
		blocked []string
	}{
		{"opened without one", State{Settings: closed}, Account{Settings: open}, []string{"open_socks", "open_http"}},
		{"another one is open", State{Settings: Settings{OpenSocks: true}}, Account{Settings: open}, []string{"open_http"}},
		{"removed", State{Settings: open, ProxyAuth: auth}, Account{Settings: open}, []string{proxyPassword}},
		{"opened and removed", State{Settings: closed, ProxyAuth: auth}, Account{Settings: open}, []string{proxyPassword}},
		{"removed and not known", State{Settings: open, ProxyAuthUnknown: true}, Account{Settings: open}, []string{proxyPassword}},
		{"closed and removed", State{Settings: open, ProxyAuth: auth}, Account{Settings: closed}, nil},
		{"opened with one", State{Settings: closed}, Account{Settings: open, ProxyAuth: auth}, nil},
		{"replaced", State{Settings: open, ProxyAuth: auth}, Account{Settings: open, ProxyAuth: &protocol.ProxyAuth{User: "b", Password: "b"}}, nil},
	} {
		changes := Changes(tt.now, tt.saved, false, anyPorts)
		var blocked []string
		for _, c := range changes {
			if c.Blocked == protocol.BackupNeedsPassword {
				blocked = append(blocked, c.Key)
			}
		}
		if !slices.Equal(blocked, tt.blocked) {
			t.Errorf("%s: blocked are %q, want %q", tt.what, blocked, tt.blocked)
		}
		asked := weaker(changes)
		for answers := range 1 << len(asked) {
			var allow, keep []string
			for n, key := range asked {
				if answers&(1<<n) != 0 {
					allow = append(allow, key)
				} else {
					keep = append(keep, key)
				}
			}
			next, err := Merge(tt.now, tt.saved, false, changes, allow, keep)
			if err != nil {
				t.Errorf("%s, %q: %v", tt.what, allow, err)
			}
			had := tt.now.ProxyAuth != nil || tt.now.ProxyAuthUnknown
			has := next.ProxyAuth != nil || next.ProxyAuthUnknown
			opened := next.Settings.OpenSocks && !tt.now.Settings.OpenSocks || next.Settings.OpenHTTP && !tt.now.Settings.OpenHTTP
			if isOpen(next.Settings) && !has && (had || opened) {
				t.Errorf("%s, %q: it is open without a password: %+v", tt.what, allow, next)
			}
		}
	}
}

func TestNothingUnknownIsSafe(t *testing.T) {
	// A password that cannot be read is another one, and stays with a no.
	unknown := State{Settings: Settings{ControlProxy: "socks5://me@lan:1"}, ProxyAuthUnknown: true, ControlPasswordUnknown: true}
	saved := Account{Settings: unknown.Settings, ProxyAuth: auth}
	changes := Changes(unknown, saved, false, anyPorts)
	asked := weaker(changes)
	if !slices.Equal(asked, []string{"control_proxy", proxyPassword}) {
		t.Fatalf("asked is %q", asked)
	}
	if next, err := Merge(unknown, saved, false, changes, nil, asked); err != nil || next != unknown {
		t.Errorf("with a no: %+v, %v", next, err)
	}
	if next, err := Merge(unknown, saved, false, changes, asked, nil); err != nil || next.ProxyAuthUnknown || next.ControlPasswordUnknown || next.ProxyAuth != auth {
		t.Errorf("with a yes: %+v, %v", next, err)
	}

	// Nobody knows whether incoming connections were refused.
	changes = Changes(State{}, Account{}, true, anyPorts)
	if !slices.Equal(weaker(changes), []string{"shields_up"}) || changes[0].Now != nil {
		t.Fatalf("a new account: %+v", changes)
	}
	for _, yes := range []bool{false, true} {
		allow, keep := []string(nil), []string{"shields_up"}
		if yes {
			allow, keep = keep, allow
		}
		next, err := Merge(State{}, Account{}, true, changes, allow, keep)
		if err != nil || *next.Prefs != (account.LoginPrefs{ShieldsUp: !yes}) {
			t.Errorf("allowed %v: %+v, %v", yes, next.Prefs, err)
		}
	}

	// What cannot be changed in an account that is there is shown, and stays.
	prefs := &account.LoginPrefs{AcceptRoutes: true}
	changes = Changes(State{}, Account{Prefs: prefs}, false, anyPorts)
	if len(changes) != len(prefsFields) || slices.ContainsFunc(changes, func(c protocol.BackupChange) bool {
		return c.Blocked != protocol.BackupNeedsRunning || c.Now != nil
	}) {
		t.Errorf("an account that is there: %+v", changes)
	}
	if next, err := Merge(State{}, Account{Prefs: prefs}, false, changes, nil, nil); err != nil || next.Prefs != nil {
		t.Errorf("an account that is there: %+v, %v", next.Prefs, err)
	}
	changes = Changes(State{}, Account{Prefs: prefs}, true, anyPorts)
	if !slices.Equal(weaker(changes), []string{"accept_routes"}) {
		t.Errorf("a new account: %+v", changes)
	}
}

func TestChangesShowNoLogin(t *testing.T) {
	now := State{Settings: Settings{ControlProxy: "socks5://lan:1080"}}
	saved := Account{Settings: Settings{ControlProxy: "socks5://marker@lan:1080"}, ControlProxyPassword: "marker", ProxyAuth: &protocol.ProxyAuth{User: "marker", Password: "marker"}}
	changes := Changes(now, saved, true, anyPorts)
	proxy := find(changes, "control_proxy")
	if proxy == nil || !proxy.Login || !proxy.Weaker || string(proxy.New) != `"socks5://lan:1080"` {
		t.Errorf("the proxy has another login: %+v", proxy)
	}
	b, err := json.Marshal(changes)
	if err != nil || slices.Contains(splitWords(string(b)), "marker") {
		t.Errorf("%s, %v", b, err)
	}

	// A port of TailSocks is not opened, and its reason is shown.
	saved = Account{Settings: Settings{OpenPorts: "1055"}, Prefs: &account.LoginPrefs{}}
	changes = Changes(State{}, saved, true, func(list string) error { return errors.New("no " + list) })
	if c := find(changes, "open_ports"); c == nil || c.Blocked != protocol.BackupPort || c.Reason != "no 1055" {
		t.Errorf("a port of TailSocks: %+v", c)
	}
	if next, err := Merge(State{}, saved, true, changes, nil, nil); err != nil || next.Settings.OpenPorts != "" {
		t.Errorf("a port of TailSocks: %+v, %v", next, err)
	}
}

func splitWords(s string) (out []string) {
	word := ""
	for _, r := range s + " " {
		if r >= 'a' && r <= 'z' {
			word += string(r)
		} else {
			out, word = append(out, word), ""
		}
	}
	return out
}

func TestPlanNamesEverything(t *testing.T) {
	changes := Changes(State{}, Account{Settings: weak}, true, anyPorts)
	plan := Plan("hash", 0, "", changes)
	if plan != Plan("hash", 0, "", changes) {
		t.Error("CONTROL: the same plan has two names")
	}
	others := []string{
		Plan("other", 0, "", changes), Plan("hash", 1, "", changes), Plan("hash", 0, "a", changes),
		Plan("hash", 0, "", changes[1:]), Plan("hash", 0, "", nil),
	}
	if slices.Contains(others, plan) {
		t.Errorf("%q has the name of another plan", others)
	}
}

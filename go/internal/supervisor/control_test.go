package supervisor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
	"tailscale.com/ipn"
	"tailscale.com/tsconst"
)

func last(env []string, name string) (value string, ok bool) {
	for _, s := range slices.Backward(env) {
		if k, v, _ := strings.Cut(s, "="); k == name {
			return v, true
		}
	}
	return "", false
}

func TestControlEnv(t *testing.T) {
	const public, httpEnv, socksEnv = "https://control.example", "HTTPS_PROXY=http://me:secret@web.example:3128", "ALL_PROXY=socks5://me:secret@socks.example:1080"
	system := account.Options{}
	for _, tt := range []struct {
		name    string
		environ []string
		control string
		o       account.Options
		inUse   string
		socks   bool
		auth    bool
	}{
		{"no variables", []string{"A=1"}, public, system, "", false, false},
		{"system HTTP", []string{httpEnv}, public, system, "http://web.example:3128", false, true},
		{"system HTTP for Tailscale", []string{httpEnv}, "", system, "http://web.example:3128", false, true},
		{"small letters first", []string{httpEnv, "https_proxy=other:80"}, public, system, "http://other:80", false, false},
		{"only for http", []string{"http_proxy=web:80"}, public, system, "", false, false},
		{"system NO_PROXY", []string{httpEnv, "NO_PROXY=.example"}, "https://a.example", system, "", false, true},
		{"system SOCKS5", []string{socksEnv}, public, system, "socks5://socks.example:1080", true, false},
		{"system SOCKS5 NO_PROXY", []string{socksEnv, "NO_PROXY=control.example"}, public, system, "", true, false},
		{"Go ignores it", []string{"ALL_PROXY=http://web:80"}, public, system, "", false, false},
		{"private with HTTP", []string{"HTTP_PROXY=http://web:80"}, "http://headscale.lan:8080", system, "", false, false},
		{"private with SOCKS5", []string{socksEnv}, "http://192.168.1.5:8080", system, "", true, false},
		{"none", []string{httpEnv, socksEnv, "all_proxy=x", "Http_Proxy=x", "no_proxy=x"}, public, account.Options{ControlProxy: "none"}, "", false, false},
		{"own SOCKS5", []string{httpEnv, "no_proxy=*"}, public, account.Options{ControlProxy: "socks5h://own:1080"}, "socks5h://own:1080", true, false},
		{"own HTTP", []string{socksEnv, "NO_PROXY=*", "REQUEST_METHOD=GET"}, public, account.Options{ControlProxy: "http://me@own:8080"}, "http://own:8080", false, true},
		{"own for private", nil, "http://10.0.0.1", account.Options{ControlProxy: "http://own:8080"}, "http://own:8080", false, false},
		{"own HTTP for this computer", nil, "http://127.0.0.1:8080", account.Options{ControlProxy: "https://own:8080"}, "", false, false},
		{"own SOCKS5 for this computer", nil, "http://127.0.0.1:8080", account.Options{ControlProxy: "socks5://own:8080"}, "socks5://own:8080", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(tt.environ)
			c, err := controlEnv(tt.environ, tt.control, tt.o, "")
			if err != nil || c.inUse != tt.inUse || c.socks != tt.socks || c.auth != tt.auth {
				t.Errorf("%+v, %v", c, err)
			}
			if !slices.Equal(tt.environ, before) {
				t.Error("it changed the environment that it got")
			}
			if strings.Contains(c.inUse, "secret") || strings.Contains(c.inUse, "me") {
				t.Errorf("the name or password is shown: %q", c.inUse)
			}
			if got := slices.Contains(c.env, useRoutesOff); got != tt.socks {
				t.Errorf("the user's traffic would go through SOCKS5: %q", c.env)
			}
			if tt.o.ControlProxy != "" { // then nothing of the system is left
				for _, s := range append(tt.environ, "NO_PROXY=") {
					name, _, _ := strings.Cut(s, "=")
					if v, ok := last(c.env, name); ok && !strings.Contains(v, "own") {
						t.Errorf("%s=%s is left", name, v)
					}
				}
			}
		})
	}

	// Without variables the daemon gets exactly what we have.
	if c, _ := controlEnv([]string{"A=1", "NO_PROXY=x"}, "http://10.0.0.1", system, ""); !slices.Equal(c.env, []string{"A=1", "NO_PROXY=x"}) {
		t.Errorf("%q", c.env)
	}
	// Both packages of Go see their own list and the private networks.
	c, _ := controlEnv([]string{socksEnv, "no_proxy=small", "NO_PROXY=BIG"}, "http://headscale.lan", system, "")
	for name, first := range map[string]string{"no_proxy": "small,", "NO_PROXY": "BIG,"} {
		if v, _ := last(c.env, name); !windows && !strings.HasPrefix(v, first) || !strings.Contains(v, ",100.64.0.0/10,") || !strings.HasSuffix(v, ",headscale.lan") {
			t.Errorf("%s=%s", name, v)
		}
	}

	// Passwords, with all signs that mean something in an address.
	o := account.Options{ControlProxy: "http://a%40b@own:8080"}
	c, err := controlEnv(nil, public, o, "p:/@%#?")
	want := "http://a%40b:p%3A%2F%40%25%23%3F@own:8080"
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY"} {
		if v, _ := last(c.env, name); err != nil || v != want {
			t.Errorf("%s=%s, %v", name, v, err)
		}
	}
	if !slices.Contains(c.env, dialPlanOff) {
		t.Error("the dial plan could go around an HTTP proxy")
	}
	// Never a daemon without the proxy that the user wants.
	for _, bad := range []string{"own:8080", "http://own", "ftp://own:1", "http://own:8080/x"} {
		if c, err := controlEnv(nil, public, account.Options{ControlProxy: bad}, ""); err == nil {
			t.Errorf("%q gave %+v", bad, c)
		}
	}
}

func TestPrivateHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "127.0.0.1": true, "::1": true, "10.1.2.3": true, "172.31.0.1": true, "192.168.1.1": true,
		"100.64.0.1": true, "100.127.255.255": true, "169.254.1.1": true, "fd00::1": true, "fe80::1%en0": true,
		"::ffff:10.0.0.1": true, "nas": true, "nas.local": true, "NAS.Local.": true, "hs.tail1.ts.net": true, "hs.home.arpa": true,
		"headscale.lan": true, "0.0.0.0": true,
		"8.8.8.8": false, "172.32.0.1": false, "100.128.0.1": false, "2001:db8::1": false, "control.example": false,
		"local.example": false, "notlocal": true, "x.notlocal": false, "ts.net.example": false,
	} {
		if got := privateHost(host); got != want {
			t.Errorf("%s: %v", host, got)
		}
	}
}

func TestDNSEnv(t *testing.T) {
	for _, tt := range []struct {
		o    account.Options
		want []string
	}{
		// Always the servers, as on Android: since patch 99o (now core patch 42) tailscaled's
		// resolver answers the proxies' names too, and needs them when the
		// tailnet has no servers of its own.
		{account.Options{}, []string{"TS_DNS_FALLBACK=" + defaultDNS}},
		{account.Options{DNSServers: "192.168.1.1,fd00::1"}, []string{"TS_DNS_FALLBACK=192.168.1.1,fd00::1"}},
		{account.Options{DNSRescueOff: true}, []string{"TS_DNS_FALLBACK=" + defaultDNS, "TS_DNS_RESCUE=0"}},
		{account.Options{DNSWithoutControlProxy: true}, []string{"TS_DNS_FALLBACK=" + defaultDNS, "TS_DNS_WITHOUT_CONTROL_PROXY=1"}},
		{account.Options{ProxyDoH: "https://dns.example/dns-query"},
			[]string{"TS_DNS_FALLBACK=" + defaultDNS, "TS_PROXY_DNS_DOH=https://dns.example/dns-query"}},
		{account.Options{KillSwitch: true, DNSServers: "9.9.9.9"}, []string{"TS_EXIT_GUARD=1", "TS_DNS_FALLBACK=9.9.9.9"}},
		// Android's rule: without the rescue nothing goes around the tailnet's DNS.
		{account.Options{KillSwitch: true, KillSwitchDNS: true, DNSRescueOff: true},
			[]string{"TS_EXIT_GUARD=1", "TS_DNS_FALLBACK=" + defaultDNS, "TS_DNS_RESCUE=0"}},
	} {
		if got := optionsEnv(tt.o); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %q, want %q", tt.o, got, tt.want)
		}
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		`using proxy "http://me:p%40ss@web:80" for URL: "https://x/key?v=1"`:       `using proxy "http://me:******@web:80" for URL: "https://x/key?v=1"`,
		`from http://me:pw@web:80 for target "x:443" (auth "Basic bWU6cHc="): 200`: `from http://me:**@web:80 for target "x:443" (auth "Basic ********"): 200`,
		`(auth "Basic bWU6c2VjcmV0c2...(44 total bytes)")`:                         `(auth "Basic ` + strings.Repeat("*", 33) + `")`,
		`Get "http://127.0.0.1:80/key?v=1": EOF`:                                   `Get "http://127.0.0.1:80/key?v=1": EOF`,
		`http://me@web:80 http://web:80 and http://[::1]:80/a@b`:                   `http://me@web:80 http://web:80 and http://[::1]:80/a@b`,
		"two http://a:x@h socks5://b:yy@h\n":                                       "two http://a:*@h socks5://b:**@h\n",
	} {
		got := coverString(in)
		if got != want || len(got) != len(in) || coverString(got) != got {
			t.Errorf("%s\ngot  %s\nwant %s", in, got, want)
		}
	}
}

func TestRedactLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if at, err := redactLog(path, 5); at != 0 || err != nil {
		t.Errorf("no file: %d, %v", at, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const line = `proxy "http://me:hunter2@web:80"` + "\n"
	want := ""
	add := func(s, covered string) {
		t.Helper()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
		want += covered
	}
	check := func(at int64) int64 {
		t.Helper()
		at, err := redactLog(path, at)
		b, _ := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("%d, %v, the file is wrong: %q", at, err, b[max(0, len(b)-200):])
		}
		return at
	}
	covered := strings.ReplaceAll(line, "hunter2", "*******")
	add(line+"half http://me:hun", covered+"half http://me:hun")
	at := check(0)
	want = strings.TrimSuffix(want, "hun")
	add("ter2@web\n", "*******@web\n")
	at = check(at)
	// More than one part, with secrets across their borders.
	n := 2*redactChunk/len(line) + 10
	add(strings.Repeat(line, n), strings.Repeat(covered, n))
	for range 3 {
		at = check(at)
	}
	if int(at) != len(want) {
		t.Errorf("it ends at %d, want %d", at, len(want))
	}
	if err := os.Truncate(path, 0); err != nil { // another log
		t.Fatal(err)
	}
	want = ""
	add(line, covered)
	check(at)
}

func TestControlProblem(t *testing.T) {
	now := time.Now()
	ago := func(s int, text string) controlSign {
		return controlSign{now.Add(-time.Duration(s) * time.Second), text}
	}
	on := controlSigns{wantRunning: true, state: ipn.Running}
	with := func(f func(*controlSigns)) controlSigns {
		s := on
		f(&s)
		return s
	}
	for _, tt := range []struct {
		name          string
		s             controlSigns
		haveMap, link bool
		reason        string
		since         time.Duration // 0 for no problem
		wait          time.Duration
	}{
		{"all is well", on, true, false, "", 0, 0},
		{"the first seconds", with(func(s *controlSigns) { s.login = ago(4, "EOF") }), false, false, "", 0, 6 * time.Second},
		{"a login error", with(func(s *controlSigns) { s.login = ago(30, "EOF") }), false, false, "EOF", 30 * time.Second, 0},
		{"the map poll", with(func(s *controlSigns) { s.poll = ago(500, "") }), true, false, "", 500 * time.Second, 0},
		{"it hangs", with(func(s *controlSigns) { s.timeout = ago(11, "2m5s") }), true, false, "2m5s", 11 * time.Second, 0},
		{"no network says most", with(func(s *controlSigns) { s.network, s.login = ago(12, "down"), ago(60, "EOF") }), true, false, "down", 12 * time.Second, 0},
		{"starts slowly", with(func(s *controlSigns) { s.waiting = now.Add(-15 * time.Second) }), false, false, "", 0, 5 * time.Second},
		{"the start hangs", with(func(s *controlSigns) { s.waiting = now.Add(-21 * time.Second) }), false, false, "", 21 * time.Second, 0},
		{"it waits for a relay", with(func(s *controlSigns) { s.waiting = now.Add(-time.Hour) }), true, false, "", 0, 0},
		{"nobody logs in", with(func(s *controlSigns) { s.state, s.waiting = ipn.NeedsLogin, now.Add(-time.Hour) }), false, false, "", 0, 0},
		{"a login hangs", with(func(s *controlSigns) { s.state, s.loginBegan = ipn.NeedsLogin, now.Add(-30*time.Second) }), false, false, "", 30 * time.Second, 0},
		{"a login is slow", with(func(s *controlSigns) { s.state, s.loginBegan = ipn.NeedsLogin, now.Add(-5*time.Second) }), false, false, "", 0, 15 * time.Second},
		{"the soonest", with(func(s *controlSigns) { s.login, s.waiting = ago(1, "EOF"), now.Add(-18*time.Second) }), false, false, "", 0, 2 * time.Second},
		{"stopped by the user", with(func(s *controlSigns) { s.wantRunning, s.login = false, ago(30, "EOF") }), false, false, "", 0, 0},
		{"a link to log in", with(func(s *controlSigns) { s.login = ago(30, "EOF") }), false, true, "", 0, 0},
		{"waits for the admin", with(func(s *controlSigns) { s.state, s.login = ipn.NeedsMachineAuth, ago(30, "EOF") }), true, false, "", 0, 0},
		{"the server refused", with(func(s *controlSigns) { s.answer, s.login = "bad key", ago(30, "register: bad key") }), false, false, "", 0, 0},
		{"refused before, lost now", with(func(s *controlSigns) { s.answer, s.login = "bad key", ago(30, "EOF") }), false, false, "EOF", 30 * time.Second, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, wait := tt.s.problem(now, tt.haveMap, tt.link)
			var want *protocol.ControlProblem
			if tt.since != 0 {
				want = &protocol.ControlProblem{Reason: tt.reason, Since: now.Add(-tt.since).Unix()}
			}
			if (p == nil) != (want == nil) || p != nil && *p != *want || wait != tt.wait {
				t.Errorf("%+v, %v, want %+v, %v", p, wait, want, tt.wait)
			}
		})
	}
}

func TestControlWatch(t *testing.T) {
	state := func(s ipn.State) ipn.Notify { return ipn.Notify{State: &s} }
	prefs := func(loggedOut bool) ipn.Notify {
		p := ipn.NewPrefs()
		p.WantRunning, p.LoggedOut = true, loggedOut
		v := p.View()
		return ipn.Notify{Prefs: &v}
	}
	url := "https://login.example/a"
	w := newControlWatch()
	early, late := w.began.Add(time.Second), w.began.Add(loginGrace)

	// An account with a key: a short NeedsLogin is not shown.
	w.note(prefs(false), early)
	w.note(state(ipn.NoState), early)
	if n := w.note(state(ipn.NeedsLogin), early); n.State != nil || !w.held {
		t.Errorf("NeedsLogin was shown at once: %v", n)
	}
	if n := w.note(state(ipn.Starting), early); n.State == nil || *n.State != ipn.Starting || w.held || w.s.waiting != early {
		t.Errorf("Starting: %v, %+v", n, w)
	}
	w.note(state(ipn.NeedsLogin), early)
	if n := w.note(ipn.Notify{BrowseToURL: &url}, early); n.State == nil || *n.State != ipn.NeedsLogin || w.held {
		t.Errorf("there is a link, but NeedsLogin is not shown: %v", n)
	}
	w.note(state(ipn.Running), late)
	if n := w.note(state(ipn.NeedsLogin), late); n.State == nil || w.held {
		t.Error("NeedsLogin was hidden after the start")
	}
	// An account that is logged out needs the login at once.
	w = newControlWatch()
	first := prefs(true)
	first.State = state(ipn.NeedsLogin).State
	if n := w.note(first, w.began); n.State == nil || w.held {
		t.Error("a login that is needed was hidden")
	}

	// The signs keep their own time and are gone with the next state.
	since := early.Add(-time.Minute)
	w.note(ipn.Notify{Health: &health.State{Warnings: map[health.WarnableCode]health.UnhealthyState{
		tsconst.HealthWarnableLoginState:   {BrokenSince: &since, Text: "You are logged out", Args: health.Args{health.ArgError: "EOF"}},
		tsconst.HealthWarnableNotInMapPoll: {},
	}}}, early)
	if w.s.login != (controlSign{since, "EOF"}) || w.s.poll != (controlSign{early, ""}) || w.s.timeout != (controlSign{}) {
		t.Errorf("%+v", w.s)
	}
	if w.note(ipn.Notify{Health: &health.State{}}, late); w.s.login != (controlSign{}) || w.s.poll != (controlSign{}) {
		t.Errorf("%+v", w.s)
	}
}

func TestControlReason(t *testing.T) {
	const prefix = "macOS Screen Time is blocking network access: "
	if got := controlReason("a: "+prefix+"b http://me:pw@h", true); got != "a: b http://me:**@h" {
		t.Error(got)
	}
	if got := controlReason(prefix+"b", false); got != prefix+"b" {
		t.Error(got)
	}
	for in, want := range map[string]bool{
		"http://127.0.0.1:1": true, "socks5://[::1]:1": true, "http://localhost": true,
		"": false, "http://10.0.0.1": false, "http://[": false,
	} {
		if isLocal(in) != want {
			t.Errorf("%q", in)
		}
	}
	at := time.Date(2026, 11, 30, 12, 0, 30, 500, time.Local)
	const log = "2026/11/30 12:00:01 Received error: old\n" +
		"2026/11/30 12:00:25 Received error: PollNetMap: dial tcp: refused\n" +
		"2026/11/30 12:00:26 other\n"
	for _, tt := range []struct {
		log   string
		since time.Time
		want  string
	}{
		{log, at, "PollNetMap: dial tcp: refused"},
		{log, at.Add(time.Minute), ""}, // an older one is not the reason
		{"Received error: x", at, ""},
		{"", at, ""},
	} {
		if got := controlError([]byte(tt.log), tt.since); got != tt.want {
			t.Errorf("%q, want %q", got, tt.want)
		}
	}
}

// A password can be copied into the cut-off part of the log before redactLoop
// has seen it. It must not stay there.
func TestRotatedLogHasNoPassword(t *testing.T) {
	const line = "2026/11/30 21:00:00 tshttpproxy: using proxy \"http://me:s3cret@proxy.lan:3128\"\n"
	for _, how := range []string{"rotated now", "left by a crash"} {
		i := &Instance{cfg: &Config{Root: t.TempDir(), Logf: t.Logf}, acc: account.Account{ID: "0123456789ab"}}
		path := i.LogPath()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Repeat(line, 20)), 0o600); err != nil {
			t.Fatal(err)
		}
		var err error
		if how == "rotated now" {
			err = logfile.TrimThen(path, 100, i.LogRotated)
		} else if err = logfile.Trim(path, 100); err == nil {
			if b, _ := os.ReadFile(path + ".1"); !strings.Contains(string(b), "s3cret") {
				t.Fatal("this test does not reproduce the copy with the password")
			}
			_, err = i.redactLogFrom(0) // what launch does
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path + ".1")
		if err != nil || strings.Contains(string(b), "s3cret") || !strings.Contains(string(b), "me:******@proxy.lan") {
			t.Errorf("%s: %v, %.200s", how, err, b)
		}
	}
}

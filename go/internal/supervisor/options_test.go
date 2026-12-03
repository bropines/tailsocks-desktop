package supervisor

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

func TestOptionsEnv(t *testing.T) {
	const dns = "TS_DNS_FALLBACK=" + defaultDNS
	for _, tt := range []struct {
		o    account.Options
		want []string
	}{
		{account.Options{}, []string{dns}},
		{account.Options{KillSwitchDNS: true, KillSwitchCGNAT: true}, []string{dns}}, // nothing without the switch
		{account.Options{KillSwitch: true}, []string{"TS_EXIT_GUARD=1", dns}},
		{account.Options{KillSwitch: true, KillSwitchDNS: true}, []string{"TS_EXIT_GUARD=1", "TS_EXIT_GUARD_DNS=1", dns}},
		{account.Options{KillSwitch: true, KillSwitchCGNAT: true}, []string{"TS_EXIT_GUARD=1", "TS_EXIT_GUARD_CGNAT=1", dns}},
		{account.Options{KillSwitchSearch: true}, []string{dns}},
		{account.Options{KillSwitch: true, KillSwitchSearch: true}, []string{"TS_EXIT_GUARD=1", "TS_EXIT_GUARD_SEARCH=1", dns}},
		{account.Options{TaildropWatch: true}, []string{"TS_TAILDROP_WATCH_SENDER=1", dns}},
		{account.Options{NetmapCacheOff: true}, []string{"TS_USE_CACHED_NETMAP=false", dns}},
		{account.Options{NoSystemProxy: true}, []string{"TS_NO_SYSTEM_PROXY=1", dns}},                  // off: the first case
		{account.Options{ControlProxy: account.NoControlProxy}, []string{"TS_NO_SYSTEM_PROXY=1", dns}}, // "no proxy" is none at all
	} {
		if got := optionsEnv(tt.o); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %q, want %q", tt.o, got, tt.want)
		}
	}
}

func TestTunnelBypassEnv(t *testing.T) {
	for goos, want := range map[string]string{
		"linux": "TS_TUNNEL_BYPASS=tailsocks-hev", "darwin": "TS_TUNNEL_BYPASS=utun843",
		"windows": "TS_TUNNEL_BYPASS=TailSocksHev", "freebsd": "",
	} {
		got := strings.Join(tunnelBypassEnv(goos), " ")
		if got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestProxyArgsWithoutHTTP(t *testing.T) {
	on := proxyArgs(1055, 1056, account.Options{})
	if !slices.Equal(on, []string{"--socks5-server=127.0.0.1:1055", "--outbound-http-proxy-listen=127.0.0.1:1056"}) {
		t.Errorf("on: %q", on)
	}
	off := proxyArgs(1055, 1056, account.Options{HTTPOff: true})
	if !slices.Equal(off, []string{"--socks5-server=127.0.0.1:1055"}) {
		t.Errorf("off: %q", off)
	}
}

// A new account has the HTTP proxy off, an old record without the value has it
// on, and the port is the same through off and on.
func TestHTTPOffDefaultsAndKeepsThePort(t *testing.T) {
	store, err := account.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Add("one", "", func(int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if a.HTTPOn() || a.HTTPPort == 0 {
		t.Fatalf("new account: http on %v, port %d", a.HTTPOn(), a.HTTPPort)
	}
	var old account.Account
	if err := json.Unmarshal([]byte(`{"id":"0123456789ab","socks_port":1,"http_port":2,"enabled":true}`), &old); err != nil || !old.HTTPOn() {
		t.Fatalf("a record from before this setting must have it on: %v %v", old.HTTPOn(), err)
	}
	for _, off := range []bool{false, true, false} {
		if err := store.SetOptions(a.ID, account.Options{HTTPOff: off}); err != nil {
			t.Fatal(err)
		}
		if got := store.List()[0]; got.HTTPPort != a.HTTPPort || got.HTTPOn() == off {
			t.Fatalf("off=%v: port %d (was %d), on %v", off, got.HTTPPort, a.HTTPPort, got.HTTPOn())
		}
	}
	// The view shows no address while it is off, and a policy never opens it.
	acc := store.List()[0]
	acc.Options.HTTPOff, acc.Settings.OpenHTTP = true, true
	if httpAddr(acc) != "" || acc.HTTPOpen() {
		t.Errorf("off: address %q, open %v", httpAddr(acc), acc.HTTPOpen())
	}
	policy, err := reachPolicy([]account.Account{acc}, acc, nil)
	if err != nil || !strings.Contains(string(policy), "close tcp "+strconv.Itoa(acc.HTTPPort)) {
		t.Errorf("the port of a proxy that is off stays closed: %s %v", policy, err)
	}
}

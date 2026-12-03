package supervisor

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestDefaultSettings(t *testing.T) {
	no := false
	if got := *viewSettings(account.Settings{}); !reflect.DeepEqual(got, protocol.Settings{RestartLimit: 5, ManagedPortOpen: &no}) {
		t.Errorf("%+v", got)
	}
	all := account.Settings{Restarts: -1, OpenSocks: true, OpenHTTP: true, Strict: true, OpenPorts: "22", OpenUDP: true}
	if got := *viewSettings(all); !reflect.DeepEqual(got, protocol.Settings{OpenSocks: true, OpenHTTP: true, Strict: true, OpenPorts: "22", OpenUDP: true, ManagedPortOpen: &no}) {
		t.Errorf("%+v", got)
	}
}

func TestReachPolicy(t *testing.T) {
	// Nothing that the other account has opened counts here.
	other := account.Account{ID: "other", SocksPort: 3, HTTPPort: 4, Settings: account.Settings{OpenSocks: true, OpenHTTP: true, OpenUDP: true}}
	for _, tt := range []struct {
		settings account.Settings
		want     string
	}{
		{account.Settings{}, "mode default|close tcp 1|close tcp 2|close tcp 3|close tcp 4"},
		{account.Settings{OpenSocks: true}, "mode default|close tcp 2|close tcp 3|close tcp 4"},
		{account.Settings{OpenHTTP: true, OpenPorts: "22"}, "mode default|close tcp 1|close tcp 3|close tcp 4"},
		// Strict mode names the closed proxies too, so that open flows to
		// them end. An open proxy of the account is never among them.
		{account.Settings{Strict: true}, "mode strict|close tcp 1|close tcp 2|close tcp 3|close tcp 4"},
		// Never a proxy, also if its account is newer than the list of ports.
		{account.Settings{Strict: true, OpenPorts: "22,1,udp:3,4"}, "mode strict|open tcp 22|open udp 3|close tcp 1|close tcp 2|close tcp 3|close tcp 4"},
		{account.Settings{Strict: true, OpenSocks: true}, "mode strict|open tcp 1|close tcp 2|close tcp 3|close tcp 4"},
		{account.Settings{Strict: true, OpenSocks: true, OpenHTTP: true}, "mode strict|open tcp 1|open tcp 2|close tcp 3|close tcp 4"},
		// It opens no port by itself.
		{account.Settings{OpenUDP: true}, "proxy-udp open|mode default|close tcp 1|close tcp 2|close tcp 3|close tcp 4"},
		{account.Settings{Strict: true, OpenUDP: true}, "proxy-udp open|mode strict|close tcp 1|close tcp 2|close tcp 3|close tcp 4"},
	} {
		own := account.Account{ID: "own", SocksPort: 1, HTTPPort: 2, Settings: tt.settings}
		b, err := reachPolicy([]account.Account{own, other}, own, nil)
		_, text, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if got := strings.ReplaceAll(text, "\n", "|"); err != nil || got != tt.want {
			t.Errorf("%+v: %q, %v, want %q", tt.settings, got, err, tt.want)
		}
	}
	bad := account.Account{Settings: account.Settings{Strict: true, OpenPorts: "22,web"}}
	if b, err := reachPolicy([]account.Account{bad}, bad, nil); err == nil || strings.Contains(string(b), "open ") {
		t.Errorf("with a wrong port: %q, %v", b, err)
	}
}

func TestControlPort(t *testing.T) {
	for _, tt := range []struct {
		url    string
		port80 bool
		want   []string
	}{
		{"", false, []string{"TS_FORCE_NOISE_443=true"}}, // Tailscale itself
		{"https://headscale.example.com:8443", false, []string{"TS_FORCE_NOISE_443=true"}},
		{"", true, nil},
		{"https://headscale.example.com", true, nil},
		{"http://headscale.lan:8080", false, nil},
		{"http://headscale", false, nil},
		{"http://100.64.0.1:8080", false, nil},
	} {
		if got := controlPortEnv(port443First(tt.url, account.Options{ControlPort80: tt.port80})); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %q", tt, got)
		}
	}
}

func TestRestartDelay(t *testing.T) {
	for failures, want := range map[int]time.Duration{1: time.Second, 5: 16 * time.Second, 7: 64 * time.Second, 1000: 64 * time.Second} {
		if got := restartDelay(failures); got != want {
			t.Errorf("%d: %v, want %v", failures, got, want)
		}
	}
}

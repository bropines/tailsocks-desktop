package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
)

func TestCheckProxyAuth(t *testing.T) {
	long := strings.Repeat("x", maxProxyAuth)
	for _, tt := range []struct {
		user, password string
		ok             bool
	}{
		{"user", "secret", true},
		{"имя", "a:b @/ €", true},
		{long, long, true},
		{"user", NewProxyPassword(), true},
		{"", "secret", false},
		{"user", "", false},
		{"", "", false},
		{"us:er", "secret", false},
		{"user", long + "x", false},
		{long + "x", "secret", false},
		{"user", strings.Repeat("я", 128), false}, // 128 characters, 256 bytes
		{"user", "secret\x00", false},
		{"user\r\n", "secret", false},
		{"user", "secret\xff", false},
	} {
		err := CheckProxyAuth(protocol.ProxyAuth{User: tt.user, Password: tt.password})
		if (err == nil) != tt.ok {
			t.Errorf("%q, %q: %v", tt.user, tt.password, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("the error holds the password: %v", err)
		}
	}
}

func testInstance(t *testing.T) *Instance {
	return &Instance{
		cfg: &Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}},
		acc: account.Account{ID: "0123456789ab"},
	}
}

func names(t *testing.T, i *Instance) (out []string) {
	files, _ := os.ReadDir(i.proxyAuthDir())
	for _, f := range files {
		out = append(out, f.Name())
	}
	return out
}

// A password that is wanted but cannot be read must never mean none.
func TestProxyAuthEnvFailsClosed(t *testing.T) {
	i := testInstance(t)
	o := account.Options{ProxyAuth: "REV"}
	if env, err := i.proxyAuthEnv(account.Options{}); env != nil || err != nil {
		t.Errorf("without a password: %q, %v", env, err)
	}
	if err := i.writeProxyAuth("REV", protocol.ProxyAuth{User: "user", Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"TS_SOCKS5_USER=user", "TS_SOCKS5_PASS=secret"}
	if env, err := i.proxyAuthEnv(o); !slices.Equal(env, want) || err != nil {
		t.Errorf("got %q, %v, want %q", env, err, want)
	}
	path := filepath.Join(i.proxyAuthDir(), "REV")
	for _, text := range []string{"", "{}", "null", `"secret"`, `{"user":"user"}`, `{"user":"a:b","password":"secret"}`, `secret`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		env, err := i.proxyAuthEnv(o)
		if err == nil || env != nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("the file holds %q: %q, %v", text, env, err)
		}
	}
	os.Remove(path)
	if env, err := i.proxyAuthEnv(o); err == nil || env != nil {
		t.Errorf("without its file: %q, %v", env, err)
	}
}

// If the change cannot be recorded, the old password stays, and only that.
func TestSetProxyAuthNotRecorded(t *testing.T) {
	i := testInstance(t)
	first := protocol.ProxyAuth{User: "user", Password: "first"}
	if err := i.SetProxyAuth(&first, func(account.Options) error { return nil }); err != nil {
		t.Fatal(err)
	}
	rev := i.options().ProxyAuth
	failed := errors.New("the disk is full")
	for _, a := range []*protocol.ProxyAuth{{User: "user", Password: "second"}, nil} {
		err := i.SetProxyAuth(a, func(o account.Options) error {
			if o.ProxyAuth != rev {
				return failed
			}
			return nil
		})
		got, gotErr := i.ProxyAuth()
		if !errors.Is(err, failed) || gotErr != nil || got != first || !slices.Equal(names(t, i), []string{rev}) {
			t.Errorf("after %v: %v, then the user is %q, %v, and the files are %v", err, gotErr, got.User, got == first, names(t, i))
		}
	}

	// The account was removed while this call waited.
	gone := testInstance(t)
	if err := gone.SetProxyAuth(&first, func(account.Options) error { return failed }); !errors.Is(err, failed) {
		t.Error(err)
	}
	if _, err := os.Stat(gone.cfg.Dir(gone.acc.ID)); !os.IsNotExist(err) {
		t.Errorf("the folder of a removed account came back: %v", err)
	}
}

func TestKillSwitch(t *testing.T) {
	on := account.Options{KillSwitch: true}
	state := func(codes ...health.WarnableCode) *health.State {
		s := &health.State{Warnings: map[health.WarnableCode]health.UnhealthyState{"network-status": {}}}
		for _, c := range codes {
			s.Warnings[c] = health.UnhealthyState{}
		}
		return s
	}
	if killSwitch(on, nil) != nil || killSwitch(account.Options{}, state(warnBlocking)) != nil {
		t.Error("the state is known without warnings, or without the switch")
	}
	for _, tt := range []struct {
		s    *health.State
		want protocol.KillSwitch
	}{
		{&health.State{}, protocol.KillSwitch{}},
		{state(), protocol.KillSwitch{}},
		{state(warnBlocking), protocol.KillSwitch{Blocking: true}},
		{state(warnBlocking, warnDirectDNS), protocol.KillSwitch{Blocking: true, DirectDNS: true}},
	} {
		if got := killSwitch(on, tt.s); got == nil || *got != tt.want {
			t.Errorf("%v: got %+v, want %+v", tt.s.Warnings, got, tt.want)
		}
	}
}

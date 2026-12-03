package supervisor

import (
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

func TestOwnProxies(t *testing.T) {
	ports := []int{80, 1080, 4001, 4002}
	for _, tt := range []struct {
		env     string
		ignored string // "" if it stays
	}{
		{"HTTP_PROXY=http://127.0.0.1:4001", "http://127.0.0.1:4001"},
		{"http_proxy=127.0.0.1:4001", "http://127.0.0.1:4001"},
		{"HTTPS_PROXY=HTTP://me:secret@LocalHost.:4002/", "http://LocalHost.:4002"},
		{"https_proxy=socks5://0.0.0.0:4001", "socks5://0.0.0.0:4001"},
		{"https_proxy=http://[::ffff:127.0.0.1]:4001", "http://[::ffff:127.0.0.1]:4001"},
		{"HTTP_PROXY=localhost", "http://localhost"},
		{"ALL_PROXY=socks5://127.0.0.1", "socks5://127.0.0.1"},
		{"all_proxy=socks5h://me:secret@127.0.0.1:4002", "socks5h://127.0.0.1:4002"},
		// tailscaled does not use these.
		{"ALL_PROXY=http://127.0.0.1:4001", ""},
		{"ALL_PROXY=127.0.0.1:4001", ""},
		{"FTP_PROXY=http://127.0.0.1:4001", ""},
		// These are other proxies.
		{"HTTP_PROXY=http://127.0.0.1:4003", ""},
		{"HTTP_PROXY=https://127.0.0.1", ""},
		{"HTTP_PROXY=http://127.0.0.2:4001", ""},
		{"HTTP_PROXY=http://[::1]:4001", ""},
		{"HTTP_PROXY=http://10.0.0.1:4001", ""},
		{"HTTP_PROXY=http://proxy.lan:4001", ""},
		{"HTTP_PROXY=http://localhost.example:4001", ""},
		// 127.0.0.1 as the system's resolver also reads it.
		{"HTTP_PROXY=http://127.1:4001", "http://127.1:4001"},
		{"HTTP_PROXY=http://127.0.1:4001", "http://127.0.1:4001"},
		{"HTTP_PROXY=http://2130706433:4001", "http://2130706433:4001"},
		{"HTTP_PROXY=http://0x7F000001:4001", "http://0x7F000001:4001"},
		{"HTTP_PROXY=http://0x7f.0.0.1:4001", "http://0x7f.0.0.1:4001"},
		{"HTTP_PROXY=http://017700000001:4001", "http://017700000001:4001"},
		{"HTTP_PROXY=http://0177.0.0.01:4001", "http://0177.0.0.01:4001"},
		{"HTTP_PROXY=http://127.000.000.001:4001", "http://127.000.000.001:4001"},
		{"ALL_PROXY=socks5://0:4001", "socks5://0:4001"},
		{"HTTP_PROXY=http://[::ffff:7f00:1]:4001", "http://[::ffff:7f00:1]:4001"},
		// On Windows Go connects to 127.0.0.1 for these.
		{"HTTP_PROXY=http://[::]:4001", "http://[::]:4001"},
		{"HTTP_PROXY=http://[::%251]:4001", "http://[::%1]:4001"},
		// Our proxies do not listen there, so these are other programs'.
		{"HTTP_PROXY=http://127.2:4001", ""},
		{"HTTP_PROXY=http://127.255.255.254:4001", ""},
		{"HTTP_PROXY=http://2130706434:4001", ""},
		{"HTTP_PROXY=http://0x7f000002:4001", ""},
		// These are no addresses at all.
		{"HTTP_PROXY=http://127.0.0.256:4001", ""},
		{"HTTP_PROXY=http://127.0.0.0.1:4001", ""},
		{"HTTP_PROXY=http://127..1:4001", ""},
		{"HTTP_PROXY=http://0x:4001", ""},
		{"HTTP_PROXY=http://0b1111111.1:4001", ""},
		{"HTTP_PROXY=http://127.0.0.1_:4001", ""},
		{"HTTP_PROXY=http://4294967296:4001", ""},
		// A name is not looked up: this gap is known.
		{"HTTP_PROXY=http://localhost.localdomain:4001", ""},
		{"HTTP_PROXY=", ""},
		{"HTTP_PROXY=http://%zz", ""},
		{"NO_PROXY=127.0.0.1:4001", ""},
	} {
		var wantIgnored []string
		wantRest := []string{"A=1", tt.env, "B=2"}
		if tt.ignored != "" {
			wantIgnored, wantRest = []string{tt.ignored}, []string{"A=1", "B=2"}
		}
		rest, ignored := withoutOwn([]string{"A=1", tt.env, "B=2"}, ports)
		if !slices.Equal(rest, wantRest) || !slices.Equal(ignored, wantIgnored) {
			t.Errorf("%s: %q, ignored %q", tt.env, rest, ignored)
		}
	}
}

func TestControlEnvWithOwnProxies(t *testing.T) {
	const public = "https://control.example"
	cfg := new(Config)
	cfg.ports.Store(&[]int{4001, 4002})
	environ := []string{"HTTPS_PROXY=http://127.0.0.1:4001", "https_proxy=http://localhost:4002", "ALL_PROXY=socks5://127.0.0.1:4002"}

	// Only ours: like an environment without a proxy.
	c, err := cfg.controlPath(environ, public, account.Options{}, "")
	want := []string{"http://127.0.0.1:4001", "http://localhost:4002", "socks5://127.0.0.1:4002"}
	if err != nil || len(c.env) != 0 || c.inUse != "" || c.socks || !slices.Equal(c.ignored, want) {
		t.Errorf("%+v, %v", c, err)
	}
	// Another one next to ours is still used.
	c, _ = cfg.controlPath(append(slices.Clone(environ), "HTTPS_PROXY=http://web:80"), public, account.Options{}, "")
	if v, _ := last(c.env, "HTTPS_PROXY"); v != "http://web:80" || c.inUse != v || !slices.Equal(c.ignored, want) {
		t.Errorf("%+v", c)
	}
	// The user's own choice stays. Then nothing of the environment counts, so
	// nothing is ignored either.
	for proxy, inUse := range map[string]string{"http://127.0.0.1:4001": "http://127.0.0.1:4001", account.NoControlProxy: ""} {
		c, err = cfg.controlPath(environ, public, account.Options{ControlProxy: proxy}, "")
		if err != nil || c.ignored != nil || c.inUse != inUse {
			t.Errorf("%s: %+v, %v", proxy, c, err)
		}
	}
}

func TestDaemonWithOwnProxy(t *testing.T) {
	i := &Instance{cfg: new(Config)}
	str := func(s string) *string { return &s }
	ours := process{Proxy: str("http://127.0.0.1:4001")}
	if i.usesOwn(ours) {
		t.Error("there are no accounts")
	}
	ports := portsOf([]account.Account{{SocksPort: 4002, HTTPPort: 4001}, {SocksPort: 4001, HTTPPort: 1}})
	if !slices.Equal(ports, []int{1, 4001, 4002}) {
		t.Errorf("%v", ports)
	}
	i.cfg.ports.Store(&ports)
	if !i.usesOwn(ours) {
		t.Error("it goes on through our own proxy")
	}
	chosen := ours
	chosen.Options.ControlProxy = *ours.Proxy
	for _, p := range []process{{}, {Proxy: str("")}, {Proxy: str("http://127.0.0.1:4003")}, chosen} {
		if i.usesOwn(p) {
			t.Errorf("%+v is stopped, and the next one would be the same", p)
		}
	}
}

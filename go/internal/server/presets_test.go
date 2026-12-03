package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A preset copies a proxy with its password from one account to another. The
// password never leaves the layer, and is only in the private files for it.
func TestProxyPresets(t *testing.T) {
	const secret, proxy, plain = "a:secret/of@this test", "http://me@proxy.lan:3128", "socks5://127.0.0.1:1080"
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := c.add("one", "http://127.0.0.1:1"), c.add("two", "http://127.0.0.1:1")
	list := func() (p protocol.ProxyPresets) {
		t.Helper()
		c.must(protocol.MethodProxyPresets, struct{}{}, &p)
		if p.Presets == nil || p.Problem != "" {
			t.Errorf("the list is %+v", p)
		}
		return p
	}
	// What the account has on the disk.
	password := func(id string) string {
		t.Helper()
		files, err := filepath.Glob(filepath.Join(l.s.cfg.Dir(id), "control-proxy-*"))
		if err != nil || len(files) > 1 {
			t.Fatalf("%v, %v", files, err)
		}
		if len(files) == 0 {
			return ""
		}
		b, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	use := func(id, preset string) protocol.Options {
		t.Helper()
		c.must(protocol.MethodProxyPresetUse, protocol.ProxyPresetUseParams{ID: id, Preset: preset}, nil)
		return connect(t, root).account(id).Options
	}

	if p := list(); len(p.Presets) != 0 {
		t.Fatalf("a new folder has presets: %+v", p)
	}
	save := protocol.ProxyPresetSaveParams{ID: one.ID}
	for _, address := range []string{"", "none"} {
		c.control(protocol.ControlParams{ID: one.ID, Proxy: &address})
		c.wantCode(protocol.CodeState, protocol.MethodProxyPresetSave, save)
	}

	address, word := proxy, secret
	c.control(protocol.ControlParams{ID: one.ID, Proxy: &address, Password: &word})
	var saved protocol.ProxyPresets
	c.must(protocol.MethodProxyPresetSave, save, &saved)
	want := protocol.ProxyPreset{Name: "proxy.lan:3128", Proxy: proxy, Password: true}
	if len(saved.Presets) != 1 {
		t.Fatalf("saved %+v", saved)
	}
	id := saved.Presets[0].ID
	if want.ID = id; id == "" || saved.Presets[0] != want {
		t.Errorf("saved %+v, want %+v", saved.Presets[0], want)
	}
	if o := use(two.ID, id); o.ControlProxy != proxy || !o.ControlProxyPassword {
		t.Errorf("the second account has %+v", o)
	}
	if password(two.ID) != secret {
		t.Error("the second account has another password")
	}

	// A preset without a password takes the old one away.
	address = plain
	c.control(protocol.ControlParams{ID: one.ID, Proxy: &address})
	var both protocol.ProxyPresets
	c.must(protocol.MethodProxyPresetSave, protocol.ProxyPresetSaveParams{ID: one.ID, Name: " at home "}, &both)
	home := ""
	for _, p := range both.Presets {
		if p.Name == "at home" && p.Proxy == plain && !p.Password {
			home = p.ID
		}
	}
	if len(both.Presets) != 2 || home == "" {
		t.Fatalf("saved %+v", both)
	}
	if o := use(two.ID, home); o.ControlProxy != plain || o.ControlProxyPassword || password(two.ID) != "" {
		t.Errorf("the second account still has a password: %+v", o)
	}
	use(two.ID, id)

	// The next layer has them, without the account that they came from.
	c.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: one.ID}, nil)
	said, log := c.raw.String(), l.log.String()
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	if p := list(); len(p.Presets) != 2 {
		t.Errorf("after a restart: %+v", p)
	}

	// A removed preset does not change who has used it.
	var left protocol.ProxyPresets
	c.must(protocol.MethodProxyPresetRemove, protocol.ProxyPresetParams{Preset: id}, &left)
	if len(left.Presets) != 1 || left.Presets[0].ID != home {
		t.Errorf("after the removal: %+v", left)
	}
	if o := c.account(two.ID).Options; o.ControlProxy != proxy || password(two.ID) != secret {
		t.Errorf("the removal changed the account: %+v", o)
	}
	for _, gone := range []string{id, "", "../accounts"} {
		c.wantCode(protocol.CodeNotFound, protocol.MethodProxyPresetRemove, protocol.ProxyPresetParams{Preset: gone})
		c.wantCode(protocol.CodeNotFound, protocol.MethodProxyPresetUse, protocol.ProxyPresetUseParams{ID: two.ID, Preset: gone})
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodProxyPresetUse, protocol.ProxyPresetUseParams{ID: "x", Preset: home})
	c.wantCode(protocol.CodeNotFound, protocol.MethodProxyPresetSave, protocol.ProxyPresetSaveParams{ID: "x"})

	// One file that cannot be read hides nothing else.
	bad := filepath.Join(root, "proxy-presets", "bad.json")
	if err := os.WriteFile(bad, []byte("the-other-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	var p protocol.ProxyPresets
	c.must(protocol.MethodProxyPresets, struct{}{}, &p)
	if len(p.Presets) != 1 || !strings.Contains(p.Problem, "bad.json") {
		t.Errorf("with a damaged file: %+v", p)
	}

	said += c.raw.String()
	log += l.log.String()
	for what, text := range map[string]string{"a message": said, "the layer's log": log} {
		for _, form := range []string{secret, "a%3Asecret", "the-other-secret"} {
			if strings.Contains(text, form) {
				t.Errorf("%s has %q", what, form)
			}
		}
	}
	for _, path := range regularFiles(t, root) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		private := strings.HasPrefix(filepath.Base(path), "control-proxy-") || filepath.Base(filepath.Dir(path)) == "proxy-presets"
		if !private && strings.Contains(string(b), secret) {
			t.Errorf("%s has the password", path)
		}
	}
}

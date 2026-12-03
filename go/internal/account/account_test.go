package account

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestStore(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Add(" work ", "http://headscale.lan:8080", notBusy)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Add("home", "", notBusy)
	if err != nil {
		t.Fatal(err)
	}
	ports := map[int]bool{a.SocksPort: true, a.HTTPPort: true, b.SocksPort: true, b.HTTPPort: true}
	if len(ports) != 4 || ports[0] || a.ID == b.ID || a.Name != "work" || a.Enabled {
		t.Fatalf("accounts %+v and %+v", a, b)
	}
	if err := s.SetEnabled(a.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnabled("nobody", true); err == nil {
		t.Error("an unknown account was enabled")
	}
	if err := s.Rename(a.ID, "office"); err != nil {
		t.Fatal(err)
	}
	if err := s.Rename("nobody", "x"); err == nil {
		t.Error("an unknown account was renamed")
	}
	if err := s.Remove(b.ID); err != nil {
		t.Fatal(err)
	}
	again, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a.Enabled, a.Name = true, "office"
	if l := again.List(); len(l) != 1 || l[0] != a {
		t.Errorf("read back %+v, want %+v", l, a)
	}
	if fi, err := os.Stat(filepath.Join(root, "accounts.json")); err != nil {
		t.Error(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode())
	}
}

// A port that no account has any more is kept in the same step that drops it,
// until it is given up.
func TestClosedPorts(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Add("a", "", notBusy)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Add("b", "", notBusy)
	if err != nil {
		t.Fatal(err)
	}
	want := func(when string, want ...ClosedPort) {
		t.Helper()
		again, err := Open(root) // what the next layer finds after a crash
		if err != nil {
			t.Fatal(err)
		}
		for name, s := range map[string]*Store{"in memory": s, "in the file": again} {
			if got := s.Closed(); !slices.Equal(got, want) {
				t.Errorf("%s, %s: %+v, want %+v", when, name, got, want)
			}
		}
	}
	if err := s.Rename(a.ID, "c"); err != nil {
		t.Fatal(err)
	}
	want("nothing is gone")
	if err := s.Remove(b.ID); err != nil {
		t.Fatal(err)
	}
	gone := []ClosedPort{{b.SocksPort, b.ID}, {b.HTTPPort, b.ID}}
	want("after the removal", gone...)
	// Whatever changes ports goes through save, see also TestSetPorts.
	old := a.HTTPPort
	if err := s.change(a.ID, func(a *Account) { a.HTTPPort = a.SocksPort + 1 }); err != nil {
		t.Fatal(err)
	}
	if a.SocksPort+1 != old {
		gone = append(gone, ClosedPort{old, a.ID})
	}
	want("after another port", gone...)
	if err := s.GiveUp([]int{b.SocksPort, 1}); err != nil {
		t.Fatal(err)
	}
	want("after one was given up", gone[1:]...)

	// A folder with this name gets deleted, so nothing wrong is accepted.
	for _, bad := range []string{`{"port":1,"account":".."}`, `{"port":1}`, `{"port":0,"account":"0123456789ab"}`, `{"port":65536,"account":"0123456789ab"}`} {
		root := t.TempDir()
		text := `{"version":1,"accounts":[],"closed_ports":[` + bad + `]}`
		if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(root); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestAddRefuses(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{" ", ""}, {"a", "ftp://x"}, {"a", "headscale.lan"}, {"a", "https://"}} {
		if _, err := s.Add(c[0], c[1], notBusy); err == nil {
			t.Errorf("Add(%q, %q) worked", c[0], c[1])
		}
	}
	// All of these are first-class targets.
	for _, u := range []string{"http://127.0.0.1:1", "http://10.0.0.1", "http://100.64.0.1:8080", "http://[fd7a::1]", "http://headscale", "https://hs.ts.net"} {
		if _, err := s.Add("a", u, notBusy); err != nil {
			t.Errorf("Add(%q): %v", u, err)
		}
	}
}

func TestOpenKeepsABadFile(t *testing.T) {
	for _, bad := range []string{"", "{", `{"version":99,"accounts":[]}`,
		`{"version":1,"accounts":[{"id":""}]}`, `{"version":1,"accounts":[{"id":".."}]}`,
		`{"version":1,"accounts":[{"id":"0123456789ab"},{"id":"0123456789ab"}]}`} {
		root := t.TempDir()
		path := filepath.Join(root, "accounts.json")
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(root); err == nil {
			t.Errorf("%q was accepted", bad)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != bad {
			t.Errorf("%q became %q, %v", bad, b, err)
		}
	}
}

func TestLANAuthDelayDefaultsOnEvenIfDamaged(t *testing.T) {
	for _, raw := range []string{`{}`, `{"lan_auth_delay_off":null}`, `{"lan_auth_delay_off":"yes"}`, `{"lan_auth_delay_off":1}`} {
		root := t.TempDir()
		text := `{"version":1,"accounts":[{"id":"0123456789ab","name":"a","socks_port":20001,"http_port":20002,"options":` + raw + `}]}`
		if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(root)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got := s.List()[0].Options.LANAuthDelayOff; got {
			t.Errorf("%s: LANAuthDelayOff = %v, want false (pause on)", raw, got)
		}
	}
	root := t.TempDir()
	text := `{"version":1,"accounts":[{"id":"0123456789ab","name":"a","socks_port":20001,"http_port":20002,"options":{"lan_auth_delay_off":true}}]}`
	if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if !s.List()[0].Options.LANAuthDelayOff {
		t.Error("explicit true was lost")
	}
}

// Which proxy a client gets: SOCKS5 first, HTTP only where SOCKS5 cannot work
// (a password and a client without a SOCKS5 login), and then only if it is on.
func TestPick(t *testing.T) {
	for _, tt := range []struct {
		httpOff, password, socksLogin bool
		want                          Route
		err                           error
	}{
		{false, false, false, Route{true, 1055}, nil},
		{true, false, false, Route{true, 1055}, nil},
		{false, true, true, Route{true, 1055}, nil},
		{true, true, true, Route{true, 1055}, nil},
		{false, true, false, Route{false, 1056}, nil},
		{true, true, false, Route{}, ErrNeedsHTTP},
	} {
		a := Account{SocksPort: 1055, HTTPPort: 1056}
		a.Options.HTTPOff = tt.httpOff
		if tt.password {
			a.Options.ProxyAuth = "rev"
		}
		got, err := a.Pick(tt.socksLogin)
		if got != tt.want || err != tt.err {
			t.Errorf("%+v: got %+v, %v", tt, got, err)
		}
	}
}

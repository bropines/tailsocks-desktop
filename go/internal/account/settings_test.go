package account

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRestartLimit(t *testing.T) {
	var s Settings
	if got := s.RestartLimit(); got != 5 {
		t.Errorf("the default is %d", got)
	}
	for _, n := range []int{0, 1, 5, 99} {
		if err := s.SetRestartLimit(n); err != nil || s.RestartLimit() != n || s.Restarts == 0 {
			t.Errorf("%d: %+v, %v", n, s, err)
		}
	}
	for _, n := range []int{-1, 100} {
		if err := s.SetRestartLimit(n); err == nil || s.RestartLimit() != 99 {
			t.Errorf("%d: %+v, %v", n, s, err)
		}
	}
}

func TestParsePorts(t *testing.T) {
	text, ports, err := ParsePorts(" 5555; UDP:1234\ttcp:80,5555 ")
	want := []Port{{false, 5555}, {true, 1234}, {false, 80}}
	if err != nil || text != "5555,udp:1234,80" || !slices.Equal(ports, want) {
		t.Errorf("%q, %v, %v", text, ports, err)
	}
	if again, _, err := ParsePorts(text); err != nil || again != text {
		t.Errorf("%q, %v", again, err)
	}
	if text, ports, err := ParsePorts(" , "); err != nil || text != "" || ports != nil {
		t.Errorf("nothing: %q, %v, %v", text, ports, err)
	}
	for _, wrong := range []string{"0", "65536", "-1", "web", "sctp:80", "udp:", ":80", "80:tcp", "80 x"} {
		if text, _, err := ParsePorts(wrong); err == nil {
			t.Errorf("%q is %q", wrong, text)
		}
	}
}

// Only true turns the protection off, and the rest of the file is still read.
func TestDamagedOpenUDP(t *testing.T) {
	for value, want := range map[string]bool{
		"true": true, "false": false, "null": false, "1": false, `"true"`: false, `"open"`: false, "{}": false, "[true]": false,
	} {
		var s Settings
		err := json.Unmarshal([]byte(`{"open_udp": `+value+`, "strict": true}`), &s)
		if err != nil || bool(s.OpenUDP) != want || !s.Strict {
			t.Errorf("%s: %+v, %v", value, s, err)
		}
	}
}

// The stop that the user chose in advance is kept with its reason, until the
// account is started.
func TestStopForReach(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Add("a", "", notBusy)
	if err != nil {
		t.Fatal(err)
	}
	want := func(step string, err error, enabled bool, why, code string) {
		t.Helper()
		again, oerr := Open(root)
		if err != nil || oerr != nil {
			t.Fatal(step, err, oerr)
		}
		if got := again.List()[0]; got.Enabled != enabled || got.ReachStopped != why || got.ReachStoppedCode != code {
			t.Errorf("%s: %+v", step, got)
		}
	}
	want("started", s.SetEnabled(a.ID, true), true, "", "")
	want("stopped by the layer", s.StopForReach(a.ID, "the disk is full", "disk"), false, "the disk is full", "disk")
	want("stopped by the user too", s.SetEnabled(a.ID, false), false, "the disk is full", "disk")
	want("started again", s.SetEnabled(a.ID, true), true, "", "")
}

// A file from before these settings gives the defaults, and they are kept.
func TestOldFile(t *testing.T) {
	root := t.TempDir()
	old := `{"version": 1, "accounts": [{"id": "0123456789ab", "name": "Home", "socks_port": 1055,
		"http_port": 1056, "enabled": true, "options": {"kill_switch": true}}]}`
	if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	want := Account{
		ID: "0123456789ab", Name: "Home", SocksPort: 1055, HTTPPort: 1056, Enabled: true,
		Options: Options{KillSwitch: true},
	}
	if list := s.List(); len(list) != 1 || list[0] != want || list[0].Options.ControlPort80 {
		t.Fatalf("%+v", list)
	}
	want.Settings = Settings{Restarts: 2, OpenHTTP: true, Strict: true, OpenPorts: "22", OpenUDP: true}
	if err := s.SetSettings(want.ID, want.Settings); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(root); err != nil || s.List()[0] != want {
		t.Errorf("%+v, %v", s.List(), err)
	}
}

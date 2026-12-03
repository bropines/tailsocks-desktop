package account

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The port is the account's also while the proxy is off, and an old one stays
// closed.
func TestDriveProxyPort(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	free := func(int) error { return nil }
	one, err := s.Add("one", "", free)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Add("two", "", free)
	if err != nil {
		t.Fatal(err)
	}
	port, err := s.FreePort(free)
	if err == nil {
		err = s.SetDriveProxy(one.ID, Settings{DriveOn: true, DrivePort: port})
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, taken := range []int{port, one.SocksPort, two.HTTPPort} {
		if err := s.SetDriveProxy(two.ID, Settings{DrivePort: taken}); err == nil {
			t.Errorf("port %d is used twice", taken)
		}
	}
	for _, id := range []string{one.ID, two.ID} {
		if _, err := s.ChoosePorts(id, &port, nil, free); err == nil || !strings.Contains(err.Error(), "WebDAV") {
			t.Errorf("a proxy gets the port: %v", err)
		}
	}
	if err := s.SetDriveProxy(one.ID, Settings{DrivePort: port}); err != nil { // off
		t.Fatal(err)
	}
	if a, err := s.get(one.ID); err != nil || !slices.Contains(a.AllPorts(), port) || len(s.Closed()) != 0 || !s.taken()[port] {
		t.Errorf("while it is off: %v, closed: %v", a.AllPorts(), s.Closed())
	}
	other, err := s.FreePort(free)
	if err == nil {
		err = s.SetDriveProxy(one.ID, Settings{DrivePort: other})
	}
	if err != nil {
		t.Fatal(err)
	}
	if want := []ClosedPort{{port, one.ID}}; !slices.Equal(s.Closed(), want) {
		t.Errorf("closed: %v, want %v", s.Closed(), want)
	}
	if err := s.Remove(one.ID); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.Closed(), ClosedPort{other, one.ID}) {
		t.Errorf("after the account was removed: %v", s.Closed())
	}
}

// A protection is on if its value is missing or damaged, and the proxy off.
func TestOnlyTrueOpensTheDriveProxy(t *testing.T) {
	var s Settings
	if err := json.Unmarshal([]byte(`{"drive_port": 5}`), &s); err != nil || s != (Settings{DrivePort: 5}) ||
		bool(s.DriveOn || s.DriveRedirects || s.DriveAnyPages) {
		t.Errorf("an old file: %+v, %v", s, err)
	}
	for text, want := range map[string]OnlyTrue{
		"true": true, "false": false, "1": false, `"true"`: false, "null": false, `{"a": 1}`: false,
	} {
		for key, is := range map[string]func(Settings) OnlyTrue{
			"drive_on":        func(s Settings) OnlyTrue { return s.DriveOn },
			"drive_redirects": func(s Settings) OnlyTrue { return s.DriveRedirects },
			"drive_any_pages": func(s Settings) OnlyTrue { return s.DriveAnyPages },
		} {
			var s Settings
			if err := json.Unmarshal([]byte(`{"`+key+`": `+text+`}`), &s); err != nil || is(s) != want {
				t.Errorf("%s is %s: %+v, %v", key, text, s, err)
			}
		}
	}
	all := Settings{DriveOn: true, DriveRedirects: true, DriveAnyPages: true}
	b, err := json.Marshal(all)
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if s.DrivePort = 0; err != nil || s != all {
		t.Errorf("%s: %+v, %v", b, s, err)
	}
}

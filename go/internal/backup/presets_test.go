package backup

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// contentsBefore are the fields of the version without saved proxies. Its
// decoder was the same as decode.
type contentsBefore struct {
	Version  string                     `json:"app_version"`
	App      map[string]json.RawMessage `json:"app"`
	Accounts []Account                  `json:"accounts"`
}

func TestPresetsInAFile(t *testing.T) {
	quick(t)
	old := example()
	plain, err := encode(old)
	if err != nil || strings.Contains(string(plain), "proxy_presets") {
		t.Errorf("without presets the file is another one than before: %v", err)
	}
	want := example()
	want.Presets = []Preset{{"work", "http://me@proxy.lan:3128", "marker"}, {"home", "socks5://127.0.0.1:1080", ""}}
	file, err := Seal(want, "secret", anyLogin)
	if err != nil || strings.Contains(string(file), "marker") {
		t.Fatalf("sealed: %v", err)
	}
	if got, err := Open(file, "secret", anyLogin); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("opened: %v", err)
	}

	// An older version refuses it, and opens one without them.
	if plain, err = encode(want); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		plain   string
		refused bool
	}{{string(plain), true}, {strings.Split(string(plain), `,"proxy_presets"`)[0] + "}", false}} {
		d := json.NewDecoder(strings.NewReader(tt.plain))
		d.DisallowUnknownFields()
		if err := d.Decode(&contentsBefore{}); (err != nil) != tt.refused {
			t.Errorf("an older version says %v, want an error: %v", err, tt.refused)
		}
	}

	replaced := func(old, new string) string {
		if strings.Count(string(plain), old) != 1 {
			t.Fatalf("%q is not there once", old)
		}
		return strings.Replace(string(plain), old, new, 1)
	}
	home := `{"name":"home","proxy":"socks5://127.0.0.1:1080","password":""}`
	for what, text := range map[string]string{
		"a new field":                replaced(`"name":"home"`, `"more":1,"name":"home"`),
		"a missing password":         replaced(`:1080","password":""`, `:1080"`),
		"an empty list":              strings.Split(string(plain), `,"proxy_presets"`)[0] + `,"proxy_presets":[]}`,
		"twice":                      replaced(home, home+","+home),
		"a password in the address":  replaced("me@proxy.lan:3128", "me:marker@proxy.lan:3128"),
		"a password without a login": replaced("me@proxy.lan:3128", "proxy.lan:3128"),
		"no address":                 replaced("socks5://127.0.0.1:1080", "none"),
		"a key":                      replaced(`"marker"`, `"tskey-marker"`),
		"a long name":                replaced(`"work"`, `"`+strings.Repeat("x", maxText+1)+`"`),
	} {
		file, err := seal([]byte(text), "secret")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Open(file, "secret", anyLogin); code(err) != protocol.CodeBackupFile || strings.Contains(err.Error(), "marker") {
			t.Errorf("%s: %v", what, err)
		}
	}
	want.Presets = make([]Preset, maxPresets+1)
	if _, err := Seal(want, "secret", anyLogin); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("too many: %v", err)
	}
}

// No two cases get mixed up, and nothing that is shown has a login.
func TestPresetChanges(t *testing.T) {
	const proxy, other = "http://marker-user@proxy.lan:3128", "socks5://other.lan:1080"
	here := []account.Preset{
		{ID: "1", Name: "same", Proxy: proxy, Password: "marker"},
		{ID: "2", Name: "login", Proxy: "http://marker-user@login.lan:1", Password: "marker"},
		{ID: "3", Name: "two", Proxy: "socks5://two.lan:1"},
		{ID: "4", Name: "two", Proxy: "socks5://two.lan:2"},
		{ID: "5", Name: "file", Proxy: "socks5://file.lan:1"},
	}
	saved := []Preset{
		{"same", proxy, "marker"},
		{"renamed", proxy, "marker"},
		{"login", "http://marker-user@login.lan:1", "marker-new"},
		{"new", "http://marker-else@proxy.lan:3128", "marker"},
		{"two", other, ""},
		{"file", "socks5://file.lan:2", ""},
		{"file", "socks5://file.lan:3", ""},
		{"same", "socks5://same.lan:1", ""},
		{"free", "socks5://free.lan:1", ""},
	}
	want := []protocol.BackupPreset{
		{Name: "same", Proxy: "http://proxy.lan:3128", Login: true, Action: "same", Here: "same"},
		{Name: "renamed", Proxy: "http://proxy.lan:3128", Login: true, Action: "same", Here: "same"},
		{Name: "login", Proxy: "http://login.lan:1", Login: true, Action: "replace", Here: "login", Now: "http://login.lan:1"},
		{Name: "new", Proxy: "http://proxy.lan:3128", Login: true, Action: "add", Here: "same"},
		{Name: "two", Proxy: other, Action: "several"},
		{Name: "file", Proxy: "socks5://file.lan:2", Action: "several"},
		{Name: "file", Proxy: "socks5://file.lan:3", Action: "several"},
		{Name: "same", Proxy: "socks5://same.lan:1", Action: "several"}, // the file has two of them
		{Name: "free", Proxy: "socks5://free.lan:1", Action: "add"},
	}
	changes := PresetChanges(here, saved)
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("got  %+v\nwant %+v", changes, want)
	}
	if b, _ := json.Marshal(changes); strings.Contains(string(b), "marker") {
		t.Errorf("a login is shown: %s", b)
	}

	kept, err := MergePresets(here, saved, changes, nil)
	if err != nil || len(kept) != 2 || kept[0].Preset.Name != "new" || kept[1].Preset.Name != "free" || kept[0].Replaces+kept[1].Replaces != "" {
		t.Errorf("without a yes: %d, %v", len(kept), err)
	}
	all, err := MergePresets(here, saved, changes, []int{2})
	if err != nil || len(all) != 3 || all[0].Replaces != "2" || all[0].Preset.Password != "marker-new" {
		t.Errorf("with a yes: %d, %v", len(all), err)
	}
	for _, replace := range [][]int{{-1}, {9}, {0}, {3}, {4}, {2, 2}} {
		if _, err := MergePresets(here, saved, changes, replace); code(err) != protocol.CodeBadRequest {
			t.Errorf("%v: %v", replace, err)
		}
	}

	plan := PresetPlan("hash", here, changes)
	renewed := append([]account.Preset{{ID: "6", Name: "same", Proxy: proxy, Password: "marker"}}, here[1:]...)
	if plan == PresetPlan("other", here, changes) || plan == PresetPlan("hash", renewed, changes) || plan == PresetPlan("hash", here, changes[1:]) {
		t.Error("something else has the same plan")
	}
}

func TestPresetsOfLeavesOutTheSame(t *testing.T) {
	p := account.Preset{ID: "1", Name: "a", Proxy: "socks5://a.lan:1"}
	q := p
	q.ID = "2"
	if got := PresetsOf([]account.Preset{p, q}); len(got) != 1 {
		t.Errorf("there are %d", len(got))
	}
}

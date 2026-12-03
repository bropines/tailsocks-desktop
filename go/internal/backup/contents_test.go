package backup

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func anyLogin(protocol.ProxyAuth) error { return nil }

func example() Contents {
	return Contents{
		Version: "0.2.0",
		App:     map[string]json.RawMessage{"theme": json.RawMessage(`"dark"`), "scale": json.RawMessage("120"), "show_news": json.RawMessage("true")},
		Accounts: []Account{{
			Name: "Home", ControlURL: "http://headscale.lan:8080",
			Settings: Settings{
				KillSwitch: true, KillSwitchAllow: "10.0.0.0/8", DNSServers: "192.168.1.1,9.9.9.9",
				ControlProxy: "socks5://me@proxy.lan:1080", OpenSocks: true, OpenPorts: "5555,udp:1234", RestartLimit: 7,
			},
			Prefs:                &account.LoginPrefs{ShieldsUp: true},
			ProxyAuth:            &protocol.ProxyAuth{User: "user", Password: "marker of the proxy"},
			ControlProxyPassword: "marker of the control proxy",
		}},
	}
}

func TestSealAndOpen(t *testing.T) {
	quick(t)
	want := example()
	file, err := Seal(want, "marker of the password", anyLogin)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(file), "marker") {
		t.Error("a password can be read in the file")
	}
	got, err := Open(file, "marker of the password", anyLogin)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	plain, err := unseal(file, "marker of the password")
	if err != nil || !strings.Contains(string(plain), "marker of the proxy") || !strings.Contains(string(plain), "marker of the control proxy") {
		t.Errorf("CONTROL: the passwords of the proxies are missing: %v", err)
	}
	if strings.Contains(string(plain), "marker of the password") {
		t.Error("the backup has its own password")
	}
	no := errors.New("not this login")
	if _, err := Open(file, "marker of the password", func(protocol.ProxyAuth) error { return no }); code(err) != protocol.CodeBackupFile {
		t.Errorf("with a login that cannot be used: %v", err)
	}
}

// The texts are those of the app's test of portable.rs.
func TestLayoutsOfTheApp(t *testing.T) {
	check := func(key, text string) error {
		b, _ := json.Marshal(text)
		return CheckApp(map[string]json.RawMessage{key: b})
	}
	for _, text := range []string{"columns=2", "columns=0;tiles=", "columns=4;tiles=exit@+,radar;known=", "columns=0;tiles=exit;shared=settings"} {
		if err := check("home_layout_all", text); err != nil {
			t.Errorf("%s: %v", text, err)
		}
		if check("theme", text) == nil {
			t.Errorf("%s is accepted as something else", text)
		}
	}
	for _, text := range []string{"", "dark", "columns=5", "columns=0;tiles=exit@0a1b2c3d4e5f", "columns=0;tiles=tskey-auth-marker", "columns=0;more=exit", "columns=0;tiles=" + strings.Repeat("x", maxText)} {
		if err := check("home_layout_all", text); err == nil || strings.Contains(err.Error(), "marker") {
			t.Errorf("%.60s: %v", text, err)
		}
	}
}

// A missing protection is not "off", and nobody reads a value in another way.
func TestWrongContentsAreRefused(t *testing.T) {
	quick(t)
	good, err := encode(example())
	if err != nil {
		t.Fatal(err)
	}
	replaced := func(old, new string) string {
		if strings.Count(string(good), old) != 1 {
			t.Fatalf("%q is not there once", old)
		}
		return strings.Replace(string(good), old, new, 1)
	}
	for _, tt := range []struct{ what, reason, plain string }{
		{"a new field", `"secret_field"`, replaced(`"kill_switch":true,`, `"kill_switch":true,"secret_field":"marker",`)},
		{"a new field of the file", `"more"`, replaced(`{"app_version"`, `{"more":1,"app_version"`)},
		{"a missing field", "as TailSocks writes", replaced(`"kill_switch":true,`, "")},
		{"a field twice", "as TailSocks writes", replaced(`"kill_switch":true,`, `"kill_switch":true,"kill_switch":false,`)},
		{"another case", "as TailSocks writes", replaced(`"kill_switch":true,`, `"Kill_Switch":true,`)},
		{"null", "as TailSocks writes", replaced(`"kill_switch":true,`, `"kill_switch":null,`)},
		{"another type", "wrong type", replaced(`"kill_switch":true,`, `"kill_switch":"marker",`)},
		{"a space", "as TailSocks writes", string(good) + " "},
		{"more after it", "damaged", string(good) + "{}"},
		{"no JSON", "damaged", "marker"},
		{"wrong ports", "list of ports", replaced(`"5555,udp:1234"`, `"5555,marker"`)},
		{"ports in another form", "list of ports", replaced(`"5555,udp:1234"`, `"5555, udp:1234"`)},
		{"wrong networks", "list of networks", replaced(`"10.0.0.0/8"`, `"0.0.0.0/0x"`)},
		{"wrong servers", "list of DNS servers", replaced(`"192.168.1.1,9.9.9.9"`, `"100.100.100.100"`)},
		{"a password in the address", "proxy for the control server", replaced("me@proxy.lan", "me:marker@proxy.lan")},
		{"a wrong server", "http", replaced("http://headscale.lan", "ftp://headscale.lan")},
		{"no name", "name", replaced(`"name":"Home"`, `"name":""`)},
		{"restarts", "restarts", replaced(`"restart_limit":7`, `"restart_limit":100`)},
		{"a long text", "too long", replaced(`"name":"Home"`, `"name":"`+strings.Repeat("x", maxText+1)+`"`)},
		{"a path of the app", `"scale"`, replaced(`"scale":120`, `"scale":"/usr/bin/marker"`)},
	} {
		file, err := seal([]byte(tt.plain), "secret")
		if err != nil {
			t.Fatal(err)
		}
		c, err := Open(file, "secret", anyLogin)
		if code(err) != protocol.CodeBackupFile || !strings.Contains(err.Error(), tt.reason) || !reflect.DeepEqual(c, Contents{}) {
			t.Errorf("%s: %+v, %v", tt.what, c, err)
		} else if strings.Contains(err.Error(), "marker") {
			t.Errorf("%s: the error has a value of the file: %v", tt.what, err)
		}
	}
	file, _ := seal(good, "secret")
	if _, err := Open(file, "secret", anyLogin); err != nil {
		t.Errorf("CONTROL: %v", err)
	}
}

// Into every text field, when a file is made and when one is read.
func TestNoKeyInAnyField(t *testing.T) {
	quick(t)
	texts := map[string]func(c *Contents, text string){
		"version":      func(c *Contents, text string) { c.Version = text },
		"name":         func(c *Contents, text string) { c.Accounts[0].Name = text },
		"server":       func(c *Contents, text string) { c.Accounts[0].ControlURL = "http://lan/?k=" + text },
		"proxy":        func(c *Contents, text string) { c.Accounts[0].Settings.ControlProxy = "socks5://" + text + "@lan:1" },
		"its password": func(c *Contents, text string) { c.Accounts[0].ControlProxyPassword = text },
		"networks":     func(c *Contents, text string) { c.Accounts[0].Settings.KillSwitchAllow = text },
		"servers":      func(c *Contents, text string) { c.Accounts[0].Settings.DNSServers = text },
		"doh":          func(c *Contents, text string) { c.Accounts[0].Settings.ProxyDoH = "https://dns.example/" + text },
		"ports":        func(c *Contents, text string) { c.Accounts[0].Settings.OpenPorts = text },
		"user":         func(c *Contents, text string) { c.Accounts[0].ProxyAuth.User = text },
		"password":     func(c *Contents, text string) { c.Accounts[0].ProxyAuth.Password = text },
		"app's setting": func(c *Contents, text string) {
			c.App = map[string]json.RawMessage{"theme": json.RawMessage(`"` + text + `"`)}
		},
		"app's name": func(c *Contents, text string) { c.App = map[string]json.RawMessage{text: json.RawMessage("1")} },
		"saved proxy's name": func(c *Contents, text string) {
			c.Presets = []Preset{{text, "socks5://me@lan:1", "word"}}
		},
		"saved proxy": func(c *Contents, text string) {
			c.Presets = []Preset{{"work", "socks5://" + text + "@lan:1", "word"}}
		},
		"saved proxy's password": func(c *Contents, text string) {
			c.Presets = []Preset{{"work", "socks5://me@lan:1", text}}
		},
	}
	// Every text of the contents must be above, also a new one.
	var count func(typ reflect.Type) int
	count = func(typ reflect.Type) (n int) {
		switch typ.Kind() {
		case reflect.String:
			return 1
		case reflect.Pointer, reflect.Slice:
			return count(typ.Elem())
		case reflect.Map: // of the app
			return 2
		case reflect.Struct:
			for i := range typ.NumField() {
				n += count(typ.Field(i).Type)
			}
		}
		return n
	}
	if n := count(reflect.TypeFor[Contents]()); n != len(texts) {
		t.Errorf("the contents have %d texts, and %d are looked at", n, len(texts))
	}
	for _, key := range []string{"tskey-auth-marker", "TSKEY-client-marker", "hskey-auth-marker", "tskey%2Dauth-marker", "tskey%252Dauth-marker", "privkey:marker", "nlpriv:marker", "nodekey:marker"} {
		for what, set := range texts {
			c := example()
			set(&c, key)
			_, err := Seal(c, "secret", anyLogin)
			if err == nil || strings.Contains(err.Error(), "marker") {
				t.Errorf("%s: %s can be written: %v", what, key, err)
			}
			plain, err := encode(c)
			if err != nil {
				t.Fatal(err)
			}
			file, err := seal(plain, "secret")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Open(file, "secret", anyLogin); code(err) != protocol.CodeBackupFile || strings.Contains(err.Error(), "marker") {
				t.Errorf("%s: %s can be read: %v", what, key, err)
			}
		}
	}
	for _, plain := range []string{"my tskey", "100%", "a%2Fb", "пароль", "hskey"} {
		if hasKey(plain) {
			t.Errorf("CONTROL: %q is no key", plain)
		}
	}
}

// A new setting of an account has to be looked at: it goes into Settings, or
// into this list with its reason.
func TestEverySettingIsDecided(t *testing.T) {
	leftOut := []string{
		"ProxyAuth", "ControlProxySecret", "DriveAuth", // only the names of the files with passwords
		"ByeDPIPort", "ByeDPIFlags", "ByeDPINoIPv6", "ByeDPIProgram", // it is started with the user's rights
		"DriveOn", "DrivePort", "DriveReadOnly", "DriveRedirects", "DriveAnyPages", // WebDAV
		"ManagedPortOpen",                                        // depends on paired devices and other local programs
		"LAN", "LANAuthDelayOff", "LANReturn", "LANThisComputer", // only a user who sees the network changes it
		"PACPort", "PACOn", "PACDomains", "PACCGNAT", // the PAC file has a port of this computer
		"TrustedOn", "TrustedNetworks", // the networks of this computer
		"ExitDirectAuto", // it may leave the exit node, so only a user who sees this computer turns it on
	}
	in := map[string]bool{}
	for f := range reflect.TypeFor[Settings]().Fields() {
		in[f.Name] = true
	}
	in["Restarts"] = true // RestartLimit
	for _, typ := range []reflect.Type{reflect.TypeFor[account.Options](), reflect.TypeFor[account.Settings]()} {
		for f := range typ.Fields() {
			left := false
			for _, name := range leftOut {
				left = left || f.Name == name
			}
			if left == in[f.Name] {
				t.Errorf("%v.%s: in a backup %v, left out %v", typ, f.Name, in[f.Name], left)
			}
		}
	}
	if settings := toMap(Settings{}); len(settings) != len(fields) {
		t.Errorf("%d of %d settings have their risk", len(fields), len(settings))
	} else {
		for _, f := range fields {
			if settings[f.key] == nil {
				t.Errorf("there is no setting %q", f.key)
			}
		}
	}
	if prefs := toMap(account.LoginPrefs{}); len(prefs) != len(prefsFields) {
		t.Errorf("%d of %d settings of tailscaled have their risk", len(prefsFields), len(prefs))
	}

	// What is left out stays, and everything else is read and written.
	var o account.Options
	var s account.Settings
	fill := func(v reflect.Value) {
		for i := range v.NumField() {
			switch f := v.Field(i); f.Kind() {
			case reflect.Bool:
				f.SetBool(true)
			case reflect.String:
				f.SetString("x")
			case reflect.Int:
				f.SetInt(7)
			}
		}
	}
	fill(reflect.ValueOf(&o).Elem())
	fill(reflect.ValueOf(&s).Elem())
	gotO, gotS := account.Options{}, account.Settings{}
	if err := settingsOf(o, s).apply(&gotO, &gotS); err != nil {
		t.Fatal(err)
	}
	for _, name := range leftOut {
		for _, v := range []reflect.Value{reflect.ValueOf(&o).Elem(), reflect.ValueOf(&s).Elem()} {
			if f := v.FieldByName(name); f.IsValid() {
				f.SetZero()
			}
		}
	}
	if gotO != o || gotS != s {
		t.Errorf("got %+v and %+v, want %+v and %+v", gotO, gotS, o, s)
	}
}

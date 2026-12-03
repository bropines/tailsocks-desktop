package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	maxAccounts = 50
	maxText     = 4096 // bytes
	maxApp      = 200
)

// Contents are everything that is in a file. A field without omitempty is in
// every file, so a missing one is never taken for "off", see decode. A new
// field needs a new version, because this one refuses the file.
type Contents struct {
	Version  string                     `json:"app_version"`
	App      map[string]json.RawMessage `json:"app"`
	Accounts []Account                  `json:"accounts"`
	// Presets are missing if there are none, as in a file of an older version.
	// That says nothing about those that are here: no import deletes one
	// because the file does not have it. An older version does not know the
	// field, and refuses the whole file.
	Presets []Preset `json:"proxy_presets,omitempty"`
}

type Account struct {
	Name       string   `json:"name"`
	ControlURL string   `json:"control_url"`
	Settings   Settings `json:"settings"`
	// Prefs are those of tailscaled, and nil if they are not known.
	Prefs *account.LoginPrefs `json:"prefs,omitempty"`
	// ProxyAuth is nil if the proxies need no password.
	ProxyAuth            *protocol.ProxyAuth `json:"proxy_auth,omitempty"`
	ControlProxyPassword string              `json:"control_proxy_password"`
}

// Settings are what is taken from account.Options and account.Settings. What
// is left out on purpose is in the test. The names are those of the app's
// export without secrets.
type Settings struct {
	KillSwitch       bool   `json:"kill_switch"`
	KillSwitchDNS    bool   `json:"kill_switch_dns"`
	KillSwitchCGNAT  bool   `json:"kill_switch_cgnat"`
	KillSwitchSearch bool   `json:"kill_switch_search"`
	KillSwitchAllow  string `json:"kill_switch_allow"`

	DNSServers             string `json:"dns_servers"`
	DNSRescueOff           bool   `json:"dns_rescue_off"`
	DNSWithoutControlProxy bool   `json:"dns_without_control_proxy"`
	ProxyDoH               string `json:"proxy_doh"`
	ControlProxy           string `json:"control_proxy"`
	NoSystemProxy          bool   `json:"no_system_proxy"`
	ControlPort80          bool   `json:"control_port_80"`
	NetmapCacheOff         bool   `json:"netmap_cache_off"`
	HTTPOff                bool   `json:"http_off"`

	OpenSocks  bool   `json:"open_socks"`
	OpenHTTP   bool   `json:"open_http"`
	OpenUDP    bool   `json:"open_udp"`
	Strict     bool   `json:"strict"`
	OpenPorts  string `json:"open_ports"`
	StopIfOpen bool   `json:"stop_if_open"`

	TaildropWatch bool `json:"taildrop_watch"`
	RestartLimit  int  `json:"restart_limit"`
}

func settingsOf(o account.Options, s account.Settings) Settings {
	return Settings{
		KillSwitch: o.KillSwitch, KillSwitchDNS: o.KillSwitchDNS, KillSwitchCGNAT: o.KillSwitchCGNAT,
		KillSwitchSearch: o.KillSwitchSearch, KillSwitchAllow: o.KillSwitchAllow,
		DNSServers: o.DNSServers, DNSRescueOff: o.DNSRescueOff, DNSWithoutControlProxy: o.DNSWithoutControlProxy,
		ProxyDoH:     o.ProxyDoH,
		ControlProxy: o.ControlProxy, NoSystemProxy: o.NoSystemProxy, ControlPort80: o.ControlPort80, NetmapCacheOff: o.NetmapCacheOff, HTTPOff: o.HTTPOff,
		OpenSocks: s.OpenSocks, OpenHTTP: s.OpenHTTP, OpenUDP: bool(s.OpenUDP),
		Strict: s.Strict, OpenPorts: s.OpenPorts, StopIfOpen: s.StopIfOpen,
		TaildropWatch: o.TaildropWatch, RestartLimit: s.RestartLimit(),
	}
}

// apply leaves everything else as it is: the ports, ByeDPI, WebDAV, and the
// names of the passwords.
func (n Settings) apply(o *account.Options, s *account.Settings) error {
	o.KillSwitch, o.KillSwitchDNS, o.KillSwitchCGNAT = n.KillSwitch, n.KillSwitchDNS, n.KillSwitchCGNAT
	o.KillSwitchSearch, o.KillSwitchAllow = n.KillSwitchSearch, n.KillSwitchAllow
	o.DNSServers, o.DNSRescueOff, o.DNSWithoutControlProxy = n.DNSServers, n.DNSRescueOff, n.DNSWithoutControlProxy
	o.ProxyDoH = n.ProxyDoH
	o.ControlProxy, o.ControlPort80, o.NetmapCacheOff = n.ControlProxy, n.ControlPort80, n.NetmapCacheOff
	o.NoSystemProxy, o.HTTPOff = n.NoSystemProxy, n.HTTPOff
	s.OpenSocks, s.OpenHTTP, s.OpenUDP = n.OpenSocks, n.OpenHTTP, account.OnlyTrue(n.OpenUDP)
	s.Strict, s.OpenPorts, s.StopIfOpen = n.Strict, n.OpenPorts, n.StopIfOpen
	o.TaildropWatch = n.TaildropWatch
	if n.RestartLimit == s.RestartLimit() {
		return nil // the default stays the default
	}
	return s.SetRestartLimit(n.RestartLimit)
}

// Seal encrypts the contents. checkLogin is supervisor.CheckProxyAuth.
func Seal(c Contents, password string, checkLogin func(protocol.ProxyAuth) error) ([]byte, error) {
	plain, err := encode(c)
	if err == nil {
		err = c.check(checkLogin)
	}
	if err != nil {
		return nil, fmt.Errorf("the backup cannot be made: %w", err)
	}
	return seal(plain, password)
}

// Open decrypts a file, and refuses all of it if anything in it is wrong or
// not known here.
func Open(file []byte, password string, checkLogin func(protocol.ProxyAuth) error) (Contents, error) {
	plain, err := unseal(file, password)
	if err != nil {
		return Contents{}, err
	}
	c, err := decode(plain)
	if err == nil {
		err = c.check(checkLogin)
	}
	if err != nil {
		return Contents{}, refused("%v", err)
	}
	return c, nil
}

func encode(c Contents) ([]byte, error) {
	if c.App == nil {
		c.App = map[string]json.RawMessage{}
	}
	if c.Accounts == nil {
		c.Accounts = []Account{}
	}
	return json.Marshal(c)
}

// decode never repeats a value: it may be a password. What was read must be
// the same when it is written again. So nothing is missing, there twice, or
// written in another way that could mean something else for somebody else.
func decode(plain []byte) (c Contents, err error) {
	d := json.NewDecoder(bytes.NewReader(plain))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		var wrong *json.UnmarshalTypeError
		switch name, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); {
		case errors.As(err, &wrong):
			return Contents{}, fmt.Errorf("the field %q has the wrong type", wrong.Field)
		case unknown:
			return Contents{}, fmt.Errorf("the field %.80s is not known here. It may be from a newer TailSocks", name)
		}
		return Contents{}, errors.New("its contents are damaged")
	}
	if _, err := d.Token(); err != io.EOF {
		return Contents{}, errors.New("its contents are damaged")
	}
	again, err := encode(c)
	if err != nil || !bytes.Equal(again, plain) {
		return Contents{}, errSame
	}
	return c, nil
}

// secrets are parts of keys that never belong into a file.
var secrets = regexp.MustCompile(`(?i)(?:tskey|hskey)-|(?:privkey|nlpriv|chalpriv|client-secret|nodekey|mkey|discokey):`)

func hasKey(text string) bool {
	if secrets.MatchString(text) {
		return true
	}
	for range 3 { // an address can have it as %74skey, and that again
		next, err := url.PathUnescape(text)
		if err != nil || next == text {
			return false
		}
		if text = next; secrets.MatchString(text) {
			return true
		}
	}
	return true // nobody writes it like this
}

var (
	appKey  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	appWord = regexp.MustCompile(`^(?:true|false|[0-9]{1,6}|"[a-z0-9_]{1,20}")$`)
	// The tiles of a home page, see home/layout/portable.rs in the app. Only
	// the number of the columns has digits, so there is no ID of an account.
	appLayout    = regexp.MustCompile(`^"columns=[0-4](?:;(?:tiles|shared|known)=[a-z,@+-]*){0,3}"$`)
	appLayoutKey = "home_layout_"
)

// CheckApp knows only the form of the app's own settings. No key fits into it.
func CheckApp(app map[string]json.RawMessage) error {
	if len(app) > maxApp {
		return fmt.Errorf("it has more than %d settings of the app", maxApp)
	}
	for _, key := range slices.Sorted(maps.Keys(app)) {
		if !appKey.MatchString(key) {
			return errors.New("a name of the app's settings is not accepted")
		}
		ok := appWord.Match(app[key])
		if strings.HasPrefix(key, appLayoutKey) {
			ok = len(app[key]) <= maxText+2 && appLayout.Match(app[key]) && !hasKey(string(app[key]))
		}
		if !ok {
			return fmt.Errorf("the app's setting %q has a value that is not accepted", key)
		}
	}
	return nil
}

func (c Contents) check(checkLogin func(protocol.ProxyAuth) error) error {
	if len(c.Version) > 100 || hasKey(c.Version) {
		return errors.New("its version is not accepted")
	}
	if err := CheckApp(c.App); err != nil {
		return err
	}
	if len(c.Accounts) > maxAccounts {
		return fmt.Errorf("it has more than %d accounts", maxAccounts)
	}
	for n, a := range c.Accounts {
		if err := a.check(checkLogin); err != nil {
			return fmt.Errorf("account %d: %w", n+1, err)
		}
	}
	return checkPresets(c.Presets)
}

// same says that the text is as TailSocks would store it. It leaves out the
// reason, which can repeat a part of the text.
func same(stored, text string, err error) error {
	if err != nil || stored != text {
		return errSame
	}
	return nil
}

func (a Account) check(checkLogin func(protocol.ProxyAuth) error) error {
	s := a.Settings
	texts := []struct{ what, text string }{
		{"name", a.Name}, {"control server", a.ControlURL}, {"proxy for the control server", s.ControlProxy},
		{"password of that proxy", a.ControlProxyPassword}, {"list of networks", s.KillSwitchAllow},
		{"list of DNS servers", s.DNSServers}, {"list of ports", s.OpenPorts},
		{"DNS-over-HTTPS server for the proxies", s.ProxyDoH},
	}
	if a.ProxyAuth != nil {
		texts = append(texts, struct{ what, text string }{"user name of the proxies", a.ProxyAuth.User},
			struct{ what, text string }{"password of the proxies", a.ProxyAuth.Password})
	}
	for _, t := range texts {
		if len(t.text) > maxText {
			return fmt.Errorf("the %s is too long", t.what)
		}
		if hasKey(t.text) {
			return fmt.Errorf("the %s has something that looks like a key. Keys never belong into a backup", t.what)
		}
	}
	name, err := account.CheckName(a.Name)
	if err := same(name, a.Name, err); err != nil {
		return fmt.Errorf("the name: %w", err)
	}
	if a.ControlURL != "" {
		if err := account.CheckControlURL(a.ControlURL); err != nil {
			return err
		}
	}
	networks, err := account.ParseNetworks(s.KillSwitchAllow)
	if err := same(networks, s.KillSwitchAllow, err); err != nil {
		return fmt.Errorf("the list of networks: %w", err)
	}
	servers, err := account.ParseDNSServers(s.DNSServers)
	if err := same(servers, s.DNSServers, err); err != nil {
		return fmt.Errorf("the list of DNS servers: %w", err)
	}
	doh, err := account.ParseProxyDoH(s.ProxyDoH)
	if err := same(doh, s.ProxyDoH, err); err != nil {
		return fmt.Errorf("the DNS-over-HTTPS server for the proxies: %w", err)
	}
	ports, _, err := account.ParsePorts(s.OpenPorts)
	if err := same(ports, s.OpenPorts, err); err != nil {
		return fmt.Errorf("the list of ports: %w", err)
	}
	proxy, password, err := account.ParseControlProxy(s.ControlProxy)
	if err == nil && password != "" {
		err = errSame
	}
	if err := same(proxy, s.ControlProxy, err); err != nil {
		return fmt.Errorf("the proxy for the control server: %w", err)
	}
	if err := account.CheckControlProxyPassword(proxy, a.ControlProxyPassword); err != nil {
		return err
	}
	if a.ProxyAuth != nil {
		if err := checkLogin(*a.ProxyAuth); err != nil {
			return err
		}
	}
	return new(account.Settings).SetRestartLimit(s.RestartLimit)
}

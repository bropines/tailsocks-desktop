package backup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// State is an account before or after a restore.
type State struct {
	Settings             Settings
	ProxyAuth            *protocol.ProxyAuth
	ControlProxyPassword string
	// Prefs are nil if they are not known, or not changed.
	Prefs *account.LoginPrefs
	// There is a password, but it cannot be read.
	ProxyAuthUnknown, ControlPasswordUnknown bool
	// LAN says that there are addresses of the local network where the
	// proxies are open, or can be again. They are never in a file, and
	// another password closes them.
	LAN bool
}

// StateOf has no passwords yet.
func StateOf(a account.Account) State {
	return State{Settings: settingsOf(a.Options, a.Settings), LAN: a.Options.LAN != ""}
}

// Apply changes everything but the names of the passwords.
func (s State) Apply(o *account.Options, settings *account.Settings) error {
	return s.Settings.apply(o, settings)
}

// Saved is how the account gets into a file.
func (s State) Saved(name, controlURL string) (Account, error) {
	if s.ProxyAuthUnknown || s.ControlPasswordUnknown {
		return Account{}, errors.New("its password cannot be read")
	}
	return Account{name, controlURL, s.Settings, s.Prefs, s.ProxyAuth, s.ControlProxyPassword}, nil
}

// How a change of a setting can make something less safe. It is the same as
// Risk in the app's backup/fields.rs.
type risk func(now, saved json.RawMessage) bool

var (
	never risk = func(_, _ json.RawMessage) bool { return false }
	on    risk = func(_, saved json.RawMessage) bool { return string(saved) != "false" }
	off   risk = func(_, saved json.RawMessage) bool { return string(saved) != "true" }
	// more entries than there were
	more risk = func(now, saved json.RawMessage) bool {
		var a, b string
		if json.Unmarshal(now, &a) != nil || json.Unmarshal(saved, &b) != nil {
			return true
		}
		known := strings.Split(a, ",")
		return b != "" && slices.ContainsFunc(strings.Split(b, ","), func(s string) bool { return !slices.Contains(known, s) })
	}
	always risk = func(_, _ json.RawMessage) bool { return true }
	// another server that would see names; none is tailscaled's own resolver
	another risk = func(now, saved json.RawMessage) bool {
		return string(saved) != `""` && string(saved) != string(now)
	}
)

type field struct {
	key  string
	risk risk
}

// fields are all of Settings, in the order in which they are shown. A test
// looks for missing ones.
var fields = []field{
	{"kill_switch", off}, {"kill_switch_dns", on}, {"kill_switch_cgnat", on}, {"kill_switch_search", on},
	{"kill_switch_allow", more}, {"dns_servers", always}, {"dns_rescue_off", off},
	{"proxy_doh", another},
	{"dns_without_control_proxy", on}, {"control_proxy", always}, {"no_system_proxy", on}, {"control_port_80", never},
	{"netmap_cache_off", off}, {"http_off", off}, {"open_socks", on}, {"open_http", on}, {"open_udp", on}, {"strict", off},
	{"open_ports", more}, {"stop_if_open", off}, {"taildrop_watch", never}, {"restart_limit", never},
}

// The same for account.LoginPrefs.
var prefsFields = []field{
	{"exit_node_lan", on}, {"shields_up", off}, {"accept_routes", on}, {"tailnet_dns_off", on},
}

const proxyPassword = "proxy_password"

func toMap(v any) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	b, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		panic(err) // these types are all ours and always fit
	}
	return out
}

func fromMap(m map[string]json.RawMessage, v any) error {
	b, err := json.Marshal(m)
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	return err
}

func isOpen(s Settings) bool { return s.OpenSocks || s.OpenHTTP }

// Changes says what the saved account would change. isNew is for an account
// that the restore makes, and now is then how any new one is. checkPorts says
// why these ports cannot be opened to the tailnet, or nil.
func Changes(now State, saved Account, isNew bool, checkPorts func(list string) error) []protocol.BackupChange {
	out := []protocol.BackupChange{}
	was, will := toMap(now.Settings), toMap(saved.Settings)
	hasPassword := now.ProxyAuth != nil || now.ProxyAuthUnknown || saved.ProxyAuth != nil
	for _, f := range fields {
		c := protocol.BackupChange{Key: f.key, Now: was[f.key], New: will[f.key]}
		if f.key == "control_proxy" {
			c.Login = now.ControlPasswordUnknown || now.ControlProxyPassword != saved.ControlProxyPassword ||
				proxyUser(now.Settings.ControlProxy) != proxyUser(saved.Settings.ControlProxy)
			c.Now, c.New = withoutUser(now.Settings.ControlProxy), withoutUser(saved.Settings.ControlProxy)
		}
		if bytes.Equal(c.Now, c.New) && !c.Login {
			continue
		}
		c.Weaker = f.risk(c.Now, c.New)
		switch f.key {
		case "open_socks", "open_http":
			if c.Weaker && !hasPassword {
				c.Blocked = protocol.BackupNeedsPassword
			}
		case "open_ports":
			if err := checkPorts(saved.Settings.OpenPorts); err != nil {
				c.Blocked, c.Reason = protocol.BackupPort, err.Error()
			}
		}
		out = append(out, c)
	}
	out = append(out, passwordChange(now, saved)...)
	return append(out, prefsChanges(saved.Prefs, isNew)...)
}

func proxyUser(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	return u.User.Username()
}

// withoutUser is what can be shown: a user name can be as secret as a
// password.
func withoutUser(address string) json.RawMessage {
	if u, err := url.Parse(address); err == nil && u.User != nil {
		u.User = nil
		address = u.String()
	}
	b, _ := json.Marshal(address)
	return b
}

func passwordChange(now State, saved Account) []protocol.BackupChange {
	had, has := now.ProxyAuth != nil || now.ProxyAuthUnknown, saved.ProxyAuth != nil
	if !had && !has || now.ProxyAuth != nil && has && *now.ProxyAuth == *saved.ProxyAuth {
		return nil
	}
	flag := func(b bool) json.RawMessage { return json.RawMessage(fmt.Sprint(b)) }
	// Somebody else may know one that comes from a file.
	c := protocol.BackupChange{Key: proxyPassword, Now: flag(had), New: flag(has), Weaker: had, Login: had && has, ClosesLAN: now.LAN}
	// Closing what the file has closed needs no yes, so then they are closed.
	if had && !has && isOpen(saved.Settings) {
		c.Blocked = protocol.BackupNeedsPassword
	}
	return []protocol.BackupChange{c}
}

func prefsChanges(saved *account.LoginPrefs, isNew bool) (out []protocol.BackupChange) {
	if saved == nil {
		if isNew {
			// Nobody knows whether incoming connections were refused.
			out = append(out, protocol.BackupChange{Key: "shields_up", New: json.RawMessage("false"), Weaker: true})
		}
		return out
	}
	was, will := toMap(account.LoginPrefs{}), toMap(saved)
	for _, f := range prefsFields {
		c := protocol.BackupChange{Key: f.key, New: will[f.key]}
		if !isNew {
			c.Weaker, c.Blocked = true, protocol.BackupNeedsRunning // what it has now is not known
		} else if c.Now = was[f.key]; bytes.Equal(c.Now, c.New) {
			continue
		} else {
			c.Weaker = f.risk(c.Now, c.New)
		}
		out = append(out, c)
	}
	return out
}

// Plan names everything that was shown about a restore. Another file, another
// account or another change has another one.
func Plan(hash string, n int, target string, changes []protocol.BackupChange) string {
	return planOf(hash, n, target, changes)
}

func planOf(shown ...any) string {
	b, err := json.Marshal(shown)
	if err != nil {
		panic(err) // only our own types
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func badRequest(format string, a ...any) error {
	return &protocol.Error{Code: protocol.CodeBadRequest, Message: fmt.Sprintf(format, a...)}
}

// Merge returns the account after the restore. The changes are from Changes.
// Each weaker one must be in allow or in keep, and nothing else.
func Merge(now State, saved Account, isNew bool, changes []protocol.BackupChange, allow, keep []string) (State, error) {
	made := map[string]bool{}
	asked := 0
	for _, c := range changes {
		yes, no := slices.Contains(allow, c.Key), slices.Contains(keep, c.Key)
		if c.Weaker && c.Blocked == "" {
			if asked++; yes == no {
				return State{}, badRequest("%q makes the protection weaker, so it needs its own yes or no", c.Key)
			}
		}
		made[c.Key] = c.Blocked == "" && (yes || !c.Weaker)
	}
	if asked != len(allow)+len(keep) {
		return State{}, badRequest("there is a yes or a no for something that was not asked")
	}
	next := now
	merged, will := toMap(now.Settings), toMap(saved.Settings)
	for _, f := range fields {
		if made[f.key] {
			merged[f.key] = will[f.key]
		}
	}
	if err := fromMap(merged, &next.Settings); err != nil {
		return State{}, err
	}
	if made["control_proxy"] {
		next.ControlProxyPassword, next.ControlPasswordUnknown = saved.ControlProxyPassword, false
	}
	if made[proxyPassword] {
		next.ProxyAuth, next.ProxyAuthUnknown = saved.ProxyAuth, false
	}
	next.Prefs = nil
	if isNew {
		// Without an answer about what is not known, they are refused.
		next.Prefs = &account.LoginPrefs{ShieldsUp: saved.Prefs == nil && !made["shields_up"]}
		if saved.Prefs != nil {
			merged, will := toMap(next.Prefs), toMap(saved.Prefs)
			for _, f := range prefsFields {
				if made[f.key] {
					merged[f.key] = will[f.key]
				}
			}
			if err := fromMap(merged, next.Prefs); err != nil {
				return State{}, err
			}
		}
	}
	return next, keepsPassword(now, next)
}

// keepsPassword is the last look. The rules above must already say the same.
func keepsPassword(now, next State) error {
	had, has := now.ProxyAuth != nil || now.ProxyAuthUnknown, next.ProxyAuth != nil || next.ProxyAuthUnknown
	opened := next.Settings.OpenSocks && !now.Settings.OpenSocks || next.Settings.OpenHTTP && !now.Settings.OpenHTTP
	if !has && isOpen(next.Settings) && (had || opened) {
		return badRequest("a proxy that is open to the tailnet must keep its password")
	}
	return nil
}

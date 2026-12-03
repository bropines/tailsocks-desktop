// Package account keeps the list of accounts in accounts.json. It holds no
// keys: those are in tailscaled's own state.
package account

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type Account struct {
	ID         string `json:"id"` // also the name of its folder
	Name       string `json:"name"`
	ControlURL string `json:"control_url,omitempty"`
	// The proxies listen on 127.0.0.1. The ports never change by themselves,
	// only with SetPorts: the user has put them into other programs.
	SocksPort int `json:"socks_port"`
	HTTPPort  int `json:"http_port"`
	// Enabled is what the user wants. A crash does not change it.
	Enabled bool `json:"enabled"`
	// Options are read by tailscaled when it starts.
	Options Options `json:"options,omitzero"`
	// Settings need no restart of tailscaled.
	Settings Settings `json:"settings,omitzero"`
	// NodeName is what a login that makes a new device asks to be called. An
	// account from before it has none, and is called like the computer.
	NodeName string `json:"node_name,omitempty"`
	// ReachStopped is why the layer has stopped it by itself, because of
	// Settings.StopIfOpen. It is there until the account is started.
	ReachStopped     string `json:"reach_stopped,omitempty"`
	ReachStoppedCode string `json:"reach_stopped_code,omitempty"`
	// LoginPrefs wait for the first login of a restored account.
	LoginPrefs LoginPrefs `json:"login_prefs,omitzero"`
	// Managed lets paired devices of the tailnet manage this computer, see
	// managed.go of the supervisor. It is not one of the settings, so nothing
	// that saves those can turn it on again. A damaged value leaves it off.
	Managed OnlyTrue `json:"managed,omitempty"`
	// ManagedWipe: its pairings must be deleted before it can be on again.
	ManagedWipe bool `json:"managed_wipe,omitempty"`
}

// Options of an account that tailscaled only reads when it starts, so a change
// restarts it. Its other settings are in its own prefs. Keep the zero value as
// today's behaviour, and keep it comparable: a running daemon with other
// options is found by comparing them.
type Options struct {
	// KillSwitch refuses connections and names that would go around a selected
	// exit node. The other two only matter with it.
	KillSwitch bool `json:"kill_switch,omitempty"`
	// KillSwitchDNS lets public names be asked directly once every way
	// through the exit node has failed. Connections stay refused.
	KillSwitchDNS bool `json:"kill_switch_dns,omitempty"`
	// KillSwitchCGNAT allows other networks in 100.64.0.0/10 directly.
	KillSwitchCGNAT bool `json:"kill_switch_cgnat,omitempty"`
	// ProxyAuth is the random revision of the proxies' password, or "" if
	// they need none. The password itself is in a file of its own.
	ProxyAuth string `json:"proxy_auth,omitempty"`

	// ControlProxy is for the control server and the relays, not for the
	// user's connections. "" takes the system's, see ParseControlProxy.
	ControlProxy string `json:"control_proxy,omitempty"`
	// ControlProxySecret is the random name of its password, "" without one.
	// A new password gets a new name, so a running daemon with the old one is
	// found by comparing. The password itself is only in its own file.
	ControlProxySecret string `json:"control_proxy_secret,omitempty"`
	// DNSServers, from ParseDNSServers, replace the default ones. See dnsEnv
	// in the supervisor for when they are asked.
	DNSServers string `json:"dns_servers,omitempty"`
	// DNSRescueOff never asks them instead of the tailnet's DNS.
	DNSRescueOff bool `json:"dns_rescue_off,omitempty"`
	// ProxyDoH, from ParseProxyDoH, is a DNS-over-HTTPS server for the names
	// that programs give the proxies, except for the tailnet's names. ""
	// leaves them all to tailscaled's own resolver (core patch 42).
	ProxyDoH string `json:"proxy_doh,omitempty"`

	// KillSwitchAllow, from ParseNetworks, are the networks that the kill
	// switch lets be reached directly, around the exit node. Only the user
	// adds one.
	KillSwitchAllow string `json:"kill_switch_allow,omitempty"`

	// ControlPort80 tries port 80 of the control server first, like Tailscale
	// itself. The default is Android's, port 443, see controlPortEnv.
	ControlPort80 bool `json:"control_port_80,omitempty"`

	// KillSwitchSearch turns a protection of the kill switch off: the system's
	// search domains are added also to names that it may ask directly, and
	// then a tailnet's name can reach another network's DNS (patch 92).
	KillSwitchSearch bool `json:"kill_switch_search,omitempty"`
	// TaildropWatch notices sooner that the sender of a file that is being
	// received is gone (patch 94).
	TaildropWatch bool `json:"taildrop_watch,omitempty"`

	// DNSWithoutControlProxy sends the questions that tailscaled passes on
	// over TCP or DoH directly, instead of through a SOCKS5 proxy for the
	// control server. Beside an exit node that the kill switch protects it
	// changes nothing (patch 97).
	DNSWithoutControlProxy bool `json:"dns_without_control_proxy,omitempty"`
	// NoSystemProxy never asks the system's proxy (WinHTTP on Windows) on the
	// way to the control server and the relays. A proxy that is set here or
	// in HTTP(S)_PROXY still works (patch 99n, F036).
	NoSystemProxy bool `json:"no_system_proxy,omitempty"`

	// ByeDPIPort is where this account's ByeDPI listens on 127.0.0.1, and 0
	// if it is off. While it is on, ControlProxy is kept but not used. The
	// port never changes by itself. Turning ByeDPI off and on gives a new one.
	ByeDPIPort int `json:"byedpi_port,omitempty"`
	// ByeDPIFlags are what the user wrote, see ChooseByeDPI.
	ByeDPIFlags string `json:"byedpi_flags,omitempty"`
	// ByeDPINoIPv6 lets it connect only over IPv4.
	ByeDPINoIPv6 bool `json:"byedpi_no_ipv6,omitempty"`
	// ByeDPIProgram is the full path of the user's own program, or "" for the
	// one in this package. It is started with the user's rights, so it must
	// never come from a file or a link that somebody else has made.
	ByeDPIProgram string `json:"byedpi_program,omitempty"`
	// NetmapCacheOff does not start from the saved network map and saves none.
	// netmapcache.go in the supervisor also has the old one deleted.
	NetmapCacheOff bool `json:"netmap_cache_off,omitempty"`
	// LAN are the addresses of the local network where the proxies are open
	// too, from LANText, or "" for none. They need ProxyAuth. The other two
	// only matter with it, see protocol.LAN and lan.go in the supervisor.
	LAN             string `json:"lan,omitempty"`
	LANReturn       bool   `json:"lan_return,omitempty"`
	LANThisComputer bool   `json:"lan_this_computer,omitempty"`
	// LANAuthDelayOff disables the wrong-password pause on LAN proxies
	// (enforced in tailscaled patch 99d; only stored as true when explicit).
	LANAuthDelayOff OnlyTrue `json:"lan_auth_delay_off,omitempty"`

	// HTTPOff starts tailscaled without its HTTP proxy. The account keeps
	// Account.HTTPPort and gets it back unchanged when this is turned off. A
	// missing value is on, as before this setting. SOCKS5 cannot be turned
	// off. The system proxy, the browser profile, the PAC file and the check
	// through the proxy need the HTTP proxy and refuse with a reason.
	HTTPOff bool `json:"http_off,omitempty"`
}

// HTTPOn says that tailscaled is started with its HTTP proxy.
func (a Account) HTTPOn() bool { return !a.Options.HTTPOff }

// Route is which proxy of an account a client uses.
type Route struct {
	SOCKS bool // else HTTP
	Port  int
}

// ErrNeedsHTTP is why a client that has no SOCKS5 login cannot use an account
// whose proxies have a password while its HTTP proxy is off.
var ErrNeedsHTTP = errors.New("the proxies have a password, this program cannot log in to SOCKS5, and the HTTP proxy is off")

// Pick chooses the proxy for a client. SOCKS5 always comes first, as it is the
// main way. HTTP is used only where SOCKS5 cannot work: the proxies have a
// password and the client has no SOCKS5 login (socksLogin false). Then, with
// the HTTP proxy off, the answer is ErrNeedsHTTP: never a direct connection
// and never an empty address.
func (a Account) Pick(socksLogin bool) (Route, error) {
	switch {
	case a.Options.ProxyAuth == "" || socksLogin:
		return Route{SOCKS: true, Port: a.SocksPort}, nil
	case a.HTTPOn():
		return Route{Port: a.HTTPPort}, nil
	}
	return Route{}, ErrNeedsHTTP
}

// HTTPOpen says that the devices of the tailnet may use the HTTP proxy, which
// needs one.
func (a Account) HTTPOpen() bool { return a.HTTPOn() && a.Settings.OpenHTTP }

const (
	formatVersion = 1
	idBytes       = 6
)

type file struct {
	Version  int          `json:"version"`
	Accounts []Account    `json:"accounts"`
	Closed   []ClosedPort `json:"closed_ports,omitempty"`
}

// ClosedPort was a proxy's port and is no account's any more. It stays closed
// to the tailnets until it is certain that no tailscaled has it; see
// closedports.go in the supervisor. A layer from before this does not know the
// list, and drops it when it saves.
type ClosedPort struct {
	Port    int    `json:"port"`
	Account string `json:"account"` // whose it was; it may be removed
}

// Store is accounts.json. Its methods are not safe for concurrent use.
type Store struct {
	path   string
	list   []Account
	closed []ClosedPort
}

// Open reads the list. A file that cannot be understood is an error: taking it
// for an empty one would lose every account on the next save.
func Open(root string) (*Store, error) {
	s := &Store{path: filepath.Join(root, "accounts.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	if f.Version != formatVersion {
		return nil, fmt.Errorf("%s has format %d, this version reads %d", s.path, f.Version, formatVersion)
	}
	seen := map[string]bool{}
	for _, a := range f.Accounts {
		if !goodID(a.ID) || seen[a.ID] {
			return nil, fmt.Errorf("%s: bad or repeated account ID %q", s.path, a.ID)
		}
		seen[a.ID] = true
	}
	for _, c := range f.Closed {
		if !goodID(c.Account) || c.Port < 1 || c.Port > 65535 {
			return nil, fmt.Errorf("%s: bad closed port %d of %q", s.path, c.Port, c.Account)
		}
	}
	s.list, s.closed = f.Accounts, f.Closed
	return s, nil
}

// goodID is strict: the ID is a folder's name, and that folder gets deleted
// one day.
func goodID(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == idBytes
}

func (s *Store) List() []Account { return slices.Clone(s.list) }

func (s *Store) Closed() []ClosedPort { return slices.Clone(s.closed) }

// GiveUp takes ports out of Closed.
func (s *Store) GiveUp(ports []int) error {
	return s.saveWith(s.List(), slices.DeleteFunc(s.Closed(), func(c ClosedPort) bool { return slices.Contains(ports, c.Port) }))
}

// CheckName returns the name as it is stored.
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("the account needs a name")
	}
	return name, nil
}

// CheckControlURL also takes http://, which is normal in a local network.
func CheckControlURL(controlURL string) error {
	u, err := url.Parse(controlURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("the control server must be an http:// or https:// address")
	}
	return nil
}

// Add makes a new account with free ports. It is not enabled yet. busy is as
// in ChoosePorts.
func (s *Store) Add(name, controlURL string, busy func(port int) error) (Account, error) {
	a, err := s.Prepare(name, controlURL, busy)
	if err != nil {
		return Account{}, err
	}
	return a, s.Insert(a)
}

func (s *Store) SetEnabled(id string, enabled bool) error {
	return s.change(id, func(a *Account) {
		a.Enabled = enabled
		if enabled {
			a.ReachStopped = ""
			a.ReachStoppedCode = ""
		}
	})
}

// StopForReach is SetEnabled for a stop that the user has chosen in advance.
func (s *Store) StopForReach(id, why, code string) error {
	return s.change(id, func(a *Account) { a.Enabled, a.ReachStopped, a.ReachStoppedCode = false, why, code })
}

// Rename expects a name from CheckName.
func (s *Store) Rename(id, name string) error {
	return s.change(id, func(a *Account) { a.Name = name })
}

func (s *Store) SetOptions(id string, o Options) error {
	return s.change(id, func(a *Account) { a.Options = o })
}

func (s *Store) change(id string, f func(a *Account)) error {
	list := s.List()
	i := slices.IndexFunc(list, func(a Account) bool { return a.ID == id })
	if i < 0 {
		return fs.ErrNotExist
	}
	f(&list[i])
	if list[i] == s.list[i] {
		return nil
	}
	return s.save(list)
}

func (s *Store) Remove(id string) error {
	return s.save(slices.DeleteFunc(s.List(), func(a Account) bool { return a.ID == id }))
}

// save also keeps every port that the list does not have any more, whatever
// the reason: an account was removed, or got another port.
func (s *Store) save(list []Account) error {
	closed := s.Closed()
	for _, old := range s.list {
		for _, port := range old.AllPorts() {
			used := slices.ContainsFunc(list, func(a Account) bool { return slices.Contains(a.AllPorts(), port) })
			known := slices.ContainsFunc(closed, func(c ClosedPort) bool { return c.Port == port })
			if port != 0 && !used && !known {
				closed = append(closed, ClosedPort{port, old.ID})
			}
		}
	}
	return s.saveWith(list, closed)
}

// saveWith replaces the file at once, so a crash leaves the old or the new
// one. What is in memory changes only after that.
func (s *Store) saveWith(list []Account, closed []ClosedPort) error {
	b, err := json.MarshalIndent(file{formatVersion, list, closed}, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, b); err != nil {
		return err
	}
	s.list, s.closed = list, closed
	return nil
}

// WriteFile writes a private file and puts it in place of the old one.
func WriteFile(path string, b []byte) error { return writeWith(path, b, renameInPlace) }

// renameInPlace is os.Rename. On Windows it fails with "Access is denied" for
// a moment while another program or thread has the old file open (Go opens
// files without FILE_SHARE_DELETE, and so do virus scanners and indexers), so
// it is tried again for about a quarter of a second before the error is given.
// A folder in the way stays in the way, so then the error comes at once.
func renameInPlace(from, to string) error {
	err := os.Rename(from, to)
	for i := 0; err != nil && runtime.GOOS == "windows" && i < 10 && !isFolder(to); i++ {
		time.Sleep(25 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

func isFolder(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}

func writeWith(path string, b []byte, rename func(from, to string) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

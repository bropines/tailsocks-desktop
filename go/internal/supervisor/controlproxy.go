package supervisor

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"golang.org/x/net/http/httpproxy"
	"golang.org/x/net/proxy"
	"tailscale.com/ipn"
)

// How tailscaled reaches the control server. It only knows the usual proxy
// variables, and it uses them like this:
//   - HTTP_PROXY and HTTPS_PROXY are for its own requests: control, the DERP
//     relays and logs (which are off here). An address of this computer never
//     goes through them. With a name the proxy does the lookup.
//   - ALL_PROXY, only as SOCKS5, is under every connection that it makes by
//     itself. It looks up names itself, so socks5h is the same as socks5.
//     That is also under what it dials directly FOR THE USER, as soon as it
//     has a network map (tsdial.dialOneUserDirect calls SystemDial). Android
//     does not do that. useRoutesOff turns it off; addresses in the tailnet
//     and behind exit nodes do not need it, netstack handles them first.
//
// Two things still use SystemDial, so with SOCKS5 they go through the proxy:
//   - Names that the kill switch may ask directly. There is no UDP there, so
//     it would not work, and over TCP it would be the user's traffic. So
//     launch leaves that permission out.
//   - Questions to 100.100.100.100 that tailscaled passes on over TCP or DoH
//     while the kill switch does not protect an exit node. They go directly
//     with TS_DNS_WITHOUT_CONTROL_PROXY (patch 97), which the user chooses:
//     TestDNSThroughSOCKS5 shows both.
//
// On Windows tailscaled also asks the system for a proxy (WinHTTP) whenever
// the variables name none. No variable changes that either.
const useRoutesOff = "TS_DEBUG_DNS_FORWARD_USE_ROUTES=false"

// dialPlanOff: with an HTTP proxy tailscaled must not use the addresses that
// the control server had given it. Those attempts cannot look up the proxy's
// name (Android's patch 15 is about that), and the ones through ACE go around
// the proxy.
const dialPlanOff = "TS_USE_CONTROL_DIAL_PLAN=false"

const windows = runtime.GOOS == "windows"

// Proxy variables. REQUEST_METHOD makes Go ignore HTTP_PROXY.
var proxyVars = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "REQUEST_METHOD"}

// privateNets are where a control server of one's own is. The proxy of the
// system is for the internet, and nobody asked to send this through it.
var privateNets = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/32"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("::/127"), // :: and ::1
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
}

var privateZones = []string{"localhost", "local", "ts.net", "lan", "internal", "home.arpa"}

// privateHost says whether the host is in a private network by its text alone.
func privateHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap().WithZone("")
		return slices.ContainsFunc(privateNets, func(p netip.Prefix) bool { return p.Contains(ip) })
	}
	return !strings.Contains(host, ".") || slices.ContainsFunc(privateZones, func(zone string) bool {
		return strings.HasSuffix(host, "."+zone)
	})
}

// controlPath is how a daemon reaches the control server.
type controlPath struct {
	env   []string
	inUse string // the proxy without its name and password, or "" for none
	socks bool   // names must not be asked directly, see useRoutesOff
	auth  bool   // a password may get into the log, see redact

	ignored []string // see withoutOwn
}

// controlEnv makes the child's environment from ours.
func controlEnv(environ []string, controlURL string, o account.Options, password string) (c controlPath, err error) {
	u, err := url.Parse(cmp.Or(controlURL, ipn.DefaultControlURL))
	if err != nil || u.Hostname() == "" {
		return c, errors.New("the address of the control server is not valid")
	}
	if o.ControlProxy == "" && o.ByeDPIPort == 0 {
		return systemEnv(slices.Clone(environ), u), nil
	}
	c.env = slices.DeleteFunc(slices.Clone(environ), func(s string) bool {
		name, _, _ := strings.Cut(s, "=")
		return slices.ContainsFunc(proxyVars, func(v string) bool { return strings.EqualFold(v, name) })
	})
	if o.ByeDPIPort != 0 {
		return byeDPIPath(c.env, u, o.ByeDPIPort), nil
	}
	if o.ControlProxy == account.NoControlProxy {
		return c, nil
	}
	// tailscaled takes an address that it does not understand for no proxy.
	// So it must not start with one, even if accounts.json was edited.
	address, _, err := account.ParseControlProxy(o.ControlProxy)
	if err == nil {
		err = account.CheckControlProxyPassword(address, password)
	}
	if err != nil {
		return c, fmt.Errorf("the proxy for the control server cannot be used: %w", err)
	}
	p, err := url.Parse(address)
	if err != nil {
		return c, errors.New("the proxy for the control server cannot be used")
	}
	c.inUse = p.Scheme + "://" + p.Host
	if p.User != nil {
		p.User = url.UserPassword(p.User.Username(), password)
	}
	if strings.HasPrefix(p.Scheme, "socks5") {
		c.env, c.socks = append(c.env, "ALL_PROXY="+p.String(), useRoutesOff), true
		return c, nil
	}
	c.env = append(c.env, "HTTP_PROXY="+p.String(), "HTTPS_PROXY="+p.String(), dialPlanOff)
	c.auth = p.User != nil
	if ip, err := netip.ParseAddr(u.Hostname()); u.Hostname() == "localhost" || err == nil && ip.Unmap().IsLoopback() {
		c.inUse = "" // Go never uses an HTTP proxy for these
	}
	return c, nil
}

// systemEnv keeps the proxy variables that we have, except that private
// addresses are always reached directly. Without variables nothing changes.
func systemEnv(env []string, u *url.URL) controlPath {
	get := func(names ...string) string {
		for _, name := range names {
			for _, s := range slices.Backward(env) { // the last one counts
				k, v, _ := strings.Cut(s, "=")
				if k == name || windows && strings.EqualFold(k, name) {
					if v != "" {
						return v
					}
					break
				}
			}
		}
		return ""
	}
	// The order of the names is that of Go's two packages.
	c := httpproxy.Config{
		HTTPProxy:  get("http_proxy", "HTTP_PROXY"),
		HTTPSProxy: get("https_proxy", "HTTPS_PROXY"),
		NoProxy:    get("no_proxy", "NO_PROXY"),
		CGI:        get("REQUEST_METHOD") != "",
	}
	all, noForAll := get("ALL_PROXY", "all_proxy"), get("NO_PROXY", "no_proxy")
	if p, err := url.Parse(all); err != nil || p.Scheme != "socks5" && p.Scheme != "socks5h" {
		all = "" // Go does not use it either
	}
	if c.HTTPProxy == "" && c.HTTPSProxy == "" && all == "" {
		return controlPath{env: env}
	}
	var direct []string
	for _, p := range privateNets {
		direct = append(direct, p.String())
	}
	host := u.Hostname()
	if privateHost(host) {
		direct = append(direct, host) // a name; the networks have the addresses
	}
	private := strings.Join(direct, ",")
	c.NoProxy = strings.TrimPrefix(c.NoProxy+","+private, ",")
	noForAll = strings.TrimPrefix(noForAll+","+private, ",")
	if all != "" {
		env = append(env, useRoutesOff)
	}
	env = append(env, "no_proxy="+c.NoProxy, "NO_PROXY="+noForAll) // on Windows it is one variable

	out := controlPath{env: env, socks: all != "", auth: strings.Contains(c.HTTPProxy+c.HTTPSProxy, "@")}
	p, err := c.ProxyFunc()(u)
	if (err != nil || p == nil) && all != "" && !privateHost(host) && !bypassed(noForAll, host) {
		p, err = url.Parse(all)
	}
	if err == nil && p != nil {
		out.inUse = p.Scheme + "://" + p.Host
	}
	return out
}

type dialerFunc func(network, addr string) (net.Conn, error)

func (f dialerFunc) Dial(network, addr string) (net.Conn, error) { return f(network, addr) }

// bypassed asks the code that reads NO_PROXY for ALL_PROXY, without dialing.
func bypassed(noProxy, host string) (yes bool) {
	none := errors.New("no connection")
	p := proxy.NewPerHost(
		dialerFunc(func(string, string) (net.Conn, error) { return nil, none }),
		dialerFunc(func(string, string) (net.Conn, error) { yes = true; return nil, none }),
	)
	p.AddFromString(noProxy)
	p.Dial("tcp", net.JoinHostPort(host, "443"))
	return yes
}

// ErrInvalid is wrapped by errors about what was asked for.
var ErrInvalid = errors.New("not accepted")

// ControlChange changes only the fields that are present. The values come
// from account.ParseControlProxy and account.ParseDNSServers.
type ControlChange struct {
	Proxy        *string
	Password     *string // "" removes it
	DNSServers   *string
	DNSRescueOff *bool
	ProxyDoH     *string // from account.ParseProxyDoH

	DNSWithoutControlProxy *bool
	NoSystemProxy          *bool
}

// The password's file. Its name has the revision from the options, so that a
// crash between writing the two never leaves options with another password.
const controlSecret = "control-proxy-"

func controlPassword(dir string, o account.Options) (string, error) {
	if o.ControlProxySecret == "" {
		return "", nil
	}
	password, err := account.ReadSecret(dir, controlSecret+o.ControlProxySecret)
	if err == nil && password == "" {
		err = errors.New("its file is missing")
	}
	if err != nil {
		return "", fmt.Errorf("enter the password of the proxy for the control server again, it cannot be read: %w", err)
	}
	return password, nil
}

// SetControl is SetOptions for these settings.
func (i *Instance) SetControl(c ControlChange, record func(account.Options) error) error {
	dir := i.cfg.Dir(i.acc.ID)
	var refused error
	var revision string // of a new password
	err := i.SetOptions(func(o *account.Options) {
		old := *o
		if c.DNSServers != nil {
			o.DNSServers = *c.DNSServers
		}
		if c.DNSRescueOff != nil {
			o.DNSRescueOff = *c.DNSRescueOff
		}
		if c.ProxyDoH != nil {
			o.ProxyDoH = *c.ProxyDoH
		}
		if c.DNSWithoutControlProxy != nil {
			o.DNSWithoutControlProxy = *c.DNSWithoutControlProxy
		}
		if c.NoSystemProxy != nil {
			o.NoSystemProxy = *c.NoSystemProxy
		}
		if c.Proxy != nil && *c.Proxy != o.ControlProxy {
			// A password is never sent to another proxy than it was for.
			o.ControlProxy, o.ControlProxySecret = *c.Proxy, ""
		}
		if c.Password == nil {
			return
		}
		if refused = account.CheckControlProxyPassword(o.ControlProxy, *c.Password); refused != nil {
			*o = old
			return
		}
		if *c.Password == "" {
			o.ControlProxySecret = ""
		} else if now, err := controlPassword(dir, *o); err != nil || now != *c.Password {
			revision = strings.ToLower(rand.Text())
			o.ControlProxySecret = revision
		}
	}, func(o account.Options) error {
		if revision == "" {
			return record(o)
		}
		if err := account.WriteSecret(dir, controlSecret+revision, *c.Password); err != nil {
			return fmt.Errorf("the password could not be stored: %w", err)
		}
		err := record(o)
		if err != nil {
			err = errors.Join(err, account.WriteSecret(dir, controlSecret+revision, ""))
		}
		return err
	})
	if refused != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, refused)
	}
	return errors.Join(err, i.dropOldSecrets())
}

// dropOldSecrets deletes the passwords that the options do not use any more,
// also one that was left by a crash.
func (i *Instance) dropOldSecrets() error {
	i.op.Lock() // a new one must not be there without its options
	defer i.op.Unlock()
	return i.dropOldSecretsLocked()
}

func (i *Instance) dropOldSecretsLocked() error {
	dir := i.cfg.Dir(i.acc.ID)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	current := i.options().ControlProxySecret
	for _, e := range entries {
		if revision, ok := strings.CutPrefix(e.Name(), controlSecret); ok && revision != current {
			err = errors.Join(err, os.Remove(filepath.Join(dir, e.Name())))
		}
	}
	if err != nil {
		return fmt.Errorf("an old password could not be deleted: %w", err)
	}
	return nil
}

// controlProxyInUse is what the daemon got, or the next one would get, and
// what was ignored. It needs mu, except in New.
func (i *Instance) controlProxyInUse() (inUse *string, ignored []string) {
	if i.id.PID != 0 {
		return i.proxy, i.ignored
	}
	c, err := i.cfg.controlPath(i.cfg.environ(), i.acc.ControlURL, i.acc.Options, "")
	if err != nil {
		return nil, nil
	}
	return &c.inUse, c.ignored
}

// environ is the environment that daemons start from.
func (c *Config) environ() []string {
	if c.Environ != nil {
		return c.Environ
	}
	return os.Environ()
}

// dnsEnv sets the DNS servers that tailscaled may use, the default ones if
// the account has none, as on Android. Names given to a proxy and questions
// to 100.100.100.100 are answered alike, by tailscaled's own resolver (patch
// 42, once desktop 99o): the tailnet's names and split DNS by the tailnet's servers, others by
// the exit node's DNS or the tailnet's servers, and only if there are neither
// by these servers (through the exit node while the kill switch protects
// one). Unless the rescue is off, they are also asked when those fail. The
// system's DNS is never asked. Only IP addresses work here; a DoH server for
// the proxies' other names is ProxyDoH.
func dnsEnv(o account.Options) (env []string) {
	env = append(env, "TS_DNS_FALLBACK="+cmp.Or(o.DNSServers, defaultDNS))
	if o.ProxyDoH != "" {
		env = append(env, "TS_PROXY_DNS_DOH="+o.ProxyDoH)
	}
	if o.DNSRescueOff {
		env = append(env, "TS_DNS_RESCUE=0")
	}
	if o.DNSWithoutControlProxy {
		env = append(env, "TS_DNS_WITHOUT_CONTROL_PROXY=1")
	}
	return env
}

// directDNSAllowed is the rule of Android's exit_guard.go: without the rescue
// nothing may go around the tailnet's DNS. It is for a resolver that filters,
// and a direct question would go past the filter.
func directDNSAllowed(o account.Options) bool {
	return o.KillSwitch && o.KillSwitchDNS && !o.DNSRescueOff
}

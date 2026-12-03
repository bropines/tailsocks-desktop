package supervisor

import (
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// The environment can name a proxy of one of our own accounts: when the layer
// was started from a terminal with the variables that the app offers to copy,
// or on a desktop that gives its proxy settings to programs. tailscaled would
// then connect to its control server and the relays through itself. Two
// accounts could also go through each other. So a daemon never gets these
// variables. All others stay, and so does a proxy that the user chose for the
// account: going through another account can be what they want.
//
// On Windows tailscaled also asks WinHTTP, see controlproxy.go. With its flags
// that should only look for a PAC file and WPAD, and the app sets neither.

// controlPath is controlEnv without our own proxies.
func (c *Config) controlPath(environ []string, controlURL string, o account.Options, password string) (controlPath, error) {
	environ, ignored := withoutOwn(slices.Clone(environ), c.proxyPorts())
	p, err := controlEnv(environ, controlURL, o, password)
	if o.ControlProxy == "" && o.ByeDPIPort == 0 { // otherwise nothing of the environment counts
		p.ignored = ignored
	}
	return p, err
}

// withoutOwn drops the variables that tailscaled would use and that name one
// of the ports on 127.0.0.1. It returns the proxies without names and
// passwords. It may change env.
func withoutOwn(env []string, ports []int) (rest, ignored []string) {
	rest = slices.DeleteFunc(env, func(s string) bool {
		name, value, _ := strings.Cut(s, "=")
		if windows {
			name = strings.ToUpper(name)
		}
		var u *url.URL
		switch name {
		case "HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy":
			u = parseProxy(value)
		case "ALL_PROXY", "all_proxy": // only these schemes, see systemEnv
			if u = parseProxy(value); u != nil && u.Scheme != "socks5" && u.Scheme != "socks5h" {
				return false
			}
		}
		if u == nil || !isOwn(u, ports) {
			return false
		}
		if p := u.Scheme + "://" + u.Host; !slices.Contains(ignored, p) {
			ignored = append(ignored, p)
		}
		return true
	})
	slices.Sort(ignored)
	return rest, ignored
}

// parseProxy reads an address as httpproxy does: the scheme may be missing.
func parseProxy(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		u, err = url.Parse("http://" + s)
	}
	if err != nil {
		return nil
	}
	return u
}

// isOwn looks only at 127.0.0.1 in every way that it can be written: our
// proxies listen on that address alone. A connection to 0.0.0.0 leads there,
// and on Windows Go also does that with ::, with or without a zone. One to
// another address in 127.0.0.0/8 or to ::1 does not reach them, so on those
// there is another program's proxy, and that one must stay.
//
// No name is looked up. So a name that only the hosts file or the resolver
// turns into 127.0.0.1, such as localhost.localdomain or x.localhost, is not
// recognised, and with it a daemon would connect through itself.
func isOwn(u *url.URL, ports []int) bool {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host != "localhost" {
		ip, err := netip.ParseAddr(host)
		if err != nil {
			var ok bool
			if ip, ok = oldIPv4(host); !ok {
				return false
			}
		}
		ip = ip.Unmap().WithZone("")
		if ip != netip.AddrFrom4([4]byte{127, 0, 0, 1}) && !ip.IsUnspecified() {
			return false
		}
	}
	text := u.Port()
	if text == "" {
		text = map[string]string{"http": "80", "https": "443", "socks5": "1080", "socks5h": "1080"}[u.Scheme]
	}
	port, err := strconv.Atoi(text)
	return err == nil && slices.Contains(ports, port)
}

// oldIPv4 reads an address as the system's resolver does for a program that
// gives it a "name" (inet_aton): one to four numbers, the last one for all the
// bytes that are left, each decimal, octal with 0 or hexadecimal with 0x. So
// 127.1, 2130706433, 0x7f000001 and 0177.0.0.01 are all 127.0.0.1. Go itself
// takes none of them for an address, and then asks the resolver. Where the
// resolver does not know these forms either, nothing is reached at all.
func oldIPv4(host string) (netip.Addr, bool) {
	parts := strings.Split(host, ".")
	if len(parts) > 4 {
		return netip.Addr{}, false
	}
	var ip uint64
	for n, part := range parts {
		base, digits := 10, part
		switch {
		case strings.HasPrefix(part, "0x"): // host is in small letters
			base, digits = 16, part[2:]
		case len(part) > 1 && part[0] == '0':
			base, digits = 8, part[1:]
		}
		v, err := strconv.ParseUint(digits, base, 32) // no sign, no "_"
		if err != nil {
			return netip.Addr{}, false
		}
		bytes := 1
		if n == len(parts)-1 {
			bytes = 4 - n
		}
		if v >= 1<<(8*bytes) {
			return netip.Addr{}, false
		}
		ip = ip<<(8*bytes) | v
	}
	return netip.AddrFrom4([4]byte{byte(ip >> 24), byte(ip >> 16), byte(ip >> 8), byte(ip)}), true
}

// proxyPorts are those of every account. It takes no lock that Accounts does,
// so a snapshot can use it: they are from the last time that a policy was
// written, see updateReach. Each start of a daemon does that first.
func (c *Config) proxyPorts() []int {
	if p := c.ports.Load(); p != nil {
		return *p
	}
	return nil
}

func portsOf(accounts []account.Account) (ports []int) {
	for _, a := range accounts {
		ports = append(ports, a.AllPorts()...) // also of ByeDPI
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

// usesOwn says whether a daemon goes to its control server through a proxy
// that is ours now. It was not when the daemon started, or an older layer
// started it.
func (i *Instance) usesOwn(p process) bool {
	if p.Proxy == nil || *p.Proxy == "" || p.Options.ControlProxy != "" || p.Options.ByeDPIPort != 0 {
		return false
	}
	u := parseProxy(*p.Proxy)
	return u != nil && isOwn(u, i.cfg.proxyPorts())
}

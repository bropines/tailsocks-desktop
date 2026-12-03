package account

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"tailscale.com/net/tsaddr"
)

// NoControlProxy as Options.ControlProxy is a direct connection, whatever the
// system says. The empty value takes the proxy variables of the system.
const NoControlProxy = "none"

const maxProxyAuth = 255 // of SOCKS5, for the name and for the password

// ParseControlProxy checks the address of a proxy as a person enters it. It
// returns the address as it is stored, without the password, and the password
// if there is one. tailscaled would go around an address that it does not
// understand, without a word. The errors never repeat the text: it may hold a
// password.
func ParseControlProxy(s string) (address, password string, err error) {
	s = strings.TrimSpace(s)
	if s == "" || s == NoControlProxy {
		return s, "", nil
	}
	if !strings.Contains(s, "://") {
		return "", "", errors.New("the proxy's address must begin with socks5://, socks5h://, http:// or https://")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", errors.New("the proxy's address is not valid; write special characters in the name and password as %XX, for example %40 for @")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "socks5", "socks5h", "http", "https":
	default:
		return "", "", fmt.Errorf("a proxy of the type %.20q is not supported: use socks5://, socks5h://, http:// or https://", u.Scheme)
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", "", errors.New("the proxy's address must end after the port; write special characters in the name and password as %XX")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", "", errors.New("the proxy's address needs a host")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return "", "", errors.New("the proxy's address needs a port from 1 to 65535, for example :1080")
	}
	out := url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.FormatUint(port, 10))}
	if name := u.User.Username(); name != "" {
		out.User = url.User(name)
	}
	password, _ = u.User.Password()
	address = out.String()
	return address, password, CheckControlProxyPassword(address, password)
}

// CheckControlProxyPassword checks a password for an address from
// ParseControlProxy.
func CheckControlProxyPassword(address, password string) error {
	u, err := url.Parse(address)
	if err != nil {
		return errors.New("the proxy's address is not valid")
	}
	name := u.User.Username()
	switch {
	case password != "" && u.Host == "":
		return errors.New("there is no proxy that the password could be for")
	case password != "" && name == "":
		return errors.New("a password for the proxy needs a name too")
	case len(name) > maxProxyAuth || len(password) > maxProxyAuth:
		return fmt.Errorf("the name and the password for the proxy can have up to %d bytes each", maxProxyAuth)
	case strings.Contains(name, ":") && !strings.HasPrefix(u.Scheme, "socks5"):
		return errors.New("the name for an HTTP proxy cannot have a colon")
	case strings.ContainsFunc(name+password, unicode.IsControl):
		return errors.New("the name and the password for the proxy cannot have control characters")
	}
	return nil
}

// ParseDNSServers checks a list of addresses as a person enters it, and
// returns it in one form: the same servers always give the same string.
// Private addresses are fine, a DNS server at home is normal.
func ParseDNSServers(s string) (string, error) {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		ip, err := netip.ParseAddr(f)
		if err != nil {
			return "", fmt.Errorf("the DNS server %.60q is not an IP address", f)
		}
		ip = ip.Unmap()
		switch {
		case ip == tsaddr.TailscaleServiceIP() || ip == tsaddr.TailscaleServiceIPv6():
			return "", fmt.Errorf("%s is tailscaled itself, it would ask itself", ip)
		case ip.IsUnspecified() || ip.IsMulticast():
			return "", fmt.Errorf("%s cannot be a DNS server", ip)
		}
		if a := ip.String(); !slices.Contains(out, a) { // the order is the order of asking
			out = append(out, a)
		}
	}
	return strings.Join(out, ","), nil
}

// ParseProxyDoH checks the address of a DNS-over-HTTPS server for the proxies'
// names, as a person enters it: "" for none, or an https:// or http:// URL
// with a host, without a password, query or fragment. Plain http is normal for
// a server in the tailnet or the LAN. tailscaled checks it again
// (tsdial.ParseProxyDoH) and does not start with a wrong one.
func ParseProxyDoH(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return "", fmt.Errorf("the DNS-over-HTTPS address %.80q cannot be read: %v", s, err)
	case u.Scheme != "https" && u.Scheme != "http":
		return "", fmt.Errorf("the DNS-over-HTTPS address %.80q must start with https:// or http://", s)
	case u.Host == "" || u.Hostname() == "":
		return "", fmt.Errorf("the DNS-over-HTTPS address %.80q has no host", s)
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return "", fmt.Errorf("the DNS-over-HTTPS address %.80q must be a host and a path, without a password, query or fragment", s)
	case len(s) > 512:
		return "", errors.New("the DNS-over-HTTPS address is too long")
	}
	return u.String(), nil
}

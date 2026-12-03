package admin

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A profile's own SOCKS5 proxy, like MODE_CUSTOM_SOCKS5 in Android's
// AdminProfile.kt (a9dae8cc). Unlike there, nothing ever connects directly
// instead: Android does that if the address is missing or not valid. If
// anything about the proxy is missing here, no request is sent.
//
// Profile.Via says that there is one. It can be no account, so an older
// version sends nothing with such a profile, and cannot save it without its
// proxy.
//
// The address and the name are in the profile's file. The password is only in
// Secrets, like the token.
const (
	viaSocks = protocol.AdminViaSocks

	// What SOCKS5 can send, in bytes.
	maxSocksText = 255
)

var socksHost = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_.-]{0,251}[A-Za-z0-9_])?\.?$`)

// checkSocks returns the address as host:port. Its errors never repeat it:
// somebody may have typed a password into it.
func checkSocks(raw string) (string, error) {
	bad := errors.New("the address of the SOCKS5 proxy must be like proxy.lan:1080, without a name or password")
	raw = strings.TrimSpace(raw)
	for _, scheme := range []string{"socks5://", "socks5h://"} {
		raw = strings.TrimPrefix(raw, scheme)
	}
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return "", bad
	}
	ip, err := netip.ParseAddr(host)
	if err == nil && ip.Zone() != "" || err != nil && !socksHost.MatchString(host) {
		return "", bad
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", bad
	}
	return net.JoinHostPort(strings.ToLower(host), strconv.FormatUint(n, 10)), nil
}

// socksText is for the name and the password. Spaces can be a part of them.
func socksText(s string) bool {
	return len(s) <= maxSocksText && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

// checkVia is the part of Profile.check about the connection. Without an
// address, the profile can be read but not saved or used: an older version
// that has changed the file does not keep the address, and that must not cost
// the other profiles.
func (p Profile) checkVia() (Profile, error) {
	if p.Via != viaSocks {
		p.SocksAddress, p.SocksUser = "", ""
		return p, nil
	}
	if !socksText(p.SocksUser) {
		return p, errors.New("the name for the SOCKS5 proxy is too long, or has characters that none has")
	}
	if p.SocksAddress = strings.TrimSpace(p.SocksAddress); p.SocksAddress == "" {
		return p, nil
	}
	var err error
	p.SocksAddress, err = checkSocks(p.SocksAddress)
	return p, err
}

func noSocksAddress() error {
	return errors.New("the address of the SOCKS5 proxy is missing: enter it")
}

// sameSocks says that the proxy's password of one is also for the other.
func (p Profile) sameSocks(q Profile) bool {
	return p.Via == viaSocks && q.Via == viaSocks && p.SocksAddress == q.SocksAddress && p.SocksUser == q.SocksUser
}

// socksSecret is the key of the proxy's password in Secrets. No ID of a
// profile has a "/".
func socksSecret(profile string) string { return profile + "/socks" }

// socksProxy is an error if anything is missing.
func (c *Console) socksProxy(p Profile) (*url.URL, error) {
	if p.SocksAddress == "" { // see checkVia
		return nil, noSocksAddress()
	}
	// With Go, the proxy also looks up the server's name.
	u := &url.URL{Scheme: "socks5", Host: p.SocksAddress}
	if p.SocksUser == "" {
		return u, nil
	}
	password, err := c.secrets.Get(socksSecret(p.ID))
	if err != nil {
		return nil, err
	}
	if password == "" {
		return nil, errors.New("the password of the SOCKS5 proxy is not known: enter it")
	}
	u.User = url.UserPassword(p.SocksUser, password)
	return u, nil
}

// SetSocksPassword ends what runs with the old one. The password is only for
// the proxy and the name that the user saw.
func (c *Console) SetSocksPassword(params protocol.AdminSocksPasswordParams) (protocol.AdminProfiles, error) {
	if !socksText(params.Password) {
		return protocol.AdminProfiles{}, bad(errors.New("this password is too long for SOCKS5, or has characters that none has"))
	}
	set := func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := c.load(); err != nil {
			return err
		}
		n := slices.IndexFunc(c.profiles, func(p Profile) bool { return p.ID == params.Profile })
		if n < 0 {
			return noProfile(params.Profile)
		}
		p := c.profiles[n]
		if p.Via != viaSocks || p.SocksUser == "" || p.SocksAddress != params.Address || p.SocksUser != params.User {
			return &failure{
				code: protocol.CodeAdminChanged,
				text: "the profile's proxy has changed, so the password was not kept. Look at the profile and enter it again",
			}
		}
		c.forget(p.ID)
		if params.Password == "" {
			return c.secrets.Delete(socksSecret(p.ID))
		}
		return c.secrets.Set(socksSecret(p.ID), params.Password)
	}
	if err := set(); err != nil {
		return protocol.AdminProfiles{}, err
	}
	return c.Profiles()
}

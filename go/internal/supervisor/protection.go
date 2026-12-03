package supervisor

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
)

// maxProxyAuth is the longest user name or password that SOCKS5 can carry
// (RFC 1929), in bytes.
const maxProxyAuth = 255

// DefaultProxyUser is used if the user wants no other name.
const DefaultProxyUser = "tailsocks"

// CheckProxyAuth returns why SOCKS5 or HTTP clients could not send these. The
// error never repeats them.
func CheckProxyAuth(a protocol.ProxyAuth) error {
	for _, f := range []struct{ name, text string }{{"user name", a.User}, {"password", a.Password}} {
		switch {
		case f.text == "":
			return fmt.Errorf("the proxy %s is empty", f.name)
		case len(f.text) > maxProxyAuth:
			return fmt.Errorf("the proxy %s is longer than %d bytes", f.name, maxProxyAuth)
		case !utf8.ValidString(f.text) || strings.ContainsFunc(f.text, unicode.IsControl):
			return fmt.Errorf("the proxy %s has characters that cannot be sent", f.name)
		}
	}
	if strings.Contains(a.User, ":") {
		return errors.New("the proxy user name must not contain a colon: the HTTP proxy could not tell where it ends")
	}
	return nil
}

// NewProxyPassword needs no encoding in a URL.
func NewProxyPassword() string { return rand.Text() }

// The password is in a file of its own, next to the node's keys. The file's
// name is a random revision, and account.Options holds only that. So a new
// password and the options change at the same moment, when accounts.json is
// replaced, and a crash before or after it leaves a pair that fits. It is
// also how a daemon that still has an old password is noticed.

func (i *Instance) proxyAuthDir() string { return filepath.Join(i.cfg.Dir(i.acc.ID), "proxy-auth") }

func (i *Instance) writeProxyAuth(rev string, a protocol.ProxyAuth) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(i.proxyAuthDir(), 0o700); err != nil {
		return err
	}
	return account.WriteFile(filepath.Join(i.proxyAuthDir(), rev), b)
}

func (i *Instance) readProxyAuth(rev string) (a protocol.ProxyAuth, err error) {
	path := filepath.Join(i.proxyAuthDir(), rev)
	b, err := os.ReadFile(path)
	if err != nil {
		return a, err
	}
	if json.Unmarshal(b, &a) != nil { // its error may show a part of the file
		return protocol.ProxyAuth{}, fmt.Errorf("%s is damaged", path)
	}
	if err := CheckProxyAuth(a); err != nil {
		return protocol.ProxyAuth{}, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

// cleanProxyAuth deletes every password but the one that is in use. It also
// finds what a crash has left, even half a file.
func (i *Instance) cleanProxyAuth(keep string) error {
	files, err := os.ReadDir(i.proxyAuthDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, f := range files {
		if f.Name() != keep {
			errs = append(errs, os.Remove(filepath.Join(i.proxyAuthDir(), f.Name())))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("an old proxy password could not be deleted: %w", err)
	}
	return nil
}

// proxyAuthEnv is how tailscaled gets the password. If one is wanted but
// cannot be read, it must not start: its proxies would be open.
func (i *Instance) proxyAuthEnv(o account.Options) ([]string, error) {
	if o.ProxyAuth == "" {
		return nil, nil
	}
	a, err := i.readProxyAuth(o.ProxyAuth)
	if err != nil {
		return nil, fmt.Errorf("the proxy password cannot be used, so the proxies stay closed; set a new one or remove it: %w", err)
	}
	return []string{"TS_SOCKS5_USER=" + a.User, "TS_SOCKS5_PASS=" + a.Password}, nil
}

// ProxyAuth returns the password, for a user who asks to see or copy it.
func (i *Instance) ProxyAuth() (protocol.ProxyAuth, error) {
	i.op.Lock()
	defer i.op.Unlock()
	rev := i.options().ProxyAuth
	if rev == "" {
		return protocol.ProxyAuth{}, fmt.Errorf("%w: the proxies have no password", ErrState)
	}
	return i.readProxyAuth(rev)
}

// SetProxyAuth changes the password, which has passed CheckProxyAuth, or
// removes it if a is nil. Like any other option it restarts the daemon.
// Without a password the proxies are not open to the local network either.
// Both are recorded at once, and the daemon that had them open ends before the
// next one starts.
func (i *Instance) SetProxyAuth(a *protocol.ProxyAuth, record func(account.Options) error) error {
	rev := ""
	if a != nil {
		rev = rand.Text()
	}
	var left error
	err := i.SetOptions(func(o *account.Options) {
		o.ProxyAuth = rev
		if rev == "" {
			o.CloseLAN()
		}
	}, func(o account.Options) error {
		old := i.options()
		// This changes nothing, but fails if the account was removed
		// meanwhile. Then its folder must not come back.
		if err := record(old); err != nil {
			return err
		}
		var err error
		if a != nil {
			err = i.writeProxyAuth(rev, *a)
		}
		if err == nil {
			err = record(o)
		}
		if err != nil {
			return errors.Join(err, i.cleanProxyAuth(old.ProxyAuth))
		}
		left = i.cleanProxyAuth(rev)
		return nil
	})
	return errors.Join(err, left)
}

// The codes of tailscaled's warnings, see cmd/tailscaled/exit_guard.go.
const (
	warnBlocking  health.WarnableCode = "tailsocks-exit-guard"
	warnDirectDNS health.WarnableCode = "tailsocks-exit-guard-dns"
)

// killSwitch reads the warnings. Nil means that nothing is known.
func killSwitch(o account.Options, h *health.State) *protocol.KillSwitch {
	if h == nil || !o.KillSwitch {
		return nil
	}
	_, blocking := h.Warnings[warnBlocking]
	_, direct := h.Warnings[warnDirectDNS]
	return &protocol.KillSwitch{Blocking: blocking, DirectDNS: direct}
}

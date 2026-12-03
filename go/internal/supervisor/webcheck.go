package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	xproxy "golang.org/x/net/proxy"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

const (
	webTimeout = 10 * time.Second
	// The most that is read of an answer, from the proxy and from the device.
	webMaxHeader = 64 << 10
	webMaxText   = 300 // of a text from outside, in characters
)

// dnsName is a full name that cannot be read as anything else in a URL.
var dnsName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)

// webHost is the name or the address that tailscaled itself has for a device.
// Both are from the control server. HostName, which the snapshot also uses, is
// not: its owner may have written any other address there.
func webHost(p *ipnstate.PeerStatus) string {
	name := strings.TrimSuffix(p.DNSName, ".")
	if _, err := netip.ParseAddr(name); err != nil && dnsName.MatchString(name) {
		return name
	}
	for _, v4 := range []bool{true, false} {
		for _, ip := range p.TailscaleIPs {
			if ip.Is4() == v4 {
				return ip.String()
			}
		}
	}
	return ""
}

// WebCheck opens the web page of another device through the account's proxy.
// It takes a while, so it does not hold the lock for operations.
func (i *Instance) WebCheck(ctx context.Context, id string) (w protocol.WebCheck, err error) {
	if err := i.needRunning(); err != nil {
		return w, err
	}
	pid := i.View().PID
	auth, err := i.webAuth()
	if err != nil {
		return w, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	// A tailscaled that is not connected has no routes, so its proxy would
	// connect directly.
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return w, err
	}
	host := ""
	for _, p := range st.Peer {
		if string(p.ID) == id {
			host = webHost(p)
		}
	}
	if host == "" {
		return w, fmt.Errorf("%w: this device is not there, or has no address", ErrState)
	}
	proxy, err := i.webAddr()
	if err != nil {
		return w, err
	}
	w = webCheck(ctx, proxy, auth, host, cmp.Or(i.cfg.WebPort, 80))
	if v := i.View(); v.PID != pid || v.Process != protocol.ProcessRunning || v.State != ipn.Running.String() {
		return protocol.WebCheck{}, fmt.Errorf("%w: the account was restarted or disconnected during the check", ErrState)
	}
	return w, nil
}

// webAuth is the proxies' password, or none. Unlike ProxyAuth it does not wait
// for an operation such as a login. If the password is changed meanwhile, its
// file may be gone: then the daemon is started again, and the check ends with
// that reason or with this error.
func (i *Instance) webAuth() (protocol.ProxyAuth, error) {
	rev := i.options().ProxyAuth
	if rev == "" {
		return protocol.ProxyAuth{}, nil
	}
	return i.readProxyAuth(rev)
}

// webError is an error with its WebCheck.Result.
type webError struct{ result, text string }

func (e webError) Error() string { return e.text }

// webCheck makes one request. The only address that it connects to is the
// proxy's. No proxy of the environment is used.
func webCheck(ctx context.Context, proxy string, auth protocol.ProxyAuth, host string, port int) protocol.WebCheck {
	ctx, cancel := context.WithTimeout(ctx, webTimeout)
	defer cancel()
	authority := strings.TrimSuffix(net.JoinHostPort(host, strconv.Itoa(port)), ":80")
	w := protocol.WebCheck{URL: (&url.URL{Scheme: "http", Host: authority, Path: "/"}).String()}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return webTunnel(ctx, proxy, auth, addr)
		},
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: webMaxHeader,
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.URL, nil)
	if err != nil {
		w.Result, w.Error = protocol.WebFailed, webText(err.Error())
		return w
	}
	req.Header.Set("User-Agent", "TailSocks")
	res, err := tr.RoundTrip(req) // unlike a Client it follows nothing
	var known webError
	switch {
	case err == nil:
		w.Result, w.Status, w.Redirect = protocol.WebAnswered, res.StatusCode, webText(res.Header.Get("Location"))
		res.Body.Close()
	case errors.As(err, &known):
		w.Result, w.Error = known.result, webText(known.text)
	case ctx.Err() != nil:
		w.Result = protocol.WebTimeout
	default:
		w.Result, w.Error = protocol.WebNotHTTP, webText(err.Error())
	}
	return w
}

// webText makes a text from outside safe to show.
func webText(s string) string {
	r := []rune(logfile.Clean([]byte(s)))
	if len(r) > webMaxText {
		return string(r[:webMaxText]) + "…"
	}
	return string(r)
}

// webTunnel asks the account's SOCKS5 proxy for a connection to addr, with the
// proxy's login. The names are asked by the proxy, and tailscaled says why it
// could not connect.
func webTunnel(ctx context.Context, proxy string, auth protocol.ProxyAuth, addr string) (net.Conn, error) {
	var login *xproxy.Auth
	if auth.Password != "" {
		login = &xproxy.Auth{User: auth.User, Password: auth.Password}
	}
	// A proxy that does not answer is on this computer: not a result about the
	// device. Its error is marked here, before it looks like the device's.
	d, err := xproxy.SOCKS5("tcp", proxy, login, proxyDialer{})
	if err != nil {
		return nil, webError{protocol.WebNoProxy, err.Error()}
	}
	conn, err := d.(xproxy.ContextDialer).DialContext(ctx, "tcp", addr)
	if err == nil {
		return conn, nil
	}
	var known webError
	text := err.Error()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.As(err, &known):
		return nil, known
	case strings.Contains(text, "authentication failed"), strings.Contains(text, "unacceptable"):
		return nil, webError{protocol.WebNoProxy, "the proxy did not accept the account's password"}
	case strings.Contains(text, "unexpected protocol version"), strings.Contains(text, "EOF"):
		return nil, webError{protocol.WebNoProxy, "that is not a SOCKS5 proxy: " + text}
	case strings.Contains(text, "connection refused"):
		return nil, webError{protocol.WebRefused, text}
	case strings.Contains(text, "timed out"), strings.Contains(text, "TTL expired"):
		return nil, webError{protocol.WebTimeout, text}
	case strings.Contains(text, "socks connect"):
		return nil, webError{protocol.WebFailed, text}
	}
	return nil, webError{protocol.WebNoProxy, text} // it did not speak SOCKS5
}

// proxyDialer connects to the proxy itself. What goes wrong there is the
// proxy's, not the device's.
type proxyDialer struct{}

func (proxyDialer) Dial(network, addr string) (net.Conn, error) {
	return proxyDialer{}.DialContext(context.Background(), network, addr)
}

func (proxyDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, network, addr)
	if err != nil {
		return nil, webError{protocol.WebNoProxy, err.Error()}
	}
	return conn, nil
}

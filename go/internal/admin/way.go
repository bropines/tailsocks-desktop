package admin

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/http/httpproxy"
)

const connectTimeout = 15 * time.Second

// way is how a profile's requests reach its server. It is made again for each
// request, so it is always true.
//
// With an account, its proxy connects, and there is no other way if that
// fails. Unlike Android, also a read never goes around it. Without one, the
// layer itself connects. The kill switch of an account does not cover that, so
// then there is a question. One of TUN covers the whole computer, also this.
type way struct {
	via   string   // an account
	proxy *url.URL // the profile's own, or of the environment for a direct connection
	own   bool     // the proxy is the profile's own, see socks.go
	shown string   // proxy without its name and password
	ask   *protocol.AdminAsk
}

// key is another one if connections of another way must not be used. It may
// have a password.
func (w way) key() string {
	switch {
	case w.own:
		return "own " + w.proxy.String()
	case w.proxy != nil:
		return w.proxy.String()
	}
	return "account " + w.via
}

func (c *Console) way(p Profile, accounts []protocol.Account) (way, error) {
	return c.wayTo(p, accounts, "")
}

// wayTo is the way to another address than the profile's own, which goes the
// profile's way: through its account or its SOCKS5 proxy, or from the layer
// (with the proxy of its environment, if the address needs one). target "" is
// the profile's server.
func (c *Console) wayTo(p Profile, accounts []protocol.Account, target string) (way, error) {
	w := way{via: p.Via}
	if p.Via == viaSocks {
		w.via = ""
	}
	at := p.base()
	if target != "" {
		at = target
	}
	u, err := url.Parse(at)
	if err != nil || u.Hostname() == "" {
		return w, errors.New("the profile's address is not valid")
	}
	here := false
	if p.Via == viaSocks {
		// Nothing is "here": also localhost is looked up by the proxy, which
		// can be anywhere. One on this computer can lead anywhere too.
		if w.proxy, err = c.socksProxy(p); err != nil {
			return w, err
		}
		w.own, w.shown = true, "socks5://"+clean(p.SocksAddress)
	} else if p.Via == "" {
		if here = loopback(u.Hostname()); !here {
			if w.proxy, err = c.environment(u); err != nil {
				return w, err
			}
		}
		if w.proxy != nil {
			w.shown = clean(w.proxy.Scheme + "://" + w.proxy.Host)
		}
	} else if !slices.ContainsFunc(accounts, func(a protocol.Account) bool { return a.ID == p.Via }) {
		return w, errors.New("the account for the connection is not there any more: choose another connection")
	}
	var ask protocol.AdminAsk
	if found := guards(accounts); !here && !slices.ContainsFunc(found, func(g protocol.AdminGuard) bool { return g.ID == p.Via }) {
		ask.Guards = found
	}
	ask.Plain = u.Scheme == "http" && (!private(u.Hostname()) || w.proxy != nil && !private(w.proxy.Hostname()))
	if len(ask.Guards) == 0 && !ask.Plain {
		return w, nil
	}
	// The yes is for exactly this server, way and risk. w.key may have a
	// password.
	b, err := json.Marshal([]any{at, p.Via, w.shown, p.SocksUser, ask})
	if err != nil {
		return w, err
	}
	sum := sha256.Sum256(b)
	ask.Key = hex.EncodeToString(sum[:16])
	w.ask = &ask
	return w, nil
}

// guards are the accounts whose kill switch protects an exit node. If it is not
// known whether one is selected, it may be.
func guards(accounts []protocol.Account) (out []protocol.AdminGuard) {
	for _, a := range accounts {
		blocking := a.KillSwitch != nil && a.KillSwitch.Blocking
		if a.Options.KillSwitch && (a.Prefs == nil || a.ExitNode != "" || blocking) {
			out = append(out, protocol.AdminGuard{ID: a.ID, Name: a.Name})
		}
	}
	return out
}

// environment is the proxy of the layer's variables, or nil. Like the check for
// updates it also uses ALL_PROXY, and an address that it does not understand
// is an error and not a direct connection.
func (c *Console) environment(u *url.URL) (*url.URL, error) {
	env := c.environ
	if env == nil {
		env = os.Environ()
	}
	get := func(names ...string) string {
		for _, name := range names {
			for _, s := range slices.Backward(env) { // the last one counts
				k, v, _ := strings.Cut(s, "=")
				if k == name || runtime.GOOS == "windows" && strings.EqualFold(k, name) {
					if v != "" {
						return v
					}
					break
				}
			}
		}
		return ""
	}
	proxy := get("https_proxy", "HTTPS_PROXY")
	if u.Scheme == "http" {
		proxy = get("http_proxy", "HTTP_PROXY")
	}
	proxy = cmp.Or(proxy, get("all_proxy", "ALL_PROXY"))
	// Go's package only decides about NO_PROXY.
	const any = "http://127.0.0.1:1"
	noProxy := httpproxy.Config{HTTPProxy: any, HTTPSProxy: any, NoProxy: get("no_proxy", "NO_PROXY")}
	if used, err := noProxy.ProxyFunc()(u); proxy == "" || used == nil || err != nil {
		return nil, err
	}
	if !strings.Contains(proxy, "://") {
		proxy = "http://" + proxy
	}
	p, err := url.Parse(proxy)
	if err != nil || p.Hostname() == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, p.Scheme) {
		// Without err, it may have a password.
		return nil, errors.New("the proxy in the variable HTTP_PROXY, HTTPS_PROXY or ALL_PROXY must be an address with http, https, socks5 or socks5h")
	}
	return p, nil
}

// conns has the connections of one way. They close when they are not used.
type conns struct {
	mu  sync.Mutex
	key string
	tr  *http.Transport
}

func (c *conns) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tr != nil {
		c.tr.CloseIdleConnections()
	}
	c.tr = nil
}

// transport is for one request. Go sends some requests again if a connection
// that was used before has ended. So each change has a new one, and it is
// HTTP/1, which has no other reason to do that.
func (s *session) transport(w way, change bool) *http.Transport {
	s.conns.mu.Lock()
	defer s.conns.mu.Unlock()
	if s.conns.tr == nil || s.conns.key != w.key() {
		if s.conns.tr != nil {
			s.conns.tr.CloseIdleConnections()
		}
		s.conns.key, s.conns.tr = w.key(), s.newTransport(w)
	}
	if !change {
		return s.conns.tr
	}
	once := s.newTransport(w)
	once.DisableKeepAlives = true
	return once
}

func (s *session) newTransport(w way) *http.Transport {
	dial := s.c.dial
	if w.via != "" {
		dial = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return s.c.host.Dial(ctx, w.via, addr)
		}
	}
	tr := &http.Transport{
		DialContext:            dial, // with it, there is no HTTP/2
		TLSHandshakeTimeout:    connectTimeout,
		IdleConnTimeout:        30 * time.Second,
		MaxIdleConnsPerHost:    maxRequests,
		MaxResponseHeaderBytes: maxHeader,
	}
	if s.c.tls != nil {
		tr.TLSClientConfig = s.c.tls.Clone()
	}
	if w.proxy != nil {
		tr.Proxy = http.ProxyURL(w.proxy)
	}
	return tr
}

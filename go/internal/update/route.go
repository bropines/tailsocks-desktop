package update

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/http/httpproxy"
)

var proxySchemes = []string{"http", "https", "socks5", "socks5h"}

// decide chooses how a check reaches GitHub. The proxy is nil for none and
// source says where the choice came from. An error is a reason to ask nobody:
// a route that cannot be used never turns into a direct question.
func (c *Checker) decide(ctx context.Context, route *protocol.UpdateRoute) (p *url.URL, source string, err error) {
	if route == nil {
		route = &protocol.UpdateRoute{}
	}
	switch route.Mode {
	case "", protocol.UpdateRouteAuto:
		return c.automatic(ctx)
	case protocol.UpdateRouteSystem:
		sys, err := c.system(ctx)
		if err != nil {
			return nil, "", fmt.Errorf("the proxy of the system cannot be read: %w", err)
		}
		p, err := fromSystem(sys)
		if err != nil {
			return nil, "", err
		}
		return p, protocol.UpdateSourceSystem, nil
	case protocol.UpdateRouteAccount:
		if c.Account == nil {
			return nil, "", errors.New("there are no accounts to take a proxy from")
		}
		addr, err := c.Account(route.Account)
		if err != nil {
			return nil, "", err
		}
		p, err := parseProxy(addr)
		if err != nil {
			return nil, "", fmt.Errorf("the proxy of the account: %w", err)
		}
		return p, protocol.UpdateSourceAccount, nil
	case protocol.UpdateRouteDirect:
		return nil, protocol.UpdateSourceDirect, nil
	case protocol.UpdateRouteCustom:
		p, err := parseProxy(route.Address)
		if err != nil {
			return nil, "", err
		}
		return p, protocol.UpdateSourceCustom, nil
	}
	return nil, "", fmt.Errorf("the way %.40q to GitHub is not known", route.Mode)
}

// automatic: the variables of the layer come first, as before. Whoever set
// them wants nothing to go around them. Then the proxy of the system, if it
// can be read: a system that has none, or cannot say, is not an error here.
func (c *Checker) automatic(ctx context.Context) (*url.URL, string, error) {
	p, set, err := c.fromEnv()
	switch {
	case err != nil:
		return nil, "", err
	case p != nil:
		return p, protocol.UpdateSourceEnv, nil
	case set: // NO_PROXY keeps GitHub away from it
		return nil, protocol.UpdateSourceDirect, nil
	}
	sys, err := c.system(ctx)
	if err != nil {
		return nil, protocol.UpdateSourceDirect, nil
	}
	if p, err := fromSystem(sys); err == nil && p != nil {
		return p, protocol.UpdateSourceSystem, nil
	}
	return nil, protocol.UpdateSourceDirect, nil
}

func (c *Checker) system(ctx context.Context) (SystemProxy, error) {
	if c.System != nil {
		return c.System(ctx)
	}
	return readSystem(ctx)
}

func (c *Checker) environ() []string {
	if c.Environ != nil {
		return c.Environ
	}
	return os.Environ()
}

// fromEnv is nil for none. Unlike net/http alone it also uses ALL_PROXY, as
// curl does: whoever sets only that one expects nothing to go around it. set
// says that a variable names a proxy, also one that NO_PROXY does not allow.
func (c *Checker) fromEnv() (p *url.URL, set bool, err error) {
	env := c.environ()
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
	u, err := url.Parse(api)
	if err != nil {
		return nil, false, err
	}
	// The order of the names is that of Go's own package. That package takes
	// some bad addresses for no proxy, so it only decides about NO_PROXY.
	proxy := cmp.Or(get("https_proxy", "HTTPS_PROXY"), get("all_proxy", "ALL_PROXY"))
	if proxy == "" {
		return nil, false, nil
	}
	noProxy := httpproxy.Config{HTTPSProxy: "http://127.0.0.1:1", NoProxy: get("no_proxy", "NO_PROXY")}
	if used, err := noProxy.ProxyFunc()(u); used == nil || err != nil {
		return nil, true, err
	}
	p, err = parseProxy(proxy)
	if err != nil {
		// Without err, it may have a password.
		return nil, true, errors.New("the proxy in the variable HTTPS_PROXY or ALL_PROXY must be an address with http, https, socks5 or socks5h")
	}
	return p, true, nil
}

// parseProxy reads an address that was typed or set. Its reason never has the
// address, which may have a password. An address without a scheme is http, as
// in the variables.
func parseProxy(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("the address of the proxy is empty")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	p, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("the address of the proxy is not an address; use the form http://host:port")
	}
	if !slices.Contains(proxySchemes, p.Scheme) {
		return nil, fmt.Errorf("the address of the proxy must start with http, https, socks5 or socks5h, not %.20q", p.Scheme)
	}
	if p.Hostname() == "" {
		return nil, errors.New("the address of the proxy has no host")
	}
	if port := p.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return nil, errors.New("the port of the proxy must be from 1 to 65535")
		}
	}
	if p.Path != "" && p.Path != "/" || p.RawQuery != "" || p.Fragment != "" {
		return nil, errors.New("the address of the proxy is only a scheme, a host and a port")
	}
	return p, nil
}

// fromSystem picks what the system says for https: a proxy for it, else a
// SOCKS one, else one for everything. The list of hosts that it does not
// proxy is respected for GitHub. nil is no proxy.
func fromSystem(sys SystemProxy) (*url.URL, error) {
	if !sys.Enabled {
		if sys.Auto {
			return nil, errors.New("the system takes its proxy from a script (PAC), which is not supported; choose an address instead")
		}
		return nil, nil
	}
	var raw string
	switch {
	case sys.HTTPS != "":
		raw = "http://" + sys.HTTPS
	case sys.SOCKS != "":
		raw = "socks5://" + sys.SOCKS
	case sys.All != "":
		raw = sys.All
	default:
		return nil, nil
	}
	p, err := parseProxy(raw)
	if err != nil {
		return nil, errors.New("the proxy of the system is not an address that can be used")
	}
	var bypass []string
	for _, h := range sys.Bypass {
		if h = strings.TrimSpace(h); h != "" && h != "<local>" {
			bypass = append(bypass, h)
		}
	}
	u, err := url.Parse(api)
	if err != nil {
		return nil, err
	}
	cfg := httpproxy.Config{HTTPSProxy: "http://127.0.0.1:1", NoProxy: strings.Join(bypass, ",")}
	if used, err := cfg.ProxyFunc()(u); used == nil || err != nil {
		return nil, err
	}
	return p, nil
}

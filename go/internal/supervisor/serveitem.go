package supervisor

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/util/mak"
)

// serveItem is one thing that can be shared, without the name under which it
// is: that is the one at the time when it is put into a config. servepaused.go
// saves it as JSON.
type serveItem struct {
	Service string `json:"service,omitempty"` // empty for the device's own name
	Listen  string `json:"listen"`
	Port    uint16 `json:"port"`
	// Path and Web are only there for HTTPS and HTTP, and the rest for TCP.
	Path          string           `json:"path,omitempty"`
	Web           *ipn.HTTPHandler `json:"web,omitempty"`
	Forward       string           `json:"forward,omitempty"`
	ProxyProtocol int              `json:"proxy_protocol,omitempty"`
}

// itemAt is what the config has there. It is false if there is nothing, or if
// the port only has something at other paths.
func itemAt(sc *ipn.ServeConfig, at protocol.ServeRef) (it serveItem, there bool) {
	part := partOf(sc, at.Service)
	h := part.tcp[at.Port]
	it = serveItem{Service: at.Service, Listen: listenOf(h), Port: at.Port, Path: at.Path}
	if at.Path != "" {
		w := part.web[hostPort(at.Host, at.Port)]
		if w == nil {
			return it, false
		}
		web, there := w.Handlers[at.Path]
		it.Web = web.Clone()
		return it, there
	}
	if h == nil || isWeb(it.Listen) {
		return it, false
	}
	it.Forward, it.ProxyProtocol = h.TCPForward, h.ProxyProtocol
	return it, true
}

// target is what it leads to, or "" for what a user may not share.
func (it serveItem) target() (kind, target string) {
	if isWeb(it.Listen) {
		kind, target = webTarget(it.Web)
	} else if it.Forward != "" {
		kind, target = protocol.ServeForward, it.Forward
	}
	socket := kind == protocol.ServeProxy || kind == protocol.ServeForward
	if kind == protocol.ServeFile || kind == protocol.ServeNothing || socket && strings.HasPrefix(target, "unix:") {
		return "", ""
	}
	return kind, target
}

// wanted reads what the user wants to share. old is what it replaces, or nil.
func (s *serveState) wanted(c protocol.ServeChange, old *serveItem) (it serveItem, err error) {
	bad := func(format string, args ...any) error {
		return serveError(protocol.CodeServeTarget, format, args...)
	}
	switch c.Listen {
	case protocol.ServeHTTPS, protocol.ServeHTTP, protocol.ServeTCP, protocol.ServeTLS:
	default:
		return it, serveError(protocol.CodeServeListen, "devices can only connect with HTTPS, HTTP, TCP or TCP with TLS")
	}
	it = serveItem{Listen: c.Listen, Port: c.Port, ProxyProtocol: c.ProxyProtocol}
	if it.Service, err = s.serviceName(c.Service); err != nil {
		return it, err
	}
	if it.Path, err = parsePath(c.Listen, c.Path); err != nil {
		return it, err
	}
	web := isWeb(c.Listen)
	if c.ProxyProtocol < 0 || c.ProxyProtocol > 2 || web && c.ProxyProtocol != 0 {
		return it, bad("the PROXY protocol has the versions 1 and 2, and is only for TCP")
	}
	given := 0
	for _, text := range []string{c.Target, c.Text, c.Redirect} {
		if text != "" {
			given++
		}
	}
	switch {
	case given == 0 && old != nil:
		if kind, _ := old.target(); kind == "" || web != isWeb(old.Listen) {
			return it, bad("what it leads to cannot stay the same with this change, so enter it")
		}
		it.Web, it.Forward = old.Web.Clone(), old.Forward
	case given != 1 || !web && c.Target == "":
		return it, bad("give only one of a target, a text and a redirect, and for TCP a target")
	case len(c.Text) > protocol.ServeMaxText || len(c.Redirect) > protocol.ServeMaxText:
		return it, bad("the text or the redirect is longer than %d bytes", protocol.ServeMaxText)
	case c.Text != "":
		it.Web = &ipn.HTTPHandler{Text: c.Text}
	case c.Redirect != "":
		to, err := parseRedirect(c.Redirect)
		if err != nil {
			return it, err
		}
		it.Web = &ipn.HTTPHandler{Redirect: to}
	default:
		to, err := parseTarget(c.Listen, c.Target)
		if err != nil {
			return it, err
		}
		if web {
			it.Web = &ipn.HTTPHandler{Proxy: to}
		} else {
			it.Forward = to
		}
	}
	return it, s.checkTarget(it)
}

func (s *serveState) checkTarget(it serveItem) error {
	kind, target := it.target()
	if kind == "" {
		return serveError(protocol.CodeServeTarget, "it leads to nothing that can be shared here. tailscaled lets only an administrator share files and Unix sockets, and TailSocks does not run as one")
	}
	if (kind == protocol.ServeProxy || kind == protocol.ServeForward) && leadsToOwn(target, s.own) {
		return ownProxyError()
	}
	return nil
}

// keepOptions takes over what only other programs can set.
func (it *serveItem) keepOptions(old serveItem) {
	if it.Web != nil && old.Web != nil && it.Web.Proxy != "" && old.Web.Proxy != "" {
		it.Web.AcceptAppCaps = slices.Clone(old.Web.AcceptAppCaps)
	}
}

// parseRedirect wants what tailscaled can send, with a status that makes a
// browser go there. Like Android, it takes an address without a scheme.
func parseRedirect(text string) (string, error) {
	bad := func(why string) error {
		return serveError(protocol.CodeServeTarget, "the redirect %q cannot be used: %s", webText(text), why)
	}
	status, to := "", strings.TrimSpace(text)
	if len(to) > 3 && to[3] == ':' {
		if n, err := strconv.Atoi(to[:3]); err == nil {
			switch n {
			case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			default:
				return "", bad("the status can only be 301, 302, 303, 307 or 308")
			}
			status, to = to[:4], to[4:]
		}
	}
	if !strings.Contains(to, "://") {
		to = "https://" + to
	}
	if strings.ContainsFunc(to, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) {
		return "", bad("it must not have spaces")
	}
	// As tailscaled fills it in for a request.
	u, err := url.Parse(strings.NewReplacer("${HOST}", "host.example", "${REQUEST_URI}", "/path").Replace(to))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || !isHost(u.Hostname()) {
		return "", bad("it must be an address such as https://example.com/page, without a name or password")
	}
	return status + to, nil
}

// place puts it into next, which already has all else that changes, and checks
// whether it may be there.
func (s *serveState) place(next *ipn.ServeConfig, it serveItem) error {
	cannot := func(format string, args ...any) error {
		return serveError(protocol.CodeServeListen, format, args...)
	}
	host := s.host()
	if host == "" {
		return cannot("this device has no name in the network, so there would be no address")
	}
	secure := it.Listen == protocol.ServeHTTPS || it.Listen == protocol.ServeTLS
	if secure && !s.https() {
		return serveError(protocol.CodeServeHTTPS, "the network gives this device no HTTPS certificate. On Tailscale an admin can turn HTTPS on, and Headscale does not offer it. HTTP and TCP without TLS work without it")
	}
	if it.Service != "" {
		if err := s.mayHost(); err != nil {
			return err
		}
		if svc := s.config.Services[tailcfg.ServiceName(it.Service)]; svc != nil && svc.Tun {
			return cannot("another program has set that all traffic of %s goes to the system (--tun), so it cannot have entries", webText(it.Service))
		}
	} else if err := s.devicePort(it.Port); err != nil {
		return err
	}
	// tailscaled compares the port with what is there before the change, and
	// not with what the change leaves of it.
	if old, used := partOf(s.config, it.Service).tcp[it.Port]; used && listenOf(old) != it.Listen {
		return cannot("port %d is already used with %s. Choose another port, or first remove what is there", it.Port, cmp.Or(listenOf(old), "something else"))
	}
	if !setItem(next, it, host) {
		return serviceError("a Service cannot be called %q", webText(it.Service))
	}
	return nil
}

// devicePort says why a port under the device's own name cannot be used.
func (s *serveState) devicePort(port uint16) error {
	if port == 22 && s.prefs.RunSSH {
		return serveError(protocol.CodeServeListen, "port 22 belongs to Tailscale SSH")
	}
	for _, session := range s.config.Foreground {
		if session == nil {
			continue
		}
		if _, used := session.TCP[port]; used {
			return serveError(protocol.CodeServeFixed, "another program, such as tailscale serve in a terminal, shares something on port %d until it ends", port)
		}
	}
	return nil
}

// setItem is false if the name of the Service is wrong. ipn would take that
// for the name of the device. It does not expect values that are nil.
func setItem(sc *ipn.ServeConfig, it serveItem, device string) bool {
	name, host := device, hostOf(it.Service, device)
	service := tailcfg.AsServiceName(it.Service)
	if it.Service != "" {
		if service == "" {
			return false
		}
		name = it.Service
		if sc.Services[service] == nil {
			mak.Set(&sc.Services, service, new(ipn.ServiceConfig))
		}
	}
	_, network, _ := strings.Cut(device, ".")
	tls := it.Listen == protocol.ServeTLS
	switch {
	case isWeb(it.Listen):
		hp, web := hostPort(host, it.Port), partOf(sc, it.Service).web
		if w, there := web[hp]; there && w == nil {
			delete(web, hp)
		}
		sc.SetWebHandler(it.Web, name, it.Port, it.Path, it.Listen == protocol.ServeHTTPS, network)
	case service != "":
		sc.SetTCPForwardingForService(it.Port, it.Forward, tls, service, it.ProxyProtocol, network)
	default:
		sc.SetTCPForwarding(it.Port, it.Forward, tls, it.ProxyProtocol, device)
	}
	return true
}

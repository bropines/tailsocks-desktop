package supervisor

import (
	"cmp"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// What is in a serve config, and how it changes. Nothing here asks tailscaled.
// Any program can write a config, so each value in it may be nil.

func hostPort(host string, port uint16) ipn.HostPort {
	return ipn.HostPort(net.JoinHostPort(host, strconv.Itoa(int(port))))
}

func splitHostPort(hp ipn.HostPort) (host string, port uint16, err error) {
	host, _, err = net.SplitHostPort(string(hp))
	if err == nil {
		port, err = hp.Port()
	}
	return host, port, err
}

func listenOf(h *ipn.TCPPortHandler) string {
	switch { // in tailscaled's order
	case h == nil:
		return ""
	case h.HTTPS:
		return protocol.ServeHTTPS
	case h.HTTP:
		return protocol.ServeHTTP
	case h.TCPForward != "" && h.TerminateTLS != "":
		return protocol.ServeTLS
	case h.TCPForward != "":
		return protocol.ServeTCP
	}
	return ""
}

func isWeb(listen string) bool { return listen == protocol.ServeHTTPS || listen == protocol.ServeHTTP }

// funnelOn is whether Funnel is on for the port. The names in the config are
// not compared: if in doubt, an entry is on the internet.
func funnelOn(sc *ipn.ServeConfig, port uint16) bool {
	for hp, on := range sc.AllowFunnel {
		if _, p, err := splitHostPort(hp); on && err == nil && p == port {
			return true
		}
	}
	for _, session := range sc.Foreground {
		if session != nil && funnelOn(session, port) {
			return true
		}
	}
	return false
}

// hasWeb is whether the port has something to answer with.
func hasWeb(web map[ipn.HostPort]*ipn.WebServerConfig, port uint16) bool {
	for hp, w := range web {
		if _, p, err := splitHostPort(hp); err == nil && p == port && w != nil && len(w.Handlers) > 0 {
			return true
		}
	}
	return false
}

// serveEntries is all of the config, in a fixed order. Its texts are as they
// are, see shownEntries. host is the device's name.
func serveEntries(sc *ipn.ServeConfig, host string, own []int) (out []protocol.ServeEntry) {
	internet := func(port uint16) bool { return funnelOn(sc, port) }
	out = portEntries(sc.TCP, sc.Web, host, "", own, internet)
	listens := maps.Clone(sc.TCP)
	for _, session := range sc.Foreground {
		if session != nil {
			out = append(out, portEntries(session.TCP, session.Web, host, protocol.ServeForeground, own, internet)...)
			for port, h := range session.TCP {
				if listens == nil {
					listens = map[uint16]*ipn.TCPPortHandler{}
				}
				listens[port] = h
			}
		}
	}
	for name, svc := range sc.Services {
		if svc == nil {
			continue
		}
		service := hostOf(string(name), host)
		// Funnel does not lead to Services.
		never := func(uint16) bool { return false }
		all := portEntries(svc.TCP, svc.Web, service, protocol.ServeService, own, never)
		if svc.Tun {
			all = append(all, protocol.ServeEntry{Address: service, Kind: protocol.ServeTun, Fixed: protocol.ServeService})
		}
		for _, e := range all {
			e.Service = string(name)
			out = append(out, e)
		}
	}
	// What was left when its entry was removed. The next one there would be
	// on the internet at once.
	for hp, on := range sc.AllowFunnel {
		_, port, err := splitHostPort(hp)
		if _, listen := listens[port]; on && err == nil && !listen {
			out = append(out, protocol.ServeEntry{
				Address: string(hp), Kind: protocol.ServeNothing, Port: port, Internet: true, Unused: true,
			})
		}
	}
	slices.SortFunc(out, func(a, b protocol.ServeEntry) int {
		return cmp.Or(cmp.Compare(a.Fixed, b.Fixed), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Port, b.Port), cmp.Compare(a.Address, b.Address), cmp.Compare(a.Target, b.Target))
	})
	// It may have been there for several names.
	return slices.Compact(out)
}

func portEntries(
	tcp map[uint16]*ipn.TCPPortHandler, web map[ipn.HostPort]*ipn.WebServerConfig,
	host, fixed string, own []int, internet func(uint16) bool,
) (out []protocol.ServeEntry) {
	for hp, w := range web {
		name, port, err := splitHostPort(hp)
		if err != nil {
			out = append(out, protocol.ServeEntry{Address: string(hp), Unused: true, Fixed: "unreadable"})
			continue
		}
		if w == nil {
			continue
		}
		listen := listenOf(tcp[port])
		for at, h := range w.Handlers {
			e := protocol.ServeEntry{
				Listen: listen, Address: serveURL(listen, name, port, at),
				Port: port, Host: name, Path: at,
				Unused: !isWeb(listen), OtherName: name != host, Fixed: fixed,
			}
			e.Internet = !e.Unused && internet(port)
			e.Kind, e.Target = webTarget(h)
			e.OwnProxy = e.Kind == protocol.ServeProxy && leadsToOwn(e.Target, own)
			out = append(out, e)
		}
	}
	for port, h := range tcp {
		listen := listenOf(h)
		if isWeb(listen) && hasWeb(web, port) {
			continue
		}
		e := protocol.ServeEntry{
			Listen: listen, Address: serveURL(listen, host, port, "/"), Kind: protocol.ServeNothing,
			Port: port, Internet: internet(port), Fixed: fixed,
		}
		if listen == protocol.ServeTCP || listen == protocol.ServeTLS {
			e.Kind, e.Target, e.OwnProxy = protocol.ServeForward, h.TCPForward, leadsToOwn(h.TCPForward, own)
			e.ProxyProtocol = h.ProxyProtocol
			e.OtherName = listen == protocol.ServeTLS && h.TerminateTLS != host
		}
		out = append(out, e)
	}
	return out
}

func serveURL(listen, host string, port uint16, at string) string {
	address := string(hostPort(host, port))
	if !isWeb(listen) {
		return address
	}
	u := url.URL{Scheme: listen, Host: address, Path: at}
	if listen == protocol.ServeHTTPS && port == 443 || listen == protocol.ServeHTTP && port == 80 {
		u.Host = host
	}
	return u.String()
}

func webTarget(h *ipn.HTTPHandler) (kind, target string) {
	switch { // in tailscaled's order
	case h == nil:
	case h.Text != "":
		return protocol.ServeText, h.Text
	case h.Redirect != "":
		return protocol.ServeRedirect, h.Redirect
	case h.Path != "":
		return protocol.ServeFile, h.Path
	case h.Proxy != "":
		return protocol.ServeProxy, h.Proxy
	}
	return protocol.ServeNothing, ""
}

// shownEntries limits the texts that are only shown.
func shownEntries(all []protocol.ServeEntry) []protocol.ServeEntry {
	out := []protocol.ServeEntry{}
	for _, e := range all {
		shown := webText(e.Target)
		e.Address, e.Target, e.Short = webText(e.Address), shown, shown != e.Target
		out = append(out, e)
	}
	return out
}

// targetURL reads a target of any config as tailscaled does. It is nil for a
// Unix socket and for what cannot be read.
func targetURL(target string) *url.URL {
	if strings.HasPrefix(target, "unix:") {
		return nil
	}
	if _, err := strconv.ParseUint(target, 10, 16); err == nil {
		target = "127.0.0.1:" + target
	}
	// A zone of a TCP target is not escaped, so url.Parse would refuse it.
	if a, err := netip.ParseAddrPort(target); err == nil {
		target = netip.AddrPortFrom(a.Addr().WithZone(""), a.Port()).String()
	}
	if rest, ok := strings.CutPrefix(target, "https+insecure://"); ok {
		target = "https://" + rest
	}
	if !strings.Contains(target, "://") {
		target = "http://" + target
	}
	u, err := url.Parse(target)
	if err != nil {
		return nil
	}
	return u
}

// leadsToOwn looks up no names, like isOwn. Systems that know the names in
// localhost give them the address of localhost.
func leadsToOwn(target string, own []int) bool {
	u := targetURL(target)
	if u == nil {
		return false
	}
	if host := strings.TrimSuffix(strings.ToLower(u.Hostname()), "."); strings.HasSuffix(host, ".localhost") {
		u.Host = strings.TrimSuffix("localhost:"+u.Port(), ":")
	}
	return isOwn(u, own)
}

func isHere(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		var ok bool
		if ip, ok = oldIPv4(host); !ok {
			return false
		}
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsUnspecified()
}

// parseTarget reads what the user typed. The result is what tailscaled gets.
func parseTarget(listen, text string) (string, error) {
	bad := func(why string) error {
		return serveError(protocol.CodeServeTarget, "the target %q cannot be used: %s", webText(text), why)
	}
	target := strings.TrimSpace(text)
	if strings.HasPrefix(target, "unix:") || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "file:") {
		return "", bad("tailscaled lets only an administrator share files and Unix sockets, and TailSocks does not run as one")
	}
	if _, err := strconv.ParseUint(target, 10, 16); err == nil {
		// Not 127.0.0.1: some programs only listen on ::1.
		target = "localhost:" + target
	}
	schemes := []string{"http", "https", "https+insecure"}
	if !isWeb(listen) {
		schemes = []string{"tcp"}
	}
	if !strings.Contains(target, "://") {
		target = schemes[0] + "://" + target
	}
	u, err := url.Parse(target)
	switch {
	case err != nil:
		return "", bad("it is not an address such as localhost:3000")
	case !slices.Contains(schemes, u.Scheme):
		return "", bad("it can only begin with " + strings.Join(schemes, "://, ") + "://")
	case u.User != nil:
		return "", bad("a name or password would be saved and shown as plain text")
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return "", bad("it must not have a ? or a #")
	case !isHost(u.Hostname()):
		return "", bad("there is no host such as localhost")
	}
	port := u.Port()
	if n, err := strconv.ParseUint(port, 10, 16); port != "" && (err != nil || n == 0) {
		return "", bad("the port must be between 1 and 65535")
	}
	if !isWeb(listen) {
		if port == "" || u.Path != "" {
			return "", bad("for TCP it must be a host and a port, such as localhost:5432")
		}
		return net.JoinHostPort(u.Hostname(), port), nil
	}
	if port == "" && isHere(u.Hostname()) {
		return "", bad("the port is missing")
	}
	return u.String(), nil
}

func isHost(s string) bool {
	if _, err := netip.ParseAddr(s); err == nil {
		return true
	}
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return r != '-' && r != '_' && r != '.' && (r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r))
	})
}

// parsePath wants a path as tailscaled looks for it. Something else would be
// accepted and never be found.
func parsePath(listen, at string) (string, error) {
	if !isWeb(listen) {
		if at != "" {
			return "", serveError(protocol.CodeServeListen, "TCP has no path")
		}
		return "", nil
	}
	if at == "" {
		return "/", nil
	}
	clean := path.Clean(at)
	if clean != "/" && strings.HasSuffix(at, "/") {
		clean += "/"
	}
	if at[0] != '/' || clean != at || strings.ContainsAny(at, "?#%\\") || strings.ContainsFunc(at, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", serveError(protocol.CodeServeListen, "the path %q cannot be used, it must be like /app", webText(at))
	}
	return at, nil
}

// serveNext is what a change leaves behind.
type serveNext struct {
	config *ipn.ServeConfig // nil if it stays as it is
	// paused replaces what is paused if savePaused. With pausedFirst it has a
	// copy of what the config loses, so it is saved before that.
	paused                  []pausedServe
	savePaused, pausedFirst bool
	// See advertise.
	servicesBefore, servicesAfter []string
}

func notThere() error {
	return serveError(protocol.CodeServeChanged, "this is not there any more")
}

// changed returns a new config with everything that the change is not about.
func (s *serveState) changed(c protocol.ServeChange) (n serveNext, err error) {
	if err := checkSeveral(c); err != nil {
		return n, err
	}
	if c.Action == protocol.ServeForget {
		n.paused, err = s.dropPaused(refsOf(protocol.ServeRef{Paused: c.Paused}, c.Also))
		n.savePaused = true
		return n, err
	}
	if s.fixed != "" {
		return n, serveError(protocol.CodeServeFixed, "the config has parts that this version of TailSocks does not know, and they would be lost. Change it with the program that made it")
	}
	switch c.Action {
	case protocol.ServeServiceOn, protocol.ServeServiceOff, protocol.ServeServiceRemove:
		return s.changeService(c)
	}
	if c.Port == 0 && c.Action != protocol.ServeRemoveAll && c.Action != protocol.ServeResume {
		return n, serveError(protocol.CodeServeListen, "the port must be between 1 and 65535")
	}
	next := s.config.Clone()
	all := refsOf(protocol.ServeRef{Port: c.Port, Host: c.Host, Path: c.Path, Service: c.Service}, c.Also)
	funnel := refsOf(protocol.ServeRef{Port: c.Port}, c.Also)
	switch c.Action {
	case protocol.ServeAdd:
		err = s.add(next, c)
	case protocol.ServeEdit:
		if c.From == nil {
			return n, &protocol.Error{Code: protocol.CodeBadRequest, Message: "there is nothing to change"}
		}
		if c.From.Paused != "" {
			n.paused, err = s.editPaused(c)
			n.savePaused = true
			return n, err
		}
		err = s.edit(next, c)
	case protocol.ServePause:
		n.paused, err = s.pause(next, all)
		n.savePaused, n.pausedFirst = true, true
	case protocol.ServeResume:
		n.paused, err = s.resume(next, refsOf(protocol.ServeRef{Paused: c.Paused}, c.Also))
		n.savePaused = true
	case protocol.ServeRemove:
		for _, at := range all {
			if !removeEntry(next, at) {
				return n, notThere()
			}
		}
	case protocol.ServeRemoveAll:
		readable := func(hp ipn.HostPort) bool {
			_, _, err := splitHostPort(hp)
			return err == nil
		}
		next.TCP = nil
		maps.DeleteFunc(next.Web, func(hp ipn.HostPort, _ *ipn.WebServerConfig) bool { return readable(hp) })
		maps.DeleteFunc(next.AllowFunnel, func(hp ipn.HostPort, _ bool) bool { return readable(hp) })
	case protocol.ServeFunnelOn:
		for _, at := range funnel {
			if err := s.turnOnFunnel(next, at.Port); err != nil {
				return n, aboutPort(err, at.Port, len(funnel))
			}
		}
	case protocol.ServeFunnelOff:
		for _, at := range funnel {
			if !dropFunnel(next, at.Port) {
				return n, notThere()
			}
		}
	default:
		err = &protocol.Error{Code: protocol.CodeBadRequest, Message: "unknown action " + strconv.Quote(webText(c.Action))}
	}
	n.config = next
	n.servicesBefore, n.servicesAfter = serviceNames(s.config), serviceNames(next)
	return n, err
}

func (s *serveState) add(next *ipn.ServeConfig, c protocol.ServeChange) error {
	wanted, err := s.wanted(c, nil)
	if err != nil {
		return err
	}
	ports, err := wantedPorts(c)
	if err != nil {
		return err
	}
	for _, port := range ports {
		it := wanted.on(port)
		at := protocol.ServeRef{Port: port, Path: it.Path, Service: it.Service}
		if it.Path != "" {
			at.Host = hostOf(it.Service, s.host())
		}
		// With the same target, what else another program has set stays.
		if old, there := itemAt(next, at); there && old.Listen == it.Listen {
			oldKind, oldTarget := old.target()
			if kind, target := it.target(); kind == oldKind && target == oldTarget {
				it.keepOptions(old)
				it.ProxyProtocol = cmp.Or(it.ProxyProtocol, old.ProxyProtocol)
			}
		}
		if err := s.put(next, it, c.Funnel); err != nil {
			return aboutPort(err, port, len(ports))
		}
	}
	return nil
}

func (s *serveState) edit(next *ipn.ServeConfig, c protocol.ServeChange) error {
	from := refsOf(*c.From, c.Also)
	old, err := s.sameEntry(from)
	if err != nil {
		return err
	}
	wanted, err := s.wanted(c, &old)
	if err != nil {
		return err
	}
	ports, err := wantedPorts(c)
	if err != nil {
		return err
	}
	wanted.keepOptions(old)
	for _, at := range from {
		if !removeEntry(next, at) {
			return notThere()
		}
	}
	for _, port := range ports {
		stays := func(at protocol.ServeRef) bool { return at.Port == port && at.Service == "" }
		if wanted.Service == "" && slices.ContainsFunc(from, stays) {
			keepFunnel(next, s.config, port)
		}
		if err := s.put(next, wanted.on(port), c.Funnel); err != nil {
			return aboutPort(err, port, len(ports))
		}
	}
	return nil
}

func (s *serveState) put(next *ipn.ServeConfig, it serveItem, funnel bool) error {
	if err := s.place(next, it); err != nil {
		return err
	}
	if !funnel {
		return nil // if it is on for the port, the plan says so
	}
	if it.Service != "" {
		return noFunnelHere()
	}
	return s.turnOnFunnel(next, it.Port)
}

func noFunnelHere() error {
	return serveError(protocol.CodeServeFunnel, "Funnel can only be turned on for what is shared with HTTPS or TCP with TLS under the name that this device has now")
}

// hasFunnelEntry is whether the port has something for Funnel. Funnel finds
// the device by the name in TLS. As in the editor of Android
// (ServeActivity.kt, a9dae8cc), tailscaled must also end that TLS itself, with
// HTTPS or with TCP with TLS. Tailscale 1.104 can do both ("tailscale funnel
// --tls-terminated-tcp"), and takes its connections with the same code as
// those of the tailnet (ipnlocal, HandleIngressTCPConn). It would also pass on
// plain TCP, which only works with a program that has the certificate itself.
func hasFunnelEntry(sc *ipn.ServeConfig, host string, port uint16) bool {
	switch h := sc.TCP[port]; listenOf(h) {
	case protocol.ServeHTTPS:
		w := sc.Web[hostPort(host, port)]
		return w != nil && len(w.Handlers) > 0
	case protocol.ServeTLS:
		return h.TerminateTLS == host
	}
	return false
}

func ownProxyError() error {
	return serveError(protocol.CodeServeOwnProxy, "this is a proxy of TailSocks, or a port where one may still be. "+
		"Sharing it would give others this computer and the networks of all accounts, also if the proxy is closed to the network. "+
		"To let only this network use a proxy, open it in the settings under Local proxies")
}

func (s *serveState) turnOnFunnel(next *ipn.ServeConfig, port uint16) error {
	if !hasFunnelEntry(next, s.host(), port) {
		return noFunnelHere()
	}
	for _, e := range serveEntries(next, s.host(), s.own) {
		if e.Service == "" && e.Port == port && e.OwnProxy && !e.Unused {
			return ownProxyError()
		}
	}
	if err := s.mayFunnel(port); err != nil {
		return err
	}
	next.SetFunnel(s.host(), port, true)
	return nil
}

// removeEntry says whether the entry was there.
func removeEntry(next *ipn.ServeConfig, c protocol.ServeRef) bool {
	part := partOf(next, c.Service)
	if c.Path != "" {
		hp := hostPort(c.Host, c.Port)
		w := part.web[hp]
		if w == nil {
			return false
		}
		if _, there := w.Handlers[c.Path]; !there {
			return false
		}
		delete(w.Handlers, c.Path)
		if len(w.Handlers) == 0 {
			delete(part.web, hp)
		}
		// The port may also be for another name, or not for the web at all.
		if hasWeb(part.web, c.Port) || !isWeb(listenOf(part.tcp[c.Port])) && part.tcp[c.Port] != nil {
			return true
		}
	} else if h, there := part.tcp[c.Port]; !there {
		return c.Service == "" && dropFunnel(next, c.Port)
	} else if isWeb(listenOf(h)) && hasWeb(part.web, c.Port) {
		return false // meanwhile it got a path
	}
	delete(part.tcp, c.Port)
	if c.Service == "" {
		dropFunnel(next, c.Port)
	} else {
		dropEmpty(next, c.Service)
	}
	return true
}

// dropFunnel says whether there was something. That of a session of another
// program stays.
func dropFunnel(next *ipn.ServeConfig, port uint16) bool {
	before := len(next.AllowFunnel)
	maps.DeleteFunc(next.AllowFunnel, func(hp ipn.HostPort, _ bool) bool {
		_, p, err := splitHostPort(hp)
		return err == nil && p == port
	})
	return len(next.AllowFunnel) < before
}

// plan says what the change does, by comparing the whole config before and
// after it: a change of one entry can also open others.
func (s *serveState) plan(c protocol.ServeChange) (protocol.ServePlan, serveNext, error) {
	next, err := s.changed(c)
	if err != nil {
		return protocol.ServePlan{}, next, err
	}
	live := func(sc *ipn.ServeConfig) []protocol.ServeEntry {
		return slices.DeleteFunc(serveEntries(sc, s.host(), s.own), func(e protocol.ServeEntry) bool { return e.Unused })
	}
	before := live(s.config)
	after := before
	if next.config != nil {
		after = live(next.config)
	}
	// Those in all that have none like them in others.
	without := func(all, others []protocol.ServeEntry, internet bool) (out []protocol.ServeEntry) {
		for _, e := range all {
			if !slices.ContainsFunc(others, func(o protocol.ServeEntry) bool {
				return o.Address == e.Address && o.Listen == e.Listen && o.Kind == e.Kind && o.Target == e.Target &&
					o.Fixed == e.Fixed && o.Service == e.Service && o.ProxyProtocol == e.ProxyProtocol && o.OtherName == e.OtherName &&
					(!internet || o.Internet || !e.Internet)
			}) {
				out = append(out, e)
			}
		}
		return out
	}
	opens, closes := without(after, before, true), without(before, after, false)
	// What an edit is about is not something else.
	replaced := func(e protocol.ServeEntry) bool {
		from := protocol.ServeRef{Port: e.Port, Host: e.Host, Path: e.Path, Service: e.Service}
		return c.Action == protocol.ServeAdd || c.Action == protocol.ServeEdit && !slices.Contains(refsOf(*c.From, c.Also), from)
	}
	plan := protocol.ServePlan{ETag: s.version()}
	risks := map[string]bool{
		protocol.ServeRiskTailnet:  len(without(opens, before, false)) > 0,
		protocol.ServeRiskReplaces: slices.ContainsFunc(closes, replaced),
	}
	old := s.prefs.AdvertiseServices
	advertised, _ := advertiseAfter(old, next.servicesBefore, next.servicesAfter)
	plan.Advertises = onlyIn(advertised, old)
	plan.Withdraws = onlyIn(old, advertised)
	// What was there but not offered can now be reached.
	for _, e := range after {
		if slices.Contains(plan.Advertises, e.Service) && !slices.Contains(opens, e) {
			opens = append(opens, e)
			risks[protocol.ServeRiskTailnet] = true
		}
	}
	secure := func(e protocol.ServeEntry) bool {
		return e.Listen == protocol.ServeHTTPS || e.Listen == protocol.ServeTLS
	}
	for _, e := range opens {
		risks[protocol.ServeRiskInternet] = risks[protocol.ServeRiskInternet] || e.Internet
		risks[protocol.ServeRiskService] = risks[protocol.ServeRiskService] || e.Service != ""
		known := func(o protocol.ServeEntry) bool {
			return secure(o) && o.Service == e.Service && o.OtherName == e.OtherName && !slices.Contains(plan.Advertises, o.Service)
		}
		if secure(e) && !slices.ContainsFunc(before, known) {
			if e.Service == "" {
				risks[protocol.ServeRiskCertificate] = true
			} else {
				risks[protocol.ServeRiskServiceCertificate] = true
			}
		}
		if e.Kind != protocol.ServeProxy && e.Kind != protocol.ServeForward || strings.HasPrefix(e.Target, "unix:") {
			continue
		}
		host := "" // what cannot be read is not known to be here
		if u := targetURL(e.Target); u != nil {
			host = u.Hostname()
		}
		if !isHere(host) {
			risks[protocol.ServeRiskElsewhere] = true
		}
		if proxy := s.proxy(host); proxy != "" {
			risks[protocol.ServeRiskProxy], plan.Proxy = true, webText(proxy)
		}
	}
	for _, risk := range []string{ // the worst first
		protocol.ServeRiskInternet, protocol.ServeRiskTailnet, protocol.ServeRiskService, protocol.ServeRiskProxy,
		protocol.ServeRiskElsewhere, protocol.ServeRiskReplaces, protocol.ServeRiskCertificate, protocol.ServeRiskServiceCertificate,
	} {
		if risks[risk] {
			plan.Risks = append(plan.Risks, risk)
		}
	}
	if len(opens) > 0 {
		plan.Opens = shownEntries(opens)
	}
	if len(closes) > 0 {
		plan.Closes = shownEntries(closes)
	}
	return plan, next, nil
}

package supervisor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg/nodecap"
)

// Serve and Funnel. With userspace networking netstack takes the connections
// to a served port, before the policy of reach.go is asked. tailscaled then
// connects to the target itself, from 127.0.0.1. So Serve works here, but a
// target that is one of our proxies would be open to the tailnet, or with
// Funnel to the internet, whatever the settings say. It would also be used as
// if by a program on this computer, so it would lead to this computer and to
// the tailnets of all accounts. That is why such a target is always refused:
// the settings can open a proxy without that. Another program can still write
// one, and a proxy can get the port of a target later, so each entry says
// whether it leads to one (ServeEntry.OwnProxy).
//
// tailscaled connects to a target with its SystemDial. The kill switch is not
// for that, and a SOCKS5 proxy for the control server is, see serveProxy.

func serveError(code, format string, args ...any) error {
	return &protocol.Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// serveNode is what tailscaled says about the device.
type serveNode struct {
	status *ipnstate.Status // with Self
	prefs  *ipn.Prefs
}

func (i *Instance) readServeNode(ctx context.Context) (n serveNode, err error) {
	if err := i.needRunning(); err != nil {
		return n, err
	}
	// While it is not connected, tailscaled may have no config although there
	// is one.
	if n.status, err = i.lc.StatusWithoutPeers(ctx); err == nil {
		err = connected(n.status)
	}
	if err != nil {
		return n, err
	}
	if n.status.Self == nil {
		return n, errors.New("tailscaled says nothing about this device")
	}
	n.prefs, err = i.lc.GetPrefs(ctx)
	return n, err
}

func (n serveNode) host() string { return strings.TrimSuffix(n.status.Self.DNSName, ".") }

func (n serveNode) exposed() *protocol.ExposedNode {
	self, p := n.status.Self, n.prefs
	out := &protocol.ExposedNode{
		ShieldsUp: p.ShieldsUp,
		ExitNode:  readRoutes(p).exit,
		SSH:       p.RunSSH,
		Taildrop:  self.HasCap(nodecap.FileSharing),
	}
	for _, r := range p.AdvertiseRoutes {
		waits := self.AllowedIPs == nil || !slices.Contains(self.AllowedIPs.AsSlice(), r)
		if tsaddr.IsExitRoute(r) {
			// Not ExitNodeOption: it needs both, and there may be only one.
			out.ExitNodeWaiting = out.ExitNodeWaiting || waits
			continue
		}
		out.Routes = append(out.Routes, r.String())
		if waits {
			out.RoutesWaiting = append(out.RoutesWaiting, r.String())
		}
	}
	for _, more := range []struct {
		on   bool
		what string
	}{
		{p.RunWebClient, protocol.ExposedWebClient},
		{p.AppConnector.Advertise, protocol.ExposedAppConnector},
		{p.RelayServerPort != nil, protocol.ExposedPeerRelay},
		{len(p.AdvertiseServices) > 0, protocol.ExposedServices},
	} {
		if more.on {
			out.More = append(out.More, more.what)
		}
	}
	return out
}

// serveState is the config, and what decides how it may be changed.
type serveState struct {
	serveNode
	config *ipn.ServeConfig // never nil
	etag   string
	fixed  string // see protocol.Serve

	custom bool                // not Tailscale's control server
	own    []int               // the ports that must stay closed
	proxy  func(string) string // serveProxy

	paused    []pausedServe
	pausedErr error // then paused is not known
}

// version is of all that a plan is about. Other programs can change the
// config and the Services that are offered, and another client of the layer
// what is paused.
func (s *serveState) version() string {
	b, err := json.Marshal([]any{s.paused, s.prefs.AdvertiseServices})
	if err != nil {
		return "" // which no plan has
	}
	return fmt.Sprintf("%s-%x", s.etag, sha256.Sum256(b))
}

func (i *Instance) readServe(ctx context.Context, n serveNode) (s serveState, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+apitype.LocalAPIHost+"/localapi/v0/serve-config", nil)
	if err != nil {
		return s, err
	}
	res, err := i.lc.DoLocalRequest(req)
	if err != nil {
		return s, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("tailscaled answered %s: %s", res.Status, webText(string(body)))
	}
	if err != nil {
		return s, err
	}
	// Also those of closedports.go: a proxy of ours may still be there.
	own := append(slices.Clone(i.cfg.proxyPorts()), i.cfg.closedPorts()...)
	if i.cfg.AlsoClosed != nil { // Serve connects from here, so no policy stops it
		own = append(own, i.cfg.AlsoClosed()...)
	}
	s = serveState{
		serveNode: n, etag: res.Header.Get("Etag"),
		custom: i.acc.ControlURL != "" && !ipn.IsLoginServerSynonym(i.acc.ControlURL),
		own:    own,
		proxy:  i.serveProxy,
	}
	if s.etag == "" {
		// Writing without it would overwrite what another program wrote.
		return s, errors.New("tailscaled sent no version of the config")
	}
	if s.config, s.fixed, err = parseServe(body); err != nil {
		return s, fmt.Errorf("the config is not readable: %w", err)
	}
	s.paused, s.pausedErr = i.readPaused()
	if v := i.View(); v.Process != protocol.ProcessRunning || v.State != ipn.Running.String() {
		return s, fmt.Errorf("%w: the account was stopped or disconnected meanwhile", ErrState)
	}
	return s, nil
}

// parseServe is not local.Client.GetServeConfig, which would drop what it
// does not know. Without a config tailscaled sends null.
func parseServe(body []byte) (config *ipn.ServeConfig, fixed string, err error) {
	config = new(ipn.ServeConfig)
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if strict.Decode(config) == nil {
		return config, "", nil
	}
	config = new(ipn.ServeConfig)
	return config, protocol.ServeFixedUnknown, json.Unmarshal(body, config)
}

// Exposure does not wait for other operations.
func (i *Instance) Exposure(ctx context.Context) (e protocol.Exposure) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	n, err := i.readServeNode(ctx)
	if err != nil {
		e.NodeProblem, e.ServeProblem = err.Error(), err.Error()
		return e
	}
	e.Node = n.exposed()
	s, err := i.readServe(ctx, n)
	if err != nil {
		e.ServeProblem = err.Error()
		return e
	}
	entries := serveEntries(s.config, s.host(), s.own)
	for n := range entries {
		entries[n].Cert = s.certName(entries[n])
	}
	s.group(entries)
	e.Serve = &protocol.Serve{
		Host:    webText(s.host()),
		HTTPS:   s.https(),
		Entries: shownEntries(entries),
		Funnel:  s.funnel(),
		Fixed:   s.fixed,
		Paused:  s.shownPaused(),

		Services:     s.services(),
		SeveralPorts: true,
	}
	if s.pausedErr != nil {
		e.Serve.PausedProblem = s.pausedErr.Error()
	}
	return e
}

func (s *serveState) https() bool { return slices.Contains(s.status.CertDomains, s.host()) }

// usualFunnelPorts are the only ones that Tailscale has for Funnel now.
var usualFunnelPorts = []uint16{443, 8443, 10000}

func (s *serveState) funnel() (f protocol.ServeFunnel) {
	self := s.status.Self
	switch {
	case s.prefs.ShieldsUp: // tailscaled refuses both together
		f.Blocked = protocol.FunnelShieldsUp
	case s.custom && ipn.NodeCanFunnel(self) != nil:
		f.Blocked = protocol.FunnelServer
	case !self.HasCap(nodecap.HTTPS) || !s.https():
		f.Blocked = protocol.FunnelNoHTTPS
	case !self.HasCap(nodecap.Funnel):
		f.Blocked = protocol.FunnelNoAccess
	default:
		for _, port := range usualFunnelPorts {
			if ipn.CheckFunnelPort(port, self) == nil {
				f.Ports = append(f.Ports, port)
			}
		}
		if len(f.Ports) == 0 {
			f.Blocked = protocol.FunnelNoPorts
		}
	}
	return f
}

// mayFunnel says why Funnel cannot be turned on for a port.
func (s *serveState) mayFunnel(port uint16) error {
	// The tailnet may have other ports than the usual ones.
	if f := s.funnel(); f.Blocked != "" && f.Blocked != protocol.FunnelNoPorts {
		return serveError(protocol.CodeServeFunnel, "Funnel is not possible: %s", map[string]string{
			protocol.FunnelShieldsUp: "this account blocks incoming connections",
			protocol.FunnelServer:    "the control server does not offer it, which is usual for Headscale",
			protocol.FunnelNoHTTPS:   "HTTPS certificates are off in the network",
			protocol.FunnelNoAccess:  `the network's rules do not give this device the attribute "funnel"`,
		}[f.Blocked])
	}
	if err := ipn.CheckFunnelPort(port, s.status.Self); err != nil {
		return serveError(protocol.CodeServeFunnel, "%s", webText(err.Error()))
	}
	return nil
}

// serveProxy is the SOCKS5 proxy through which tailscaled connects to a
// target's host, or "". With ALL_PROXY it uses one for all that it dials by
// itself, see controlproxy.go. For a proxy that the user has set, that is also
// this computer. For one of the environment, private addresses are excepted,
// but a name such as localhost is not. ByeDPI comes before both, as in
// controlEnv, and has its own exceptions (byeDPIPath).
func (i *Instance) serveProxy(host string) string {
	o := i.options()
	byeDPI := o.ByeDPIPort != 0
	if !byeDPI && o.ControlProxy != "" {
		if o.ControlProxy == account.NoControlProxy {
			return ""
		}
		return socksProxy(o.ControlProxy)
	}
	// The daemon may be from a layer with another environment.
	i.mu.Lock()
	inUse := i.proxy
	i.mu.Unlock()
	if !byeDPI && inUse != nil {
		ip, err := netip.ParseAddr(host)
		private := err == nil && privateHost(ip.String())
		if p := socksProxy(*inUse); p != "" && !private {
			return p
		}
	}
	c, err := i.cfg.controlPath(i.cfg.environ(), i.acc.ControlURL, o, "")
	if err != nil || !c.socks || bypassed(envValue(c.env, "NO_PROXY"), host) {
		return ""
	}
	return socksProxy(envValue(c.env, "ALL_PROXY", "all_proxy"))
}

// socksProxy is a SOCKS5 proxy without its name and password, or "".
func socksProxy(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "socks5" && u.Scheme != "socks5h" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// envValue is the last value of the first of the names that has one.
func envValue(env []string, names ...string) string {
	for _, name := range names {
		for _, s := range slices.Backward(env) {
			k, v, _ := strings.Cut(s, "=")
			if v != "" && (k == name || windows && strings.EqualFold(k, name)) {
				return v
			}
		}
	}
	return ""
}

// ServePlan does not wait for other operations.
func (i *Instance) ServePlan(ctx context.Context, c protocol.ServeChange) (protocol.ServePlan, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := i.serveNow(ctx)
	if err != nil {
		return protocol.ServePlan{}, err
	}
	plan, _, err := s.plan(c)
	return plan, err
}

func (i *Instance) serveNow(ctx context.Context) (s serveState, err error) {
	n, err := i.readServeNode(ctx)
	if err != nil {
		return s, err
	}
	return i.readServe(ctx, n)
}

// ServeApply writes the config only over the one that the plan was about, and
// in one step. Android empties it first, which would end the sessions of
// other programs.
func (i *Instance) ServeApply(ctx context.Context, p protocol.ServeApplyParams) error {
	i.op.Lock()
	defer i.op.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := i.serveNow(ctx)
	if err != nil {
		return err
	}
	if v := s.version(); v == "" || p.ETag != v {
		return serveChanged()
	}
	plan, next, err := s.plan(p.Change)
	if err != nil {
		return err
	}
	for _, risk := range plan.Risks { // they also depend on more than the config
		if !slices.Contains(p.Accept, risk) {
			return serveChanged()
		}
	}
	return i.applyServe(ctx, s, next)
}

func serveChanged() error {
	return serveError(protocol.CodeServeChanged, "something has changed since you were asked, so nothing was done; look at it again")
}

// applyServe needs op.
func (i *Instance) applyServe(ctx context.Context, s serveState, next serveNext) error {
	if err := i.keepsManaged(next.config); err != nil {
		return err
	}
	if next.pausedFirst {
		if err := i.writePaused(next.paused); err != nil {
			return err
		}
	}
	if next.config != nil {
		next.config.ETag = s.etag
		if err := i.lc.SetServeConfig(ctx, next.config); err != nil {
			conflict := local.IsPreconditionsFailedError(err)
			if conflict {
				err = serveChanged()
			}
			if next.pausedFirst && (conflict || i.sameServe(ctx, s)) {
				if failed := i.writePaused(s.paused); failed != nil {
					return fmt.Errorf("nothing was changed (%v), but a copy stays with what is paused: %w", err, failed)
				}
			}
			return err
		}
	}
	err := advertiseError(i.advertise(ctx, next.servicesBefore, next.servicesAfter), next.config != nil)
	if next.savePaused && !next.pausedFirst {
		return errors.Join(err, i.writePaused(next.paused))
	}
	return err
}

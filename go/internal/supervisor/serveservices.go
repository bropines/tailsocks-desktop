package supervisor

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// Tailscale Services. They have their own part of the serve config, and their
// own addresses and names. netstack takes only the connections to the ports
// that have an entry: on all others, the address of a Service leads to
// nothing, and never to this computer.
//
// tailscaled also says in AdvertiseServices which ones the device offers to
// host. advertiseAfter keeps that in step with the config. It is from the
// Android app (appctr/serve_services.go, c2224f4), as are its tests. Android
// also turned on once what its older versions had set up, because their
// tailscaled was patched. Ours never was, so this is not needed.

func serviceError(format string, args ...any) error {
	return serveError(protocol.CodeServeService, format, args...)
}

// servePart is all for one name: the device's own one, or a Service's. The
// maps are those of the config, and may be nil.
type servePart struct {
	tcp map[uint16]*ipn.TCPPortHandler
	web map[ipn.HostPort]*ipn.WebServerConfig
}

func partOf(sc *ipn.ServeConfig, service string) servePart {
	if service == "" {
		return servePart{sc.TCP, sc.Web}
	}
	if svc := sc.Services[tailcfg.ServiceName(service)]; svc != nil {
		return servePart{svc.TCP, svc.Web}
	}
	return servePart{}
}

// hostOf is the full name of the device called device, or of its Service.
func hostOf(service, device string) string {
	if service == "" {
		return device
	}
	_, network, _ := strings.Cut(device, ".")
	return tailcfg.ServiceName(service).WithoutPrefix() + "." + network
}

// serviceNames are those that have something in the config.
func serviceNames(sc *ipn.ServeConfig) (names []string) {
	for name, svc := range sc.Services {
		if svc != nil && strings.HasPrefix(string(name), "svc:") {
			names = append(names, string(name))
		}
	}
	slices.Sort(names)
	return names
}

// advertiseAfter returns what AdvertiseServices should be after the config's
// Services went from before to after. New ones join, removed ones leave, and
// all others stay: one that was turned off stays off, and one without entries
// stays on.
func advertiseAfter(advertised, before, after []string) (list []string, changed bool) {
	for _, name := range advertised {
		if slices.Contains(before, name) && !slices.Contains(after, name) {
			changed = true
			continue
		}
		list = append(list, name)
	}
	for _, name := range after {
		if !slices.Contains(before, name) && !slices.Contains(list, name) {
			list = append(list, name)
			changed = true
		}
	}
	return list, changed
}

// onlyIn are the names that others does not have.
func onlyIn(all, others []string) (out []string) {
	for _, name := range all {
		if !slices.Contains(others, name) {
			out = append(out, name)
		}
	}
	return out
}

// advertise changes only what is between before and after, also if the list
// is another one than in the plan.
func (i *Instance) advertise(ctx context.Context, before, after []string) error {
	if slices.Equal(before, after) {
		return nil
	}
	p, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	var mp ipn.MaskedPrefs
	if mp.AdvertiseServices, mp.AdvertiseServicesSet = advertiseAfter(p.AdvertiseServices, before, after); !mp.AdvertiseServicesSet {
		return nil
	}
	_, err = i.lc.EditPrefs(ctx, &mp)
	return becauseOfSSH(&mp, err)
}

// servicesBlocked says why this device cannot host more. Its network may
// still have no Services, which the device does not know.
func (s *serveState) servicesBlocked() string {
	self := s.status.Self
	switch {
	case s.custom && !self.HasCap(nodecap.ServiceHost):
		return protocol.ServicesServer
	case !self.IsTagged():
		return protocol.ServicesUntagged
	}
	return ""
}

func (s *serveState) mayHost() error {
	why := map[string]string{
		"":                      "",
		protocol.ServicesServer: "the control server does not offer them, which is usual for Headscale",
		protocol.ServicesUntagged: "only a device with a tag can host them. An admin can give it one, " +
			`or set it in the settings under "For other devices"`,
	}[s.servicesBlocked()]
	if why == "" {
		return nil
	}
	return serviceError("Tailscale Services are not possible: %s", why)
}

// serviceName reads what the user typed. One that is there is taken exactly.
func (s *serveState) serviceName(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	if slices.Contains(serviceNames(s.config), text) {
		return text, nil
	}
	name := "svc:" + strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), "svc:")
	if tailcfg.AsServiceName(name) == "" {
		return "", serviceError("a Service cannot be called %q. A name can have letters, digits and hyphens, and no dots", webText(text))
	}
	return name, nil
}

func (s *serveState) services() *protocol.HostedServices {
	out := &protocol.HostedServices{Blocked: s.servicesBlocked(), List: []protocol.HostedService{}}
	configured := serviceNames(s.config)
	names := append(slices.Clone(configured), s.prefs.AdvertiseServices...)
	slices.Sort(names)
	hosts, err := tailcfg.UnmarshalNodeCapJSON[tailcfg.ServiceIPMappings](s.status.Self.CapMap, nodecap.ServiceHost)
	for _, name := range slices.Compact(names) {
		svc := protocol.HostedService{
			Name: name, Host: webText(hostOf(name, s.host())),
			Configured: slices.Contains(configured, name), Advertised: slices.Contains(s.prefs.AdvertiseServices, name),
		}
		if err == nil {
			var ips []netip.Addr
			approved := false
			for _, host := range hosts { // the last one counts
				if found, there := host[tailcfg.ServiceName(name)]; there {
					ips, approved = slices.Clone(found), true
				}
			}
			slices.SortFunc(ips, netip.Addr.Compare) // IPv4, which is easier to type, comes first
			for _, ip := range ips {
				svc.IPs = append(svc.IPs, ip.String())
			}
			svc.Approved = &approved
		}
		out.List = append(out.List, svc)
	}
	return out
}

// changeService is for the actions about all of a Service. Only next.config
// may be changed.
func (s *serveState) changeService(c protocol.ServeChange) (n serveNext, err error) {
	name := c.Service
	configured := slices.Contains(serviceNames(s.config), name)
	advertised := slices.Contains(s.prefs.AdvertiseServices, name)
	switch {
	case !configured && !advertised, c.Action == protocol.ServeServiceOff && !advertised, c.Action == protocol.ServeServiceOn && !configured:
		return n, notThere()
	case c.Action == protocol.ServeServiceOff:
		n.servicesBefore = []string{name}
		return n, nil
	case c.Action == protocol.ServeServiceOn:
		if err := s.mayHost(); err != nil {
			return n, err
		}
		for _, e := range serveEntries(s.config, s.host(), s.own) {
			if e.Service == name && e.OwnProxy {
				return n, ownProxyError()
			}
		}
		n.servicesAfter = []string{name}
		return n, nil
	}
	n.servicesBefore = []string{name}
	if configured {
		n.config = s.config.Clone()
		delete(n.config.Services, tailcfg.ServiceName(name))
	}
	return n, nil
}

// dropEmpty removes a Service that has nothing any more.
func dropEmpty(next *ipn.ServeConfig, service string) {
	name := tailcfg.ServiceName(service)
	if svc := next.Services[name]; svc != nil && len(svc.TCP) == 0 && len(svc.Web) == 0 && !svc.Tun {
		delete(next.Services, name)
	}
}

func advertiseError(err error, config bool) error {
	if err == nil || !config {
		return err
	}
	return fmt.Errorf("the entries were changed, but tailscaled did not change whether this device offers to host the Service: %w", err)
}

package main

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// serviceArg also takes the name of a Tailscale Service without "svc:".
func serviceArg(name string) string {
	if name == "" || strings.HasPrefix(name, "svc:") {
		return name
	}
	return "svc:" + name
}

// needNewer is for changes that name a Service or several ports. An older layer
// would change what is shared under the name of the device instead, or do only
// a part.
func (a *app) needNewer(c *client.Client, change protocol.ServeChange) error {
	service := change.Service != "" || change.From != nil && change.From.Service != ""
	several := len(change.Ports) > 0 || len(change.Also) > 0
	if !service && !several {
		return nil
	}
	s, err := a.exposed(c, change.ID)
	if err != nil {
		return err
	}
	return tooOld(s, service, several)
}

func tooOld(s protocol.Serve, service, several bool) error {
	what := ""
	switch {
	case service && s.Services == nil:
		what = "change Services"
	case several && !s.SeveralPorts:
		what = "change several ports together"
	default:
		return nil
	}
	return fmt.Errorf("the TailSocks that runs now is of an older version, which cannot %s, so nothing was changed", what)
}

func (a *app) serveService(args []string) error {
	fs := a.flags()
	var yes yesFlag
	fs.Var(&yes, "yes", "")
	names, err := parse(fs, args, 3, 3)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{Service: serviceArg(names[1])}
	switch names[2] {
	case "on":
		change.Action = protocol.ServeServiceOn
	case "off":
		change.Action = protocol.ServeServiceOff
	case "remove":
		if yes == "" {
			return usageError("this removes everything that this device shares in the Service. If you want that, add --yes")
		}
		change.Action = protocol.ServeServiceRemove
	default:
		return usageError(`a Service can only be turned "on" or "off", or "remove" removes it from this device`)
	}
	return a.changeServe(names[0], change, yes)
}

func servicesBlocked(why string) string {
	return cmp.Or(map[string]string{
		protocol.ServicesServer:   "the control server does not offer them, which is usual for Headscale",
		protocol.ServicesUntagged: "this device needs a tag for that",
	}[why], why)
}

func serviceState(s protocol.HostedServices, service protocol.HostedService) string {
	switch {
	case !service.Advertised:
		return "this device does not offer to host it"
	case !service.Configured:
		return "this device offers to host it, but shares nothing in it"
	case service.Approved == nil:
		return "it is not known whether this device is approved as a host"
	case *service.Approved:
		return "this device is approved as a host, " + cmp.Or(strings.Join(service.IPs, ", "), "without an address")
	case s.Blocked != "":
		return "not possible: " + servicesBlocked(s.Blocked)
	}
	return "an admin must approve this device as a host, or first create the Service"
}

func servicesText(s *protocol.HostedServices) string {
	if s == nil {
		return "" // from an older layer
	}
	var out strings.Builder
	if len(s.List) > 0 {
		rows := [][]string{{"SERVICE", "NAME", "STATE"}}
		for _, service := range s.List {
			rows = append(rows, []string{service.Name, service.Host, serviceState(*s, service)})
		}
		out.WriteString(table(rows))
	}
	if s.Blocked != "" {
		fmt.Fprintf(&out, "Services: not possible, %s\n", clean(servicesBlocked(s.Blocked)))
	}
	return out.String()
}

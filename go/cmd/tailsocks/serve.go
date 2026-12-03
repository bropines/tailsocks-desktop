package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const serveUsage = `"serve" is one of:
tailsocks serve list [ACCOUNT] [--json]
tailsocks serve add ACCOUNT TARGET|--text-file FILE|--redirect URL
  [--http PORT|--https PORT|--tcp PORT|--tls PORT] [--path PATH] [--proxy-protocol 1|2] [--service NAME] [--funnel] --yes
tailsocks serve change ACCOUNT PORT [PATH] [--host NAME] [--from-service NAME] [--target TARGET]
  [the options of add, without --funnel] --yes
tailsocks serve remove ACCOUNT PORT [PATH] [--host NAME] [--service NAME]
tailsocks serve remove ACCOUNT all --yes
tailsocks serve service ACCOUNT NAME on|off|remove --yes
tailsocks serve pause ACCOUNT PORT [PATH] [--host NAME] [--service NAME]
tailsocks serve resume ACCOUNT ID --yes
tailsocks serve forget ACCOUNT ID --yes
tailsocks serve cert ACCOUNT FILE [--name NAME] --yes
tailsocks serve funnel ACCOUNT PORT on --yes=funnel
tailsocks serve funnel ACCOUNT PORT off
Each PORT can also be several, such as 443,8443. Either all of them are changed or none.
If anything opens to the internet, only --yes=funnel confirms it.`

// The answers of --yes. The first one is not enough for the internet.
const (
	yesNormal = "yes"
	yesFunnel = "funnel"
)

// yesFlag is --yes, or --yes=funnel.
type yesFlag string

func (y *yesFlag) String() string   { return string(*y) }
func (y *yesFlag) IsBoolFlag() bool { return true }
func (y *yesFlag) Set(s string) error {
	switch s {
	case "true", yesNormal:
		*y = yesNormal
	case "false":
		*y = ""
	case yesFunnel:
		*y = yesFunnel
	default:
		return errors.New(`it can only be --yes or --yes=funnel`)
	}
	return nil
}

func (a *app) serve(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return a.serveList(args[1:])
		case "add":
			return a.serveAdd(args[1:])
		case "remove":
			return a.serveRemove(args[1:])
		case "funnel":
			return a.serveFunnel(args[1:])
		case "change":
			return a.serveChange(args[1:])
		case "pause":
			return a.servePause(args[1:])
		case protocol.ServeResume, protocol.ServeForget:
			return a.servePaused(args[0], args[1:])
		case "service":
			return a.serveService(args[1:])
		case "cert":
			return a.serveCert(args[1:])
		}
	}
	return usageError(serveUsage)
}

func servePort(text string) (uint16, error) {
	n, err := strconv.ParseUint(text, 10, 16)
	if err != nil || n == 0 {
		return 0, usageError("a port must be a number from 1 to 65535")
	}
	return uint16(n), nil
}

// servePorts reads one port, or several such as 443,8443.
func servePorts(text string) (first uint16, more []uint16, err error) {
	for n, part := range strings.Split(text, ",") {
		port, err := servePort(strings.TrimSpace(part))
		if err != nil {
			return 0, nil, err
		}
		if n == 0 {
			first = port
		} else if port != first && !slices.Contains(more, port) {
			more = append(more, port)
		}
	}
	return first, more, nil
}

// onPorts are the same entry on other ports. changeServeWith fills in its host.
func onPorts(ports []uint16, at protocol.ServeRef) (out []protocol.ServeRef) {
	for _, port := range ports {
		at.Port = port
		out = append(out, at)
	}
	return out
}

// readPorts is for a change of what is there on these ports.
func readPorts(change *protocol.ServeChange, text string) error {
	port, more, err := servePorts(text)
	change.Port = port
	change.Also = onPorts(more, protocol.ServeRef{Path: change.Path, Service: change.Service})
	return err
}

func (a *app) serveList(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	var e protocol.Exposure
	if err := a.call(c, protocol.MethodAccountExposure, protocol.AccountParams{ID: acc.ID}, &e); err != nil {
		return err
	}
	if *asJSON {
		text, err := jsonText(e, true)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(a.out, text)
		return err
	}
	if e.Serve == nil {
		return fmt.Errorf("what %s shares is not known: %s", acc.Name, e.ServeProblem)
	}
	_, err = fmt.Fprint(a.out, serveText(*e.Serve))
	return err
}

func serveText(s protocol.Serve) string {
	var out strings.Builder
	if s.Fixed != "" {
		out.WriteString("The config has parts that this version of TailSocks does not know and does not show. So it changes nothing.\n")
	}
	if len(s.Entries) == 0 {
		out.WriteString("Nothing is shared.\n")
	} else {
		rows := [][]string{{"ADDRESS", "TARGET", "WHO", "NOTES"}}
		for _, e := range s.Entries {
			rows = append(rows, []string{e.Address, serveTarget(e), serveWho(e), strings.Join(serveNotes(e), "; ")})
		}
		out.WriteString(table(rows))
	}
	out.WriteString(pausedText(s))
	out.WriteString(servicesText(s.Services))
	if s.Funnel.Blocked != "" {
		fmt.Fprintf(&out, "Funnel: not possible, %s\n", clean(funnelBlocked(s.Funnel.Blocked)))
	} else {
		var ports []string
		for _, p := range s.Funnel.Ports {
			ports = append(ports, strconv.Itoa(int(p)))
		}
		fmt.Fprintf(&out, "Funnel: possible on port %s\n", strings.Join(ports, ", "))
	}
	if !s.HTTPS {
		out.WriteString("HTTPS: the network gives this device no certificate\n")
	}
	return out.String()
}

func funnelBlocked(why string) string {
	texts := map[string]string{
		protocol.FunnelShieldsUp: "incoming connections are blocked",
		protocol.FunnelServer:    "the control server does not offer it, which is usual for Headscale",
		protocol.FunnelNoHTTPS:   "HTTPS is off in the network",
		protocol.FunnelNoAccess:  `the network's rules do not give this device the attribute "funnel"`,
		protocol.FunnelNoPorts:   "the network's rules allow none of the usual ports",
	}
	return cmp.Or(texts[why], why)
}

func serveTarget(e protocol.ServeEntry) string {
	switch e.Kind {
	case protocol.ServeProxy, protocol.ServeForward:
		if e.ProxyProtocol > 0 {
			return fmt.Sprintf("%s (PROXY protocol %d)", e.Target, e.ProxyProtocol)
		}
		return e.Target
	case protocol.ServeNothing:
		return "nothing"
	case protocol.ServeTun:
		return "all traffic of the service"
	}
	return strings.TrimSpace(cmp.Or(e.Kind, "not known") + ": " + e.Target)
}

func serveWho(e protocol.ServeEntry) string {
	switch {
	case e.Internet:
		return "THE WHOLE INTERNET"
	case e.Unused:
		return "nobody"
	}
	return "the network"
}

func serveNotes(e protocol.ServeEntry) (notes []string) {
	for _, n := range []struct {
		on   bool
		text string
	}{
		{e.OwnProxy, "IT OPENS A PROXY OF TAILSOCKS"},
		{e.Unused && e.Internet, "nothing answers there, but what is shared there next is on the internet at once"},
		{e.Unused && !e.Internet, "nothing answers there now"},
		{e.OtherName, "for another name of this device"},
		{e.Fixed == protocol.ServeForeground, "of a program that still runs, such as tailscale serve"},
		{e.Fixed == protocol.ServeService, "of a Tailscale Service"},
		{e.Fixed != "" && e.Fixed != protocol.ServeForeground && e.Fixed != protocol.ServeService, "cannot be changed here"},
	} {
		if n.on {
			notes = append(notes, n.text)
		}
	}
	return notes
}

func (a *app) serveAdd(args []string) error {
	fs := a.flags()
	f := newServeFlags(fs)
	funnel := fs.Bool("funnel", false, "")
	names, err := parse(fs, args, 1, 2)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{
		Action: protocol.ServeAdd, Listen: protocol.ServeHTTPS, Port: 443, Target: names[1],
		Path: *f.path, ProxyProtocol: *f.proxy, Funnel: *funnel,
	}
	if err := f.read(&change); err != nil {
		return err
	}
	return a.changeServe(names[0], change, f.yes)
}

func (a *app) serveRemove(args []string) error {
	fs := a.flags()
	host, service := fs.String("host", "", ""), fs.String("service", "", "")
	var yes yesFlag
	fs.Var(&yes, "yes", "")
	names, err := parse(fs, args, 2, 3)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{Action: protocol.ServeRemove, Path: names[2], Host: *host, Service: serviceArg(*service)}
	if names[1] == "all" {
		if names[2] != "" || *host != "" || *service != "" {
			return usageError(`"all" has no path, no host and no Service. "serve service" can remove one`)
		}
		if yes == "" {
			return usageError("this stops sharing everything that can be changed here. If you want that, add --yes")
		}
		change = protocol.ServeChange{Action: protocol.ServeRemoveAll}
	} else if err := readPorts(&change, names[1]); err != nil {
		return err
	}
	return a.changeServe(names[0], change, yes)
}

func (a *app) serveFunnel(args []string) error {
	fs := a.flags()
	var yes yesFlag
	fs.Var(&yes, "yes", "")
	names, err := parse(fs, args, 3, 3)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{Action: protocol.ServeFunnelOff}
	switch names[2] {
	case "on":
		change.Action = protocol.ServeFunnelOn
	case "off":
	default:
		return usageError(`Funnel can only be turned "on" or "off"`)
	}
	var more []uint16
	if change.Port, more, err = servePorts(names[1]); err != nil {
		return err
	}
	change.Also = onPorts(more, protocol.ServeRef{})
	return a.changeServe(names[0], change, yes)
}

// changeServe asks the layer what the change does, and then does it if --yes
// is enough for that.
func (a *app) changeServe(name string, change protocol.ServeChange, yes yesFlag) error {
	return a.changeServeWith(name, change, yes, func(c *client.Client, change *protocol.ServeChange) error {
		if change.Action != protocol.ServeRemove && change.Action != protocol.ServePause || change.Path == "" || change.Host != "" {
			return nil
		}
		e, err := a.serveEntry(c, change.ID, protocol.ServeRef{Port: change.Port, Path: change.Path, Service: change.Service})
		change.Host = e.Host
		return err
	})
}

// changeServeWith first completes the change with what there is now.
func (a *app) changeServeWith(
	name string, change protocol.ServeChange, yes yesFlag, complete func(*client.Client, *protocol.ServeChange) error,
) error {
	c, acc, err := a.openAccount(name, a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	change.ID = acc.ID
	if err := complete(c, &change); err != nil {
		return err
	}
	for n := range change.Also {
		change.Also[n].Host = change.Host // empty for Funnel
		if change.From != nil {
			change.Also[n].Host = change.From.Host
		}
	}
	if err := a.needNewer(c, change); err != nil {
		return err
	}
	var plan protocol.ServePlan
	if err := a.call(c, protocol.MethodAccountServePlan, change, &plan); err != nil {
		return err
	}
	text, unknown := servePlanText(plan)
	if unknown {
		return errors.New("this version of the command does not know all that the change would do, so nothing was changed. Use the tailsocks of the same version as the app")
	}
	fmt.Fprint(a.out, text)
	if err := confirmServe(plan, yes); err != nil {
		return err
	}
	apply := protocol.ServeApplyParams{Change: change, ETag: plan.ETag, Accept: plan.Risks}
	if err := a.call(c, protocol.MethodAccountServeApply, apply, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, "Done.")
	return err
}

func confirmServe(plan protocol.ServePlan, yes yesFlag) error {
	if slices.Contains(plan.Risks, protocol.ServeRiskInternet) && yes != yesFunnel {
		return usageError("nothing was changed: Funnel opens this to the whole internet. If you want that, use --yes=funnel")
	}
	if len(plan.Risks) > 0 && yes == "" {
		return usageError("nothing was changed, because --yes is missing")
	}
	return nil
}

// servePlanText says what --yes confirms, and whether there is a risk that
// this command does not know.
func servePlanText(p protocol.ServePlan) (text string, unknown bool) {
	var out strings.Builder
	for _, e := range p.Closes {
		fmt.Fprintf(&out, "Ends: %s -> %s\n", clean(e.Address), clean(serveTarget(e)))
	}
	for _, e := range p.Opens {
		fmt.Fprintf(&out, "Opens for %s: %s -> %s\n", serveWho(e), clean(e.Address), clean(serveTarget(e)))
	}
	for _, name := range p.Advertises {
		fmt.Fprintf(&out, "Offers this device to the network as a host of %s\n", clean(name))
	}
	for _, name := range p.Withdraws {
		fmt.Fprintf(&out, "No longer offers this device as a host of %s\n", clean(name))
	}
	texts := map[string]string{
		protocol.ServeRiskService: "It can be reached as soon as this device is approved as a host of the Service. The network's rules may do that at once. " +
			"Connections to the Service that would go to its other hosts can then come here.",
		protocol.ServeRiskServiceCertificate: "The name of the Service becomes public in the list of certificates. The certificate is requested from Let's Encrypt, not through the exit node.",

		protocol.ServeRiskInternet:  "FUNNEL: anybody on the internet can reach this, without a login.",
		protocol.ServeRiskTailnet:   "Devices in the network can reach this, as far as its rules allow.",
		protocol.ServeRiskElsewhere: "The target is not on this computer. TailSocks connects to it directly, not through the exit node, and the kill switch does not stop that.",
		protocol.ServeRiskProxy: "TailSocks connects to the target through the SOCKS5 proxy " + clean(p.Proxy) +
			", which sees the traffic. For that proxy, localhost is its own computer.",
		protocol.ServeRiskCertificate: "The name of this device becomes public in the list of certificates. The certificate is requested from Let's Encrypt, not through the exit node.",
		protocol.ServeRiskReplaces:    "This replaces what is there now.",
	}
	for _, risk := range p.Risks {
		if texts[risk] == "" {
			return "", true
		}
		out.WriteString(texts[risk] + "\n")
	}
	return out.String(), false
}

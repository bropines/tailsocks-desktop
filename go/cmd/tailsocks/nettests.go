package main

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The tests of the network. None of them starts TailSocks or an account.

const (
	defaultPings = 5
	maxPings     = 1000
)

// pingPause is between two pings.
var pingPause = time.Second

// pings is the output of "ping --json".
type pings struct {
	Device string          `json:"device"`
	ID     string          `json:"id"`
	Pings  []protocol.Ping `json:"pings"`
}

func (a *app) ping(args []string) error {
	fs := a.flags()
	count := fs.Int("count", defaultPings, "")
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 2, 2)
	if err != nil {
		return err
	}
	if *count < 1 || *count > maxPings {
		return usageError(fmt.Sprintf("--count must be between 1 and %d", maxPings))
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if acc, err = a.wait(acc.ID, stateTimeout, devices); err != nil {
		return err
	}
	node, err := findDevice(acc.Peers, names[1])
	if err != nil {
		return err
	}
	all := pings{node.Name, node.ID, []protocol.Ping{}}
	answered := false
	for n := range *count {
		if n > 0 {
			select {
			case <-a.ctx.Done():
				return a.ctx.Err()
			case <-time.After(pingPause):
			}
		}
		var p protocol.Ping
		if err := a.call(c, protocol.MethodAccountPing, protocol.DeviceParams{ID: acc.ID, Node: node.ID}, &p); err != nil {
			return err
		}
		all.Pings = append(all.Pings, p)
		answered = answered || p.Status == protocol.PingAnswered
		if !*asJSON {
			fmt.Fprintf(a.out, "%s: %s\n", clean(node.Name), clean(pingText(p)))
		}
		if p.Status == protocol.PingImpossible {
			break // it stays so
		}
	}
	if *asJSON {
		if err := a.printJSON(all); err != nil {
			return err
		}
	}
	if !answered {
		return errors.New("no ping was answered")
	}
	return nil
}

func (a *app) printJSON(v any) error {
	text, err := jsonText(v, true)
	if err == nil {
		_, err = fmt.Fprint(a.out, text)
	}
	return err
}

func pingText(p protocol.Ping) string {
	switch p.Status {
	case protocol.PingAnswered:
		return msText(p.LatencyMS) + " " + wayText(p.Path, p.Addr)
	case protocol.PingNoAnswer:
		return "no answer"
	case protocol.PingImpossible:
		return "it cannot answer: it uses another WireGuard, like the exit nodes of Mullvad"
	case protocol.PingRefused:
		return "not sent: " + p.Error
	}
	return strings.TrimSpace(p.Status + " " + p.Error)
}

func wayText(path, addr string) string {
	switch path {
	case protocol.PathDirect:
		return "directly, " + addr
	case protocol.PathRelay:
		return "through the relay " + addr
	case protocol.PathPeerRelay:
		return "through a peer relay, " + addr
	}
	return "in a way that is not known"
}

func msText(ms float64) string { return strconv.FormatFloat(ms, 'f', 1, 64) + " ms" }

func (a *app) netcheck(args []string) error {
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
	var n protocol.Netcheck
	if err := a.call(c, protocol.MethodAccountNetcheck, protocol.AccountParams{ID: acc.ID}, &n); err != nil {
		return err
	}
	if *asJSON {
		if err := a.printJSON(n); err != nil {
			return err
		}
	}
	switch n.Status {
	case protocol.NetcheckDone:
	case protocol.NetcheckNoRelays:
		return errors.New("the control server gave no relays, so there is nothing to measure with")
	case protocol.NetcheckNoReport:
		return errors.New("tailscaled reported nothing in time; is there a network?")
	default:
		return fmt.Errorf("this tailsocks does not understand the result %q", n.Status)
	}
	if !*asJSON {
		_, err = fmt.Fprint(a.out, netcheckText(n))
	}
	return err
}

func boolText(b *bool) string {
	switch {
	case b == nil:
		return "not known"
	case *b:
		return "yes"
	}
	return "no"
}

func netcheckText(n protocol.Netcheck) string {
	with := func(b *bool, addr string) string {
		if addr == "" {
			return boolText(b)
		}
		return boolText(b) + ", " + addr
	}
	mtu := "not known"
	if n.MTU > 0 {
		mtu = fmt.Sprintf("%d on %s", n.MTU, n.Interface)
		if n.MTU < n.MTUNeeded {
			mtu += fmt.Sprintf(", but direct connections need %d, so they may lose large packets", n.MTUNeeded)
		}
	}
	out := table([][]string{
		{"Measured:", time.Unix(n.At, 0).Format(time.DateTime)},
		{"UDP:", boolText(n.UDP)},
		{"IPv4:", with(n.IPv4, n.PublicV4)},
		{"IPv6:", with(n.IPv6, n.PublicV6)},
		{"Hard NAT:", boolText(n.HardNAT)},
		{"Port mapping:", cmp.Or(n.PortMapping, "not known")},
		{"MTU:", mtu},
	})
	rows := [][]string{{"RELAY", "CODE", "LATENCY", ""}}
	for _, r := range n.Relays {
		latency, home := "not measured", ""
		if r.LatencyMS != nil {
			latency = msText(*r.LatencyMS)
		}
		if r.Home {
			home = "home"
		}
		rows = append(rows, []string{cmp.Or(r.Name, strconv.FormatInt(r.ID, 10)), r.Code, latency, home})
	}
	return out + "\n" + table(rows) + "\nCaptive portals are not looked for.\n"
}

// dnsLeaves says what DNSAnswer.Ask means.
var dnsLeaves = map[string]string{
	protocol.DNSLeavesNoExit:   "no exit node is selected, so the DNS servers may be asked directly",
	protocol.DNSLeavesNoSwitch: "the kill switch is off, so the name may go around the exit node",
	protocol.DNSLeavesDirect:   "the kill switch may ask for public names directly if the exit node finds none",
	protocol.DNSLeavesNetworks: "the kill switch allows some networks, and a DNS server there may be asked directly",
}

func (a *app) dns(args []string) error {
	fs := a.flags()
	typ := fs.String("type", "", "")
	yes := fs.Bool("yes", false, "")
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 0, 2)
	if err != nil {
		return err
	}
	if names[1] == "" && (*typ != "" || *yes) {
		return usageError("--type and --yes need a NAME to look up, and before it ACCOUNT")
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if names[1] == "" {
		var d protocol.DNS
		if err := a.call(c, protocol.MethodAccountDNS, protocol.AccountParams{ID: acc.ID}, &d); err != nil {
			return err
		}
		if *asJSON {
			return a.printJSON(d)
		}
		_, err := fmt.Fprint(a.out, dnsText(d))
		return err
	}

	p := protocol.DNSQueryParams{ID: acc.ID, Name: names[1], Type: *typ}
	var answer protocol.DNSAnswer
	err = a.call(c, protocol.MethodAccountDNSQuery, p, &answer)
	if err == nil && len(answer.Ask) > 0 && *yes {
		p.Accept, answer = answer.Ask, protocol.DNSAnswer{}
		err = a.call(c, protocol.MethodAccountDNSQuery, p, &answer)
	}
	if err != nil {
		return err
	}
	if *asJSON {
		if err := a.printJSON(answer); err != nil {
			return err
		}
	}
	if len(answer.Ask) > 0 {
		var why strings.Builder
		for _, w := range answer.Ask {
			fmt.Fprintf(&why, "\n- %s", cmp.Or(dnsLeaves[w], w))
		}
		return usageError("nothing was looked up. DNS servers and the networks on the way to them may see the name and " +
			"this computer's address:" + why.String() + "\nIf you want that, add --yes")
	}
	if !*asJSON {
		if _, err := fmt.Fprint(a.out, dnsAnswerText(answer)); err != nil {
			return err
		}
	}
	if answer.Code != "NOERROR" {
		return fmt.Errorf("the answer is %s", answer.Code)
	}
	return nil
}

func serversText(servers []protocol.DNSServer) string {
	all := make([]string, len(servers))
	for n, s := range servers {
		all[n] = s.Addr
		if s.WithExitNode {
			all[n] += " (also with an exit node)"
		}
	}
	return strings.Join(all, ", ")
}

func dnsText(d protocol.DNS) string {
	magic := map[bool]string{true: "on", false: "off"}[d.MagicDNS]
	if d.Suffix != "" {
		magic += ", " + d.Suffix
	}
	rows := [][]string{
		{"MagicDNS:", magic},
		{"DNS servers:", cmp.Or(serversText(d.Servers), "none")},
		{"Search domains:", cmp.Or(strings.Join(d.Search, ", "), "none")},
		{"More names:", strconv.Itoa(d.Records)},
	}
	for _, r := range d.Routes {
		rows = append(rows, []string{"For " + r.Domain + ":", cmp.Or(serversText(r.Servers), "only names that tailscaled knows")})
	}
	out := "For programs that ask 100.100.100.100:\n" + table(rows)
	if d.Cut {
		out += "There is more, which is not shown.\n"
	}
	if d.Off {
		out += "This account does not use the DNS of its network, so none of this is in force.\n"
	}
	proxies := map[string]string{
		protocol.ProxyDNSTailscaled: "tailscaled's own resolver, as above: split DNS, the exit node's DNS or the network's servers, and if there are none " +
			strings.Join(d.Backup, ", ") + "; never this computer's DNS",
		protocol.ProxyDNSDoH:          "the DNS-over-HTTPS server " + d.DoH + ", through the exit node if there is one; never this computer's DNS",
		protocol.ProxyDNSSystem:       "this computer's own DNS",
		protocol.ProxyDNSExitOrSystem: "the exit node, or this computer's own DNS if that node serves none",
		protocol.ProxyDNSExit: "the exit node, or if that node serves no DNS, through it " + strings.Join(d.Backup, ", ") +
			"; what the kill switch allows may differ",
	}[d.Proxies]
	return out + "\nThe account's proxies know the names of its network. For other names they ask:\n" +
		clean(cmp.Or(proxies, d.Proxies)) + "\n"
}

func dnsAnswerText(a protocol.DNSAnswer) string {
	rows := [][]string{{"NAME", "TYPE", "TTL", "VALUE"}}
	for _, r := range a.Records {
		rows = append(rows, []string{r.Name, r.Type, strconv.FormatUint(uint64(r.TTL), 10), r.Value})
	}
	out := "There are no records.\n"
	if len(a.Records) > 0 {
		out = table(rows)
	}
	if a.Cut {
		out += "There is more, which is not shown.\n"
	}
	return out + table([][]string{
		{"Answer:", a.Code + " in " + msText(a.LatencyMS)},
		{"Servers for this name:", cmp.Or(serversText(a.Servers), "none")},
	}) + "It is not known which one has answered. tailscaled may know the name itself, or have asked the backup.\n" +
		"The account's proxies look names up in another way: tailsocks dns\n"
}

package main

import (
	"fmt"
	"io"
	"net"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const lanUsage = "lan takes one of: no option, --open ADDRESS[,ADDRESS], --close, --close-address ADDRESS[,ADDRESS], " +
	"or --return and --this-computer with on or off"

// lanOpens says what opens, and for whom. All of it is before any yes.
const lanOpens = `Everybody in that network can connect there, but needs the password. SOCKS5 and
HTTP send the password unencrypted, so others there may be able to read it. With
it, a device can reach through the proxies, as this computer: the tailnet, also
its devices' files and services, the internet, through the exit node if one is
selected, and all other networks and VPNs that this computer can reach. The kill
switch applies to it as to the programs here. A router in that network can also
let others through.
`

// lanSwitches are the settings that make more reachable. Opening an address
// keeps them as they are.
var lanSwitches = []struct {
	name, risk string
	wanted     func(protocol.LANParams) *bool
	now        func(protocol.LAN) bool
}{
	{"--this-computer", `With the password, every device there can reach all programs of this
computer, also those that only listen on 127.0.0.1 and have no password. The
ports of TailSocks itself stay closed.
`, func(p protocol.LANParams) *bool { return p.ThisComputer }, func(l protocol.LAN) bool { return l.ThisComputer }},
	{"--return", `The addresses open by themselves: when they are back on the same
interface, after sleep, and when the account or this computer starts. Another
network, for example in a hotel, can give this computer the same address. Then
the proxies are open there.
`, func(p protocol.LANParams) *bool { return p.Return }, func(l protocol.LAN) bool { return l.Return }},
}

// lanRisks says everything that p opens for acc, or "". What is not known
// may be so.
func lanRisks(acc protocol.Account, p protocol.LANParams) string {
	var b strings.Builder
	opens := p.Addresses != nil && len(*p.Addresses) > 0
	if opens {
		fmt.Fprintf(&b, "This opens the proxies of %s to the local network, at exactly these addresses:\n", clean(acc.Name))
		for _, addr := range *p.Addresses {
			fmt.Fprintf(&b, "  %s\n", lanWhere(acc, addr))
		}
		b.WriteString(lanOpens)
	}
	for _, s := range lanSwitches {
		wanted := s.wanted(p)
		switch {
		case wanted != nil && *wanted:
			b.WriteString(s.risk)
		case wanted != nil || !opens:
		case acc.LAN != nil:
			if s.now(*acc.LAN) {
				fmt.Fprintf(&b, "%s is on and stays on. %s", s.name, s.risk)
			}
		case !acc.LANKnown: // an older layer, which may not say it
			fmt.Fprintf(&b, "It is not known whether %s is on. If it is: %s", s.name, s.risk)
		}
	}
	return b.String()
}

// lanAddresses finds what the user means among what can be opened now. An
// address that is there twice is never opened by its number alone.
func lanAddresses(text string, offers []protocol.LANOffer) ([]protocol.LANAddress, error) {
	var out []protocol.LANAddress
	for part := range strings.SplitSeq(text, ",") {
		part = strings.TrimSpace(part)
		at := slices.IndexFunc(offers, func(o protocol.LANOffer) bool { return o.Address == part })
		if at < 0 {
			return nil, fmt.Errorf("%q cannot be opened now. To see which addresses can: tailsocks lan", part)
		}
		if !slices.Contains(out, offers[at].LANAddress) {
			out = append(out, offers[at].LANAddress)
		}
	}
	return out, nil
}

func portOf(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "?"
	}
	return port
}

func lanWhere(acc protocol.Account, a protocol.LANAddress) string {
	where := fmt.Sprintf("%s on %s: SOCKS5 port %s", clean(a.Address), clean(a.Interface), portOf(acc.SocksAddr))
	if acc.HTTPAddr != "" { // the HTTP proxy that is off has no port to open
		where += ", HTTP port " + portOf(acc.HTTPAddr)
	}
	return where
}

func (a *app) lan(args []string) error {
	fs := a.flags()
	open := fs.String("open", "", "")
	off := fs.Bool("close", false, "")
	one := fs.String("close-address", "", "")
	ret := fs.String("return", "", "")
	computer := fs.String("this-computer", "", "")
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	p := protocol.LANParams{}
	if p.Return, err = wantedSwitch(*ret); err == nil {
		p.ThisComputer, err = wantedSwitch(*computer)
	}
	if err != nil {
		return err
	}
	switches := p.Return != nil || p.ThisComputer != nil
	asked := 0
	for _, is := range []bool{*off, *open != "", *one != "", switches} {
		if is {
			asked++
		}
	}
	if asked > 1 {
		return usageError(lanUsage)
	}
	if *one != "" { // it need not be known: it can have been closed meanwhile
		for part := range strings.SplitSeq(*one, ",") {
			p.Close = append(p.Close, strings.TrimSpace(part))
		}
	}
	c, acc, err := a.openAccount(names[0], a.connect) // what can be opened needs a running account
	if err != nil {
		return err
	}
	defer c.Close()
	p.ID = acc.ID
	if *off {
		p.Addresses = &[]protocol.LANAddress{}
	}
	if *open != "" || asked == 0 {
		var can protocol.LANAddresses
		if err := a.call(c, protocol.MethodLANAddresses, protocol.AccountParams{ID: acc.ID}, &can); err != nil {
			return err
		}
		if *open == "" {
			printLAN(a.out, acc, can.Offers)
			return nil
		}
		addrs, err := lanAddresses(*open, can.Offers)
		if err != nil {
			return err
		}
		p.Addresses = &addrs
	}
	risks := lanRisks(acc, p)
	fmt.Fprint(a.out, risks) // with --yes too
	if risks != "" && !*yes {
		return usageError("nothing was changed, because --yes is missing")
	}
	if err := a.call(c, protocol.MethodAccountLAN, p, nil); err != nil {
		// It may be saved although it failed.
		return fmt.Errorf("%w\nTo see what is open now: tailsocks lan %s", err, acc.ID)
	}
	acc, err = a.wait(acc.ID, stateTimeout, func(acc protocol.Account) (bool, error) {
		if *off || *one != "" && acc.LAN == nil || acc.Process == protocol.ProcessStopped {
			return true, nil
		}
		if ok, err := running(acc); !ok {
			return false, err
		}
		return acc.LAN != nil && !slices.ContainsFunc(acc.LAN.Addresses, lanUnclear), nil
	})
	if err != nil {
		return fmt.Errorf("it is saved, but what is open now is not known: %w", err)
	}
	printLAN(a.out, acc, nil)
	if p.Addresses != nil && len(*p.Addresses) > 0 && slices.ContainsFunc(acc.LAN.Addresses, func(s protocol.LANState) bool {
		return s.State != protocol.LANOpen
	}) {
		return fmt.Errorf("not all of them could be opened")
	}
	return nil
}

// lanUnclear is true until tailscaled has looked at the address.
func lanUnclear(s protocol.LANState) bool {
	return s.State != protocol.LANOpen && (s.State != protocol.LANClosed || s.Why == "starting")
}

// lanWord says what is known about one address.
func lanWord(s protocol.LANState) string {
	switch s.State {
	case protocol.LANOpen:
		return "open, with the password"
	case protocol.LANClosed:
		switch s.Why {
		case protocol.LANWhyStopped:
			return "closed: the account does not run"
		case protocol.LANWhyRestarted:
			return "closed: tailscaled was started again, and this can be another network now. Open it again if it is the right one"
		case protocol.LANWhyPassword:
			return "closed: the proxies have no password"
		}
		return "closed: " + clean(s.Reason)
	}
	return "not known"
}

func printLAN(w io.Writer, acc protocol.Account, offers []protocol.LANOffer) {
	if acc.LAN == nil && acc.LANKnown {
		fmt.Fprintf(w, "%s: the proxies are not open to the local network\n", clean(acc.Name))
	} else if acc.LAN == nil {
		fmt.Fprintf(w, "%s: it is not known whether the proxies are open to the local network, because the running TailSocks is older\n", clean(acc.Name))
	} else {
		fmt.Fprintf(w, "%s:\n", clean(acc.Name))
		for _, s := range acc.LAN.Addresses {
			fmt.Fprintf(w, "  %s\n    %s\n", lanWhere(acc, s.LANAddress), lanWord(s))
		}
		word := map[bool]string{true: "on", false: "off"}
		fmt.Fprintf(w, "  Opens again by itself (--return): %s\n", word[acc.LAN.Return])
		fmt.Fprintf(w, "  Reaches this computer's programs (--this-computer): %s\n", word[acc.LAN.ThisComputer])
		if acc.LAN.Problem != "" {
			fmt.Fprintf(w, "  Problem: %s\n", clean(acc.LAN.Problem))
		}
	}
	if offers == nil {
		return
	}
	if len(offers) == 0 {
		fmt.Fprintln(w, "No address of this computer is certainly of a local network, so none can be opened.")
		return
	}
	fmt.Fprintln(w, "These addresses can be opened:")
	for _, o := range offers {
		kind := "a virtual network" // also one that is new
		if o.Kind == protocol.LANPhysical {
			kind = "Ethernet or Wi-Fi"
		}
		fmt.Fprintf(w, "  %s (%s, %s)\n", clean(o.Address), clean(o.Interface), kind)
	}
}

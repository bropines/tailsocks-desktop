package main

import (
	"fmt"
	"io"
	"strconv"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const dnsBridgeUsage = "dns-bridge takes on, off or status, and for on or off also --account NAME and --port N"

// dnsBridgeAccount finds the account for "on": the one that is asked for, or
// the one the bridge already has, or the only one.
func dnsBridgeAccount(snap protocol.Snapshot, name string) (protocol.Account, error) {
	if name == "" && snap.DNSBridge != nil && snap.DNSBridge.Account != "" {
		for _, a := range snap.Accounts {
			if a.ID == snap.DNSBridge.Account {
				return a, nil
			}
		}
	}
	return findAccount(snap.Accounts, name)
}

func printDNSBridge(w io.Writer, snap protocol.Snapshot, v *protocol.DNSBridge) {
	if v == nil {
		fmt.Fprintln(w, "The running TailSocks is older and has no DNS bridge.")
		return
	}
	who := "-"
	for _, a := range snap.Accounts {
		if a.ID == v.Account {
			who = a.Name
		}
	}
	if v.Account != "" && who == "-" {
		who = v.Account + " (gone)"
	}
	state := v.State
	switch v.State {
	case protocol.DNSBridgeOn:
		state = "on, listening at " + v.Listen
	case protocol.DNSBridgeError:
		state = "on, but not listening"
	case protocol.DNSBridgeStarting:
		state = "starting"
	case protocol.DNSBridgeOff:
	default: // a newer layer
		state = "not known (" + v.State + ")"
	}
	rows := [][]string{
		{"state:", state},
		{"account:", who},
		{"address:", v.Address + ":" + strconv.Itoa(v.Port)},
	}
	if v.State == protocol.DNSBridgeOn {
		rows = append(rows, []string{"queries:", fmt.Sprintf("%d, %d of them failed", v.Queries, v.Failures)})
	}
	if v.Problem != "" {
		rows = append(rows, []string{"problem:", v.Problem})
	}
	fmt.Fprint(w, table(rows))
	if v.Outside {
		fmt.Fprintln(w, "Warning: this address is not on this computer alone. Devices of the network can use the bridge, and it has no password.")
	}
}

// dnsBridge shows the app's DNS bridge or changes it. It takes the DNS from one
// account's resolver and answers "SERVFAIL" if that account cannot be used.
func (a *app) dnsBridge(args []string) error {
	fs := a.flags()
	account := fs.String("account", "", "")
	port := fs.Int("port", 0, "")
	words, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	flagged := *account != "" || *port != 0
	switch words[0] {
	case "", "status":
		if flagged {
			return usageError(dnsBridgeUsage)
		}
		c, err := a.connect()
		if err != nil {
			return err
		}
		defer c.Close()
		snap := c.Snapshot()
		printDNSBridge(a.out, snap, snap.DNSBridge)
		return nil
	case "on", "off":
	default:
		return usageError(dnsBridgeUsage)
	}
	on := words[0] == "on"
	c, err := a.connectOrStart()
	if err != nil {
		return err
	}
	defer c.Close()
	snap := c.Snapshot()
	p := protocol.DNSBridgeParams{On: &on}
	if *port != 0 {
		p.Port = port
	}
	if on || *account != "" {
		acc, err := dnsBridgeAccount(snap, *account)
		if err != nil {
			return err
		}
		p.Account = &acc.ID
	}
	var view protocol.DNSBridge
	if err := a.call(c, protocol.MethodDNSBridgeSet, p, &view); err != nil {
		// It may be saved although it does not listen.
		return fmt.Errorf("%w\nTo see what is saved: tailsocks dns-bridge status", err)
	}
	printDNSBridge(a.out, snap, &view)
	return nil
}

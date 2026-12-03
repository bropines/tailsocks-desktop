package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Managing this computer from paired devices, see docs/REMOTE.md. These
// commands only show it or allow less. It is turned on, paired and allowed
// more in the app, where a code is only on the screen.

const managedUsage = `"managed" is one of:
tailsocks managed show [ACCOUNT] [--json]
tailsocks managed remove ACCOUNT DEVICE
tailsocks managed end --yes`

func (a *app) managed(args []string) error {
	if len(args) == 0 {
		return usageError(managedUsage)
	}
	switch command, args := args[0], args[1:]; command {
	case "show":
		return a.managedShow(args)
	case "remove":
		return a.managedRemove(args)
	case "end":
		return a.managedEnd(args)
	}
	return usageError(managedUsage)
}

func (a *app) managedShow(args []string) error {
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
	var page protocol.ManagedPage
	if err := a.call(c, protocol.MethodManagedPage, protocol.ManagedPageParams{ID: acc.ID}, &page); err != nil {
		return err
	}
	text := managedText(page)
	if *asJSON {
		text, err = jsonText(page, true)
	}
	if err == nil {
		_, err = fmt.Fprint(a.out, text)
	}
	return err
}

func managedText(p protocol.ManagedPage) string {
	var out strings.Builder
	m := p.Managed
	fmt.Fprintf(&out, "Managing this computer: %s", onOff(m.On))
	if m.On || m.State != protocol.ManagedOff {
		fmt.Fprintf(&out, " (%s)", clean(m.State))
	}
	out.WriteString("\n")
	for _, why := range []string{m.Problem, p.Unreachable, m.Unsaved, m.ChangeLost} {
		if why != "" {
			fmt.Fprintf(&out, "Problem: %s\n", clean(why))
		}
	}
	if m.Code {
		out.WriteString("A pairing code can be used now.\n")
	}
	if c := m.Change; c != nil {
		fmt.Fprintf(&out, "Not confirmed yet: %s (%s) has changed %s from %q to %q. ",
			clean(c.Name), clean(c.Class), clean(c.Key), clean(c.Old), clean(c.New))
		switch {
		case c.Waits:
			out.WriteString("It waits until the account runs and is connected.\n")
		case c.Problem != "":
			out.WriteString("It is tried again.\n")
		case c.Left == 0:
			out.WriteString("It is being undone.\n")
		default:
			fmt.Fprintf(&out, "It is undone in %d seconds.\n", c.Left)
		}
		if c.Problem != "" {
			fmt.Fprintf(&out, "It could not be undone: %s\n", clean(c.Problem))
		}
	}
	fmt.Fprintf(&out, "Guests can choose the exit node: %s\nFull control for owners: %s\n", onOff(m.GuestExit), onOff(m.Full))
	fmt.Fprintf(&out, "Owners can: %s\nGuests can: %s\n", managedRights(p.Rights.Owner), managedRights(p.Rights.Guest))
	if p.Offers != nil && p.Offers.More {
		out.WriteString("This version can do more, which you can allow in the app.\n")
	}
	if len(p.Devices) == 0 {
		out.WriteString("No device is paired.\n")
		return out.String()
	}
	rows := [][]string{{"DEVICE", "ID", "CLASS", "PAIRED FOR"}}
	for _, d := range p.Devices {
		left := "until you remove it"
		if d.Left >= 0 {
			left = (time.Duration(d.Left) * time.Second).String()
		}
		rows = append(rows, []string{d.Name, d.Node, d.Class, left})
	}
	out.WriteString(table(rows))
	return out.String()
}

func managedRights(all []string) string {
	if len(all) == 0 {
		return "nothing"
	}
	return clean(strings.Join(all, ", "))
}

// findPaired also finds a device that the account does not see any more. A
// name that two devices have is an error.
func findPaired(all []protocol.ManagedDevice, name string) (protocol.ManagedDevice, error) {
	if at := slices.IndexFunc(all, func(d protocol.ManagedDevice) bool { return d.Node == name }); at >= 0 {
		return all[at], nil
	}
	var found []protocol.ManagedDevice
	for _, d := range all {
		if strings.EqualFold(d.Name, name) {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 0:
		return protocol.ManagedDevice{}, fmt.Errorf("no paired device is called %q. To see them: tailsocks managed show", clean(name))
	case 1:
		return found[0], nil
	}
	return protocol.ManagedDevice{}, fmt.Errorf("%d paired devices are called %q, so use the ID of one", len(found), clean(name))
}

func (a *app) managedRemove(args []string) error {
	names, err := parse(a.flags(), args, 2, 2)
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	var page protocol.ManagedPage
	if err := a.call(c, protocol.MethodManagedPage, protocol.ManagedPageParams{ID: acc.ID}, &page); err != nil {
		return err
	}
	d, err := findPaired(page.Devices, names[1])
	if err != nil {
		return err
	}
	if err := a.call(c, protocol.MethodManagedRemove, protocol.DeviceParams{ID: acc.ID, Node: d.Node}, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintf(a.out, "%s is not paired any more.\n", clean(d.Name))
	return err
}

// managedEnd needs no account: it is about all of them.
func (a *app) managedEnd(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	if !*yes {
		fmt.Fprint(a.out, `This turns off managing this computer for ALL accounts, and deletes their
codes and pairings. A change of a device that is not confirmed is undone. To
manage this computer again, each device must be paired again.
`)
		return usageError("nothing was changed, because --yes is missing")
	}
	c, err := a.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodManagedEnd, struct{}{}, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, "Remote management is off for all accounts, and all pairings are deleted.")
	return err
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// What scripts need, like the actions of Android's TaskerReceiver. Each one is
// an ordinary client of the layer, so there is nothing else that listens.

// toggle never turns TailSocks on: that also starts the accounts that were not
// stopped, and then it would stop the one that did not run a moment ago.
func (a *app) toggle(args []string) error {
	names, err := parse(a.flags(), args, 0, 1)
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	c.Close()
	if acc.Process == protocol.ProcessStopped {
		return a.start([]string{"--", acc.ID})
	}
	return a.stop([]string{"--", acc.ID})
}

// restart does not start an account that the user has stopped.
func (a *app) restart(args []string) error {
	c, acc, err := a.open(args)
	if err != nil {
		return err
	}
	defer c.Close()
	if acc.Process == protocol.ProcessStopped {
		return fmt.Errorf("%s is stopped, so it was not restarted; start it with: tailsocks start %s", acc.Name, acc.ID)
	}
	if err := a.stopAndStart(c, acc); err != nil {
		return err
	}
	if acc, err = a.wait(acc.ID, stateTimeout, running); err != nil {
		return err
	}
	a.report(acc)
	return nil
}

// stopAndStart also goes on after Ctrl+C, because the account would stay
// stopped in between.
func (a *app) stopAndStart(c *client.Client, acc protocol.Account) error {
	for _, step := range []struct{ method, state string }{
		{protocol.MethodAccountStop, "may be stopped now"},
		{protocol.MethodAccountStart, "is stopped now, or whether it starts is not known"},
	} {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), answerTimeout)
		err := answerError(c.Call(ctx, step.method, protocol.AccountParams{ID: acc.ID}, nil))
		cancel()
		if err != nil {
			return fmt.Errorf("%w\n%s %s. To start it: tailsocks start %s", err, acc.Name, step.state, acc.ID)
		}
	}
	return nil
}

// bestExitNode asks tailscaled for an exit node and selects it. The layer
// checks it once more. Without one nothing changes.
func (a *app) bestExitNode(c *client.Client, acc protocol.Account) (id string, err error) {
	var s protocol.Suggestion
	if err := a.call(c, protocol.MethodAccountSuggest, protocol.AccountParams{ID: acc.ID}, &s); err != nil {
		return "", err
	}
	if s.Status != protocol.SuggestFound || s.ID == "" {
		return "", errors.New("the exit node was not changed: " + noSuggestion(s.Status))
	}
	return s.ID, a.call(c, protocol.MethodAccountUseExitNode, protocol.DeviceParams{ID: acc.ID, Node: s.ID}, nil)
}

func noSuggestion(status string) string {
	switch status {
	case protocol.SuggestNone:
		return "the network recommends none that can be reached"
	case protocol.SuggestNotReady:
		return "the relays are not measured yet, try again later"
	case protocol.SuggestUnavailable:
		return "this tailscaled cannot recommend one"
	}
	return fmt.Sprintf("there is no recommendation (%q)", status)
}

// tailnetDNS shows or changes what 100.100.100.100 asks.
func (a *app) tailnetDNS(args []string) error {
	names, err := parse(a.flags(), args, 0, 2)
	if err != nil {
		return err
	}
	on, err := wantedSwitch(names[1])
	if err != nil {
		return err
	}
	connect := a.connect
	if on != nil {
		connect = a.connectOrStart
	}
	c, acc, err := a.openAccount(names[0], connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if on != nil {
		if _, err = a.wait(acc.ID, stateTimeout, running); err != nil {
			return err
		}
		off := !*on
		if err = a.call(c, protocol.MethodAccountPrefs, protocol.PrefsParams{ID: acc.ID, TailnetDNSOff: &off}, nil); err != nil {
			return err
		}
	}
	acc, err = a.wait(acc.ID, stateTimeout, func(acc protocol.Account) (bool, error) {
		ok, err := settled(acc)
		if !ok {
			return false, err
		}
		if acc.Prefs == nil {
			return false, fmt.Errorf("whether the tailnet's DNS is used is not known: %s is %q", acc.Name, stateWord(acc))
		}
		return on == nil || acc.Prefs.TailnetDNSOff != *on, nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: tailnet-dns %s\n", clean(acc.Name), onOff(!acc.Prefs.TailnetDNSOff))
	return nil
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// byedpi shows or changes ByeDPI. It never chooses the program: that is only
// possible in the app, which shows what it means.
func (a *app) byedpi(args []string) error {
	fs := a.flags()
	flags := fs.String("flags", "", "")
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 0, 2)
	if err != nil {
		return err
	}
	p := protocol.ByeDPIParams{}
	if p.On, err = wantedSwitch(names[1]); err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "flags" {
			p.Flags = flags
		}
	})
	change := p.On != nil || p.Flags != nil
	turnOn := p.On != nil && *p.On
	connect := a.connect
	if change && (!turnOn || *yes) {
		connect = a.connectOrStart
	}
	c, acc, err := a.openAccount(names[0], connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if acc.ByeDPI == nil {
		return errors.New("the background program is older and does not know ByeDPI")
	}
	if turnOn && !*yes && !acc.Options.ByeDPI {
		a.askByeDPI(acc)
		return usageError("nothing was changed, because --yes is missing")
	}
	if change {
		p.ID = acc.ID
		if err := a.call(c, protocol.MethodAccountByeDPI, p, nil); err != nil {
			// It may be saved although it failed.
			return fmt.Errorf("%w\nTo see what it is now: tailsocks byedpi %s", err, acc.ID)
		}
		if acc.Process != protocol.ProcessStopped {
			_, err = a.wait(acc.ID, stateTimeout, running)
		}
		if err != nil {
			return err
		}
	}
	// A new connection begins with what is true after the change.
	if acc, err = a.wait(acc.ID, stateTimeout, func(protocol.Account) (bool, error) { return true, nil }); err != nil {
		return err
	}
	if acc.ByeDPI == nil {
		return errors.New("the state of ByeDPI is not known")
	}
	fmt.Fprint(a.out, table(byedpiRows(acc)))
	return nil
}

func (a *app) askByeDPI(acc protocol.Account) {
	program := "the program of this package"
	switch {
	case acc.Options.ByeDPIProgram != "":
		program = clean(acc.Options.ByeDPIProgram) + "\nTailSocks does not know or check it"
	case !acc.ByeDPI.Bundled:
		program = "a program, but this package has none. Choose one in the app first"
	}
	fmt.Fprintf(a.out, "This would run ByeDPI for %s: %s.\n", clean(acc.Name), program)
	fmt.Fprint(a.out, "It runs with your rights. It gets a port without a password on this\n"+
		"computer, and other programs and users here can connect through it.\n"+
		"Tailnets cannot. An account that runs is restarted once.\n")
}

func byedpiRows(acc protocol.Account) [][]string {
	now := acc.ByeDPI
	state := now.State
	switch state {
	case protocol.ByeDPIStopped, protocol.ByeDPIRunning, protocol.ByeDPIWaiting, protocol.ByeDPIFailed:
	default:
		state = "not known"
	}
	flags := acc.Options.ByeDPIFlags
	if flags == "" || now.BuiltIn {
		flags = "the built-in ones"
	}
	rows := [][]string{{"byedpi:", onOff(acc.Options.ByeDPI)}, {"state:", state}, {"flags:", flags}}
	if len(now.Ignored) > 0 {
		rows = append(rows, []string{"not used:", strings.Join(now.Ignored, " ")})
	}
	if now.Problem != "" {
		rows = append(rows, []string{"problem:", now.Problem})
	}
	return rows
}

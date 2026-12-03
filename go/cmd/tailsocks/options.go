package main

import (
	"cmp"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// wantedSwitch reads "on" or "off". Nil stays as it is.
func wantedSwitch(text string) (*bool, error) {
	on := text == "on"
	switch text {
	case "":
		return nil, nil
	case "on", "off":
		return &on, nil
	}
	return nil, usageError(`an option is "on" or "off"`)
}

// options shows or changes those options that tailscaled reads at its start
// and that have no other command.
func (a *app) options(args []string) error {
	fs := a.flags()
	search := fs.String("search-domains", "", "")
	watch := fs.String("taildrop-watch", "", "")
	httpProxy := fs.String("http", "", "")
	doh := fs.String("proxy-doh", "", "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	var p protocol.OptionsParams
	if p.KillSwitchSearch, err = wantedSwitch(*search); err == nil {
		p.TaildropWatch, err = wantedSwitch(*watch)
	}
	if err == nil {
		var on *bool
		if on, err = wantedSwitch(*httpProxy); on != nil {
			off := !*on
			p.HTTPOff = &off
		}
	}
	if err != nil {
		return err
	}
	var dohWanted *string
	if *doh != "" {
		v := *doh
		if v == "tailscale" {
			v = ""
		}
		dohWanted = &v
	}
	change := p != (protocol.OptionsParams{}) || dohWanted != nil
	connect := a.connect
	if change {
		connect = a.connectOrStart
	}
	c, acc, err := a.openAccount(names[0], connect)
	if err != nil {
		return err
	}
	defer c.Close()
	o := acc.Options
	if dohWanted != nil {
		if err := a.call(c, protocol.MethodAccountControl, protocol.ControlParams{ID: acc.ID, ProxyDoH: dohWanted}, nil); err != nil {
			return err
		}
		o.ProxyDoH, _ = account.ParseProxyDoH(*dohWanted) // as the layer saved it
	}
	if p != (protocol.OptionsParams{}) {
		p.ID = acc.ID
		if err := a.call(c, protocol.MethodAccountOptions, p, nil); err != nil {
			// They may be saved although it failed.
			return fmt.Errorf("%w\nTo see which options it has now: tailsocks options %s", err, acc.ID)
		}
		// The layer has saved them. An older one knows none of them, and
		// refuses the call.
		for to, from := range map[*bool]*bool{&o.KillSwitchSearch: p.KillSwitchSearch, &o.TaildropWatch: p.TaildropWatch, &o.HTTPOff: p.HTTPOff} {
			if from != nil {
				*to = *from
			}
		}
	}
	state := map[bool]string{true: "on", false: "off"}
	searchText := state[o.KillSwitchSearch]
	switch {
	case !o.KillSwitch:
		searchText += " (it only matters with the kill switch)"
	case o.KillSwitchSearch:
		searchText += " (names of other networks may be asked directly)"
	}
	fmt.Fprint(a.out, table([][]string{
		{"search-domains:", searchText},
		{"taildrop-watch:", state[o.TaildropWatch]},
		{"http:", state[!o.HTTPOff] + " (the HTTP proxy; SOCKS5 is always on)"},
		{"proxy-doh:", cmp.Or(o.ProxyDoH, "tailscale") + " (who looks up the names given to the proxies, other than the tailnet's)"},
	}))
	if change && o != acc.Options && acc.Process != protocol.ProcessStopped {
		if acc, err = a.wait(acc.ID, stateTimeout, running); err != nil {
			return err
		}
		a.report(acc)
	}
	return nil
}

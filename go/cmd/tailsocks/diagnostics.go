package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/routecheck"
)

const (
	logOfLayer = "layer"
	// Between two readings of a log that grows all the time.
	followPause = 500 * time.Millisecond
)

// version and build are set by the build (scripts/build-layer.sh). Only
// package.sh sets the build.
var (
	version = "dev"
	build   = ""
)

// accountHealth is the output of "doctor --json" for one account.
type accountHealth struct {
	Account string            `json:"account"`
	Name    string            `json:"name"`
	Problem string            `json:"problem,omitempty"`
	Health  []protocol.Health `json:"health"`
}

func (a *app) doctor(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	c, err := a.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	accounts := c.Snapshot().Accounts
	var r protocol.CheckResult
	if err := a.call(c, protocol.MethodCheck, protocol.CheckParams{ClientVersion: version}, &r); err != nil {
		return err
	}
	if !*asJSON {
		_, err = fmt.Fprint(a.out, doctorText(r.Checks, accounts))
		return err
	}
	out := struct {
		Checks   []protocol.Check `json:"checks"`
		Accounts []accountHealth  `json:"accounts"`
	}{append([]protocol.Check{}, r.Checks...), []accountHealth{}} // never null
	for _, acc := range accounts {
		out.Accounts = append(out.Accounts, accountHealth{acc.ID, acc.Name, acc.Problem, append([]protocol.Health{}, acc.Health...)})
	}
	text, err := jsonText(out, true)
	if err == nil {
		_, err = fmt.Fprint(a.out, text)
	}
	return err
}

// doctorText shows what is wrong first.
func doctorText(checks []protocol.Check, accounts []protocol.Account) string {
	names := map[string]string{}
	var out strings.Builder
	for _, acc := range accounts {
		names[acc.ID] = acc.Name
		if acc.Problem != "" {
			fmt.Fprintf(&out, "problem  %s: %s\n", clean(acc.Name), clean(acc.Problem))
		}
		for _, h := range acc.Health {
			fmt.Fprintf(&out, "warning  %s: %s (%s, %s)\n", clean(acc.Name), clean(h.Title), clean(h.Severity), clean(h.Code))
			for line := range strings.Lines(h.Text) {
				fmt.Fprintf(&out, "         %s\n", clean(strings.TrimSpace(line)))
			}
		}
	}
	checks = slices.Clone(checks)
	slices.SortStableFunc(checks, func(a, b protocol.Check) int { return rank(a.State) - rank(b.State) })
	for _, c := range checks {
		about := ""
		if name, ok := names[c.Account]; ok {
			about = name + ": "
		}
		fmt.Fprintf(&out, "%-8s %s\n", clean(c.State), clean(about+c.Text))
		if c.Advice != "" {
			fmt.Fprintf(&out, "         %s\n", clean(c.Advice))
		}
	}
	return out.String()
}

func (a *app) logs(args []string) error {
	fs := a.flags()
	follow := fs.Bool("follow", false, "")
	raw := fs.Bool("raw", false, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	c, err := a.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	id := ""
	if names[0] != logOfLayer {
		acc, err := findAccount(c.Snapshot().Accounts, names[0])
		if err != nil {
			return err
		}
		id = acc.ID
	}
	err = a.showLog(c, id, *follow, *raw)
	if *follow && a.ctx.Err() != nil {
		return nil // Ctrl+C is how this ends
	}
	return err
}

func (a *app) showLog(c *client.Client, id string, follow, raw bool) error {
	show := func(l protocol.LogLine) error {
		text := l.Private()
		if raw {
			text = l.Text
		}
		_, err := fmt.Fprintln(a.out, cleanLog(text))
		return err
	}
	var at protocol.LogPos // the beginning
	for wait := false; ; {
		var r protocol.LogsResult
		if err := a.call(c, protocol.MethodLogs, protocol.LogsParams{ID: id, After: &at, Wait: wait}, &r); err != nil {
			return err
		}
		if r.Gap {
			a.complain("some lines are missing: they were removed before they could be read")
		}
		for _, l := range r.Lines {
			if err := show(l); err != nil {
				return err
			}
		}
		at = r.End
		// After a gap this is the newest part, and More is about older ones.
		if r.More && !r.Gap {
			continue
		}
		if !follow {
			if r.Unfinished != nil {
				return show(*r.Unfinished)
			}
			return nil
		}
		wait = true
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-time.After(followPause):
		}
	}
}

// routes shows where this computer sends traffic and DNS. It needs no account
// and changes nothing.
func (a *app) routes(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	c, err := a.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	var r protocol.RouteCheck
	if err := a.call(c, protocol.MethodRouteCheck, struct{}{}, &r); err != nil {
		return err
	}
	var text string
	if *asJSON {
		text, err = jsonText(r, true)
	} else {
		text = routesText(r)
	}
	if err == nil {
		_, err = fmt.Fprint(a.out, text)
	}
	return err
}

// routesText is for this person's own terminal, so it has the real addresses.
// What it says is all from the system, so control characters are removed.
func routesText(r protocol.RouteCheck) string {
	var out strings.Builder
	for line := range strings.Lines(routecheck.Text(r)) {
		out.WriteString(clean(strings.TrimRight(line, "\r\n")) + "\n")
	}
	return out.String()
}

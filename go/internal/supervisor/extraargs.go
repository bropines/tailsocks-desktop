package supervisor

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/util/dnsname"
)

// This is appctr/extraargs.go of the Android app, commit c2224f4b, with the
// same list of arguments and the same rules for reading them. The differences:
//
//   - Android keeps the line and sends it after each start, because it also
//     sends all other settings then. Here tailscaled keeps its settings. A kept
//     line would change back what the user has changed since, so it is used
//     once.
//   - What has a setting that asks the user first is only turned off here, and
//     the answer names that setting. The switch for shields up does not ask, so
//     "--shields-up=false" works here too and lets incoming connections in
//     again.
//   - A line with a key or another secret is refused as a whole, and what the
//     user has entered is hardly ever repeated: it may be a key as well.
//   - A line with an open quote is refused as a whole. Nobody looks into a log
//     to find out what was made of it.

// extraArgs is what a line changes.
type extraArgs struct {
	mp   ipn.MaskedPrefs
	node protocol.NodeOptionsParams
}

// extraArg is an argument that can be used. Exactly one of the two is set.
type extraArg struct {
	onOff func(e *extraArgs, on bool)
	value func(e *extraArgs, value string) error
	// place is the setting that turns it on, or "" if that is possible here.
	// For one with a value, "on" is any value but the empty one.
	place string
}

func turn(set func(mp *ipn.MaskedPrefs, on bool)) extraArg {
	return extraArg{onOff: func(e *extraArgs, on bool) { set(&e.mp, on) }}
}

// onlyOff is for an option of protocol.NodeOptionsParams.
func onlyOff(option func(p *protocol.NodeOptionsParams) **bool) extraArg {
	return extraArg{place: protocol.PlaceOffers, onOff: func(e *extraArgs, on bool) { *option(&e.node) = &on }}
}

var extraArgList = map[string]extraArg{
	"accept-routes": turn(func(mp *ipn.MaskedPrefs, on bool) { mp.RouteAll, mp.RouteAllSet = on, true }),
	"accept-dns":    turn(func(mp *ipn.MaskedPrefs, on bool) { mp.CorpDNS, mp.CorpDNSSet = on, true }),
	"shields-up":    turn(func(mp *ipn.MaskedPrefs, on bool) { mp.ShieldsUp, mp.ShieldsUpSet = on, true }),
	"exit-node-allow-lan-access": {place: protocol.PlaceProtection, onOff: func(e *extraArgs, on bool) {
		e.mp.ExitNodeAllowLANAccess, e.mp.ExitNodeAllowLANAccessSet = on, true
	}},
	"ssh":                 onlyOff(func(p *protocol.NodeOptionsParams) **bool { return &p.SSH }),
	"report-posture":      onlyOff(func(p *protocol.NodeOptionsParams) **bool { return &p.Posture }),
	"advertise-exit-node": onlyOff(func(p *protocol.NodeOptionsParams) **bool { return &p.ExitNode }),
	"advertise-connector": onlyOff(func(p *protocol.NodeOptionsParams) **bool { return &p.AppConnector }),
	"advertise-routes": {place: protocol.PlaceOffers, value: func(e *extraArgs, value string) error {
		e.node.Routes = &value
		return nil
	}},
	"relay-server-port": {place: protocol.PlaceOffers, value: func(e *extraArgs, value string) error {
		e.node.Relay = &value
		return nil
	}},
	"relay-server-static-endpoints": {value: func(e *extraArgs, value string) error {
		list, err := parseEndpoints(value)
		if err == nil { // otherwise an earlier one stays
			e.mp.RelayServerStaticEndpoints, e.mp.RelayServerStaticEndpointsSet = list, true
		}
		return err
	}},
	"hostname": {value: func(e *extraArgs, value string) error {
		if value != "" {
			if err := dnsname.ValidHostname(value); err != nil {
				return err
			}
		}
		e.mp.Hostname, e.mp.HostnameSet = value, true
		return nil
	}},
}

// extraElsewhere are arguments that other settings have instead. Removing all
// tags can end the login too, so even that needs the question.
var extraElsewhere = map[string]string{
	"advertise-tags": protocol.PlaceOffers,
	"exit-node":      protocol.PlaceExitNode,
	"login-server":   protocol.PlaceAdd,
	"nickname":       protocol.PlaceAccount,
}

// extraUnsupported are arguments of "tailscale up" and "set", and why they
// cannot be used here.
var extraUnsupported = map[string]string{
	"force-reauth":       "it has no setting behind it",
	"reset":              "it has no setting behind it",
	"qr":                 "it has no setting behind it",
	"qr-format":          "it has no setting behind it",
	"json":               "it has no setting behind it",
	"timeout":            "it has no setting behind it",
	"accept-risk":        "it has no setting behind it",
	"host-routes":        "it has no setting behind it",
	"operator":           "only the user who runs TailSocks controls its tailscaled",
	"snat-subnet-routes": "without TUN there are no rules of a firewall to change",
	"stateful-filtering": "without TUN there are no rules of a firewall to change",
	"netfilter-mode":     "without TUN there are no rules of a firewall to change",
	"unattended":         "on Windows TailSocks always turns it on",
	"auto-update":        "tailscaled is updated together with TailSocks",
	"update-check":       "tailscaled is updated together with TailSocks",
	"webclient":          "TailSocks does not offer tailscaled's web interface",
	"advertise-services": "TailSocks does not change the list of services here",
	"remote-config":      "it gives the administrator of the tailnet full control of this device",
	"sync":               "it is only for tests of tailscaled",
}

// extraSecrets have values that must never be here.
var extraSecrets = []string{"auth-key", "authkey", "client-id", "client-secret", "id-token", "audience"}

func hasSecret(tokens []string) bool {
	return slices.ContainsFunc(tokens, func(token string) bool {
		token = strings.ToLower(token)
		if strings.Contains(token, "tskey-") || strings.Contains(token, "hskey-") {
			return true
		}
		name, _, _ := strings.Cut(strings.TrimLeft(token, "-"), "=")
		return strings.HasPrefix(token, "-") && slices.Contains(extraSecrets, name)
	})
}

// splitArgs understands single and double quotes, and backslashes outside of
// single quotes. problem is why the line cannot be split, or "".
func splitArgs(line string) (tokens []string, problem string) {
	var (
		token   strings.Builder
		have    bool // there is a token, even if it is empty
		quote   rune // 0, ' or "
		escaped bool
	)
	for _, r := range line {
		switch {
		case escaped:
			token.WriteRune(r)
			have, escaped = true, false
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				token.WriteRune(r)
			}
			have = true
		case r == '\'' || r == '"':
			quote, have = r, true
		case strings.ContainsRune(" \t\n\r\v\f", r):
			if have {
				tokens = append(tokens, token.String())
				token.Reset()
				have = false
			}
		default:
			token.WriteRune(r)
			have = true
		}
	}
	if have {
		tokens = append(tokens, token.String())
	}
	switch {
	case quote != 0:
		return tokens, fmt.Sprintf("the quote %c is not closed", quote)
	case escaped:
		return tokens, "there is a backslash at the end"
	}
	return tokens, ""
}

// parseExtraArgs reads a line. A wrong argument costs only itself, but with a
// secret or an open quote nothing is changed.
func parseExtraArgs(line string) (e extraArgs, res protocol.ExtraArgsResult) {
	res = protocol.ExtraArgsResult{Applied: []string{}, Problems: []protocol.ExtraArgProblem{}}
	problem := func(arg, code, detail string) {
		res.Problems = append(res.Problems, protocol.ExtraArgProblem{Arg: arg, Code: code, Detail: detail})
	}
	tokens, why := splitArgs(line)
	if hasSecret(tokens) {
		problem("", protocol.ExtraSecret, "")
		return e, res
	}
	if why != "" {
		problem("", protocol.ExtraSyntax, why)
		return e, res
	}
	for n := 0; n < len(tokens); n++ {
		body := strings.TrimLeft(tokens[n], "-")
		if body == "" || body == tokens[n] {
			problem("", protocol.ExtraNotFlag, strconv.Itoa(n+1))
			continue
		}
		name, value, hasValue := strings.Cut(body, "=")
		name = strings.ToLower(name)
		arg, known := extraArgList[name]
		no := false
		if !known {
			base, cut := strings.CutPrefix(name, "no-")
			if a, ok := extraArgList[base]; cut && ok && a.onOff != nil {
				arg, known, no = a, true, true
			}
		}
		shown := "--" + shorten(name)
		// A value may also be the next token. Unlike in Go's flag package it
		// cannot look like an argument, and one that is on or off without a
		// value is on.
		if !hasValue && n+1 < len(tokens) {
			next := tokens[n+1]
			_, err := strconv.ParseBool(next)
			switch {
			case known && arg.onOff != nil:
				hasValue = err == nil
			case known || extraElsewhere[name] != "":
				hasValue = len(next) < 2 || next[0] != '-'
			}
			if hasValue {
				value = next
				n++
			}
		}
		switch {
		case extraElsewhere[name] != "":
			problem(shown, protocol.ExtraElsewhere, extraElsewhere[name])
			continue
		case extraUnsupported[name] != "":
			problem(shown, protocol.ExtraUnsupported, extraUnsupported[name])
			continue
		case !known:
			problem(shown, protocol.ExtraUnknown, "")
			continue
		}
		if arg.value != nil {
			switch {
			case !hasValue:
				problem(shown, protocol.ExtraNeedsValue, "")
				continue
			case arg.place != "" && strings.TrimSpace(value) != "":
				problem(shown, protocol.ExtraElsewhere, arg.place)
				continue
			}
			if err := arg.value(&e, value); err != nil {
				problem(shown, protocol.ExtraBadValue, err.Error())
				continue
			}
		} else {
			on := true
			if hasValue {
				var err error
				if on, err = strconv.ParseBool(value); err != nil || no {
					why := "use true or false"
					if no {
						why = "with --no- it takes no value"
					}
					problem(shown, protocol.ExtraBadValue, why)
					continue
				}
			}
			on = on && !no
			if on && arg.place != "" {
				problem(shown, protocol.ExtraElsewhere, arg.place)
				continue
			}
			arg.onOff(&e, on)
		}
		if !slices.Contains(res.Applied, shown) {
			res.Applied = append(res.Applied, shown)
		}
	}
	return e, res
}

func shorten(name string) string {
	const most = 40
	if r := []rune(name); len(r) > most {
		return string(r[:most]) + "…"
	}
	return name
}

// parseEndpoints reads addresses like 203.0.113.7:40000. None is fine too.
func parseEndpoints(text string) ([]netip.AddrPort, error) {
	var list []netip.AddrPort
	for _, word := range words(text) {
		ap, err := netip.ParseAddrPort(word)
		if err != nil {
			return nil, fmt.Errorf("%.60q is not an IP address with a port", word)
		}
		list = append(list, ap)
	}
	slices.SortFunc(list, netip.AddrPort.Compare)
	return slices.Compact(list), nil
}

// ExtraArgs changes what the line says, in one step.
func (i *Instance) ExtraArgs(ctx context.Context, line string) (res protocol.ExtraArgsResult, err error) {
	e, res := parseExtraArgs(line)
	i.op.Lock()
	defer i.op.Unlock()
	if len(res.Applied) == 0 {
		return res, nil
	}
	if err := i.needRunning(); err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	now, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return res, err
	}
	if err := changeNode(&e.mp, now, e.node); err != nil {
		return res, err
	}
	i.managedNodeTaken(e.node)
	if e.mp.IsEmpty() {
		return res, nil
	}
	return res, i.editSaved(ctx, &e.mp)
}

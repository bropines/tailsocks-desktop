package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The commands for TUN's own tailscaled. None of them starts TailSocks or TUN.

const tunNodeUsage = `
tailsocks tun node [--json]
tailsocks tun login --control-url URL [--auth-key-file FILE] [--timeout 5m]
tailsocks tun connect
tailsocks tun disconnect --yes
tailsocks tun exit-node
tailsocks tun exit-node NODE [--lan off]
tailsocks tun exit-node [NODE] --lan on --yes
tailsocks tun exit-node none --yes
tailsocks tun logout --yes
For Tailscale's own server, URL is the word tailscale. The auth key is never
an argument: FILE holds it, or is - to read it from the standard input.`

const (
	tunNoExitAsks = tunDirect + "Without an exit node TUN's block ends too. " +
		"If you want that: tailsocks tun exit-node none --yes"
	tunLANAsks = "Programs can then reach the local network directly, beside the exit node. Its devices and its router see " +
		"your connections to them. If you want that, add --yes"
	tunDisconnectAsks = tunDirect + "If the block is on, the internet stays blocked instead. " +
		"If you want that: tailsocks tun disconnect --yes"
	tunLogoutAsks = tunDirect + "Logging out also deletes the choice of the exit node, and with it TUN's block ends. " +
		"To use TUN again you must log in. If you want that: tailsocks tun logout --yes"
)

// tunPoll is how often the state is read while a command waits for it.
var tunPoll = time.Second

func (a *app) tunNodeCommands() map[string]func([]string) error {
	return map[string]func([]string) error{
		"node": a.tunNode, "login": a.tunLogin, "exit-node": a.tunExitNode, "logout": a.tunLogout,
		"connect":    func(args []string) error { return a.tunConnect(args, true) },
		"disconnect": func(args []string) error { return a.tunConnect(args, false) },
	}
}

func tunNodeUsageError() error { return usageError(tunUsage + tunNodeUsage) }

func (a *app) connectTUN() (*client.Client, error) {
	c, err := a.connect()
	if err != nil {
		return nil, err
	}
	if !c.Can(protocol.CapabilityTUN) {
		c.Close()
		return nil, errNoTUN()
	}
	return c, nil
}

func errNoTUN() error {
	return errors.New("TUN is not part of this TailSocks yet, and nothing was changed.\n" +
		"If the TUN service runs here, its owner can turn TUN off with: tailsocks-service off")
}

func (a *app) readTUNNode(c *client.Client) (n protocol.TUNNode, err error) {
	err = a.call(c, protocol.MethodTUNNode, struct{}{}, &n)
	return n, tunNodeAdvice(err)
}

func tunNodeAdvice(err error) error {
	var e *protocol.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case protocol.CodeTUNNotOwner:
		return fmt.Errorf("%w\nSee: tailsocks tun status", err)
	case protocol.CodeTUNNotRunning:
		return fmt.Errorf("%w\nTo turn it on: tailsocks tun on", err)
	}
	return tunAdvice(err)
}

// changeTUNNode does one thing and shows how it is afterwards.
func (a *app) changeTUNNode(method string, params, result any) error {
	c, err := a.connectTUN()
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, method, params, result); err != nil {
		return tunNodeAdvice(err)
	}
	if out, ok := result.(*protocol.LogoutResult); ok {
		fmt.Fprintln(a.out, "TUN: logged out")
		if out.Unconfirmed != "" {
			fmt.Fprintf(a.out, "The control server did not confirm it and may still list this device: %s\n", clean(out.Unconfirmed))
		}
	}
	n, err := a.readTUNNode(c)
	if err != nil {
		return fmt.Errorf("it was done, but what TUN's tailscaled does now is not known: %w", err)
	}
	_, err = fmt.Fprint(a.out, tunNodeText(n))
	return err
}

func (a *app) tunNode(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	c, err := a.connectTUN()
	if err != nil {
		return err
	}
	defer c.Close()
	n, err := a.readTUNNode(c)
	if err != nil {
		return err
	}
	text := tunNodeText(n)
	if *asJSON {
		if text, err = jsonText(n, true); err != nil {
			return err
		}
	}
	_, err = fmt.Fprint(a.out, text)
	return err
}

func (a *app) tunConnect(args []string, on bool) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	if !on && !*yes {
		return usageError(tunDisconnectAsks)
	}
	return a.changeTUNNode(protocol.MethodTUNConnect, protocol.TUNConnectParams{Connected: &on}, nil)
}

func (a *app) tunLogout(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	if !*yes {
		return usageError(tunLogoutAsks)
	}
	return a.changeTUNNode(protocol.MethodTUNLogout, struct{}{}, new(protocol.LogoutResult))
}

func (a *app) tunExitNode(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	lan := fs.String("lan", "", "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	var p protocol.TUNExitNodeParams
	switch *lan {
	case "":
	case "on", "off":
		p.AllowLAN = new(*lan == "on")
	default:
		return usageError("--lan must be on or off")
	}
	// parse returns "" for what is missing.
	name := strings.Join(names, "")
	switch {
	case name == "" && p.AllowLAN == nil:
		return a.tunNode(nil) // it lists them
	case name == "none" && !*yes:
		return usageError(tunNoExitAsks)
	case *lan == "on" && !*yes:
		return usageError(tunLANAsks)
	}
	if name == "none" {
		p.ID = new("")
	} else if name != "" {
		c, err := a.connectTUN()
		if err != nil {
			return err
		}
		n, err := a.readTUNNode(c)
		c.Close()
		if err != nil {
			return err
		}
		id, err := findTUNExitNode(n, name)
		if err != nil {
			return err
		}
		p.ID = &id
	}
	return a.changeTUNNode(protocol.MethodTUNExitNode, p, nil)
}

// findTUNExitNode takes an ID, a name or its first part, if that is clear.
func findTUNExitNode(n protocol.TUNNode, name string) (string, error) {
	if n.ExitNodes == nil {
		return "", fmt.Errorf("the exit nodes are not known: TUN is %q. Log in and connect first, and nothing was changed", cmp.Or(n.State, "not known"))
	}
	var found []string
	for _, e := range *n.ExitNodes {
		first, _, _ := strings.Cut(e.Name, ".")
		if e.ID == name || strings.EqualFold(e.Name, name) {
			return e.ID, nil
		}
		if strings.EqualFold(first, name) {
			found = append(found, e.ID)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("there is no exit node %q. See: tailsocks tun exit-node", clean(name))
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%q can be %s: use the ID", clean(name), clean(strings.Join(found, " or ")))
}

func (a *app) tunLogin(args []string) error {
	fs := a.flags()
	server := fs.String("control-url", "", "")
	file := fs.String("auth-key-file", "", "")
	limit := fs.Duration("timeout", loginTimeout, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	switch {
	case *server == "":
		return usageError("--control-url is missing. For Tailscale's own server: --control-url tailscale")
	case *limit <= 0:
		return usageError("--timeout must be more than 0")
	}
	p := protocol.TUNLoginParams{ControlURL: server}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "auth-key-file" })
	if given {
		key, err := a.readKey(*file)
		if err != nil {
			return err
		}
		p.AuthKey = key
	}
	c, err := a.connectTUN()
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodTUNLogin, p, nil); err != nil {
		return tunNodeAdvice(err)
	}
	ctx, cancel := context.WithTimeout(a.ctx, *limit)
	defer cancel()
	link, approval := "", false
	for {
		n, err := a.readTUNNode(c)
		if err != nil {
			return fmt.Errorf("the login was started, but how it goes is not known: %w", err)
		}
		if n.State == "Running" && n.Self != nil {
			_, err := fmt.Fprint(a.out, tunNodeText(n))
			return err
		}
		if n.State == "NeedsMachineAuth" && !approval {
			approval = true
			fmt.Fprintln(a.out, "Logged in. Waiting for an admin of the network to approve this device.")
		}
		if n.LoginURL != "" && n.LoginURL != link {
			link = n.LoginURL
			fmt.Fprintf(a.out, "To log in, open this link:\n%s\n", clean(link))
		}
		select {
		case <-ctx.Done():
			if a.ctx.Err() != nil {
				return a.ctx.Err()
			}
			why := n.Problem
			if n.Health != nil {
				why = strings.Join(slices.DeleteFunc(append([]string{why}, *n.Health...), func(s string) bool { return s == "" }), "; ")
			}
			return fmt.Errorf("%w after %v: TUN is still %q. The login goes on, see: tailsocks tun node\n%s",
				errTimeout, *limit, cmp.Or(n.State, "not known"), clean(why))
		case <-time.After(tunPoll):
		}
	}
}

func tunNodeText(n protocol.TUNNode) string {
	var out strings.Builder
	line := func(format string, a ...any) { fmt.Fprintln(&out, clean(fmt.Sprintf(format, a...))) }
	line("TUN's tailscaled: %s", cmp.Or(n.State, "NOT KNOWN"))
	if n.Problem != "" {
		line("  The reason why something is not known: %s", n.Problem)
	}
	switch n.Profile {
	case protocol.TUNProfileNone:
		line("Login: none. To log in: tailsocks tun login --control-url URL")
	case protocol.TUNProfileSaved:
		line("Login: saved %s", n.User)
	default:
		line("Login: NOT KNOWN")
	}
	switch {
	case n.ControlURL != nil:
		line("Control server: %s", cmp.Or(*n.ControlURL, "Tailscale"))
	case n.Profile == protocol.TUNProfileNone:
		line("Control server: none chosen")
	default:
		line("Control server: NOT KNOWN")
	}
	if n.LoginURL != "" {
		line("To log in, open: %s", n.LoginURL)
	}
	if n.Tailnet != "" {
		line("Network: %s", n.Tailnet)
	}
	if n.Self != nil {
		line("This device: %s, %s", n.Self.Name, strings.Join(n.Self.IPs, ", "))
		expiry := "never"
		if n.Self.KeyExpiry != 0 {
			expiry = time.Unix(n.Self.KeyExpiry, 0).Format(time.DateTime)
		}
		line("  Its key expires: %s", expiry)
	}
	switch n.Exit.Status {
	case protocol.TUNExitNone:
		line("Exit node: none")
	case protocol.TUNExitSelected:
		state := map[string]string{
			protocol.TUNPeerOnline: "online", protocol.TUNPeerOffline: "OFFLINE", protocol.TUNPeerGone: "NOT AVAILABLE ANY MORE",
		}[n.Exit.Peer]
		line("Exit node: %s, %s", cmp.Or(n.Exit.Name, n.Exit.ID, "one that is chosen automatically"),
			cmp.Or(state, "whether it is online is not known"))
	default:
		line("Exit node: NOT KNOWN")
	}
	if n.Exit.AllowLAN == nil {
		line("  Local network beside an exit node: NOT KNOWN")
	} else {
		line("  Local network beside an exit node: %s", map[bool]string{true: "direct", false: "closed"}[*n.Exit.AllowLAN])
	}
	switch {
	case n.ExitNodes == nil:
		line("Exit nodes to choose from: not known until TUN is connected")
	case len(*n.ExitNodes) == 0:
		line("Exit nodes to choose from: none")
	default:
		line("Exit nodes to choose from:")
		for _, e := range *n.ExitNodes {
			line("  %s (%s), %s%s", e.Name, e.ID, map[bool]string{true: "online", false: "offline"}[e.Online],
				map[bool]string{true: ", suggested"}[e.Suggested])
		}
	}
	if n.Health == nil {
		line("Warnings: NOT KNOWN")
		return out.String()
	}
	for _, text := range *n.Health {
		line("tailscaled says: %s", text)
	}
	return out.String()
}

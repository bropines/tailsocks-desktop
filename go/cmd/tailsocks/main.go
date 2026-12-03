// Command tailsocks controls TailSocks from the command line. It is a client
// of tailsocksd, like the app.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
)

const help = `tailsocks controls TailSocks.

Usage:
  tailsocks [options] COMMAND

Commands:
  status [--json] [--watch]
        Show all accounts. --watch shows them again after every change, until
        Ctrl+C; with --json each change is one line.
  accounts add NAME [--control-url URL]
        Add an account. Without a URL it is for Tailscale itself.
  accounts remove ACCOUNT --yes
        Delete a stopped account with its keys. Without --yes this only says
        what would be deleted.
  start ACCOUNT
  stop ACCOUNT
        Start or stop the account's tailscaled, and with it its proxies. A
        stopped account stays stopped until you start it.
  toggle ACCOUNT
        Stop the account, or start it if it is stopped. One that TailSocks is
        starting or trying to start again is stopped.
  restart ACCOUNT
        Stop the account and start it again, also after Ctrl+C. A stopped
        account is not started, and that is an error.
  login ACCOUNT [--auth-key-file FILE] [--timeout 5m]
        Log in and wait until the account is connected. Without a key this
        prints a link to open in a browser. The key is the content of FILE, or
        of the standard input if FILE is "-".
  up ACCOUNT
  down ACCOUNT
        Connect the account to its network or disconnect it.
  peers ACCOUNT [--json]
        Show the devices in the account's network.
  exit-node ACCOUNT [NODE]
        Use NODE as the exit node, or none if NODE is "none". With "best" it is
        the one that tailscaled recommends now; without a recommendation
        nothing changes, and that is an error. Without NODE this shows the
        possible ones. An exit node that is called "none" or "best" can be
        chosen by its ID.
  tailnet-dns ACCOUNT [on|off]
        Show or change whether 100.100.100.100 asks the DNS servers of the
        account's network. What the proxies look up does not depend on it.
  byedpi ACCOUNT [on|off] [--flags "FLAGS"] [--yes]
        Show or change ByeDPI, which makes the connections to the control
        server and the relays. Turning it on needs --yes, because it starts a
        program; without it this says which one. Its program can only be chosen
        in the app. Empty flags are the built-in ones. An account that runs is
        restarted once.
  ports ACCOUNT [--socks PORT|auto] [--http PORT|auto]
        Show the ports of the account's proxies, or change them. An account
        that runs is restarted once. "auto" chooses a free port, which stays.
  options ACCOUNT [--search-domains on|off] [--taildrop-watch on|off]
          [--proxy-doh URL|tailscale]
        Show these options of the account, or change them. Normally both are
        off. An account that runs is restarted once if one changes.
        search-domains is only for the kill switch: it adds this computer's
        search domains also to names that may be asked directly. The longer
        names, also of other networks, can then go around the exit node.
        taildrop-watch notices within 75 seconds that a device is gone that was
        sending a file. A file can also break off if that device has no network
        for so long.
        proxy-doh: who looks up the names given to the proxies. "tailscale"
        (the default) is tailscaled's own DNS: MagicDNS, split DNS, the exit
        node's DNS. A DNS-over-HTTPS URL, such as AdGuard's, gets the other
        names, through the exit node if there is one. This computer's DNS is
        never asked.
  lan ACCOUNT [--open ADDRESS[,ADDRESS] --yes | --close]
  lan ACCOUNT --close-address ADDRESS[,ADDRESS]
  lan ACCOUNT [--return on|off] [--this-computer on|off] [--yes]
        Show where the account's proxies are open to the local network, and
        which addresses could be opened. --open opens exactly these, only with
        a password, and --close turns it off. --close-address only closes
        these. --return opens them again by themselves. --this-computer also
        lets devices there reach the programs of this computer. Without --yes
        nothing opens, and it says what would. An account that runs is
        restarted once.
  dns-bridge [status]
  dns-bridge on|off [--account NAME] [--port N]
        Show or change the DNS bridge, a DNS server on 127.0.0.1 (port 1053
        unless you choose another) for the whole app. It asks the resolver of
        one account, which knows the names of its tailnet, over TCP through that
        account's SOCKS5 proxy, and never in another way. If that account is
        stopped or not connected, it answers SERVFAIL. It is off until you turn
        it on, and "on" needs an account unless there is only one. The port
        never changes by itself. The address is only changed in the app,
        because another one lets the devices of that network use it.
  nc ACCOUNT HOST PORT
        Connect the standard input and output to HOST:PORT through the
        account's SOCKS5 proxy, and never in another way. The proxy finds HOST.
        It is for programs such as ssh:
          ssh -o ProxyCommand='tailsocks nc ACCOUNT %h %p' HOST
  send ACCOUNT DEVICE FILE...
        Send files with Taildrop and wait until they are sent. Ctrl+C cancels
        those that are not sent yet. Folders cannot be sent. DEVICE is chosen
        like NODE, and here ACCOUNT is needed.
  received ACCOUNT [--json]
        Show the files that the account has received, and where they are. This
        does not turn TailSocks on.
  serve list [ACCOUNT] [--json]
  serve add ACCOUNT TARGET|--text-file FILE|--redirect URL
        [--http PORT|--https PORT|--tcp PORT|--tls PORT] [--path PATH]
        [--proxy-protocol 1|2] [--service NAME] [--funnel] --yes
  serve change ACCOUNT PORT [PATH] [--host NAME] [--from-service NAME]
        [--target TARGET] ... --yes
  serve remove ACCOUNT PORT [PATH] [--host NAME] [--service NAME]
  serve remove ACCOUNT all --yes
  serve service ACCOUNT NAME on|off|remove --yes
  serve pause ACCOUNT PORT [PATH] [--host NAME] [--service NAME]
  serve resume|forget ACCOUNT ID --yes
  serve cert ACCOUNT FILE [--name NAME] --yes
  serve funnel ACCOUNT PORT on --yes=funnel
  serve funnel ACCOUNT PORT off
        Show or change what the account shares with Serve and Funnel. TARGET is
        like 3000 or localhost:3000. Without a port it is shared with HTTPS on
        port 443. Without --yes this only says what would open, and for whom.
        Funnel opens to the whole internet, and only --yes=funnel confirms that.
        "change" keeps what is not given; --path is the new path. "pause" ends
        an entry but keeps it, and "list" shows its ID for "resume". "cert"
        saves a certificate and its private key to a new file for you alone.
        --service is for a Tailscale Service, and not the device's own name.
        "service" turns on or off whether this device offers to host it.
  drive shares [ACCOUNT] [--json]
  drive share ACCOUNT NAME FOLDER --yes
  drive rename ACCOUNT NAME NEW-NAME --yes
  drive unshare ACCOUNT NAME
  drive on ACCOUNT --yes
  drive off ACCOUNT [--yes]
        Show or change the folders that the account shares with its network
        (Taildrive), while it and TailSocks run. Without --yes this only says
        what would open, and who has access now. The rules of the network decide
        who may read, and who may also change and delete files: there is no
        setting for that here. "share" also turns sharing on again, with the
        folders from before. "off" ends all access and keeps the list.
        "unshare" only takes the folder out of the list.
  managed show [ACCOUNT] [--json]
  managed remove ACCOUNT DEVICE
  managed end --yes
        Show which paired devices can manage this computer from the account's
        network, what they may do, and a change that is not confirmed yet.
        "remove" ends the pairing of one, also by its ID, and undoes such a
        change of it. "end" turns this off for ALL accounts and deletes all
        pairings. It is turned on, paired and allowed more only in the app.
  tailcat [--json]
  tailcat add|serve|address|start|stop|remove|copy ...
        Show, add or control TailCat tunnels, which need no account. Nothing
        starts before you have seen what it does. "tailcat help" lists all.
  doctor [--json]
        Check whether everything is set up well, and show the warnings of the
        accounts. It changes nothing. Problems that it finds are not an error.
  routes [--json]
        Show where this computer really sends traffic and DNS: the default
        routes, which interface the system picks for the internet and the
        tailnet, the DNS servers and rules, the system proxy, and a verdict for
        each. It needs no account, only reads, and what it cannot read is
        "unknown". The addresses are not hidden.
  logs ACCOUNT|layer [--follow] [--raw]
        Show a log, or the background program's with "layer". --follow
        goes on with new lines, until Ctrl+C. Private data, such as email and
        public IP addresses, is hidden as well as possible, but not with --raw.
        Keys and passwords are always hidden. An account that is called "layer"
        needs its ID.
  mcp [--check]
        Answer an AI agent as an MCP server, until the standard input ends.
        Programs such as Claude Code and Codex start this by themselves; for
        how to set them up see docs/MCP.md. Nothing works without a token,
        which you create in TailSocks. It comes from TAILSOCKS_MCP_TOKEN, or
        from the file in TAILSOCKS_MCP_TOKEN_FILE, and never from an argument.
        --check says whether all of that works, without showing the token.
        An agent can read accounts and what they do now, warnings, devices,
        exit nodes, what is reachable, the Tailnet Lock, files, logs and the
        checks of "doctor". Keys, passwords, links for a login and the content
        of files are never shown, but the user, the devices and their
        addresses are. What the agent does with them is up to its program,
        which may send them to its provider. The level of the token says
        whether it can also change something, and what needs your yes in
        TailSocks, which must be open for that.
  ping ACCOUNT DEVICE [--count 5] [--json]
        Send pings to a device and show the way and the time of each answer. It
        is an error if none comes. DEVICE is chosen like NODE, and here ACCOUNT
        is needed. Exit nodes of Mullvad cannot answer.
  netcheck [ACCOUNT] [--json]
        Make the account's tailscaled measure its network now, as it does by
        itself from time to time: UDP, IPv4, IPv6, the NAT and the relays.
  dns [ACCOUNT] [--json]
  dns ACCOUNT NAME [--type A] [--yes] [--json]
        Show the DNS of the account's network, and who its proxies ask. With
        NAME, look it up like a program that asks 100.100.100.100. Its proxies
        may find something else. If DNS servers outside of a protected exit
        node may see NAME, this first says why, and needs --yes. An answer such
        as NXDOMAIN is an error. The types are A, AAAA, CNAME, MX, NS, PTR, SOA,
        SRV and TXT.
  shutdown [--stop-accounts]
        Turn TailSocks off. The accounts go on running, unless --stop-accounts
        stops them until TailSocks is turned on again.
  help

ACCOUNT is an account's ID or name. You may leave it out if there is only one
account, but not with "accounts remove" or before NODE, "on" or "off" as a
separate word. NODE is an ID, a full name or its first part. A name that fits
more than one is an error, and then the ID works. Write "--" before names that
begin with "-".

If TailSocks is off, the commands that change something turn it on first, and
then the accounts that you have not stopped start too. These commands never turn
it on: status, toggle, peers, exit-node without NODE, tailnet-dns without a
change, byedpi without a change or with "on" but without --yes, accounts remove
without --yes, ports without a new port, options without a change, lan,
dns-bridge without on or off, nc,
serve, drive, managed, tailcat, ping, netcheck, dns, doctor, routes, logs, mcp and
shutdown.

Options:
  --root DIR         the data folder (default: your own)
  --tailsocksd FILE  tailsocksd (default: next to this program)

Exit codes:
  0  done; for shutdown without --stop-accounts also if TailSocks was off
  1  failed, the reason is on the standard error
  2  wrong usage, or --yes is missing
  3  TailSocks is off, or was turned off meanwhile
Only nc:
  4  there is no such account, or it is not connected
  5  the account's proxy does not answer or refuses the connection
  6  the proxy cannot connect to HOST:PORT
`

const (
	exitFailed     = 1
	exitUsage      = 2
	exitNotRunning = 3
)

// usageError is a mistake on the command line.
type usageError string

func (e usageError) Error() string { return string(e) }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is main without the process, for the tests.
func run(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer) int {
	a := &app{ctx: ctx, in: in, out: out, errOut: errOut}
	err := a.run(args)
	var usage usageError
	var nc ncError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		io.WriteString(out, help)
		return 0
	case errors.As(err, &usage):
		a.complain("%v\nSee: tailsocks help", err)
		return exitUsage
	case errors.Is(err, client.ErrNotRunning), errors.Is(err, client.ErrShutdown):
		a.complain("%v", err)
		return exitNotRunning
	case errors.Is(err, client.ErrVersion):
		a.complain("%v\nTo end it without disconnecting the accounts: tailsocks shutdown", err)
	case ctx.Err() != nil:
		a.complain("interrupted")
	case errors.As(err, &nc):
		a.complain("%v", err)
		return nc.code
	default:
		a.complain("%v", err)
	}
	return exitFailed
}

type app struct {
	ctx         context.Context
	in          io.Reader
	out, errOut io.Writer
	opt         client.Options
}

func (a *app) run(args []string) error {
	a.opt.Name = "cli"
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version" || args[0] == "version") {
		line := "tailsocks " + version
		if build != "" {
			line += " (" + build + ")"
		}
		fmt.Fprintln(a.out, line)
		return nil
	}
	if slices.Contains(args, "mcp") { // also before "mcp"
		if err := mcpNoTokenArg(args); err != nil {
			return err
		}
	}
	fs := a.flags()
	if err := fs.Parse(args); err != nil {
		return flagError(err)
	}
	args = fs.Args()
	if len(args) == 0 {
		return usageError("there is no command")
	}
	name, args := args[0], args[1:]
	if name == "accounts" {
		if len(args) == 0 {
			return usageError(`"accounts" needs "add" or "remove"`)
		}
		name, args = name+" "+args[0], args[1:]
	}
	commands := map[string]func([]string) error{
		"status":          a.status,
		"accounts add":    a.add,
		"accounts remove": a.remove,
		"start":           a.start,
		"stop":            a.stop,
		"toggle":          a.toggle,
		"restart":         a.restart,
		"tailnet-dns":     a.tailnetDNS,
		"byedpi":          a.byedpi,
		"login":           a.login,
		"up":              a.up,
		"down":            a.down,
		"peers":           a.peers,
		"exit-node":       a.exitNode,
		"send":            a.send,
		"received":        a.received,
		"doctor":          a.doctor,
		"routes":          a.routes,
		"logs":            a.logs,
		"shutdown":        a.shutdown,
		"ports":           a.ports,
		"options":         a.options,
		"nc":              a.nc,
		"tun":             a.tun,
		"mcp":             a.mcp,
		"serve":           a.serve,
		"ping":            a.ping,
		"netcheck":        a.netcheck,
		"dns":             a.dns,
		"tailcat":         a.tailcat,
		"drive":           a.drive,
		"managed":         a.managed,
		"lan":             a.lan,
		"dns-bridge":      a.dnsBridge,
		"help":            func([]string) error { return flag.ErrHelp },
	}
	command, ok := commands[name]
	if !ok {
		return usageError(fmt.Sprintf("there is no command %q", name))
	}
	return command(args)
}

// flags returns the options of every command.
func (a *app) flags() *flag.FlagSet {
	fs := flag.NewFlagSet("tailsocks", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // run prints the error
	fs.StringVar(&a.opt.Root, "root", a.opt.Root, "")
	fs.StringVar(&a.opt.Program, "tailsocksd", a.opt.Program, "")
	return fs
}

func flagError(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError(err.Error())
}

// parse also takes options after the other arguments, which the flag package
// does not. It returns exactly most arguments; missing ones are "", but at
// least least must be there. It never repeats an argument: one could be a key.
func parse(fs *flag.FlagSet, args []string, least, most int) ([]string, error) {
	var rest []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, flagError(err)
		}
		before := len(args) - fs.NArg()
		ended := before > 0 && args[before-1] == "--"
		args = fs.Args()
		n := min(len(args), 1)
		if ended {
			n = len(args)
		}
		rest = append(rest, args[:n]...)
		args = args[n:]
	}
	switch {
	case len(rest) < least:
		return nil, usageError("an argument is missing")
	case len(rest) > most:
		return nil, usageError("there are too many arguments")
	case slices.Contains(rest, ""):
		return nil, usageError("an argument is empty")
	}
	return append(rest, make([]string, most-len(rest))...), nil
}

// connect connects to the running layer.
func (a *app) connect() (*client.Client, error) { return client.Connect(a.ctx, a.opt) }

// connectOrStart is for commands that cannot work without the layer.
func (a *app) connectOrStart() (*client.Client, error) {
	if a.opt.Program == "" {
		exe, err := os.Executable()
		if err == nil {
			// This program may be a link in a folder such as /usr/local/bin.
			exe, err = filepath.EvalSymlinks(exe)
		}
		if err != nil {
			return nil, err
		}
		a.opt.Program = filepath.Join(filepath.Dir(exe), "tailsocksd")
		if runtime.GOOS == "windows" {
			a.opt.Program += ".exe"
		}
	}
	return client.Start(a.ctx, a.opt)
}

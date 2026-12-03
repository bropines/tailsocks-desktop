package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// None of these commands turns TailSocks on. The address of a server is a
// secret, so it only comes from a file or the standard input.
const tailcatUsage = `the commands for TailCat are:
tailsocks tailcat [--json]
tailsocks tailcat add NAME --address-file FILE [--forward "8080, 81:80"] [--udp-forward "5353:53"] [--socks PORT]
tailsocks tailcat serve NAME [--port "22, 8080"] [--udp-port "53"] --allow-file FILE
tailsocks tailcat serve NAME [--port "22, 8080"] [--udp-port "53"] --anyone --yes
tailsocks tailcat address TUNNEL --yes
tailsocks tailcat start TUNNEL [--yes CODE]
tailsocks tailcat stop TUNNEL
tailsocks tailcat remove TUNNEL --yes
tailsocks tailcat copy TUNNEL address|key|socks|command`

// tailcatOutside is in every question before a start.
const tailcatOutside = "This traffic goes outside of every account, exit node and kill switch."

// What --yes confirms.
const (
	tailcatAnyone = "Everybody who gets the server's address can use these ports, also if somebody else passes it on, " +
		"until you create another address."
	tailcatAnyoneAsks  = tailcatAnyone + " If you want that, add --yes"
	tailcatAddressAsks = "This asks https://" + protocol.TailcatSite + " for its relays, and then each relay how long it takes to answer. " +
		"All of them see this computer's real address. " + tailcatOutside + " An old address of this server does not work any more. " +
		"If you want that, add --yes"
)

func (a *app) tailcat(args []string) error {
	commands := map[string]func([]string) error{
		"add":     a.tailcatAdd,
		"serve":   a.tailcatServe,
		"address": a.tailcatAddress,
		"start":   a.tailcatStart,
		"stop":    a.tailcatStop,
		"remove":  a.tailcatRemove,
		"copy":    a.tailcatCopy,
	}
	if len(args) == 1 && args[0] == "help" {
		_, err := fmt.Fprintln(a.out, tailcatUsage)
		return err
	}
	if len(args) > 0 {
		if run := commands[args[0]]; run != nil {
			return run(args[1:])
		}
	}
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return usageError(tailcatUsage)
	}
	c, t, err := a.connectTailcat()
	if err != nil {
		return err
	}
	defer c.Close()
	text := tailcatText(t)
	if *asJSON {
		if text, err = jsonText(t, true); err != nil {
			return err
		}
	}
	_, err = fmt.Fprint(a.out, text)
	return err
}

func (a *app) connectTailcat() (*client.Client, protocol.Tailcat, error) {
	c, err := a.connect()
	if err != nil {
		return nil, protocol.Tailcat{}, err
	}
	t := c.Snapshot().Tailcat
	if t == nil {
		c.Close()
		return nil, protocol.Tailcat{}, errors.New("the TailSocks that runs is too old for TailCat")
	}
	return c, *t, nil
}

func findTailcat(tunnels []protocol.TailcatTunnel, name string) (found protocol.TailcatTunnel, err error) {
	for _, t := range tunnels {
		if t.ID == name {
			return t, nil // an ID always means that tunnel
		}
	}
	same := slices.DeleteFunc(slices.Clone(tunnels), func(t protocol.TailcatTunnel) bool { return t.Name != name })
	switch len(same) {
	case 0:
		return found, fmt.Errorf("there is no TailCat tunnel %q. To see them: tailsocks tailcat", clean(name))
	case 1:
		return same[0], nil
	}
	return found, fmt.Errorf("more than one TailCat tunnel is called %q. Use its ID: tailsocks tailcat", clean(name))
}

// openTailcat finds the tunnel. The caller closes the client.
func (a *app) openTailcat(name string) (*client.Client, protocol.TailcatTunnel, error) {
	c, all, err := a.connectTailcat()
	if err != nil {
		return nil, protocol.TailcatTunnel{}, err
	}
	t, err := findTailcat(all.Tunnels, name)
	if err != nil {
		c.Close()
		return nil, t, err
	}
	return c, t, nil
}

// readTailcatAddress never repeats the path or what is in the file: somebody
// may have given the address itself.
func (a *app) readTailcatAddress(path string) (string, error) {
	in := a.in
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", errors.New("the file with the address cannot be opened")
		}
		defer f.Close()
		in = f
	}
	b, err := io.ReadAll(io.LimitReader(in, cat.MaxAddress+3))
	text := strings.TrimSpace(string(b))
	switch {
	case err != nil:
		return "", errors.New("the address cannot be read")
	case text == "" || len(text) > cat.MaxAddress || len(strings.Fields(text)) > 1:
		return "", errors.New("the file must hold only the address of the server (tc…)")
	}
	return text, nil
}

func (a *app) tailcatAdd(args []string) error {
	fs := a.flags()
	file := fs.String("address-file", "", "")
	forwards := fs.String("forward", "", "")
	udp := fs.String("udp-forward", "", "")
	socks := fs.Int("socks", 0, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	if *file == "" {
		return usageError(tailcatUsage)
	}
	address, err := a.readTailcatAddress(*file)
	if err != nil {
		return err
	}
	return a.saveTailcat(protocol.TailcatSettings{
		Name: names[0], Kind: protocol.TailcatClient, Address: address, Forwards: *forwards, UDPForwards: *udp, Socks: *socks,
	})
}

// tailcatServe adds a server without an address, so nobody can reach it yet.
// Only one of the two choices is possible, and none is the default.
func (a *app) tailcatServe(args []string) error {
	fs := a.flags()
	ports := fs.String("port", "", "")
	udp := fs.String("udp-port", "", "")
	file := fs.String("allow-file", "", "")
	anyone := fs.Bool("anyone", false, "")
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	if *ports == "" && *udp == "" || *anyone == (*file != "") {
		return usageError(tailcatUsage)
	}
	p := protocol.TailcatSettings{Name: names[0], Kind: protocol.TailcatServer, Ports: *ports, UDPPorts: *udp, Access: protocol.TailcatListed}
	if *anyone {
		if !*yes {
			return usageError(tailcatAnyoneAsks)
		}
		p.Access = protocol.TailcatAnyone
	} else if p.Allow, err = a.readTailcatKeys(*file); err != nil {
		return err
	}
	return a.saveTailcat(p)
}

// readTailcatKeys never repeats what is in the file: it could be a private
// key.
func (a *app) readTailcatKeys(path string) (string, error) {
	in := a.in
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", errors.New("the file with the keys of the clients cannot be opened")
		}
		defer f.Close()
		in = f
	}
	b, err := io.ReadAll(io.LimitReader(in, cat.MaxLine))
	if err != nil {
		return "", errors.New("the keys of the clients cannot be read")
	}
	keys, err := cat.ParseKeys(string(b))
	if err == nil && len(keys) == 0 {
		err = errors.New("the file has no key of a client (nodekey:…)")
	}
	return strings.Join(keys, "\n"), err
}

// tailcatAddress is the only command that asks the site without a plan.
func (a *app) tailcatAddress(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	if !*yes {
		return usageError(tailcatAddressAsks)
	}
	c, t, err := a.openTailcat(names[0])
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodTailcatCreate, protocol.TailcatParams{ID: t.ID}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: it has a new address. To see it: tailsocks tailcat copy %s address\n", clean(t.Name), t.ID)
	return nil
}

func (a *app) saveTailcat(p protocol.TailcatSettings) error {
	c, _, err := a.connectTailcat()
	if err != nil {
		return err
	}
	defer c.Close()
	var saved protocol.TailcatParams
	if err := a.call(c, protocol.MethodTailcatSave, p, &saved); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Added: %s (%s). It is stopped.\n", clean(p.Name), saved.ID)
	if p.Kind == protocol.TailcatServer {
		fmt.Fprintf(a.out, "It needs an address first: tailsocks tailcat address %s\n", saved.ID)
	}
	fmt.Fprintf(a.out, "To see what a start would do: tailsocks tailcat start %s\n", saved.ID)
	return nil
}

// tailcatStart needs the code of the plan that the user has seen, so a yes to
// something else does nothing.
func (a *app) tailcatStart(args []string) error {
	fs := a.flags()
	yes := fs.String("yes", "", "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	c, t, err := a.openTailcat(names[0])
	if err != nil {
		return err
	}
	defer c.Close()
	if *yes == "" {
		var p protocol.TailcatPlan
		if err := a.call(c, protocol.MethodTailcatAsk, protocol.TailcatParams{ID: t.ID}, &p); err != nil {
			return err
		}
		fmt.Fprint(a.out, tailcatPlanText(p))
		return usageError("nothing was started. If you want exactly this: tailsocks tailcat start " + t.ID + " --yes " + p.Token)
	}
	if err := a.call(c, protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: t.ID, Token: *yes}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: starting. To see how it goes: tailsocks tailcat\n", clean(t.Name))
	return nil
}

func (a *app) tailcatStop(args []string) error {
	names, err := parse(a.flags(), args, 1, 1)
	if err != nil {
		return err
	}
	c, t, err := a.openTailcat(names[0])
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodTailcatStop, protocol.TailcatParams{ID: t.ID}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: stopped\n", clean(t.Name))
	return nil
}

func (a *app) tailcatRemove(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	c, t, err := a.openTailcat(names[0])
	if err != nil {
		return err
	}
	defer c.Close()
	if !*yes {
		fmt.Fprintf(a.out, "This would delete the TailCat tunnel %s (%s) with its address, keys and password.\n", clean(t.Name), t.ID)
		return usageError("nothing was deleted, because --yes is missing")
	}
	if err := a.call(c, protocol.MethodTailcatRemove, protocol.TailcatParams{ID: t.ID}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: removed\n", clean(t.Name))
	return nil
}

// tailcatCopy prints one secret and nothing else, only because this command
// asks for it.
func (a *app) tailcatCopy(args []string) error {
	names, err := parse(a.flags(), args, 2, 2)
	if err != nil {
		return err
	}
	all := []string{protocol.TailcatCopyAddress, protocol.TailcatCopyKey, protocol.TailcatCopySocks, protocol.TailcatCopyCommand}
	if !slices.Contains(all, names[1]) {
		return usageError(tailcatUsage)
	}
	c, t, err := a.openTailcat(names[0])
	if err != nil {
		return err
	}
	defer c.Close()
	var secret protocol.TailcatSecret
	if err := a.call(c, protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: t.ID, What: names[1]}, &secret); err != nil {
		return err
	}
	for line := range strings.Lines(secret.Text) { // a command can have two
		if _, err := fmt.Fprintln(a.out, clean(strings.TrimSuffix(line, "\n"))); err != nil {
			return err
		}
	}
	return nil
}

func tailcatText(all protocol.Tailcat) string {
	var out strings.Builder
	if all.Problem != "" {
		fmt.Fprintf(&out, "TailCat cannot be started: %s\n", clean(all.Problem))
	}
	if len(all.Tunnels) == 0 {
		return out.String() + "There are no TailCat tunnels.\n"
	}
	rows := [][]string{{"NAME", "ID", "STATE", "HERE", "RELAY"}}
	var notes strings.Builder
	for _, t := range all.Tunnels {
		here := tailcatHere(t.Forwards, t.Socks)
		if targets := tailcatTargets(t.TailcatServes); targets != "" {
			here = append(here, targets+" for "+tailcatWho(t.TailcatServes))
		}
		rows = append(rows, []string{t.Name, t.ID, tailcatState(t), strings.Join(here, "; "), strings.Join(t.Relays, "; ")})
		if t.Problem != "" {
			fmt.Fprintf(&notes, "%s: problem: %s\n", t.ID, clean(t.Problem))
		}
		if t.State == protocol.TailcatAsk {
			fmt.Fprintf(&notes, "%s: it does not run and waits for your answer. To see the question: tailsocks tailcat start %s\n", t.ID, t.ID)
		}
	}
	return out.String() + table(rows) + notes.String()
}

// tailcatWho takes everything but the list for "anyone".
func tailcatWho(s protocol.TailcatServes) string {
	if s.Access == protocol.TailcatListed {
		return fmt.Sprintf("clients with one of %d listed keys", s.Keys)
	}
	return "ANYONE who has its address"
}

func tailcatState(t protocol.TailcatTunnel) string {
	switch t.State {
	case protocol.TailcatServing:
		// It does not say whether the relay was reached.
		text := fmt.Sprintf("runs, %d connections so far", t.Served)
		if t.Clients > 0 { // or it is not known
			text += fmt.Sprintf(", %d open now from %d clients", t.Active, t.Clients)
		}
		return text
	case protocol.TailcatConnected:
		if t.Path == "" {
			return "connected"
		}
		return "connected, " + t.Path + ", " + strconv.Itoa(t.LatencyMS) + " ms"
	case protocol.TailcatNoAnswer:
		return "no answer"
	case protocol.TailcatWaiting:
		return "restarting"
	case protocol.TailcatAsk:
		return "waits for your answer"
	}
	return t.State // one that is not known too
}

// tailcatTargets are those of both protocols.
func tailcatTargets(s protocol.TailcatServes) string {
	all := slices.Clone(s.Targets)
	for _, target := range s.UDPTargets {
		all = append(all, target+" UDP")
	}
	return strings.Join(all, ", ")
}

func tailcatHere(forwards []protocol.TailcatForward, socks string) (here []string) {
	for _, f := range forwards {
		if f.UDP {
			here = append(here, "UDP "+f.From+" -> "+f.To)
			continue
		}
		here = append(here, f.From+" -> "+f.To)
	}
	if socks != "" {
		here = append(here, "SOCKS5 "+socks)
	}
	return here
}

// tailcatPlanText is the question of the app, with all that it says.
func tailcatPlanText(p protocol.TailcatPlan) string {
	var out strings.Builder
	line := func(format string, a ...any) { fmt.Fprintln(&out, clean(fmt.Sprintf(format, a...))) }
	line("Start the TailCat tunnel %s?", p.Name)
	for _, f := range p.Forwards {
		udp := ""
		if f.UDP {
			udp = "UDP "
		}
		line("- %s%s here leads to %s of its server. Every user and program of this computer can use it, without a password.", udp, f.From, f.To)
	}
	if p.Socks != "" {
		line("- SOCKS5 at %s here, for TCP and UDP, leads to its server and, if that is an exit node, to everything behind it. It needs a password. "+
			"The names of sites are looked up by this computer, outside of the tunnel.", p.Socks)
	}
	if targets := tailcatTargets(p.TailcatServes); targets != "" {
		line("- %s of this computer can be reached from the internet by %s, and nothing else can.", targets, tailcatWho(p.TailcatServes))
	}
	if p.Kind == protocol.TailcatServer && p.Access != protocol.TailcatListed {
		line("WARNING: %s", tailcatAnyone)
	}
	line(tailcatOutside)
	if len(p.Protected) > 0 {
		line("WARNING: the kill switch of these accounts is on, or that is not known. It does not protect this traffic: %s", strings.Join(p.Protected, ", "))
	}
	if p.Site != "" {
		line("The relay is not known yet. First https://%s is asked for it. It sees this computer's real address. Afterwards the relay is known.", p.Site)
	}
	if len(p.Relays) > 0 {
		line("Relay: %s. It sees this computer's real address and can carry the traffic, which it cannot read. A direct connection shows that address to the other side.", strings.Join(p.Relays, "; "))
	}
	if p.Insecure {
		line("WARNING: TLS does not check who this relay is. Somebody on the way can take its place.")
	}
	if p.Proxy != "" {
		line("The system's proxy %s may be used for the relay and for finding it, but never for a direct connection.", p.Proxy)
	}
	return out.String()
}

package main

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TUN is experimental and only the layer can offer it, so the help does not have
// it. None of these commands starts TailSocks.
const tunUsage = `the commands for TUN, an experimental feature, are:
tailsocks tun status [--json]
tailsocks tun on
tailsocks tun off [--yes]
tailsocks tun block on
tailsocks tun block off --yes
tailsocks tun on-failure block
tailsocks tun on-failure direct --yes
tailsocks tun before-routes refuse
tailsocks tun before-routes direct --yes
tailsocks tun control-lookup off
tailsocks tun control-lookup on --yes
--yes confirms that traffic may then go directly, or that the network's DNS
may see the name of your control server`

// What --yes confirms.
const (
	tunDirect = "Programs of all users of this computer can then connect directly. Sites see your real address, and " +
		"your provider sees the names of the sites and where you connect. "
	tunOffAsks = tunDirect + "Turning TUN off also ends its block, and the setting for the block stays for the next time. " +
		"If you want that: tailsocks tun off --yes"
	tunBlockOffAsks = tunDirect + "This happens whenever TUN does not work, and at once if it does not work now. " +
		"If you want that: tailsocks tun block off --yes"
	tunOnFailureAsks = tunDirect + "With this choice there are no rules of the block at all, also while TUN works. " +
		"If you want that: tailsocks tun on-failure direct --yes"
	// It is about tailscaled's connections, not about those of programs.
	tunBeforeRoutesAsks = "With the block, tailscaled's own connections that belong in the tunnel can then go directly until the " +
		"system has been given their route. DNS over HTTPS is one of them: its server sees your real address and the names that " +
		"programs look up. If you want that: tailsocks tun before-routes direct --yes"
	// It is about one name, not about the traffic of programs.
	tunControlLookupAsks = "If nothing else finds your own control server while the block is on, a small program of TailSocks asks " +
		"the DNS of the current network, such as the router, for its name, at most once in 10 minutes. That DNS server, and " +
		"whoever can see plain DNS there, then learn the name and your real address. Only a server with the remembered key " +
		"is used. If you want that: tailsocks tun control-lookup on --yes"
)

type tunCommand struct {
	method string
	params any
	asks   string // needs --yes, with this text
}

func findTUNCommand(words []string) (c tunCommand, ok bool) {
	yes, no, block, direct := true, false, "block", "direct"
	switch strings.TrimSpace(strings.Join(words, " ")) {
	case "status":
		c = tunCommand{protocol.MethodTUNStatus, struct{}{}, ""}
	case "on":
		c = tunCommand{protocol.MethodTUNOn, struct{}{}, ""}
	case "off":
		c = tunCommand{protocol.MethodTUNOff, struct{}{}, tunOffAsks}
	case "block on":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{KillSwitch: &yes}, ""}
	case "block off":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{KillSwitch: &no}, tunBlockOffAsks}
	case "on-failure block":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{OnFailure: &block}, ""}
	case "on-failure direct":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{OnFailure: &direct}, tunOnFailureAsks}
	case "before-routes refuse":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{BeforeRoutes: &no}, ""}
	case "before-routes direct":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{BeforeRoutes: &yes}, tunBeforeRoutesAsks}
	case "control-lookup off":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{ControlLookup: &no}, ""}
	case "control-lookup on":
		c = tunCommand{protocol.MethodTUNSettings, protocol.TUNSettingsParams{ControlLookup: &yes}, tunControlLookupAsks}
	}
	return c, c.method != ""
}

func (a *app) tun(args []string) error {
	if len(args) > 0 {
		if run := a.tunNodeCommands()[args[0]]; run != nil {
			return run(args[1:])
		}
	}
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args, 0, 2)
	if err != nil {
		return err
	}
	command, ok := findTUNCommand(words)
	if !ok || *asJSON && command.method != protocol.MethodTUNStatus {
		return tunNodeUsageError()
	}
	c, err := a.connectTUN()
	if err != nil {
		return err
	}
	defer c.Close()
	status := func() (t protocol.TUN, err error) {
		err = a.call(c, protocol.MethodTUNStatus, struct{}{}, &t)
		return t, err
	}
	if command.asks != "" && !*yes {
		// With --yes "off" needs no status. Without it, it goes on only if it
		// is certain that there is no block to end.
		t, err := status()
		if err != nil || command.method != protocol.MethodTUNOff || !tunHasNoBlock(t) {
			return usageError(command.asks)
		}
	}
	if command.method != protocol.MethodTUNStatus {
		if err := a.call(c, command.method, command.params, nil); err != nil {
			return tunAdvice(err)
		}
	}
	t, err := status()
	if err != nil && command.method != protocol.MethodTUNStatus {
		return fmt.Errorf("it was done, but what the TUN service does now is not known: %w", err)
	}
	if err != nil {
		return err
	}
	text := tunText(t, runtime.GOOS)
	if *asJSON {
		if text, err = jsonText(t, true); err != nil {
			return err
		}
	}
	_, err = fmt.Fprint(a.out, text)
	return err
}

// tunHasNoBlock is false if that is not certain.
func tunHasNoBlock(t protocol.TUN) bool {
	return t.Service == protocol.TUNAnswers && t.Status != nil && t.Status.Block == "off" &&
		(!t.Status.Enabled || !t.Status.KillSwitch)
}

// tunAdvice says whether something was done. The layer's and the service's
// words stay.
func tunAdvice(err error) error {
	var e *protocol.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case protocol.CodeTUNAbsent, protocol.CodeTUNNoConnect:
		return fmt.Errorf("nothing was changed: %w\nA block may still be there. "+
			"What an administrator can do: tailsocks tun status", err)
	case protocol.CodeTUNUnclear:
		return fmt.Errorf("it is not known whether this was done: %w\nSee: tailsocks tun status", err)
	case protocol.CodeTUNService + "not_allowed":
		return fmt.Errorf("the TUN service does not allow this: %w\nSee: tailsocks tun status", err)
	}
	return err
}

// tunBlockName must not promise more than the block can do. The one of macOS
// is only partial, and no system's was tested with traffic.
func tunBlockName(system string) string {
	switch system {
	case "linux":
		return "Kill switch (not tested)"
	case "darwin":
		return "Partial protection (not tested)"
	}
	return "Block (not tested)"
}

func tunText(t protocol.TUN, system string) string {
	var out strings.Builder
	line := func(format string, a ...any) { fmt.Fprintln(&out, clean(fmt.Sprintf(format, a...))) }
	line("TUN is experimental. It was tested only in virtual machines, so do not rely on it.")
	switch {
	case t.Service == protocol.TUNAnswers && t.Status != nil:
		tunStatusText(line, *t.Status, t.Owner, system)
	case t.Service == protocol.TUNAbsent:
		line("The TUN service is not installed or does not run. A block that it has set up may still be there.")
	default:
		line("What the TUN service does is not known. That does not mean that TUN or its block is off.")
	}
	if t.Problem != "" {
		line("The reason: %s", t.Problem)
	}
	line("TUN has its own login. No account of TailSocks is in it, and each one keeps its proxies and their ports.")
	line("Their connections should go through TUN, and stop when its block does. That was not tested.")
	if len(t.Commands) > 0 {
		line("For an administrator. TailSocks never runs these commands:")
	}
	for _, c := range t.Commands {
		line("  %s", cmp.Or(tunCommandTexts[c.Name], c.Name))
		for _, l := range c.Lines {
			line("      %s", l)
		}
	}
	return out.String()
}

func tunStatusText(line func(string, ...any), s protocol.TUNStatus, owner, system string) {
	says := func(text string) {
		if text != "" {
			line("  The service says: %s", text)
		}
	}
	line("TUN: %s", cmp.Or(tunStates[s.State], "a state that this version does not know: "+s.State))
	if s.Enabled != (s.State != "stopped") {
		line("  The owner wants it to be %s.", map[bool]string{true: "on", false: "off"}[s.Enabled])
	}
	says(s.Problem)
	says(s.Warning)
	switch owner {
	case protocol.TUNOwnerYou:
		line("Owner: you (%s)", s.Owner)
	case protocol.TUNOwnerOther:
		line("Owner: another user (%s). Only the owner can control TUN.", s.Owner)
	case protocol.TUNOwnerNone:
		line("Owner: none. An administrator must choose one.")
	default:
		line("Owner: %s. Whether that is you is not known.", s.Owner)
	}
	says(s.OwnerNote)
	if system != "windows" { // its tailscaled has no SSH server
		line("Tailscale SSH: %s", map[bool]string{true: "allowed by an administrator", false: "off"}[s.SSH])
	}

	name := tunBlockName(system)
	line("%s: %s", name, map[bool]string{true: "on", false: "off"}[s.KillSwitch])
	if s.KillSwitch {
		switch s.OnFailure {
		case "block":
			line("  If TUN does not work: block")
		case "direct":
			line("  If TUN does not work: direct access. There are no rules of the block, also while TUN works.")
		default:
			line("  If TUN does not work: a choice that this version does not know: %s", s.OnFailure)
		}
		if s.BeforeRoutes != nil {
			line("  tailscaled's own connections before the system has their route: %s",
				map[bool]string{true: "DIRECT. Names can go around the exit node.", false: "refused"}[*s.BeforeRoutes])
		}
		if s.ControlLookup != nil {
			line("  If nothing else finds the control server: %s", map[bool]string{
				true: "the current network's DNS is asked. It, and whoever sees plain DNS there, learn the name.", false: "its name is not asked for"}[*s.ControlLookup])
			says(s.LookupNote)
		}
	}
	switch {
	case s.Block == "on" && s.State != "running":
		line("Block now: ON, and TUN does not run, so the internet is blocked. A browser cannot open a login page either.")
		line("  To allow direct access, turn TUN off: tailsocks tun off --yes")
	case s.Block == "on":
		line("Block now: on, with the limits below. If TUN needs a login, a browser cannot open its page.")
	case s.Block == "off":
		line("Block now: off. This does not mean that direct access works.")
	default:
		line("Block now: NOT KNOWN (%s). Take it neither for protection nor for off.", s.Block)
	}
	if s.Block == "on" && s.BlockLAN {
		line("  The block lets the local network through, but not its DNS.")
	}
	says(s.BlockNote)
	if len(s.Limits) == 0 {
		line("Limits of the block: the service names none. That does not mean that there are none.")
		return
	}
	line("Limits of the block:")
	for _, code := range s.Limits {
		if text := tunLimits[code]; text != "" {
			line("  - %s", text)
		} else {
			line("  - A limit that this version does not know: %s", code)
		}
	}
}

// All of these come from package tunservice; a test compares them.
var tunStates = map[string]string{
	"stopped":  "stopped",
	"starting": "starting",
	"running":  "its tailscaled runs. Whether its network works is not known here.",
	"waiting":  "it ended and will be started again",
	"failed":   "failed. The service has given up, or does not know what runs.",
	"conflict": "cannot be used now: another Tailscale client may be running. To try again: tailsocks tun on",
}

var tunLimits = map[string]string{
	"not_at_boot":                  "When the computer starts, traffic goes directly until the service has set up the block.",
	"boot_needs_unit":              "When the computer starts, a separate unit sets up the block. If it is off or fails, traffic goes directly until the service starts.",
	"boot_not_known":               "It is not known whether the block works in the first moments after the computer starts.",
	"other_programs_can_end_it":    "Another program with an administrator's rights can end the block.",
	"noticed_late":                 "The service notices only after some seconds that the block was removed or changed. Traffic may go directly meanwhile.",
	"gap_after_removal":            "If the block is removed, traffic goes directly until it is back. A stopped service does not put it back.",
	"root_with_our_group":          "The block lets out any program of root that runs with TailSocks' group, not only tailscaled.",
	"root_with_our_mark":           "The block lets out any program of root that marks its connections as tailscaled does.",
	"tailscaled_without_route":     "The block lets out all connections of tailscaled. One that belongs in the tunnel may go around it while the system has no route for it.",
	"neighbour_discovery_anywhere": "Any program can send IPv6 neighbour discovery packets to any address.",
	"raw_frames":                   "The block does not see what an administrator's program writes directly to a network card.",
	"bridged_frames":               "The block does not see what a bridge passes on without routing, such as the traffic of a bridged virtual machine.",
	"virtual_machines_not_known":   "It is not known whether the block covers virtual machines and containers.",
	"earlier_connections":          "Connections that rules of other programs allowed before the block go on.",
	"lan_closed":                   "The block closes the local network, even if access to it is allowed beside the exit node.",
	"dns_ports_closed":             "Ports 53 and 853 are closed outside the tunnel, for tailscaled too. Servers and devices that use them cannot be reached there.",
	"control_by_name":              "While the tunnel does not work, the control server may not be found by its name. TUN may then not come back by itself.",
	"lookup_exception":             "If the lookup in the network's DNS is on, the block opens port 53 of that DNS server while a lookup runs, also for a privileged program that can pass for ours.",
}

var tunCommandTexts = map[string]string{
	protocol.TUNInstall: "Install the service, only on a test computer, in the folder with its test files. There is no installer yet:",
	protocol.TUNTake: "Make this user the owner. If TUN has another owner, or if its settings cannot be read, " +
		"this turns TUN off and ends its block:",
	protocol.TUNSSHOn: "Allow Tailscale SSH. Whoever controls the tailnet that TUN is logged in to can then log in to " +
		"this computer as any user, also as root. The owner of TUN chooses that tailnet:",
	protocol.TUNSSHOff: "Turn Tailscale SSH off:",
	protocol.TUNReset: "Stop the service, turn TUN off and end its block, also if the service does not work. " +
		"Traffic can then go directly. If the second command says that the service still runs, wait and run it again:",
	protocol.TUNLastWay: "End the block if the service's program is gone. Traffic can then go directly. " +
		"First stop the service if it runs, or it sets up the block again:",
}

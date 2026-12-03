package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
	"github.com/bropines/tailsocks-desktop/go/internal/words"
)

// mcpMaxServers keeps the question short.
const mcpMaxServers = 4

// The tools that do something. Each makes one call of the layer, the same as
// the app and the CLI, so the same checks refuse the same things. A plan must
// only look: it is made again just before the call, and both must be equal.
//
// The keys and values of the details have their words in the app, see
// screens/agents/question.rs. A new one needs them there.

func yesNo(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// onAccount plans one call for the account that is named.
func (q *mcpQuery) onAccount() (*mcpPlan, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	return &mcpPlan{account: a}, nil
}

func mcpBool(text string) mcpProperty { return mcpProperty{Type: "boolean", Description: text} }

// simple is for a tool without other arguments than the account.
func simple(name, title, text string, class Class, method string, plan func(q *mcpQuery, p *mcpPlan) error) mcpTool {
	return action(name, title, text, class, method, mcpInput(nil, mcpAccountArg), plan)
}

func action(name, title, text string, class Class, method string, input mcpSchema, plan func(q *mcpQuery, p *mcpPlan) error) mcpTool {
	return mcpTool{
		Name: name, Title: title, Description: text, Input: input, Class: class, calls: []string{method},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = method
			return p, plan(q, p)
		},
	}
}

// running is for what only a running tailscaled knows.
func (q *mcpQuery) running(a protocol.Account) (*protocol.Prefs, error) {
	if a.Process != protocol.ProcessRunning || a.Prefs == nil {
		return nil, &failure{Code: "not_known_now", Message: fmt.Sprintf("The state of this account is %q, so its settings are not known, and nothing was done.", q.state(a))}
	}
	return a.Prefs, nil
}

func connected(on bool) func(q *mcpQuery, p *mcpPlan) error {
	return func(q *mcpQuery, p *mcpPlan) error {
		if _, err := q.running(p.account); err != nil {
			return err
		}
		p.params = protocol.SetParams{ID: p.account.ID, Connected: &on}
		p.already = p.account.State == map[bool]string{true: "Running", false: "Stopped"}[on]
		return nil
	}
}

func killSwitch(on bool) func(q *mcpQuery, p *mcpPlan) error {
	return func(_ *mcpQuery, p *mcpPlan) error {
		p.params = protocol.OptionsParams{ID: p.account.ID, KillSwitch: &on}
		p.already = p.account.Options.KillSwitch == on
		return nil
	}
}

func incoming(blocked bool) func(q *mcpQuery, p *mcpPlan) error {
	return func(q *mcpQuery, p *mcpPlan) error {
		prefs, err := q.running(p.account)
		if err != nil {
			return err
		}
		p.params = protocol.PrefsParams{ID: p.account.ID, ShieldsUp: &blocked}
		p.already = prefs.ShieldsUp == blocked
		return nil
	}
}

// exitName is what the question shows for a node of the network.
func exitName(a protocol.Account, id string) string {
	if id == "" {
		return "none"
	}
	at := slices.IndexFunc(a.Peers, func(n protocol.Node) bool { return n.ID == id })
	if at < 0 {
		return id
	}
	return a.Peers[at].Name
}

func (q *mcpQuery) device() (protocol.Account, protocol.Node, error) {
	a, _, err := q.findNetwork()
	if err != nil {
		return a, protocol.Node{}, err
	}
	n, err := words.FindDevice(a.Peers, q.args.text("device"))
	if err != nil {
		return a, n, &failure{Code: "unknown_device", Message: "This account has no other device with this ID or name, or several. Use an ID of list_devices. Nothing was done."}
	}
	return a, n, nil
}

var mcpDeviceArg = map[string]mcpProperty{
	"device": {Type: "string", Description: "ID, full name or first part of the name of another device, from list_devices."},
}

func settings(p *mcpPlan) (*protocol.Settings, error) {
	if p.account.Settings == nil {
		return nil, &failure{Code: "not_known_now", Message: "The settings of this account are not known, so nothing was done."}
	}
	return p.account.Settings, nil
}

// chosen collects the switches that the call names. Only those that change
// are sent, and the question has exactly these. One that is sent unchanged
// would also keep what a paired device has changed and not confirmed.
type chosen struct {
	q    *mcpQuery
	p    *mcpPlan
	some bool // at least one was named
	new  bool // at least one changes
}

func (c *chosen) take(arg, detail string, now bool) *bool {
	on, ok := c.q.args[arg].(bool)
	if !ok {
		return nil
	}
	c.some = true
	if on == now {
		return nil
	}
	c.new = true
	c.p.add(detail, yesNo(on))
	return &on
}

func (c *chosen) end() error {
	if !c.some {
		return &failure{Code: "invalid_arguments", Message: "Name at least one thing to change. Nothing was done."}
	}
	c.p.already = !c.new
	return nil
}

var mcpActions = []mcpTool{
	simple("start_account", "Start an account",
		"Start an account, and with it its proxies. The user may have stopped it on purpose: only do this if the user wants it now. "+
			"It stays on, also after a restart of the computer.",
		Risky, protocol.MethodAccountStart, func(_ *mcpQuery, p *mcpPlan) error {
			p.params = protocol.AccountParams{ID: p.account.ID}
			p.already = p.account.Process != protocol.ProcessStopped && p.account.Process != protocol.ProcessFailed
			if p.account.ReachStopped != nil {
				p.add("stopped_by_tailsocks", "on")
			}
			return nil
		}),
	simple("stop_account", "Stop an account",
		"Stop an account and its proxies. It stays off until somebody starts it. Programs that use its proxies may then connect directly, past a kill switch too.",
		Risky, protocol.MethodAccountStop, func(_ *mcpQuery, p *mcpPlan) error {
			p.params = protocol.AccountParams{ID: p.account.ID}
			p.already = p.account.Process == protocol.ProcessStopped
			return nil
		}),
	simple("connect_account", "Connect an account to its network",
		"Connect a running account to its network, like \"tailscale up\". The user may have disconnected it on purpose. This is no login.",
		Risky, protocol.MethodAccountSet, connected(true)),
	simple("disconnect_account", "Disconnect an account from its network",
		"Disconnect a running account from its network, like \"tailscale down\". Its proxies go on. Without a kill switch, what went through an exit node goes out directly.",
		Risky, protocol.MethodAccountSet, connected(false)),

	action("select_exit_node", "Select an exit node",
		"Send the internet traffic of an account's proxies through this device, if it can be used right now. get_exit_nodes shows the possible ones. "+
			"The device and its provider then see this traffic, instead of the exit node that is selected now.",
		Risky, protocol.MethodAccountUseExitNode, mcpInput([]string{"device"}, mcpDeviceArg, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			_, n, err := q.device()
			if err != nil {
				return err
			}
			p.params = protocol.DeviceParams{ID: p.account.ID, Node: n.ID}
			p.already = p.account.ExitNode == n.ID
			p.add("exit_node_before", exitName(p.account, p.account.ExitNode))
			p.add("exit_node", n.Name)
			p.add("device_id", n.ID)
			return nil
		}),
	simple("clear_exit_node", "Use no exit node",
		"Select no exit node for an account. Its proxies then connect directly, also with a kill switch, which only protects a selected exit node.",
		Risky, protocol.MethodAccountSet, func(q *mcpQuery, p *mcpPlan) error {
			if _, err := q.running(p.account); err != nil {
				return err
			}
			none := ""
			p.params = protocol.SetParams{ID: p.account.ID, ExitNode: &none}
			p.already = p.account.ExitNode == ""
			p.add("exit_node_before", exitName(p.account, p.account.ExitNode))
			return nil
		}),

	simple("turn_on_kill_switch", "Turn on the kill switch",
		"Turn on an account's kill switch: while an exit node is selected but has no route, its proxies refuse connections instead of going out directly. "+
			"If the account runs, it restarts once, and its connections end.",
		Normal, protocol.MethodAccountOptions, killSwitch(true)),
	simple("turn_off_kill_switch", "Turn off the kill switch",
		"Turn off an account's kill switch. If its exit node cannot be used, its proxies then connect directly. If the account runs, it restarts once, and its connections end.",
		Risky, protocol.MethodAccountOptions, killSwitch(false)),
	action("set_kill_switch_exceptions", "Set what may go around the exit node",
		"Turn on or off what an account's kill switch lets go around the exit node. Only what is named changes. "+
			"If something changes and the account runs, it restarts once, and its connections end.",
		Risky, protocol.MethodAccountOptions, mcpInput(nil, map[string]mcpProperty{
			"public_names":   mcpBool("Look up public names directly if the exit node finds none."),
			"cgnat_networks": mcpBool("Connect directly to other networks in 100.64.0.0/10."),
			"search_domains": mcpBool("Try names also with this computer's search domains."),
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			now, c := p.account.Options, chosen{q: q, p: p}
			p.params = protocol.OptionsParams{
				ID:               p.account.ID,
				KillSwitchDNS:    c.take("public_names", "kill_dns", now.KillSwitchDNS),
				KillSwitchCGNAT:  c.take("cgnat_networks", "kill_cgnat", now.KillSwitchCGNAT),
				KillSwitchSearch: c.take("search_domains", "kill_search", now.KillSwitchSearch),
			}
			return c.end()
		}),
	action("set_network_options", "Set how an account uses its network",
		"Change settings of a running account that can change which way its traffic takes. Only what is named changes.",
		Risky, protocol.MethodAccountPrefs, mcpInput(nil, map[string]mcpProperty{
			"use_subnets":     mcpBool("Reach the subnets behind other devices. Their traffic then does not go through the exit node."),
			"local_network":   mcpBool("With the kill switch: reach local networks directly while the exit node has no route."),
			"use_tailnet_dns": mcpBool("100.100.100.100 asks the DNS servers of the network. The proxies do not depend on it."),
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			now, err := q.running(p.account)
			if err != nil {
				return err
			}
			c := chosen{q: q, p: p}
			params := protocol.PrefsParams{
				ID:           p.account.ID,
				AcceptRoutes: c.take("use_subnets", "use_subnets", now.AcceptRoutes),
				ExitNodeLAN:  c.take("local_network", "exit_node_lan", now.ExitNodeLAN),
			}
			if use := c.take("use_tailnet_dns", "tailnet_dns", !now.TailnetDNSOff); use != nil {
				off := !*use
				params.TailnetDNSOff = &off
			}
			p.params = params
			return c.end()
		}),

	simple("block_incoming", "Block incoming connections",
		"Make a running account refuse connections that other devices of its network open to this computer.",
		Normal, protocol.MethodAccountPrefs, incoming(true)),
	simple("allow_incoming", "Allow incoming connections",
		"Let the devices of an account's network connect to this computer again, as far as its rules allow. What it shares is then reachable again. get_exposure shows that.",
		Risky, protocol.MethodAccountPrefs, incoming(false)),
	simple("close_proxies_to_tailnet", "Close the proxies to the network",
		"Close both proxies of an account to the other devices of its network. Programs on this computer can still use them.",
		Normal, protocol.MethodAccountSettings, func(_ *mcpQuery, p *mcpPlan) error {
			now, err := settings(p)
			if err != nil {
				return err
			}
			off := false
			p.params = protocol.SettingsParams{ID: p.account.ID, OpenSocks: &off, OpenHTTP: &off}
			p.already = !now.OpenSocks && !now.OpenHTTP
			return nil
		}),
	action("open_proxies_to_tailnet", "Open a proxy to the network",
		"Let the other devices of an account's network use its proxies. Without a proxy password, all of them can. Only what is named changes, and nothing is closed.",
		Risky, protocol.MethodAccountSettings, mcpInput(nil, map[string]mcpProperty{
			"socks5": mcpBool("true opens the SOCKS5 proxy."),
			"http":   mcpBool("true opens the HTTP proxy."),
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			now, err := settings(p)
			if err != nil {
				return err
			}
			for _, arg := range []string{"socks5", "http"} {
				if on, ok := q.args[arg].(bool); ok && !on {
					return &failure{Code: "invalid_arguments", Message: "This tool only opens. To close, use close_proxies_to_tailnet. Nothing was done."}
				}
			}
			c := chosen{q: q, p: p}
			p.params = protocol.SettingsParams{
				ID: p.account.ID, OpenSocks: c.take("socks5", "open_socks", now.OpenSocks), OpenHTTP: c.take("http", "open_http", now.OpenHTTP),
			}
			p.add("proxy_password", yesNo(p.account.Options.ProxyAuth))
			return c.end()
		}),
	simple("close_other_ports", "Close this computer's other ports to the network",
		"Close the other ports of this computer to the devices of an account's network, except those that the user keeps open. Connections that are open stay.",
		Normal, protocol.MethodAccountSettings, strict(true)),
	simple("open_other_ports", "Open this computer's other ports to the network",
		"Let the devices of an account's network reach the programs of this computer that listen on other ports, as far as its rules allow. The ports of TailSocks stay closed.",
		Risky, protocol.MethodAccountSettings, strict(false)),

	action("set_proxy_ports", "Change the ports of the proxies",
		"Change the ports of an account's proxies on this computer. Programs that use the old ones lose their proxy, and may connect directly. "+
			"If the account runs, it restarts once. Only what is named changes.",
		Risky, protocol.MethodAccountPorts, mcpInput(nil, map[string]mcpProperty{
			"socks5": {Type: "integer", Description: "The port of the SOCKS5 proxy.", Minimum: new(1024), Maximum: new(65535)},
			"http":   {Type: "integer", Description: "The port of the HTTP proxy.", Minimum: new(1024), Maximum: new(65535)},
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			params := protocol.PortsParams{ID: p.account.ID}
			p.add("ports_before", p.account.SocksAddr+", "+p.account.HTTPAddr)
			for arg, port := range map[string]**int{"socks5": &params.Socks, "http": &params.HTTP} {
				if n, ok := q.args[arg].(int); ok {
					*port = &n
				}
			}
			if params.Socks == nil && params.HTTP == nil {
				return &failure{Code: "invalid_arguments", Message: "Name at least one port. Nothing was done."}
			}
			if params.Socks != nil {
				p.add("socks_port", strconv.Itoa(*params.Socks))
			}
			if params.HTTP != nil {
				p.add("http_port", strconv.Itoa(*params.HTTP))
			}
			p.params = params
			return nil
		}),
	action("set_dns_servers", "Set the DNS servers",
		"Set the DNS servers that an account's tailscaled uses for itself and as a backup. They see the names that they are asked for. "+
			"If the account runs, it restarts once, and its connections end.",
		Risky, protocol.MethodAccountControl, mcpInput([]string{"servers"}, map[string]mcpProperty{
			"servers": {Type: "string", Description: "IP addresses with commas between them, or \"default\" for the default ones."},
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			// The layer reads them in the same way, so the question has
			// exactly what it will use, and nothing twice.
			servers, err := account.ParseDNSServers(q.args.text("servers"))
			switch {
			case q.args.text("servers") == "default":
				servers = ""
			case err != nil:
				return &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was done."}
			case servers == "":
				return &failure{Code: "invalid_arguments", Message: "Name at least one DNS server, or \"default\". Nothing was done."}
			case strings.Count(servers, ",") >= mcpMaxServers:
				return &failure{Code: "invalid_arguments", Message: fmt.Sprintf(
					"These are more than %d DNS servers. Only the user can set so many, in TailSocks. Nothing was done.", mcpMaxServers)}
			}
			p.params = protocol.ControlParams{ID: p.account.ID, DNSServers: &servers}
			p.already = p.account.Options.DNSServers == servers
			p.add("dns_before", p.account.Options.DNSServers)
			p.add("dns_servers", servers)
			return nil
		}),
	simple("save_received_files", "Save received files",
		"Try at once to save the files that an account has received with Taildrop and that wait, in the folder that the user chose. It does not show or open them.",
		Normal, protocol.MethodTaildropSave, func(_ *mcpQuery, p *mcpPlan) error {
			p.params = protocol.AccountParams{ID: p.account.ID}
			return nil
		}),
	outside(action("send_file", "Send a file",
		"Send one file of this computer to another device of an account's network with Taildrop. "+
			"The file leaves this computer and goes to that device. It puts the file into the queue, and list_file_transfers shows how it goes.",
		Risky, protocol.MethodTaildropSend, mcpInput([]string{"device", "path"}, map[string]mcpProperty{
			"device": mcpDeviceArg["device"],
			"path":   {Type: "string", Description: "Full path of the file on this computer."},
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			a, n, err := q.device()
			if err != nil {
				return err
			}
			if a.State != "Running" {
				return &failure{Code: "not_known_now", Message: fmt.Sprintf("The state of this account is %q, so it cannot send files now. Nothing was sent.", q.state(a))}
			}
			if why := supervisor.TaildropRefusal(n.Taildrop); why != "" {
				return &failure{Code: "not_possible_now", Message: fmt.Sprintf("%s cannot receive files: %s. Nothing was sent.", q.text.name(n.Name), why)}
			}
			path := q.args.text("path")
			fi, err := taildrop.Check(path)
			if err != nil {
				code := "failed"
				if !filepath.IsAbs(path) {
					code = "invalid_arguments"
				}
				return &failure{Code: code, Message: q.text.text(err.Error()) + ". Nothing was sent."}
			}
			p.params = protocol.TaildropSendParams{ID: p.account.ID, Node: n.ID, Files: []string{path}}
			p.add("path", path)
			p.add("file_size", strconv.FormatInt(fi.Size(), 10))
			p.add("device", n.Name)
			p.add("device_id", n.ID)
			p.show = showSendFile(n, path, fi.Size())
			return nil
		}), "result.device.name"),

	measure(action("ping_device", "Ping a device",
		"Send one ping to a device through an account's tailscaled, and show the way and the time of the answer. Exit nodes of Mullvad cannot answer.",
		Normal, protocol.MethodAccountPing, mcpInput([]string{"device"}, mcpDeviceArg, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			_, n, err := q.device()
			if err != nil {
				return err
			}
			p.params = protocol.DeviceParams{ID: p.account.ID, Node: n.ID}
			p.add("device", n.Name)
			p.add("device_id", n.ID)
			p.show = showPing
			return nil
		}), "result.problem"),
	measure(simple("check_network", "Check the network",
		"Make an account's tailscaled measure its network now: UDP, IPv4, IPv6, the NAT and the relays. It asks the relays and the router, as it does by itself from time to time.",
		Normal, protocol.MethodAccountNetcheck, func(_ *mcpQuery, p *mcpPlan) error {
			p.params = protocol.AccountParams{ID: p.account.ID}
			p.show = showNetcheck
			return nil
		}), "result.nearest_relays[].name"),
	// It changes nothing. But the name goes to DNS servers, so whoever makes
	// an agent look up the right name can send something out with it.
	measure(action("look_up_name", "Look up a name",
		"Look up a DNS name like a program that asks 100.100.100.100. The DNS servers see the name. "+
			"If servers outside of a protected exit node could see it, this is refused, and only the user can do it in TailSocks.",
		Risky, protocol.MethodAccountDNSQuery, mcpInput([]string{"name"}, map[string]mcpProperty{
			"name": {Type: "string", Description: "The full DNS name."},
			"type": {Type: "string", Description: "The type of the records.", Enum: protocol.DNSTypes, Default: "A"},
		}, mcpAccountArg), func(q *mcpQuery, p *mcpPlan) error {
			name, kind := q.args.text("name"), q.args.text("type")
			// The layer checks it in the same way, but only after the question.
			_, err := supervisor.ParseDNSQuestion(name, kind)
			if err == nil && strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
				err = errors.New("a name has no spaces or control characters")
			}
			if err != nil {
				return &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was sent."}
			}
			p.params = protocol.DNSQueryParams{ID: p.account.ID, Name: name, Type: kind} // never with Accept
			p.add("dns_name", name)
			p.add("dns_type", kind)
			p.show = showDNS
			return nil
		}), "result.records[].value"),
}

func strict(on bool) func(q *mcpQuery, p *mcpPlan) error {
	return func(_ *mcpQuery, p *mcpPlan) error {
		now, err := settings(p)
		if err != nil {
			return err
		}
		p.params = protocol.SettingsParams{ID: p.account.ID, Strict: &on}
		p.already = now.Strict == on
		return nil
	}
}

func outside(t mcpTool, untrusted ...string) mcpTool {
	t.outside, t.untrusted = true, untrusted
	return t
}

func measure(t mcpTool, untrusted ...string) mcpTool {
	plan := t.plan
	t = outside(t, untrusted...)
	t.plan = func(q *mcpQuery) (*mcpPlan, error) {
		p, err := plan(q)
		if err == nil {
			p.measures = true
		}
		return p, err
	}
	return t
}

func showSendFile(n protocol.Node, path string, size int64) func(*mcpQuery, json.RawMessage) (any, error) {
	return func(q *mcpQuery, answer json.RawMessage) (any, error) {
		var res protocol.TaildropSendResult
		if err := json.Unmarshal(answer, &res); err != nil {
			return nil, err
		}
		sendID := ""
		if len(res.Sends) > 0 {
			sendID = q.text.name(res.Sends[0])
		}
		q.leave("The file is in the queue and will be read when it is sent. list_file_transfers shows how it goes.")
		return struct {
			SendID string `json:"send_id,omitempty"`
			Device mcpRef `json:"device"`
			File   string `json:"file"`
			Size   int64  `json:"size_bytes"`
			State  string `json:"state"`
		}{sendID, q.ref(n.ID, n.Name), q.text.name(filepath.Base(path)), size, protocol.SendQueued}, nil
	}
}

func showPing(q *mcpQuery, answer json.RawMessage) (any, error) {
	var ping protocol.Ping
	if err := json.Unmarshal(answer, &ping); err != nil {
		return nil, err
	}
	// The address may be a public one, so it is left out, as in
	// get_device_path.
	return struct {
		Status  string  `json:"status"`
		Path    string  `json:"path,omitempty"`
		Latency float64 `json:"latency_ms,omitempty"`
		Problem string  `json:"problem,omitempty"`
	}{q.text.name(ping.Status), q.text.name(ping.Path), ping.LatencyMS, q.text.text(ping.Error)}, nil
}

func showNetcheck(q *mcpQuery, answer json.RawMessage) (any, error) {
	var n protocol.Netcheck
	if err := json.Unmarshal(answer, &n); err != nil {
		return nil, err
	}
	type relay struct {
		Code    string   `json:"code"`
		Name    string   `json:"name"`
		Latency *float64 `json:"latency_ms"` // null if it was not measured
		Home    bool     `json:"home,omitempty"`
	}
	r := struct {
		Status  string  `json:"status"`
		UDP     *bool   `json:"udp"` // null is not known, as in the others
		IPv4    *bool   `json:"ipv4"`
		IPv6    *bool   `json:"ipv6"`
		HardNAT *bool   `json:"hard_nat"`
		Mapping string  `json:"port_mapping,omitempty"`
		Relays  []relay `json:"nearest_relays"`
	}{q.text.name(n.Status), n.UDP, n.IPv4, n.IPv6, n.HardNAT, q.text.name(n.PortMapping), []relay{}}
	for _, d := range n.Relays[:min(len(n.Relays), 5)] {
		r.Relays = append(r.Relays, relay{q.text.name(d.Code), q.text.name(d.Name), d.LatencyMS, d.Home})
	}
	q.leave("This computer's public addresses are private. The user can see them in TailSocks.")
	return r, nil
}

func showDNS(q *mcpQuery, answer json.RawMessage) (any, error) {
	var d protocol.DNSAnswer
	if err := json.Unmarshal(answer, &d); err != nil {
		return nil, err
	}
	if len(d.Ask) > 0 {
		return nil, &failure{Code: "user_must_ask", Message: "Nothing was sent. DNS servers outside of a protected exit node could see this name. Only the user can decide about that, in TailSocks."}
	}
	type record struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	}
	r := struct {
		Code    string   `json:"code"`
		Records []record `json:"records"`
	}{q.text.name(d.Code), []record{}}
	for _, v := range d.Records[:min(len(d.Records), 50)] {
		r.Records = append(r.Records, record{q.text.name(v.Type), q.text.text(v.Value)})
	}
	if more := len(d.Records) - len(r.Records); more > 0 || d.Cut {
		q.leave("Not all records are shown.")
	}
	return r, nil
}

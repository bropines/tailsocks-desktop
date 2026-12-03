package agents

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// The tools of slice 3 that do something: Serve and Funnel, Taildrive,
// TailCat, the options of this device as a node, and the networks that the
// kill switch lets pass. All are Risky. Each looks first (a plan of the layer
// that changes nothing), shows exactly what the layer says it would do, and
// then makes the one call that the user has agreed to. The keys of the details
// have their words in screens/agents/question.rs.

// userMustDo is for what only the user may agree to, in TailSocks.
func userMustDo(what string) *failure {
	return &failure{Code: "user_must_ask", Message: what + " Only the user can decide about that, in TailSocks. Nothing was done."}
}

// checkRisks refuses a plan with a risk beyond those a question covers; its text names
// them. Anything else (a target on another computer, one behind a proxy, a
// replaced entry, a Service) is left to the user.
func checkRisks(risks []string, allowed ...string) error {
	for _, r := range risks {
		if !slices.Contains(allowed, r) {
			return userMustDo("The plan of the layer has a risk that this tool does not cover (" + r + ").")
		}
	}
	return nil
}

func addresses(list []protocol.ServeEntry) string {
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.Address
	}
	return strings.Join(out, ", ")
}

// servePlan asks the layer what a change would do. It changes nothing.
func (q *mcpQuery) servePlan(p *mcpPlan, change protocol.ServeChange) (protocol.ServePlan, error) {
	var plan protocol.ServePlan
	err := q.call(protocol.MethodAccountServePlan, change, &plan)
	if err == nil {
		p.extra = plan
		// What is accepted is exactly what the plan names, never more. The
		// risks were checked before, see checkRisks.
		p.params = protocol.ServeApplyParams{Change: change, ETag: plan.ETag, Accept: plan.Risks}
	}
	return plan, err
}

var mcpServeActions = []mcpTool{
	{
		Name: "set_serve", Title: "Share a local web server with Serve",
		Description: "Add or remove one Serve entry of an account: a local web server (or TCP port) becomes reachable for the devices of its tailnet, as far as its rules allow. " +
			"It never uses Funnel, so nothing opens to the internet. Targets that are not on this computer or go through a proxy, and entries that replace others, are refused: only the user can do those. " +
			"To change an entry, remove it and add it again. get_serve shows what exists.",
		Input: mcpInput([]string{"port"}, map[string]mcpProperty{
			"action": {Type: "string", Description: "\"add\" or \"remove\".", Enum: []string{"add", "remove"}, Default: "add"},
			"port":   {Type: "integer", Description: "The port of this device's Serve entry (for example 443, 8443 or 10000).", Minimum: new(1), Maximum: new(65535)},
			"listen": {Type: "string", Description: "For add: how it listens.", Enum: []string{protocol.ServeHTTPS, protocol.ServeHTTP, protocol.ServeTCP, protocol.ServeTLS}, Default: protocol.ServeHTTPS},
			"target": {Type: "string", Description: "For add: what it leads to on this computer, like 3000, localhost:3000 or http://localhost:3000/app."},
			"path":   {Type: "string", Description: "The URL path of the entry, like /app. Empty is /."},
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodAccountServePlan, protocol.MethodAccountServeApply},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodAccountServeApply
			change := protocol.ServeChange{ID: p.account.ID, Action: q.args.text("action"), Port: uint16(q.args.number("port")), Path: q.args.text("path")}
			if change.Action == protocol.ServeAdd {
				change.Listen, change.Target = q.args.text("listen"), q.args.text("target")
				if change.Target == "" {
					return nil, &failure{Code: "invalid_arguments", Message: "Name the target. Nothing was done."}
				}
			}
			plan, err := q.servePlan(p, change)
			if err != nil {
				return nil, err
			}
			if err := checkRisks(plan.Risks, protocol.ServeRiskTailnet, protocol.ServeRiskCertificate); err != nil {
				return nil, err
			}
			if change.Action == protocol.ServeAdd {
				p.add("serve_target", change.Target)
				p.add("serve_opens", addresses(plan.Opens))
			} else {
				p.add("serve_closes", addresses(plan.Closes))
			}
			p.already = len(plan.Opens) == 0 && len(plan.Closes) == 0
			return p, nil
		},
	},
	{
		Name: "set_funnel", Title: "Turn Funnel on or off for one port",
		Description: "Turn Funnel on or off for all Serve entries of one port of an account. Funnel opens those entries to the whole internet: anybody, not only your tailnet. " +
			"The user is asked, and the question names the port and every entry. get_serve shows the entries and the ports that the network allows.",
		Input: mcpInput([]string{"port", "on"}, map[string]mcpProperty{
			"port": {Type: "integer", Description: "The port of the existing Serve entries.", Minimum: new(1), Maximum: new(65535)},
			"on":   mcpBool("true opens them to the internet, false closes that again."),
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodAccountServePlan, protocol.MethodAccountServeApply},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodAccountServeApply
			on, _ := q.args["on"].(bool)
			port := uint16(q.args.number("port"))
			change := protocol.ServeChange{ID: p.account.ID, Action: protocol.ServeFunnelOff, Port: port}
			if on {
				change.Action = protocol.ServeFunnelOn
			}
			plan, err := q.servePlan(p, change)
			if err != nil {
				return nil, err
			}
			if err := checkRisks(plan.Risks, protocol.ServeRiskTailnet, protocol.ServeRiskInternet, protocol.ServeRiskCertificate); err != nil {
				return nil, err
			}
			p.add("funnel", yesNo(on))
			var ports []string
			for _, e := range append(slices.Clone(plan.Opens), plan.Closes...) {
				if s := strconv.Itoa(int(e.Port)); !slices.Contains(ports, s) {
					ports = append(ports, s)
				}
			}
			if len(ports) == 0 {
				ports = []string{strconv.Itoa(int(port))}
			}
			p.add("funnel_ports", strings.Join(ports, ", "))
			if on {
				p.add("serve_opens", addresses(plan.Opens))
			} else {
				p.add("serve_closes", addresses(plan.Closes))
			}
			p.already = len(plan.Opens) == 0 && len(plan.Closes) == 0
			return p, nil
		},
	},
}

func (q *mcpQuery) driveShares(a protocol.Account) (protocol.DriveShares, error) {
	var ds protocol.DriveShares
	if err := q.call(protocol.MethodDriveShares, protocol.AccountParams{ID: a.ID}, &ds); err != nil {
		return ds, err
	}
	if !ds.Known {
		return ds, &failure{Code: "not_known_now", Message: "Which folders this computer shares is not known now, so nothing was done."}
	}
	return ds, nil
}

var mcpDriveActions = []mcpTool{
	{
		Name: "share_folder", Title: "Share a folder with Taildrive",
		Description: "Share one folder of this computer with the devices of an account's tailnet with Taildrive, and turn sharing on if it is off. " +
			"Network rules decide who may read or change files. The home folder, system folders and the data folder of TailSocks are refused. The question shows every folder that becomes reachable.",
		Input: mcpInput([]string{"name", "folder"}, map[string]mcpProperty{
			"name":   {Type: "string", Description: "The share's name: a to z, digits, spaces, \"_\", \"(\" and \")\"."},
			"folder": {Type: "string", Description: "Full path of the folder on this computer."},
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodDriveSharePlan, protocol.MethodDriveShareApply},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodDriveShareApply
			folder := q.args.text("folder")
			if !filepath.IsAbs(folder) {
				return nil, &failure{Code: "invalid_arguments", Message: "The folder must be a full path. Nothing was done."}
			}
			change := protocol.DriveShareChange{ID: p.account.ID, Action: protocol.DriveShareAdd, Name: q.args.text("name"), Folder: folder}
			var plan protocol.DriveSharePlan
			if err := q.call(protocol.MethodDriveSharePlan, change, &plan); err != nil {
				return nil, err
			}
			var opens []string
			for _, o := range plan.Opens {
				if o.Home || o.System || o.Data || o.State == protocol.DriveShareOurs {
					return nil, userMustDo("This would share the home folder, a system folder or the data folder of TailSocks.")
				}
				path := o.Path
				if o.Real != "" {
					path += " (" + o.Real + ")"
				}
				opens = append(opens, o.Name+": "+path)
			}
			if len(opens) == 0 {
				return nil, &failure{Code: "not_possible_now", Message: "The layer says that nothing would be shared. Nothing was done."}
			}
			p.extra = plan
			p.params = protocol.DriveShareApplyParams{Change: change, Token: plan.Token}
			p.add("drive_name", plan.Name)
			p.add("drive_folder", strings.Join(opens, "; "))
			return p, nil
		},
	},
	{
		Name: "unshare_folder", Title: "Stop sharing a folder with Taildrive",
		Description: "Stop sharing one folder with Taildrive, by its share name. The folder itself stays as it is. list_taildrive shows the shares.",
		Input: mcpInput([]string{"name"}, map[string]mcpProperty{
			"name": {Type: "string", Description: "The share's name, from list_taildrive."},
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodDriveShares, protocol.MethodDriveShareApply},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodDriveShareApply
			ds, err := q.driveShares(p.account)
			if err != nil {
				return nil, err
			}
			name := strings.ToLower(strings.TrimSpace(q.args.text("name")))
			at := slices.IndexFunc(ds.Shares, func(s protocol.DriveShare) bool { return s.Name == name })
			p.already = at < 0
			p.params = protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{ID: p.account.ID, Action: protocol.DriveShareRemove, Name: name}}
			p.add("drive_name", name)
			if at >= 0 {
				p.add("drive_folder", ds.Shares[at].Path)
			}
			return p, nil
		},
	},
}

// tunnel finds the TailCat tunnel that the call names, by ID or exact name.
func (q *mcpQuery) tunnel() (protocol.TailcatTunnel, error) {
	if err := q.all(); err != nil {
		return protocol.TailcatTunnel{}, err
	}
	tc := q.host.Tailcat()
	if tc == nil {
		return protocol.TailcatTunnel{}, &failure{Code: "not_known_now", Message: "TailCat tunnels are not known now. Nothing was done."}
	}
	name := q.args.text("tunnel")
	var same []protocol.TailcatTunnel
	for _, t := range tc.Tunnels {
		if t.ID == name {
			same = []protocol.TailcatTunnel{t}
			break
		}
		if t.Name == name {
			same = append(same, t)
		}
	}
	if len(same) == 1 {
		return same[0], nil
	}
	f := &failure{Code: "unknown_tunnel", Message: "There is no TailCat tunnel with this ID or name. Use an ID of list_tailcat. Nothing was done."}
	if len(same) > 1 {
		f = &failure{Code: "ambiguous_tunnel", Message: "Several TailCat tunnels have this name. Use an ID of list_tailcat. Nothing was done."}
	}
	return protocol.TailcatTunnel{}, f
}

var mcpTunnelArg = map[string]mcpProperty{
	"tunnel": {Type: "string", Description: "ID or exact name of the tunnel, from list_tailcat."},
}

// tunnelRuns are the states in which a process of the tunnel is there, or comes.
func tunnelRuns(state string) bool {
	return slices.Contains([]string{protocol.TailcatStarting, protocol.TailcatConnected, protocol.TailcatNoAnswer, protocol.TailcatServing, protocol.TailcatWaiting}, state)
}

var mcpTailcatActions = []mcpTool{
	{
		Name: "start_tailcat", Title: "Start a TailCat tunnel",
		Description: "Start one TailCat tunnel. TailCat tunnels belong to no account: they bypass every exit node and kill switch. " +
			"The user may have stopped it on purpose, so only do this if they want it now. The question shows what it forwards or serves, for whom, and what is not protected. Addresses and keys are never shown.",
		Input: mcpInput([]string{"tunnel"}, mcpTunnelArg),
		Class: Risky, calls: []string{protocol.MethodTailcatAsk, protocol.MethodTailcatStart},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			t, err := q.tunnel()
			if err != nil {
				return nil, err
			}
			p := &mcpPlan{turn: "tailcat:", method: protocol.MethodTailcatStart}
			if tunnelRuns(t.State) {
				p.already = true
				return p, nil
			}
			var plan protocol.TailcatPlan
			if err := q.call(protocol.MethodTailcatAsk, protocol.TailcatParams{ID: t.ID}, &plan); err != nil {
				return nil, err
			}
			p.extra = plan
			p.params = protocol.TailcatStartParams{ID: t.ID, Token: plan.Token}
			p.add("tailcat_name", plan.Name)
			var forwards []string
			for _, f := range plan.Forwards {
				forwards = append(forwards, f.From+" -> "+f.To)
			}
			if plan.Socks != "" {
				forwards = append(forwards, "SOCKS5 "+plan.Socks)
			}
			if len(forwards) > 0 {
				p.add("tailcat_forwards", strings.Join(forwards, "; "))
			}
			if targets := append(slices.Clone(plan.Targets), plan.UDPTargets...); len(targets) > 0 {
				p.add("tailcat_targets", strings.Join(targets, ", "))
			}
			if plan.Access != "" {
				p.add("tailcat_access", plan.Access)
			}
			if plan.Insecure {
				p.add("tailcat_insecure", "on")
			}
			if len(plan.Protected) > 0 {
				p.add("tailcat_protected", strings.Join(plan.Protected, ", "))
			}
			return p, nil
		},
	},
	{
		Name: "stop_tailcat", Title: "Stop a TailCat tunnel",
		Description: "Stop one TailCat tunnel. It stays stopped until somebody starts it. Programs that use its ports lose it.",
		Input:       mcpInput([]string{"tunnel"}, mcpTunnelArg),
		Class:       Risky, calls: []string{protocol.MethodTailcatStop},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			t, err := q.tunnel()
			if err != nil {
				return nil, err
			}
			p := &mcpPlan{turn: "tailcat:", method: protocol.MethodTailcatStop, params: protocol.TailcatParams{ID: t.ID}}
			p.already = t.State == protocol.TailcatStopped
			p.add("tailcat_name", t.Name)
			return p, nil
		},
	},
}

// sameItems says whether two lists have the same entries, in any order.
func sameItems(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// noneIsEmpty: "none" stands for an empty list, because an empty argument is
// the same as a missing one.
func noneIsEmpty(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "none") {
		return ""
	}
	return s
}

var mcpNodeActions = []mcpTool{
	{
		Name: "set_node_options", Title: "Set what this device offers to its tailnet",
		Description: "Change what one account offers as a device to its tailnet: being an exit node, subnet routes, an app connector, tags, a peer relay port, posture checking, and Tailscale SSH. " +
			"Only what is named changes. routes and tags replace the whole list (\"none\" empties it). The tailnet's admin decides what is approved. get_node_options shows the state.",
		Input: mcpInput(nil, map[string]mcpProperty{
			"exit_node":     mcpBool("Offer this device as an exit node: other devices' internet traffic then leaves from this computer."),
			"routes":        {Type: "string", Description: "Subnets of this computer's networks to offer, like 192.168.1.0/24, with commas, or \"none\"."},
			"tags":          {Type: "string", Description: "Tags this device asks for, like tag:server, with commas, or \"none\"."},
			"app_connector": mcpBool("Act as an app connector."),
			"relay":         {Type: "string", Description: "A UDP port for a peer relay, \"0\" for any free one, or \"none\" for no relay."},
			"posture":       mcpBool("Let the control server ask for the serial number and MAC addresses of this computer."),
			"ssh":           mcpBool("Turn Tailscale SSH on or off. On only works while the account is connected."),
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodNodeOptions, protocol.MethodSetNodeOptions},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodSetNodeOptions
			var now protocol.NodeOptions
			if err := q.call(protocol.MethodNodeOptions, protocol.AccountParams{ID: p.account.ID}, &now); err != nil {
				return nil, err
			}
			params := protocol.NodeOptionsParams{ID: p.account.ID}
			some, changes := false, false
			flag := func(arg, key string, now bool) *bool {
				on, ok := q.args[arg].(bool)
				if !ok {
					return nil
				}
				some = true
				if on == now {
					return nil
				}
				changes = true
				p.add(key, yesNo(on))
				return &on
			}
			list := func(arg, key string, parse func(string) ([]string, error), now []string) (*string, error) {
				text, ok := q.args[arg].(string)
				if !ok {
					return nil, nil
				}
				some = true
				items, err := parse(noneIsEmpty(text))
				if err != nil {
					return nil, &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was done."}
				}
				if sameItems(items, now) {
					return nil, nil
				}
				changes = true
				joined := strings.Join(items, ",")
				p.add(key, joined)
				return &joined, nil
			}
			params.ExitNode = flag("exit_node", "node_exit_node", now.ExitNode)
			if params.Routes, err = list("routes", "node_routes", supervisor.ParseNodeRoutes, now.Routes); err != nil {
				return nil, err
			}
			if params.Tags, err = list("tags", "node_tags", supervisor.ParseNodeTags, now.Tags); err != nil {
				return nil, err
			}
			params.AppConnector = flag("app_connector", "node_app_connector", now.AppConnector)
			if text, ok := q.args["relay"].(string); ok {
				some = true
				port, err := supervisor.ParseNodeRelay(noneIsEmpty(text))
				if err != nil {
					return nil, &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was done."}
				}
				was := ""
				if now.Relay != nil {
					was = strconv.Itoa(int(*now.Relay))
				}
				if port != was {
					changes = true
					params.Relay = &port
					p.add("node_relay", port)
				}
			}
			params.Posture = flag("posture", "node_posture", now.Posture)
			params.SSH = flag("ssh", "node_ssh", now.SSH)
			if !some {
				return nil, &failure{Code: "invalid_arguments", Message: "Name at least one thing to change. Nothing was done."}
			}
			if err := supervisor.CheckNodeOptions(params); err != nil && changes {
				return nil, &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was done."}
			}
			p.params, p.already = params, !changes
			if !now.Known {
				q.leave("The current state is not fully known (no network map yet), so what is already so may not be seen.")
			}
			return p, nil
		},
	},
	{
		Name: "set_allowed_networks", Title: "Set the networks that go around the exit node",
		Description: "Replace the list of networks that an account's kill switch lets go directly, past a selected exit node. Traffic to them does not go through the exit node. " +
			"If the account runs, it restarts once, and its connections end. get_allowed_networks shows the list and the networks of other VPNs.",
		Input: mcpInput([]string{"networks"}, map[string]mcpProperty{
			"networks": {Type: "string", Description: "Networks like 10.0.0.0/8 or 192.168.1.5 with commas, or \"none\" for none. It replaces the whole list."},
		}, mcpAccountArg),
		Class: Risky, calls: []string{protocol.MethodAccountAllow},
		untrusted: []string{"result.exit_node.name"},
		plan: func(q *mcpQuery) (*mcpPlan, error) {
			p, err := q.onAccount()
			if err != nil {
				return nil, err
			}
			p.method = protocol.MethodAccountAllow
			// The layer reads them in the same way, so the question has exactly
			// what it will use.
			list, err := account.ParseNetworks(noneIsEmpty(q.args.text("networks")))
			if err != nil {
				return nil, &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + ". Nothing was done."}
			}
			if strings.Count(list, ",") >= 20 {
				return nil, &failure{Code: "invalid_arguments", Message: fmt.Sprintf("These are more than %d networks. Only the user can set so many, in TailSocks. Nothing was done.", 20)}
			}
			p.params = protocol.AllowParams{ID: p.account.ID, Networks: list}
			p.already = p.account.Options.KillSwitchAllow == list
			p.add("networks_before", p.account.Options.KillSwitchAllow)
			p.add("networks", list)
			return p, nil
		},
	},
}

var mcpMoreActions = slices.Concat(mcpServeActions, mcpDriveActions, mcpTailcatActions, mcpNodeActions)

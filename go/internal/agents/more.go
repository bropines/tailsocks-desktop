package agents

import (
	"errors"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// More tools that only read, with the same rules as in read.go. Addresses, paths and
// targets of what is shared are never shown: a path can be a secret. Neither
// are keys, also public ones, nor which networks are offered.

var mcpMoreTools = []mcpTool{{
	Name: "get_live_state", Title: "Get an account's live state",
	Description: "Get what one account does right now, next to what the user wants: whether it runs and since when, its home relay, how many devices it reaches in which way, and the traffic. " +
		"Use it if an account is off although it should run. Its warnings are in get_health.",
	Input:     mcpInput(nil, mcpAccountArg),
	untrusted: []string{"result.network.home_relay", "result.network_problem"},
	Class:     Read, calls: []string{protocol.MethodAccountLive},
	run: (*mcpQuery).live,
}, {
	Name: "get_exposure", Title: "Get what an account makes reachable",
	Description: "Get what one account makes reachable on this computer, and for whom: Serve and Funnel, open proxies and ports, and what it offers as a device. " +
		"null and unknown do not mean off. It shows no addresses, paths or targets, and changes nothing.",
	Input:     mcpInput(nil, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.serve_problem", "result.device_problem", "result.shared[].service", "result.device.more[]"},
	Class:     Read, calls: []string{protocol.MethodAccountExposure},
	run: (*mcpQuery).exposure,
}, {
	Name: "get_tailnet_lock", Title: "Get the Tailnet Lock",
	Description: "Get one account's Tailnet Lock: whether signatures are checked, whether this device is signed and can sign, and which devices are locked out. " +
		"Use it if a device cannot be reached by anybody. It shows no keys and cannot sign.",
	Input:     mcpInput(nil, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.locked_out[].name"},
	Class:     Read, calls: []string{protocol.MethodAccountLock},
	run: (*mcpQuery).lock,
}, {
	Name: "get_serve", Title: "Get Serve and Funnel",
	Description: "Get one account's Serve and Funnel configuration: device hostname, HTTPS availability, Funnel allowed ports or block reason, entries, paused entries, and hosted Services. " +
		"null and unknown do not mean off. It changes nothing.",
	Input: mcpInput(nil, mcpAccountArg, mcpPageArgs),
	untrusted: []string{
		"result.problem", "result.serve.host", "result.serve.paused_problem",
		"result.serve.paused[].target", "result.serve.paused[].path", "result.serve.paused[].service",
		"result.serve.services.list[].name", "result.serve.services.list[].host",
		"result.entries[].host", "result.entries[].path", "result.entries[].target", "result.entries[].service", "result.entries[].cert",
	},
	Class: Read, calls: []string{protocol.MethodAccountExposure},
	run: (*mcpQuery).serve,
}, {
	Name: "list_taildrive", Title: "List Taildrive folders",
	Description: "List folders shared by this computer (own) and folders shared by other devices in one account's tailnet (others). " +
		"When path is given, it lists entries inside that remote folder (for example \"device/share\" or \"device/share/folder\").",
	Input: mcpInput(nil, map[string]mcpProperty{
		"scope":        {Type: "string", Description: "\"all\" (own and others), \"own\" (folders this computer shares), or \"others\" (remote devices/folders).", Enum: []string{"all", "own", "others"}, Default: "all"},
		"path":         {Type: "string", Description: "Remote Taildrive path separated by \"/\", such as \"device\" or \"device/share/folder\". Implies others."},
		"after_name":   {Type: "string", Description: "Continue listing remote entries after this entry name (next_after_name from the previous answer)."},
		"after_folder": {Type: "boolean", Description: "Whether next_after_name was a folder."},
	}, mcpAccountArg, mcpPageArgs),
	untrusted: []string{
		"result.own.reason", "result.own.shares[].name", "result.own.shares[].reason",
		"result.own.shares[].access.problem", "result.own.shares[].access.devices[].name", "result.own.shares[].access.devices[].user",
		"result.others.reason", "result.others.entries[].name",
	},
	Class: Read, calls: []string{protocol.MethodDriveShares, protocol.MethodDriveList},
	run: (*mcpQuery).taildrive,
}, {
	Name: "list_tailcat", Title: "List TailCat tunnels",
	Description: "List TailCat tunnels and their states, forwards, targets and relays. TailCat tunnels belong to no account and bypass every exit node and kill switch. " +
		"Addresses, keys and pre-shared keys are never shown.",
	Input:     mcpInput(nil, mcpPageArgs),
	untrusted: []string{"result.problem", "result.tunnels[].name", "result.tunnels[].problem", "result.tunnels[].relays[]"},
	Class:     Read,
	run:       (*mcpQuery).tailcat,
}, {
	Name: "get_node_options", Title: "Get node options",
	Description: "Get what one account offers as a device to its tailnet: offering to be an exit node, offered subnets, app connector, tags, peer relay port, posture checking, and Tailscale SSH, plus server approval status.",
	Input:       mcpInput(nil, mcpAccountArg),
	untrusted:   []string{"result.tags_now[]", "result.offered_subnets[]", "result.subnets_waiting[]"},
	Class:       Read, calls: []string{protocol.MethodNodeOptions},
	run: (*mcpQuery).nodeOptions,
}, {
	Name: "get_allowed_networks", Title: "Get networks allowed past the kill switch",
	Description: "Get the networks that one account's kill switch allows directly past a selected exit node, and networks of other VPNs found on this computer.",
	Input:       mcpInput(nil, mcpAccountArg),
	untrusted:   []string{"result.found_error", "result.allowed[].tailnet[]", "result.found_from_other_vpns[].tailnet[]"},
	Class:       Read, calls: []string{protocol.MethodAccountNetworks},
	run: (*mcpQuery).allowedNetworks,
}, {
	Name: "get_login_proxy", Title: "Get login server proxy",
	Description: "Get how one account reaches its control server: configured proxy mode, proxy address without any password, whether a password is set, proxy currently in use, ignored environment proxies, ByeDPI, and DNS proxy flags. " +
		"Never shows any password.",
	Input:     mcpInput(nil, mcpAccountArg),
	untrusted: []string{"result.configured_proxy", "result.in_use", "result.ignored_environment_proxies[]"},
	Class:     Read,
	run:       (*mcpQuery).loginProxy,
}, {
	Name: "get_admin_profiles", Title: "List admin console profiles",
	Description: "List the admin console profiles: ID, name, kind, whether writable, and whether a credential is stored or approval is needed. " +
		"Never shows tokens, secrets, OAuth client IDs, or server addresses.",
	Input:     mcpInput(nil, mcpPageArgs),
	untrusted: []string{"result.profiles[].problem"},
	Class:     Read, calls: []string{protocol.MethodAdminProfiles},
	run: (*mcpQuery).adminProfiles,
}, {
	Name: "get_policy", Title: "Get tailnet ACL policy",
	Description: "Read the tailnet's ACL policy text and metadata from the control server for one admin console profile. " +
		"Secrets and keys in the policy text are redacted.",
	Input: mcpInput(nil, map[string]mcpProperty{
		"profile": {Type: "string", Description: "ID or exact name of the admin profile, from get_admin_profiles. Required if there are several."},
	}),
	untrusted: []string{"result.text"},
	Class:     Read, calls: []string{protocol.MethodAdminProfiles, protocol.MethodAdminPolicyRead},
	run: (*mcpQuery).adminPolicy,
}}

func (q *mcpQuery) live() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	var l protocol.Live
	if err := q.call(protocol.MethodAccountLive, protocol.AccountParams{ID: a.ID}, &l); err != nil {
		return nil, err
	}
	type network struct {
		Relay     string `json:"home_relay,omitempty"` // missing if none is chosen
		Direct    int    `json:"devices_reached_directly"`
		Relayed   int    `json:"devices_reached_through_a_relay"`
		PeerRelay int    `json:"devices_reached_through_another_device"`
		Unknown   int    `json:"devices_reached_in_an_unknown_way"`
		Received  int64  `json:"received_bytes"`
		Sent      int64  `json:"sent_bytes"`
	}
	r := struct {
		At      string `json:"at"`
		Wanted  bool   `json:"user_wants_it_to_run"`
		Process string `json:"process"`
		State   string `json:"tailscaled_state"` // unknown if it does not say
		Started string `json:"running_since,omitempty"`
		// Network is null if it is not known.
		Network *network `json:"network"`
		Problem string   `json:"network_problem,omitempty"`
	}{
		At: mcpTime(l.At), Wanted: l.Wanted, Process: q.text.name(l.Process), State: mcpUnknown,
		Started: mcpTime(l.Started), Problem: q.text.text(l.Problem),
	}
	if l.State != "" {
		r.State = q.text.name(l.State)
	}
	if n := l.Network; n != nil {
		r.Network = &network{q.text.name(n.Relay), n.Direct, n.Relayed, n.PeerRelay, n.Unknown, n.Rx, n.Tx}
	} else {
		q.leave("The ways to the devices and the traffic are not known now. That does not mean that there are none.")
	}
	return r, nil
}

// mcpShared is an entry of Serve.
type mcpShared struct {
	Port    uint16 `json:"port"`
	Listen  string `json:"listens_with"`
	Kind    string `json:"leads_to"` // what it is, and not where
	Service string `json:"service,omitempty"`
	// Who is nobody, the internet, the tailnet, or the tailnet if the host of
	// the Service is approved. The rules of the network also apply.
	Who      string `json:"who_can_reach_it"`
	OwnProxy bool   `json:"leads_to_a_proxy_of_tailsocks,omitempty"`
}

func mcpWho(e protocol.ServeEntry) string {
	switch {
	case e.Unused && e.Internet:
		return "nobody now, but Funnel is still on for this port"
	case e.Unused:
		return "nobody"
	case e.Internet:
		return "the internet"
	case e.Service != "" || e.Fixed == protocol.ServeService:
		return "the tailnet, if this host of the Service is approved"
	}
	return "the tailnet"
}

type mcpOffered struct {
	Blocked     bool     `json:"blocks_incoming_connections"`
	Subnets     int      `json:"offered_subnets"`             // only how many
	Waiting     int      `json:"subnets_that_are_not_active"` // of these
	ExitNode    bool     `json:"offers_to_be_an_exit_node"`
	ExitWaiting bool     `json:"exit_node_is_not_approved,omitempty"`
	SSH         bool     `json:"tailscale_ssh"`
	Taildrop    bool     `json:"network_allows_taildrop"`
	More        []string `json:"more,omitempty"`
}

type mcpPorts struct {
	// InForce is false if tailscaled may not follow these settings.
	InForce  bool `json:"in_force"`
	Socks    bool `json:"socks5_open_to_the_tailnet"`
	HTTP     bool `json:"http_proxy_open_to_the_tailnet"`
	Password bool `json:"proxies_need_password"`
	Strict   bool `json:"other_ports_closed_to_the_tailnet"`
	Except   int  `json:"ports_that_stay_open"` // only matters with the one above
}

func (q *mcpQuery) exposure() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	r := struct {
		// These three are null if they are not known, and Page is then missing.
		Shared        []mcpShared `json:"shared"`
		Page          *mcpPage    `json:"page,omitempty"`
		ServeComplete bool        `json:"shared_is_complete"`
		ServeProblem  string      `json:"serve_problem,omitempty"`
		Ports         *mcpPorts   `json:"proxies_and_ports"`
		Device        *mcpOffered `json:"device"`
		DeviceProblem string      `json:"device_problem,omitempty"`
	}{}
	if s := a.Settings; s != nil {
		r.Ports = &mcpPorts{
			InForce: a.Reach == nil, Socks: s.OpenSocks, HTTP: s.OpenHTTP, Password: a.Options.ProxyAuth,
			Strict: s.Strict, Except: portCount(s.OpenPorts),
		}
	}
	var e protocol.Exposure
	if err := q.call(protocol.MethodAccountExposure, protocol.AccountParams{ID: a.ID}, &e); err != nil {
		return nil, err
	}
	r.ServeProblem, r.DeviceProblem = q.text.text(e.ServeProblem), q.text.text(e.NodeProblem)
	if s := e.Serve; s != nil {
		r.ServeComplete = s.Fixed == ""
		if !r.ServeComplete {
			q.leave("tailscaled shares something that TailSocks does not understand, so more can be shared than is shown.")
		}
		shared, page := mcpEntries(q, s.Entries, func(e protocol.ServeEntry) mcpShared {
			return mcpShared{e.Port, q.text.name(e.Listen), q.text.name(e.Kind), q.text.name(e.Service), mcpWho(e), e.OwnProxy}
		})
		r.Shared, r.Page = shared, &page
	} else {
		q.leave("What is shared with Serve and Funnel is not known. That does not mean that there is nothing.")
	}
	if n := e.Node; n != nil {
		r.Device = &mcpOffered{
			Blocked: n.ShieldsUp, Subnets: len(n.Routes), Waiting: len(n.RoutesWaiting),
			ExitNode: n.ExitNode, ExitWaiting: n.ExitNodeWaiting, SSH: n.SSH, Taildrop: n.Taildrop,
		}
		if n.ShieldsUp {
			q.leave("Incoming connections are blocked now, so nobody reaches what is shown, except a peer relay. It opens again when they are allowed.")
		}
		for _, what := range n.More[:min(len(n.More), mcpMaxMore)] {
			r.Device.More = append(r.Device.More, q.text.name(what))
		}
		if more := len(n.More) - len(r.Device.More); more > 0 {
			q.leave("%d more things that are on are not shown. The user can see all of them in TailSocks.", more)
		}
	} else {
		q.leave("What this computer offers as a device is not known. That does not mean that it offers nothing.")
	}
	q.leave("TailCat tunnels belong to no account, and are not shown. Addresses, paths, targets and subnets are private. The user can see all of this in TailSocks.")
	return r, nil
}

const mcpMaxMore = 20 // of mcpOffered.More

// portCount counts a list with commas.
func portCount(list string) (n int) {
	for part := range strings.SplitSeq(list, ",") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return n
}

type mcpLockedOut struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func (q *mcpQuery) lock() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	var l protocol.Lock
	if err := q.call(protocol.MethodAccountLock, protocol.AccountParams{ID: a.ID}, &l); err != nil {
		return nil, err
	}
	r := struct {
		State   string `json:"state"`
		Meaning string `json:"meaning"`
		// The rest is null unless the lock is on.
		Signed    *bool          `json:"this_device_is_signed"`
		CanSign   *bool          `json:"this_device_can_sign"`
		Keys      *int           `json:"trusted_keys"` // only how many
		LockedOut []mcpLockedOut `json:"locked_out"`
		Page      *mcpPage       `json:"page,omitempty"`
	}{State: mcpUnknown, Meaning: "TailSocks does not know this state, so nothing is known about the lock."}
	switch l.State {
	case protocol.LockOff:
		r.State, r.Meaning = l.State, "tailscaled checks no signatures. It also says this if the network has the lock, but its data could not be loaded."
	case protocol.LockUnavailable:
		r.State, r.Meaning = l.State, "The control server does not offer the lock to this device, and tailscaled checks no signatures. Headscale has no lock."
	case protocol.LockOn:
		r.State, r.Meaning = l.State, "Devices whose keys are not signed by a trusted key are locked out."
		r.Signed, r.CanSign, r.Keys = new(l.Signed), new(l.Trusted), new(len(l.Keys))
		type locked struct {
			device protocol.LockDevice
			reason string
		}
		var all []locked
		for _, d := range l.Waiting {
			all = append(all, locked{d, "it has no signature"})
		}
		for _, d := range l.Refused {
			all = append(all, locked{d, "its signature is not accepted"})
		}
		entries, page := mcpEntries(q, all, func(d locked) mcpLockedOut {
			return mcpLockedOut{q.text.name(d.device.ID), q.text.name(d.device.Name), d.reason}
		})
		r.LockedOut, r.Page = entries, &page
		if l.More > 0 {
			q.leave("%d more devices are locked out, but not even TailSocks lists them. The total does not count them.", l.More)
		}
	}
	return r, nil
}

func (q *mcpQuery) names(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = q.text.name(s)
	}
	return out
}

func (q *mcpQuery) texts(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = q.text.text(s)
	}
	return out
}

type mcpServeEntry struct {
	Port          uint16 `json:"port"`
	Listen        string `json:"listen"`
	Kind          string `json:"kind"`
	Host          string `json:"host,omitempty"`
	Path          string `json:"path,omitempty"`
	Target        string `json:"target,omitempty"`
	Internet      bool   `json:"internet,omitempty"`
	Unused        bool   `json:"unused,omitempty"`
	OtherName     bool   `json:"other_name,omitempty"`
	OwnProxy      bool   `json:"own_proxy,omitempty"`
	Fixed         string `json:"fixed,omitempty"`
	Service       string `json:"service,omitempty"`
	ProxyProtocol int    `json:"proxy_protocol,omitempty"`
	Cert          string `json:"cert,omitempty"`
}

func (q *mcpQuery) serveEntry(e protocol.ServeEntry) mcpServeEntry {
	return mcpServeEntry{
		Port: e.Port, Listen: q.text.name(e.Listen), Kind: q.text.name(e.Kind),
		Host: q.text.name(e.Host), Path: q.text.text(e.Path), Target: q.text.text(e.Target),
		Internet: e.Internet, Unused: e.Unused, OtherName: e.OtherName, OwnProxy: e.OwnProxy,
		Fixed: q.text.name(e.Fixed), Service: q.text.name(e.Service),
		ProxyProtocol: e.ProxyProtocol, Cert: q.text.name(e.Cert),
	}
}

func (q *mcpQuery) serve() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	var e protocol.Exposure
	if err := q.call(protocol.MethodAccountExposure, protocol.AccountParams{ID: a.ID}, &e); err != nil {
		return nil, err
	}
	type funnelInfo struct {
		CanEnable    bool     `json:"can_enable"`
		Blocked      string   `json:"blocked,omitempty"`
		AllowedPorts []uint16 `json:"allowed_ports,omitempty"`
	}
	type pausedServe struct {
		ID            string `json:"id"`
		Port          uint16 `json:"port"`
		Listen        string `json:"listen"`
		Kind          string `json:"kind"`
		Path          string `json:"path,omitempty"`
		Target        string `json:"target,omitempty"`
		Service       string `json:"service,omitempty"`
		ProxyProtocol int    `json:"proxy_protocol,omitempty"`
	}
	type hostedService struct {
		Name       string   `json:"name"`
		Host       string   `json:"host,omitempty"`
		Configured bool     `json:"configured,omitempty"`
		Advertised bool     `json:"advertised,omitempty"`
		Approved   *bool    `json:"approved,omitempty"`
		IPs        []string `json:"ips,omitempty"`
	}
	type hostedServices struct {
		Blocked string          `json:"blocked,omitempty"`
		List    []hostedService `json:"list"`
	}
	type serveInfo struct {
		Host          string          `json:"host,omitempty"`
		HTTPS         bool            `json:"https"`
		Fixed         string          `json:"fixed,omitempty"`
		SeveralPorts  bool            `json:"several_ports,omitempty"`
		Funnel        funnelInfo      `json:"funnel"`
		PausedProblem string          `json:"paused_problem,omitempty"`
		Paused        []pausedServe   `json:"paused,omitempty"`
		Services      *hostedServices `json:"services,omitempty"`
	}
	r := struct {
		Problem string          `json:"problem,omitempty"`
		Serve   *serveInfo      `json:"serve"`   // null if not known
		Entries []mcpServeEntry `json:"entries"` // null if not known
		Page    *mcpPage        `json:"page,omitempty"`
	}{Problem: q.text.text(e.ServeProblem)}
	s := e.Serve
	if s == nil {
		q.leave("What is shared with Serve and Funnel is not known. That does not mean that there is nothing.")
		return r, nil
	}
	info := &serveInfo{
		Host: q.text.name(s.Host), HTTPS: s.HTTPS, Fixed: q.text.name(s.Fixed), SeveralPorts: s.SeveralPorts,
		Funnel: funnelInfo{
			CanEnable: s.Funnel.Blocked == "", Blocked: q.text.name(s.Funnel.Blocked),
			AllowedPorts: slices.Clone(s.Funnel.Ports),
		},
		PausedProblem: q.text.text(s.PausedProblem),
	}
	for _, p := range s.Paused {
		info.Paused = append(info.Paused, pausedServe{
			ID: q.text.name(p.ID), Port: p.Entry.Port, Listen: q.text.name(p.Entry.Listen),
			Kind: q.text.name(p.Entry.Kind), Path: q.text.text(p.Entry.Path),
			Target: q.text.text(p.Entry.Target), Service: q.text.name(p.Entry.Service),
			ProxyProtocol: p.Entry.ProxyProtocol,
		})
	}
	if s.Services != nil {
		svcs := &hostedServices{Blocked: q.text.name(s.Services.Blocked), List: []hostedService{}}
		for _, h := range s.Services.List {
			svcs.List = append(svcs.List, hostedService{
				Name: q.text.name(h.Name), Host: q.text.name(h.Host),
				Configured: h.Configured, Advertised: h.Advertised, Approved: h.Approved,
				IPs: q.names(h.IPs),
			})
		}
		info.Services = svcs
	}
	if s.Fixed != "" {
		q.leave("Serve has parts that TailSocks does not understand, so changes are not possible here.")
	}
	entries, page := mcpEntries(q, s.Entries, q.serveEntry)
	r.Serve, r.Entries, r.Page = info, entries, &page
	return r, nil
}

func (q *mcpQuery) taildrive() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	scope := q.args.text("scope")
	rawPath := q.args.text("path")
	afterName := q.args.text("after_name")
	afterFolder, hasAfterFolder := q.args["after_folder"].(bool)
	if rawPath != "" && scope == "own" {
		return nil, &failure{Code: "invalid_arguments", Message: "The argument \"path\" is only for folders of other devices, not \"own\"."}
	}
	if afterName != "" && scope == "own" {
		return nil, &failure{Code: "invalid_arguments", Message: "The argument \"after_name\" is only for folders of other devices, not \"own\"."}
	}
	if hasAfterFolder && afterName == "" {
		return nil, &failure{Code: "invalid_arguments", Message: "The argument \"after_folder\" needs \"after_name\"."}
	}
	var pathParts []string
	if rawPath != "" {
		trimmed := strings.TrimPrefix(strings.TrimSuffix(rawPath, "/"), "/")
		pathParts = strings.Split(trimmed, "/")
		if err := taildrive.CheckPath(pathParts); err != nil {
			return nil, &failure{Code: "invalid_arguments", Message: q.text.text(err.Error()) + "."}
		}
	}
	wantOwn := rawPath == "" && (scope == "all" || scope == "own")
	wantOthers := rawPath != "" || scope == "all" || scope == "others"

	type accessDevice struct {
		Name  string `json:"name"`
		User  string `json:"user,omitempty"`
		Write bool   `json:"write,omitempty"`
	}
	type shareAccess struct {
		Problem   string         `json:"problem,omitempty"`
		Read      int            `json:"read,omitempty"`
		Write     int            `json:"write,omitempty"`
		Unchecked int            `json:"unchecked,omitempty"`
		Devices   []accessDevice `json:"devices,omitempty"`
	}
	type ownShare struct {
		Name          string       `json:"name"`
		Path          string       `json:"path,omitempty"`
		Real          string       `json:"real,omitempty"`
		State         string       `json:"state"`
		Reason        string       `json:"reason,omitempty"`
		ReadOnly      bool         `json:"read_only,omitempty"`
		ShareReadOnly *bool        `json:"share_read_only"`
		Data          bool         `json:"data,omitempty"`
		Home          bool         `json:"home,omitempty"`
		System        bool         `json:"system,omitempty"`
		Access        *shareAccess `json:"access,omitempty"`
	}
	type ownResult struct {
		SharingOn bool       `json:"sharing_on"`
		Known     bool       `json:"known"`
		Problem   string     `json:"problem,omitempty"`
		Reason    string     `json:"reason,omitempty"`
		ShieldsUp bool       `json:"shields_up,omitempty"`
		Shares    []ownShare `json:"shares"`
		Page      *mcpPage   `json:"page,omitempty"`
	}
	type otherEntry struct {
		Name     string `json:"name"`
		Kind     string `json:"kind"` // folder or file
		Size     *int64 `json:"size_bytes,omitempty"`
		Modified string `json:"modified,omitempty"`
	}
	type othersResult struct {
		Path            []string     `json:"path,omitempty"`
		Problem         string       `json:"problem,omitempty"`
		Reason          string       `json:"reason,omitempty"`
		Entries         []otherEntry `json:"entries"` // null if not known
		More            bool         `json:"more,omitempty"`
		NextAfterName   string       `json:"next_after_name,omitempty"`
		NextAfterFolder bool         `json:"next_after_folder,omitempty"`
		Skipped         int          `json:"skipped,omitempty"`
	}
	res := struct {
		Own    *ownResult    `json:"own,omitempty"`
		Others *othersResult `json:"others,omitempty"`
	}{}

	if wantOwn {
		var ds protocol.DriveShares
		if err := q.call(protocol.MethodDriveShares, protocol.AccountParams{ID: a.ID}, &ds); err != nil {
			return nil, err
		}
		own := &ownResult{
			SharingOn: ds.On, Known: ds.Known,
			Problem: q.text.name(ds.Problem), Reason: q.text.text(ds.Reason), ShieldsUp: ds.ShieldsUp,
		}
		if !ds.Known {
			q.leave("Which folders this computer shares is not known. That does not mean there are none.")
		} else {
			shares, page := mcpEntries(q, ds.Shares, func(s protocol.DriveShare) ownShare {
				o := ownShare{
					Name: q.text.name(s.Name), Path: q.text.text(s.Path), Real: q.text.text(s.Real),
					State: q.text.name(s.State), Reason: q.text.text(s.Reason),
					ReadOnly: s.ReadOnly, ShareReadOnly: s.ShareReadOnly,
					Data: s.Data, Home: s.Home, System: s.System,
				}
				if s.Access != nil {
					acc := &shareAccess{
						Problem: q.text.text(s.Access.Problem),
						Read:    s.Access.Read, Write: s.Access.Write, Unchecked: s.Access.Unchecked,
					}
					for _, d := range s.Access.Devices {
						acc.Devices = append(acc.Devices, accessDevice{
							Name: q.text.name(d.Name), User: q.text.name(d.User), Write: d.Write,
						})
					}
					o.Access = acc
				}
				return o
			})
			own.Shares, own.Page = shares, &page
		}
		res.Own = own
	}

	if wantOthers {
		p := protocol.DriveListParams{ID: a.ID, Path: pathParts}
		if afterName != "" {
			p.After = &protocol.DriveAfter{Name: afterName, Folder: afterFolder}
		}
		var dl protocol.DriveList
		err := q.call(protocol.MethodDriveList, p, &dl)
		if err != nil {
			var pe *protocol.Error
			if wantOwn && errors.As(err, &pe) && pe.Code == protocol.CodeState {
				res.Others = &othersResult{
					Path: q.names(pathParts), Problem: protocol.DriveNotConnected, Reason: q.text.text(pe.Message),
				}
				q.leave("Folders shared by other devices are not known now.")
				return res, nil
			}
			return nil, err
		}
		oth := &othersResult{
			Path: q.names(pathParts), Problem: q.text.name(dl.Problem),
			Reason: q.text.text(dl.Reason), More: dl.More, Skipped: dl.Skipped,
		}
		if dl.Problem != "" {
			res.Others = oth
			return res, nil
		}
		oth.Entries = make([]otherEntry, 0, len(dl.Entries))
		for _, e := range dl.Entries {
			kind := "file"
			if e.Folder {
				kind = "folder"
			}
			item := otherEntry{Name: q.text.name(e.Name), Kind: kind, Modified: mcpTime(e.Modified)}
			if !e.Folder && e.Size >= 0 {
				item.Size = new(e.Size)
			}
			oth.Entries = append(oth.Entries, item)
		}
		if dl.More && len(dl.Entries) > 0 {
			last := dl.Entries[len(dl.Entries)-1]
			oth.NextAfterName = q.text.name(last.Name)
			oth.NextAfterFolder = last.Folder
			q.leave("More remote entries exist. Call list_taildrive again with after_name=%q and after_folder=%v.", oth.NextAfterName, oth.NextAfterFolder)
		}
		res.Others = oth
	}
	return res, nil
}

func (q *mcpQuery) tailcat() (any, error) {
	if err := q.all(); err != nil {
		return nil, err
	}
	tc := q.host.Tailcat()
	if tc == nil {
		return nil, &failure{Code: "not_known_now", Message: "TailCat tunnels are not known now. The background program may be an older version."}
	}
	type forward struct {
		From string `json:"from"`
		To   string `json:"to"`
		UDP  bool   `json:"udp,omitempty"`
	}
	type tunnel struct {
		ID         string    `json:"id"`
		Name       string    `json:"name"`
		Kind       string    `json:"kind"`
		State      string    `json:"state"`
		Problem    string    `json:"problem,omitempty"`
		Path       string    `json:"path,omitempty"`
		LatencyMS  int       `json:"latency_ms,omitempty"`
		Active     int       `json:"active_connections,omitempty"`
		Forwards   []forward `json:"forwards,omitempty"`
		Socks      string    `json:"socks_proxy,omitempty"`
		Relays     []string  `json:"relays,omitempty"`
		LookedUp   bool      `json:"relay_looked_up,omitempty"`
		Targets    []string  `json:"targets,omitempty"`
		UDPTargets []string  `json:"udp_targets,omitempty"`
		Access     string    `json:"access,omitempty"`
		Keys       int       `json:"allowed_keys_count,omitempty"`
		HasAddress bool      `json:"has_address,omitempty"`
		Served     int       `json:"served_connections,omitempty"`
		Clients    int       `json:"connected_clients,omitempty"`
	}
	entries, page := mcpEntries(q, tc.Tunnels, func(t protocol.TailcatTunnel) tunnel {
		out := tunnel{
			ID: q.text.name(t.ID), Name: q.text.name(t.Name), Kind: q.text.name(t.Kind),
			State: q.text.name(t.State), Problem: q.text.text(t.Problem), Path: q.text.name(t.Path),
			LatencyMS: t.LatencyMS, Active: t.Active, Socks: q.text.name(t.Socks),
			Relays: q.names(t.Relays), LookedUp: t.LookedUp,
			Targets: q.names(t.Targets), UDPTargets: q.names(t.UDPTargets),
			Access: q.text.name(t.Access), Keys: t.Keys, HasAddress: t.Address,
			Served: t.Served, Clients: t.Clients,
		}
		for _, f := range t.Forwards {
			out.Forwards = append(out.Forwards, forward{From: q.text.name(f.From), To: q.text.name(f.To), UDP: f.UDP})
		}
		return out
	})
	return struct {
		Problem string   `json:"problem,omitempty"`
		Tunnels []tunnel `json:"tunnels"`
		Page    mcpPage  `json:"page"`
	}{q.text.text(tc.Problem), entries, page}, nil
}

func (q *mcpQuery) nodeOptions() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	var o protocol.NodeOptions
	if err := q.call(protocol.MethodNodeOptions, protocol.AccountParams{ID: a.ID}, &o); err != nil {
		return nil, err
	}
	if !o.Known {
		q.leave("There is no network map yet, so server approval and current tags are not known.")
	}
	return struct {
		HasProfile         bool     `json:"has_profile"`
		Known              bool     `json:"known"`
		OfferExitNode      bool     `json:"offer_exit_node"`
		ExitNodeWaiting    bool     `json:"exit_node_waiting,omitempty"`
		OfferedSubnets     []string `json:"offered_subnets"`
		SubnetsWaiting     []string `json:"subnets_waiting,omitempty"`
		AppConnector       bool     `json:"app_connector"`
		LearnedAddresses   int      `json:"learned_addresses,omitempty"`
		Tags               []string `json:"tags"`
		TagsNow            []string `json:"tags_now,omitempty"`
		PeerRelayPort      *uint16  `json:"peer_relay_port"`
		PeerRelayAddresses []string `json:"peer_relay_addresses,omitempty"`
		PeerRelayRefused   bool     `json:"peer_relay_refused,omitempty"`
		PostureChecking    bool     `json:"posture_checking"`
		CanPosture         bool     `json:"can_posture"`
		TailscaleSSH       bool     `json:"tailscale_ssh"`
		CanSSH             bool     `json:"can_ssh"`
		SSHUser            string   `json:"ssh_user,omitempty"`
		SSHRefused         bool     `json:"ssh_refused,omitempty"`
	}{
		HasProfile: o.Profile, Known: o.Known,
		OfferExitNode: o.ExitNode, ExitNodeWaiting: o.ExitNodeWaiting,
		OfferedSubnets: q.names(o.Routes), SubnetsWaiting: q.names(o.RoutesWaiting),
		AppConnector: o.AppConnector, LearnedAddresses: o.Learned,
		Tags: q.names(o.Tags), TagsNow: q.names(o.TagsNow),
		PeerRelayPort: o.Relay, PeerRelayAddresses: q.texts(o.RelayAddresses), PeerRelayRefused: o.RelayRefused,
		PostureChecking: o.Posture, CanPosture: o.CanPosture,
		TailscaleSSH: o.SSH, CanSSH: o.CanSSH, SSHUser: q.text.text(o.SSHUser), SSHRefused: o.SSHRefused,
	}, nil
}

func (q *mcpQuery) allowedNetworks() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	var n protocol.Networks
	if err := q.call(protocol.MethodAccountNetworks, protocol.AccountParams{ID: a.ID}, &n); err != nil {
		return nil, err
	}
	type netView struct {
		Network   string   `json:"network"`
		Interface string   `json:"interface,omitempty"`
		Program   string   `json:"program,omitempty"`
		Public    bool     `json:"public,omitempty"`
		Tailnet   []string `json:"tailnet,omitempty"`
		DNS       []string `json:"dns,omitempty"`
	}
	convert := func(list []protocol.Network) []netView {
		out := make([]netView, 0, len(list))
		for _, v := range list {
			out = append(out, netView{
				Network: q.text.name(v.Network), Interface: q.text.name(v.Interface),
				Program: q.text.text(v.Program), Public: v.Public,
				Tailnet: q.names(v.Tailnet), DNS: q.names(v.DNS),
			})
		}
		return out
	}
	if n.TailnetUnknown {
		q.leave("The account is not connected, so it is not known which tailnet devices or routes overlap these networks.")
	}
	return struct {
		KillSwitch     bool      `json:"kill_switch"`
		Allowed        []netView `json:"allowed"`
		Found          []netView `json:"found_from_other_vpns"`
		FoundError     string    `json:"found_error,omitempty"`
		TailnetUnknown bool      `json:"tailnet_unknown,omitempty"`
	}{
		KillSwitch: a.Options.KillSwitch, Allowed: convert(n.Allowed), Found: convert(n.Found),
		FoundError: q.text.text(n.FoundError), TailnetUnknown: n.TailnetUnknown,
	}, nil
}

func (q *mcpQuery) loginProxy() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	mode, configured := "proxy", ""
	switch a.Options.ControlProxy {
	case "":
		mode = "system"
	case account.NoControlProxy:
		mode = "none"
	default:
		configured = q.text.text(a.Options.ControlProxy)
	}
	var inUse *string
	if a.ControlProxyInUse != nil {
		inUse = new(q.text.text(*a.ControlProxyInUse))
	} else {
		q.leave("Which proxy tailscaled actually uses is not known now. That does not mean none is used.")
	}
	if a.Options.ByeDPI {
		q.leave("ByeDPI is active, so the control server proxy is not used.")
	}
	return struct {
		ConfiguredMode         string   `json:"configured_mode"`
		ConfiguredProxy        string   `json:"configured_proxy,omitempty"`
		HasPassword            bool     `json:"has_password"`
		InUse                  *string  `json:"in_use"`
		IgnoredEnvironment     []string `json:"ignored_environment_proxies,omitempty"`
		ByeDPIActive           bool     `json:"byedpi_active"`
		TryPort80First         bool     `json:"try_port_80_first"`
		DNSWithoutControlProxy bool     `json:"dns_without_control_proxy"`
		NoSystemProxy          bool     `json:"no_system_proxy"`
		OwnControlServer       bool     `json:"own_control_server"`
	}{
		ConfiguredMode: mode, ConfiguredProxy: configured, HasPassword: a.Options.ControlProxyPassword,
		InUse: inUse, IgnoredEnvironment: q.texts(a.ControlProxyIgnored),
		ByeDPIActive: a.Options.ByeDPI, TryPort80First: a.Options.ControlPort80,
		DNSWithoutControlProxy: a.Options.DNSWithoutControlProxy, NoSystemProxy: a.Options.NoSystemProxy,
		OwnControlServer: a.ControlURL != "",
	}, nil
}

func (q *mcpQuery) adminProfiles() (any, error) {
	if err := q.all(); err != nil {
		return nil, err
	}
	var res protocol.AdminProfiles
	if err := q.call(protocol.MethodAdminProfiles, struct{}{}, &res); err != nil {
		return nil, err
	}
	type profile struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		Kind          string `json:"kind"`
		Writable      bool   `json:"writable"`
		HasSecret     bool   `json:"has_secret"`
		NeedsApproval bool   `json:"needs_approval,omitempty"`
		Problem       string `json:"problem,omitempty"`
	}
	entries, page := mcpEntries(q, res.Profiles, func(p protocol.AdminProfile) profile {
		return profile{
			ID: q.text.name(p.ID), Name: q.text.name(p.Name), Kind: q.text.name(p.Kind),
			Writable: p.Writable, HasSecret: p.Secret, NeedsApproval: p.Ask != nil,
			Problem: q.text.text(p.Problem),
		}
	})
	return struct {
		Profiles []profile `json:"profiles"`
		Page     mcpPage   `json:"page"`
	}{entries, page}, nil
}

func (q *mcpQuery) findAdminProfile(profiles []protocol.AdminProfile) (protocol.AdminProfile, error) {
	name := q.args.text("profile")
	var same []protocol.AdminProfile
	for _, p := range profiles {
		if p.ID == name {
			same = []protocol.AdminProfile{p}
			break
		}
		if p.Name == name || name == "" {
			same = append(same, p)
		}
	}
	if len(same) == 1 {
		return same[0], nil
	}
	f, all := &failure{Code: "unknown_profile", Message: "There is no admin profile with this ID or name. Use one of the choices."}, profiles
	switch {
	case len(profiles) == 0:
		return protocol.AdminProfile{}, &failure{Code: "no_profiles", Message: "There are no admin console profiles configured in TailSocks."}
	case name == "":
		f = &failure{Code: "profile_needed", Message: "There are several admin profiles. Name one: use an ID of the choices as the argument profile."}
	case len(same) > 1:
		f, all = &failure{Code: "ambiguous_profile", Message: "Several admin profiles have this name. Use an ID of the choices."}, same
	}
	f.Choices = mcpChoices(q, all, func(p protocol.AdminProfile) mcpRef { return q.ref(p.ID, p.Name) })
	return protocol.AdminProfile{}, f
}

func (q *mcpQuery) adminPolicy() (any, error) {
	if err := q.all(); err != nil {
		return nil, err
	}
	var profiles protocol.AdminProfiles
	if err := q.call(protocol.MethodAdminProfiles, struct{}{}, &profiles); err != nil {
		return nil, err
	}
	prof, err := q.findAdminProfile(profiles.Profiles)
	if err != nil {
		return nil, err
	}
	var pol protocol.AdminPolicy
	if err := q.call(protocol.MethodAdminPolicyRead, protocol.AdminParams{Profile: prof.ID}, &pol); err != nil {
		return nil, err
	}
	return struct {
		Profile   mcpRef `json:"profile"`
		Kind      string `json:"kind"`
		Text      string `json:"text"`
		Rev       string `json:"rev"`
		At        string `json:"at"`
		Place     string `json:"place"`
		Locked    string `json:"locked,omitempty"`
		Default   bool   `json:"default,omitempty"`
		Unguarded bool   `json:"unguarded,omitempty"`
		Server    string `json:"server,omitempty"`
	}{
		Profile: q.ref(prof.ID, prof.Name), Kind: q.text.name(prof.Kind),
		Text: q.text.policy(pol.Text), Rev: q.text.name(pol.Rev), At: mcpTime(pol.At),
		Place: q.text.name(pol.Place), Locked: q.text.name(pol.Locked),
		Default: pol.Default, Unguarded: pol.Unguarded, Server: q.text.name(pol.Server),
	}, nil
}

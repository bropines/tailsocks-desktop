package agents

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/words"
)

// What each tool reads. Everything that is shown is copied field by field, so
// that nothing new in the protocol is shown by itself. The methods of the
// layer that a tool may call are in its mcpTool.calls. Those of the class Read
// change nothing, and send nothing to the network.
//
// Like in the output of the other commands, the user of an account and the
// addresses of devices are shown, but not the owners of devices. Addresses
// outside of the network, the control server's address and folders are not
// shown either.

func mcpTime(unix int64) string {
	if unix == 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}

const mcpUnknown = "unknown"

type mcpExitNode struct {
	Status string `json:"status"` // none, selected or unknown
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	// Device is online, offline, missing or unknown, if one is selected.
	Device string `json:"device,omitempty"`
}

func (q *mcpQuery) exitNode(a protocol.Account) mcpExitNode {
	switch {
	case a.Process != protocol.ProcessRunning || a.ExitNode == "" && a.Prefs == nil:
		return mcpExitNode{Status: mcpUnknown}
	case a.ExitNode == "":
		return mcpExitNode{Status: "none"}
	}
	e := mcpExitNode{Status: "selected", ID: q.text.name(a.ExitNode), Device: mcpUnknown}
	current := a.State == "Running" && a.Self != nil
	at := slices.IndexFunc(a.Peers, func(n protocol.Node) bool { return n.ID == a.ExitNode })
	switch {
	case at >= 0:
		e.Name, e.Device = q.text.name(a.Peers[at].Name), mcpOnline(a.Peers[at], current)
	case current:
		e.Device = "missing"
	}
	return e
}

func mcpOnline(n protocol.Node, current bool) string {
	if !current {
		return mcpUnknown
	}
	return words.Online(n)
}

type mcpAccount struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Known says whether tailscaled answers. Otherwise what comes from it is
	// missing or unknown.
	Known         bool        `json:"tailscaled_answers"`
	User          string      `json:"user,omitempty"`
	Address       string      `json:"address,omitempty"`
	ExitNode      mcpExitNode `json:"exit_node"`
	Socks         string      `json:"socks5_proxy"`
	HTTP          string      `json:"http_proxy"`
	ProxyPassword bool        `json:"proxies_need_password"`
	OwnServer     bool        `json:"own_control_server"` // not Tailscale's
	Problem       string      `json:"problem,omitempty"`
}

func mcpAnswers(a protocol.Account) bool {
	return a.Process == protocol.ProcessRunning && a.State != ""
}

func (q *mcpQuery) listAccounts() (any, error) {
	entries, page := mcpEntries(q, q.accounts, func(a protocol.Account) mcpAccount {
		m := mcpAccount{
			ID: q.text.name(a.ID), Name: q.text.name(a.Name), State: q.state(a), Known: mcpAnswers(a),
			User: q.text.name(a.User), ExitNode: q.exitNode(a),
			Socks: q.text.name(a.SocksAddr), HTTP: q.httpText(a),
			ProxyPassword: a.Options.ProxyAuth, OwnServer: a.ControlURL != "", Problem: q.text.text(a.Problem),
		}
		if a.Self != nil && len(a.Self.IPs) > 0 {
			m.Address = q.text.name(a.Self.IPs[0])
		}
		return m
	})
	return struct {
		Accounts []mcpAccount `json:"accounts"`
		Page     mcpPage      `json:"page"`
	}{entries, page}, nil
}

type mcpWarning struct {
	Code         string `json:"code"`
	Severity     string `json:"severity"`
	Title        string `json:"title"`
	Text         string `json:"text"`
	Since        string `json:"since,omitempty"`
	Connectivity bool   `json:"connections_may_fail"`
}

// mcpState is something with a reason in words.
type mcpState struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Since  string `json:"since,omitempty"`
}

func (q *mcpQuery) health() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	r := struct {
		State         string       `json:"state"`
		Known         bool         `json:"tailscaled_answers"`
		Problem       string       `json:"problem,omitempty"`
		ControlServer mcpState     `json:"control_server"`
		TailnetAccess *mcpState    `json:"tailnet_access,omitempty"`
		Stopped       string       `json:"stopped_by_tailsocks,omitempty"`
		Warnings      []mcpWarning `json:"warnings"`       // null if they are not known
		Page          *mcpPage     `json:"page,omitempty"` // the same: 0 in total would be wrong
	}{State: q.state(a), Known: mcpAnswers(a), Problem: q.text.text(a.Problem), ControlServer: mcpState{State: mcpUnknown}}
	switch c := a.ControlProblem; {
	case !r.Known:
	case c != nil && c.NetworkWorks:
		r.ControlServer = mcpState{"cannot be reached, but the network still works", q.text.text(c.Reason), mcpTime(c.Since)}
	case c != nil:
		r.ControlServer = mcpState{"cannot be reached", q.text.text(c.Reason), mcpTime(c.Since)}
	default:
		r.ControlServer.State = "no problem is known"
	}
	if a.Reach != nil {
		r.TailnetAccess = &mcpState{State: q.text.name(a.Reach.State), Reason: q.text.text(a.Reach.Reason)}
	}
	if a.ReachStopped != nil {
		r.Stopped = q.text.text(a.ReachStopped.Reason)
	}
	if !r.Known {
		q.leave("The warnings are not known, because the account's tailscaled does not answer. That does not mean that there are none.")
		return r, nil
	}
	warnings, page := mcpEntries(q, a.Health, func(h protocol.Health) mcpWarning {
		return mcpWarning{
			q.text.name(h.Code), q.text.name(h.Severity), q.text.text(h.Title), q.text.text(h.Text),
			mcpTime(h.Since), h.Connectivity,
		}
	})
	r.Warnings, r.Page = warnings, &page
	return r, nil
}

const mcpMaxAddresses = 8 // of one device

type mcpDevice struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	State      string   `json:"state"` // online, offline or unknown
	OS         string   `json:"os,omitempty"`
	Addresses  []string `json:"addresses,omitempty"`
	More       int      `json:"more_addresses,omitempty"`
	LastSeen   string   `json:"last_seen,omitempty"`
	Expired    bool     `json:"key_expired,omitempty"`
	IsExitNode bool     `json:"can_be_exit_node,omitempty"`
	This       bool     `json:"this_computer,omitempty"`
}

func (q *mcpQuery) devices() (any, error) {
	a, current, err := q.findNetwork()
	if err != nil {
		return nil, err
	}
	online, filter := q.args["online"].(bool)
	if filter && !current {
		return nil, &failure{Code: "not_known_now", Message: "The account is not connected, so it is not known which devices are online. Call this without the argument online."}
	}
	part := strings.ToLower(q.args.text("name"))
	var nodes []protocol.Node
	for _, n := range append([]protocol.Node{*a.Self}, a.Peers...) {
		if strings.Contains(strings.ToLower(n.Name), part) && (!filter || n.Online == online) {
			nodes = append(nodes, n)
		}
	}
	if !current {
		q.leave("The account is %q, so this list may be old, and it is not known which devices are online.", q.state(a))
	}
	entries, page := mcpEntries(q, nodes, func(n protocol.Node) mcpDevice {
		d := mcpDevice{
			ID: q.text.name(n.ID), Name: q.text.name(n.Name), State: mcpOnline(n, current), OS: q.text.name(n.OS),
			LastSeen: mcpTime(n.LastSeen), Expired: n.Expired, IsExitNode: n.ExitNodeOption, This: n.ID == a.Self.ID,
		}
		for _, ip := range n.IPs[:min(len(n.IPs), mcpMaxAddresses)] {
			d.Addresses = append(d.Addresses, q.text.name(ip))
		}
		d.More = len(n.IPs) - len(d.Addresses)
		return d
	})
	if slices.ContainsFunc(entries, func(d mcpDevice) bool { return d.More > 0 }) {
		q.leave("Some devices have more_addresses than are shown. The user can see all of them in TailSocks.")
	}
	return struct {
		Current bool        `json:"current"`
		Devices []mcpDevice `json:"devices"`
		Page    mcpPage     `json:"page"`
	}{current, entries, page}, nil
}

type mcpExitOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"` // online, offline or unknown
	Selected bool   `json:"selected"`
}

type mcpSuggestion struct {
	Status string `json:"status"` // unknown, or one of the layer's
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Rule   string `json:"rule,omitempty"` // nearest or priority
	Reason string `json:"reason,omitempty"`
}

func (q *mcpQuery) exitNodes() (any, error) {
	a, current, err := q.findNetwork()
	if err != nil {
		return nil, err
	}
	suggestion, err := q.suggestion(a, current)
	if err != nil {
		return nil, err
	}
	var nodes []protocol.Node
	for _, n := range a.Peers {
		if n.ExitNodeOption || n.ID == a.ExitNode {
			nodes = append(nodes, n)
		}
	}
	if !current {
		q.leave("The account is %q, so this list may be old, and it is not known which exit nodes are online.", q.state(a))
	}
	entries, page := mcpEntries(q, nodes, func(n protocol.Node) mcpExitOption {
		return mcpExitOption{q.text.name(n.ID), q.text.name(n.Name), mcpOnline(n, current), n.ID == a.ExitNode}
	})
	return struct {
		Current    bool            `json:"current"`
		Selected   mcpExitNode     `json:"selected"`
		Suggestion mcpSuggestion   `json:"suggestion"`
		ExitNodes  []mcpExitOption `json:"exit_nodes"`
		Page       mcpPage         `json:"page"`
	}{current, q.exitNode(a), suggestion, entries, page}, nil
}

// suggestion fails only if the layer does not answer. tailscaled works it out
// from what it has already measured. It also remembers it, which only matters
// with its automatic choice, and TailSocks never turns that on.
func (q *mcpQuery) suggestion(a protocol.Account, current bool) (mcpSuggestion, error) {
	if !current {
		return mcpSuggestion{Status: mcpUnknown, Reason: "The account is not connected."}, nil
	}
	var s protocol.Suggestion
	err := q.call(protocol.MethodAccountSuggest, protocol.AccountParams{ID: a.ID}, &s)
	var refused *protocol.Error
	if errors.As(err, &refused) {
		return mcpSuggestion{Status: mcpUnknown, Reason: q.text.text(refused.Message)}, nil
	}
	return mcpSuggestion{
		Status: q.text.name(s.Status), ID: q.text.name(s.ID), Name: q.text.name(s.Name), Rule: q.text.name(s.Rule),
	}, err
}

func (q *mcpQuery) protection() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	type exceptions struct {
		DNS           bool  `json:"dns_option"`
		CGNAT         bool  `json:"cgnat_option"`
		SearchDomains bool  `json:"search_domains"`
		Networks      int   `json:"allowed_networks"` // only how many: which ones is private
		LAN           *bool `json:"local_network"`    // null if it is not known
	}
	r := struct {
		KillSwitch bool        `json:"kill_switch"`
		Meaning    string      `json:"meaning"`
		ExitNode   mcpExitNode `json:"exit_node"`
		// Now is off, unknown, or what tailscaled's warnings say.
		Now       string     `json:"now"`
		DirectDNS *bool      `json:"asked_dns_directly_in_the_last_minute"` // null if it is not known
		Options   exceptions `json:"options_of_the_kill_switch"`
	}{
		KillSwitch: a.Options.KillSwitch, ExitNode: q.exitNode(a), Now: "off",
		Meaning: "The kill switch is off: if the selected exit node cannot be used, traffic of this account's proxies may go out directly. The options below do nothing while it is off.",
		Options: exceptions{DNS: a.Options.KillSwitchDNS, CGNAT: a.Options.KillSwitchCGNAT, SearchDomains: a.Options.KillSwitchSearch},
	}
	if a.Options.KillSwitchAllow != "" {
		r.Options.Networks = strings.Count(a.Options.KillSwitchAllow, ",") + 1
		q.leave("Which networks are allowed is private. The user can see them in TailSocks.")
	}
	if a.Process == protocol.ProcessRunning && a.Prefs != nil {
		r.Options.LAN = new(a.Prefs.ExitNodeLAN)
	}
	if !r.KillSwitch {
		return r, nil
	}
	r.Meaning = "The kill switch is on: while an exit node is selected but cannot be used, this account's proxies refuse what would go out directly, apart from what its options allow."
	switch k := a.KillSwitch; {
	case k == nil || !mcpAnswers(a):
		r.Now = mcpUnknown
	case k.Blocking:
		r.Now, r.DirectDNS = "it refuses connections, because the selected exit node has no route", new(k.DirectDNS)
	default:
		r.Now, r.DirectDNS = "it has not reported that it refuses anything", new(k.DirectDNS)
	}
	return r, nil
}

func (q *mcpQuery) devicePath() (any, error) {
	a, _, err := q.findNetwork()
	if err != nil {
		return nil, err
	}
	name := q.args.text("device")
	n, err := words.FindDevice(a.Peers, name)
	if err != nil {
		var same []protocol.Node
		for _, p := range a.Peers {
			short, _, _ := strings.Cut(p.Name, ".")
			if strings.EqualFold(p.Name, strings.TrimSuffix(name, ".")) || strings.EqualFold(short, name) {
				same = append(same, p)
			}
		}
		if len(same) < 2 {
			return nil, &failure{Code: "unknown_device", Message: "This account has no other device with this ID or name. list_devices shows them."}
		}
		return nil, &failure{
			Code: "ambiguous_device", Message: "Several devices have this name. Use an ID of the choices.",
			Choices: mcpChoices(q, same, func(p protocol.Node) mcpRef { return q.ref(p.ID, p.Name) }),
		}
	}
	// This reads tailscaled's status. It fails if the account is not connected.
	var t protocol.Traffic
	if err := q.call(protocol.MethodAccountTraffic, protocol.AccountParams{ID: a.ID}, &t); err != nil {
		return nil, err
	}
	d := protocol.DeviceTraffic{Path: protocol.PathIdle} // all that are not in the list are idle
	if at := slices.IndexFunc(t.Devices, func(d protocol.DeviceTraffic) bool { return d.ID == n.ID }); at >= 0 {
		d = t.Devices[at]
	}
	meanings := map[string]string{
		protocol.PathIdle:      "Nothing was sent to it lately. It is not known whether it can be reached.",
		protocol.PathDirect:    "It is reached directly.",
		protocol.PathRelay:     "It is reached through a DERP relay, which can be slower.",
		protocol.PathPeerRelay: "It is reached through another device of the network.",
	}
	if meanings[d.Path] == "" {
		d.Path = protocol.PathUnknown
	}
	r := struct {
		Device   mcpRef `json:"device"`
		Path     string `json:"path"`
		Meaning  string `json:"meaning"`
		Relay    string `json:"relay,omitempty"` // the region's code
		Received int64  `json:"received_bytes"`  // since tailscaled began to count
		Sent     int64  `json:"sent_bytes"`
	}{
		Device: q.ref(n.ID, n.Name), Path: d.Path,
		Meaning:  cmp.Or(meanings[d.Path], "Something was sent to it, but tailscaled does not say how."),
		Received: d.Rx, Sent: d.Tx,
	}
	switch d.Path {
	case protocol.PathRelay:
		r.Relay = q.text.name(d.Addr)
	case protocol.PathDirect, protocol.PathPeerRelay:
		q.leave("The address on the way there may be a public one, so only the user can see it, in TailSocks.")
	}
	return r, nil
}

const (
	mcpIncoming = "incoming"
	mcpReceived = "received"
	mcpOutgoing = "outgoing"
)

type mcpFile struct {
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Device    string `json:"device,omitempty"`
	State     string `json:"state"`
	Size      *int64 `json:"size_bytes,omitempty"` // missing if it is not known
	Done      *int64 `json:"done_bytes,omitempty"` // missing for received ones
	Time      string `json:"time,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Note      string `json:"note,omitempty"`
}

func (q *mcpQuery) transfers() (any, error) {
	a, err := q.findAccount()
	if err != nil {
		return nil, err
	}
	t := a.Taildrop
	if t == nil {
		return nil, &failure{Code: "not_known_now", Message: "The running background program of TailSocks says nothing about files. It may be an older version."}
	}
	// mcpEntries makes the safe texts, and only for those that are shown.
	var files []mcpFile
	for _, f := range t.Incoming {
		m := mcpFile{Direction: mcpIncoming, Name: f.Name, Device: f.From, State: "receiving", Done: new(f.Received)}
		if f.Stalled {
			m.State = "nothing arrives"
		}
		if f.Size >= 0 {
			m.Size = new(f.Size)
		}
		files = append(files, m)
	}
	for _, f := range slices.Backward(t.Sends) { // the newest first
		m := mcpFile{
			Direction: mcpOutgoing, Name: f.Name, Device: f.NodeName, State: f.State,
			Size: new(f.Size), Done: new(f.Sent), Problem: f.Error,
		}
		if f.Busy {
			m.Note = "The device is still busy with an earlier transfer of a file with this name. TailSocks tries again by itself."
		}
		files = append(files, m)
	}
	for _, f := range t.Received {
		m := mcpFile{
			Direction: mcpReceived, Name: f.Name, Device: f.From, State: "received",
			Size: new(f.Size), Time: mcpTime(f.At), Problem: f.Error, Note: f.Note,
		}
		if f.Error != "" {
			m.State = "failed"
		}
		files = append(files, m)
	}
	if d := q.args.text("direction"); d != "" {
		files = slices.DeleteFunc(files, func(f mcpFile) bool { return f.Direction != d })
	}
	entries, page := mcpEntries(q, files, func(f mcpFile) mcpFile {
		f.Name, f.Device, f.State = q.text.name(f.Name), q.text.name(f.Device), q.text.name(f.State)
		f.Problem, f.Note = q.text.text(f.Problem), q.text.text(f.Note)
		return f
	})
	return struct {
		Problem string    `json:"problem,omitempty"`
		Waiting int       `json:"waiting_to_be_saved"`
		Files   []mcpFile `json:"files"`
		Page    mcpPage   `json:"page"`
	}{q.text.text(t.Problem), t.Waiting, entries, page}, nil
}

const (
	mcpLogAccount = "account"
	mcpLogLayer   = "layer"
)

// mcpLogPlace is the argument "before": the part of the log that ends at End,
// without its last Skip lines. The layer's places are only between parts.
type mcpLogPlace struct {
	End  protocol.LogPos
	Skip int
}

func (p mcpLogPlace) String() string {
	return fmt.Sprintf("%d-%d-%s", p.Skip, p.End.Offset, p.End.File)
}

func mcpParsePlace(s string) (p mcpLogPlace, ok bool) {
	parts := strings.SplitN(s, "-", 3)
	if len(parts) != 3 || len(parts[2]) == 0 || len(parts[2]) > 64 {
		return p, false
	}
	skip, err1 := strconv.ParseUint(parts[0], 10, 31)
	offset, err2 := strconv.ParseInt(parts[1], 10, 64)
	p = mcpLogPlace{protocol.LogPos{File: parts[2], Offset: offset}, int(skip)}
	return p, err1 == nil && err2 == nil && offset >= 0
}

func (q *mcpQuery) logs() (any, error) {
	which := q.args.text("log")
	var p protocol.LogsParams
	if which == mcpLogAccount {
		a, err := q.findAccount()
		if err != nil {
			return nil, err
		}
		p.ID = a.ID
	} else if q.args.text("account") != "" {
		return nil, &failure{Code: "invalid_arguments", Message: "The log \"layer\" belongs to no account. Leave the argument account out."}
	} else if err := q.all(); err != nil {
		return nil, err
	}
	var place mcpLogPlace
	if before := q.args.text("before"); before != "" {
		var ok bool
		if place, ok = mcpParsePlace(before); !ok {
			return nil, &failure{Code: "invalid_arguments", Message: "The argument \"before\" must be next_before of an earlier answer."}
		}
		p.Before = &place.End
	}
	var part protocol.LogsResult
	if err := q.call(protocol.MethodLogs, p, &part); err != nil {
		return nil, err
	}
	if part.Gap {
		return nil, &failure{Code: "log_rotated", Message: "This place of the log is not kept any more. Call this again without \"before\" for the newest lines."}
	}
	left := part.Lines[:max(0, len(part.Lines)-place.Skip)]
	wanted := q.args.number("lines")
	var lines []string // the newest first
	size, unfinished := 0, 0
	take := func(l protocol.LogLine) bool {
		cut := q.text.cut
		text := q.text.logLine(l.Private())
		if b, err := mcpJSON(text); err == nil {
			size += len(b)
		}
		if len(lines) == wanted || len(lines) > 0 && size > mcpMaxList {
			q.text.cut = cut
			return false
		}
		lines = append(lines, text)
		return true
	}
	if p.Before == nil && part.Unfinished != nil { // the next part has it again
		take(*part.Unfinished)
		unfinished = 1
	}
	for _, l := range slices.Backward(left) {
		if !take(l) {
			break
		}
	}
	taken := len(lines) - unfinished
	slices.Reverse(lines)
	r := struct {
		Log   string   `json:"log"`
		Lines []string `json:"lines"` // the newest last, never null
		Next  string   `json:"next_before,omitempty"`
	}{Log: which, Lines: append([]string{}, lines...)}
	switch {
	case taken < len(left):
		r.Next = mcpLogPlace{part.End, place.Skip + taken}.String()
	case part.More:
		r.Next = mcpLogPlace{part.Start, 0}.String()
	}
	if r.Next != "" {
		q.leave("There are older lines. To get them, call this again with the same arguments and before %q. That answer may have no lines and only another next_before.", r.Next)
	}
	return r, nil
}

type mcpCheck struct {
	Account *mcpRef `json:"account,omitempty"` // missing if it is about all
	Name    string  `json:"name"`
	State   string  `json:"state"` // problem, unknown or ok
	Code    string  `json:"code"`
	Text    string  `json:"text"`
	Advice  string  `json:"advice_for_the_user,omitempty"`
}

func (q *mcpQuery) checkSetup() (any, error) {
	var checks protocol.CheckResult
	if err := q.call(protocol.MethodCheck, protocol.CheckParams{ClientVersion: q.version}, &checks); err != nil {
		return nil, err
	}
	if q.all() != nil { // the others may say something about other accounts
		checks.Checks = slices.DeleteFunc(checks.Checks, func(c protocol.Check) bool { return c.Account == "" || !q.may.account(c.Account) })
		q.leave("This token is only for some accounts, so only their checks are shown.")
	}
	slices.SortStableFunc(checks.Checks, func(a, b protocol.Check) int { return words.Rank(a.State) - words.Rank(b.State) })
	entries, page := mcpEntries(q, checks.Checks, func(c protocol.Check) mcpCheck {
		m := mcpCheck{
			Name: q.text.name(c.Name), State: q.text.name(c.State), Code: q.text.name(c.Code),
			Text: q.text.text(c.Text), Advice: q.text.text(c.Advice),
		}
		if c.Account != "" {
			ref := q.ref(c.Account, "")
			if at := slices.IndexFunc(q.accounts, func(a protocol.Account) bool { return a.ID == c.Account }); at >= 0 {
				ref = q.ref(c.Account, q.accounts[at].Name)
			}
			m.Account = &ref
		}
		return m
	})
	return struct {
		Checks []mcpCheck `json:"checks"`
		Page   mcpPage    `json:"page"`
	}{entries, page}, nil
}

// httpText says that the HTTP proxy is off instead of showing an empty address.
func (q *mcpQuery) httpText(a protocol.Account) string {
	if a.HTTPAddr == "" {
		return "off"
	}
	return q.text.name(a.HTTPAddr)
}

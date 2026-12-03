package agents

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// mcpTool is one tool, as tools/list shows it. Its schema is also what checks
// the arguments of a call.
type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Input       mcpSchema      `json:"inputSchema"`
	Annotations mcpAnnotations `json:"annotations"`

	// untrusted are the fields of its result that other devices, users or
	// programs can choose.
	untrusted []string
	// Class is never left out: without one, no level allows the tool.
	Class Class `json:"-"`
	// calls are all methods of the layer that it may call, see mcpQuery.call.
	calls []string
	// A tool of the class Read has run, and any other one plan.
	run  func(q *mcpQuery) (any, error)
	plan func(q *mcpQuery) (*mcpPlan, error)
	// outside says that it sends something to other devices or servers.
	outside bool
}

type mcpAnnotations struct {
	ReadOnly    bool `json:"readOnlyHint"`
	Destructive bool `json:"destructiveHint"`
	Idempotent  bool `json:"idempotentHint"`
	OpenWorld   bool `json:"openWorldHint"`
}

// annotations are only hints for clients. Nothing here relies on them. A tool
// without a known class is shown as the worst.
func annotations(class Class, outside bool) mcpAnnotations {
	switch class {
	case Read:
		return mcpAnnotations{ReadOnly: true, Idempotent: true, OpenWorld: outside}
	case Normal:
		return mcpAnnotations{OpenWorld: outside}
	}
	return mcpAnnotations{Destructive: true, OpenWorld: true}
}

type mcpSchema struct {
	Type       string                 `json:"type"` // always "object"
	Properties map[string]mcpProperty `json:"properties,omitempty"`
	Required   []string               `json:"required,omitempty"`
	Additional bool                   `json:"additionalProperties"` // always false
}

// mcpProperty is a text, a whole number with both limits, or true or false.
type mcpProperty struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
	Minimum     *int     `json:"minimum,omitempty"`
	Maximum     *int     `json:"maximum,omitempty"`
	Default     any      `json:"default,omitempty"`
}

// mcpInput is a schema with these properties. Those of other are added to them.
func mcpInput(required []string, properties map[string]mcpProperty, other ...map[string]mcpProperty) mcpSchema {
	all := maps.Clone(properties)
	for _, m := range other {
		maps.Copy(all, m)
	}
	return mcpSchema{Type: "object", Properties: all, Required: required}
}

var (
	mcpAccountArg = map[string]mcpProperty{
		"account": {Type: "string", Description: "ID or exact name of the account, from list_accounts. It is required if there are several accounts."},
	}
	mcpPageArgs = map[string]mcpProperty{
		"offset": {Type: "integer", Description: "How many entries to skip. Use page.next_offset of the last answer to continue.",
			Minimum: new(0), Maximum: new(1_000_000), Default: 0},
		"limit": {Type: "integer", Description: "How many entries to return at most.",
			Minimum: new(1), Maximum: new(200), Default: 50},
	}
)

var mcpTools = []mcpTool{{
	Name: "list_accounts", Title: "List accounts",
	Description: "List the TailSocks accounts of this computer: state, user, own address, exit node, proxy addresses and problem. " +
		"Use it first, to learn what exists and which account to name in the other tools.",
	Input:     mcpInput(nil, mcpPageArgs),
	untrusted: []string{"result.accounts[].user", "result.accounts[].exit_node.name", "result.accounts[].problem"},
	Class:     Read,
	run:       (*mcpQuery).listAccounts,
}, {
	Name: "get_health", Title: "Get an account's problems and warnings",
	Description: "Get what is wrong with one account: its state, its problem, the connection to its control server, and the warnings of its tailscaled. " +
		"Use it if something does not connect. For problems of the installation, such as busy ports, use check_setup.",
	Input: mcpInput(nil, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.problem", "result.control_server.reason", "result.tailnet_access.reason",
		"result.stopped_by_tailsocks", "result.warnings[].title", "result.warnings[].text"},
	Class: Read,
	run:   (*mcpQuery).health,
}, {
	Name: "list_devices", Title: "List devices",
	Description: "List the devices in one account's network, this computer too: name, ID, system, addresses, and whether they are online. " +
		"Use it to find a device. It contacts no device.",
	Input: mcpInput(nil, map[string]mcpProperty{
		"name":   {Type: "string", Description: "Only devices with this text in their name, in upper or lower case."},
		"online": {Type: "boolean", Description: "true for only those that are online, false for only those that are offline."},
	}, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.devices[].name", "result.devices[].os"},
	Class:     Read,
	run:       (*mcpQuery).devices,
}, {
	Name: "get_exit_nodes", Title: "Get exit nodes",
	Description: "Get one account's exit nodes: the selected one, those that can be selected, and the one that its tailscaled suggests. " +
		"It selects nothing and measures nothing. What protects the selected one is in get_exit_node_protection.",
	Input:     mcpInput(nil, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.selected.name", "result.exit_nodes[].name", "result.suggestion.name", "result.suggestion.reason"},
	Class:     Read, calls: []string{protocol.MethodAccountSuggest},
	run: (*mcpQuery).exitNodes,
}, {
	Name: "get_exit_node_protection", Title: "Get the exit node's protection",
	Description: "Get the settings of one account's kill switch, which stops traffic from going around the selected exit node, its exceptions, and what it does now. " +
		"Use it if an account has no internet with an exit node, or to find out what can go around it. " +
		"It is only about the account's proxies, not about the rest of this computer.",
	Input:     mcpInput(nil, mcpAccountArg),
	untrusted: []string{"result.exit_node.name"},
	Class:     Read,
	run:       (*mcpQuery).protection,
}, {
	Name: "get_device_path", Title: "Get the path to a device",
	Description: "Get how tailscaled reaches a device now: directly, through a relay, or not at all because nothing was sent lately. " +
		"It sends nothing to the device, so it cannot tell whether an idle device can be reached. Use it to find out why a connection is slow.",
	Input: mcpInput([]string{"device"}, map[string]mcpProperty{
		"device": {Type: "string", Description: "ID, full name or first part of the name of another device, from list_devices."},
	}, mcpAccountArg),
	untrusted: []string{"result.device.name", "result.relay"},
	Class:     Read, calls: []string{protocol.MethodAccountTraffic},
	run: (*mcpQuery).devicePath,
}, {
	Name: "list_file_transfers", Title: "List file transfers",
	Description: "List the files that one account receives, has received and sends with Taildrop: names, devices, sizes and states. " +
		"Use it if a file did not arrive. It never shows what is in the files or where they are saved.",
	Input: mcpInput(nil, map[string]mcpProperty{
		"direction": {Type: "string", Description: "Only these: \"incoming\" are on their way to this computer, \"received\" have ended, \"outgoing\" are all that were sent from here.",
			Enum: []string{mcpIncoming, mcpReceived, mcpOutgoing}},
	}, mcpAccountArg, mcpPageArgs),
	untrusted: []string{"result.problem", "result.files[].name", "result.files[].device", "result.files[].problem", "result.files[].note"},
	Class:     Read,
	run:       (*mcpQuery).transfers,
}, {
	Name: "read_logs", Title: "Read logs",
	Description: "Read the newest lines of one account's tailscaled log, or of the log of TailSocks' own background program. " +
		"Use it if get_health and check_setup do not explain a problem. Keys, passwords and private data are always hidden.",
	Input: mcpInput(nil, map[string]mcpProperty{
		"log": {Type: "string", Description: "\"account\" is the log of an account's tailscaled, \"layer\" that of the background program. \"layer\" belongs to no account, so leave account out.",
			Enum: []string{mcpLogAccount, mcpLogLayer}, Default: mcpLogAccount},
		"lines": {Type: "integer", Description: "How many lines to return at most.",
			Minimum: new(1), Maximum: new(200), Default: 50},
		"before": {Type: "string", Description: "Return the lines before this place: next_before of the last answer about the same log."},
	}, mcpAccountArg),
	untrusted: []string{"result.lines[]"},
	Class:     Read, calls: []string{protocol.MethodLogs},
	run: (*mcpQuery).logs,
}, {
	Name: "check_setup", Title: "Check the setup",
	Description: "Check the TailSocks installation for all accounts, like \"tailsocks doctor\": versions, rights and free space of the data folder, ports, and other VPN programs. " +
		"Problems come first. It takes up to about 10 seconds, changes nothing and sends nothing. The warnings of an account are in get_health.",
	Input:     mcpInput(nil, mcpPageArgs),
	untrusted: []string{"result.checks[].text"},
	Class:     Read, calls: []string{protocol.MethodCheck},
	run: (*mcpQuery).checkSetup,
}}

func init() {
	mcpTools = slices.Concat(mcpTools, mcpMoreTools, mcpActions, mcpMoreActions)
	for i := range mcpTools {
		mcpTools[i].Annotations = annotations(mcpTools[i].Class, mcpTools[i].outside)
	}
}

// mcpArgs has only arguments that fit the schema, as string, int or bool.
type mcpArgs map[string]any

func (a mcpArgs) text(name string) string {
	s, _ := a[name].(string)
	return s
}

func (a mcpArgs) number(name string) int {
	n, _ := a[name].(int)
	return n
}

// read checks the arguments of a call. Its errors only repeat names that are
// in the schema.
func (s mcpSchema) read(raw json.RawMessage) (mcpArgs, error) {
	wrong := func(format string, a ...any) error {
		return &failure{Code: "invalid_arguments", Message: fmt.Sprintf(format, a...)}
	}
	var in map[string]json.RawMessage
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, wrong("The arguments must be an object.")
		}
	}
	names := slices.Sorted(maps.Keys(s.Properties))
	for name := range in {
		if _, ok := s.Properties[name]; !ok {
			return nil, wrong("There is an unknown argument. This tool has: %s.", strings.Join(names, ", "))
		}
	}
	args := mcpArgs{}
	for _, name := range names {
		p, v := s.Properties[name], in[name]
		if p.Default != nil {
			args[name] = p.Default
		}
		// Some clients send null or "" for what is left out.
		given := len(v) > 0 && string(v) != "null" && string(v) != `""`
		if !given && slices.Contains(s.Required, name) {
			return nil, wrong("The argument %q is missing.", name)
		}
		if !given {
			continue
		}
		value, ok := p.read(v)
		if !ok {
			return nil, wrong("The argument %q must be %s.", name, p.want())
		}
		args[name] = value
	}
	return args, nil
}

func (p mcpProperty) read(raw json.RawMessage) (any, bool) {
	switch p.Type {
	case "integer":
		var f float64 // 1.0 is a whole number too
		err := json.Unmarshal(raw, &f)
		ok := err == nil && f == math.Trunc(f) && f >= float64(*p.Minimum) && f <= float64(*p.Maximum)
		return int(f), ok
	case "boolean":
		var b bool
		err := json.Unmarshal(raw, &b)
		return b, err == nil
	}
	var s string
	err := json.Unmarshal(raw, &s)
	return s, err == nil && (p.Enum == nil || slices.Contains(p.Enum, s))
}

func (p mcpProperty) want() string {
	switch {
	case p.Type == "integer":
		return fmt.Sprintf("a whole number from %d to %d", *p.Minimum, *p.Maximum)
	case p.Type == "boolean":
		return "true or false"
	case p.Enum != nil:
		return "one of: " + strings.Join(p.Enum, ", ")
	}
	return "a text"
}

package managed

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// setting is one that devices see, as remoteSetting in
// appctr/remote_policy.go. Those of Android that a computer never changes this
// way are missing, see docs/REMOTE.md.
type setting struct {
	key, kind string
	// The rights to set it to "true" or to any network, and to "false" or to
	// none. "" is never: that is only done here.
	on, off string
	// guard says that each change is undone unless it is confirmed.
	guard bool
}

var settings = []setting{
	{KeyDNS, "bool", "settings.accept_dns", "settings.accept_dns", true},
	{KeyRoutes, "bool", "settings.accept_routes", "settings.accept_routes", true},
	{KeyLAN, "bool", "", "settings.exit_node_lan_access.off", true},
	{KeyOfferExit, "bool", "settings.advertise_exit_node", "settings.advertise_exit_node.off", false},
	{KeyOfferNets, "cidrs", "settings.advertise_routes", "settings.advertise_routes.off", false},
	{keyFull, "bool", "", "settings.full_control.off", false},
	{keyClass, "text", "", "", false}, // Android knows no computers
	{keyAppVersion, "text", "", "", false},
}

// firstSettings are those that the first version of the managing side knows.
// It would show the others by their keys.
var firstSettings = []string{KeyDNS, KeyRoutes, KeyLAN, keyClass, keyAppVersion}

// settingAnswer is remoteSettingView in appctr/remote_server.go.
type settingAnswer struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Writable bool   `json:"writable"`
	Value    string `json:"value"`
	Only     string `json:"only,omitempty"`
	Needs    string `json:"needs,omitempty"`
	Guard    string `json:"guard,omitempty"`
	Error    string `json:"error,omitempty"`
}

// settings lists what can be read or changed.
func (m *Manager) settings(rq *request) (int, any) {
	s, err := m.host.Status(rq.ctx)
	if err != nil {
		return http.StatusServiceUnavailable, refusal{"unavailable", "tailscaled does not answer"}
	}
	values, err := m.host.Settings(rq.ctx)
	if err != nil {
		return http.StatusServiceUnavailable, refusal{"unavailable", "tailscaled does not answer"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	a := &m.store.data.Access
	values[keyFull], values[keyClass], values[keyAppVersion] = boolText(a.Full), "", remote.Clean(s.AppVersion, 64)
	out := []settingAnswer{}
	for _, one := range settings {
		if rq.modern || slices.Contains(firstSettings, one.key) {
			out = append(out, one.view(a, rq, values))
		}
	}
	return http.StatusOK, struct {
		Settings []settingAnswer `json:"settings"`
	}{out}
}

func (s setting) view(a *access, rq *request, values map[string]string) settingAnswer {
	value, known := values[s.key]
	v := settingAnswer{Key: s.key, Kind: s.kind, Value: value}
	if !known {
		v.Error = "unavailable"
		return v
	}
	may := func(right string) (bool, string) {
		if right == "" {
			return false, ""
		}
		why, _ := a.may(rightOf(right), rq.class, rq.modern)
		return why == "", why
	}
	on, why := may(s.on)
	off, _ := may(s.off)
	if v.Writable = on || off; !v.Writable || !rq.modern {
		return v
	}
	if s.guard {
		v.Guard = "always"
	}
	if !on && s.kind == "bool" {
		v.Only = "false"
	}
	// A list that may only be cleared has no other word for it.
	if strings.HasPrefix(why, "op_needs_full") || !on && s.kind == "cidrs" {
		v.Needs = "full"
	}
	return v
}

func boolText(on bool) string {
	if on {
		return "true"
	}
	return "false"
}

const (
	maxNets     = 16
	maxNetsText = 1024
)

// networks returns a list of networks in one form and order, so that the same
// ones are the same value. The default routes are another setting: being an
// exit node. See remoteRoutesValue in appctr/remote_device.go.
func networks(text string) (string, bool) {
	if strings.TrimSpace(text) == "" {
		return "", true
	}
	if len(text) > maxNetsText {
		return "", false
	}
	var all []netip.Prefix
	for part := range strings.SplitSeq(text, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil || p.Bits() == 0 {
			return "", false
		}
		all = append(all, p.Masked())
	}
	out := Networks(all)
	return out, strings.Count(out, ",") < maxNets
}

// Networks is the value for these networks.
func Networks(all []netip.Prefix) string {
	var out []string
	for _, p := range all {
		out = append(out, p.String())
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), ",")
}

// setSetting changes one. Which way it goes decides about the right.
func (m *Manager) setSetting(rq *request) (int, any) {
	var in struct {
		Key   string `json:"key"`
		Value string `json:"value"`
		Guard bool   `json:"guard"`
	}
	if !decode(rq.body, &in) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	at := slices.IndexFunc(settings, func(s setting) bool { return s.key == in.Key && s.on+s.off != "" })
	if at < 0 {
		return m.refuse(rq, "setting_unknown: "+remote.Clean(in.Key, 40), refusal{"forbidden", "this setting cannot be changed from another device"})
	}
	s, value := settings[at], in.Value
	if s.kind == "cidrs" {
		var ok bool
		if value, ok = networks(in.Value); !ok {
			return http.StatusBadRequest, refusal{"bad_request", "not a value for this setting"}
		}
	} else if value != "true" && value != "false" {
		return http.StatusBadRequest, refusal{"bad_request", "not a value for this setting"}
	}
	right := s.on
	if value == "false" || value == "" {
		right = s.off
	}
	detail := s.key + "=" + value
	if right == "" {
		return m.refuse(rq, "setting_only_at_device: "+detail, refusal{"forbidden", "that way round, only at this computer"})
	}
	if s.key == keyFull {
		return m.endFull(rq, right, detail)
	}
	return m.makeChange(rq, func() (wanted, int, any) {
		w := wanted{key: s.key, right: right, to: Value{Text: value}, op: protocol.ManagedSetting, detail: detail}
		w.forGood = !rightOf(right).guarded
		return w, 0, nil
	})
}

func (m *Manager) refuse(rq *request, why string, answer refusal) (int, any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.denied(rq.caller, rq.class.String(), why)
	return http.StatusForbidden, answer
}

// endFull gives full control up. Only the user can give it again. An open
// change that needed it is undone.
func (m *Manager) endFull(rq *request, right, detail string) (int, any) {
	defer m.changed()
	m.mu.Lock()
	defer m.mu.Unlock()
	if status, why := m.authorize(rq); status != 0 {
		return status, why
	}
	if why, answer := m.store.data.Access.may(rightOf(right), rq.class, rq.modern); why != "" {
		m.denied(rq.caller, rq.class.String(), why)
		return http.StatusForbidden, answer
	}
	m.store.data.Access.Full = false
	m.store.add(protocol.ManagedEvent{
		Op: protocol.ManagedSetting, Node: rq.caller.Node, Name: rq.caller.Name, Class: rq.class.String(), Detail: detail, OK: true,
	})
	if err := m.removed(); err != nil {
		return http.StatusInternalServerError, refusal{"not_saved", "full control is off, but it could not be written to the disk yet"}
	}
	return http.StatusOK, struct{}{}
}

const actionRelays = "reconnect_relays"

// action makes tailscaled connect to its relays again. It changes nothing
// that stays, so there is nothing to undo, and the account is not restarted.
func (m *Manager) action(rq *request) (int, any) {
	var in struct {
		Action string `json:"action"`
	}
	if !decode(rq.body, &in) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	if in.Action != actionRelays {
		return m.refuse(rq, "action_unknown: "+remote.Clean(in.Action, 40), refusal{"forbidden", "a computer does not do this for other devices"})
	}
	if !m.relays.allow("") { // it was just done
		return http.StatusOK, struct{}{}
	}
	defer m.changed()
	unlock, err := m.host.Lock(rq.ctx)
	if err != nil {
		return unchanged(http.StatusServiceUnavailable, "unavailable", "the account is busy or does not run")
	}
	defer unlock()
	if status, why := m.askAgain(rq); status != 0 {
		return status, why
	}
	m.mu.Lock()
	status, why := m.authorize(rq)
	m.mu.Unlock()
	if status != 0 {
		return status, why
	}
	err = m.host.ReconnectRelays(rq.ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.note(protocol.ManagedEvent{
		Op: protocol.ManagedAction, Node: rq.caller.Node, Name: rq.caller.Name, Class: rq.class.String(), Detail: in.Action, OK: err == nil,
	})
	if err != nil {
		return http.StatusConflict, refusal{"refused", remote.Clean(err.Error(), 200)}
	}
	return http.StatusOK, struct{}{}
}

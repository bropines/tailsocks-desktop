package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The rules are those of Android's core/RemoteClientModels.kt and
// ui/RemoteManageController.kt, and of appctr/remote_guard.go. Unlike there,
// only a person confirms a change.

const maxExitNodes = 2000

// guard is how the device writes it: with seconds in the answer to a change,
// and with left in its status.
type guard struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Seconds int64  `json:"seconds"`
	Left    int64  `json:"left"`
	After   int64  `json:"after"`
}

// view is nil for a guard that can't be confirmed, or without one.
func (g *guard) view() *protocol.RemoteGuard {
	if g == nil || !IsNodeID(g.ID) || len(g.ID) > 32 {
		return nil
	}
	left := min(max(g.Seconds, g.Left, 0), 3600)
	return &protocol.RemoteGuard{ID: g.ID, Key: Clean(g.Key, 40), Left: left, After: min(max(g.After, 0), left)}
}

// setting is how the device writes it.
type setting struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Writable bool   `json:"writable"`
	Value    string `json:"value"`
	Error    string `json:"error"`
	Only     string `json:"only"`  // the one value that we may set now
	Needs    string `json:"needs"` // "full" or "files"
	Guard    string `json:"guard"` // "optional" or "always"
}

// settings are those that this version has words for, in this order. The
// first version of the device's side has only the first ones.
var settings = []struct {
	key, kind string
	first     bool
}{
	{"accept_dns", "bool", true},
	{"accept_routes", "bool", true},
	{"exit_node_lan_access", "bool", true},
	{"tun_mode", "bool", false},
	{"auto_reconnect", "bool", false},
	{"auto_start", "bool", false},
	{"keep_awake", "bool", false},
	{"advertise_exit_node", "bool", false},
	{"advertise_routes", "cidrs", false},
	{"taildrive_enabled", "bool", false},
	{"taildrive_proxy_enabled", "bool", false},
	{"full_control", "bool", false},
}

func fits(kind, value string) bool {
	if kind == "cidrs" {
		_, ok := networks(value)
		return ok
	}
	return one(value, "true", "false") != ""
}

// networks returns a list of networks in one form. The two default routes are
// another setting: being an exit node. Like appctr's remoteRoutesValue.
func networks(value string) (string, bool) {
	if len(value) > 1024 {
		return "", false
	}
	var out []string
	for part := range strings.FieldsFuncSeq(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		p, err := netip.ParsePrefix(part)
		if err != nil || p.Bits() == 0 {
			return "", false
		}
		if text := p.Masked().String(); !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	return strings.Join(out, ","), len(out) <= maxRoutes
}

// view also says why it can't be changed. The device refuses it too.
func (r setting) view(s *status) protocol.RemoteSetting {
	v := protocol.RemoteSetting{Key: r.Key, Kind: r.Kind}
	_, denied := s.allows(ops[slices.IndexFunc(ops, func(o op) bool { return o.name == protocol.RemoteOpSetting })])
	if r.Error != "" || !fits(r.Kind, r.Value) {
		v.Lock = protocol.RemoteLockUnknown
		return v
	}
	v.Value = r.Value
	switch {
	case r.Needs == "files":
		v.Lock = protocol.RemoteLockFilesClosed
		if s.You.Class != protocol.RemoteOwner {
			v.Lock = protocol.RemoteLockOwnerOnly
		}
	case denied != "":
		v.Lock = protocol.RemoteLockOwnerOnly
	case !r.Writable:
		v.Lock = protocol.RemoteLockReadOnly
	case r.Only == "" || r.Value != r.Only:
	case r.Needs == "full":
		v.Lock = protocol.RemoteLockNeedsFull
	case r.Only == "true":
		v.Lock = protocol.RemoteLockOffAtDevice
	default:
		v.Lock = protocol.RemoteLockOnAtDevice
	}
	if v.Lock != "" {
		return v
	}
	v.ClearOnly = r.Kind == "cidrs" && r.Only == "" && r.Needs == "full"
	v.OneWay = r.Only != "" || v.ClearOnly
	v.Guarded = r.Guard == "always" || r.Guard == "optional" && s.has("guard")
	return v
}

// settings returns what the device has told, and how we show it.
func (c *Client) settings(ctx context.Context, node, token string, s *status) (raw []setting, all []protocol.RemoteSetting, err error) {
	var got struct {
		Settings []setting `json:"settings"`
	}
	if err := c.get(ctx, node, token, "/v1/settings", &got); err != nil {
		return nil, nil, err
	}
	for _, known := range settings {
		if s.Caps == nil && !known.first {
			continue
		}
		at := slices.IndexFunc(got.Settings, func(r setting) bool { return r.Key == known.key && r.Kind == known.kind })
		if at >= 0 {
			raw = append(raw, got.Settings[at])
			all = append(all, got.Settings[at].view(s))
		}
	}
	return raw, all, nil
}

// Choices asks for what can be chosen: for the status, the exit nodes and the
// settings.
func (c *Client) Choices(ctx context.Context, node, token string) (p protocol.RemoteChoices, err error) {
	s, err := c.status(ctx, node, token)
	if err != nil {
		return p, err
	}
	var got struct {
		Nodes []exitNode `json:"nodes"`
	}
	if err := c.get(ctx, node, token, "/v1/exit-nodes", &got); err != nil {
		return p, err
	}
	if _, p.Settings, err = c.settings(ctx, node, token, s); err != nil {
		return protocol.RemoteChoices{}, err
	}
	p.Guarded, p.Current = s.has("guard"), s.current()
	for _, n := range got.Nodes[:min(len(got.Nodes), maxExitNodes)] {
		if IsNodeID(n.ID) {
			p.ExitNodes = append(p.ExitNodes, protocol.RemoteChoice{RemoteExitNode: n.view(), Suggested: n.Suggested})
		}
	}
	return p, nil
}

// Change makes one change, at most once. If it is not as the user was told,
// nothing is sent.
func (c *Client) Change(ctx context.Context, token string, p protocol.RemoteChangeParams) (protocol.RemoteChanged, error) {
	switch p.What {
	case protocol.RemoteSetExitNode:
		return c.setExitNode(ctx, token, p)
	case protocol.RemoteSetSetting:
		return c.setSetting(ctx, token, p)
	case protocol.RemoteReconnect:
		if _, err := c.allowed(ctx, p.Node, token, protocol.RemoteOpAction); err != nil {
			return protocol.RemoteChanged{}, err
		}
		_, err := c.post(ctx, p.Node, token, "/v1/actions", map[string]string{"action": "reconnect"})
		return protocol.RemoteChanged{}, err
	case protocol.RemoteReconnectRelays:
		s, err := c.allowed(ctx, p.Node, token, protocol.RemoteOpAction)
		if err != nil {
			return protocol.RemoteChanged{}, err
		}
		if !s.has("relays") {
			return protocol.RemoteChanged{}, Refuse(protocol.RemoteNotSupported, "")
		}
		_, err = c.post(ctx, p.Node, token, "/v1/actions", map[string]string{"action": "reconnect_relays"})
		return protocol.RemoteChanged{}, err
	case protocol.RemoteIdentify:
		return c.identify(ctx, p.Node, token)
	case protocol.RemoteAskPermission:
		return c.askPermission(ctx, p.Node, token, p.Key)
	case protocol.RemoteAskFullRights:
		return c.askFullRights(ctx, p.Node, token, p.Value)
	case protocol.RemoteDeleteFile:
		return c.deleteFile(ctx, p.Node, token, p.Key)
	case protocol.RemoteSaveReceived:
		return c.saveReceived(ctx, p.Node, token)
	case protocol.RemoteResetReceive:
		return c.resetReceive(ctx, p.Node, token)
	case protocol.RemoteFetchFile:
		return c.fetchFile(ctx, p.Node, token, p.Key)
	case protocol.RemoteAddShare:
		return c.addShare(ctx, p.Node, token, p.Key, p.Value)
	case protocol.RemoteRemoveShare:
		return c.removeShare(ctx, p.Node, token, p.Key)
	}
	return protocol.RemoteChanged{}, Refuse(protocol.RemoteNotSupported, "")
}

// post asks for a change. Only a 200 is an answer.
func (c *Client) post(ctx context.Context, node, token, path string, body any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	a, err := c.do(ctx, node, request{path: path, token: token, body: string(b), post: true, changes: true})
	if err != nil {
		return nil, err
	}
	if a.status != http.StatusOK {
		return a.body, refusal(a, true)
	}
	return a.body, nil
}

// change is a change that may be guarded. guarded is whether we have asked
// for that, or the device always does it.
func (c *Client) change(ctx context.Context, node, token, path string, body any, guarded bool) (out protocol.RemoteChanged, err error) {
	raw, err := c.post(ctx, node, token, path, body)
	if err != nil && AsRefusal(err).Code != protocol.RemotePending {
		return out, err
	}
	var got struct {
		Guard *guard `json:"guard"`
	}
	if raw = bytes.TrimSpace(raw); len(raw) > 0 && json.Unmarshal(raw, &got) != nil && err == nil {
		r := Refuse(protocol.RemoteGarbled, "")
		r.Unknown = true
		return out, r
	}
	out.Guard = got.Guard.view()
	out.Unguarded = err == nil && guarded && out.Guard == nil
	return out, err // with RemotePending, the change may still be made
}

func (c *Client) setExitNode(ctx context.Context, token string, p protocol.RemoteChangeParams) (out protocol.RemoteChanged, err error) {
	if p.Value != "" && !IsNodeID(p.Value) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	s, err := c.allowed(ctx, p.Node, token, protocol.RemoteOpExitNode)
	if err != nil {
		return out, err
	}
	now := ""
	if n := s.current(); n != nil {
		now = n.ID
	}
	if now != p.Was || s.has("guard") != p.Guarded {
		return out, Refuse(protocol.RemoteStale, "")
	}
	// The first version takes a field that it does not know for an error.
	return c.change(ctx, p.Node, token, "/v1/exit-node", struct {
		ID    string `json:"id"`
		Guard bool   `json:"guard,omitempty"`
	}{p.Value, p.Guarded}, p.Guarded)
}

func (c *Client) setSetting(ctx context.Context, token string, p protocol.RemoteChangeParams) (out protocol.RemoteChanged, err error) {
	s, err := c.allowed(ctx, p.Node, token, protocol.RemoteOpSetting)
	if err != nil {
		return out, err
	}
	raw, all, err := c.settings(ctx, p.Node, token, s)
	if err != nil {
		return out, err
	}
	at := slices.IndexFunc(all, func(v protocol.RemoteSetting) bool { return v.Key == p.Key })
	if at < 0 {
		return out, Refuse(protocol.RemoteNotSupported, "")
	}
	now, told := all[at], raw[at]
	if now.Kind == "cidrs" {
		value, ok := networks(p.Value)
		if !ok {
			return out, Refuse(protocol.RemoteBadValue, "")
		}
		p.Value = value
	}
	switch {
	case !fits(now.Kind, p.Value):
		return out, Refuse(protocol.RemoteBadValue, "")
	case now.Lock == protocol.RemoteLockNeedsFull, now.ClearOnly && p.Value != "":
		return out, Refuse(protocol.RemoteNeedsFull, "")
	case now.Lock == protocol.RemoteLockFilesClosed:
		return out, Refuse(protocol.RemoteFilesClosed, "")
	case now.Lock == protocol.RemoteLockOffAtDevice, now.Lock == protocol.RemoteLockOnAtDevice:
		return out, Refuse(protocol.RemoteLocalOnly, "")
	case now.Lock != "":
		return out, Refuse(protocol.RemoteForbidden, "")
	case told.Only != "" && p.Value != told.Only:
		return out, Refuse(protocol.RemoteLocalOnly, "")
	case now.Value != p.Was || now.Guarded != p.Guarded:
		return out, Refuse(protocol.RemoteStale, "")
	}
	return c.change(ctx, p.Node, token, "/v1/settings", struct {
		Key   string `json:"key"`
		Value string `json:"value"`
		Guard bool   `json:"guard,omitempty"`
	}{p.Key, p.Value, now.Guarded && told.Guard == "optional"}, now.Guarded)
}

func (c *Client) identify(ctx context.Context, node, token string) (out protocol.RemoteChanged, err error) {
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpIdentify); err != nil {
		return out, err
	}
	raw, err := c.post(ctx, node, token, "/v1/identify", struct{}{})
	if err != nil {
		return out, err
	}
	out.Shown, err = decodeShown(raw, "")
	return out, err
}

func (c *Client) askPermission(ctx context.Context, node, token, permission string) (out protocol.RemoteChanged, err error) {
	if !slices.Contains(askablePermissions, permission) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpPermission); err != nil {
		return out, err
	}
	raw, err := c.post(ctx, node, token, "/v1/permissions/request", map[string]string{"permission": permission})
	if err != nil {
		return out, err
	}
	out.Shown, err = decodeShown(raw, permission)
	return out, err
}

var elevateLengths = []int64{900, 3600, 28800, 0}

func (c *Client) askFullRights(ctx context.Context, node, token, value string) (out protocol.RemoteChanged, err error) {
	secs, err := strconv.ParseInt(value, 10, 64)
	if err != nil || !slices.Contains(elevateLengths, secs) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	s, err := c.allowed(ctx, node, token, protocol.RemoteOpElevate)
	if err != nil {
		return out, err
	}
	if s.You.Elevated != nil {
		return out, Refuse(protocol.RemoteForbidden, "")
	}
	raw, err := c.post(ctx, node, token, "/v1/elevate/request", map[string]int64{"seconds": secs})
	if err != nil {
		return out, err
	}
	out.Shown, err = decodeShown(raw, "")
	return out, err
}

func (c *Client) deleteFile(ctx context.Context, node, token, name string) (out protocol.RemoteChanged, err error) {
	if !fileNameOK(name) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpDeleteFile); err != nil {
		return out, err
	}
	_, err = c.post(ctx, node, token, "/v1/files/delete", map[string]string{"name": name})
	return out, err
}

func (c *Client) saveReceived(ctx context.Context, node, token string) (out protocol.RemoteChanged, err error) {
	s, err := c.allowed(ctx, node, token, protocol.RemoteOpAction)
	if err != nil {
		return out, err
	}
	if !s.has("save") {
		return out, Refuse(protocol.RemoteNotSupported, "")
	}
	_, err = c.post(ctx, node, token, "/v1/actions", map[string]string{"action": "save_received"})
	return out, err
}

func (c *Client) resetReceive(ctx context.Context, node, token string) (out protocol.RemoteChanged, err error) {
	s, err := c.allowed(ctx, node, token, protocol.RemoteOpAction)
	if err != nil {
		return out, err
	}
	if !s.has("report") {
		return out, Refuse(protocol.RemoteNotSupported, "")
	}
	_, err = c.post(ctx, node, token, "/v1/actions", map[string]string{"action": "receive_folder_default"})
	return out, err
}

func (c *Client) fetchFile(ctx context.Context, node, token, remotePath string) (out protocol.RemoteChanged, err error) {
	if !storagePathOK(remotePath) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpStorageSend); err != nil {
		return out, err
	}
	raw, err := c.post(ctx, node, token, "/v1/storage/send", map[string]string{"path": remotePath})
	if err != nil {
		return out, err
	}
	var got struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if json.Unmarshal(raw, &got) != nil {
		r := Refuse(protocol.RemoteGarbled, "")
		r.Unknown = true
		return out, r
	}
	id, name := Clean(got.ID, 32), Clean(got.Name, 255)
	if id == "" || name == "" {
		r := Refuse(protocol.RemoteGarbled, "")
		r.Unknown = true
		return out, r
	}
	out.Fetch = &protocol.RemoteFetch{
		ID: id, Name: name, Size: max(got.Size, 0), State: "sending",
	}
	return out, nil
}

func (c *Client) addShare(ctx context.Context, node, token, name, remotePath string) (out protocol.RemoteChanged, err error) {
	if !shareNameOK(name) || !storagePathOK(remotePath) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpSharesAdd); err != nil {
		return out, err
	}
	_, err = c.post(ctx, node, token, "/v1/shares/add", map[string]string{"name": name, "path": remotePath})
	return out, err
}

func (c *Client) removeShare(ctx context.Context, node, token, name string) (out protocol.RemoteChanged, err error) {
	if !shareNameOK(name) {
		return out, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpSharesRemove); err != nil {
		return out, err
	}
	_, err = c.post(ctx, node, token, "/v1/shares/remove", map[string]string{"name": name})
	return out, err
}

func decodeShown(raw []byte, wantPermission string) (string, error) {
	var got struct {
		Permission string `json:"permission"`
		Result     string `json:"result"`
	}
	if json.Unmarshal(raw, &got) == nil && (wantPermission == "" || got.Permission == "" || got.Permission == wantPermission) {
		if shown := shownResult(got.Result); shown != "" {
			return shown, nil
		}
	}
	r := Refuse(protocol.RemoteGarbled, "")
	r.Unknown = true
	return "", r
}

// Confirm keeps a change. It first asks for the status, through its own new
// connection: that shows that the device can still be reached after the
// change. If there is no such answer, nothing is confirmed, and the device
// takes the change back.
func (c *Client) Confirm(ctx context.Context, node, token, id string) error {
	s, err := c.status(ctx, node, token)
	if err != nil {
		return err
	}
	g := s.Guard.view()
	switch {
	case g == nil || g.ID != id || g.Left == 0:
		return Refuse(protocol.RemoteNoGuard, "")
	case g.After > 0:
		r := Refuse(protocol.RemoteTooEarly, "")
		r.After = g.After
		return r
	}
	_, err = c.post(ctx, node, token, "/v1/confirm", map[string]string{"id": id})
	if err != nil && AsRefusal(err).Code == protocol.RemoteNotFound {
		return Refuse(protocol.RemoteNoGuard, "")
	}
	return err
}

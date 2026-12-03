package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The rules of what is offered, and of what is not known, are ManagedAccess in
// Android's core/RemoteClientModels.kt. The limits are those of the device.

const (
	maxRoutes        = 16
	maxHealth        = 10
	maxLines         = 1000
	maxLine          = 601 // the device adds an ellipsis to 600
	maxSeconds       = 366 * 24 * 60 * 60
	maxFiles         = 1000
	maxSaved         = 10
	maxFolders       = 50
	maxStorageRoots  = 16
	maxStorageOffset = 1 << 20
	maxStorageItems  = 500
)

// exitNode is how the device writes one. The rest of its fields are not needed.
type exitNode struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Online    bool   `json:"online"`
	Suggested bool   `json:"suggested"`
	Country   string `json:"country"`
	City      string `json:"city"`
}

func (n exitNode) view() protocol.RemoteExitNode {
	place := slices.DeleteFunc([]string{Clean(n.City, 64), Clean(n.Country, 64)}, func(s string) bool { return s == "" })
	return protocol.RemoteExitNode{ID: n.ID, Name: Clean(n.Name, 64), Place: strings.Join(place, ", "), Online: n.Online}
}

// status is how the device writes it. Fields that the first version of its
// side did not have are missing there, and unknown ones are left out.
type status struct {
	BackendState string    `json:"backendState"`
	Version      string    `json:"version"`
	AppVersion   string    `json:"appVersion"`
	NodeID       string    `json:"nodeId"`
	ExitNode     *exitNode `json:"exitNode"`
	Health       []string  `json:"health"`
	You          struct {
		Class    string   `json:"class"`
		Left     *int64   `json:"left"`
		Can      []string `json:"can"`
		Elevated *struct {
			Left    int64 `json:"left"`
			Full    bool  `json:"full"`
			NoFiles bool  `json:"noFiles"`
		} `json:"elevated"`
	} `json:"you"`
	Guard *guard `json:"guard"`
	Fetch *struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Size  int64  `json:"size"`
		State string `json:"state"`
		Error string `json:"error"`
		Age   int64  `json:"age"`
	} `json:"fetch"`
	Caps   []string `json:"caps"` // nil is the first version
	Level  string   `json:"level"`
	Files  string   `json:"files"`
	Device *struct {
		Model     string `json:"model"`
		Android   string `json:"android"`
		Mode      string `json:"mode"`
		KeyExpiry int64  `json:"keyExpiry"`
	} `json:"device"`
	Advertise *struct {
		ExitNode struct {
			On       bool `json:"on"`
			Approved bool `json:"approved"`
		} `json:"exitNode"`
		Routes []struct {
			CIDR     string `json:"cidr"`
			Approved bool   `json:"approved"`
		} `json:"routes"`
	} `json:"advertise"`
	App *appReport `json:"app"`
}

type appReport struct {
	Permissions []struct {
		ID    string `json:"id"`
		State string `json:"state"`
		Ask   bool   `json:"ask"`
	} `json:"permissions"`
	Asked *struct {
		ID     string `json:"id"`
		Result string `json:"result"`
		Age    int64  `json:"age"`
	} `json:"asked"`
	Receive *struct {
		State   string `json:"state"`
		Folder  string `json:"folder"`
		Reset   bool   `json:"reset"`
		Free    int64  `json:"free"`
		Waiting int    `json:"waiting"`
	} `json:"receive"`
	Saved []struct {
		Name   string `json:"name"`
		Size   int64  `json:"size"`
		Time   int64  `json:"time"`
		Folder string `json:"folder"`
	} `json:"saved"`
	Folders []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	} `json:"folders"`
	FolderCount int `json:"folderCount"`
}

var (
	knownPermissions   = []string{"storage", "notifications", "battery", "vpn", "alarms", "install", "autostart"}
	askablePermissions = []string{"storage", "notifications", "battery", "alarms", "install", "autostart"}
)

func shownResult(s string) string {
	switch s {
	case "shown", "notified":
		return s
	case "waiting", "unseen":
		return "waiting"
	}
	return ""
}

var knownCaps = []string{
	"report", "permissions", "oneway", "suggest", "can", "device", "guard", "mode",
	"identify", "relays", "save", "storage", "shares", "advertise", "diag", "elevate", "files",
}

func (s *status) has(capability string) bool { return slices.Contains(s.Caps, capability) }

// op is what the device can be asked to do.
type op struct {
	name string
	// cap is what the device must have for it. The first version already had
	// those without one.
	cap string
	// What it takes: an owner, full control, network access to files, or only a guest.
	owner, full, files, guestOnly bool
}

var ops = []op{
	{name: protocol.RemoteOpExitNode},
	{name: protocol.RemoteOpSetting, owner: true},
	{name: protocol.RemoteOpAction, owner: true},
	{name: protocol.RemoteOpIdentify, cap: "identify"},
	{name: protocol.RemoteOpPermission, cap: "permissions", owner: true},
	{name: protocol.RemoteOpElevate, cap: "elevate", guestOnly: true},
	{name: protocol.RemoteOpFiles},
	{name: protocol.RemoteOpDeleteFile, owner: true},
	{name: protocol.RemoteOpFolders, cap: "report", owner: true, files: true},
	{name: protocol.RemoteOpSharesRemove, cap: "shares", owner: true, files: true},
	{name: protocol.RemoteOpSharesAdd, cap: "shares", owner: true, full: true, files: true},
	{name: protocol.RemoteOpStorageList, cap: "storage", owner: true, full: true, files: true},
	{name: protocol.RemoteOpStorageSend, cap: "storage", owner: true, full: true, files: true},
	{name: protocol.RemoteOpReport, cap: "diag", owner: true, full: true, files: true},
	{name: protocol.RemoteOpLog, cap: "diag", owner: true, full: true, files: true},
}

// allows reports whether the device can do it at all, and why we may not do
// it now, or "". The device decides it again with each request.
func (s *status) allows(o op) (offered bool, denied string) {
	if o.cap != "" && !s.has(o.cap) {
		return false, protocol.RemoteNotSupported
	}
	if o.guestOnly && s.You.Class != protocol.RemoteGuest {
		return false, protocol.RemoteForbidden
	}
	owner := s.You.Class == protocol.RemoteOwner
	// Only a device that says it tells these, tells them.
	told := s.has("can")
	basic := told && s.Level == "basic"
	closed := s.has("files") && s.Files == "closed"
	allowed := (owner || !o.owner) && !(o.full && basic) && !(o.files && closed)
	if o.guestOnly {
		allowed = s.You.Elevated == nil
	}
	if told && s.You.Can != nil {
		allowed = slices.Contains(s.You.Can, o.name)
	}
	switch {
	case allowed:
		return true, ""
	case owner && o.files && closed: // first: it also closes what full control would open
		return true, protocol.RemoteFilesClosed
	case owner && o.full && basic:
		return true, protocol.RemoteNeedsFull
	}
	return true, protocol.RemoteForbidden
}

// one returns s if it is one of all, and else "", which is not known.
func one(s string, all ...string) string {
	if slices.Contains(all, s) {
		return s
	}
	return ""
}

// current is the exit node in use, or nil.
func (s *status) current() *protocol.RemoteExitNode {
	if s.ExitNode == nil || !IsNodeID(s.ExitNode.ID) {
		return nil
	}
	v := s.ExitNode.view()
	return &v
}

func (s *status) view() *protocol.RemoteStatus {
	v := &protocol.RemoteStatus{
		State: Clean(s.BackendState, 32), Version: Clean(s.Version, 64), AppVersion: Clean(s.AppVersion, 64),
		Class: s.You.Class, Left: -1, Ops: []protocol.RemoteOp{}, Guard: s.Guard.view(),
	}
	if s.You.Left != nil {
		v.Left = min(max(*s.You.Left, -1), maxSeconds)
	}
	if e := s.You.Elevated; e != nil && s.has("elevate") {
		v.RightsLeft = min(max(e.Left, 0), maxSeconds)
		v.RightsFull, v.RightsNoFiles = e.Full, e.NoFiles
	}
	if s.has("can") {
		v.Level = one(s.Level, "basic", "full")
	}
	if s.has("files") {
		v.Files = one(s.Files, "open", "closed")
	}
	v.ExitNode = s.current()
	for _, text := range s.Health[:min(len(s.Health), maxHealth)] {
		if text = Clean(text, 300); text != "" {
			v.Health = append(v.Health, text)
		}
	}
	for _, o := range ops {
		if offered, denied := s.allows(o); offered {
			v.Ops = append(v.Ops, protocol.RemoteOp{Op: o.name, Denied: denied})
		}
	}
	for _, c := range s.Caps {
		if slices.Contains(knownCaps, c) && !slices.Contains(v.Caps, c) {
			v.Caps = append(v.Caps, c)
		}
	}
	if d := s.Device; d != nil && s.has("device") {
		v.Model, v.Android, v.Mode = Clean(d.Model, 64), Clean(d.Android, 16), one(d.Mode, "proxy", "tun", "root")
		v.KeyExpiry = max(d.KeyExpiry, 0)
	}
	if a := s.Advertise; a != nil {
		v.Advertise = &protocol.RemoteAdvertise{ExitNode: a.ExitNode.On, Approved: a.ExitNode.On && a.ExitNode.Approved}
		for _, r := range a.Routes[:min(len(a.Routes), maxRoutes)] {
			if p, err := netip.ParsePrefix(r.CIDR); err == nil {
				v.Advertise.Routes = append(v.Advertise.Routes, protocol.RemoteRoute{Network: p.String(), Approved: r.Approved})
			}
		}
	}
	if f := s.Fetch; f != nil && s.has("storage") {
		if id, name := Clean(f.ID, 32), Clean(f.Name, 255); id != "" && name != "" {
			state := one(f.State, "sending", "sent", "failed")
			if state == "" {
				state = "unknown"
			}
			v.Fetch = &protocol.RemoteFetch{
				ID: id, Name: name, Size: max(f.Size, 0), State: state,
				Error: Clean(f.Error, 200), Age: min(max(f.Age, 0), maxSeconds),
			}
		}
	}
	if a := s.App; a != nil && s.has("report") {
		_, permDenied := s.allows(ops[slices.IndexFunc(ops, func(o op) bool { return o.name == protocol.RemoteOpPermission })])
		mayAsk := permDenied == ""
		for _, id := range knownPermissions {
			for _, p := range a.Permissions {
				if p.ID != id {
					continue
				}
				state := one(p.State, "granted", "missing", "unknown", "na")
				if state == "" {
					state = "unknown"
				}
				ask := p.Ask && mayAsk && slices.Contains(askablePermissions, id) && (state == "missing" || state == "unknown")
				v.Permissions = append(v.Permissions, protocol.RemotePermission{ID: id, State: state, Ask: ask})
				break
			}
		}
		if a.Asked != nil && slices.Contains(askablePermissions, a.Asked.ID) {
			if res := shownResult(a.Asked.Result); res == "notified" || res == "waiting" {
				v.Asked = &protocol.RemoteAsked{ID: a.Asked.ID, Result: res, Age: min(max(a.Asked.Age, 0), maxSeconds)}
			}
		}
		if a.Receive != nil {
			state := one(a.Receive.State, "ready", "needs_access", "unavailable", "inbox")
			if state == "" {
				state = "unknown"
			}
			_, actionDenied := s.allows(ops[slices.IndexFunc(ops, func(o op) bool { return o.name == protocol.RemoteOpAction })])
			v.Receive = &protocol.RemoteReceive{
				State: state, Folder: Clean(a.Receive.Folder, 120),
				Reset:   a.Receive.Reset && actionDenied == "" && state != "ready" && state != "inbox" && state != "unknown",
				Free:    max(a.Receive.Free, -1),
				Waiting: min(max(a.Receive.Waiting, 0), maxFiles),
			}
		}
		for _, f := range a.Saved[:min(len(a.Saved), maxSaved)] {
			if name := Clean(f.Name, 255); name != "" {
				v.Saved = append(v.Saved, protocol.RemoteSavedFile{
					Name: name, Size: max(f.Size, 0), Time: max(f.Time, 0), Folder: Clean(f.Folder, 120),
				})
			}
		}
		_, foldersDenied := s.allows(ops[slices.IndexFunc(ops, func(o op) bool { return o.name == protocol.RemoteOpFolders })])
		if foldersDenied == "" {
			for _, f := range a.Folders[:min(len(a.Folders), maxFolders)] {
				if name, folderPath := Clean(f.Name, 64), Clean(f.Path, 255); name != "" && folderPath != "" {
					v.Folders = append(v.Folders, protocol.RemoteFolder{Name: name, Path: folderPath})
				}
			}
			v.FolderCount = min(max(a.FolderCount, len(v.Folders)), maxFolders)
		} else {
			v.FolderCount = min(max(a.FolderCount, 0), maxFolders)
		}
	}
	return v
}

// get reads something as a JSON document. A question changes nothing, so its
// result is never unknown.
func (c *Client) get(ctx context.Context, node, token, path string, into any) error {
	a, err := c.do(ctx, node, request{path: path, token: token})
	if err != nil {
		return err
	}
	if a.status != http.StatusOK {
		return refusal(a, false)
	}
	if json.Unmarshal(a.body, into) != nil {
		return Refuse(protocol.RemoteGarbled, "")
	}
	return nil
}

func (c *Client) status(ctx context.Context, node, token string) (*status, error) {
	var s status
	if err := c.get(ctx, node, token, "/v1/status", &s); err != nil {
		return nil, err
	}
	switch {
	case s.NodeID != node:
		return nil, Refuse(protocol.RemoteNotTailSocks, "")
	case one(s.You.Class, protocol.RemoteOwner, protocol.RemoteGuest) == "":
		return nil, Refuse(protocol.RemoteGarbled, "")
	}
	return &s, nil
}

// Status asks a paired device how it is.
func (c *Client) Status(ctx context.Context, node, token string) (*protocol.RemoteStatus, error) {
	s, err := c.status(ctx, node, token)
	if err != nil {
		return nil, err
	}
	return s.view(), nil
}

// allowed asks the device what we may do now. If it is not this, nothing else
// is sent.
func (c *Client) allowed(ctx context.Context, node, token, name string) (*status, error) {
	s, err := c.status(ctx, node, token)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(ops, func(o op) bool { return o.name == name })
	if at < 0 {
		return nil, Refuse(protocol.RemoteNotSupported, "")
	}
	if offered, denied := s.allows(ops[at]); !offered || denied != "" {
		if denied == "" {
			denied = protocol.RemoteNotSupported
		}
		return nil, Refuse(denied, "")
	}
	return s, nil
}

// Text asks for the device's log or its report.
func (c *Client) Text(ctx context.Context, node, token string, log bool) (t protocol.RemoteText, err error) {
	name, path := protocol.RemoteOpReport, "/v1/diag/report"
	if log {
		name, path = protocol.RemoteOpLog, "/v1/diag/log"
	}
	if _, err := c.allowed(ctx, node, token, name); err != nil {
		return t, err
	}
	var got struct {
		Text     string   `json:"text"`
		Lines    []string `json:"lines"`
		Scrubbed int      `json:"scrubbed"`
	}
	if err := c.get(ctx, node, token, path, &got); err != nil {
		return t, err
	}
	lines := strings.Split(strings.TrimRight(got.Text, "\n"), "\n")
	if log {
		lines, t.Hidden = got.Lines, min(max(got.Scrubbed, 0), maxAnswer)
	}
	for _, line := range lines[:min(len(lines), maxLines)] {
		t.Lines = append(t.Lines, Clean(line, maxLine))
	}
	return t, nil
}

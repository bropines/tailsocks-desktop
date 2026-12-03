package admin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The scopes of OAuth clients, see AdminArea in Android's Capabilities.kt.
const (
	scopeDevices = "devices:core"
	scopeRoutes  = "devices:routes"
	scopeKeys    = "auth_keys"
	scopeUsers   = "users"
)

// Tailscale's API, version 2. Headscale from 0.30 has a part of it. None of
// these lists comes in several pages.
var (
	tsDevices = reads(scopeDevices, "/api/v2/tailnet/{}/devices")
	tsDevice  = reads(scopeDevices, "/api/v2/device/{}")
	tsUsers   = reads(scopeUsers, "/api/v2/tailnet/{}/users")
	tsUser    = reads(scopeUsers, "/api/v2/users/{}")
	tsKeys    = reads(scopeKeys, "/api/v2/tailnet/{}/keys")
	tsKey     = reads(scopeKeys, "/api/v2/tailnet/{}/keys/{}")

	tsSetRoutes     = changes(scopeRoutes, http.MethodPost, "/api/v2/device/{}/routes")
	tsSetAuthorized = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/authorized")
	tsSetName       = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/name")
	tsSetTags       = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/tags")
	tsSetKey        = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/key")
	tsExpire        = changes(scopeDevices, http.MethodPost, "/api/v2/device/{}/expire")
	tsDeleteDevice  = changes(scopeDevices, http.MethodDelete, "/api/v2/device/{}")
	tsUserAction    = changes(scopeUsers, http.MethodPost, "/api/v2/users/{}/{}")
	tsCreateKey     = changes(scopeKeys, http.MethodPost, "/api/v2/tailnet/{}/keys")
	tsDeleteKey     = changes(scopeKeys, http.MethodDelete, "/api/v2/tailnet/{}/keys/{}")
)

// backend is what differs between the servers. Other pages can have their own
// small interfaces, and say with Actions and CodeAdminUnsupported what is not
// there.
type backend interface {
	about(list *protocol.AdminListed)
	devices(ctx context.Context) (all []protocol.AdminDevice, unread int, err error)
	device(ctx context.Context, id string) (protocol.AdminDevice, error)
	users(ctx context.Context) (all []protocol.AdminUser, unread int, err error)
	user(ctx context.Context, id string) (protocol.AdminUser, error)
	keys(ctx context.Context) (all []protocol.AdminKey, unread int, err error)
	key(ctx context.Context, id string) (protocol.AdminKey, error)
	// apply makes one change. secret is a new key.
	apply(ctx context.Context, change *change) (secret string, err error)
}

func unsupported(what string) error {
	return &failure{code: protocol.CodeAdminUnsupported, text: "this server cannot do it: " + what}
}

// tailscale follows Android's TailscaleBackend.kt (c2224f4b).
type tailscale struct{ s *session }

func (t tailscale) tailnet() string {
	if t.s.p.Tailnet == "" {
		return "-" // the one of the credential
	}
	return t.s.p.Tailnet
}

var tailscaleActions = []string{
	protocol.AdminDeviceApprove, protocol.AdminDeviceUnapprove, protocol.AdminDeviceExpire, protocol.AdminDeviceDelete,
	protocol.AdminDeviceNoExpiry, protocol.AdminDeviceExpiry, protocol.AdminDeviceAddTags,
	protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags, protocol.AdminDeviceRename, protocol.AdminDeviceRoutes,
	protocol.AdminUserApprove, protocol.AdminUserSuspend, protocol.AdminUserRestore, protocol.AdminUserDelete,
	protocol.AdminUserRole, protocol.AdminKeyRevoke, protocol.AdminKeyCreate,
	protocol.AdminPolicySave, protocol.AdminClientCreate,
}

func (tailscale) about(list *protocol.AdminListed) {
	list.Actions = slices.Concat(tailscaleActions, dnsActions, []string{protocol.AdminSettingSet}, moreDeviceActions, webhookActions, serviceActions, inviteActions, postureActions)
}

type tsDeviceAnswer struct {
	ID                string    `json:"id"`
	NodeID            string    `json:"nodeId"`
	Name              string    `json:"name"`
	Hostname          string    `json:"hostname"`
	Addresses         []string  `json:"addresses"`
	User              string    `json:"user"`
	OS                string    `json:"os"`
	Version           string    `json:"clientVersion"`
	Update            bool      `json:"updateAvailable"`
	Created           string    `json:"created"`
	Online            *bool     `json:"connectedToControl"`
	LastSeen          string    `json:"lastSeen"`
	KeyExpiryDisabled bool      `json:"keyExpiryDisabled"`
	Expires           string    `json:"expires"`
	Authorized        *bool     `json:"authorized"`
	External          bool      `json:"isExternal"`
	Copied            bool      `json:"multipleConnections"`
	Enabled           *[]string `json:"enabledRoutes"`
	Advertised        *[]string `json:"advertisedRoutes"`
	Tags              []string  `json:"tags"`
	LockError         string    `json:"tailnetLockError"`
	Ephemeral         bool      `json:"isEphemeral"`
}

func (a tsDeviceAnswer) view() (d protocol.AdminDevice, ok bool) {
	d = protocol.AdminDevice{
		ID: a.NodeID, Name: clean(strings.TrimSuffix(a.Name, ".")), Hostname: clean(a.Hostname), IPs: cleanAll(a.Addresses),
		User: clean(a.User), OS: clean(a.OS), Version: clean(a.Version), Update: a.Update,
		Created: unix(a.Created), Online: a.Online, LastSeen: unix(a.LastSeen),
		KeyExpiry: unix(a.Expires), NeverExpires: a.KeyExpiryDisabled, Authorized: a.Authorized,
		External: a.External, Ephemeral: a.Ephemeral, Copied: a.Copied, LockError: clean(a.LockError), Tags: cleanAll(a.Tags),
	}
	if d.ID == "" {
		d.ID = a.ID // the old number
	}
	if d.Name == "" {
		d.Name = d.Hostname
	}
	if d.Name == "" {
		d.Name = d.ID
	}
	if d.NeverExpires {
		d.KeyExpiry = 0
	}
	if a.Enabled != nil || a.Advertised != nil {
		d.Enabled, d.Advertised = routes(a.Enabled), routes(a.Advertised)
	}
	return d, validID(d.ID) && exact(a.Tags, values(a.Enabled), values(a.Advertised))
}

func values(all *[]string) []string {
	if all == nil {
		return nil
	}
	return *all
}

func routes(all *[]string) *[]string {
	out := []string{}
	if all != nil {
		out = append(out, cleanAll(*all)...)
	}
	return &out
}

// views skips and counts entries without an ID that can be used.
func views[A interface{ view() (T, bool) }, T any](answers []A, unread int) ([]T, int) {
	var out []T
	for _, a := range answers {
		if v, ok := a.view(); ok {
			out = append(out, v)
		} else {
			unread++
		}
	}
	return out, unread
}

// plainInstead says that the request may only be refused because it asks for
// all fields.
func plainInstead(err error) bool {
	code := codeOf(err)
	return code == protocol.CodeAdminMissing || code == protocol.CodeAdminInvalid || code == protocol.CodeAdminServer
}

var allFields = url.Values{"fields": {"all"}}

// devices asks for all fields, because the routes are only there. If a device
// of another tailnet is shared into this one, Tailscale answers that with 404
// for the whole list. Then, and for the rest of the session, it is the plain
// list.
func (t tailscale) devices(ctx context.Context) ([]protocol.AdminDevice, int, error) {
	t.s.mu.Lock()
	plain := t.s.plain
	t.s.mu.Unlock()
	r := request{args: []string{t.tailnet()}, query: allFields}
	if plain {
		r.query = nil
	}
	res, err := t.s.read(ctx, tsDevices, r)
	// A check in the background sends nothing more after a server's error.
	checkFailed := inBackground(ctx) && codeOf(err) == protocol.CodeAdminServer
	if err != nil && !plain && plainInstead(err) && !checkFailed {
		r.query = nil
		if res, err = t.s.read(ctx, tsDevices, r); err == nil {
			t.s.mu.Lock()
			t.s.plain = true
			t.s.mu.Unlock()
		}
	}
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[tsDeviceAnswer](res, "devices")
	all, unread := views(answers, unread)
	return all, unread, err
}

// readDevice asks for all fields, and otherwise for the usual ones.
func (t tailscale) readDevice(ctx context.Context, id string) (*response, error) {
	r := request{args: []string{id}, query: allFields}
	res, err := t.s.read(ctx, tsDevice, r)
	if err != nil && plainInstead(err) {
		r.query = nil
		res, err = t.s.read(ctx, tsDevice, r)
	}
	return res, err
}

func (t tailscale) device(ctx context.Context, id string) (protocol.AdminDevice, error) {
	res, err := t.readDevice(ctx, id)
	if err != nil {
		return protocol.AdminDevice{}, err
	}
	answer, err := decode[tsDeviceAnswer](res, "the device")
	if err != nil {
		return protocol.AdminDevice{}, err
	}
	d, ok := answer.view()
	if !ok || d.ID != id && answer.ID != id {
		return d, unclear("the device")
	}
	return d, nil
}

type tsUserAnswer struct {
	ID       string `json:"id"`
	Name     string `json:"displayName"`
	Login    string `json:"loginName"`
	Type     string `json:"type"`
	Role     string `json:"role"`
	Status   string `json:"status"`
	Devices  *int   `json:"deviceCount"`
	LastSeen string `json:"lastSeen"`
	Online   *bool  `json:"currentlyConnected"`
}

func (a tsUserAnswer) view() (protocol.AdminUser, bool) {
	return protocol.AdminUser{
		ID: a.ID, Login: clean(a.Login), Name: clean(a.Name), Type: clean(a.Type), Role: clean(a.Role),
		Status: clean(a.Status), Devices: a.Devices, LastSeen: unix(a.LastSeen), Online: a.Online,
	}, validID(a.ID)
}

// users asks for all types. Otherwise they would only be the members.
func (t tailscale) users(ctx context.Context) ([]protocol.AdminUser, int, error) {
	return t.usersWith(ctx, url.Values{"type": {"all"}})
}

func (t tailscale) usersWith(ctx context.Context, query url.Values) ([]protocol.AdminUser, int, error) {
	res, err := t.s.read(ctx, tsUsers, request{args: []string{t.tailnet()}, query: query})
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[tsUserAnswer](res, "users")
	all, unread := views(answers, unread)
	return all, unread, err
}

func (t tailscale) user(ctx context.Context, id string) (protocol.AdminUser, error) {
	res, err := t.s.read(ctx, tsUser, request{args: []string{id}})
	if err != nil {
		return protocol.AdminUser{}, err
	}
	answer, err := decode[tsUserAnswer](res, "the user")
	if err != nil {
		return protocol.AdminUser{}, err
	}
	if answer.ID != id {
		return protocol.AdminUser{}, unclear("the user")
	}
	u, _ := answer.view()
	return u, nil
}

type tsKeyAnswer struct {
	ID           string   `json:"id"`
	Type         string   `json:"keyType"`
	Description  string   `json:"description"`
	Created      string   `json:"created"`
	Expires      string   `json:"expires"`
	Revoked      string   `json:"revoked"` // a time
	Invalid      bool     `json:"invalid"`
	Scopes       []string `json:"scopes"`
	Tags         []string `json:"tags"`
	User         string   `json:"userId"`
	Capabilities struct {
		Devices struct {
			Create struct {
				Reusable      bool     `json:"reusable"`
				Ephemeral     bool     `json:"ephemeral"`
				Preauthorized bool     `json:"preauthorized"`
				Tags          []string `json:"tags,omitempty"`
			} `json:"create"`
		} `json:"devices"`
	} `json:"capabilities"`
}

// view never has the key itself: only newKey reads that.
func (a tsKeyAnswer) view() (protocol.AdminKey, bool) {
	create := a.Capabilities.Devices.Create
	tags := a.Tags
	if len(tags) == 0 {
		tags = create.Tags
	}
	return protocol.AdminKey{
		ID: a.ID, Type: clean(a.Type), Description: clean(a.Description), User: clean(a.User),
		Created: unix(a.Created), Expires: unix(a.Expires), Revoked: unix(a.Revoked), Invalid: a.Invalid,
		Reusable: create.Reusable, Ephemeral: create.Ephemeral, Preauthorized: create.Preauthorized,
		Tags: cleanAll(tags), Scopes: cleanAll(a.Scopes),
	}, validID(a.ID)
}

func (t tailscale) keys(ctx context.Context) ([]protocol.AdminKey, int, error) {
	r := request{args: []string{t.tailnet()}, query: url.Values{"all": {"true"}}}
	res, err := t.s.read(ctx, tsKeys, r)
	if err != nil {
		return nil, 0, err
	}
	answers, unread, err := decodeList[tsKeyAnswer](res, "keys")
	all, unread := views(answers, unread)
	return all, unread, err
}

func (t tailscale) key(ctx context.Context, id string) (protocol.AdminKey, error) {
	res, err := t.s.read(ctx, tsKey, request{args: []string{t.tailnet(), id}})
	if err != nil {
		return protocol.AdminKey{}, err
	}
	answer, err := decode[tsKeyAnswer](res, "the key")
	if err != nil {
		return protocol.AdminKey{}, err
	}
	if answer.ID != id {
		return protocol.AdminKey{}, unclear("the key")
	}
	k, _ := answer.view()
	return k, nil
}

type fields map[string]any

// userActions are the last part of the path.
var userActions = map[string]string{
	protocol.AdminUserApprove: "approve", protocol.AdminUserSuspend: "suspend", protocol.AdminUserRestore: "restore",
	protocol.AdminUserDelete: "delete", protocol.AdminUserRole: "role",
}

func (t tailscale) apply(ctx context.Context, c *change) (string, error) {
	send := func(e *endpoint, body any, args ...string) (string, error) {
		_, err := t.s.write(ctx, e, request{args: args, body: body})
		return "", err
	}
	switch c.params.Action {
	case protocol.AdminDeviceApprove, protocol.AdminDeviceUnapprove:
		return send(tsSetAuthorized, fields{"authorized": c.params.Action == protocol.AdminDeviceApprove}, c.ID)
	case protocol.AdminDeviceNoExpiry, protocol.AdminDeviceExpiry:
		return send(tsSetKey, fields{"keyExpiryDisabled": c.params.Action == protocol.AdminDeviceNoExpiry}, c.ID)
	case protocol.AdminDeviceExpire:
		return send(tsExpire, nil, c.ID)
	case protocol.AdminDeviceDelete:
		return send(tsDeleteDevice, nil, c.ID)
	case protocol.AdminDeviceAddTags, protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags:
		return send(tsSetTags, fields{"tags": notNil(c.After)}, c.ID)
	case protocol.AdminDeviceRename:
		// An empty name would be the device's own one again.
		return send(tsSetName, fields{"name": c.params.Value}, c.ID)
	case protocol.AdminDeviceRoutes:
		return send(tsSetRoutes, fields{"routes": notNil(c.After)}, c.ID)
	case protocol.AdminUserApprove, protocol.AdminUserSuspend, protocol.AdminUserRestore, protocol.AdminUserDelete:
		return send(tsUserAction, nil, c.ID, userActions[c.params.Action])
	case protocol.AdminUserRole:
		return send(tsUserAction, fields{"role": c.params.Value}, c.ID, userActions[c.params.Action])
	case protocol.AdminKeyRevoke:
		return send(tsDeleteKey, nil, t.tailnet(), c.ID)
	case protocol.AdminKeyCreate:
		return t.newKey(ctx, c.params.Key)
	}
	return "", unsupported(c.params.Action)
}

// notNil is for JSON, where no tags must be [] and not null.
func notNil(all []string) []string { return append([]string{}, all...) }

func (t tailscale) newKey(ctx context.Context, k *protocol.AdminNewKey) (string, error) {
	create := fields{"reusable": k.Reusable, "ephemeral": k.Ephemeral, "preauthorized": k.Preauthorized}
	if len(k.Tags) > 0 {
		create["tags"] = k.Tags
	}
	body := fields{
		"keyType": "auth", "expirySeconds": k.Days * 24 * 3600,
		"capabilities": fields{"devices": fields{"create": create}},
	}
	if k.Description != "" {
		body["description"] = k.Description
	}
	res, err := t.s.write(ctx, tsCreateKey, request{args: []string{t.tailnet()}, body: body})
	if err != nil {
		return "", err
	}
	answer, err := decode[struct {
		Key string `json:"key"`
	}](res, "the new key")
	if err != nil {
		return "", keyLost()
	}
	return createdKey(answer.Key)
}

// createdKey checks the key for the one answer that has it.
func createdKey(key string) (string, error) {
	key, err := checkSecret(key)
	if err != nil || key == "" || strings.Contains(key, "***") {
		return "", keyLost()
	}
	return key, nil
}

func keyLost() error {
	return &failure{
		code: protocol.CodeAdminUnclear, unsure: true,
		text: "the server may have made the key, but did not send it. Look for it in the list, and revoke it",
	}
}

// own is what a Tailscale credential says about itself.
type own struct {
	mu    sync.Mutex
	known bool
	key   string // its ID
	user  string // the ID of whom it belongs to, only of an API token
	// expires is when an API token ends, or 0 if the server does not say it.
	expires int64
}

// ownIDs are "" if they are not known. The key's is in the secret, and the
// server says the user's.
func (s *session) ownIDs(ctx context.Context) (key, user string, err error) {
	s.own.mu.Lock()
	defer s.own.mu.Unlock()
	if s.own.known {
		return s.own.key, s.own.user, nil
	}
	id := keyID(s.p.Kind, s.secret)
	if s.p.Kind == kindOAuth && s.p.ClientID != "" {
		id = s.p.ClientID
	}
	s.own.key = id
	if s.p.Kind == kindToken && id != "" {
		k, err := tailscale{s}.key(ctx, id)
		var f *failure
		if err != nil && errors.As(err, &f) && !slices.Contains([]int{400, 403, 404}, f.status) {
			return id, "", err // try again the next time
		}
		s.own.user, s.own.expires = k.User, k.Expires
	}
	s.own.known = true
	return s.own.key, s.own.user, nil
}

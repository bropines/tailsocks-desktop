package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Headscale's own API, version 1. Android's HeadscaleV1Api.kt (c2224f4b) says
// where each release differs.
var (
	hsVersion    = reads("", "/version") // from 0.27, without the key
	hsRoutes     = reads("", "/api/v1/routes")
	hsNodes      = reads("", "/api/v1/node")
	hsNode       = reads("", "/api/v1/node/{}")
	hsNodeRoutes = reads("", "/api/v1/node/{}/routes")
	hsUsers      = reads("", "/api/v1/user")
	hsKeys       = reads("", "/api/v1/preauthkey")

	hsDeleteNode    = changes("", http.MethodDelete, "/api/v1/node/{}")
	hsExpireNode    = changes("", http.MethodPost, "/api/v1/node/{}/expire")
	hsRenameNode    = changes("", http.MethodPost, "/api/v1/node/{}/rename/{}")
	hsSetTags       = changes("", http.MethodPost, "/api/v1/node/{}/tags")
	hsApproveRoutes = changes("", http.MethodPost, "/api/v1/node/{}/approve_routes")
	hsSetRoute      = changes("", http.MethodPost, "/api/v1/routes/{}/{}")
	hsCreateUser    = changes("", http.MethodPost, "/api/v1/user")
	hsRenameUser    = changes("", http.MethodPost, "/api/v1/user/{}/rename/{}")
	hsDeleteUser    = changes("", http.MethodDelete, "/api/v1/user/{}")
	hsCreateKey     = changes("", http.MethodPost, "/api/v1/preauthkey")
	hsExpireKey     = changes("", http.MethodPost, "/api/v1/preauthkey/expire")
)

// version of a Headscale. One that was built from a commit says nothing about
// its API, and counts as the newest.
type version struct {
	major, minor, patch int
	raw                 string
	dev                 bool
}

var (
	release = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})(?:[-+].*)?$`)
	pseudo  = regexp.MustCompile(`^v?0\.0\.0-\d{14}-[0-9a-f]{12}.*$`)
)

func parseVersion(s string) (v version, ok bool) {
	s = strings.TrimSpace(s)
	if pseudo.MatchString(s) || s == "dev" || strings.HasPrefix(s, "dev-") {
		return version{raw: s, dev: true}, true
	}
	m := release.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	v.raw = strings.TrimPrefix(s, "v")
	for n, to := range []*int{&v.major, &v.minor, &v.patch} {
		*to, _ = strconv.Atoi(m[n+1]) // the pattern has only short numbers
	}
	return v, true
}

// from says whether it has what came with 0.minor.
func (v version) from(minor int) bool { return v.dev || v.major > 0 || v.minor >= minor }

// Each change between 0.25 and 0.30 that matters here has one name.
func (v version) routesAPI() bool        { return !v.from(26) } // later the routes are in the node
func (v version) keyUserIsID() bool      { return v.from(26) }  // before that, it is the name
func (v version) keysTogether() bool     { return v.from(28) }  // in one list, and each has an ID that expires it
func (v version) canDisableExpiry() bool { return v.from(29) }

// server is what is known of a profile's Headscale. After an update it is
// another one, so it is asked again from time to time.
type server struct {
	mu    sync.Mutex
	at    time.Time
	v     version
	newer bool // it has the API of Tailscale
}

const serverAge = 10 * time.Minute

// backend asks a Headscale first what it is. That changes nothing.
func (s *session) backend(ctx context.Context) (backend, error) {
	if s.p.Kind != kindHeadscale {
		return tailscale{s}, nil
	}
	s.server.mu.Lock()
	defer s.server.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.server.at.IsZero() || s.c.now().Sub(s.server.at) >= serverAge {
		v, newer, err := s.detect(ctx)
		if err != nil {
			return nil, err
		}
		s.server.v, s.server.newer, s.server.at = v, newer, s.c.now()
	}
	return headscale{s, s.server.v, s.server.newer}, nil
}

// detect: from 0.27 on there is /version. Without it, only 0.25 has the API
// for routes. From 0.30 on, and for one that was built from a commit, the
// other API is tried.
func (s *session) detect(ctx context.Context) (v version, newer bool, err error) {
	known := false
	res, err := s.read(ctx, hsVersion, request{open: true})
	if err == nil {
		var answer struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(res.body, &answer) == nil {
			v, known = parseVersion(answer.Version)
		}
	} else if !answered(err) {
		return v, false, err
	}
	if known && v.from(30) {
		err := s.hasList(ctx, tsDevices, "devices", "-")
		if err != nil && (!answered(err) || codeOf(err) == protocol.CodeAdminUnauthorized) {
			return v, false, err
		}
		return v, err == nil, nil
	}
	if known {
		if !v.from(25) {
			return v, false, &failure{
				code: protocol.CodeAdminVersion,
				text: "this is Headscale " + clean(v.raw) + ", and the oldest one that is supported is 0.25",
			}
		}
		return v, false, nil
	}
	err = s.hasList(ctx, hsRoutes, "routes")
	switch {
	case err == nil:
		return version{minor: 25, raw: "0.25"}, false, nil
	case !answered(err) || codeOf(err) == protocol.CodeAdminUnauthorized:
		return v, false, err
	}
	// It could be anything, so the nodes must be there.
	if err := s.hasList(ctx, hsNodes, "nodes"); isMissing(err) || codeOf(err) == protocol.CodeAdminUnclear {
		return v, false, &failure{
			code: protocol.CodeAdminVersion,
			text: "there is no Headscale from 0.25 on at this address. Check the address, also the path in it",
		}
	} else if err != nil {
		return v, false, err
	}
	return version{minor: 26, raw: "0.26"}, false, nil
}

// hasList also looks at the answer: some servers have a web page everywhere.
func (s *session) hasList(ctx context.Context, e *endpoint, name string, args ...string) error {
	res, err := s.read(ctx, e, request{args: args})
	if err != nil {
		return err
	}
	_, _, err = decodeList[json.RawMessage](res, name)
	return err
}

// answered says that the server itself has answered something that decides
// what it has. A problem on the way, or of the moment, does not.
func answered(err error) bool {
	switch codeOf(err) {
	case protocol.CodeAdminMissing, protocol.CodeAdminInvalid, protocol.CodeAdminForbidden,
		protocol.CodeAdminUnauthorized, protocol.CodeAdminUnclear:
		return true
	}
	return false
}

// headscale follows Android's HeadscaleV1Backend.kt and HeadscaleV2Backend.kt.
// The newer API is the one of Tailscale, but it has only a part of it, and it
// accepts some changes that it then does not make. Those are never sent.
type headscale struct {
	s     *session
	v     version
	newer bool
}

func (h headscale) about(list *protocol.AdminListed) {
	list.Server, list.KeyOwner = clean(h.v.raw), true
	list.Actions = []string{
		protocol.AdminDeviceExpire, protocol.AdminDeviceDelete, protocol.AdminDeviceAddTags,
		protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags, protocol.AdminDeviceRename,
		protocol.AdminDeviceRoutes, protocol.AdminUserDelete, protocol.AdminUserRename, protocol.AdminUserCreate,
		protocol.AdminKeyRevoke, protocol.AdminKeyCreate,
		protocol.AdminPolicySave, protocol.AdminDeviceRegister,
		protocol.AdminServerKeyCreate, protocol.AdminServerKeyEnd,
	}
	if h.v.registersByAuth() {
		list.Actions = append(list.Actions, protocol.AdminDeviceRefuse)
	}
	if h.v.canDisableExpiry() {
		list.Actions = append(list.Actions, protocol.AdminDeviceNoExpiry)
	}
}

// From 0.28 on, all devices with tags seem to belong to this user.
const (
	taggedDevices   = "tagged-devices"
	taggedDevicesID = "2147455555"
)

type hsUserAnswer struct {
	ID    string `json:"id"`
	Login string `json:"name"`
	Name  string `json:"displayName"`
	Email string `json:"email"`
}

type hsNodeAnswer struct {
	ID         string        `json:"id"`
	Hostname   string        `json:"name"`
	Name       string        `json:"givenName"`
	IPs        []string      `json:"ipAddresses"`
	User       *hsUserAnswer `json:"user"`
	LastSeen   string        `json:"lastSeen"`
	Expiry     string        `json:"expiry"`
	Created    string        `json:"createdAt"`
	Online     *bool         `json:"online"`
	Approved   *[]string     `json:"approvedRoutes"`
	Available  *[]string     `json:"availableRoutes"`
	Tags       *[]string     `json:"tags"` // from 0.28, and before it the other two
	ForcedTags []string      `json:"forcedTags"`
	ValidTags  []string      `json:"validTags"`
	// Not an object before 0.26.
	Key json.RawMessage `json:"preAuthKey"`
}

func (a hsNodeAnswer) tags() []string {
	if a.Tags != nil {
		return *a.Tags
	}
	var all []string
	for _, tag := range slices.Concat(a.ForcedTags, a.ValidTags) {
		if !slices.Contains(all, tag) {
			all = append(all, tag)
		}
	}
	return all
}

func (a hsNodeAnswer) view() (protocol.AdminDevice, bool) {
	yes := true
	d := protocol.AdminDevice{
		ID: a.ID, Name: clean(a.Name), Hostname: clean(a.Hostname), IPs: cleanAll(a.IPs), Tags: cleanAll(a.tags()),
		Created: unix(a.Created), Online: a.Online, KeyExpiry: unix(a.Expiry), LastSeen: unix(a.LastSeen),
		Authorized: &yes, // by the registration
	}
	d.NeverExpires = d.KeyExpiry == 0
	if d.Name == "" {
		d.Name = d.Hostname
	}
	if d.Name == "" {
		d.Name = d.ID
	}
	if a.Online != nil && *a.Online {
		d.LastSeen = 0
	}
	if a.User != nil && len(d.Tags) == 0 && a.User.Login != taggedDevices && a.User.ID != taggedDevicesID {
		d.User = clean(a.User.Login)
	}
	if a.Approved != nil || a.Available != nil {
		d.Enabled, d.Advertised = routes(a.Approved), routes(a.Available)
	}
	var key struct {
		Ephemeral bool `json:"ephemeral"`
	}
	d.Ephemeral = json.Unmarshal(a.Key, &key) == nil && key.Ephemeral
	return d, validID(d.ID) && exact(a.tags(), values(a.Approved), values(a.Available))
}

func (h headscale) nodes(ctx context.Context) ([]hsNodeAnswer, int, error) {
	res, err := h.s.read(ctx, hsNodes, request{})
	if err != nil {
		return nil, 0, err
	}
	return decodeList[hsNodeAnswer](res, "nodes")
}

func (h headscale) node(ctx context.Context, id string) (hsNodeAnswer, error) {
	res, err := h.s.read(ctx, hsNode, request{args: []string{id}})
	if err != nil {
		return hsNodeAnswer{}, err
	}
	answer, err := decode[struct {
		Node hsNodeAnswer `json:"node"`
	}](res, "the device")
	if err == nil && answer.Node.ID != id {
		err = unclear("the device")
	}
	return answer.Node, err
}

// adapt completes a device of the newer API. That one does not say whether a
// device is online, so the old API does. If that fails, it is not known.
func adapt(d protocol.AdminDevice, online *bool) protocol.AdminDevice {
	if d.Online == nil {
		d.Online = online
	}
	if len(d.Tags) > 0 || d.User == taggedDevices {
		d.User = ""
	}
	return d
}

func (h headscale) devices(ctx context.Context) ([]protocol.AdminDevice, int, error) {
	if !h.newer {
		nodes, unread, err := h.nodes(ctx)
		all, unread := views(nodes, unread)
		return all, unread, err
	}
	all, unread, err := tailscale{h.s}.devices(ctx)
	if err != nil {
		return nil, 0, err
	}
	online := map[string]*bool{}
	if nodes, _, err := h.nodes(ctx); err == nil {
		for _, node := range nodes {
			online[node.ID] = node.Online
		}
	}
	for n, d := range all {
		all[n] = adapt(d, online[d.ID])
	}
	return all, unread, nil
}

func (h headscale) device(ctx context.Context, id string) (protocol.AdminDevice, error) {
	node, nodeErr := h.node(ctx, id)
	if h.newer {
		d, err := tailscale{h.s}.device(ctx, id)
		if nodeErr != nil {
			node.Online = nil
		}
		return adapt(d, node.Online), err
	}
	if nodeErr != nil {
		return protocol.AdminDevice{}, nodeErr
	}
	d, ok := node.view()
	if !ok {
		return d, unclear("the device")
	}
	if h.v.routesAPI() {
		all, err := h.routes(ctx, id)
		if err != nil {
			return d, err
		}
		enabled, advertised := []string{}, []string{}
		for _, r := range all {
			if r.Enabled && !slices.Contains(enabled, r.Prefix) {
				enabled = append(enabled, r.Prefix)
			}
			if r.Advertised && !slices.Contains(advertised, r.Prefix) {
				advertised = append(advertised, r.Prefix)
			}
		}
		if !exact(enabled, advertised) {
			return d, unclear("the list of routes")
		}
		d.Enabled, d.Advertised = &enabled, &advertised
	}
	return d, nil
}

// hsRoute is one of 0.25.
type hsRoute struct {
	ID         string `json:"id"`
	Prefix     string `json:"prefix"`
	Advertised bool   `json:"advertised"`
	Enabled    bool   `json:"enabled"`
}

// routes needs all of them: otherwise a change could leave one out.
func (h headscale) routes(ctx context.Context, node string) ([]hsRoute, error) {
	res, err := h.s.read(ctx, hsNodeRoutes, request{args: []string{node}})
	if err != nil {
		return nil, err
	}
	all, unread, err := decodeList[hsRoute](res, "routes")
	if err == nil && unread > 0 {
		err = unclear("the list of routes")
	}
	return all, err
}

func (h headscale) users(ctx context.Context) ([]protocol.AdminUser, int, error) {
	if h.newer {
		// Asked for all types, it answers with none.
		return tailscale{h.s}.usersWith(ctx, nil)
	}
	answers, unread, err := h.oldUsers(ctx)
	if err != nil {
		return nil, 0, err
	}
	nodes, _, nodesErr := h.nodes(ctx)
	var all []protocol.AdminUser
	for _, a := range answers {
		u := a.user()
		if !validID(u.ID) {
			unread++
			continue
		}
		if nodesErr == nil {
			count, online := 0, false
			for _, node := range nodes {
				if node.User == nil || node.User.ID != a.ID || len(node.tags()) > 0 {
					continue
				}
				count++
				online = online || node.Online != nil && *node.Online
				u.LastSeen = max(u.LastSeen, unix(node.LastSeen))
			}
			u.Devices, u.Online = &count, &online
		}
		all = append(all, u)
	}
	return all, unread, nil
}

func (a hsUserAnswer) user() protocol.AdminUser {
	login := a.Login
	if login == "" {
		login = a.Email
	}
	return protocol.AdminUser{ID: a.ID, Login: clean(login), Name: clean(a.Name), Type: "member"}
}

func (h headscale) oldUsers(ctx context.Context) ([]hsUserAnswer, int, error) {
	res, err := h.s.read(ctx, hsUsers, request{})
	if err != nil {
		return nil, 0, err
	}
	return decodeList[hsUserAnswer](res, "users")
}

// user is from the whole list, so that the number of devices is there.
func (h headscale) user(ctx context.Context, id string) (protocol.AdminUser, error) {
	all, _, err := h.users(ctx)
	if err != nil {
		return protocol.AdminUser{}, err
	}
	for _, u := range all {
		if u.ID == id {
			return u, nil
		}
	}
	return protocol.AdminUser{}, missing("this user is not there any more")
}

func missing(text string) error { return &failure{code: protocol.CodeAdminMissing, text: text} }

type hsKeyAnswer struct {
	ID        string          `json:"id"`
	User      json.RawMessage `json:"user"` // a name in 0.25, and later an object
	Key       string          `json:"key"`  // until 0.27 all of it
	Reusable  bool            `json:"reusable"`
	Ephemeral bool            `json:"ephemeral"`
	Used      bool            `json:"used"`
	Expires   string          `json:"expiration"`
	Created   string          `json:"createdAt"`
	Tags      []string        `json:"aclTags"`
}

// owner is the user's ID and name, as much as the key has.
func (a hsKeyAnswer) owner() (id, name string) {
	var user hsUserAnswer
	if json.Unmarshal(a.User, &user) == nil {
		return user.ID, user.Login
	}
	if json.Unmarshal(a.User, &name) != nil {
		name = ""
	}
	return "", name
}

// view has only the beginning of the key.
func (a hsKeyAnswer) view(now time.Time) protocol.AdminKey {
	k := protocol.AdminKey{
		ID: a.ID, Type: "auth", Description: a.Key, Created: unix(a.Created), Expires: unix(a.Expires),
		Reusable: a.Reusable, Ephemeral: a.Ephemeral, Preauthorized: true, Tags: cleanAll(a.Tags),
	}
	if !strings.HasSuffix(k.Description, "***") {
		k.Description = k.Description[:min(len(k.Description), 8)] + "…"
	}
	k.Description = clean(k.Description)
	if len(k.Tags) == 0 {
		id, name := a.owner()
		if k.User = clean(name); k.User == "" {
			k.User = clean(id)
		}
	}
	k.Invalid = a.Used && !a.Reusable || k.Expires != 0 && k.Expires <= now.Unix()
	return k
}

// oldKeys are all keys. Until 0.27 each user has a list, and the keys in it
// are whole. So they are never kept, and are read again to expire one.
func (h headscale) oldKeys(ctx context.Context) (all []hsKeyAnswer, unread int, err error) {
	if h.v.keysTogether() {
		res, err := h.s.read(ctx, hsKeys, request{})
		if err != nil {
			return nil, 0, err
		}
		return decodeList[hsKeyAnswer](res, "preAuthKeys")
	}
	users, unread, err := h.oldUsers(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, user := range users {
		param := user.Login
		if h.v.keyUserIsID() {
			param = user.ID
		}
		res, err := h.s.read(ctx, hsKeys, request{query: url.Values{"user": {param}}})
		if err != nil {
			return nil, 0, err
		}
		keys, n, err := decodeList[hsKeyAnswer](res, "preAuthKeys")
		if err != nil {
			return nil, 0, err
		}
		for _, k := range keys {
			if id, name := k.owner(); id == "" && name == "" {
				if k.User, err = json.Marshal(user); err != nil {
					return nil, 0, err
				}
			}
			all = append(all, k)
		}
		unread += n
	}
	return all, unread, nil
}

func (h headscale) keys(ctx context.Context) ([]protocol.AdminKey, int, error) {
	if h.newer {
		return tailscale{h.s}.keys(ctx)
	}
	answers, unread, err := h.oldKeys(ctx)
	var all []protocol.AdminKey
	for _, a := range answers {
		if validID(a.ID) {
			all = append(all, a.view(h.s.c.now()))
		} else {
			unread++
		}
	}
	return all, unread, err
}

func (h headscale) key(ctx context.Context, id string) (protocol.AdminKey, error) {
	if h.newer {
		return tailscale{h.s}.key(ctx, id)
	}
	all, _, err := h.keys(ctx)
	if err != nil {
		return protocol.AdminKey{}, err
	}
	for _, k := range all {
		if k.ID == id {
			return k, nil
		}
	}
	return protocol.AdminKey{}, missing("this key is not there any more")
}

func (h headscale) apply(ctx context.Context, c *change) (string, error) {
	send := func(e *endpoint, body any, args ...string) (string, error) {
		_, err := h.s.write(ctx, e, request{args: args, body: body})
		return "", err
	}
	switch c.params.Action {
	case protocol.AdminDeviceExpire:
		return send(hsExpireNode, fields{}, c.ID)
	case protocol.AdminDeviceNoExpiry:
		if !h.v.canDisableExpiry() {
			return "", unsupported("a key that never expires needs Headscale 0.29")
		}
		if h.newer {
			return tailscale{h.s}.apply(ctx, c)
		}
		// The gateway reads the address, and 0.30 the body.
		_, err := h.s.write(ctx, hsExpireNode, request{
			args: []string{c.ID}, query: url.Values{"disableExpiry": {"true"}}, body: fields{"disableExpiry": true},
		})
		return "", err
	case protocol.AdminDeviceAddTags, protocol.AdminDeviceRemoveTags, protocol.AdminDeviceSetTags:
		if len(c.After) == 0 {
			return "", unsupported("Headscale never removes the last tag")
		}
		if h.newer {
			return tailscale{h.s}.apply(ctx, c)
		}
		return send(hsSetTags, fields{"tags": c.After}, c.ID)
	case protocol.AdminDeviceDelete:
		if h.newer {
			return tailscale{h.s}.apply(ctx, c)
		}
		return send(hsDeleteNode, nil, c.ID)
	case protocol.AdminDeviceRename:
		if h.newer {
			return tailscale{h.s}.apply(ctx, c)
		}
		return send(hsRenameNode, fields{}, c.ID, c.params.Value)
	case protocol.AdminDeviceRoutes:
		switch {
		case h.newer:
			return tailscale{h.s}.apply(ctx, c)
		case h.v.routesAPI():
			return "", h.setRoutes(ctx, c)
		}
		return send(hsApproveRoutes, fields{"routes": notNil(c.After)}, c.ID)
	case protocol.AdminUserDelete:
		return send(hsDeleteUser, nil, c.ID)
	case protocol.AdminUserRename:
		return send(hsRenameUser, fields{}, c.ID, c.params.Value)
	case protocol.AdminUserCreate:
		return send(hsCreateUser, fields{"name": c.params.Value})
	case protocol.AdminKeyRevoke:
		if h.newer {
			return tailscale{h.s}.apply(ctx, c)
		}
		return "", h.expireKey(ctx, c.ID)
	case protocol.AdminKeyCreate:
		if h.newer && len(c.params.Key.Tags) > 0 {
			return tailscale{h.s}.newKey(ctx, c.params.Key)
		}
		return h.newKey(ctx, c.params.Key)
	}
	return "", unsupported(c.params.Action)
}

func isExit(route string) bool { return route == "0.0.0.0/0" || route == "::/0" }

// setRoutes is for 0.25, where each route is a change of its own. So if one
// fails, it is possible that only some were made.
func (h headscale) setRoutes(ctx context.Context, c *change) error {
	all, err := h.routes(ctx, c.ID)
	if err != nil {
		return notSent(err)
	}
	made := 0
	for _, r := range all {
		// An exit node is always for both kinds of addresses.
		want := slices.Contains(c.After, r.Prefix) || isExit(r.Prefix) && slices.ContainsFunc(c.After, isExit)
		if r.Enabled == want {
			continue
		}
		what := "disable"
		if want {
			what = "enable"
		}
		if _, err := h.s.write(ctx, hsSetRoute, request{args: []string{r.ID, what}, body: fields{}}); err != nil {
			if made == 0 {
				return err
			}
			return &failure{
				code: codeOf(err), unsure: true,
				text: "only " + strconv.Itoa(made) + " of the routes were changed for sure: " + err.Error(),
			}
		}
		made++
	}
	return nil
}

func (h headscale) expireKey(ctx context.Context, id string) error {
	body := fields{"id": id}
	if !h.v.keysTogether() {
		all, _, err := h.oldKeys(ctx)
		if err != nil {
			return notSent(err)
		}
		n := slices.IndexFunc(all, func(k hsKeyAnswer) bool { return k.ID == id })
		if n < 0 {
			return missing("this key is not there any more")
		}
		user, name := all[n].owner()
		if !h.v.keyUserIsID() {
			user = name
		}
		if user == "" || all[n].Key == "" || strings.Contains(all[n].Key, "***") {
			return unsupported("the server does not say whose key this is, or the key itself")
		}
		body = fields{"user": user, "key": all[n].Key}
	}
	_, err := h.s.write(ctx, hsExpireKey, request{body: body})
	return err
}

// newKey needs a user or tags. The newer API makes keys without tags only for
// the user of the API key, so it is not used for those.
func (h headscale) newKey(ctx context.Context, k *protocol.AdminNewKey) (string, error) {
	end := h.s.c.now().Add(time.Duration(k.Days) * 24 * time.Hour)
	body := fields{
		"reusable": k.Reusable, "ephemeral": k.Ephemeral, "expiration": end.UTC().Format(time.RFC3339),
	}
	if len(k.Tags) > 0 {
		body["aclTags"] = k.Tags
	}
	if k.User != "" {
		user := k.User
		if !h.v.keyUserIsID() {
			all, _, err := h.oldUsers(ctx)
			if err != nil {
				return "", notSent(err)
			}
			n := slices.IndexFunc(all, func(u hsUserAnswer) bool { return u.ID == k.User })
			if n < 0 {
				return "", missing("this user is not there any more")
			}
			user = all[n].Login
		}
		body["user"] = user
	}
	res, err := h.s.write(ctx, hsCreateKey, request{body: body})
	if err != nil {
		return "", err
	}
	answer, err := decode[struct {
		Key struct {
			Key string `json:"key"`
		} `json:"preAuthKey"`
	}](res, "the new key")
	if err != nil {
		return "", keyLost()
	}
	return createdKey(answer.Key.Key)
}

package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The answers in testdata are those of Android's tests (c2224f4b,
// app/src/test/resources/admin). Those of Headscale were recorded from 0.29.4
// and from a build of the main branch.

func TestDevicesOfTailscale(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	const plain = "GET /api/v2/tailnet/-/devices"
	c.api.on(devicesAll, answer{status: 404, body: `{"message":"not found"}`})
	c.api.ok(plain, recorded(t, "tailscale/devices"))
	list, err := c.devices(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Devices) != 3 || list.List.Unread != 1 || list.List.At != c.clock.Unix() {
		t.Fatalf("%+v", list)
	}
	server, phone, shared := list.Devices[0], list.Devices[1], list.Devices[2]
	if server.ID != "n292kg92CNTRL" || !*server.Online || !server.NeverExpires || server.KeyExpiry != 0 || server.Version != "v1.104.0" {
		t.Errorf("%+v", server)
	}
	if *phone.Authorized || *phone.Online || !phone.Copied || phone.LockError == "" || phone.KeyExpiry == 0 || phone.Enabled != nil {
		t.Errorf("%+v", phone)
	}
	if !shared.External || shared.Authorized != nil {
		t.Errorf("%+v", shared)
	}
	// The plain list from now on, and from memory without a new request.
	same(t, "requests", c.api.paths(), []string{devicesAll, plain})
	for _, refresh := range []bool{false, true} {
		if _, err := c.devices(refresh); err != nil {
			t.Fatal(err)
		}
	}
	same(t, "requests", c.api.paths(), []string{plain})
	c.api.on(plain, answer{status: 401})
	_, err = c.devices(true)
	wantCode(t, err, protocol.CodeAdminUnauthorized)
	if n := len(c.api.paths()); n != 1 {
		t.Errorf("%d requests", n)
	}
	if list, err = c.devices(false); err != nil || len(list.Devices) != 3 {
		t.Errorf("the list from before is gone: %v", err)
	}
}

func TestOneDeviceWithItsRoutes(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	const path = "GET /api/v2/device/n292kg92CNTRL"
	c.api.on(path+"?fields=all", answer{status: 404})
	c.api.ok(path, recorded(t, "tailscale/device_all_fields"))
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	d, err := tailscale{s}.device(context.Background(), "n292kg92CNTRL")
	if err != nil {
		t.Fatal(err)
	}
	same(t, "enabled", d.Enabled, []string{"10.0.0.0/16"})
	same(t, "advertised", d.Advertised, []string{"10.0.0.0/16", "192.168.1.0/24", "0.0.0.0/0", "::/0"})
	c.api.ok("GET /api/v2/device/nOTHER", recorded(t, "tailscale/device_all_fields"))
	_, err = tailscale{s}.device(context.Background(), "nOTHER")
	wantCode(t, err, protocol.CodeAdminUnclear)
}

// A change replaces all tags, so none may be missing or different here.
func TestNoPartOfTheTags(t *testing.T) {
	long := `"tag:a` + strings.Repeat(`","tag:a`, maxValues) + `"`
	for _, tags := range []string{long, `"tag:` + strings.Repeat("x", maxText) + `"`, `"tag:\u001b"`} {
		answer := tsDeviceAnswer{}
		one, err := decode[tsDeviceAnswer](&response{body: []byte(`{"nodeId":"nA","tags":[` + tags + `]}`)}, "x")
		if err != nil {
			t.Fatal(err)
		}
		answer = one
		if _, ok := answer.view(); ok {
			t.Errorf("%.40s is taken", tags)
		}
	}
}

func TestUsersAndKeysOfTailscale(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	c.api.ok("GET /api/v2/tailnet/-/users?type=all", recorded(t, "tailscale/users"))
	c.api.ok("GET /api/v2/tailnet/-/keys?all=true", recorded(t, "tailscale/keys"))
	c.api.ok("GET /api/v2/tailnet/-/keys/kAPI1CNTRL", `{"id":"kAPI1CNTRL","keyType":"api","userId":"uAMELIE1CNTRL"}`)
	c.host.set(protocol.Account{ID: "one", Name: "Home", User: "Bob@example.com"})
	p := protocol.AdminListParams{Profile: c.id}
	users, err := c.Users(context.Background(), p)
	if err != nil || len(users.Users) != 3 {
		t.Fatalf("%+v, %v", users, err)
	}
	amelie, bob, carol := users.Users[0], users.Users[1], users.Users[2]
	if !amelie.Own || amelie.Role != "owner" || *amelie.Devices != 4 || !bob.Own || bob.Status != "needs-approval" ||
		carol.Own || carol.Type != "shared" {
		t.Errorf("%+v", users.Users)
	}
	keys, err := c.Keys(context.Background(), p)
	if err != nil || len(keys.Keys) != 5 {
		t.Fatalf("%+v, %v", keys, err)
	}
	if k := keys.Keys[0]; !k.Reusable || !k.Preauthorized || k.Own || len(k.Tags) != 1 {
		t.Errorf("%+v", k)
	}
	if k := keys.Keys[1]; k.Revoked == 0 || !k.Invalid {
		t.Errorf("%+v", k)
	}
	if k := keys.Keys[2]; !k.Own || k.Type != "api" {
		t.Errorf("%+v", k)
	}
	if got := c.preview(protocol.AdminChangeParams{Action: protocol.AdminKeyRevoke, Targets: []string{"kAPI1CNTRL", "kAUTH2CNTRL"}}); got.Plan != "" {
		t.Errorf("%+v", got)
	}
}

// The key is in one answer and nowhere else.
func TestNewKeyIsShownOnce(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	const key, path = "tskey-auth-kNEW-examplesecretexample", "POST /api/v2/tailnet/-/keys"
	c.api.ok(path, `{"id":"kNEW","key":"`+key+`","keyType":"auth"}`)
	create := protocol.AdminChangeParams{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{
		Description: " ci ", Days: 1, Reusable: true, Preauthorized: true, Tags: []string{"ci"},
	}}
	preview := c.preview(create)
	same(t, "warnings", codes(preview.Targets[0]), []string{"open_key"})
	done := c.apply(preview.Plan)
	if done.Secret != key || done.Results[0].Result != protocol.AdminDone {
		t.Errorf("%+v", done)
	}
	same(t, "the request", c.api.last(t).body, `{"capabilities":{"devices":{"create":{"ephemeral":false,"preauthorized":true,"reusable":true,"tags":["tag:ci"]}}},"description":"ci","expirySeconds":86400,"keyType":"auth"}`)
	if strings.Contains(text(t, c.Journal()), "examplesecret") {
		t.Error("the key is in the journal")
	}
	for _, body := range []string{"", "{}", `{"key":"two words"}`} {
		c.api.ok(path, body)
		done := c.apply(c.preview(create).Plan)
		if r := done.Results[0]; r.Result != protocol.AdminUnknown || done.Secret != "" || !strings.Contains(r.Error, "revoke") {
			t.Errorf("%q: %+v", body, done)
		}
	}
	create.Key.User = "u1"
	create.Key.Tags = nil
	create.Profile = c.id
	if _, err := c.Preview(context.Background(), create); err == nil {
		t.Error("Tailscale has no keys for another user")
	}
}

func TestVersionsOfHeadscale(t *testing.T) {
	for in, want := range map[string]version{
		"v0.29.4":                            {minor: 29, patch: 4, raw: "0.29.4"},
		"0.30.0-beta.1":                      {minor: 30, raw: "0.30.0-beta.1"},
		"v0.0.0-20261009094437-a8d6f5be81e5": {raw: "v0.0.0-20261009094437-a8d6f5be81e5", dev: true},
	} {
		if got, ok := parseVersion(in); !ok || got != want {
			t.Errorf("%s: %+v", in, got)
		}
	}
	for _, in := range []string{"", "not a version", "0.29"} {
		if v, ok := parseVersion(in); ok {
			t.Errorf("%q: %+v", in, v)
		}
	}
	for in, want := range map[string][4]bool{ // routes, user's ID, keys together, no expiry
		"v0.25.1": {true, false, false, false},
		"v0.26.1": {false, true, false, false},
		"v0.27.1": {false, true, false, false},
		"v0.28.0": {false, true, true, false},
		"v0.29.4": {false, true, true, true},
		"v1.0.0":  {false, true, true, true},
		"dev":     {false, true, true, true},
	} {
		v, _ := parseVersion(in)
		if got := [4]bool{v.routesAPI(), v.keyUserIsID(), v.keysTogether(), v.canDisableExpiry()}; got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func headscaleOf(t *testing.T, v string) *console {
	t.Helper()
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	if v == "0.25" {
		c.api.ok("GET /api/v1/routes", `{"routes":[]}`)
		return c
	}
	c.api.ok("GET /version", `{"version":"`+v+`"}`)
	return c
}

func TestFindsOutWhichHeadscale(t *testing.T) {
	const version, routes, nodes = "GET /version", "GET /api/v1/routes", "GET /api/v1/node"
	const newer = "GET /api/v2/tailnet/-/devices"
	for _, tt := range []struct {
		name    string
		answers map[string]answer
		code    string
		raw     string
		newer   bool
	}{
		{"0.29", map[string]answer{version: {status: 200, body: recorded(t, "v029/version")}}, "", "0.29.4", false},
		{"main", map[string]answer{
			version: {status: 200, body: recorded(t, "main/version")}, newer: {status: 200, body: recorded(t, "main/devices")},
		}, "", "v0.0.0-20261009094437-a8d6f5be81e5", true},
		{"0.30 without the newer API", map[string]answer{version: {status: 200, body: `{"version":"v0.30.1"}`}}, "", "0.30.1", false},
		{"0.25", map[string]answer{routes: {status: 200, body: `{"routes":[]}`}}, "", "0.25", false},
		{"0.26", map[string]answer{
			routes: {status: 404, body: recorded(t, "v029/routes_probe")}, nodes: {status: 200, body: `{"nodes":[]}`},
		}, "", "0.26", false},
		{"0.24", map[string]answer{version: {status: 200, body: `{"version":"v0.24.3"}`}}, protocol.CodeAdminVersion, "", false},
		{"nothing", nil, protocol.CodeAdminVersion, "", false},
		{"a web page everywhere", map[string]answer{
			version: {status: 200, body: "<html>"}, routes: {status: 200, body: "<html>"}, nodes: {status: 200, body: "<html>"},
		}, protocol.CodeAdminVersion, "", false},
		{"a wrong key", map[string]answer{
			version: {status: 200, body: recorded(t, "main/version")},
			newer:   {status: 401, body: recorded(t, "main/unauthorized")},
		}, protocol.CodeAdminUnauthorized, "", false},
		{"a wrong key in an old one", map[string]answer{routes: {status: 401, body: "Unauthorized"}}, protocol.CodeAdminUnauthorized, "", false},
		{"not now", map[string]answer{version: {status: 503}}, protocol.CodeAdminServer, "", false},
	} {
		c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
		for request, a := range tt.answers {
			c.api.on(request, a)
		}
		s, err := c.session(c.id)
		if err != nil {
			t.Fatal(err)
		}
		v, isNewer, err := s.detect(context.Background())
		if tt.code != "" {
			wantCode(t, err, tt.code)
		} else if err != nil || v.raw != tt.raw || isNewer != tt.newer {
			t.Errorf("%s: %+v, %v, %v", tt.name, v, isNewer, err)
		}
		if a := c.api.asked[0]; a.auth != "" {
			t.Errorf("%s: the key was sent for %s", tt.name, a.path)
		}
		if got := changesOf(c.api.paths()); got != nil {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
}

func TestDevicesOfHeadscale(t *testing.T) {
	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/node", recorded(t, "v029/nodes_tagged"))
	list, err := c.devices(true)
	if err != nil || len(list.Devices) != 3 || list.List.Server != "0.29.4" || !list.List.KeyOwner {
		t.Fatalf("%+v, %v", list, err)
	}
	first, tagged := list.Devices[0], list.Devices[2]
	if first.User != "alice" || !*first.Online || first.LastSeen != 0 || !*first.Authorized || !first.NeverExpires || first.Advertised == nil {
		t.Errorf("%+v", first)
	}
	if tagged.Name != "renamed-1" || tagged.User != "" || *tagged.Online || tagged.LastSeen == 0 || !tagged.NeverExpires {
		t.Errorf("%+v", tagged)
	}
	if a := c.api.last(t); a.auth != "Bearer "+hsKey || a.host != "headscale.lan:8080" {
		t.Errorf("%+v", a)
	}

	// Until 0.27 the tags are in other fields, and the owner is still there.
	c = headscaleOf(t, "v0.27.1")
	c.api.ok("GET /api/v1/node", `{"nodes":[{"id":"7","givenName":"old","user":{"id":"2","name":"bob"},
		"forcedTags":["tag:a"],"validTags":["tag:b","tag:a"],"invalidTags":["tag:x"]}]}`)
	list, err = c.devices(true)
	if err != nil || len(list.Devices) != 1 {
		t.Fatalf("%+v, %v", list, err)
	}
	same(t, "tags", list.Devices[0].Tags, []string{"tag:a", "tag:b"})
	if d := list.Devices[0]; d.User != "" || d.Online != nil {
		t.Errorf("%+v", d)
	}

	// The newer API does not say who is online.
	c = headscaleOf(t, "dev")
	c.api.ok("GET /api/v2/tailnet/-/devices", recorded(t, "main/devices"))
	list, err = c.devices(true)
	if err != nil || len(list.Devices) != 2 || list.Devices[0].Online != nil {
		t.Fatalf("not known is not offline: %+v, %v", list, err)
	}
	c.api.ok("GET /api/v1/node", recorded(t, "main/v1_nodes"))
	if list, err = c.devices(true); err != nil || list.Devices[0].Online == nil || !*list.Devices[0].Online {
		t.Errorf("%+v, %v", list, err)
	}
	// All types would be an empty list.
	c.api.ok("GET /api/v2/tailnet/-/users", recorded(t, "main/users"))
	users, err := c.Users(context.Background(), protocol.AdminListParams{Profile: c.id})
	if err != nil || len(users.Users) != 2 || c.api.last(t).path != "/api/v2/tailnet/-/users" {
		t.Errorf("%+v, %v", users, err)
	}
}

func TestChangesOfHeadscale(t *testing.T) {
	const node = `{"node":{"id":"3","givenName":"a","tags":["tag:x"],"approvedRoutes":[],"availableRoutes":["10.0.0.0/8"]}}`
	tags := []string{"tag:y"}
	for _, tt := range []struct {
		version string
		p       protocol.AdminChangeParams
		path    string
		body    string
	}{
		{"v0.26.0", protocol.AdminChangeParams{Action: protocol.AdminDeviceDelete}, "DELETE /api/v1/node/3", ""},
		{"v0.26.0", protocol.AdminChangeParams{Action: protocol.AdminDeviceExpire}, "POST /api/v1/node/3/expire", "{}"},
		{"v0.26.0", protocol.AdminChangeParams{Action: protocol.AdminDeviceRename, Value: "new"}, "POST /api/v1/node/3/rename/new", "{}"},
		{"v0.28.0", protocol.AdminChangeParams{Action: protocol.AdminDeviceSetTags, Values: tags}, "POST /api/v1/node/3/tags", `{"tags":["tag:y"]}`},
		{"v0.26.0", protocol.AdminChangeParams{Action: protocol.AdminDeviceRoutes, Values: []string{"10.0.0.0/8"}},
			"POST /api/v1/node/3/approve_routes", `{"routes":["10.0.0.0/8"]}`},
	} {
		c := headscaleOf(t, tt.version)
		c.api.ok("GET /api/v1/node/3", node)
		c.api.ok(tt.path, node)
		tt.p.Targets = []string{"3"}
		plan := c.preview(tt.p).Plan
		c.apply(plan)
		sent := false
		c.api.mu.Lock()
		for _, a := range c.api.asked {
			if a.method != "GET" {
				sent = true
				if a.method+" "+a.path != tt.path || a.body != tt.body {
					t.Errorf("%s: %+v", tt.p.Action, a)
				}
			}
		}
		c.api.mu.Unlock()
		if !sent {
			t.Errorf("%s was not sent", tt.p.Action)
		}
	}

	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/node/3", `{"node":{"id":"3","givenName":"a","expiry":"2027-01-01T00:00:00Z"}}`)
	c.api.ok("POST /api/v1/node/3/expire", "{}")
	c.change(protocol.AdminChangeParams{Action: protocol.AdminDeviceNoExpiry, Targets: []string{"3"}})
	same(t, "both ways", changesOf(c.api.paths()), []string{"POST /api/v1/node/3/expire?disableExpiry=true"})
	// The server's refusal is none of its failures, so the result is known.
	c.api.on("POST /api/v1/node/3/rename/b", answer{status: 500, body: recorded(t, "v029/node_rename_bad")})
	r := c.change(protocol.AdminChangeParams{Action: protocol.AdminDeviceRename, Targets: []string{"3"}, Value: "b"})
	if r.Result != protocol.AdminFailed || r.Code != protocol.CodeAdminInvalid || !strings.Contains(r.Error, "valid DNS label") {
		t.Errorf("%+v", r)
	}
	c.api.on("GET /api/v1/node/3", answer{status: 500, body: `{"code":2,"message":"record not found"}`})
	if got := c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceDelete, Targets: []string{"3"}}); got.Targets[0].Skip != "gone" {
		t.Errorf("%+v", got)
	}

	// What it accepts but does not do is never sent.
	c = headscaleOf(t, "v0.28.0")
	for _, action := range []string{
		protocol.AdminDeviceApprove, protocol.AdminDeviceUnapprove, protocol.AdminDeviceExpiry,
		protocol.AdminDeviceNoExpiry, protocol.AdminUserSuspend,
	} {
		_, err := c.Preview(context.Background(), protocol.AdminChangeParams{Profile: c.id, Action: action, Targets: []string{"3"}})
		wantCode(t, err, protocol.CodeAdminUnsupported)
	}
}

func TestRoutesOfHeadscale025(t *testing.T) {
	c := headscaleOf(t, "0.25")
	c.api.ok("GET /api/v1/node/5", `{"node":{"id":"5","givenName":"a"}}`)
	before := answer{status: 200, body: `{"routes":[
		{"id":"11","prefix":"10.0.0.0/24","advertised":true,"enabled":false},
		{"id":"12","prefix":"0.0.0.0/0","advertised":true,"enabled":true},
		{"id":"13","prefix":"::/0","advertised":true,"enabled":true}]}`}
	c.api.on("GET /api/v1/node/5/routes", before)
	for _, path := range []string{"11/enable", "12/disable", "13/disable"} {
		c.api.ok("POST /api/v1/routes/"+path, "{}")
	}
	change := protocol.AdminChangeParams{Action: protocol.AdminDeviceRoutes, Targets: []string{"5"}, Values: []string{"10.0.0.0/24"}}
	c.change(change)
	same(t, "one change for each route", changesOf(c.api.paths()), []string{
		"POST /api/v1/routes/11/enable", "POST /api/v1/routes/12/disable", "POST /api/v1/routes/13/disable",
	})
	c.api.on("POST /api/v1/routes/12/disable", answer{status: 403})
	r := c.change(change)
	if r.Result != protocol.AdminUnknown || !strings.Contains(r.Error, "only 1 of the routes") {
		t.Errorf("a part was changed: %+v", r)
	}
	c.api.on("POST /api/v1/routes/11/enable", answer{status: 403})
	if r := c.change(change); r.Result != protocol.AdminFailed {
		t.Errorf("nothing was changed: %+v", r)
	}
}

func TestKeysOfHeadscale(t *testing.T) {
	keys := func(c *console) []protocol.AdminKey {
		t.Helper()
		out, err := c.Keys(context.Background(), protocol.AdminListParams{Profile: c.id})
		if err != nil {
			t.Fatal(err)
		}
		return out.Keys
	}
	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/preauthkey", recorded(t, "v029/preauthkeys_after_expire"))
	all := keys(c)
	if len(all) != 5 {
		t.Fatalf("%+v", all)
	}
	if k := all[0]; k.Description != "hskey-auth-svBi7RSO58Pi-***" || !k.Invalid || k.User != "alice" { // used
		t.Errorf("%+v", k)
	}
	if k := all[2]; k.Invalid || k.User != "" || !k.Ephemeral || len(k.Tags) != 1 {
		t.Errorf("%+v", k)
	}
	if k := all[3]; !k.Invalid { // expired
		t.Errorf("%+v", k)
	}
	c.api.ok("POST /api/v1/preauthkey/expire", "{}")
	c.change(protocol.AdminChangeParams{Action: protocol.AdminKeyRevoke, Targets: []string{"4"}})
	c.api.mu.Lock()
	for _, a := range c.api.asked {
		if a.method == "POST" && a.body != `{"id":"4"}` {
			t.Errorf("%+v", a)
		}
	}
	c.api.mu.Unlock()

	create := protocol.AdminChangeParams{Action: protocol.AdminKeyCreate, Key: &protocol.AdminNewKey{Days: 1, Reusable: true}}
	create.Profile = c.id
	if _, err := c.Preview(context.Background(), create); err == nil {
		t.Error("a key without tags needs a user")
	}
	create.Key.User = "1"
	c.api.ok("POST /api/v1/preauthkey", recorded(t, "v029/preauthkey_create"))
	done := c.apply(c.preview(create).Plan)
	if !strings.HasPrefix(done.Secret, "hskey-auth-tXkSxdTPquZM-") {
		t.Errorf("%+v", done)
	}
	same(t, "the request", c.api.last(t).body,
		`{"ephemeral":false,"expiration":"2026-10-10T18:30:00Z","reusable":true,"user":"1"}`)

	// Each user has a list, and the keys in it are whole.
	c = headscaleOf(t, "0.25")
	const whole = "0123456789abcdef0123456789abcdef0123456789abcdef"
	c.api.ok("GET /api/v1/user", `{"users":[{"id":"1","name":"alice"},{"id":"2","name":"bob"}]}`)
	c.api.ok("GET /api/v1/preauthkey?user=alice", `{"preAuthKeys":[{"user":"alice","id":"3","key":"`+whole+`","expiration":"2026-12-01T00:00:00Z"}]}`)
	c.api.ok("GET /api/v1/preauthkey?user=bob", `{"preAuthKeys":[]}`)
	all = keys(c)
	if len(all) != 1 || all[0].Description != "01234567…" || all[0].User != "alice" {
		t.Errorf("%+v", all)
	}
	c.api.paths()
	c.api.ok("POST /api/v1/preauthkey/expire", "{}")
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminKeyRevoke, Targets: []string{"3"}})
	if strings.Contains(text(t, preview), whole) {
		t.Error("the whole key is in an answer")
	}
	c.apply(preview.Plan)
	sent := ""
	c.api.mu.Lock()
	for _, a := range c.api.asked {
		if a.method == "POST" {
			sent = a.body
		}
	}
	c.api.mu.Unlock()
	same(t, "the request", sent, `{"key":"`+whole+`","user":"alice"}`)
	if strings.Contains(text(t, c.Journal()), whole) {
		t.Error("the whole key is in the journal")
	}
}

func TestUsersOfHeadscale(t *testing.T) {
	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/user", recorded(t, "v029/users"))
	c.api.ok("GET /api/v1/node", recorded(t, "v029/nodes_tagged"))
	users, err := c.Users(context.Background(), protocol.AdminListParams{Profile: c.id})
	if err != nil || len(users.Users) != 2 {
		t.Fatalf("%+v, %v", users, err)
	}
	if u := users.Users[0]; u.Login != "alice" || *u.Devices != 1 || !*u.Online {
		t.Errorf("%+v", u)
	}
	c.api.ok("POST /api/v1/user", "{}")
	if r := c.change(protocol.AdminChangeParams{Action: protocol.AdminUserCreate, Value: "carol"}); r.Result != protocol.AdminDone {
		t.Errorf("%+v", r)
	}
	if a := c.api.last(t); a.body != `{"name":"carol"}` {
		t.Errorf("%+v", a)
	}
	c.api.paths()
	c.api.ok("POST /api/v1/user/2/rename/robert", "{}")
	c.change(protocol.AdminChangeParams{Action: protocol.AdminUserRename, Targets: []string{"2"}, Value: "robert"})
	same(t, "changes", changesOf(c.api.paths()), []string{"POST /api/v1/user/2/rename/robert"})
}

func TestListsAreLimited(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	one := `{"nodeId":"nA"}`
	c.api.ok(devicesAll, `{"devices":[`+one+strings.Repeat(","+one, maxEntries+1)+`]}`)
	list, err := c.devices(true)
	if err != nil || len(list.Devices) != maxEntries || list.List.Cut != 2 {
		t.Errorf("%d devices, %d cut, %v", len(list.Devices), list.List.Cut, err)
	}
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b", "c", "d", "e", "f"} {
		c.later(time.Second)
		s.keep(name, &listEntry{used: c.clock}, 0)
	}
	c.later(time.Second)
	if s.kept("devices", anyAge) == nil { // it is used, so it stays
		t.Fatal("the list is gone")
	}
	c.later(time.Second)
	s.keep("g", &listEntry{used: c.clock}, 0)
	if len(c.lists) != maxLists || s.kept("b", anyAge) != nil || s.kept("devices", anyAge) == nil {
		t.Errorf("%v", c.lists)
	}
	s.keep("old", &listEntry{}, -1)
	if s.kept("old", anyAge) != nil {
		t.Error("a list from before a change was kept")
	}
	s.outdated()
	if len(c.lists) != 0 {
		t.Error("a change keeps old lists")
	}
}

func TestVersionOfAnAccountsDevice(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, `{"devices":[{"nodeId":"nA","name":"a.example.ts.net","clientVersion":"1.104.0"}]}`)
	peers := []protocol.Node{{ID: "nA", Name: "a.example.ts.net"}, {ID: "nB", Name: "b.example.ts.net"}}
	home := protocol.Account{ID: "home", Peers: peers, Prefs: &protocol.Prefs{}}
	lab := home
	lab.ID, lab.ControlURL = "lab", "http://headscale.lan"
	c.host.set(home, lab)
	find := func(account, node string) protocol.AdminVersion {
		t.Helper()
		v, err := c.Version(context.Background(), account, node)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := find("lab", "nA"); v.Version != "" || len(c.api.paths()) != 0 {
		t.Errorf("a Headscale's device is not one of Tailscale: %+v", v)
	}
	same(t, "the version", find("home", "nA"), protocol.AdminVersion{Version: "1.104.0", At: c.clock.Unix(), Profile: "Test"})
	find("home", "nB")
	find("home", "nA")
	if n := len(c.api.paths()); n != 1 {
		t.Errorf("%d requests", n)
	}
	c.later(versionAge)
	c.api.on("GET /api/v2/tailnet/-/devices", answer{status: 403})
	c.api.on(devicesAll, answer{status: 403})
	find("home", "nA")
	find("home", "nA")
	if n := len(c.api.paths()); n != 1 {
		t.Errorf("%d requests after a failure", n)
	}
	c.later(versionFailed)
	find("home", "nA")
	if n := len(c.api.paths()); n != 1 {
		t.Errorf("%d requests a minute later", n)
	}
	// It never goes around a kill switch, and never asks the user.
	c.later(time.Hour)
	c.host.set(home, guarded("guard", "nExit"))
	find("home", "nA")
	if n := len(c.api.paths()); n != 0 {
		t.Errorf("%d requests without an answer", n)
	}
}

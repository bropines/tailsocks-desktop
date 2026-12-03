package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func waiting(all []protocol.AdminItem) (out []string) {
	for _, i := range all {
		out = append(out, i.Kind+" "+i.ID)
	}
	return out
}

// The cases are those of Android's AttentionTest.kt (c2224f4b).
func TestWhatWaits(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC).Unix()
	yes, no := true, false
	const day = 24 * 3600
	device := func(id string, change func(d *protocol.AdminDevice)) protocol.AdminDevice {
		d := protocol.AdminDevice{ID: id, Name: id + ".tail1234.ts.net", Authorized: &yes, KeyExpiry: now + 100*day}
		change(&d)
		return d
	}
	plain := func(*protocol.AdminDevice) {}
	expires := func(at int64) func(*protocol.AdminDevice) {
		return func(d *protocol.AdminDevice) { d.KeyExpiry = at }
	}
	pending := []string{"192.168.1.0/24", "0.0.0.0/0", "::/0"}
	enabled := pending[:1]
	for name, test := range map[string]struct {
		in   seen
		want []string
	}{
		"nothing was read": {},
		"approvals": {seen{
			devices: []protocol.AdminDevice{
				device("nNEW", func(d *protocol.AdminDevice) { d.Authorized = &no; d.KeyExpiry = now + day }),
				device("nSHARED", func(d *protocol.AdminDevice) { d.Authorized, d.External = &no, true }),
				device("nUNKNOWN", func(d *protocol.AdminDevice) { d.Authorized = nil }),
				device("nOK", plain),
			},
			users: []protocol.AdminUser{{ID: "uA", Login: "a", Status: "active"}, {ID: "uP", Status: "needs-approval"}},
		}, []string{"device_approval nNEW", "user_approval uP"}},
		"device keys": {seen{devices: []protocol.AdminDevice{
			device("nSOON", expires(now+3*day)), device("nLATER", expires(now+11*day)),
			device("nJUSTGONE", expires(now-2*day)), device("nLONGGONE", expires(now-60*day)), device("nZERO", expires(0)),
			device("nNEVER", func(d *protocol.AdminDevice) { d.KeyExpiry, d.NeverExpires = now+day, true }),
			device("nEPHEMERAL", func(d *protocol.AdminDevice) { d.KeyExpiry, d.Ephemeral = now+day, true }),
			device("nSHARED", func(d *protocol.AdminDevice) { d.KeyExpiry, d.External = now+day, true }),
		}}, []string{"device_expiry nJUSTGONE", "device_expiry nSOON"}},
		"keys": {seen{ownKey: "kOWN", ownExpires: now + 4*day, keys: []protocol.AdminKey{
			{ID: "kSOON", Type: "auth", Expires: now + 2*day},
			{ID: "kFAR", Type: "auth", Expires: now + 60*day},
			{ID: "kREVOKED", Type: "auth", Expires: now + day, Revoked: now - day},
			{ID: "kINVALID", Type: "auth", Expires: now + day, Invalid: true},
			{ID: "kGONE", Type: "auth", Expires: now - day, Invalid: true, Reusable: true},
			{ID: "kUSED", Type: "auth", Expires: now - day, Invalid: true},
			{ID: "kLONGGONE", Type: "auth", Expires: now - 8*day, Reusable: true},
			{ID: "kOTHER", Type: "api", Expires: now + day},
			{ID: "kOWN", Type: "auth", Expires: now + day},
		}}, []string{"credential_expiry kOWN", "key_expiry kGONE", "key_expiry kSOON"}},
		"its own one has ended":   {seen{ownKey: "kOWN", ownExpires: now - day}, []string{"credential_expiry kOWN"}},
		"its own one is far":      {seen{ownKey: "kOWN", ownExpires: now + 50*day}, nil},
		"it is refused, not late": {seen{ownKey: "kOWN", ownExpires: now + day, refused: true}, []string{"credential_refused "}},
		"routes, problems and updates": {seen{devices: []protocol.AdminDevice{
			device("nOLD", func(d *protocol.AdminDevice) { d.Update = true }),
			device("nROUTER", func(d *protocol.AdminDevice) { d.Advertised, d.Enabled = &pending, &enabled }),
			device("nDONE", func(d *protocol.AdminDevice) { d.Advertised, d.Enabled = &enabled, &pending }),
			device("nHALF", func(d *protocol.AdminDevice) { d.Advertised = &pending }),
			device("nCOPY", func(d *protocol.AdminDevice) { d.Copied = true }),
			device("nLOCK", func(d *protocol.AdminDevice) { d.LockError, d.External = "not signed", true }),
			device("nSHARED", func(d *protocol.AdminDevice) { d.Update, d.Copied, d.External = true, true, true }),
		}}, []string{"lock_error nLOCK", "copied nCOPY", "routes nROUTER", "update nOLD"}},
	} {
		got := test.in.items(now)
		if !slices.Equal(waiting(got), test.want) {
			t.Errorf("%s: %v", name, waiting(got))
		}
		for _, i := range got {
			if i.Kind == protocol.AdminWaitRoutes && !slices.Equal(i.Routes, pending[1:]) {
				t.Errorf("%v", i.Routes)
			}
		}
	}
}

const (
	usersAt = "/api/v2/tailnet/-/users"
	keysAt  = "/api/v2/tailnet/-/keys"
	ownAt   = "/api/v2/tailnet/-/keys/kAPI1CNTRL"
)

func (c *console) attention(refresh bool) protocol.AdminAttention {
	c.t.Helper()
	out, err := c.Attention(context.Background(), protocol.AdminListParams{Profile: c.id, Refresh: refresh})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func unsure(a protocol.AdminAttention) map[string]string {
	out := map[string]string{}
	for _, p := range a.Parts {
		out[p.Name] = strings.Join(p.Unknown, " ")
	}
	return out
}

func TestAttentionOnlySaysWhatItKnows(t *testing.T) {
	c := tailnetConsole(t)
	got := c.attention(false)
	same(t, "before anything was read", unsure(got), map[string]string{
		"devices": "missing", "users": "missing", "keys": "missing", "credential": "missing",
	})
	if paths := c.api.paths(); len(got.Items) != 0 || len(paths) != 0 {
		t.Errorf("%+v, and it has asked %v", got, paths)
	}

	c.api.ok(devicesAll, `{"devices":[
		{"nodeId":"nNEW","name":"new.x.ts.net","authorized":false,"enabledRoutes":[],"advertisedRoutes":[]},
		{"nodeId":"nODD","name":"odd.x.ts.net"}]}`)
	c.api.ok("GET "+usersAt, `{"users":[{"id":"u1","loginName":"a@example.com","status":"needs-approval"},{"id":5}]}`)
	c.api.on("GET "+keysAt, answer{status: 403, body: `{"message":"no"}`})
	c.api.ok("GET "+ownAt, `{"id":"kAPI1CNTRL","keyType":"api","expires":"2026-10-12T00:00:00Z"}`)
	got = c.attention(true)
	if want := []string{"device_approval nNEW", "user_approval u1", "credential_expiry kAPI1CNTRL"}; !slices.Equal(waiting(got.Items), want) {
		t.Errorf("%v", waiting(got.Items))
	}
	same(t, "what is not known", unsure(got), map[string]string{
		"devices": "approval routes", "users": "partial", "keys": "missing failed", "credential": "",
	})
	if p := got.Parts[2]; p.Code != protocol.CodeAdminForbidden || !strings.Contains(p.Error, "no") {
		t.Errorf("%+v", p)
	}
	if p := got.Parts[0]; p.At != c.now().Unix() || p.Until != c.now().Add(attentionAge).Unix() {
		t.Errorf("%+v", p)
	}
	c.api.paths()

	// What is too old says nothing, and nobody is asked.
	c.later(attentionAge)
	got = c.attention(false)
	if !slices.Equal(waiting(got.Items), []string{"credential_expiry kAPI1CNTRL"}) || unsure(got)["devices"] != "old" || got.Parts[0].At == 0 {
		t.Errorf("%+v", got)
	}
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("it has asked %v", paths)
	}

	// After a change, everything is missing.
	c.attention(true)
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	s.outdated()
	if got := unsure(c.attention(false)); got["devices"] != "missing" || !strings.Contains(got["users"], "missing") {
		t.Errorf("%v", got)
	}
}

func TestAttentionStopsAfterWhatIsTrueForAll(t *testing.T) {
	c := tailnetConsole(t)
	c.api.on(devicesAll, answer{status: 401, body: `{"message":"bad token"}`})
	if got := c.attention(true); !slices.Equal(waiting(got.Items), []string{"credential_refused "}) {
		t.Errorf("%+v", got)
	}
	if paths := c.api.paths(); len(paths) != 1 {
		t.Errorf("%v", paths)
	}

	// Without the user's answer nothing is sent, and the client must see that.
	c.host.set(protocol.Account{ID: "a1", Name: "Home", Options: protocol.Options{KillSwitch: true}})
	_, err := c.Attention(context.Background(), c.params())
	wantCode(t, err, protocol.CodeAdminAsk)
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("%v", paths)
	}
}

func TestAttentionHasALimit(t *testing.T) {
	c := tailnetConsole(t)
	var all []string
	for n := range maxItems + 3 {
		all = append(all, fmt.Sprintf(`{"nodeId":"n%d","name":"a","authorized":false}`, n))
	}
	c.api.ok(devicesAll, `{"devices":[`+strings.Join(all, ",")+`]}`)
	c.api.ok("GET "+usersAt, `{"users":[]}`)
	c.api.ok("GET "+keysAt, `{"keys":[]}`)
	if got := c.attention(true); len(got.Items) != maxItems || got.Cut != 3 {
		t.Errorf("%d items, and %d more", len(got.Items), got.Cut)
	}
}

func TestAttentionOfAHeadscale(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	c.api.ok("GET /api/v1/node", `{"nodes":[]}`)
	c.api.ok("GET /api/v1/user", `{"users":[]}`)
	c.api.ok("GET /api/v1/preauthkey", `{"preAuthKeys":[]}`)
	now := c.clock.Unix()
	const day = 24 * 3600
	at := func(n int64) string { return time.Unix(now+n*day, 0).UTC().Format(time.RFC3339) }
	key := func(prefix, end string) string { return `{"prefix":"` + prefix + `","expiration":` + end + `}` }
	const own = "hskey-api-AbCd-EfGh123-***"
	for name, tt := range map[string]struct {
		keys             string // "" is an error
		part, credential string
		items            []string
	}{
		"recorded":    {recorded(t, "v029/apikeys"), "", "", nil},
		"its own":     {`{"apiKeys":[` + key(own, `"`+at(3)+`"`) + `]}`, "", "", []string{"credential_expiry AbCd-EfGh123"}},
		"no end":      {`{"apiKeys":[` + key(own, `null`) + `]}`, "expiry", "expiry", nil},
		"a zero time": {`{"apiKeys":[` + key(own, `"0001-01-01T00:00:00Z"`) + `]}`, "expiry", "expiry", nil},
		"not there":   {`{"apiKeys":[` + key("hskey-api-Another12345-***", `"`+at(3)+`"`) + `]}`, "", "own_key", []string{"server_key_expiry Another12345"}},
		"twice":       {`{"apiKeys":[` + key(own, `"`+at(3)+`"`) + `,` + key(own, `"`+at(9)+`"`) + `]}`, "", "own_key", []string{"server_key_expiry AbCd-EfGh123"}},
		"others": {`{"apiKeys":[` + key(own, `"`+at(90)+`"`) + `,` + key("abcdefg", `"`+at(2)+`"`) + `,` + key("hijklmn***", `"`+at(-1)+`"`) +
			`,` + key("opqrstu", `"`+at(30)+`"`) + `]}`, "", "", []string{"server_key_expiry abcdefg"}},
		"unread":   {`{"apiKeys":[7,` + key(own, `"`+at(90)+`"`) + `]}`, "partial", "", nil},
		"an error": {"", "missing failed", "missing", nil},
	} {
		c.api.on("GET /api/v1/apikey", answer{status: 403, body: "no"})
		if tt.keys != "" {
			c.api.ok("GET /api/v1/apikey", tt.keys)
		}
		s, err := c.session(c.id)
		if err != nil {
			t.Fatal(err)
		}
		s.outdated()
		got := c.attention(true)
		if !slices.Equal(waiting(got.Items), tt.items) {
			t.Errorf("%s: %v", name, waiting(got.Items))
		}
		same(t, name, unsure(got), map[string]string{
			"devices": "server", "users": "", "keys": "", "server_keys": tt.part, "credential": tt.credential,
		})
	}
	c.api.ok("GET /api/v1/apikey", `{"apiKeys":[`+key(own, `"`+at(3)+`"`)+`]}`)
	if got := waiting(c.attention(true).Items); len(got) != 1 {
		t.Errorf("%v", got)
	}
	c.later(attentionAge)
	got := c.attention(false)
	if all := unsure(got); all["credential"] != "old" || all["server_keys"] != "old" || len(got.Items) != 0 {
		t.Errorf("an old list says something: %+v", got)
	}
}

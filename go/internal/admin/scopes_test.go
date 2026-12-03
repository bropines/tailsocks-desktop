package admin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	ownClient = "GET /api/v2/tailnet/-/keys/kCLIENT1CNTRL"
	getAToken = "POST /api/v2/oauth/token"
)

func access(scopes ...string) map[string]string {
	all, _ := rightsOf(scopes)
	out := map[string]string{}
	for _, one := range all {
		out[one.Scope] = one.Access
	}
	return out
}

// The cases of Android's CapabilitiesTest.kt, except that scopes that are not
// known are not ignored.
func TestWhatScopesAllow(t *testing.T) {
	const none, read, write, unknown = protocol.AdminAccessNone, protocol.AdminAccessRead, protocol.AdminAccessWrite, protocol.AdminAccessUnknown
	for scope, got := range access("all:read") {
		if got != read {
			t.Errorf("all:read, %s: %s", scope, got)
		}
	}
	for scope, got := range access("all") {
		want := write
		if scope == "logs:configuration" {
			want = read // there is no scope to change it
		}
		if got != want {
			t.Errorf("all, %s: %s", scope, got)
		}
	}
	for _, test := range []struct {
		scopes, want []string // "scope access"
	}{
		{[]string{"devices:core:read", "devices:core", "dns:read"}, []string{"devices:core write", "dns read", "users none", "devices:routes none"}},
		{[]string{"devices:core", "devices:core:read"}, []string{"devices:core write"}},
		{[]string{"all:read", " dns "}, []string{"dns write", "users read"}},
		{[]string{"logs:configuration"}, []string{"logs:configuration read"}},
		// An old or new one can be for anything that is not certain.
		{[]string{"devices", "dns", "users:read"}, []string{"dns write", "users read_more", "devices:core unknown", "policy_file unknown"}},
		{[]string{"new:read", "all:read"}, []string{"dns read_more", "logs:configuration read"}},
		{[]string{"devices:core:write"}, []string{"devices:core unknown"}},
	} {
		got := access(test.scopes...)
		for _, want := range test.want {
			scope, level, _ := strings.Cut(want, " ")
			if got[scope] != level {
				t.Errorf("%q, %s: %s, not %s", test.scopes, scope, got[scope], level)
			}
		}
	}
	_, other := rightsOf([]string{"new", "dns", "new", "old:read"})
	same(t, "the others", other, []string{"new", "old:read"})
}

// Each scope that a request may need is in the table.
func TestEveryScopeOfARequestIsAnArea(t *testing.T) {
	for _, e := range endpoints {
		if e.scope != "" && !slices.ContainsFunc(areas, func(a protocol.AdminScope) bool { return a.Scope == e.scope }) {
			t.Errorf("%s needs %s, which is no area", e.path, e.scope)
		}
	}
}

func (c *console) rights() (protocol.AdminRights, error) {
	return c.Rights(context.Background(), protocol.AdminParams{Profile: c.id})
}

func TestTheRightsOfAnOAuthClient(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth, Writable: true})
	c.api.ok(getAToken, `{"access_token":"short-token","expires_in":3600}`)
	c.api.ok(ownClient, `{"id":"kCLIENT1CNTRL","keyType":"client","scopes":["dns"],"tags":["tag:ci"]}`)
	got, err := c.rights()
	if err != nil || got.Why != "" || len(got.Areas) != len(areas) || got.At != c.clock.Unix() {
		t.Fatalf("%+v, %v", got, err)
	}
	same(t, "tags", got.Tags, []string{"tag:ci"})
	same(t, "requests", c.api.paths(), []string{getAToken, ownClient})

	// What says nothing about the rights never says that there are none.
	c.api.ok(ownClient, `{"id":"kCLIENT1CNTRL","keyType":"client"}`)
	if got, err = c.rights(); err != nil || got.Why != protocol.AdminRightsNoScopes || got.Areas != nil {
		t.Errorf("%+v, %v", got, err)
	}
	for name, test := range map[string]struct {
		answer answer
		code   string
	}{
		"it may not read itself": {answer{status: 403}, protocol.CodeAdminForbidden},
		"it is not there":        {answer{status: 404}, protocol.CodeAdminMissing},
		"another one":            {answer{status: 200, body: `{"id":"kOTHER","keyType":"client","scopes":["all"]}`}, protocol.CodeAdminUnclear},
		"no client":              {answer{status: 200, body: `{"id":"kCLIENT1CNTRL","keyType":"auth","scopes":["all"]}`}, protocol.CodeAdminUnclear},
		"too many": {
			answer{status: 200, body: `{"id":"kCLIENT1CNTRL","keyType":"client","scopes":["dns"` + strings.Repeat(`,"dns"`, maxValues) + `]}`},
			protocol.CodeAdminUnclear,
		},
	} {
		c.api.on(ownClient, test.answer)
		got, err := c.rights()
		if codeOf(err) != test.code || got.Areas != nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestOnlyAnOAuthClientHasRights(t *testing.T) {
	for _, kind := range []string{kindToken, kindHeadscale} {
		c := newConsole(t, protocol.AdminProfileParams{Kind: kind})
		_, err := c.rights()
		wantCode(t, err, protocol.CodeAdminUnsupported)
		if paths := c.api.paths(); len(paths) != 0 {
			t.Errorf("%s: %q", kind, paths)
		}
	}
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth})
	if _, err := c.SetSecret(c.id, "another-secret"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.rights(); err != nil || got.Why != protocol.AdminRightsNoID || len(c.api.paths()) != 0 {
		t.Errorf("%+v, %v", got, err)
	}
}

// What the rights say does not stop a change: only the server decides.
func TestRightsRefuseNothing(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth, Writable: true})
	c.api.ok(getAToken, `{"access_token":"short-token","expires_in":3600}`)
	c.api.ok(ownClient, `{"id":"kCLIENT1CNTRL","keyType":"client","scopes":["dns:read"]}`)
	if got, err := c.rights(); err != nil || got.Areas[0].Access != protocol.AdminAccessNone {
		t.Fatalf("%+v, %v", got, err)
	}
	const device = "/api/v2/device/nA"
	c.api.ok("GET "+device, `{"nodeId":"nA","name":"a.x","authorized":false}`)
	c.api.ok("POST "+device+"/authorized", "{}")
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceApprove, Targets: []string{"nA"}})
	c.api.paths()
	c.apply(preview.Plan)
	if !slices.Contains(c.api.paths(), "POST "+device+"/authorized") {
		t.Error("the change was not sent")
	}
}

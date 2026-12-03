package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	serverKeysAt = "GET /api/v1/apikey"
	endKeyAt     = "POST /api/v1/apikey/expire"
	createKeyAt  = "POST /api/v1/apikey"
	ownListed    = "hskey-api-AbCd-EfGh123-***"
)

func listed(prefixes ...string) string {
	out := []string{}
	for _, p := range prefixes {
		out = append(out, `{"prefix":"`+p+`","expiration":"2027-01-07T17:07:31Z"}`)
	}
	return `{"apiKeys":[` + strings.Join(out, ",") + `]}`
}

func (c *console) serverKeys() protocol.AdminServerKeys {
	c.t.Helper()
	out, err := c.ServerKeys(context.Background(), protocol.AdminListParams{Profile: c.id, Refresh: true})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func TestServerKeyIDs(t *testing.T) {
	for in, want := range map[string]string{
		ownListed: "AbCd-EfGh123", "abcdefg": "abcdefg", "abcdefg***": "abcdefg", "ab-de_g": "ab-de_g",
		"": "", "***": "", "abc": "", "hskey-api-short-***": "", "hskey-api-AbCd-EfGh123-secret": "",
		"AbCd-EfGh123": "", "abcdefg.secret": "", "abc/efg": "", "abcdefg\n": "",
	} {
		if got := serverKeyID(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestServerKeysOfHeadscale(t *testing.T) {
	c := headscaleOf(t, "v0.29.4")
	c.api.ok(serverKeysAt, recorded(t, "v029/apikeys"))
	out := c.serverKeys()
	same(t, "the keys", out.Keys, []protocol.AdminServerKey{
		{Prefix: "AbCd-EfGh123", Created: 1791565651, Expires: 1799341651, Own: true},
		{Prefix: "ZyXwVuTs9876", Created: 1791569871, Expires: 1791569871},
	})
	if !out.OwnKnown || out.List.Unread != 0 {
		t.Errorf("%+v", out)
	}
	c.api.ok(serverKeysAt, `{"apiKeys":[{"prefix":"what"},{"prefix":"abcdefg","expiration":null}]}`)
	out = c.serverKeys()
	if out.OwnKnown || out.List.Unread != 1 || len(out.Keys) != 1 || out.Keys[0].Expires != 0 || out.Keys[0].Own {
		t.Errorf("%+v", out)
	}
	tailscale := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	_, err := tailscale.ServerKeys(context.Background(), protocol.AdminListParams{Profile: tailscale.id})
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

// Without its own key, the profile could never do anything again.
func TestItsOwnServerKeyStays(t *testing.T) {
	const other = "hskey-api-ZyXwVuTs9876-***"
	for name, tt := range map[string]struct {
		secret, keys, target, skip string
	}{
		"its own":                {hsKey, listed(ownListed, other), "AbCd-EfGh123", protocol.AdminSkipOwnKey},
		"another one":            {hsKey, listed(ownListed, other), "ZyXwVuTs9876", ""},
		"its own is not there":   {hsKey, listed(other), "ZyXwVuTs9876", protocol.AdminSkipMaybeOwnKey},
		"its own is there twice": {hsKey, listed(ownListed, ownListed, other), "ZyXwVuTs9876", protocol.AdminSkipMaybeOwnKey},
		"itself, twice":          {hsKey, listed(ownListed, ownListed), "AbCd-EfGh123", protocol.AdminSkipMaybeOwnKey},
		"another one twice":      {hsKey, listed(ownListed, other, other), "ZyXwVuTs9876", protocol.AdminSkipMaybeOwnKey},
		"an odd secret":          {"something-else", listed(ownListed, other), "ZyXwVuTs9876", protocol.AdminSkipMaybeOwnKey},
		"an old one":             {"abcdefg.examplesecret", listed("abcdefg", other), "abcdefg", protocol.AdminSkipOwnKey},
		"an old one with stars":  {"abcdefg.examplesecret", listed("abcdefg***", other), "abcdefg", protocol.AdminSkipOwnKey},
		"next to an old one":     {"abcdefg.examplesecret", listed("abcdefg***", other), "ZyXwVuTs9876", ""},
		"it is not there":        {hsKey, listed(ownListed), "ZyXwVuTs9876", protocol.AdminSkipGone},
		"it has ended":           {hsKey, recorded(t, "v029/apikeys"), "ZyXwVuTs9876", protocol.AdminSkipUnchanged},
	} {
		c := headscaleOf(t, "v0.29.4")
		if _, err := c.SetSecret(c.id, tt.secret); err != nil {
			t.Fatal(err)
		}
		c.api.ok(serverKeysAt, tt.keys)
		out := c.preview(protocol.AdminChangeParams{Action: protocol.AdminServerKeyEnd, Targets: []string{tt.target}})
		if len(out.Targets) != 1 || out.Targets[0].Skip != tt.skip || (out.Plan == "") != (tt.skip != "") {
			t.Errorf("%s: %+v", name, out)
		}
		if len(c.posts()) != 0 {
			t.Errorf("%s: it was sent", name)
		}
	}
	// It is also looked at right before it is sent.
	c := headscaleOf(t, "v0.29.4")
	c.api.ok(serverKeysAt, listed(ownListed, other))
	plan := c.preview(protocol.AdminChangeParams{Action: protocol.AdminServerKeyEnd, Targets: []string{"ZyXwVuTs9876"}}).Plan
	c.api.ok(serverKeysAt, listed(other))
	if r := c.apply(plan).Results[0]; r.Result != protocol.AdminNotSent || len(c.posts()) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestEndsAServerKey(t *testing.T) {
	const other = "hskey-api-ZyXwVuTs9876-***"
	ended := strings.Replace(listed(ownListed, other), `***","expiration":"2027-01-07T17:07:31Z"}]`, `***","expiration":"2026-10-09T18:30:20Z"}]`, 1)
	if !strings.Contains(ended, "18:30:20") {
		t.Fatal(ended)
	}
	for name, tt := range map[string]struct {
		answer  answer
		after   string
		want    string
		checked bool
	}{
		"yes, by a clock that is before ours": {answer{status: 200, body: "{}"}, ended, protocol.AdminDone, true},
		"it is still there":                   {answer{status: 200, body: "{}"}, listed(ownListed, other), protocol.AdminUnknown, false},
		"not there":                           {answer{status: 500, body: `{"code":2,"message":"record not found"}`}, ended, protocol.AdminFailed, false},
		"another error":                       {answer{status: 500, body: `{"code":2,"message":"saving: record not found"}`}, ended, protocol.AdminUnknown, false},
		"no answer":                           {answer{cut: true}, ended, protocol.AdminUnknown, false},
	} {
		c := headscaleOf(t, "v0.25.1")
		now := answer{status: 200, body: listed(ownListed, other)}
		c.api.on(serverKeysAt, now, now, answer{status: 200, body: tt.after})
		c.api.on(endKeyAt, tt.answer)
		r := c.change(protocol.AdminChangeParams{Action: protocol.AdminServerKeyEnd, Targets: []string{"ZyXwVuTs9876"}})
		if r.Result != tt.want || r.Checked != tt.checked {
			t.Errorf("%s: %+v", name, r)
		}
		if all := c.posts(); len(all) != 1 || all[0].body != `{"prefix":"ZyXwVuTs9876"}` {
			t.Errorf("%s: %+v", name, all)
		}
	}
}

func TestANewServerKeyIsShownOnce(t *testing.T) {
	create := protocol.AdminChangeParams{Action: protocol.AdminServerKeyCreate, Days: 30}
	const oldKey = "abcdefg.0123456789abcdef0123456789abcdef"
	for name, tt := range map[string]struct {
		answer answer
		want   string
		secret string
	}{
		"yes":          {answer{status: 200, body: recorded(t, "v029/apikey_create")}, protocol.AdminDone, "hskey-api-Nn0Pp1Qq2-Rr-" + strings.Repeat("S", 64)},
		"an old one":   {answer{status: 200, body: `{"apiKey":"` + oldKey + `"}`}, protocol.AdminDone, oldKey},
		"no key":       {answer{status: 200, body: "{}"}, protocol.AdminUnknown, ""},
		"only a part":  {answer{status: 200, body: `{"apiKey":"hskey-api-Nn0Pp1Qq2-Rr-***"}`}, protocol.AdminUnknown, ""},
		"a web page":   {answer{status: 200, body: "<html>"}, protocol.AdminUnknown, ""},
		"no answer":    {answer{cut: true}, protocol.AdminUnknown, ""},
		"not found":    {answer{status: 500, body: `{"code":2,"message":"record not found"}`}, protocol.AdminUnknown, ""},
		"in the error": {answer{status: 500, body: `{"code":2,"message":"made ` + oldKey + `"}`}, protocol.AdminUnknown, ""},
		"refused":      {answer{status: 401, body: "Unauthorized"}, protocol.AdminFailed, ""},
	} {
		c := headscaleOf(t, "v0.29.4")
		c.api.on(createKeyAt, tt.answer)
		preview := c.preview(create)
		same(t, name, preview.Targets, []protocol.AdminPlanned{{
			Name: headscaleAt, After: []string{"30"}, Warnings: warnings(protocol.AdminWarnServerKey),
		}})
		if len(c.posts()) != 0 {
			t.Errorf("%s: it was sent before the yes", name)
		}
		done := c.apply(preview.Plan)
		if done.Results[0].Result != tt.want || done.Secret != tt.secret {
			t.Errorf("%s: %+v", name, done)
		}
		all := c.posts()
		if len(all) != 1 || all[0].body != `{"expiration":"2026-11-08T18:30:00Z"}` {
			t.Errorf("%s: %+v", name, all)
		}
		for _, v := range []any{done.Results, c.Journal()} {
			if s := text(t, v); strings.Contains(s, "abcdefg") || strings.Contains(s, "SSSS") {
				t.Errorf("%s: the key is in %s", name, s)
			}
		}
	}
	for days, ok := range map[int]bool{-1: false, 0: false, 1: true, 365: true, 366: false} {
		if _, err := checkChange(&protocol.AdminChangeParams{Action: protocol.AdminServerKeyCreate, Days: days}); (err == nil) != ok {
			t.Errorf("%d days: %v", days, err)
		}
	}
}

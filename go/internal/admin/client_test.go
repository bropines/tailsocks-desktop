package admin

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	createAt  = "POST /api/v2/tailnet/-/keys"
	newSecret = "tskey-client-kNEW-examplesecretexample"
)

func newClient(description string, tags []string, scopes ...string) protocol.AdminChangeParams {
	return protocol.AdminChangeParams{Action: protocol.AdminClientCreate, Client: &protocol.AdminNewClient{
		Description: description, Scopes: scopes, Tags: tags,
	}}
}

// The cases of OAuthScopesTest in Android's KeyRulesTest.kt. But a scope that
// cannot be sent is an error here, and not changed into another one.
func TestTheScopesOfANewClient(t *testing.T) {
	for _, test := range []struct{ asked, want []string }{
		{[]string{"dns:read", "devices:core", "logs:configuration:read"}, []string{"devices:core", "dns:read", "logs:configuration:read"}},
		{[]string{"dns:read", "all"}, []string{"all"}},
		{[]string{"users:read", "dns", "all:read"}, []string{"all:read", "dns"}},
		{[]string{"dns", "dns:read", "dns"}, []string{"dns"}},
		{[]string{"all", "all:read"}, []string{"all"}},
	} {
		got, err := clientScopes(test.asked)
		if err != nil || !slices.Equal(got, test.want) {
			t.Errorf("%q: %q, %v", test.asked, got, err)
		}
	}
	for _, asked := range [][]string{
		nil, {""}, {":read"}, {"new"}, {"dns", "new:read"}, {"logs:configuration"}, {"dns:write"}, {" dns"}, {"DNS"},
		{"dns:read:read"}, {"all", "new"},
	} {
		if got, err := clientScopes(asked); err == nil {
			t.Errorf("%q: %q", asked, got)
		}
	}
	for _, a := range areas {
		if got, err := clientScopes([]string{a.Scope + ":read"}); err != nil || len(got) != 1 {
			t.Errorf("%s: %q, %v", a.Scope, got, err)
		}
	}
}

func TestWhatANewClientNeeds(t *testing.T) {
	tag := []string{"tag:ci"}
	for name, test := range map[string]struct {
		params protocol.AdminChangeParams
		ok     bool
	}{
		"only reading":           {newClient("ci", nil, "all:read", "auth_keys:read", "dns"), true},
		"devices without a tag":  {newClient("ci", nil, "devices:core", "dns:read"), false},
		"keys without a tag":     {newClient("ci", nil, "auth_keys"), false},
		"all without a tag":      {newClient("ci", nil, "all"), false},
		"all with a tag":         {newClient("ci", tag, "all"), true},
		"no scope":               {newClient("ci", tag), false},
		"no description":         {newClient(" ", nil, "dns"), false},
		"a wrong description":    {newClient("a_b", nil, "dns"), false},
		"a long description":     {newClient(strings.Repeat("x", 51), nil, "dns"), false},
		"a wrong tag":            {newClient("ci", []string{"a b"}, "dns"), false},
		"nothing about a client": {protocol.AdminChangeParams{Action: protocol.AdminClientCreate}, false},
	} {
		if _, err := checkChange(&test.params); (err == nil) != test.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The question has each scope and tag that is sent, and nothing else is sent.
func TestANewClientIsExactlyWhatWasAsked(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	c.api.ok(createAt, `{"id":"kNEW","key":"`+newSecret+`","keyType":"client","scopes":["dns:read","auth_keys"],"tags":["tag:ci"]}`)
	preview := c.preview(newClient(" ci ", []string{"ci"}, "dns:read", "auth_keys", "auth_keys:read"))
	if slices.Contains(c.api.paths(), createAt) {
		t.Fatal("it was sent before the question")
	}
	same(t, "the question", preview.Targets, []protocol.AdminPlanned{{
		Name: "ci", After: []string{"auth_keys", "dns:read", "tag:ci"},
		Warnings: []protocol.AdminWarning{{Code: "client_forever"}, {Code: "client_writes", Count: 1}},
	}})
	done := c.apply(preview.Plan)
	if done.Secret != newSecret || done.Results[0].Result != protocol.AdminDone || done.Results[0].Error != "" {
		t.Errorf("%+v", done)
	}
	same(t, "the request", c.api.last(t).body, `{"description":"ci","keyType":"client","scopes":["auth_keys","dns:read"],"tags":["tag:ci"]}`)
	if _, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: preview.Plan}); err == nil {
		t.Error("the plan was used twice")
	}

	// Without tags there are none in the request.
	c.api.ok(createAt, `{"key":"`+newSecret+`"}`)
	c.apply(c.preview(newClient("ci", nil, "all:read")).Plan)
	same(t, "the request", c.api.last(t).body, `{"description":"ci","keyType":"client","scopes":["all:read"]}`)
	for scope, want := range map[string]bool{
		"all": true, "oauth_keys": true, "federated_keys": true, "api_access_tokens": true, "policy_file": true, "users": true,
		"dns": false, "auth_keys": false, "policy_file:read": false, "all:read": false,
	} {
		found := codes(c.preview(newClient("ci", []string{"tag:ci"}, scope)).Targets[0])
		if slices.Contains(found, protocol.AdminWarnClientPower) != want {
			t.Errorf("%s: %q", scope, found)
		}
	}
}

// Whatever happens, it is sent only once, and the secret is only in the one
// answer, also if the rest of it is not clear.
func TestANewClientIsSentOnceAndItsSecretIsShownOnce(t *testing.T) {
	const asked = `"keyType":"client","scopes":["dns"]`
	for name, test := range map[string]struct {
		answer answer
		result string
		secret bool
	}{
		"made":                 {answer{status: 200, body: `{"key":"` + newSecret + `",` + asked + `}`}, protocol.AdminDone, true},
		"only the secret":      {answer{status: 200, body: `{"key":"` + newSecret + `"}`}, protocol.AdminDone, true},
		"no answer":            {answer{cut: true}, protocol.AdminUnknown, false},
		"an error of it":       {answer{status: 502, body: newSecret}, protocol.AdminUnknown, false},
		"it is refused":        {answer{status: 403, body: `{"message":"no"}`}, protocol.AdminFailed, false},
		"empty":                {answer{status: 200}, protocol.AdminUnknown, false},
		"no secret":            {answer{status: 200, body: `{` + asked + `}`}, protocol.AdminUnknown, false},
		"a hidden secret":      {answer{status: 200, body: `{"key":"tskey-client-***",` + asked + `}`}, protocol.AdminUnknown, false},
		"another kind":         {answer{status: 200, body: `{"key":"` + newSecret + `","keyType":"auth"}`}, protocol.AdminUnknown, true},
		"more scopes":          {answer{status: 200, body: `{"key":"` + newSecret + `","scopes":["dns","all"]}`}, protocol.AdminUnknown, true},
		"no scopes":            {answer{status: 200, body: `{"key":"` + newSecret + `","scopes":[]}`}, protocol.AdminUnknown, true},
		"another tag":          {answer{status: 200, body: `{"key":"` + newSecret + `","tags":["tag:x"]}`}, protocol.AdminUnknown, true},
		"scopes as a text":     {answer{status: 200, body: `{"key":"` + newSecret + `","scopes":"dns"}`}, protocol.AdminUnknown, true},
		"the key is no string": {answer{status: 200, body: `{"key":["` + newSecret + `"]}`}, protocol.AdminUnknown, false},
	} {
		c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
		c.api.on(createAt, test.answer)
		plan := c.preview(newClient("ci", nil, "dns")).Plan
		c.api.paths()
		done := c.apply(plan)
		sent := 0
		for _, path := range c.api.paths() {
			if path == createAt {
				sent++
			}
		}
		r := done.Results[0]
		if sent != 1 || r.Result != test.result || (done.Secret == newSecret) != test.secret || r.Checked {
			t.Errorf("%s: sent %d times, %+v", name, sent, done)
		}
		if r.Result == protocol.AdminUnknown && test.answer.status == 200 && !strings.Contains(r.Error, "revoke") {
			t.Errorf("%s: %s", name, r.Error)
		}
		entries := c.Journal().Entries
		if len(entries) != 1 || entries[0].Result != test.result || entries[0].After != "dns" {
			t.Errorf("%s: %+v", name, entries)
		}
		seen := []string{text(t, r), text(t, entries), text(t, c.profile())}
		err := filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(path)
			seen = append(seen, string(b))
			return err
		})
		if err != nil || len(seen) < 5 {
			t.Fatalf("%s: %d texts, %v", name, len(seen), err)
		}
		for _, text := range seen {
			if strings.Contains(text, "examplesecret") {
				t.Errorf("%s: the secret is in %s", name, text)
			}
		}
	}
}

func TestANewClientNeedsTailscaleAndAProfileThatCanChangeSomething(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	p := newClient("ci", nil, "dns")
	p.Profile = c.id
	_, err := c.Preview(context.Background(), p)
	wantCode(t, err, protocol.CodeAdminReadOnly)

	h := policyConsole(t, "0.29.0")
	p.Profile = h.id
	_, err = h.Preview(context.Background(), p)
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

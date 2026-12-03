package admin

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	getACL      = "GET /api/v2/tailnet/-/acl"
	getSettings = "GET /api/v2/tailnet/-/settings"
	checkACL    = "POST /api/v2/tailnet/-/acl/validate"
	saveACL     = "POST /api/v2/tailnet/-/acl"

	oldPolicy = "{\n\t// SECRETCOMMENT\n\t\"acls\": [\n\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:*\"]},\n\t],\n}\n"
	newPolicy = "{\n\t// SECRETCOMMENT\n\t\"acls\": [\n\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:443\"]},\n\t],\n}\n"
	otherText = "{\"acls\": [], /* by someone else */}\n"
)

func acl(text, etag string) answer {
	return answer{status: 200, body: text, header: map[string]string{"ETag": etag}}
}

// policyConsole is at Tailscale, or at a Headscale of this version.
func policyConsole(t *testing.T, headscale string) *console {
	p := protocol.AdminProfileParams{Kind: kindToken, Writable: true}
	if headscale != "" {
		p.Kind = kindHeadscale
	}
	c := newConsole(t, p)
	c.api.on(getACL, acl(oldPolicy, "e1"))
	c.api.ok(getSettings, `{"aclsExternallyManagedOn":false}`)
	c.api.ok(checkACL, "")
	c.api.ok(devicesAll, `{"devices":[]}`)
	c.api.ok("GET /api/v2/tailnet/-/users", `{"users":[]}`)
	c.api.ok("GET /version", `{"version":"v`+headscale+`"}`)
	c.api.ok("GET /api/v1/node", `{"nodes":[]}`)
	c.api.ok("GET /api/v1/user", `{"users":[]}`)
	c.api.ok("GET /api/v1/policy", `{"policy":`+text(t, oldPolicy)+`,"updatedAt":"2026-10-09T18:18:48Z"}`)
	c.api.ok("POST /api/v1/policy/check", "{}")
	return c
}

func (c *console) read() protocol.AdminPolicy {
	c.t.Helper()
	out, err := c.Policy(context.Background(), protocol.AdminParams{Profile: c.id})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *console) review(text, rev string) protocol.AdminPolicyReview {
	c.t.Helper()
	out, err := c.PolicyReview(context.Background(), protocol.AdminPolicyParams{Profile: c.id, Text: text, Rev: rev})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func saveOf(review string) protocol.AdminChangeParams {
	return protocol.AdminChangeParams{
		Action: protocol.AdminPolicySave, Targets: []string{protocol.AdminPolicyTarget}, Value: review,
	}
}

func (c *console) all() []asked {
	c.api.mu.Lock()
	defer c.api.mu.Unlock()
	return slices.Clone(c.api.asked)
}

func TestPolicyIsReviewedAskedAboutAndSavedOnce(t *testing.T) {
	c := policyConsole(t, "")
	p := c.read()
	if p.Text != oldPolicy || p.Place != protocol.AdminPolicyTailscale || p.Locked != "" || p.Unguarded || p.Rev == "" {
		t.Fatalf("%+v", p)
	}
	c.api.paths()
	r := c.review(newPolicy, p.Rev)
	if r.Review == "" || r.Same || r.Added != 1 || r.Removed != 1 || len(r.Changes) != 1 || r.Changes[0].Line != 4 {
		t.Fatalf("%+v", r)
	}
	for _, a := range c.all() {
		if a.method == "POST" && (a.path != "/api/v2/tailnet/-/acl/validate" || a.body != newPolicy || a.header.Get("Content-Type") != typeHuJSON) {
			t.Errorf("%+v", a)
		}
	}
	same(t, "the review sends", changesOf(c.api.paths()), []string{checkACL})

	preview := c.preview(saveOf(r.Review))
	if preview.Plan == "" || len(preview.Targets) != 1 || preview.Targets[0].Skip != "" {
		t.Fatalf("%+v", preview)
	}
	same(t, "the question sends", changesOf(c.api.paths()), nil)
	c.api.on(getACL, acl(oldPolicy, "e1"), acl(newPolicy, "e2"))
	c.api.on(saveACL, acl(newPolicy, "e2"))
	done := c.apply(preview.Plan).Results[0]
	if done.Result != protocol.AdminDone || !done.Checked {
		t.Errorf("%+v", done)
	}
	for _, a := range c.all() {
		if a.method == "POST" && (a.body != newPolicy || a.header.Get("If-Match") != `"e1"` || a.header.Get("Content-Type") != typeHuJSON) {
			t.Errorf("%+v", a)
		}
	}
	same(t, "the save sends", changesOf(c.api.paths()), []string{saveACL})

	// The journal is right, and has no text of a policy.
	entries := c.Journal().Entries
	if len(entries) != 1 || entries[0].Action != protocol.AdminPolicySave || entries[0].Result != protocol.AdminDone ||
		!strings.HasPrefix(entries[0].Before, "sha256 ") || !strings.HasSuffix(entries[0].After, " (+1 -1)") {
		t.Errorf("%+v", entries)
	}
	b, err := os.ReadFile(c.Console.journal.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, never := range []string{"SECRETCOMMENT", "acls", r.Review} {
		if strings.Contains(string(b), never) || strings.Contains(text(t, preview), never) {
			t.Errorf("%s is in %s or in %+v", never, b, preview)
		}
	}
	// The same save again does nothing.
	if again := c.preview(saveOf(r.Review)); again.Plan != "" || again.Targets[0].Skip != protocol.AdminSkipUnchanged {
		t.Errorf("%+v", again)
	}
}

func TestPolicyOfSomeoneElseIsNeverOverwritten(t *testing.T) {
	c := policyConsole(t, "")
	rev := c.read().Rev

	// Before the review: the new version, and nothing else is sent.
	c.api.on(getACL, acl(otherText, "e2"))
	c.api.paths()
	r := c.review(newPolicy, rev)
	if r.Newer == nil || r.Newer.Text != otherText || r.Newer.Rev == rev || r.Review != "" || r.Lines != nil || r.Check != nil {
		t.Errorf("%+v", r)
	}
	same(t, "the review sends", changesOf(c.api.paths()), nil)

	// Between the review and the question. The same text with another ETag is
	// another version, too.
	for _, other := range []answer{acl(otherText, "e2"), acl(oldPolicy, "e2")} {
		c.api.on(getACL, acl(oldPolicy, "e1"))
		r = c.review(newPolicy, rev)
		c.api.on(getACL, other)
		if p := c.preview(saveOf(r.Review)); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipNewer {
			t.Errorf("%+v", p)
		}
	}

	// Between the question and the save.
	c.api.on(getACL, acl(oldPolicy, "e1"))
	plan := c.preview(saveOf(c.review(newPolicy, rev).Review)).Plan
	c.api.on(getACL, acl(otherText, "e2"))
	c.api.paths()
	if got := c.apply(plan).Results[0]; got.Result != protocol.AdminNotSent || got.Code != protocol.CodeAdminChanged {
		t.Errorf("%+v", got)
	}
	same(t, "the save sends", changesOf(c.api.paths()), nil)

	// At the same moment: the server compares the ETag.
	c.api.on(getACL, acl(oldPolicy, "e1"))
	c.api.on(saveACL, answer{status: 412, body: `{"message":"precondition failed, invalid old hash"}`})
	got := c.change(saveOf(c.review(newPolicy, rev).Review))
	if got.Result != protocol.AdminFailed || got.Code != protocol.CodeAdminConflict {
		t.Errorf("%+v", got)
	}

	// The server has accepted it, but now shows something else.
	c.api.ok(saveACL, newPolicy)
	plan = c.preview(saveOf(c.review(newPolicy, rev).Review)).Plan
	c.api.on(getACL, acl(oldPolicy, "e1"), acl(otherText, "e3"))
	if got := c.apply(plan).Results[0]; got.Result != protocol.AdminUnknown || got.Checked {
		t.Errorf("%+v", got)
	}
}

func TestPolicySaveWithoutAnAnswerIsUnknown(t *testing.T) {
	for _, bad := range []answer{{cut: true}, {status: 502}} {
		c := policyConsole(t, "")
		rev := c.read().Rev
		c.api.on(saveACL, bad)
		plan := c.preview(saveOf(c.review(newPolicy, rev).Review)).Plan
		c.api.paths()
		if got := c.apply(plan).Results[0]; got.Result != protocol.AdminUnknown {
			t.Errorf("%+v", got)
		}
		same(t, "the save sends", changesOf(c.api.paths()), []string{saveACL})
		if e := c.Journal().Entries; len(e) != 1 || e[0].Result != protocol.AdminUnknown {
			t.Errorf("%+v", e)
		}
	}
}

// There is no way to save a text that was not compared.
func TestOnlyAReviewedPolicyCanBeSaved(t *testing.T) {
	c := policyConsole(t, "")
	rev := c.read().Rev
	refused := func(params protocol.AdminChangeParams, code string) {
		t.Helper()
		params.Profile = c.id
		_, err := c.Preview(context.Background(), params)
		wantCode(t, err, code)
	}
	first := c.review(newPolicy, rev).Review
	second := c.review(newPolicy+"// more\n", rev).Review
	refused(saveOf(first), protocol.CodeAdminChanged)
	refused(saveOf(newPolicy), protocol.CodeAdminChanged)
	if c.preview(saveOf(second)).Plan == "" {
		t.Error("the last one cannot be saved")
	}
	// A review that ends without a result also ends the one before.
	if r := c.review("{", rev); r.Issue == nil || r.Issue.Line != 1 || r.Review != "" {
		t.Errorf("%+v", r)
	}
	refused(saveOf(second), protocol.CodeAdminChanged)

	last := c.review(newPolicy, rev).Review
	c.later(reviewAge + time.Second)
	refused(saveOf(last), protocol.CodeAdminChanged)
	for _, params := range []protocol.AdminChangeParams{
		saveOf(""), {Action: protocol.AdminPolicySave, Targets: []string{"other"}, Value: last},
	} {
		params.Profile = c.id
		if _, err := c.Preview(context.Background(), params); err == nil {
			t.Errorf("%+v is accepted", params)
		}
	}
	if r := c.review(oldPolicy, rev); r.Review != "" || !r.Same {
		t.Errorf("nothing to save: %+v", r)
	}

	// A change of only a comment is one, too.
	comment := strings.Replace(oldPolicy, "SECRETCOMMENT", "Other", 1)
	if r := c.review(comment, rev); r.Review == "" || !r.Same || r.Added != 1 ||
		c.preview(saveOf(r.Review)).Targets[0].Skip != "" {
		t.Errorf("%+v", r)
	}
	last = c.review(newPolicy, rev).Review
	if _, err := c.Save(protocol.AdminProfileParams{Profile: c.id, Name: "Test", Kind: kindToken}); err != nil {
		t.Fatal(err)
	}
	refused(saveOf(last), protocol.CodeAdminReadOnly)
	if got := changesOf(c.api.paths()); slices.Contains(got, saveACL) {
		t.Errorf("%v", got)
	}
}

func TestTheServerMustAcceptThePolicy(t *testing.T) {
	for name, tc := range map[string]struct {
		answer answer
		result string
		says   string
	}{
		"nothing":      {answer{status: 200}, protocol.AdminPolicyCheckOK, ""},
		"an object":    {answer{status: 200, body: "{}"}, protocol.AdminPolicyCheckOK, ""},
		"null in it":   {answer{status: 200, body: `{"message":"","data":null}`}, protocol.AdminPolicyCheckOK, ""},
		"tests":        {answer{status: 200, body: `{"message":"test(s) failed","data":[{"user":"a@example.com","errors":["want: Drop"]}]}`}, protocol.AdminPolicyCheckRefused, "a@example.com: want: Drop"},
		"only data":    {answer{status: 200, body: `{"data":[{"new":1}]}`}, protocol.AdminPolicyCheckRefused, `{"new":1}`},
		"other data":   {answer{status: 200, body: `{"data":{"new":1}}`}, protocol.AdminPolicyCheckRefused, `{"new":1}`},
		"other text":   {answer{status: 200, body: `{"message":7}`}, protocol.AdminPolicyCheckRefused, "7"},
		"a web page":   {answer{status: 200, body: "<html>"}, protocol.AdminPolicyCheckRefused, "<html>"},
		"a 400":        {answer{status: 400, body: `{"message":"line 3, column 5: invalid"}`}, protocol.AdminPolicyCheckRefused, "line 3, column 5"},
		"no right":     {answer{status: 403}, protocol.AdminPolicyCheckFailed, "403"},
		"not reached":  {answer{status: 502}, protocol.AdminPolicyCheckFailed, "502"},
		"no such page": {answer{status: 404}, protocol.AdminPolicyCheckFailed, "404"},
	} {
		c := policyConsole(t, "")
		c.api.on(checkACL, tc.answer)
		r := c.review(newPolicy, c.read().Rev)
		if r.Check.Result != tc.result || !strings.Contains(strings.Join(r.Check.Messages, "\n"), tc.says) {
			t.Errorf("%s: %+v", name, r.Check)
		}
		if (r.Review != "") != (tc.result == protocol.AdminPolicyCheckOK) || len(r.Lines) == 0 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestWhereThePolicyIs(t *testing.T) {
	for name, tc := range map[string]struct {
		settings, policy answer
		place, locked    string
	}{
		"here":           {answer{status: 200, body: `{"aclsExternallyManagedOn":false}`}, acl(oldPolicy, "e1"), protocol.AdminPolicyTailscale, ""},
		"elsewhere":      {answer{status: 200, body: `{"aclsExternallyManagedOn":true}`}, acl(oldPolicy, "e1"), protocol.AdminPolicyElsewhere, protocol.AdminPolicyLockedElsewhere},
		"not said":       {answer{status: 200, body: `{}`}, acl(oldPolicy, "e1"), protocol.AdminPolicyUnknown, ""},
		"no right":       {answer{status: 403}, acl(oldPolicy, "e1"), protocol.AdminPolicyUnknown, ""},
		"no ETag":        {answer{status: 200, body: `{}`}, acl(oldPolicy, " "), protocol.AdminPolicyUnknown, protocol.AdminPolicyLockedNoETag},
		"too large":      {answer{status: 200, body: `{}`}, acl("{}"+strings.Repeat("\n", protocol.MaxAdminPolicy/2), "e1"), protocol.AdminPolicyUnknown, protocol.AdminPolicyLockedSize},
		"not a policy":   {answer{status: 200, body: `{}`}, acl("{", "e1"), protocol.AdminPolicyUnknown, ""},
		"another answer": {answer{status: 200, body: `[]`}, acl(oldPolicy, "e1"), protocol.AdminPolicyUnknown, ""},
	} {
		c := policyConsole(t, "")
		c.api.on(getSettings, tc.settings)
		c.api.on(getACL, tc.policy)
		p := c.read()
		if p.Place != tc.place || p.Locked != tc.locked || p.Text != tc.policy.body {
			t.Errorf("%s: %s, %q", name, p.Place, p.Locked)
		}
		if r := c.review(newPolicy, p.Rev); (r.Review != "") != (tc.locked == "") || len(r.Lines) == 0 {
			t.Errorf("%s: review %q", name, r.Review)
		}
	}
	// What could not be shown and sent back unchanged is not shown.
	c := policyConsole(t, "")
	c.api.on(getACL, acl("{\"a\": \"\xff\"}", "e1"))
	_, err := c.Policy(context.Background(), protocol.AdminParams{Profile: c.id})
	wantCode(t, err, protocol.CodeAdminUnclear)
	_, err = c.PolicyReview(context.Background(), protocol.AdminPolicyParams{
		Profile: c.id, Text: strings.Repeat("\n", protocol.MaxAdminPolicy/2),
	})
	wantCode(t, err, protocol.CodeFailed) // a bad request
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("%v", err)
	}
}

func TestPolicyOfAnOldHeadscale(t *testing.T) {
	const get, put, check = "GET /api/v1/policy", "PUT /api/v1/policy", "POST /api/v1/policy/check"
	c := policyConsole(t, "0.29.4")
	p := c.read()
	if p.Text != oldPolicy || p.Place != protocol.AdminPolicyDatabase || !p.Unguarded || p.Locked != "" || p.Server != "0.29.4" {
		t.Fatalf("%+v", p)
	}
	stored := func(text string) string {
		b, _ := json.Marshal(map[string]string{"policy": text, "updatedAt": "2026-10-09T18:18:49Z"})
		return string(b)
	}
	// It refuses with 400, or 500 for some reasons.
	c.api.on(check, answer{status: 400, body: recorded(t, "v029/policy_check_bad")})
	if r := c.review(newPolicy, p.Rev); r.Review != "" || r.Check.Result != protocol.AdminPolicyCheckRefused ||
		!strings.Contains(r.Check.Messages[0], "invalid ACL action") {
		t.Errorf("%+v", r.Check)
	}
	c.api.on(check, answer{status: 500, body: `{"code":2,"message":"user not found: \"x@\""}`})
	if r := c.review(newPolicy, p.Rev); r.Check.Result != protocol.AdminPolicyCheckRefused {
		t.Errorf("%+v", r.Check)
	}
	c.api.ok(check, "{}")
	preview := c.preview(saveOf(c.review(newPolicy, p.Rev).Review))
	if !slices.Contains(codes(preview.Targets[0]), protocol.AdminWarnPolicyUnguarded) {
		t.Errorf("%+v", preview)
	}
	c.api.paths()
	c.api.on(get, answer{status: 200, body: stored(oldPolicy)}, answer{status: 200, body: stored(newPolicy)})
	c.api.ok(put, stored(newPolicy))
	if got := c.apply(preview.Plan).Results[0]; got.Result != protocol.AdminDone || !got.Checked {
		t.Errorf("%+v", got)
	}
	for _, a := range c.all() {
		var sent map[string]string
		if a.method == "PUT" && (json.Unmarshal([]byte(a.body), &sent) != nil || sent["policy"] != newPolicy) {
			t.Errorf("%+v", a)
		}
	}
	same(t, "the save sends", changesOf(c.api.paths()), []string{put})

	// There is no ETag, so the text is read once more before the save.
	c.api.ok(get, stored(oldPolicy))
	plan := c.preview(saveOf(c.review(newPolicy, p.Rev).Review)).Plan
	c.api.ok(get, stored(otherText))
	c.api.paths()
	if got := c.apply(plan).Results[0]; got.Result != protocol.AdminNotSent {
		t.Errorf("%+v", got)
	}
	same(t, "the save sends", changesOf(c.api.paths()), nil)

	// From a file, as it says when it refuses the save.
	c.api.ok(get, `{"policy":`+text(t, oldPolicy)+`}`)
	if p = c.read(); p.Place != protocol.AdminPolicyUnknown || p.Locked != "" {
		t.Errorf("%+v", p)
	}
	c.api.on(put, answer{status: 500, body: `{"code":2,"message":"update is disabled for modes other than 'database'"}`})
	got := c.change(saveOf(c.review(newPolicy, p.Rev).Review))
	if got.Result != protocol.AdminFailed || got.Code != protocol.CodeAdminUnsupported || !strings.Contains(got.Error, "in a file") {
		t.Errorf("%+v", got)
	}
	if p = c.read(); p.Place != protocol.AdminPolicyFile || p.Locked != protocol.AdminPolicyLockedFile {
		t.Errorf("%+v", p)
	}
	if r := c.review(newPolicy, p.Rev); r.Review != "" {
		t.Errorf("%+v", r)
	}
}

func TestPolicyOfOtherHeadscales(t *testing.T) {
	// None was ever set. 0.28 only checks it while it saves.
	c := policyConsole(t, "0.28.0")
	c.api.on("GET /api/v1/policy", answer{status: 500, body: recorded(t, "v029/policy_before")})
	p := c.read()
	if !p.Default || p.Text != hsDefaultPolicy || p.Place != protocol.AdminPolicyDatabase {
		t.Errorf("%+v", p)
	}
	c.api.paths()
	r := c.review(newPolicy, p.Rev)
	if r.Review == "" || r.Check.Result != protocol.AdminPolicyCheckNone {
		t.Errorf("%+v", r)
	}
	same(t, "the review sends", changesOf(c.api.paths()), nil)
	if got := codes(c.preview(saveOf(r.Review)).Targets[0]); !slices.Contains(got, protocol.AdminWarnPolicyUnchecked) {
		t.Errorf("%v", got)
	}
	// Another answer is no empty policy.
	for _, body := range []string{"{}", "[]", `{"policy":null}`, `{"policy":1}`} {
		c.api.ok("GET /api/v1/policy", body)
		_, err := c.Policy(context.Background(), protocol.AdminParams{Profile: c.id})
		wantCode(t, err, protocol.CodeAdminUnclear)
	}
	c.api.on("GET /api/v1/policy", answer{status: 404, body: "404 page not found"})
	_, err := c.Policy(context.Background(), protocol.AdminParams{Profile: c.id})
	wantCode(t, err, protocol.CodeAdminMissing)

	// The newer API has ETags, and says if it is in a file. The check is
	// still in the old one.
	c = policyConsole(t, "0.30.0")
	c.api.ok("GET /api/v2/tailnet/-/devices", `{"devices":[]}`)
	c.api.on(getACL, acl(oldPolicy, `"e1"`))
	p = c.read()
	if p.Place != protocol.AdminPolicyDatabase || p.Unguarded || p.Locked != "" {
		t.Errorf("%+v", p)
	}
	c.api.paths()
	plan := c.preview(saveOf(c.review(newPolicy, p.Rev).Review)).Plan
	same(t, "the review sends", changesOf(c.api.paths()), []string{"POST /api/v1/policy/check"})
	c.api.on(getACL, acl(oldPolicy, `"e1"`), acl(newPolicy, `"e2"`))
	c.api.on(saveACL, acl(newPolicy, `"e2"`))
	if got := c.apply(plan).Results[0]; got.Result != protocol.AdminDone || !got.Checked {
		t.Errorf("%+v", got)
	}
	for _, a := range c.all() {
		if a.method == "POST" && a.header.Get("If-Match") != `"e1"` {
			t.Errorf("%+v", a)
		}
	}
	c.api.ok(getSettings, `{"aclsExternallyManagedOn":true}`)
	if p = c.read(); p.Place != protocol.AdminPolicyFile || p.Locked != protocol.AdminPolicyLockedFile {
		t.Errorf("%+v", p)
	}
}

func TestPolicyMergeAndLint(t *testing.T) {
	c := policyConsole(t, "")
	base := "{\n\t\"acls\": [],\n\n\t// a\n\n\t\"groups\": {},\n}\n"
	theirs := strings.Replace(base, `"groups": {}`, `"groups": {"group:a": []}`, 1)
	mine := strings.Replace(base, `"acls": []`, `"acls": [], "hosts": {}`, 1)
	c.api.on(getACL, acl(base, "e1"))
	rev := c.read().Rev
	c.api.on(getACL, acl(theirs, "e2"))
	newer := c.review(mine, rev).Newer
	merge := func(text, rev, next string) (protocol.AdminPolicyMerged, error) {
		return c.PolicyMerge(protocol.AdminPolicyParams{Profile: c.id, Text: text, Rev: rev, New: next})
	}
	got, err := merge(mine, rev, newer.Rev)
	want := strings.Replace(theirs, `"acls": []`, `"acls": [], "hosts": {}`, 1)
	if err != nil || got.Text != want || got.Conflicts != nil {
		t.Errorf("%+v, %v", got, err)
	}
	got, err = merge(strings.Replace(base, `"groups": {}`, `"groups": {"group:b": []}`, 1), rev, newer.Rev)
	if err != nil || got.Text != "" || len(got.Conflicts) != 1 || got.Conflicts[0].First != 6 {
		t.Errorf("%+v, %v", got, err)
	}
	for _, revs := range [][2]string{{"x", newer.Rev}, {rev, "x"}, {"", ""}} {
		_, err = merge(mine, revs[0], revs[1])
		wantCode(t, err, protocol.CodeAdminChanged)
	}
	// Only the last versions stay in memory.
	for _, etag := range []string{"e3", "e4", "e5", "e5"} {
		c.api.on(getACL, acl(base, etag))
		c.read()
	}
	if _, err = merge(mine, rev, newer.Rev); err == nil {
		t.Error("an old version is still there")
	}
	s, err := c.session(c.id)
	if err != nil || len(s.policies.versions) != maxVersions {
		t.Errorf("%d versions, %v", len(s.policies.versions), err)
	}

	c.api.paths()
	lint, err := c.PolicyLint(protocol.AdminPolicyParams{Profile: c.id, Text: "{\"acls\": [],\n\"hosts\": {\"h\": \"x\"}}"})
	if err != nil || lint.Issue != nil || !slices.Contains(lint.Findings, protocol.AdminPolicyNote{Level: "error", Code: "bad_address", Detail: "x", Line: 2}) {
		t.Errorf("%+v, %v", lint, err)
	}
	lint, err = c.PolicyLint(protocol.AdminPolicyParams{Profile: c.id, Text: "{\n\"a\" 1}"})
	if err != nil || lint.Findings != nil || *lint.Issue != (protocol.AdminPolicyIssue{Kind: "missing_colon", Line: 2, Column: 5}) {
		t.Errorf("%+v, %v", lint, err)
	}
	if _, err = c.PolicyLint(protocol.AdminPolicyParams{Profile: "other", Text: "{}"}); err == nil {
		t.Error("there is no such profile")
	}
	if got := c.api.paths(); got != nil {
		t.Errorf("the lint has asked %v", got)
	}
}

func TestPolicyLockout(t *testing.T) {
	const (
		devices = `{"devices":[
			{"nodeId":"nMe","name":"me.x","user":"me@example.com","addresses":["100.64.0.1"]},
			{"nodeId":"nOther","name":"other.x","user":"me@example.com","addresses":["100.64.0.2"]}]}`
		users  = `{"users":[{"id":"u1","loginName":"me@example.com","type":"member","role":"owner"}]}`
		closed = `{"acls": []}`
	)
	me := protocol.Account{
		ID: "one", Name: "Home", State: "Running", Prefs: &protocol.Prefs{},
		Self: &protocol.Node{ID: "nMe", IPs: []string{"100.64.0.1"}},
	}
	exit, noPrefs, elsewhere, off, out := me, me, me, me, me
	exit.ExitNode = "nOther"
	noPrefs.Prefs = nil
	elsewhere.Self = &protocol.Node{ID: "nElsewhere"}
	off.Self, off.State = nil, ""
	out.Self, out.State = nil, "NeedsLogin"
	lost, unsure := protocol.AdminWarnPolicyLost, protocol.AdminWarnPolicyUnsure
	for name, tc := range map[string]struct {
		accounts []protocol.Account
		devices  answer
		text     string
		outcome  string
		warning  string
	}{
		"stays":                {[]protocol.Account{me}, answer{status: 200, body: devices}, oldPolicy + "// x\n", "stays", ""},
		"stays with exit node": {[]protocol.Account{exit}, answer{status: 200, body: devices}, oldPolicy + "// x\n", "stays", ""},
		"lost":                 {[]protocol.Account{me}, answer{status: 200, body: devices}, closed, "lost", lost},
		"a part is lost":       {[]protocol.Account{me}, answer{status: 200, body: devices}, newPolicy, "lost", lost},
		"lost and not known":   {[]protocol.Account{off, me}, answer{status: 200, body: devices}, closed, "lost", lost},
		"not understood":       {[]protocol.Account{me}, answer{status: 200, body: devices}, `{"acls": [], "new": 1}`, "unknown", unsure},
		"exit node not known":  {[]protocol.Account{noPrefs}, answer{status: 200, body: devices}, oldPolicy + "// x\n", "unknown", unsure},
		"account not known":    {[]protocol.Account{off, me}, answer{status: 200, body: devices}, oldPolicy + "// x\n", "unknown", unsure},
		"devices not read":     {[]protocol.Account{me}, answer{status: 403}, closed, "unknown", unsure},
		"not all devices read": {[]protocol.Account{elsewhere}, answer{status: 200, body: `{"devices":[null]}`}, closed, "unknown", unsure},
		"in another tailnet":   {[]protocol.Account{elsewhere}, answer{status: 200, body: devices}, closed, "absent", ""},
		"not logged in":        {[]protocol.Account{out}, answer{status: 200, body: devices}, closed, "absent", ""},
		"no account":           {nil, answer{status: 200, body: devices}, closed, "absent", ""},
	} {
		c := policyConsole(t, "")
		c.host.set(tc.accounts...)
		c.api.on(devicesAll, tc.devices)
		c.api.ok("GET /api/v2/tailnet/-/users", users)
		r := c.review(tc.text, c.read().Rev)
		if r.Lockout.Outcome != tc.outcome || r.Review == "" {
			t.Errorf("%s: %s, %+v", name, r.Lockout.Outcome, r.Lockout)
			continue
		}
		got := codes(c.preview(saveOf(r.Review)).Targets[0])
		for _, code := range []string{lost, unsure} {
			if slices.Contains(got, code) != (code == tc.warning) {
				t.Errorf("%s: %v", name, got)
			}
		}
		if tc.outcome == "unknown" && len(r.Lockout.Reasons) == 0 &&
			!slices.ContainsFunc(r.Lockout.Ways, func(w protocol.AdminPolicyWay) bool { return len(w.Reasons) > 0 }) {
			t.Errorf("%s: unknown for no reason", name)
		}
	}
}

// Without the way to the Headscale, the change could not be taken back.
func TestPolicyLockoutOfTheServerItself(t *testing.T) {
	for address, want := range map[string]string{
		"http://100.64.0.9:8080": "lost",
		"http://headscale.lan":   "unknown", // its address is not known
		"https://hs.example.com": "",        // not through the tailnet
		"http://127.0.0.1:8080":  "",
	} {
		c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
		me := protocol.Account{ID: "one", Name: "Home", ControlURL: address, Self: &protocol.Node{ID: "1", IPs: []string{"100.64.0.1"}}, Prefs: &protocol.Prefs{}}
		c.host.set(me)
		s, err := c.session(c.id)
		if err != nil {
			t.Fatal(err)
		}
		s.p = Profile{ID: c.id, Kind: kindHeadscale, URL: address, Via: "one"}
		list := []protocol.AdminDevice{
			{ID: "1", Name: "me", User: "me", IPs: []string{"100.64.0.1"}},
			{ID: "2", Name: "hs", Tags: []string{"tag:hs"}, IPs: []string{"100.64.0.9"}},
		}
		tailnet, _, _ := s.policyLists(context.Background())
		tailnet.Headscale = true
		tailnet.Devices = nil
		for _, d := range list {
			tailnet.Devices = append(tailnet.Devices, policyDevice(d))
		}
		const before = `{"tagOwners": {"tag:hs": []}, "acls": [{"action": "accept", "src": ["*"], "dst": ["tag:hs:*"]}]}`
		out := s.lockout(context.Background(), tailnet, list, before, `{"tagOwners": {"tag:hs": []}, "acls": []}`)
		n := slices.IndexFunc(out.Ways, func(w protocol.AdminPolicyWay) bool { return w.Kind == "other" })
		got := ""
		if n >= 0 {
			got = out.Ways[n].Outcome
		}
		if got != want {
			t.Errorf("%s: %q, %+v", address, got, out)
		}
		// Through another account, or directly, that way is not used.
		s.p.Via = ""
		if q := s.wayToServer(me, policyDevice(list[0])); q != nil {
			t.Errorf("%s: %+v", address, q)
		}
	}
}

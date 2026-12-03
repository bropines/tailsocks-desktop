package admin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	invitesAt  = "/api/v2/tailnet/-/user-invites"
	sharesAt   = "/api/v2/device/nA/device-invites"
	postureAt  = "/api/v2/tailnet/-/posture/integrations"
	inviteLink = "https://login.tailscale.com/uinv/LINKSECRET"
	bob        = "bob@example.com"
	invitesAll = `[{"id":"29214","role":"admin","email":"` + bob + `","lastEmailSentAt":"2026-01-01T00:00:00.5Z","inviteUrl":"` + inviteLink + `"},
		{"id":"29215","role":"member","inviteUrl":"` + inviteLink + `"}]`
	sharesAll = `[{"id":"12345","created":"2026-01-01T00:00:00Z","multiUse":false,"allowExitNode":true,"accepted":true,
			"acceptedBy":{"id":33223,"loginName":"carol@example.com"},"inviteUrl":"` + inviteLink + `"},
		{"id":"12346","email":"` + bob + `","accepted":false},{"id":"12347"}]`
	postureAll = `{"integrations":[{"id":"p1","provider":"intune","cloudId":"global","clientId":"c","tenantId":"t","clientSecret":"LINKSECRET",
		"configUpdated":"2026-01-01T00:00:00Z","status":{"lastSync":"2026-01-02T00:00:00Z","error":"the reason","providerHostCount":3,"matchedCount":2}},
		{"id":"p2","provider":"a-new-one"}]}`
)

func invitesConsole(t *testing.T) *console {
	c := tailnetConsole(t)
	c.api.ok("GET "+invitesAt, invitesAll)
	c.api.ok("GET "+sharesAt, sharesAll)
	c.api.ok("GET "+postureAt, postureAll)
	c.api.ok("GET /api/v2/device/nA", `{"nodeId":"nA","name":"nas.x.ts.net"}`)
	return c
}

// A link gives access, also that of an old invitation.
func TestLinksAreInNoList(t *testing.T) {
	c := invitesConsole(t)
	invites, err := c.Invites(context.Background(), c.params())
	if err != nil {
		t.Fatal(err)
	}
	same(t, "invitations", invites.Invites, json.RawMessage(`[{"id":"29214","email":"bob@example.com","role":"admin","sent":1767225600},{"id":"29215","role":"member"}]`))
	shares, err := c.Shares(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "nA"})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "shares", shares.Shares, json.RawMessage(`[{"id":"12345","created":1767225600,"accepted":true,"by":"carol@example.com","multi":false,"exit":true},{"id":"12346","email":"bob@example.com","accepted":false},{"id":"12347"}]`))
	posture, err := c.Posture(context.Background(), c.params())
	if err != nil {
		t.Fatal(err)
	}
	same(t, "posture", posture.Integrations, json.RawMessage(`[{"id":"p1","provider":"intune","cloud":"global","client":"c","tenant":"t","updated":1767225600,"synced":1767312000,"error":"the reason","hosts":3,"matched":2},{"id":"p2","provider":"a-new-one"}]`))
	if all := text(t, []any{invites, shares, posture}); strings.Contains(all, "LINKSECRET") {
		t.Error(all)
	}
	c.Console.mu.Lock()
	defer c.Console.mu.Unlock()
	for key, entry := range c.lists {
		if strings.Contains(text(t, entry.entries), "LINKSECRET") {
			t.Errorf("%v has it", key)
		}
	}
}

func TestEmptyAndOddListsOfInvitations(t *testing.T) {
	c := invitesConsole(t)
	for body, want := range map[string]int{"": 0, "[]": 0, ` [{"id":"1"}, {"id":[5]}, null]`: 1} {
		c.api.ok("GET "+invitesAt, body)
		got, err := c.Invites(context.Background(), c.params())
		if err != nil || len(got.Invites) != want || got.List.Unread != 2*want {
			t.Errorf("%q: %+v, %v", body, got, err)
		}
	}
	for _, body := range []string{`{"invites":[]}`, "[", "no"} {
		c.api.ok("GET "+invitesAt, body)
		_, err := c.Invites(context.Background(), c.params())
		wantCode(t, err, protocol.CodeAdminUnclear)
	}
}

func TestWhatAnInvitationCanBe(t *testing.T) {
	for email, ok := range map[string]bool{
		"": true, " bob@example.com ": true, "bob+x@mail.example.com": true, "bob": false, "Bob <bob@example.com>": false,
		"a b@example.com": false, "bob@example.com,carol@example.com": false, "bob@": false, "b\x01ob@example.com": false,
		strings.Repeat("a", 250) + "@example.com": false,
	} {
		p := protocol.AdminChangeParams{Value: email}
		err := checkEmail(&p)
		if (err == nil) != ok || ok && p.Value != strings.TrimSpace(email) || err != nil && strings.Contains(err.Error(), "example") {
			t.Errorf("%q: %v", email, err)
		}
	}
	for _, role := range [][]string{nil, {"owner"}, {"member", "admin"}, {"king"}} {
		if checkInvite(&protocol.AdminChangeParams{Values: role}) == nil {
			t.Errorf("%v is fine", role)
		}
	}
	if checkNewShare(&protocol.AdminChangeParams{Values: []string{"root"}}) == nil {
		t.Error("it can allow anything")
	}
}

// The question says that an email leaves, or who can use the link.
func TestQuestionsAboutInvitations(t *testing.T) {
	c := invitesConsole(t)
	for _, test := range []struct {
		p           protocol.AdminChangeParams
		name, warns string
	}{
		{protocol.AdminChangeParams{Action: protocol.AdminInviteCreate, Value: bob, Values: []string{"member"}}, bob, "sends_email"},
		{protocol.AdminChangeParams{Action: protocol.AdminInviteCreate, Values: []string{"auditor"}}, "", "anyone_link invite_role"},
		{protocol.AdminChangeParams{Action: protocol.AdminInviteResend, Targets: []string{"29214"}}, bob, "sends_email"},
		{protocol.AdminChangeParams{Action: protocol.AdminInviteDelete, Targets: []string{"29215"}}, "29215", ""},
		{protocol.AdminChangeParams{Action: protocol.AdminShareCreate, Targets: []string{"nA"}, Value: bob}, "nas.x.ts.net", "sends_email"},
		{
			protocol.AdminChangeParams{Action: protocol.AdminShareCreate, Targets: []string{"nA"}, Values: []string{"multi_use", "exit_node"}},
			"nas.x.ts.net", "anyone_link many_accept share_exit",
		},
		{protocol.AdminChangeParams{Action: protocol.AdminShareResend, Targets: []string{"12346"}, Value: "nA"}, bob, "sends_email"},
		{protocol.AdminChangeParams{Action: protocol.AdminShareDelete, Targets: []string{"12345"}, Value: "nA"}, "carol@example.com", "accepted"},
		{protocol.AdminChangeParams{Action: protocol.AdminShareDelete, Targets: []string{"12346"}, Value: "nA"}, bob, ""},
		{protocol.AdminChangeParams{Action: protocol.AdminShareDelete, Targets: []string{"12347"}, Value: "nA"}, "12347", "accepted"}, // nobody knows
	} {
		planned := c.preview(test.p).Targets[0]
		if planned.Name != test.name || strings.Join(codes(planned), " ") != test.warns || planned.Skip != "" {
			t.Errorf("%+v: %+v", test.p, planned)
		}
	}
	for _, p := range []protocol.AdminChangeParams{
		{Action: protocol.AdminInviteResend, Targets: []string{"29215"}}, // nobody got an email
		{Action: protocol.AdminShareResend, Targets: []string{"12345"}, Value: "nA"},
		{Action: protocol.AdminShareDelete, Targets: []string{"12345"}},
	} {
		p.Profile = c.id
		if _, err := c.Preview(context.Background(), p); err == nil {
			t.Errorf("%+v is fine", p)
		}
	}
	for _, a := range c.api.asked {
		if a.method != "GET" {
			t.Errorf("a question has sent %+v", a)
		}
	}
}

// The link is in one answer. In the journal there is only the domain of an
// email address.
func TestNewInvitations(t *testing.T) {
	c := invitesConsole(t)
	for _, test := range []struct {
		p          protocol.AdminChangeParams
		path, want string
	}{
		{
			protocol.AdminChangeParams{Action: protocol.AdminInviteCreate, Values: []string{"auditor"}},
			invitesAt, `[{"role":"auditor"}]`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminInviteCreate, Value: bob, Values: []string{"member"}},
			invitesAt, `[{"email":"bob@example.com","role":"member"}]`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminShareCreate, Targets: []string{"nA"}, Value: bob, Values: []string{"exit_node"}},
			sharesAt, `[{"allowExitNode":true,"email":"bob@example.com","multiUse":false}]`,
		},
	} {
		for _, try := range []struct {
			a              answer
			link, result   string
			emailed, plain bool
		}{
			{a: fine(`[{"id":"1","inviteUrl":"` + inviteLink + `"}]`), link: inviteLink, result: protocol.AdminDone},
			{a: fine(`[{"id":"1"}]`), result: protocol.AdminDone, emailed: true},
			{a: fine(`[{"id":"1"}]`), result: protocol.AdminUnknown, plain: true},
			{a: fine(`[{"id":"1","inviteUrl":"http://example.com/x"}]`), result: protocol.AdminUnknown},
			{a: fine(`no`), result: protocol.AdminUnknown},
			{a: answer{status: 400, body: `{"message":"` + bob + ` was already invited"}`}, result: protocol.AdminFailed},
			{a: answer{status: 502}, result: protocol.AdminUnknown},
		} {
			if try.emailed && test.p.Value == "" || try.plain && test.p.Value != "" {
				continue
			}
			c.api.on("POST "+test.path, try.a)
			preview := c.preview(test.p)
			c.api.paths()
			out := c.apply(preview.Plan)
			if out.Secret != try.link || out.Results[0].Result != try.result || out.Results[0].Checked {
				t.Errorf("%s, %s: %+v", test.p.Action, try.a.body, out)
			}
			same(t, test.p.Action, json.RawMessage(c.sent().body), json.RawMessage(test.want)) // once
		}
	}
	c.api.ok("POST /api/v2/user-invites/29214/resend", "")
	c.change(protocol.AdminChangeParams{Action: protocol.AdminInviteResend, Targets: []string{"29214"}})

	b, err := os.ReadFile(filepath.Join(c.dir, "journal.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, all := range []string{string(b), text(t, c.Journal())} {
		if strings.Contains(all, "bob") || strings.Contains(all, "LINKSECRET") || !strings.Contains(all, "***@example.com was already invited") {
			t.Error(all)
		}
	}
}

func TestInvitationsGoToTheirOwnPaths(t *testing.T) {
	for _, test := range []struct {
		p                 protocol.AdminChangeParams
		sent, list, after string
	}{
		{protocol.AdminChangeParams{Action: protocol.AdminInviteDelete, Targets: []string{"29214"}}, "DELETE /api/v2/user-invites/29214", invitesAt, invitesAll},
		{protocol.AdminChangeParams{Action: protocol.AdminShareDelete, Targets: []string{"12346"}, Value: "nA"}, "DELETE /api/v2/device-invites/12346", sharesAt, sharesAll},
		{protocol.AdminChangeParams{Action: protocol.AdminShareResend, Targets: []string{"12346"}, Value: "nA"}, "POST /api/v2/device-invites/12346/resend", "", ""},
	} {
		c := invitesConsole(t)
		c.api.ok(test.sent, "{}")
		preview := c.preview(test.p)
		gone := test.list != ""
		if gone {
			c.api.on("GET "+test.list, fine(test.after), fine(`[]`))
		}
		c.api.paths()
		r := c.apply(preview.Plan).Results[0]
		a := c.sent()
		if r.Result != protocol.AdminDone || r.Checked != gone || a.method+" "+a.path != test.sent || a.body != "" {
			t.Errorf("%s: %+v, %+v", test.p.Action, r, a)
		}
	}
}

func TestChangesOfPosture(t *testing.T) {
	const secret = "posture-LINKSECRET-value"
	c := invitesConsole(t)
	posture := func(provider, cloud, client, tenant string) *protocol.AdminPostureParams {
		return &protocol.AdminPostureParams{Provider: provider, Cloud: cloud, Client: client, Tenant: tenant}
	}
	one := []string{"p1"}
	for _, test := range []struct {
		p                 protocol.AdminChangeParams
		warns, sent, body string
	}{
		{
			protocol.AdminChangeParams{Action: protocol.AdminPostureCreate, Posture: posture("kolide", "", "c2", ""), Secret: " " + secret + " "},
			"collects", "POST " + postureAt, `{"clientId":"c2","clientSecret":"` + secret + `","provider":"kolide"}`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminPostureEdit, Targets: one, Posture: posture("", "us-gov", "c", "t")},
			"secret_moves", "PATCH /api/v2/posture/integrations/p1", `{"clientId":"c","cloudId":"us-gov","tenantId":"t"}`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminPostureEdit, Targets: one, Posture: posture("", "global", "new", "t")},
			"", "PATCH /api/v2/posture/integrations/p1", `{"clientId":"new","cloudId":"global","tenantId":"t"}`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminPostureSecret, Targets: one, Secret: secret},
			"", "PATCH /api/v2/posture/integrations/p1", `{"clientSecret":"` + secret + `"}`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminPostureDelete, Targets: one},
			"checks_end", "DELETE /api/v2/posture/integrations/p1", "",
		},
	} {
		c.api.on(test.sent, answer{status: 400, body: `{"message":"bad secret ` + test.p.Secret + `"}`})
		preview := c.preview(test.p)
		if got := strings.Join(codes(preview.Targets[0]), " "); got != test.warns {
			t.Errorf("%s: %s", test.p.Action, got)
		}
		c.api.paths()
		out := c.apply(preview.Plan)
		a := c.sent()
		if a.method+" "+a.path != test.sent || a.body != test.body || out.Results[0].Result != protocol.AdminFailed {
			t.Errorf("%s: %+v, %+v", test.p.Action, a, out)
		}
		if shown := text(t, []any{preview, out}); strings.Contains(shown, "LINKSECRET") {
			t.Error(shown)
		}
	}

	same5 := protocol.AdminChangeParams{Action: protocol.AdminPostureEdit, Targets: one, Posture: posture("", "global", "c", "t")}
	if p := c.preview(same5); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipUnchanged {
		t.Errorf("%+v", p)
	}
	for _, p := range []protocol.AdminChangeParams{
		{Action: protocol.AdminPostureEdit, Targets: one, Posture: posture("", "", "c", "t")},
		{Action: protocol.AdminPostureEdit, Targets: one, Posture: posture("kolide", "global", "c", "t")},
		{Action: protocol.AdminPostureEdit, Targets: one},
		{Action: protocol.AdminPostureSecret, Targets: one},
		{Action: protocol.AdminPostureSecret, Targets: one, Secret: "LINKSECRET with spaces"},
		{Action: protocol.AdminPostureCreate, Posture: posture("kolide", "", "", "")},
		{Action: protocol.AdminPostureCreate, Posture: posture("", "", "", ""), Secret: secret},
		{Action: protocol.AdminPostureCreate, Posture: posture("kolide", "a b", "", ""), Secret: secret},
	} {
		p.Profile = c.id
		if _, err := c.Preview(context.Background(), p); err == nil || strings.Contains(err.Error(), "LINKSECRET") {
			t.Errorf("%+v: %v", p, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(c.dir, "journal.jsonl"))
	if err != nil || strings.Contains(string(b), "LINKSECRET") || !strings.Contains(string(b), "posture.secret") {
		t.Errorf("%s, %v", b, err)
	}
}

func TestAPlanThatNobodyUsesIsForgotten(t *testing.T) {
	c := invitesConsole(t)
	c.preview(protocol.AdminChangeParams{Action: protocol.AdminPostureSecret, Targets: []string{"p1"}, Secret: "example"})
	p := c.plans[c.id]
	c.later(planAge - 1)
	c.expire(p)
	if c.plans[c.id] != p {
		t.Error("it is gone too early")
	}
	c.later(1)
	c.expire(&plan{s: p.s, at: p.at})
	if c.plans[c.id] != p {
		t.Error("it is gone instead of another one")
	}
	c.expire(p)
	if len(c.plans) != 0 {
		t.Error("it stays")
	}
}

func TestHeadscaleHasNoInvitationsOrPosture(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	_, err := c.Invites(context.Background(), c.params())
	wantCode(t, err, protocol.CodeAdminUnsupported)
	_, err = c.Shares(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "1"})
	wantCode(t, err, protocol.CodeAdminUnsupported)
	_, err = c.Posture(context.Background(), c.params())
	wantCode(t, err, protocol.CodeAdminUnsupported)
	for _, p := range []protocol.AdminChangeParams{
		{Action: protocol.AdminInviteCreate, Values: []string{"member"}}, {Action: protocol.AdminPostureDelete, Targets: []string{"1"}},
	} {
		p.Profile = c.id
		_, err = c.Preview(context.Background(), p)
		wantCode(t, err, protocol.CodeAdminUnsupported)
	}
}

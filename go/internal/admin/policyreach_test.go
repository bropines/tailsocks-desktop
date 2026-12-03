package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	previewACL = "POST /api/v2/tailnet/-/acl/preview"

	reachPolicy = "{\n\t\"groups\": {\"group:ops\": [\"alice@example.com\"]},\n\t\"tagOwners\": {\"tag:web\": [\"group:ops\"]},\n" +
		"\t\"hosts\": {\"nas\": \"192.168.1.20\"},\n\t\"postures\": {\"posture:ok\": [\"node:os == 'macos'\"]},\n\t\"acls\": [\n" +
		"\t\t{\"action\": \"accept\", \"src\": [\"group:ops\"], \"dst\": [\"tag:web:443\"]},\n" +
		"\t\t{\"action\": \"accept\", \"src\": [\"bob@example.com\"], \"dst\": [\"tag:web:443\"], \"srcPosture\": [\"posture:ok\"]},\n" +
		"\t], // alice wrote this at 203.0.113.7\n}\n"
	reachDevices = `{"devices":[
		{"id":"1","nodeId":"nA","name":"a.tail1.ts.net","user":"alice@example.com","addresses":["100.64.0.1"],"authorized":true},
		{"id":"2","nodeId":"nB","name":"b.tail1.ts.net","user":"bob@example.com","addresses":["100.64.0.2"],"authorized":true},
		{"id":"3","nodeId":"nC","name":"c.tail1.ts.net","user":"carol@example.com","addresses":["100.64.0.3"],"authorized":true},
		{"id":"4","nodeId":"nW","name":"w.tail1.ts.net","user":"alice@example.com","tags":["tag:web"],"addresses":["fd7a:115c:a1e0::4","100.64.0.4"],"authorized":true}]}`
	reachUsers = `{"users":[{"id":"u1","loginName":"alice@example.com"},{"id":"u2","loginName":"bob@example.com"}]}`
)

func reachConsole(t *testing.T) *console {
	c := policyConsole(t, "")
	c.api.ok(devicesAll, reachDevices)
	c.api.ok("GET /api/v2/tailnet/-/users", reachUsers)
	return c
}

func end(kind, value string) protocol.AdminPolicyEnd {
	return protocol.AdminPolicyEnd{Kind: kind, Value: value}
}

func (c *console) reach(p protocol.AdminPolicyReachParams) protocol.AdminPolicyReach {
	c.t.Helper()
	p.Profile = c.id
	out, err := c.PolicyReach(context.Background(), p)
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func TestReachIsWorkedOutFromTheTextAlone(t *testing.T) {
	c := reachConsole(t)
	web := end(protocol.AdminPolicyEndDevice, "nW")
	all := c.reach(protocol.AdminPolicyReachParams{Text: reachPolicy, To: web, Port: 443})
	var got []string
	for _, a := range all.Answers {
		got = append(got, a.Device.ID+" "+a.Answer)
	}
	same(t, "who", got, []string{"nA yes", "nB unknown", "nC no"}) // and not the device itself
	if r := all.Answers[0].Rules; len(r) != 1 || r[0].Section != "acls" || r[0].Line != 7 || r[0].Answer != "yes" {
		t.Errorf("%+v", r)
	}
	if r := all.Answers[1].Rules; len(r) != 1 || len(r[0].Reasons) == 0 || r[0].Reasons[0].Code != "posture" {
		t.Errorf("%+v", r)
	}
	if len(all.NotEvaluated) < 5 || all.Unknown || all.Missing != nil {
		t.Errorf("%+v", all)
	}

	from := end(protocol.AdminPolicyEndUser, " alice@example.com ")
	one := c.reach(protocol.AdminPolicyReachParams{Text: reachPolicy, From: &from, To: web, Port: 443})
	if len(one.Answers) != 1 || one.Answers[0].Answer != "yes" || one.Answers[0].Device != nil {
		t.Errorf("%+v", one)
	}
	// What cannot be worked out is never a no.
	for _, p := range []protocol.AdminPolicyReachParams{
		{Text: "{", From: &from, To: web, Port: 443},
		{Text: reachPolicy, From: &from, To: web},
		{Text: reachPolicy, From: &from, To: end("new", "x"), Port: 1},
		{Text: reachPolicy, From: &protocol.AdminPolicyEnd{}, To: web, Port: 443},
	} {
		if a := c.reach(p).Answers[0]; a.Answer != "unknown" || len(a.Reasons) == 0 {
			t.Errorf("%+v: %+v", p, a)
		}
	}
	for _, request := range c.api.paths() {
		if strings.HasPrefix(request, "POST") {
			t.Errorf("it sent %s", request)
		}
	}
}

func TestReachWithoutTheDevicesIsNotNobody(t *testing.T) {
	for _, devices := range []answer{{status: 403, body: `{"message":"REASON"}`}, {status: 200, body: `{"devices":[7]}`}} {
		c := reachConsole(t)
		c.api.on(devicesAll, devices)
		out := c.reach(protocol.AdminPolicyReachParams{Text: reachPolicy, To: end(protocol.AdminPolicyEndTag, "tag:web"), Port: 443})
		if !out.Unknown || len(out.Answers) != 0 || len(out.Missing) != 1 || out.Missing[0].Code != "devices" {
			t.Errorf("%+v", out)
		}
		if devices.status != 200 && out.Missing[0].Detail == "" {
			t.Errorf("no reason: %+v", out.Missing)
		}
	}
}

func TestNamesForTheForms(t *testing.T) {
	c := reachConsole(t)
	read := func(text string) protocol.AdminPolicyNames {
		t.Helper()
		out, err := c.PolicyNames(context.Background(), protocol.AdminPolicyParams{Profile: c.id, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	names := read(reachPolicy)
	same(t, "groups", names.Groups, []string{"group:ops"})
	same(t, "tags", names.Tags, []string{"tag:web"})
	same(t, "hosts", names.Hosts, []string{"nas"})
	same(t, "postures", names.Postures, []string{"posture:ok"})
	same(t, "users", names.Users, []string{"alice@example.com", "bob@example.com"})
	if len(names.Devices) != 4 || names.Devices[0].ID != "nA" || names.More || names.Missing != nil {
		t.Errorf("%+v", names)
	}
	// Those of devices and users are there without a policy, too.
	if broken := read("{"); broken.Issue == nil || broken.Groups != nil || len(broken.Users) != 2 || len(broken.Tags) != 1 {
		t.Errorf("%+v", broken)
	}
}

func (c *console) ask(p protocol.AdminPolicyReachParams) (protocol.AdminPolicyPreview, error) {
	p.Profile = c.id
	return c.PolicyPreview(context.Background(), p)
}

func TestTheServerIsOnlyAskedWhatThePersonAsks(t *testing.T) {
	c := reachConsole(t)
	user, device := end(protocol.AdminPolicyEndUser, "bob@example.com"), end(protocol.AdminPolicyEndDevice, "nA")
	for _, tc := range []struct {
		p         protocol.AdminPolicyReachParams
		ask, for_ string
	}{
		{protocol.AdminPolicyReachParams{From: &user, Ask: "user"}, "user", "bob@example.com"},
		{protocol.AdminPolicyReachParams{From: &device, Ask: "user"}, "user", "alice@example.com"},
		{protocol.AdminPolicyReachParams{To: end("device", "nW"), Port: 22, Ask: "ipport"}, "ipport", "100.64.0.4:22"},
		{protocol.AdminPolicyReachParams{To: end("address", "fd7a:115c:a1e0::9"), Port: 22, Ask: "ipport"}, "ipport", "[fd7a:115c:a1e0::9]:22"},
	} {
		c.api.ok(previewACL, `{"type":`+text(t, tc.ask)+`,"previewFor":`+text(t, tc.for_)+
			`,"matches":[{"users":["group:ops"],"ports":["tag:web:443"],"lineNumber":7}]}`)
		tc.p.Text = reachPolicy
		out, err := c.ask(tc.p)
		if err != nil || out.Ask != tc.ask || out.For != tc.for_ || len(out.Matches) != 1 || out.Matches[0].Line != 7 {
			t.Errorf("%+v: %+v, %v", tc.p, out, err)
		}
		last := c.api.last(t)
		if last.body != reachPolicy || last.header.Get("Content-Type") != typeHuJSON || !strings.HasPrefix(last.method+" "+last.path, previewACL+"?") {
			t.Errorf("%+v", last)
		}
	}
	c.api.paths()
	web := end("device", "nW") // has no owner
	for _, p := range []protocol.AdminPolicyReachParams{
		{From: &web, Ask: "user"},
		{Ask: "user"},
		{To: end("device", "nW"), Ask: "ipport"},
		{To: end("device", "gone"), Port: 1, Ask: "ipport"},
		{To: end("tag", "tag:web"), Port: 1, Ask: "ipport"},
		{To: end("address", "nas"), Port: 1, Ask: "ipport"},
		{From: &user, To: end("device", "nW"), Port: 1},
	} {
		p.Text = reachPolicy
		if out, err := c.ask(p); err == nil {
			t.Errorf("%+v: %+v", p, out)
		}
	}
	for _, request := range c.api.paths() {
		if strings.HasPrefix(request, "POST") {
			t.Errorf("it sent %s", request)
		}
	}
}

func TestAnUnclearAnswerOfTheServerIsNoAnswer(t *testing.T) {
	user := end(protocol.AdminPolicyEndUser, "bob@example.com")
	for body, ok := range map[string]bool{
		`{"matches":null,"type":"user"}`:                         true,
		`{"matches":[],"previewFor":"bob@example.com"}`:          true,
		`{"matches":[{"users":["*"],"ports":["*:22"]}],"new":1}`: true,
		`{}`:                                    false,
		`{"message":"no"}`:                      false,
		`[]`:                                    false,
		`{"matches":{}}`:                        false,
		`{"matches":[{}]}`:                      false,
		`{"matches":[{"users":"*"}]}`:           false,
		`{"matches":[],"type":"ipport"}`:        false,
		`{"matches":[],"previewFor":"other@x"}`: false,
	} {
		c := reachConsole(t)
		c.api.ok(previewACL, body)
		out, err := c.ask(protocol.AdminPolicyReachParams{Text: reachPolicy, From: &user, Ask: "user"})
		if (err == nil) != ok {
			t.Errorf("%s: %+v, %v", body, out, err)
		}
	}

	c := policyConsole(t, "0.29.4")
	_, err := c.ask(protocol.AdminPolicyReachParams{Text: reachPolicy, From: &user, Ask: "user"})
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

func (c *console) policyMap(p protocol.AdminPolicyMapParams) (protocol.AdminPolicyMap, error) {
	p.Profile = c.id
	return c.PolicyMap(context.Background(), p)
}

func TestTheMapHasOnlyWhatWasChosen(t *testing.T) {
	c := reachConsole(t)
	write := func(p protocol.AdminPolicyMapParams) string {
		t.Helper()
		p.Text, p.Place = reachPolicy, protocol.AdminPolicyElsewhere
		out, err := c.policyMap(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.Text, apiToken) || strings.Contains(out.Text, c.id) {
			t.Error("a secret")
		}
		return out.Text
	}
	private := []string{"alice", "bob@", "100.64.0.1", "192.168.1.20", "203.0.113.7", "tail1", "acls", "nas"}
	if none := write(protocol.AdminPolicyMapParams{}); strings.Contains(none, "## ") {
		t.Error(none)
	}
	parts := protocol.AdminPolicyMapParams{Tailnet: true, Users: true, Groups: true, Devices: true, Policy: true}
	hidden := write(parts)
	for _, never := range private[:6] {
		if strings.Contains(hidden, never) {
			t.Errorf("%s is in %s", never, hidden)
		}
	}
	for _, part := range []string{"## Users (2)", "## Devices (4)", "managed outside", `"acls"`, "[login]", "| unknown |"} {
		if !strings.Contains(hidden, part) {
			t.Errorf("no %s in %s", part, hidden)
		}
	}
	parts.Logins, parts.Addresses, parts.Comments = protocol.AdminPolicyShown, protocol.AdminPolicyShown, true
	shown := write(parts)
	for _, part := range append(private, "tail1.ts.net") {
		if !strings.Contains(shown, part) {
			t.Errorf("no %s in %s", part, shown)
		}
	}
	for _, request := range c.api.paths() {
		if strings.HasPrefix(request, "POST") {
			t.Errorf("it sent %s", request)
		}
	}
}

// On Headscale only the list of users says that "dave" is a login.
func TestTheMapIsNotWrittenIfLoginsCannotBeFound(t *testing.T) {
	const secret = "{\"groups\": {\"group:a\": [\"dave\"]}, \"acls\": []}\n"
	c := policyConsole(t, "0.29.4")
	c.api.ok("GET /api/v1/user", `{"users":[{"id":"1","name":"dave"}]}`)
	out, err := c.policyMap(protocol.AdminPolicyMapParams{Text: secret, Policy: true})
	if err != nil || strings.Contains(out.Text, "dave") || !strings.Contains(out.Text, "[login]") {
		t.Fatalf("%+v, %v", out, err)
	}
	c = policyConsole(t, "0.29.4")
	c.api.on("GET /api/v1/user", answer{status: 403, body: `{"message":"REASON"}`})
	out, err = c.policyMap(protocol.AdminPolicyMapParams{Text: secret, Policy: true})
	wantCode(t, err, protocol.CodeAdminUnclear)
	if out.Text != "" {
		t.Error(out.Text)
	}
	out, err = c.policyMap(protocol.AdminPolicyMapParams{Text: secret, Policy: true, Users: true, Logins: protocol.AdminPolicyShown})
	if err != nil || !strings.Contains(out.Text, "dave") || len(out.Missing) != 1 || out.Missing[0].Detail == "" {
		t.Errorf("%+v, %v", out, err)
	}
}

func TestPolicyCallsNeedTheirProfile(t *testing.T) {
	c := reachConsole(t)
	ctx := context.Background()
	long := strings.Repeat("\n", protocol.MaxAdminPolicy)
	for _, text := range []string{"{}", long} {
		id := c.id
		if text == "{}" {
			id = "other"
		}
		_, names := c.PolicyNames(ctx, protocol.AdminPolicyParams{Profile: id, Text: text})
		_, reach := c.PolicyReach(ctx, protocol.AdminPolicyReachParams{Profile: id, Text: text})
		_, preview := c.PolicyPreview(ctx, protocol.AdminPolicyReachParams{Profile: id, Text: text})
		_, written := c.PolicyMap(ctx, protocol.AdminPolicyMapParams{Profile: id, Text: text})
		for _, err := range []error{names, reach, preview, written} {
			if err == nil {
				t.Errorf("%s with %d bytes", id, len(text))
			}
		}
	}
	same(t, "requests", c.api.paths(), nil)
}

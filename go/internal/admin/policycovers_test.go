package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const coverPolicy = `{
	"groups": {"group:ops": ["alice@example.com"]},
	"tagOwners": {"tag:web": ["group:ops"]},
	// The rules.
	"acls": [
		{"action": "accept", "src": ["group:ops", "autogroup:admin", "group:synced@example.com"], "dst": ["tag:web:443", "*:22"]},
		{"action": "accept", "src": ["carol@example.com"], "dst": ["100.64.0.2:22"], "srcPosture": ["posture:a"]},
		{"action": "accept", "users": ["*"], "ports": ["*:80"]},
	],
	"grants": [
		{"src": ["tag:web"], "dst": ["tag:none"], "via": ["tag:web"], "app": {"example.com/a": []}, "new": 1, "ip": ["22"]},
	],
	"ssh": [{"action": "check", "src": ["group:ops"], "dst": ["autogroup:self"], "users": ["root"]}],
	"nodeAttrs": [{"target": ["tag:web"], "attr": ["funnel"]}],
}
`

func (c *console) covers(text, path string) protocol.AdminPolicyCovers {
	c.t.Helper()
	out, err := c.PolicyCovers(context.Background(), protocol.AdminPolicyCoversParams{Profile: c.id, Text: text, Path: path})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func TestARuleSaysWhichDevicesItNamesAndWhatIsNotKnown(t *testing.T) {
	c := reachConsole(t)
	a, b, cc, w := "a.tail1.ts.net", "b.tail1.ts.net", "c.tail1.ts.net", "w.tail1.ts.net"
	all := protocol.AdminPolicyCover{Key: "dst", Count: 4, Names: []string{a, b, cc, w}}
	for path, want := range map[string]protocol.AdminPolicyCovers{
		"/acls/0": {Sides: []protocol.AdminPolicyCover{
			// Who is an admin, and who is in a synced group, is not known here.
			{Key: "src", Count: 1, Names: []string{a}, Unresolved: []string{"autogroup:admin", "group:synced@example.com"}}, all,
		}},
		"/acls/1": {
			Sides: []protocol.AdminPolicyCover{
				{Key: "src", Count: 1, Names: []string{cc}}, {Key: "dst", Count: 1, Names: []string{b}},
			},
			Conditions: []string{"srcPosture"},
		},
		"/acls/2": {Unknown: true}, // an old form of a rule
		"/grants/0": {
			Sides:      []protocol.AdminPolicyCover{{Key: "src", Count: 1, Names: []string{w}}, {Key: "dst"}},
			Conditions: []string{"via", "new"},
		},
		"/ssh/0": {Sides: []protocol.AdminPolicyCover{
			{Key: "src", Count: 1, Names: []string{a}}, {Key: "dst", Unresolved: []string{"autogroup:self"}},
		}},
		"/nodeAttrs/0": {Sides: []protocol.AdminPolicyCover{{Key: "target", Count: 1, Names: []string{w}}}},
	} {
		same(t, path, c.covers(coverPolicy, path), want)
	}
	byDefault := strings.Replace(coverPolicy, "{\n", "{\n\t\"defaultSrcPosture\": \"odd\",\n", 1)
	for path, want := range map[string][]string{
		"/acls/0": {"defaultSrcPosture"}, "/acls/1": {"srcPosture"}, "/nodeAttrs/0": nil,
	} {
		same(t, "the default for "+path, c.covers(byDefault, path).Conditions, want)
	}

	// Nothing is worked out from a text that is not clear, and no list of
	// devices is not "no devices".
	for _, text := range []string{"{", strings.Replace(coverPolicy, "{\n", "{\n\t\"ACLs\": [],\n", 1)} {
		if got := c.covers(text, "/acls/0"); !got.Unknown || got.Sides != nil {
			t.Errorf("%+v", got)
		}
	}
	for _, path := range []string{"", "/acls/9", "/groups/group:ops", "/tests/0"} {
		params := protocol.AdminPolicyCoversParams{Profile: c.id, Text: coverPolicy, Path: path}
		if got, err := c.PolicyCovers(context.Background(), params); err == nil {
			t.Errorf("%s: %+v", path, got)
		}
	}
	for _, request := range c.api.paths() {
		if strings.HasPrefix(request, "POST") {
			t.Errorf("it sent %s", request)
		}
	}
	for _, devices := range []answer{{status: 403, body: `{"message":"REASON"}`}, {status: 200, body: `{"devices":[7]}`}} {
		c := reachConsole(t)
		c.api.on(devicesAll, devices)
		if got := c.covers(coverPolicy, "/acls/0"); !got.Unknown || got.Sides != nil || len(got.Missing) != 1 {
			t.Errorf("%+v", got)
		}
	}

	// Not all of a long list is in the answer, and it says so.
	many := strings.Repeat(`"autogroup:admin", `, maxCovered+2)
	got := c.covers(`{"nodeAttrs": [{"target": [`+many+`"*"]}]}`, "/nodeAttrs/0")
	if side := got.Sides[0]; len(side.Unresolved) != maxCovered || side.More != 2 || side.Count != 4 {
		t.Errorf("%+v", got)
	}
}

func TestATestFromARuleIsOneStepOfTheText(t *testing.T) {
	c := reachConsole(t)
	test := func(section, path string) protocol.AdminPolicyEdited {
		return c.edit(protocol.AdminPolicyEditParams{Text: coverPolicy, Op: protocol.AdminPolicyTest, Section: section, Path: path})
	}
	out := test("acls", "/acls/0")
	if out.Path != "/tests/0" || len(out.Diff.Changes) != 1 || out.Diff.Changes[0].Section != "tests" || out.Diff.Removed != 0 || out.Diff.Review != "" {
		t.Fatalf("%+v", out)
	}
	same(t, "its values", formOf(t, c.model(out.Text), "tests").Items[0].Values, []protocol.AdminPolicyFieldValue{
		set("src", "group:ops"), set("accept", "tag:web:443"),
	})
	kept, _, _ := strings.Cut(coverPolicy, "\n}\n")
	if !strings.HasPrefix(out.Text, kept) {
		t.Errorf("something else has changed: %s", out.Text)
	}
	// The next one is after it.
	again := c.edit(protocol.AdminPolicyEditParams{Text: out.Text, Op: protocol.AdminPolicyTest, Section: "acls", Path: "/acls/0"})
	if again.Path != "/tests/1" {
		t.Errorf("%+v", again)
	}
	for path, want := range map[string]string{"/acls/1": "srcPosture", "/grants/0": "via"} {
		section := strings.Split(path, "/")[1]
		if out := test(section, path); out.Refused == nil || out.Refused.Code != "untestable" || out.Refused.Detail != want {
			t.Errorf("%s: %+v", path, out.Refused)
		}
	}
	for path, section := range map[string]string{"/acls/2": "acls", "/ssh/0": "ssh", "/groups/group:ops": "groups"} {
		if out := test(section, path); out.Refused == nil {
			t.Errorf("%s: %+v", path, out)
		}
	}
	same(t, "requests", c.api.paths(), nil)
}

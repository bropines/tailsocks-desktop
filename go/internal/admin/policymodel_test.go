package admin

import (
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const formPolicy = `{
	// The people.
	"groups": {
		"group:odd": "bob@example.com",
		// who runs it
		"group:ops": ["alice@example.com"],
	},
	"hosts": {"nas": "192.168.1.20"},
	"autoApprovers": {"routes": {"10.0.0.0/8": ["group:ops"]}, "exitNode": ["group:ops"], "other": 1},
	"acls": [
		// Servers.
		{"action": "accept", "src": ["group:ops"], "dst": ["nas:22"]}, // why
		// second
		{"action": "accept", "src": ["*"], "dst": ["*:*"], "new": true},

		// Others.
		{"action": "accept", "users": ["*"], "ports": ["*:80"]},
		"odd",
	],
	"grants": [{"src": ["*"], "dst": ["*"], "app": {"example.com/cap": [{"a": 1}]}}],
	"disableIPv4": "yes",
	"randomizeClientPort": true,
	"derpMap": {"OmitDefaultRegions": true},
	"new": {"a": 1},
}
`

func (c *console) model(text string) protocol.AdminPolicyModel {
	c.t.Helper()
	out, err := c.PolicyModel(protocol.AdminPolicyParams{Profile: c.id, Text: text})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func formOf(t *testing.T, m protocol.AdminPolicyModel, section string) protocol.AdminPolicyForm {
	t.Helper()
	n := slices.IndexFunc(m.Forms, func(f protocol.AdminPolicyForm) bool { return f.Section == section })
	if n < 0 {
		t.Fatalf("there is no form for %s", section)
	}
	return m.Forms[n]
}

func (c *console) edit(p protocol.AdminPolicyEditParams) protocol.AdminPolicyEdited {
	c.t.Helper()
	p.Profile = c.id
	if p.Text == "" {
		p.Text = formPolicy
	}
	out, err := c.PolicyEdit(p)
	if err != nil {
		c.t.Fatal(err)
	}
	if (out.Text == "") != (out.Refused != nil) || (out.Diff == nil) != (out.Text == "") {
		c.t.Errorf("%+v", out)
	}
	return out
}

func set(key string, items ...string) protocol.AdminPolicyFieldValue {
	return protocol.AdminPolicyFieldValue{Key: key, Items: items}
}

func TestTheFormsShowWhatTheyKnowAndNameTheRest(t *testing.T) {
	c := policyConsole(t, "")
	m := c.model(formPolicy)
	same(t, "the rest", m.Rest, []protocol.AdminPolicyOther{{Key: "new", Line: 24}, {Key: "autoApprovers/other", Line: 9}})
	// DERP has its own page, and no edit of a form changes it.
	if derp := formOf(t, m, "derpMap"); len(derp.Fields)+len(derp.Items) != 0 {
		t.Errorf("%+v", derp)
	}
	for _, op := range []string{protocol.AdminPolicyAdd, protocol.AdminPolicyRemove} {
		p := protocol.AdminPolicyEditParams{Profile: c.id, Text: formPolicy, Op: op, Section: "derpMap", Path: "/derpMap"}
		if out, err := c.PolicyEdit(p); err == nil {
			t.Errorf("%s: %+v", op, out)
		}
	}
	groups := formOf(t, m, "groups")
	if !groups.Named || groups.Prefix != "group:" || len(groups.Items) != 2 || !slices.Equal(groups.Fields[0].Takes, []string{"user"}) {
		t.Errorf("%+v", groups)
	}
	if ops := groups.Items[1]; ops.Note != "who runs it" || ops.Uses != 3 || ops.Line != 6 || ops.Path != "/groups/group:ops" {
		t.Errorf("%+v", ops)
	}
	same(t, "what is odd", groups.Items[0].Issues, []string{"not_a_list"})
	acls := formOf(t, m, "acls")
	if len(acls.Items) != 3 || acls.Others != 1 || !acls.Rules || acls.Items[0].Note != "" || acls.Items[1].Note != "second" {
		t.Errorf("%+v", acls)
	}
	same(t, "values", acls.Items[0].Values, []protocol.AdminPolicyFieldValue{set("action", "accept"), set("src", "group:ops"), set("dst", "nas:22")})
	same(t, "extra", acls.Items[1].Extra, []string{"new"})
	same(t, "old fields", acls.Items[2].Issues, []string{"legacy_field"})
	same(t, "apps", formOf(t, m, "grants").Items[0].Extra, []string{"app"})
	if n := formOf(t, m, "hosts").Items[0]; n.Uses != 1 || n.Values[0].Items[0] != "192.168.1.20" {
		t.Errorf("%+v", n)
	}
	if o := formOf(t, m, "disableIPv4"); !o.Single || len(o.Items) != 1 || len(o.Items[0].Issues) != 1 || o.Items[0].Values != nil {
		t.Errorf("%+v", o)
	}
	same(t, "an option", formOf(t, m, "randomizeClientPort").Items[0].Values, []protocol.AdminPolicyFieldValue{set("value", "true")})
	exit := formOf(t, m, "autoApprovers/exitNode")
	if !exit.Single || exit.Named || exit.Items[0].Path != "/autoApprovers/exitNode" || exit.Items[0].Issues != nil {
		t.Errorf("%+v", exit)
	}

	if m = c.model("{"); m.Issue == nil || m.Forms != nil {
		t.Errorf("%+v", m)
	}
	same(t, "unclear", c.model(`{"ACLs": [], "hosts": {}, "hosts": {}}`).Unclear, []string{"hosts", "ACLs"})
	// Nothing of it disappears, also if its type is wrong.
	if odd := formOf(t, c.model(`{"acls": {"a": 1}, "groups": 7}`), "acls"); len(odd.Items) != 0 || odd.Others != 1 {
		t.Errorf("%+v", odd)
	}

	// Headscale has no postures, but one that is there is shown.
	c = policyConsole(t, "0.29.4")
	for text, want := range map[string]bool{"{}": false, `{"postures": {"posture:a": ["node:os == 'linux'"]}}`: true} {
		has := slices.ContainsFunc(c.model(text).Forms, func(f protocol.AdminPolicyForm) bool { return f.Section == "postures" })
		if has != want {
			t.Errorf("%s: %v", text, has)
		}
	}
	same(t, "requests", c.api.paths(), nil)
}

func TestAnEditChangesOnlyItsPlace(t *testing.T) {
	c := policyConsole(t, "")
	edit := func(p protocol.AdminPolicyEditParams) string {
		t.Helper()
		out := c.edit(p)
		if out.Refused != nil || out.Diff.Review != "" {
			t.Fatalf("%+v: %+v", p, out)
		}
		// What no form knows is always still there.
		for _, part := range []string{"// The people.", `"new": true`, `"derpMap": {"OmitDefaultRegions": true}`, `"app": {"example.com/cap": [{"a": 1}]}`, "// why"} {
			if !strings.Contains(out.Text, part) {
				t.Errorf("%+v: no %s in %s", p, part, out.Text)
			}
		}
		return out.Text
	}
	note := "ours"
	for _, tc := range []struct {
		p    protocol.AdminPolicyEditParams
		has  []string
		gone string
	}{
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/1", Values: []protocol.AdminPolicyFieldValue{set("dst", "*:443"), set("proto", "tcp")}},
			[]string{`"dst": ["*:443"], "new": true`, `"proto"`}, `"*:*"`,
		},
		{
			protocol.AdminPolicyEditParams{Op: "add", Section: "ssh", Comment: &note, Values: []protocol.AdminPolicyFieldValue{
				set("action", "check"), set("src", "group:ops"), set("dst", "autogroup:self"), set("users", "root"), set("checkPeriod"),
			}},
			[]string{"// ours", `"ssh"`, `"check"`}, "checkPeriod",
		},
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "groups", Path: "/groups/group:ops", Name: "group:admins", Comment: &note, Values: []protocol.AdminPolicyFieldValue{set("values", "alice@example.com", "carol@example.com")}},
			[]string{`"group:admins": ["alice@example.com", "carol@example.com"]`, `"src": ["group:admins"]`, "// ours", `["group:admins"]}, "exitNode"`}, "group:ops",
		},
		{
			protocol.AdminPolicyEditParams{Op: "add", Section: "groups", Name: "group:new", Comment: &note, Values: []protocol.AdminPolicyFieldValue{set("values", "a@b")}},
			[]string{`"group:new": ["a@b"]`, "// ours"}, "",
		},
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "hosts", Path: "/hosts/nas", Values: []protocol.AdminPolicyFieldValue{set("address", "192.168.1.21")}},
			[]string{`"nas": "192.168.1.21"`}, "192.168.1.20",
		},
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "autoApprovers/routes", Path: "/autoApprovers/routes/10.0.0.0~18", Values: []protocol.AdminPolicyFieldValue{set("values", "tag:r")}},
			[]string{`"10.0.0.0/8": ["tag:r"]`, `"other": 1`}, "",
		},
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "autoApprovers/exitNode", Path: "/autoApprovers/exitNode", Values: []protocol.AdminPolicyFieldValue{set("values")}},
			[]string{`"routes": {"10.0.0.0/8"`}, "exitNode",
		},
		{
			protocol.AdminPolicyEditParams{Op: "change", Section: "randomizeClientPort", Path: "/randomizeClientPort", Values: []protocol.AdminPolicyFieldValue{set("value", "false")}},
			[]string{`"randomizeClientPort": false`}, "",
		},
		{
			protocol.AdminPolicyEditParams{Op: "add", Section: "OneCGNATRoute", Values: []protocol.AdminPolicyFieldValue{set("value", "mac-always")}},
			[]string{`"OneCGNATRoute": "mac-always"`}, "",
		},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "groups", Path: "/groups/group:odd"}, nil, "group:odd"},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "acls", Path: "/acls/2"}, nil, `"ports"`},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "disableIPv4", Path: "/disableIPv4"}, nil, "disableIPv4"},
	} {
		text := edit(tc.p)
		for _, part := range tc.has {
			if !strings.Contains(text, part) {
				t.Errorf("%+v: no %s in %s", tc.p, part, text)
			}
		}
		if tc.gone != "" && strings.Contains(text, tc.gone) {
			t.Errorf("%+v: %s is still in %s", tc.p, tc.gone, text)
		}
		if _, err := policy.Parse(text); err != nil {
			t.Error(err)
		}
	}
	if renamed := c.edit(protocol.AdminPolicyEditParams{Op: "change", Section: "hosts", Path: "/hosts/nas", Name: "a/b"}); renamed.Path != "/hosts/a~1b" {
		t.Errorf("%+v", renamed)
	}
	if copied := edit(protocol.AdminPolicyEditParams{Op: "duplicate", Section: "acls", Path: "/acls/1"}); strings.Count(copied, `"new": true`) != 2 {
		t.Error(copied)
	}
	if grants := edit(protocol.AdminPolicyEditParams{Op: "convert", Section: "acls", Path: "/acls/0", Text: formPolicy + "// why\n"}); strings.Contains(grants, `["nas:22"]`) {
		t.Error(grants)
	}
	same(t, "requests", c.api.paths(), nil)
}

func TestARuleMovesOneStep(t *testing.T) {
	c := policyConsole(t, "")
	order := func(text string) (out []string) {
		for _, line := range strings.Split(text, "\n") {
			for _, mark := range []string{"// A", "// B", "r1", "r2", "r3"} {
				if strings.Contains(line, mark) {
					out = append(out, strings.TrimPrefix(mark, "// "))
				}
			}
		}
		return out
	}
	const start = "{\n\t\"acls\": [\n\t\t// A\n\t\t{\"src\": [\"r1\"]},\n\t\t{\"src\": [\"r2\"]},\n\n\t\t// B\n\t\t{\"src\": [\"r3\"]},\n\t],\n}\n"
	text, path := start, "/acls/0"
	for _, step := range []struct{ op, order, path string }{
		{"down", "A r2 r1 B r3", "/acls/1"},
		{"down", "A r2 B r1 r3", "/acls/1"},
		{"down", "A r2 B r3 r1", "/acls/2"},
		{"down", "A r2 B r3 r1", "/acls/2"},
		{"up", "A r2 B r1 r3", "/acls/1"},
		{"up", "A r2 r1 B r3", "/acls/1"},
		{"up", "A r1 r2 B r3", "/acls/0"},
	} {
		out := c.edit(protocol.AdminPolicyEditParams{Text: text, Op: step.op, Section: "acls", Path: path})
		if got := strings.Join(order(out.Text), " "); got != step.order || out.Path != step.path {
			t.Fatalf("%s from %s: %s at %s, not %s at %s", step.op, path, got, out.Path, step.order, step.path)
		}
		text, path = out.Text, out.Path
	}
}

func TestWhatIsNotClearIsRefusedWithAReason(t *testing.T) {
	c := policyConsole(t, "")
	name := ""
	for _, tc := range []struct {
		p      protocol.AdminPolicyEditParams
		code   string
		detail string
	}{
		{protocol.AdminPolicyEditParams{Text: "{", Op: "add", Section: "acls"}, "unparsable", ""},
		{protocol.AdminPolicyEditParams{Text: `{"hosts": {}, "hosts": {}}`, Op: "add", Section: "hosts", Name: "a", Values: []protocol.AdminPolicyFieldValue{set("address", "x")}}, "ambiguous", "hosts"},
		{protocol.AdminPolicyEditParams{Op: "add", Section: "acls", Values: []protocol.AdminPolicyFieldValue{set("action", "accept"), set("src", "*")}}, "missing", "dst"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/0", Values: []protocol.AdminPolicyFieldValue{set("src")}}, "missing", "src"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/0", Values: []protocol.AdminPolicyFieldValue{set("app", "x")}}, "invalid", "app"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/0", Values: []protocol.AdminPolicyFieldValue{set("action", "a", "b")}}, "invalid", "action"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/0", Values: []protocol.AdminPolicyFieldValue{set("src", " ")}}, "invalid", "src"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "acls", Path: "/acls/2", Values: []protocol.AdminPolicyFieldValue{set("src", "x")}}, "wrong_type", "/acls/2"},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "acls", Path: "/acls/3"}, "not_found", "/acls/3"},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "acls", Path: "/acls/99"}, "not_found", ""},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "acls", Path: ""}, "not_found", ""},
		{protocol.AdminPolicyEditParams{Op: "remove", Section: "acls", Path: "/groups/group:ops"}, "not_found", "/groups"},
		{protocol.AdminPolicyEditParams{Op: "up", Section: "groups", Path: "/groups/group:ops"}, "invalid", "up"},
		{protocol.AdminPolicyEditParams{Op: "new", Section: "acls", Path: "/acls/0"}, "invalid", "new"},
		{protocol.AdminPolicyEditParams{Op: "add", Section: "groups", Name: "group:ops"}, "taken", "group:ops"},
		{protocol.AdminPolicyEditParams{Op: "add", Section: "groups", Name: "ops"}, "invalid", "ops"},
		{protocol.AdminPolicyEditParams{Op: "add", Section: "groups", Name: "group:"}, "missing", "name"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "groups", Path: "/groups/group:ops", Name: "group:odd"}, "taken", "group:odd"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "groups", Path: "/groups/group:ops", Name: "tag:ops"}, "invalid", "tag:ops"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "autoApprovers/routes", Path: "/autoApprovers/routes/10.0.0.0~18", Name: "10.0.0.0/9"}, "invalid", "name"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "autoApprovers/exitNode", Path: "/autoApprovers/exitNode", Comment: &name}, "invalid", "comment"},
		{protocol.AdminPolicyEditParams{Op: "add", Section: "randomizeClientPort", Values: []protocol.AdminPolicyFieldValue{set("value", "true")}}, "taken", "randomizeClientPort"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "randomizeClientPort", Path: "/randomizeClientPort", Values: []protocol.AdminPolicyFieldValue{set("value", "yes")}}, "invalid", "yes"},
		{protocol.AdminPolicyEditParams{Op: "change", Section: "disableIPv4", Path: "/disableIPv4", Values: []protocol.AdminPolicyFieldValue{set("value", "true")}}, "wrong_type", ""},
	} {
		out := c.edit(tc.p)
		if out.Refused == nil || out.Refused.Code != tc.code || !strings.Contains(out.Refused.Detail, tc.detail) {
			t.Errorf("%+v: %+v", tc.p, out.Refused)
		}
	}
	for _, p := range []protocol.AdminPolicyEditParams{
		{Profile: "other", Text: "{}", Op: "add", Section: "hosts"},
		{Profile: c.id, Text: "{}", Op: "add", Section: "derpMap"},
		{Profile: c.id, Text: strings.Repeat("\n", protocol.MaxAdminPolicy), Op: "add", Section: "hosts"},
	} {
		if out, err := c.PolicyEdit(p); err == nil {
			t.Errorf("%+v", out)
		}
	}
	if _, err := c.PolicyModel(protocol.AdminPolicyParams{Profile: "other", Text: "{}"}); err == nil {
		t.Error("there is no such profile")
	}
}

// Every field that package policy understands is in a form, or is named as one
// that stays as text.
func TestEveryFieldIsInAFormOrIsNamed(t *testing.T) {
	asText := map[string][]string{"grants": {"app"}, "nodeAttrs": {"app"}, "tests": {"srcPostureAttrs"}}
	for i := range forms {
		f := &forms[i]
		if !f.rules {
			continue
		}
		keys := asText[f.section]
		for _, field := range f.fields {
			keys = append(keys, field.key)
		}
		slices.Sort(keys)
		want := slices.Sorted(slices.Values(policy.RuleKeys(policy.Section(f.section))))
		same(t, f.section, keys, want)
	}
}

package policy

// Cases of Android's PolicyEditsTest.kt, PolicyModelTest.kt and
// VisualSupportTest.kt (c2224f4b).

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func fields(list ...field) []RuleField {
	var out []RuleField
	for _, f := range list {
		rf := RuleField{Key: f.key}
		if f.value.kind != valueAbsent {
			rf.Value = json.RawMessage(f.value.source())
		}
		out = append(out, rf)
	}
	return out
}

func TestSavingWhatIsThereChangesNothing(t *testing.T) {
	ok := edited(t)
	m := mustParse(t, sample).Model()
	var edits []Edit
	update := func(o Origin, f ...field) {
		edits = append(edits, Edit{Op: EditUpdateRule, Path: o.Path, Fields: fields(f...)})
	}
	for _, r := range m.ACLs {
		update(r.Origin, field{"src", strs(r.Src)}, field{"dst", strs(r.Dst)}, field{"proto", strOrAbsent(r.Proto)},
			field{"srcPosture", strsOrAbsent(r.SrcPosture)})
	}
	for _, r := range m.SSH {
		update(r.Origin, field{"action", str(r.Action)}, field{"users", strs(r.Users)})
	}
	for _, g := range m.Groups {
		edits = append(edits, Edit{Op: EditPutNamed, Section: SectionGroups, Name: g.Name, Values: g.Values})
	}
	edits = append(edits,
		Edit{Op: EditSetApprovers, Kind: ApproveExitNode, Values: []string{"tag:exit-node"}},
		Edit{Op: EditExtendNamed, Section: SectionTagOwners, Name: "tag:lab", Values: []string{"group:dev-admin"}},
		Edit{Op: EditSetApprovers, Kind: ApproveRoutes, Name: "10.0.0.0/8"},
		Edit{Op: EditSetOption, Section: SectionDisableIPv4},
	)
	for _, e := range edits {
		if ok(Apply(sample, e)) != sample {
			t.Errorf("%+v changed something", e)
		}
	}
	// "x" and ["x"] are the same.
	one := `{"acls": [{"action": "accept", "src": "*", "dst": ["*:*"]}]}`
	if got := ok(Apply(one, Edit{Op: EditUpdateRule, Path: "/acls/0", Fields: fields(field{"src", strs([]string{"*"})})})); got != one {
		t.Error(got)
	}
}

func TestUpdateRule(t *testing.T) {
	ok := edited(t)
	after := ok(Apply(sample, Edit{Op: EditUpdateRule, Path: "/acls/6", Fields: fields(
		field{"src", strs([]string{"autogroup:member"})}, field{"dst", strs([]string{"tag:dns:53", "tag:dns:853"})},
		field{"proto", str("udp")},
	)}))
	has(t, after, "\t\t// --- 2. DNS ПРАВИЛА ---\n\t\t{\n\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"autogroup:member\"],\n"+
		"\t\t\t\"proto\":  \"udp\",\n\t\t\t\"dst\":    [\"tag:dns:53\", \"tag:dns:853\"],\n\t\t},")
	back := ok(Apply(after, Edit{Op: EditUpdateRule, Path: "/acls/6", Fields: []RuleField{
		{Key: "src", Value: json.RawMessage(`["*"]`)}, {Key: "dst", Value: json.RawMessage(`["tag:dns:53"]`)},
		{Key: "proto", Value: json.RawMessage("null")},
	}}))
	if back != sample {
		t.Error("going back does not give the same text")
	}
}

func TestAddRules(t *testing.T) {
	ok := edited(t)
	after := ok(Apply(sample, Edit{
		Op: EditAddRule, Section: SectionACLs, Comment: "Guests resolve names too",
		Fields: fields(field{"action", str("accept")}, field{"src", strs([]string{"group:guest-users"})}, field{"dst", strs([]string{"tag:dns:53"})}),
	}))
	onlyAdds(t, sample, after)
	has(t, after, "\t\t// Guests resolve names too\n\t\t{\n\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"group:guest-users\"],")

	after = ok(Apply(sample, Edit{Op: EditAddRule, Section: SectionSSHTests, Fields: fields(
		field{"src", str("alice@example.com")}, field{"dst", strs([]string{"tag:master"})}, field{"accept", strs([]string{"root"})},
	)}))
	onlyAdds(t, sample, after)
	has(t, after, "\t\"sshTests\": [\n\t\t{\n\t\t\t\"src\":    \"alice@example.com\",\n\t\t\t\"dst\":    [\"tag:master\"],\n\t\t\t\"accept\": [\"root\"],\n\t\t},\n\t],\n}")

	after = ok(Apply(sample,
		Edit{Op: EditPutHost, Name: "nas", Address: "100.64.0.10"},
		Edit{Op: EditPutHost, Name: "printer", Address: "192.168.1.20"}))
	has(t, after, "\t\"hosts\": {\n\t\t\"nas\": \"100.64.0.10\",\n\t\t\"printer\": \"192.168.1.20\",\n\t},\n\n\t\"tagOwners\"")

	after = ok(Apply(sample, Edit{Op: EditSetApprovers, Kind: ApproveRoutes, Name: "192.168.0.0/24", Values: []string{"tag:homelab"}}))
	has(t, after, "\t\"autoApprovers\": {\n\t\t\"routes\": {\n\t\t\t\"192.168.0.0/24\": [\"tag:homelab\"],\n\t\t},\n\t\t\"exitNode\": [\"tag:exit-node\"],\n\t},")
	after = ok(Apply(after, Edit{Op: EditExtendApprovers, Kind: ApproveRoutes, Name: "192.168.0.0/24", Values: []string{"tag:homelab", "tag:lab"}}))
	has(t, after, `"192.168.0.0/24": ["tag:homelab", "tag:lab"]`)
	after = ok(Apply(sample, Edit{Op: EditSetApprovers, Kind: ApproveServices, Name: "svc:web", Values: []string{"tag:homelab"}}))
	has(t, after, "\t\t\"exitNode\": [\"tag:exit-node\"],\n\t\t\"services\": {\n\t\t\t\"svc:web\": [\"tag:homelab\"],\n\t\t},\n\t},")

	on := ok(Apply(sample, Edit{Op: EditSetOption, Section: SectionRandomizePort, Value: json.RawMessage("true")}))
	if m := mustParse(t, on).Model(); m.RandomizePort == nil || !*m.RandomizePort {
		t.Error("the option is not on")
	}
	if ok(Apply(on, Edit{Op: EditSetOption, Section: SectionRandomizePort})) != sample {
		t.Error("removing the option left something")
	}
	// A posture can be an object.
	text := `{"postures": {"posture:a": {"assertions": ["node:os == 'linux'"], "onFailure": "x"}}}`
	after = ok(Apply(text, Edit{Op: EditExtendNamed, Section: SectionPostures, Name: "posture:a", Values: []string{"b"}}))
	has(t, after, `"assertions": ["node:os == 'linux'", "b"], "onFailure": "x"`)
}

func TestMoveDuplicateAndComment(t *testing.T) {
	ok := edited(t)
	zero := 0
	text := "{\"grants\": [\n\t// first\n\t{\"src\": [\"a@b\"], \"dst\": [\"*\"], \"new\": {\"x\": 1}},\n]}\n"
	after := ok(Apply(text, Edit{Op: EditDuplicateRule, Path: "/grants/0"}))
	m := mustParse(t, after).Model()
	if len(m.Grants) != 2 || !slices.Equal(m.Grants[1].Origin.Extra, []string{"new"}) {
		t.Error(after)
	}
	after = ok(Apply(text,
		Edit{Op: EditAddRule, Section: SectionGrants, Index: &zero, Fields: fields(field{"src", strs([]string{"c@d"})})},
		Edit{Op: EditMoveRule, Section: SectionGrants, From: 1, To: 0},
		Edit{Op: EditSetComment, Path: "/grants/1", Comment: "second"},
	))
	m = mustParse(t, after).Model()
	if len(m.Grants) != 2 || m.Grants[0].Src[0] != "a@b" || m.Grants[1].Origin.Note != "second" {
		t.Error(after)
	}
}

func TestRename(t *testing.T) {
	ok := edited(t)
	rename := func(text, old, name string) (string, error) {
		return Apply(text, Edit{Op: EditRename, Name: old, NewName: name})
	}
	if ok(rename(sample, "group:dev-admin", "group:devs")) != strings.ReplaceAll(sample, "group:dev-admin", "group:devs") {
		t.Error("not every use changed, or something else did")
	}
	after := ok(rename(sample, "tag:lab", "tag:research"))
	has(t, after, "\"tag:lab-proxy\":     [\"group:dev-admin\"],", "\"tag:research\":      [\"group:dev-admin\"],",
		"\"tag:research:*\",", "\"dst\":    [\"tag:research\"],", "\"users\":  [\"root\", \"worker\", \"autogroup:nonroot\"],")
	_, err := rename(sample, "tag:lab", "tag:dns")
	wantCode(t, err, EditTaken)
	_, err = rename(sample, "tag:nothing", "tag:x")
	wantCode(t, err, EditNotFound)

	text := `{
  "hosts": {"worker": "100.64.0.9"},
  "acls": [{"action": "accept", "src": ["worker"], "dst": ["worker:22"]}],
  "ssh": [{"action": "accept", "src": ["tag:a"], "dst": ["tag:b"], "users": ["worker"]}],
  "ipsets": {"ipset:lab": ["add host:worker", "remove 100.64.0.9"]},
  "tests": [{"src": "worker", "accept": ["worker:22"]}]
}`
	has(t, ok(rename(text, "worker", "box")), `"hosts": {"box": "100.64.0.9"}`, `"src": ["box"], "dst": ["box:22"]`,
		`"users": ["worker"]`, `"add host:box"`, `{"src": "box", "accept": ["box:22"]}`)
}

func TestUses(t *testing.T) {
	f := mustParse(t, sample)
	equalLists(t, "guests", f.Uses("group:guest-users"), []Path{"/acls/11/src/0"})
	equalLists(t, "nobody", f.Uses("group:nobody"), nil)
	admins := f.Uses("group:prod-admin")
	for _, p := range []Path{"/tagOwners/tag:master/0", "/acls/0/dst/0", "/nodeAttrs/1/target/0"} {
		if !slices.Contains(admins, p) {
			t.Errorf("%s is not in %v", p, admins)
		}
	}
	if slices.ContainsFunc(admins, func(p Path) bool { return strings.HasPrefix(string(p), "/groups") }) {
		t.Error("the definition counts as a use")
	}
}

func TestConvertACL(t *testing.T) {
	ok := edited(t)
	text := `{"acls": [{"action": "accept", "src": ["a@b"], "proto": "tcp", "dst": ["tag:x:22", "tag:y:22", "tag:z:80,443"]}], "grants": []}`
	m := mustParse(t, ok(Apply(text, Edit{Op: EditConvertACL, Path: "/acls/0"}))).Model()
	if len(m.ACLs) != 0 || len(m.Grants) != 2 {
		t.Fatalf("%+v", m)
	}
	equalLists(t, "dst", m.Grants[0].Dst, []string{"tag:x", "tag:y"})
	equalLists(t, "ip", m.Grants[0].IP, []string{"tcp:22"})
	equalLists(t, "ip", m.Grants[1].IP, []string{"tcp:80", "tcp:443"})

	for old, code := range map[string]EditCode{
		// A grant would open all ports.
		`"dst": ["tag:x:22", "tag:y"]`: EditInvalid,
		// What these mean is not known, so a grant could allow more.
		`"dst": ["tag:x:22"], "until": "x"`: EditAmbiguous,
		`"dst": ["tag:x:22"], "Src": "x"`:   EditAmbiguous,
	} {
		_, err := Apply(`{"acls": [{"action": "accept", "src": ["a@b"], `+old+`}]}`, Edit{Op: EditConvertACL, Path: "/acls/0"})
		wantCode(t, err, code)
	}
	_, err := Apply(`{"acls": [{"action": "deny", "src": ["a@b"], "dst": ["*:*"]}]}`, Edit{Op: EditConvertACL, Path: "/acls/0"})
	wantCode(t, err, EditAmbiguous)
}

func TestRefusedEdits(t *testing.T) {
	remove := Edit{Op: EditRemove, Path: "/acls/0"}
	for _, tc := range []struct {
		text string
		edit Edit
		code EditCode
	}{
		{`{"acls": [1,`, remove, EditUnparsable},
		{`{"acls": [1], "acls": []}`, remove, EditAmbiguous},
		{`{"ACLs": [1]}`, remove, EditAmbiguous},
		{`{"acls": []}`, remove, EditNotFound},
		{`{"acls": [{"a": 1, "a": 2}]}`, Edit{Op: EditUpdateRule, Path: "/acls/0", Fields: fields(field{"a", str("x")})}, EditAmbiguous},
		{`{"acls": [{"Src": []}]}`, Edit{Op: EditUpdateRule, Path: "/acls/0", Fields: fields(field{"src", str("x")})}, EditAmbiguous},
		{`{"acls": {}}`, Edit{Op: EditAddRule, Section: SectionACLs, Fields: fields(field{"src", str("x")})}, EditWrongType},
		{`{}`, Edit{Op: EditAddRule, Section: SectionGroups, Fields: fields(field{"src", str("x")})}, EditInvalid},
		{`{}`, Edit{Op: EditAddRule, Section: SectionACLs, Fields: []RuleField{{Key: "src", Value: json.RawMessage(`"x", "y": 1`)}}}, EditInvalid},
		{`{"groups": {"group:a": {"x": 1}}}`, Edit{Op: EditPutNamed, Section: SectionGroups, Name: "group:a"}, EditWrongType},
		{`{"groups": {"group:a": [1]}}`, Edit{Op: EditExtendNamed, Section: SectionGroups, Name: "group:a", Values: []string{"x"}}, EditWrongType},
		{`{}`, Edit{Op: EditPutHost, Name: "x"}, EditInvalid},
		{`{}`, Edit{Op: EditSetOption, Section: SectionACLs, Value: json.RawMessage("1")}, EditInvalid},
		{`{}`, Edit{Op: "format_disk"}, EditInvalid},
	} {
		// None of several edits is made if one is refused.
		text, err := Apply(tc.text, tc.edit)
		if text != "" {
			t.Errorf("%s became %s", tc.text, text)
		}
		wantCode(t, err, tc.code)
	}
	text, err := Apply(sample, Edit{Op: EditRemove, Path: "/acls/0"}, Edit{Op: EditRemove, Path: "/nothing"})
	if text != "" {
		t.Error("half of the edits were made")
	}
	wantCode(t, err, EditNotFound)
}

func TestDraft(t *testing.T) {
	d0 := NewDraft(sample)
	d1, err := d0.Edit(Edit{Op: EditRemove, Path: "/acls/12"})
	if err != nil || !d1.CanUndo() || d0.CanUndo() {
		t.Fatal(err)
	}
	d2, err := d1.Edit(Edit{Op: EditPutNamed, Section: SectionGroups, Name: "group:new"})
	if err != nil {
		t.Fatal(err)
	}
	if d2.Undo().Undo().Text != sample || d2.Undo().Undo().Redo().Redo().Text != d2.Text {
		t.Error("undo and redo do not go back and forward")
	}
	same, err := d2.Edit(Edit{Op: EditRemove, Path: "/acls/99"})
	if err == nil || same.Text != d2.Text || len(same.undo) != 2 {
		t.Error("a refused edit changed the draft")
	}
	if same, _ = d2.Edit(); len(same.undo) != 2 {
		t.Error("no change is a step")
	}
	// Two drafts that come from one do not share their steps.
	a, b := d2.Undo().Replace("a"), d2.Undo().Replace("b")
	if a.Undo().Text != d1.Text || b.Undo().Redo().Text != "b" || a.Undo().Redo().Text != "a" {
		t.Error("drafts share their steps")
	}
	d := d0
	for i := range MaxUndo + 10 {
		d = d.Replace(fmt.Sprint(i))
	}
	if len(d.undo) != MaxUndo {
		t.Errorf("%d steps", len(d.undo))
	}
}

func TestModel(t *testing.T) {
	m := mustParse(t, sample).Model()
	if len(m.Groups) != 3 || len(m.TagOwners) != 11 || len(m.ACLs) != 14 || len(m.SSH) != 3 ||
		len(m.NodeAttrs) != 2 || len(m.Grants) != 1 || len(m.Tests) != 1 || len(m.Sections) != 9 {
		t.Errorf("%+v", m)
	}
	equalLists(t, "members", m.Groups[0].Values, []string{"alice@example.com", "bob@example.com"})
	equalLists(t, "exit nodes", m.AutoApprovers.ExitNode, []string{"tag:exit-node"})
	if dns := m.ACLs[6].Origin; dns.Path != "/acls/6" || dns.Heading != "--- 2. DNS ПРАВИЛА ---" || !dns.Editable() {
		t.Errorf("%+v", dns)
	}
	if app := m.Grants[0].App[0]; app.Name != driveCap || !strings.Contains(app.Source, `"access": "rw"`) {
		t.Errorf("%+v", app)
	}

	m = mustParse(t, `{
  "acls": [
    {"action": "accept", "src": ["*"], "dst": ["*:*"], "users": ["legacy"]},
    {"Action": "accept", "src": "tag:a", "dst": [1]},
    {"action": "accept", "src": ["a"], "src": ["b"], "dst": ["x:1"]}
  ],
  "somethingNew": {"x": 1}
}`).Model()
	for i, want := range [][]Shape{{ShapeLegacy}, {ShapeOddCase, ShapeNotString}, {ShapeDuplicate}} {
		equalLists(t, "issues", m.ACLs[i].Origin.Issues, want)
	}
	equalLists(t, "extra", m.ACLs[0].Origin.Extra, []string{"users"})
	equalLists(t, "src", m.ACLs[1].Src, []string{"tag:a"})
	equalLists(t, "src", m.ACLs[2].Src, []string{"b"})
	if s := m.Sections[1]; s.Key != "somethingNew" || s.Section != "" {
		t.Errorf("%+v", s)
	}
	equalLists(t, "duplicates", mustParse(t, `{"acls": [1], "acls": []}`).Model().DuplicateSections, []string{"acls"})
}

func TestKinds(t *testing.T) {
	hosts := map[string]bool{"nas": true}
	for word, want := range map[string]SelectorKind{
		"*": SelectAny, "autogroup:internet": SelectAutogroup, "group:dev": SelectGroup, "tag:exit-node": SelectTag,
		"alice@example.com": SelectUser, "alice@": SelectUser, "user:*@example.com": SelectUserDomain,
		"nas": SelectHost, "other": SelectUnknown, "100.64.0.1": SelectIP, "fd7a:115c:a1e0::1": SelectIP,
		"[fd7a::1]": SelectIP, "10.0.0.0/8": SelectCIDR, "10.0.0.0/33": SelectUnknown, "10.0.0.1-10.0.0.9": SelectIPRange,
		"ipset:prod": SelectIPSet, "svc:web": SelectService, "group://partner/eng": SelectExternal,
		"localpart:*@example.com": SelectLocalpart, "1.2.3.400": SelectUnknown, "": SelectUnknown,
	} {
		if got := KindOf(word, hosts); got != want {
			t.Errorf("%q is %s, want %s", word, got, want)
		}
	}
	for dst, want := range map[string]HostPorts{
		"*:*": {"*", "*"}, "autogroup:internet:*": {"autogroup:internet", "*"}, "10.0.0.0/8:22,80-90": {"10.0.0.0/8", "22,80-90"},
		"[fd7a::1]:22": {"[fd7a::1]", "22"}, "tag:web": {"tag:web", ""}, "fd7a:115c:a1e0::1": {"fd7a:115c:a1e0::1", ""},
		"tag:web:": {"tag:web:", ""}, ":22": {":22", ""},
	} {
		if got := SplitHostPorts(dst); got != want {
			t.Errorf("%q is %+v", dst, got)
		}
	}
	for entry, want := range map[string][2]string{"tcp:443": {"tcp", "443"}, "*": {"", "*"}, "icmp:*": {"icmp", "*"}, "80-443": {"", "80-443"}} {
		if proto, ports := splitIP(entry); proto != want[0] || ports != want[1] {
			t.Errorf("%q is %q and %q", entry, proto, ports)
		}
	}
}

func TestPortSets(t *testing.T) {
	parsed := func(s string) PortSet {
		set, ok := parsePorts(s)
		if !ok {
			t.Errorf("%q is not ports", s)
		}
		return set
	}
	if got := parsed("90,80-89,22").String(); got != "22,80-90" {
		t.Error(got)
	}
	if got := allPorts().minus(singlePort(53)).String(); got != "0-52,54-65535" {
		t.Error(got)
	}
	if !parsed("*").all() || !parsed("0-65535").all() || len(parsed("1-10").minus(parsed("1-10"))) != 0 {
		t.Error("wrong sets")
	}
	for _, bad := range []string{"", "22-x", "70000", "90-80", "+22", "-1", "22,", "1-2-3", "*,22"} {
		if _, ok := parsePorts(bad); ok {
			t.Errorf("%q is ports", bad)
		}
	}
}

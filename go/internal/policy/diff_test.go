package policy

// Cases of Android's LineDiffTest.kt and PolicyLintTest.kt (c2224f4b), and the
// difference by meaning.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func numbered(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprint(prefix, i+1)
	}
	return out
}

func TestDiffLines(t *testing.T) {
	long := numbered("line ", 3000)
	scattered := slices.Clone(long)
	scattered[10] = "changed"
	scattered = slices.Delete(scattered, 1500, 1501)
	scattered = append(slices.Insert(scattered, 2500, "inserted"), "tail")
	for name, tc := range map[string]struct {
		before, after  []string
		added, removed int
	}{
		"one line":  {[]string{"{", "a", "b", "}"}, []string{"{", "a", "c", "}"}, 1, 1},
		"scattered": {long, scattered, 3, 2},
		"the same":  {[]string{"a"}, []string{"a"}, 0, 0},
		"new":       {nil, []string{"a", "b"}, 2, 0},
		"gone":      {[]string{"a", "b"}, nil, 0, 2},
		"swapped":   {[]string{"a", "b", "c", "a"}, []string{"c", "a", "b", "b"}, 2, 2},
		"too many":  {numbered("o", 1500), numbered("n", 1500), 1500, 1500},
	} {
		var before, after []string
		added, removed := 0, 0
		for _, l := range diffLines(tc.before, tc.after) {
			if l.Kind != LineAdded {
				before = append(before, l.Text)
				if l.Old != len(before) {
					t.Errorf("%s: old line %d is %d", name, len(before), l.Old)
				}
			} else {
				added++
			}
			if l.Kind != LineRemoved {
				after = append(after, l.Text)
				if l.New != len(after) {
					t.Errorf("%s: new line %d is %d", name, len(after), l.New)
				}
			} else {
				removed++
			}
		}
		if !slices.Equal(before, tc.before) || !slices.Equal(after, tc.after) {
			t.Errorf("%s: the lines do not make the two texts", name)
		}
		if added != tc.added || removed != tc.removed {
			t.Errorf("%s: +%d -%d, want +%d -%d", name, added, removed, tc.added, tc.removed)
		}
	}
	old := numbered("l", 20)
	changed := slices.Clone(old)
	changed[9] = "x"
	rows := foldLines(diffLines(old, changed), 2)
	if len(rows) != 8 || rows[0].Skipped != 7 || rows[7].Skipped != 8 {
		t.Errorf("%+v", rows)
	}
}

func TestMerge(t *testing.T) {
	base := numbered("l", 10)
	change := func(i int, s string) []string {
		out := slices.Clone(base)
		out[i] = s
		return out
	}
	join := func(lines []string) string { return strings.Join(lines, "\n") }
	theirs := append(change(7, "theirs"), "their tail")
	got, conflicts := Merge(join(base), join(change(1, "mine")), join(theirs))
	want := slices.Clone(theirs)
	want[1] = "mine"
	if got != join(want) || len(conflicts) > 0 {
		t.Errorf("%v:\n%s", conflicts, got)
	}
	got, conflicts = Merge(join(base), join(change(4, "mine")), join(change(5, "theirs")))
	if got != "" || len(conflicts) != 1 || conflicts[0].First != 5 {
		t.Errorf("%v:\n%s", conflicts, got)
	}
	same := join(change(4, "mine"))
	if got, conflicts = Merge(join(base), same, same); got != same || len(conflicts) > 0 {
		t.Errorf("the same change is a conflict: %v", conflicts)
	}
}

func mustCompare(t *testing.T, before, after string) *Diff {
	t.Helper()
	d, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func riskKinds(risks []Risk) []RiskKind {
	var out []RiskKind
	for _, r := range risks {
		out = append(out, r.Kind)
	}
	return out
}

func hasRisks(t *testing.T, risks []Risk, want ...RiskKind) {
	t.Helper()
	for _, k := range want {
		if !slices.Contains(riskKinds(risks), k) {
			t.Errorf("%s is not in %+v", k, risks)
		}
	}
}

const defaultPolicy = `{
  // Everyone reaches everything.
  "acls": [{"action": "accept", "src": ["*"], "dst": ["*:*"]}],
  "ssh": [{"action": "check", "src": ["autogroup:member"], "dst": ["autogroup:self"], "users": ["autogroup:nonroot", "root"]}],
  "tests": [{"src": "a@example.com", "accept": ["tag:web:443"]}, {"src": "b@example.com", "deny": ["tag:db:5432"]}],
}
`

func TestOldRisksAreNotNew(t *testing.T) {
	if d := mustCompare(t, defaultPolicy, defaultPolicy); !d.Same || d.Wider() || len(d.Changes) > 0 {
		t.Errorf("%+v", d)
	}
	hasRisks(t, mustParse(t, defaultPolicy).Risks(), RiskWildcardSource, RiskWildcardDestination, RiskMemberSource, RiskSSHAsRoot)
	d := mustCompare(t, defaultPolicy, strings.Replace(defaultPolicy, "// Everyone", "// Anyone", 1))
	if !d.Same || d.Wider() || d.Lines.Added != 1 || d.Lines.Removed != 1 {
		t.Errorf("%+v", d)
	}
}

func TestNewRisks(t *testing.T) {
	before := `{"acls": [{"action": "accept", "src": ["group:dev"], "dst": ["tag:web:443"]}]}`
	after := `{"acls": [
  {"action": "accept", "src": ["group:dev"], "dst": ["tag:web:443"]},
  {"action": "accept", "src": ["*"], "dst": ["tag:db:5432"]},
  {"action": "accept", "src": ["autogroup:danger-all"], "dst": ["tag:web:80"]},
]}`
	d := mustCompare(t, before, after)
	equalLists(t, "risks", riskKinds(d.Risks), []RiskKind{RiskWildcardSource, RiskDangerAll})
	if r := d.Risks[0]; r.Line != 3 || r.Path != "/acls/1" || r.Detail != "* → tag:db:5432" {
		t.Errorf("%+v", r)
	}
	// A rule that reaches further is new.
	wider := strings.Replace(after, `["tag:db:5432"]`, `["tag:db:5432", "tag:prod:*"]`, 1)
	equalLists(t, "risks", riskKinds(mustCompare(t, after, wider).Risks), []RiskKind{RiskWildcardSource})
	// Also if only the part that Detail cuts off is new.
	long := strings.Repeat("x", 2*maxText)
	hasRisks(t, mustCompare(t,
		`{"acls": [{"action": "accept", "src": ["*"], "dst": ["`+long+`:1"]}]}`,
		`{"acls": [{"action": "accept", "src": ["*"], "dst": ["`+long+`:2"]}]}`).Risks, RiskWildcardSource)
}

func TestRiskKinds(t *testing.T) {
	const acl = `"acls": [], `
	for what, want := range map[string][]RiskKind{
		`"acls": [{"action": "deny", "src": ["*"], "dst": ["*:*"]}]`:                                            nil,
		acl + `"grants": [{"src": ["*"], "dst": ["*"], "ip": ["*"]}]`:                                           {RiskWildcardSource, RiskWildcardDestination},
		acl + `"grants": [{"src": ["autogroup:member"], "dst": ["autogroup:internet"], "ip": ["*"]}]`:           {RiskMemberSource, RiskInternet},
		acl + `"grants": [{"src": ["autogroup:member"], "dst": ["*"], "app": {"tailscale.com/cap/relay": []}}]`: {RiskRelayBroad},
		acl + `"grants": [{"src": ["group:a"], "dst": ["tag:b"], "app": {"tailscale.com/cap/drive": []}}]`:      {RiskTaildrive},
		acl + `"grants": [{"src": ["group:a"], "dst": ["tag:b"], "app": {"example.com/cap/x": []}}]`:            {RiskApp},
		acl + `"ssh": [{"action": "accept", "src": ["group:a"], "dst": ["*"], "users": ["ubuntu"]}]`:            {RiskSSHWildcard, RiskSSHNoCheck},
		acl + `"ssh": [{"action": "accept", "src": ["group:a"], "dst": ["tag:b"], "users": ["root"]}]`:          {RiskSSHRoot},
		acl + `"ssh": [{"action": "check", "src": ["group:a"], "dst": ["tag:b"], "users": ["root"]}]`:           {RiskSSHAsRoot},
		acl + `"ssh": [{"action": "check", "src": ["group:a"], "dst": ["tag:b"], "users": ["ubuntu"]}]`:         nil,
		acl + `"autoApprovers": {"routes": {"10.0.0.0/8": ["tag:r"]}}`:                                          {RiskApprover, RiskWideRoute},
		acl + `"autoApprovers": {"routes": {"192.168.1.0/24": ["autogroup:member"]}}`:                           {RiskApproverBroad, RiskApprover},
		acl + `"autoApprovers": {"routes": {"::/0": ["tag:e"]}}`:                                                {RiskApprover, RiskWideRoute},
		acl + `"autoApprovers": {"exitNode": ["*"]}`:                                                            {RiskApproverBroad, RiskApprover},
		acl + `"autoApprovers": {"services": {"svc:web": ["tag:w"]}}`:                                           {RiskApprover},
		acl + `"nodeAttrs": [{"target": ["autogroup:member"], "attr": ["funnel"]}]`:                             {RiskFunnelBroad, RiskFunnel},
		acl + `"nodeAttrs": [{"target": ["tag:a"], "attr": ["drive:share", "nextdns:x"]}]`:                      {RiskTaildrive},
		acl + `"tagOwners": {"tag:a": ["group:b"]}`:                                                             {RiskTagOwner},
		acl + `"groups": {"group:a": ["x@y"]}`:                                                                  {RiskGroupMember},
		// Spelled in another way, or written in the old form.
		`"ACLs": [{"Action": "accept", "Users": ["*"], "Ports": ["tag:a:22"]}]`: {RiskWildcardSource},
		acl + `"Grants": [{"SRC": "*", "dst": ["tag:a"], "ip": ["*"]}]`:         {RiskWildcardSource},
		// Without any access rules, Tailscale allows everything.
		`"groups": {}`: {RiskDefaultRules},
	} {
		d := mustCompare(t, `{"acls": []}`, "{"+what+"}")
		got := riskKinds(d.Risks)
		slices.Sort(got)
		slices.Sort(want)
		equalLists(t, what, got, want)
		if len(want) > 0 && !d.Wider() {
			t.Errorf("%s is not wider", what)
		}
		if len(want) > 0 {
			has(t, d.Text(), "WIDER", string(want[0]))
		}
	}
	for route, want := range map[string]bool{"0.0.0.0/0": true, "2001:db8::/32": true, "10.1.0.0/16": false, "x": false} {
		if isWideRoute(route) != want {
			t.Error(route)
		}
	}
}

func TestRemovedTestsAreARisk(t *testing.T) {
	fewer := strings.Replace(defaultPolicy, `, {"src": "b@example.com", "deny": ["tag:db:5432"]}`, "", 1)
	d := mustCompare(t, defaultPolicy, fewer)
	if len(d.Risks) != 1 || d.Risks[0].Kind != RiskTestsRemoved || d.Risks[0].Detail != "2 → 1" {
		t.Errorf("%+v", d.Risks)
	}
	if len(d.Changes) != 1 || d.Changes[0].Kind != Removed || !d.Changes[0].Wider {
		t.Errorf("%+v", d.Changes)
	}
}

func TestChanges(t *testing.T) {
	const start = `{"acls": [{"action": "accept", "src": ["a@b", "c@d"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"], "proto": "tcp"}], `
	for _, tc := range []struct {
		before, after, section, name string
		kind                         ChangeKind
		wider                        bool
	}{
		{`"groups": {"group:a": ["x@y"]}`, `"groups": {"group:a": ["x@y", "z@y"]}`, "groups", "group:a", Changed, true},
		{`"groups": {"group:a": ["x@y", "z@y"]}`, `"groups": {"group:a": ["x@y"]}`, "groups", "group:a", Changed, false},
		{`"groups": {}`, `"groups": {"group:a": []}`, "groups", "group:a", Added, false},
		{`"tests": [{"src": "group:a"}], "groups": {}`, `"tests": [{"src": "group:a"}], "groups": {"group:a": []}`, "groups", "group:a", Added, true},
		{`"tagOwners": {"tag:a": []}`, `"tagOwners": {}`, "tagOwners", "tag:a", Removed, false},
		{`"tagOwners": {}`, `"tagOwners": {"tag:a": []}`, "tagOwners", "tag:a", Added, true},
		{`"hosts": {"h": "100.64.0.1"}`, `"hosts": {"h": "100.64.0.0/24"}`, "hosts", "h", Changed, true},
		{`"ipsets": {"ipset:a": ["add 10.0.0.0/8"]}`, `"ipsets": {"ipset:a": []}`, "ipsets", "ipset:a", Changed, true},
		{`"postures": {"posture:p": ["x"]}`, `"postures": {}`, "postures", "posture:p", Removed, true},
		{`"defaultSrcPosture": ["posture:p"]`, `"x": 1`, "x", "", Added, true},
		{`"autoApprovers": {"routes": {}}`, `"autoApprovers": {"routes": {"10.0.0.0/24": ["tag:a"]}}`, "autoApprovers", "routes: 10.0.0.0/24", Added, true},
		{`"autoApprovers": {"exitNode": ["tag:a"]}`, `"autoApprovers": {"exitNode": ["tag:b"]}`, "autoApprovers", "exitNode", Changed, true},
		{`"disableIPv4": false`, `"disableIPv4": true`, "disableIPv4", "", Changed, false},
		{`"tests": []`, `"tests": [{"src": "a@b", "deny": ["tag:x:22"]}]`, "tests", "", Added, false},
		{`"ssh": []`, `"ssh": [{"action": "check"}]`, "ssh", "", Added, true},
		{`"ssh": [{"action": "check", "src": ["x"]}]`, `"ssh": [{"action": "accept", "src": ["x"]}]`, "ssh", "", Changed, true},
		{`"ssh": [{"action": "accept", "src": ["x"]}]`, `"ssh": [{"action": "check", "src": ["x"]}]`, "ssh", "", Changed, false},
		{`"ssh": [{"action": "check", "src": ["x"], "checkPeriod": "1h"}]`, `"ssh": [{"action": "check", "src": ["x"], "checkPeriod": "9h"}]`, "ssh", "", Changed, true},
		{`"grants": [{"src": ["x"], "via": ["tag:a"]}]`, `"grants": [{"src": ["x"]}]`, "grants", "", Changed, true},
		{`"grants": [{"src": ["x"]}]`, `"grants": [{"src": ["x"], "via": ["tag:a"]}]`, "grants", "", Changed, false},
		{`"grants": [{"src": ["x"], "app": {"a": [1]}}]`, `"grants": [{"src": ["x"], "app": {"a": [2]}}]`, "grants", "", Changed, true},
		{`"grants": [{"src": ["x"], "new": 1}]`, `"grants": [{"src": ["x"]}]`, "grants", "", Changed, true},
		{`"ssh": [{"src": ["x"]}, {"src": ["y"]}]`, `"ssh": [{"src": ["y"]}, {"src": ["x"]}]`, "ssh", "", Reordered, false},
		{`"groups": {"group:a": ["x@y", "z@y"]}`, `"groups": {"group:a": ["z@y", "x@y"]}`, "groups", "", Reordered, false},
		{`"groups": 1`, `"groups": 2`, "groups", "", Changed, true},
	} {
		d := mustCompare(t, start+tc.before+"}", start+tc.after+"}")
		i := slices.IndexFunc(d.Changes, func(c Change) bool {
			return c.Section == tc.section && c.Name == tc.name && c.Kind == tc.kind
		})
		if i < 0 || d.Changes[i].Wider != tc.wider {
			t.Errorf("%s to %s: %+v", tc.before, tc.after, d.Changes)
		}
	}
}

func TestChangedRule(t *testing.T) {
	text := func(rule string) string { return `{"acls": [{"action": "accept", ` + rule + `}]}` }
	before := text(`"src": ["a@b", "c@d"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"], "proto": "tcp"`)
	for rule, wider := range map[string]bool{
		`"src": ["a@b"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"], "proto": "tcp"`:                        false,
		`"src": ["a@b", "c@d", "*"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"], "proto": "tcp"`:            true,
		`"src": ["a@b", "c@d"], "dst": ["tag:x:22,80"], "srcPosture": ["posture:p"], "proto": "tcp"`:              true,
		`"src": ["a@b", "c@d"], "dst": ["tag:x:22"], "proto": "tcp"`:                                              true,
		`"src": ["a@b", "c@d"], "dst": ["tag:x:22"], "srcPosture": ["posture:p", "posture:q"], "proto": "tcp"`:    true,
		`"src": ["a@b", "c@d"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"]`:                                 true,
		`"src": ["a@b", "c@d"], "dst": ["tag:x:22"], "srcPosture": ["posture:p"], "proto": "tcp", "something": 1`: true,
	} {
		d := mustCompare(t, before, text(rule))
		if len(d.Changes) != 1 || d.Changes[0].Kind != Changed || len(d.Changes[0].Fields) != 1 || d.Changes[0].Wider != wider {
			t.Errorf("%s: %+v", rule, d.Changes)
		}
	}
	if d := mustCompare(t, before, text(`"dst": "tag:x:22", "src": ["c@d", "a@b"], "srcPosture": ["posture:p"], "proto": "tcp"`)); len(d.Changes) != 1 || d.Changes[0].Kind != Reordered {
		t.Errorf("another order or form is a change: %+v", d.Changes)
	}
}

func TestUnclearVersions(t *testing.T) {
	d := mustCompare(t, "{broken", `{"acls": []}`)
	if d.BeforeIssue == nil || !d.Wider() || d.Same || len(d.Changes) != 1 {
		t.Errorf("%+v", d)
	}
	if _, err := Compare("{}", "{broken"); err == nil {
		t.Error("a broken text can be compared")
	}
	for _, text := range []string{
		`{"acls": [], "somethingNew": 1}`, `{"acls": [], "acls": []}`, `{"acls": [], "Grants": []}`,
	} {
		if d := mustCompare(t, text, text); len(d.Unclear) == 0 || !d.Wider() {
			t.Errorf("%s is clear: %+v", text, d)
		}
	}
	for what, change := range map[string][2]string{
		"somethingNew": {`"somethingNew": 1`, `"somethingNew": 2`},
		"ipsets":       {`"ipsets": {}`, `"ipsets": {"ipset:a": []}`},
		"nodeAttrs":    {`"nodeAttrs": []`, `"nodeAttrs": [{"target": ["*"], "attr": ["x"]}]`},
		"app":          {`"grants": []`, `"grants": [{"src": ["a@b"], "dst": ["tag:x"], "app": {"y": []}}]`},
	} {
		d := mustCompare(t, `{"acls": [], `+change[0]+"}", `{"acls": [], `+change[1]+"}")
		if !slices.Contains(d.NotEvaluated, what) || !strings.Contains(d.Text(), "Not evaluated: ") {
			t.Errorf("%s is not in %v", what, d.NotEvaluated)
		}
	}
}

func TestTextHasNoControlCharacters(t *testing.T) {
	name := `"group:\u001b[31m\u202e\n` + strings.Repeat("x", 2000) + `"`
	text := mustCompare(t, `{"acls": []}`, `{"acls": [], "groups": {`+name+`: ["\u0007"]}}`).Text()
	if strings.ContainsAny(text, "\x1b\x07\u202e") || len(text) > 4000 {
		t.Errorf("%q", text)
	}
}

package policy

// Cases of Android's SourceEditsTest.kt (c2224f4b), and comments that its
// edits lose.

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func edited(t *testing.T) func(string, error) string {
	return func(text string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
}

func wantCode(t *testing.T, err error, code EditCode) {
	t.Helper()
	var e *EditError
	if !errors.As(err, &e) || e.Code != code {
		t.Errorf("%v, want %s", err, code)
	}
}

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("missing:\n%s\nin:\n%s", p, text)
		}
	}
}

func hasNot(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(text, p) {
			t.Errorf("should not be there:\n%s\nin:\n%s", p, text)
		}
	}
}

// onlyAdds makes sure that an edit only added one piece of text.
func onlyAdds(t *testing.T, before, after string) {
	t.Helper()
	head := 0
	for head < min(len(before), len(after)) && before[head] == after[head] {
		head++
	}
	if len(after) <= len(before) || !strings.HasSuffix(after, before[head:]) {
		t.Errorf("more than one piece changed:\n%s", after)
	}
}

func TestNoChange(t *testing.T) {
	ok := edited(t)
	dst := mustParse(t, sample).Model().ACLs[0].Dst
	for _, after := range []string{
		ok(setValue(sample, "/ssh/0/action", str("accept"))),
		ok(setStrings(sample, "/acls/0/dst", dst, fieldOrder)),
		ok(ensureSection(sample, SectionACLs, value{kind: valueList})),
		ok(moveItem(sample, "/ssh", 1, 1, false)),
		ok(moveItem(sample, "/acls", 6, 6, true)),
		ok(moveItem(sample, "/acls", 3, 3, true)),
		ok(moveItem(ok(moveItem(sample, "/ssh", 0, 2, false)), "/ssh", 2, 0, false)),
	} {
		if after != sample {
			t.Error("something changed")
		}
	}
}

func TestComments(t *testing.T) {
	f := mustParse(t, sample)
	acls := f.section(SectionACLs)
	at := func(i int) comments { return f.commentsOf(acls, i) }
	if c := at(0); c.note != "" || !strings.HasPrefix(c.header, "--- 0. ПРАВИЛА") || !strings.Contains(c.header, "Явный список") {
		t.Errorf("%+v", c)
	}
	if c := at(6); c.note != "" || c.header != "--- 2. DNS ПРАВИЛА ---" {
		t.Errorf("%+v", c)
	}
	if c := at(7); c.note != "" || c.header != "" {
		t.Errorf("%+v", c)
	}
	if at(12).note != "--- 4.1 ACCESS FOR EXTERNAL USER ---" || strings.Count(at(11).note, "\n") != 1 {
		t.Errorf("%+v, %+v", at(12), at(11))
	}
	for section, want := range map[string]string{
		"tests": "Сервер не примет", "derpMap": "Отключение", "groups": "--- 1. ОПРЕДЕЛЕНИЕ ГРУПП",
	} {
		if c := f.commentsOf(f.root, f.root.indexOf(section)); !strings.HasPrefix(c.note, want) {
			t.Errorf("%s: %+v", section, c)
		}
	}
	f = mustParse(t, "{\"acls\": [\n\t// Allow all connections.\n\t{\"action\": \"accept\"},\n]}")
	if c := f.commentsOf(f.section(SectionACLs), 0); c.note != "Allow all connections." {
		t.Errorf("%+v", c)
	}
	f = mustParse(t, "{\n\t\"a\": [\"x\"], // why\n\t\"b\": 1,\n}")
	if a, b := f.commentsOf(f.root, 0), f.commentsOf(f.root, 1); a.trailing != "why" || b.trailing != "" || b.note != "" {
		t.Errorf("%+v, %+v", a, b)
	}
}

func TestSetValue(t *testing.T) {
	ok := edited(t)
	at := strings.Index(sample, `"ssh"`)
	want := sample[:at] + strings.Replace(sample[at:], `"accept"`, `"check"`, 1)
	if ok(setValue(sample, "/ssh/0/action", str("check"))) != want {
		t.Error("more than the value changed")
	}
	has(t, ok(setValue(sample, "/tests/0/src", str(`гость "q"@example.com`))), `"гость \"q\"@example.com"`)
	_, err := setValue(`{"a": [1,`, "/a", str("x"))
	wantCode(t, err, EditUnparsable)
}

func TestInsertIntoLists(t *testing.T) {
	ok := edited(t)
	dns := str("tag:dns:53")
	after := ok(appendItem(sample, "/acls/2/dst", dns, ""))
	onlyAdds(t, sample, after)
	has(t, after, `"dst":    ["tag:master:*", "tag:dns:53"],`)
	has(t, ok(insertItem(sample, "/acls/2/dst", 0, dns, false, "")), `"dst":    ["tag:dns:53", "tag:master:*"],`)

	after = ok(appendItem(sample, "/acls/0/dst", dns, ""))
	onlyAdds(t, sample, after)
	has(t, after, "\t\t\t\t\"autogroup:internet:*\",\n\t\t\t\t\"tag:dns:53\",\n\t\t\t],")
	has(t, ok(insertItem(sample, "/acls/0/dst", 1, dns, false, "")),
		"\"group:prod-admin:*\",\n\t\t\t\t\"tag:dns:53\",\n\t\t\t\t\"group:dev-admin:*\",")

	if got := ok(appendItem(`{"a": []}`, "/a", str("x"), "")); got != `{"a": ["x"]}` {
		t.Error(got)
	}
	got := ok(insertItem(`{"a": ["x", "y"]}`, "/a", 1, str("z"), false, "added */ today"))
	if got != `{"a": ["x", /* added * / today */ "z", "y"]}` {
		t.Error(got)
	}
}

// rule is a small ACL.
func rule(src, dst string) value {
	return object(field{"action", str("accept")}, field{"src", strs([]string{src})}, field{"dst", strs([]string{dst})})
}

func TestNewRuleLooksLikeItsNeighbours(t *testing.T) {
	ok := edited(t)
	after := ok(appendItem(sample, "/acls", rule("group:guest-users", "tag:dns:53"), ""))
	onlyAdds(t, sample, after)
	has(t, after, "\"dst\":    [\"tag:android:*\"],\n\t\t},\n\t\t{\n"+
		"\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"group:guest-users\"],\n\t\t\t\"dst\":    [\"tag:dns:53\"],\n\t\t},\n\t],\n")

	var many []string
	for i := range 12 {
		many = append(many, fmt.Sprintf("tag:service-number-%d:443", i))
	}
	after = ok(appendItem(sample, "/acls", object(field{"src", strs([]string{"*"})}, field{"dst", strs(many)}), ""))
	has(t, after, "\t\t\t\"src\": [\"*\"],\n\t\t\t\"dst\": [\n\t\t\t\t\"tag:service-number-0:443\",\n")

	one := "{\n\t\"acls\": [\n\t\t// Allow all connections.\n\t\t{\"action\": \"accept\", \"src\": [\"*\"], \"dst\": [\"*:*\"]},\n\t],\n}\n"
	has(t, ok(appendItem(one, "/acls", rule("tag:a", "tag:b:22"), "")),
		"[\"*:*\"]},\n\t\t{\"action\": \"accept\", \"src\": [\"tag:a\"], \"dst\": [\"tag:b:22\"]},\n\t],")
	has(t, ok(setStrings(one, "/acls/0/src", []string{"*", "tag:c"}, fieldOrder)), `"src": ["*", "tag:c"], "dst"`)
	has(t, ok(putField(one, "/acls/0", "proto", str("tcp"), fieldOrder)), `"src": ["*"], "proto": "tcp", "dst": ["*:*"]},`)
}

func TestPutField(t *testing.T) {
	ok := edited(t)
	after := ok(putField(sample, "/acls/2", "proto", str("tcp"), fieldOrder))
	onlyAdds(t, sample, after)
	has(t, after, "\"src\":    [\"tag:master\"],\n\t\t\t\"proto\":  \"tcp\",\n\t\t\t\"dst\":    [\"tag:master:*\"],")
}

func TestRemove(t *testing.T) {
	ok := edited(t)
	after := ok(removeAt(sample, "/acls/12", true))
	hasNot(t, after, "4.1 ACCESS FOR EXTERNAL USER", "carol@example.com")
	has(t, after, "// --- 4.2 ГОСТИ-ПОЛЬЗОВАТЕЛИ")
	has(t, ok(removeAt(sample, "/acls/12", false)), "4.1 ACCESS FOR EXTERNAL USER")
	// The heading stays, and is now above the next rule.
	has(t, ok(removeAt(sample, "/acls/6", true)),
		"\t\t// --- 2. DNS ПРАВИЛА ---\n\t\t{\n\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"group:prod-admin\", \"group:dev-admin\"],")

	after = ok(removeAt(sample, "/tests", true))
	hasNot(t, after, "Сервер не примет")
	if !strings.HasSuffix(after, "\t],\n}\n") {
		t.Errorf("the end is %q", after[len(after)-20:])
	}
	has(t, ok(removeAt(sample, "/tagOwners/tag:master", true)),
		"\t\"tagOwners\": {\n\t\t// PRODUCTION\n\t\t\"tag:server\": [\"group:prod-admin\"],\n")
	if after = ok(removeAt(sample, "/derpMap", true)); !strings.HasPrefix(after, "{\n\t// --- 1. ОПРЕДЕЛЕНИЕ ГРУПП") {
		t.Errorf("the start is %q", after[:40])
	}
	has(t, ok(removeAt(sample, "/grants/0", true)), "\t\"grants\": [],\n")

	for i := range mustParse(t, sample).section(SectionACLs).members {
		after := ok(removeAt(sample, PathOf("acls", i), true))
		if n := len(mustParse(t, after).section(SectionACLs).members); n != 13 {
			t.Errorf("%d rules are left without rule %d", n, i)
		}
		hasNot(t, after, "\n\n\n")
	}
	_, err := removeAt(sample, "/acls/99", true)
	wantCode(t, err, EditNotFound)
	_, err = removeAt(sample, "", true)
	wantCode(t, err, EditNotFound)
}

func TestRemoveFromOneLine(t *testing.T) {
	ok := edited(t)
	text := `{"a": ["x", "y", "z"], "b": ["x", "y",], "c": ["only"]}`
	for p, want := range map[Path]string{
		"/a/0": `{"a": ["y", "z"], "b": ["x", "y",], "c": ["only"]}`,
		"/a/1": `{"a": ["x", "z"], "b": ["x", "y",], "c": ["only"]}`,
		"/a/2": `{"a": ["x", "y"], "b": ["x", "y",], "c": ["only"]}`,
		"/b/1": `{"a": ["x", "y", "z"], "b": ["x",], "c": ["only"]}`,
		"/c/0": `{"a": ["x", "y", "z"], "b": ["x", "y",], "c": []}`,
		"/c":   `{"a": ["x", "y", "z"], "b": ["x", "y",]}`,
	} {
		if got := ok(removeAt(text, p, true)); got != want {
			t.Errorf("%s: %s", p, got)
		}
	}
	text = "{\n\t\"tests\": [\n\t\t// keep me\n\t\t{\"src\": \"a@b\"},\n\t],\n}\n"
	if got := ok(removeAt(text, "/tests/0", false)); got != "{\n\t\"tests\": [\n\t\t// keep me\n\t],\n}\n" {
		t.Error(got)
	}
}

// Android's edits lose these comments.
func TestCommentsOfOthersStay(t *testing.T) {
	ok := edited(t)
	for _, tc := range []struct {
		text string
		p    Path
	}{
		{`{"a": ["x", /* about y */ "y"]}`, "/a/0"},
		{"{\"a\": [\"x\", // about x\n\"y\"]}", "/a/1"},
		{"{\"a\": [\"x\" /* about x */, \"y\"]}", "/a/1"},
		{"{\"a\": [ /* about\n all */ \"x\",\n \"y\",\n]}", "/a/0"},
	} {
		after := ok(removeAt(tc.text, tc.p, true))
		has(t, after, "about")
		if n := len(mustParse(t, after).at("/a").members); n != 1 {
			t.Errorf("%d items are left:\n%s", n, after)
		}
	}
	after := ok(moveItem("{\"a\": [\n\t\"x\" /* why */, // because\n\t\"y\",\n]}", "/a", 0, 1, false))
	has(t, after, "\"x\" /* why */", "// because")
	if f := mustParse(t, after); f.at("/a/0").text != "y" || f.at("/a/1").text != "x" {
		t.Error(after)
	}
}

// Here, the line where a new member would go starts inside a comment.
func TestNothingIsWrittenIntoAComment(t *testing.T) {
	ok := edited(t)
	for _, text := range []string{
		"{\"a\": [ /* all\n of them */ \"x\",\n\t\"y\",\n]}",
		"{\"a\": [\n\t\"w\", /* all\n of them */ \"x\",\n\t\"y\",\n]}",
		"{\"a\": [\n\t/* all\n of them */ \"x\",\n\t\"y\",\n]}",
	} {
		before := len(mustParse(t, text).at("/a").members)
		for i := range before + 1 {
			for _, under := range []bool{false, true} {
				after := ok(insertItem(text, "/a", i, str("new"), under, "note"))
				f := mustParse(t, after)
				if n := f.at("/a").members; len(n) != before+1 || n[i].value.text != "new" {
					t.Errorf("place %d, under %v:\n%s", i, under, after)
				}
				has(t, after, "/* all\n of them */", "note")
			}
		}
	}
}

func TestJSONStaysJSON(t *testing.T) {
	ok := edited(t)
	text := "{\n  \"groups\": {\n    \"group:a\": [\"x@example.com\"]\n  },\n  \"acls\": [\n    {\n" +
		"      \"action\": \"accept\",\n      \"src\": [\"group:a\"],\n      \"dst\": [\"*:*\"]\n    }\n  ]\n}"
	if st := mustParse(t, text).style(); st.indent != "  " || st.trailingCommas || st.align {
		t.Errorf("%+v", st)
	}
	after := ok(appendItem(text, "/acls", rule("x@example.com", "tag:y:22"), ""))
	want := strings.TrimSuffix(text, "\n  ]\n}") + ",\n    {\n      \"action\": \"accept\",\n" +
		"      \"src\": [\"x@example.com\"],\n      \"dst\": [\"tag:y:22\"]\n    }\n  ]\n}"
	if after != want {
		t.Error(after)
	}
	// The comma that the rule before it got goes again, too.
	if back := ok(removeAt(after, "/acls/1", true)); back != text {
		t.Error(back)
	}
}

func TestEmptyAndMissingSections(t *testing.T) {
	ok := edited(t)
	text := "{\n\t\"groups\": {},\n\t\"tests\": [],\n}\n"
	if got := ok(putField(text, "/groups", "group:a", strs([]string{"x@y"}), nil)); got !=
		"{\n\t\"groups\": {\n\t\t\"group:a\": [\"x@y\"],\n\t},\n\t\"tests\": [],\n}\n" {
		t.Error(got)
	}
	after := ok(ensureSection(sample, SectionHosts, object()))
	onlyAdds(t, sample, after)
	has(t, after, "\t},\n\n\t\"hosts\": {},\n\n\t\"tagOwners\": {")
	has(t, ok(ensureSection(sample, SectionSSHTests, value{kind: valueList})), "\t],\n\n\t\"sshTests\": [],\n}")
	if got := ok(ensureSection("{}", SectionACLs, value{kind: valueList})); got != "{\n\t\"acls\": [],\n}" {
		t.Error(got)
	}
}

func TestMove(t *testing.T) {
	ok := edited(t)
	has(t, ok(moveItem(sample, "/acls", 12, 0, false)),
		"\t\"acls\": [\n\t\t// --- 4.1 ACCESS FOR EXTERNAL USER ---\n\t\t{\n\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"carol@example.com\"],",
		"\t\t},\n\t\t// --- 0. ПРАВИЛА ДЛЯ АДМИНИСТРАТОРОВ")
	has(t, ok(moveItem(sample, "/acls", 12, 0, true)),
		"\t\t// устройства админов не видны гостевым устройствам.\n\t\t// --- 4.1 ACCESS FOR EXTERNAL USER ---\n")

	// Past the heading and back.
	moved := "\t\t{\n\t\t\t\"action\": \"accept\",\n\t\t\t\"src\":    [\"tag:master\", \"tag:server\"],\n" +
		"\t\t\t\"dst\":    [\"tag:exit-node:*\", \"autogroup:internet:*\"],\n\t\t},\n"
	heading := "\n\t\t// --- 2. DNS ПРАВИЛА ---\n"
	has(t, sample, moved+heading)
	after := ok(moveItem(sample, "/acls", 5, 5, true))
	if after != strings.Replace(sample, moved+heading, heading+moved, 1) {
		t.Error("more than the two changed places")
	}
	if ok(moveItem(after, "/acls", 5, 5, false)) != sample {
		t.Error("it did not go back")
	}

	// Each rule to each place.
	var want []string
	list := mustParse(t, sample).section(SectionSSH)
	for i := range list.members {
		want = append(want, meaning(list.members[i].value))
	}
	for from := range want {
		for to := range want {
			for _, under := range []bool{false, true} {
				f := mustParse(t, ok(moveItem(sample, "/ssh", from, to, under)))
				if got := meaning(f.at(PathOf("ssh", to))); got != want[from] {
					t.Errorf("%d to %d is not there", from, to)
				}
				if n := len(f.section(SectionSSH).members); n != len(want) {
					t.Errorf("%d rules", n)
				}
			}
		}
	}
	if got := ok(moveItem(`{"a": ["x", "y", "z"]}`, "/a", 0, 2, false)); got != `{"a": ["y", "z", "x"]}` {
		t.Error(got)
	}
}

func TestSetComment(t *testing.T) {
	ok := edited(t)
	added := ok(setComment(sample, "/acls/7", "Admins reach the DNS panel"))
	has(t, added, "\t\t},\n\t\t// Admins reach the DNS panel\n\t\t{\n")
	if ok(setComment(added, "/acls/7", "")) != sample {
		t.Error("removing the comment left something")
	}
	replaced := ok(setComment(sample, "/acls/11", "Guests: internet only"))
	has(t, replaced, "\t\t},\n\t\t// Guests: internet only\n\t\t{")
	hasNot(t, replaced, "К самим нодам")
	if ok(setComment(sample, "/acls/11", mustParse(t, sample).Model().ACLs[11].Origin.Note)) != sample {
		t.Error("the same comment changed the text")
	}
	has(t, ok(setComment(sample, "/acls/6", "--- 2. DNS ---")), "\n\n\t\t// --- 2. DNS ---\n\t\t{")
	_, err := setComment(sample, "/acls/2/src/0", "x")
	wantCode(t, err, EditSharedLine)
	// None of these ends the comment or the line.
	mustParse(t, ok(setComment(sample, "/acls/7", "a\rb\u2028c\r\n*/ \"d\": 1")))
}

func TestRenameKey(t *testing.T) {
	ok := edited(t)
	has(t, ok(renameKey(sample, "/tagOwners/tag:lab", "tag:research")), "\t\t\"tag:research\":      [\"group:dev-admin\"],\n")
	has(t, ok(renameKey(sample, "/tagOwners/tag:lab", "tag:a-very-long-tag-name")), "\t\t\"tag:a-very-long-tag-name\": [\"group:dev-admin\"],\n")
	_, err := renameKey(sample, "/tagOwners/tag:lab", "tag:dns")
	wantCode(t, err, EditTaken)
}

func TestSetStrings(t *testing.T) {
	ok := edited(t)
	text := "{\n\t\"dst\": [\n\t\t\"a:22\", // the old box\n\t\t\"b:22\",\n\t\t// c is going away\n\t\t\"c:22\",\n\t],\n}\n"
	if got := ok(setStrings(text, "/dst", []string{"a:22", "new:443", "b:22"}, nil)); got !=
		"{\n\t\"dst\": [\n\t\t\"a:22\", // the old box\n\t\t\"new:443\",\n\t\t\"b:22\",\n\t],\n}\n" {
		t.Error(got)
	}
	has(t, ok(setStrings(sample, "/acls/2/srcPosture", []string{"posture:latest"}, fieldOrder)),
		"\"src\":    [\"tag:master\"],\n\t\t\t\"srcPosture\": [\"posture:latest\"],\n\t\t\t\"dst\":")
	items := []string{"tag:master:*"}
	for i := range 10 {
		items = append(items, fmt.Sprintf("tag:another-long-name-%d:*", i))
	}
	after := ok(setStrings(sample, "/acls/2/dst", items, fieldOrder))
	has(t, after, "\t\t\t\"dst\":    [\n\t\t\t\t\"tag:master:*\",\n\t\t\t\t\"tag:another-long-name-0:*\",\n")
	equalLists(t, "dst", mustParse(t, after).Model().ACLs[2].Dst, items)

	for _, want := range [][]string{{}, {"a"}, {"c", "b", "a"}, {"b", "x", "b"}, {"a", "b", "c", "d"}} {
		after := ok(setStrings(`{"l": ["a", "b", "c"]}`, "/l", want, nil))
		equalLists(t, "list", texts(mustParse(t, after).at("/l"), &Origin{}), want)
	}
}

func TestEveryListTakesAnItem(t *testing.T) {
	ok := edited(t)
	f := mustParse(t, sample)
	n := 0
	var visit func(v *node, p Path)
	visit = func(v *node, p Path) {
		var o Origin
		if list := texts(v, &o); v.kind == kindList && o.Editable() {
			n++
			after := ok(appendItem(sample, p, str("x@example.com"), ""))
			onlyAdds(t, sample, after)
			equalLists(t, string(p), texts(mustParse(t, after).at(p), &o), append(list, "x@example.com"))
			return
		}
		for i := range v.members {
			if v.kind == kindObject {
				visit(v.members[i].value, p.join(v.members[i].key))
			} else {
				visit(v.members[i].value, p.index(i))
			}
		}
	}
	visit(f.root, "")
	if n < 30 {
		t.Errorf("only %d lists", n)
	}
}

func TestLineEndings(t *testing.T) {
	ok := edited(t)
	add := func(s string) (string, error) { return appendItem(s, "/acls/0/dst", str("tag:new:22"), "") }
	windows := strings.ReplaceAll(sample, "\n", "\r\n")
	after := ok(keepLineEndings(windows, add))
	has(t, after, "\t\t\t\t\"tag:new:22\",\r\n")
	if strings.Contains(strings.ReplaceAll(after, "\r\n", ""), "\n") {
		t.Error("there is a lone \\n")
	}
	onlyAdds(t, windows, after)
	// In a file with both, the rest stays as it is.
	mixed := strings.Replace(windows, "\r\n", "\n", 3)
	onlyAdds(t, mixed, ok(keepLineEndings(mixed, add)))
}

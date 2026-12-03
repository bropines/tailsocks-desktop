package policy

// Cases of Android's HuJsonTest.kt (c2224f4b), limits, and damaged input.

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
	"testing"
)

// sample is a real-world policy with other names, also used in Android's
// tests.
//
//go:embed testdata/sample.hujson
var sample string

func mustParse(t *testing.T, text string) *File {
	t.Helper()
	f, err := Parse(text)
	if err != nil {
		t.Fatalf("%v in:\n%s", err, text)
	}
	return f
}

// equalLists treats nil and empty lists alike.
func equalLists[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", what, got, want)
	}
}

func TestParseIssues(t *testing.T) {
	for _, tc := range []struct {
		text                    string
		kind                    IssueKind
		line, column, otherLine int
	}{
		{"{\n  \"a\": \"x\n}", IssueUnterminatedString, 2, 8, 0},
		{"{\n  \"a\": 1 /* oops\n}", IssueUnterminatedComment, 2, 10, 0},
		{"{\n  \"a\": [1, 2\n}", IssueMismatched, 3, 1, 2},
		{"{\n \"a\": {\n", IssueUnclosed, 2, 7, 0},
		{"{\"a\": 1}\n}", IssueUnexpected, 2, 1, 0},
		{"{\n\"a\" 1}", IssueMissingColon, 2, 5, 0},
		{"{\"a\": 1\n \"b\": 2}", IssueMissingComma, 2, 2, 0},
		{"{\"a\": [1 2]}", IssueMissingComma, 1, 10, 0},
		{"[1, 2]", IssueNotAnObject, 1, 1, 0},
		{"  // nothing\n", IssueEmpty, 1, 1, 0},
		{"", IssueEmpty, 1, 1, 0},
		{"{\"a\": tru}", IssueUnexpected, 1, 7, 0},
		{"{\"a\": 01}", IssueUnexpected, 1, 7, 0},
		{"{\"a\": \"\xff\"}", IssueEncoding, 1, 8, 0},
		{"{} // the end", IssueCommentNewline, 1, 4, 0},
		// A column is a character, also if it has more than one byte.
		{"{\"имя\" 1}", IssueMissingColon, 1, 8, 0},
	} {
		_, err := Parse(tc.text)
		var issue *Issue
		if !errors.As(err, &issue) {
			t.Errorf("%q: %v", tc.text, err)
			continue
		}
		if issue.Kind != tc.kind || issue.Line != tc.line || issue.Column != tc.column || issue.OtherLine != tc.otherLine {
			t.Errorf("%q: %+v, want %+v", tc.text, *issue, tc)
		}
	}
	if _, err := Parse(`{"a": tru}`); err == nil || !strings.Contains(err.Error(), "(tru)") {
		t.Errorf("the error does not name what it found: %v", err)
	}
}

func TestParseLimits(t *testing.T) {
	nested := func(n int) string {
		return `{"a":` + strings.Repeat("[", n-1) + strings.Repeat("]", n-1) + "}"
	}
	mustParse(t, nested(MaxDepth))
	for _, tc := range []struct {
		text string
		kind IssueKind
	}{
		{nested(MaxDepth + 1), IssueTooDeep},
		// This would overflow the stack if hujson saw it.
		{strings.Repeat("[", MaxSize), IssueTooDeep},
		{`{"a": "` + strings.Repeat("x", MaxSize) + `"}`, IssueTooLarge},
		{`{"a": [` + strings.Repeat("1,", MaxValues+1) + `]}`, IssueTooManyValues},
	} {
		_, issue := parse(tc.text)
		if issue == nil || issue.Kind != tc.kind {
			t.Errorf("%v, want %s", issue, tc.kind)
		}
	}
}

func TestMeaning(t *testing.T) {
	same := func(a, b string) bool { return mustParse(t, a).Meaning() == mustParse(t, b).Meaning() }
	if !same("{\n // c\n \"b\": [1, 2,],\n \"a\": {\"x\": 1.50},\n}", `{"a":{"x":1.5},"b":[1,2]}`) {
		t.Error("layout, comments, order of keys or the spelling of a number counts")
	}
	if same(`{"b":[1,2]}`, `{"b":[2,1]}`) {
		t.Error("the order of a list does not count")
	}
	if !same(`{"a": 1, "a": 2}`, `{"a": 2}`) {
		t.Error("the last one of two keys does not count")
	}
	if same(`{"a": "1"}`, `{"a": 1}`) || same(`{"a": null}`, `{}`) {
		t.Error("different values mean the same")
	}
	for _, tc := range [][2]string{
		{"1.50", "15e-1"}, {"100", "1e2"}, {"-0", "0"}, {"0.0e9", "0"}, {"1E+2", "1e2"}, {"0.010", "1e-2"},
	} {
		if got, want := number(tc[0]), number(tc[1]); got != want {
			t.Errorf("%s is %s, but %s is %s", tc[0], got, tc[1], want)
		}
	}
	if number("9007199254740993") == number("9007199254740992") || number("-1") == number("1") {
		t.Error("numbers are rounded, or lose their sign")
	}
}

func TestEscapesAndLines(t *testing.T) {
	f := mustParse(t, "{\n  \"a\\\"b\": \"x\\u0041\\n\",\n  \"list\": [\n    \"y\",\n  ],\n}")
	if got := f.at(PathOf(`a"b`)); got == nil || got.text != "xA\n" {
		t.Errorf("%+v", got)
	}
	if got := f.Line("/list/0"); got != 4 {
		t.Errorf("line %d", got)
	}
	if got := f.Line("/nothing"); got != 0 {
		t.Errorf("line %d of nothing", got)
	}
	if f.at("/list/00") != nil || f.at("list") != nil || f.at("/list/1") != nil || f.at("/list/-1") != nil {
		t.Error("a wrong path finds something")
	}
}

func TestPath(t *testing.T) {
	p := PathOf(SectionAutoApprovers, "routes", "10.0.0.0/8", "a~b", 3)
	if p != "/autoApprovers/routes/10.0.0.0~18/a~0b/3" {
		t.Error(p)
	}
	steps, ok := p.steps()
	if !ok {
		t.Fatal("not a path")
	}
	equalLists(t, "steps", steps, []string{"autoApprovers", "routes", "10.0.0.0/8", "a~b", "3"})
}

func TestTextStaysAsItIs(t *testing.T) {
	f := mustParse(t, sample)
	if f.Text() != sample {
		t.Error("the text changed")
	}
	// Each value has exactly its own bytes, and each comma is one.
	var visit func(n *node)
	visit = func(n *node) {
		v, err := parseValue(sample[n.start:n.end])
		if err != nil {
			t.Fatal(err)
		}
		again, _, issue := parseAny(v.source())
		if issue != nil || meaning(again) != meaning(n) {
			t.Errorf("%s", sample[n.start:n.end])
		}
		for i := range n.members {
			m := &n.members[i]
			if m.comma >= 0 && sample[m.comma] != ',' {
				t.Errorf("no comma at %d", m.comma)
			}
			if m.comma < 0 && i < len(n.members)-1 {
				t.Errorf("member %d has no comma", i)
			}
			visit(m.value)
		}
	}
	visit(f.root)
}

func TestClip(t *testing.T) {
	if got := clip("a\nb\x1b[31m\u202ec", 100); got != "a b [31m c" {
		t.Errorf("%q", got)
	}
	if got := clip("привет", 3); got != "при…" {
		t.Errorf("%q", got)
	}
}

// FuzzPolicy runs its seeds as a normal test. To look for more:
//
//	go test -run '^$' -fuzz FuzzPolicy -fuzztime 2m ./internal/policy
func FuzzPolicy(f *testing.F) {
	for _, seed := range []string{
		sample, "", "{", "}", "{}", "[]", `"`, "/*", "//", "{} //", `{"a":}`, `{"a":]`, `{,}`, "\xff", "\ufeff{}",
		`{"a": "\`, `{"a": "\ud800"}`, `{"acls": null, "acls": {}}`, `{"ACLs": [1, [], {"src": 1}]}`,
		`{"acls": [{"action": "accept", "src": ["*"], "dst": [":", "::", "*:", ":*", "a:99999"]}]}`,
		`{"hosts": {"x": "y", "x": 1}, "groups": {"group:a": ["group:a"]}, "grants": [{"src": "", "dst": "x", "ip": ":"}]}`,
		`{"ssh": [{"users": [""], "src": ["autogroup:self"], "dst": ["autogroup:self"]}]}`,
		"{ /* a\n b */ \"acls\": [], /* c\n d */ \"ssh\": [] // e\n}", "{\r\n\"a\": [\r\n1,\n2]}\r\n",
		strings.Repeat("[", 100),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		file, err := Parse(text)
		if err != nil {
			var issue *Issue
			if !errors.As(err, &issue) || issue.Line < 1 || issue.Column < 1 {
				t.Fatalf("%#v", err)
			}
			return
		}
		file.Lint(&Tailnet{Headscale: true, Devices: []Device{}})
		file.Locate("line 1: tag:x")
		file.Covers([]string{"*", "x"}, nil, "")
		CheckLockout(LockoutRequest{Before: text, After: "{}", Device: Device{User: "a@b", Addresses: []string{"100.64.0.1"}}})
		Export(Map{Policy: text}, ExportOptions{Policy: true, Groups: true, Comments: true}, testTime)
		if d, err := Compare(text, text); err != nil || !d.Same || len(d.Changes) > 0 || len(d.Risks) > 0 {
			t.Fatalf("a policy differs from itself: %+v, %v", d, err)
		}
		// An edit either fails or leaves a policy. What it adds can be
		// removed again, and nothing else changes.
		after, err := Apply(text, Edit{Op: EditAddRule, Section: SectionTests, Comment: "x */ y\u2028z", Fields: []RuleField{{Key: "src", Value: []byte(`"fuzz"`)}}})
		if err != nil {
			return
		}
		g, err := Parse(after)
		if err != nil {
			t.Fatalf("%v\n%s", err, after)
		}
		list := g.section(SectionTests)
		last := len(list.members) - 1
		if v := list.members[last].value; v.field("src") == nil || v.field("src").text != "fuzz" {
			t.Fatalf("the rule is not there:\n%s", after)
		}
		if n := strings.Count(after, "fuzz"); n != strings.Count(text, "fuzz")+1 {
			t.Fatalf("%d times", n)
		}
		back, err := Apply(after, Edit{Op: EditRemove, Path: PathOf(SectionTests, last)})
		if err != nil {
			t.Fatalf("%v\n%s", err, after)
		}
		h := mustParse(t, back)
		if file.section(SectionTests) == nil {
			if back, err = Apply(back, Edit{Op: EditRemove, Path: PathOf(SectionTests)}); err != nil {
				t.Fatal(err)
			}
			h = mustParse(t, back)
		}
		if h.Meaning() != file.Meaning() {
			t.Fatalf("before:\n%s\nafter:\n%s", text, back)
		}
	})
}

package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		args        []string
		least, most int
		want        []string // nil is wrong usage
		yes         bool
		root        string
	}{
		{[]string{"a", "b"}, 1, 2, []string{"a", "b"}, false, "before"},
		{[]string{"a"}, 0, 2, []string{"a", ""}, false, "before"},
		{nil, 0, 1, []string{""}, false, "before"},
		{[]string{"a", "--yes", "b", "--root", "r"}, 0, 2, []string{"a", "b"}, true, "r"},
		{[]string{"--root=r", "a", "-yes"}, 0, 2, []string{"a", ""}, true, "r"},
		{[]string{"a", "--", "--yes", "b"}, 0, 3, []string{"a", "--yes", "b"}, false, "before"},
		{[]string{"--yes", "--", "--", "-b"}, 0, 2, []string{"--", "-b"}, true, "before"},
		{nil, 1, 1, nil, false, ""},
		{[]string{"a", "b"}, 0, 1, nil, false, ""},
		{[]string{"a", ""}, 0, 2, nil, false, ""},
		{[]string{"a", "--no-such"}, 0, 2, nil, false, ""},
		{[]string{"--root"}, 0, 2, nil, false, ""},
	} {
		a := &app{}
		a.opt.Root = "before"
		fs := a.flags()
		yes := fs.Bool("yes", false, "")
		got, err := parse(fs, tt.args, tt.least, tt.most)
		if tt.want == nil {
			var usage usageError
			if !errors.As(err, &usage) {
				t.Errorf("%q: got %q, %v, want wrong usage", tt.args, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tt.want) || *yes != tt.yes || a.opt.Root != tt.root {
			t.Errorf("%q: got %q, yes %v, root %q, %v", tt.args, got, *yes, a.opt.Root, err)
		}
	}
}

// check compares an ID and an error: "" wants none, others must be in it.
func check(t *testing.T, name, id, wantID string, err error, wantErr ...string) {
	t.Helper()
	if err == nil && len(wantErr) > 0 || err != nil && len(wantErr) == 0 {
		t.Errorf("%q: the error is %v, want %q", name, err, wantErr)
		return
	}
	for _, w := range wantErr {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%q: the error is %v, want %q in it", name, err, w)
		}
	}
	if err == nil && id != wantID {
		t.Errorf("%q: found %q, want %q", name, id, wantID)
	}
}

func TestFindAccount(t *testing.T) {
	one := protocol.Account{ID: "id1", Name: "home"}
	list := []protocol.Account{one, {ID: "id2", Name: "work"}, {ID: "id3", Name: "work"}, {ID: "id4", Name: "id1"}}
	find := func(list []protocol.Account, name, id string, errs ...string) {
		t.Helper()
		a, err := findAccount(list, name)
		check(t, name, a.ID, id, err, errs...)
	}
	find(list, "home", "id1")
	find(list, "id3", "id3")
	find(list, "id1", "id1") // an ID always means that account
	find(list, "Home", "", "no account")
	find(list, "hom", "", "no account")
	find(list, "work", "", "more than one", "id2", "id3")
	find(list, "", "", "name one", "id1", "id2", "id3", "id4")
	find(list[:1], "", "id1")
	find(list[:1], "work", "", "no account")
	find(nil, "", "", "accounts add")
	find(nil, "home", "", "accounts add")
}

func TestFindExitNode(t *testing.T) {
	node := func(id, name string, exit bool) protocol.Node {
		return protocol.Node{ID: id, Name: name, ExitNodeOption: exit}
	}
	list := []protocol.Node{
		node("n1", "berlin.a.ts.net", true),
		node("n2", "Paris.a.ts.net", true), node("n3", "paris.b.ts.net", true),
		node("n4", "laptop.a.ts.net", false),
		node("n5", "rome", true), node("n6", "rome.a.ts.net", true),
		node("n7", "oslo.a.ts.net", false), node("n8", "oslo.b.ts.net", true),
		node("n9", "n1", true),
	}
	for _, tt := range []struct {
		name, id string
		errs     []string
	}{
		{"n1", "n1", nil}, // an ID always means that node
		{"berlin", "n1", nil},
		{"BERLIN.a.ts.net.", "n1", nil},
		{"berlin.a", "", []string{"no exit node"}},
		{"n3", "n3", nil},
		{"paris", "", []string{"more than one", "n2", "n3"}},
		{"paris.a.ts.net", "n2", nil},
		{"rome", "", []string{"more than one", "n5", "n6"}},
		{"rome.a.ts.net", "n6", nil},
		{"laptop", "", []string{"not offered"}},
		{"n4", "", []string{"not offered"}},
		{"oslo", "n8", nil},
		{"madrid", "", []string{"no exit node"}},
	} {
		n, err := findExitNode(list, tt.name)
		check(t, tt.name, n.ID, tt.id, err, tt.errs...)
	}
}

// All control characters, changes of direction, and a character above U+FFFF
// that cannot be printed.
const evil = "a\x1b[31m\n\t\r\x7f\u0085\u009b‮⁦\U000e0001é日\""

func printable(t *testing.T, text string) {
	t.Helper()
	for _, r := range "\x1b\r\t\x7f\u0085\u009b‮⁦\U000e0001" {
		if strings.ContainsRune(text, r) {
			t.Errorf("%U is in %q", r, text)
		}
	}
}

func TestClean(t *testing.T) {
	if got, want := clean(evil), "a?[31m?????????é日\""; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	in := protocol.Snapshot{Seq: 7, Accounts: []protocol.Account{{
		ID: "id", Name: evil, User: evil, Process: protocol.ProcessRunning, State: evil, Problem: evil,
		LoginURL: evil, SocksAddr: evil, HTTPAddr: evil, ExitNode: "n",
		Peers: []protocol.Node{{ID: "n", Name: evil, OS: evil}},
	}}}
	text := statusText(in)
	printable(t, text)
	if n := strings.Count(text, "\n"); n != 4 {
		t.Errorf("a name made new lines: %q", text)
	}
	for _, indent := range []bool{true, false} {
		text, err := jsonText(in, indent)
		if err != nil {
			t.Fatal(err)
		}
		printable(t, text)
		if !indent && strings.Count(text, "\n") != 1 {
			t.Errorf("more than one line: %q", text)
		}
		var out protocol.Snapshot
		if err := json.Unmarshal([]byte(text), &out); err != nil || !reflect.DeepEqual(in, out) {
			t.Errorf("the JSON means something else: %v\n%+v\n%+v", err, in, out)
		}
	}
}

func TestStatusText(t *testing.T) {
	node := protocol.Node{ID: "n1", Name: "berlin", Online: true}
	text := statusText(protocol.Snapshot{Accounts: []protocol.Account{
		{
			ID: "id1", Name: "a long name", Process: protocol.ProcessRunning, State: "Running", User: "me@x", ExitNode: "n1",
			Self: &protocol.Node{IPs: []string{"100.64.0.1", "fd7a::1"}}, Peers: []protocol.Node{node},
			SocksAddr: "127.0.0.1:1", HTTPAddr: "127.0.0.1:2",
		},
		{ID: "id2", Name: "b", Process: protocol.ProcessWaiting, Problem: "busy", SocksAddr: "127.0.0.1:3", HTTPAddr: "127.0.0.1:4"},
	}})
	want := `
NAME         ID   STATE       USER  ADDRESS     EXIT NODE  SOCKS5       HTTP
a long name  id1  connected   me@x  100.64.0.1  berlin     127.0.0.1:1  127.0.0.1:2
b            id2  restarting  -     -           -          127.0.0.1:3  127.0.0.1:4
id2: problem: busy
`
	if text != want[1:] {
		t.Errorf("got:\n%s", text)
	}
	for want, a := range map[string]protocol.Account{
		"":                 {Self: &node, State: "Running"},
		"berlin (offline)": {ExitNode: "n1", Peers: []protocol.Node{{ID: "n1", Name: "berlin"}}},
		"n2 (missing)":     {ExitNode: "n2", Self: &node, State: "Running", Peers: []protocol.Node{node}},
		"n2":               {ExitNode: "n2"}, // nothing is known about it
	} {
		if got := exitNodeText(a); got != want {
			t.Errorf("the exit node is shown as %q, want %q", got, want)
		}
	}
}

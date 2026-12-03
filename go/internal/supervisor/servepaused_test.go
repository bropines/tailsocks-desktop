package supervisor

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (f *fakeServe) paused(t *testing.T) []protocol.PausedServe {
	t.Helper()
	e := f.i.Exposure(t.Context())
	if e.Serve == nil || e.Serve.PausedProblem != "" {
		t.Fatalf("what is paused is not known: %+v", e)
	}
	return e.Serve.Paused
}

func TestServePause(t *testing.T) {
	f := newFakeServe(t, serveMany)
	before := decodeServe(t, serveMany)
	first := protocol.ServeChange{Action: protocol.ServePause, Port: 443, Host: servePC, Path: "/"}
	if p := f.change(t, first); len(p.Risks) != 0 || len(p.Opens) != 0 || len(p.Closes) != 1 {
		t.Errorf("pausing opens nothing: %+v", p)
	}
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 5432})
	for _, e := range f.entries(t) {
		if e.Port == 5432 || e.Address == "https://pc.example.ts.net/" {
			t.Errorf("it is still shared: %+v", e)
		}
	}

	// A new layer knows them, and shares none of them.
	fresh, err := New(f.i.cfg, account.Account{ID: f.i.acc.ID})
	if err != nil {
		t.Fatal(err)
	}
	fresh.lc.Dial = f.i.lc.Dial
	fresh.view.Process, fresh.view.State, fresh.view.PID = protocol.ProcessRunning, "Running", 1
	f.i = fresh
	writes := f.writes
	all := f.paused(t)
	if len(all) != 2 || all[0].ID == all[1].ID || f.writes != writes {
		t.Fatalf("after a restart, %d writes: %+v", f.writes-writes, all)
	}
	web, tcp := all[0], all[1]
	if web.Entry.Address != "https://pc.example.ts.net/" || web.Entry.Internet || web.Entry.Target != "http://127.0.0.1:3000" {
		t.Errorf("the first one: %+v", web)
	}
	if tcp.Entry.ProxyProtocol != 2 || tcp.Entry.Target != "db.lan:5432" {
		t.Errorf("the other one: %+v", tcp)
	}

	// It comes back with the questions of a new one, and exactly as it was.
	resume := protocol.ServeChange{Action: protocol.ServeResume, Paused: tcp.ID}
	if p := f.change(t, resume); !slices.Equal(p.Risks, []string{protocol.ServeRiskTailnet, protocol.ServeRiskElsewhere}) {
		t.Errorf("resuming: %+v", p)
	}
	resume.Paused = web.ID
	if p := f.change(t, resume); !slices.Contains(p.Risks, protocol.ServeRiskInternet) {
		t.Errorf("its port is still on the internet: %+v", p)
	}
	if a, b := jsonOf(t, before), jsonOf(t, decodeServe(t, f.config)); a != b {
		t.Errorf("after both are back:\ngot  %s\nwant %s", b, a)
	}
	if all := f.paused(t); len(all) != 0 {
		t.Errorf("still paused: %+v", all)
	}
	if _, err := f.i.ServePlan(t.Context(), resume); codeOf(err) != protocol.CodeServeChanged {
		t.Errorf("again: %v", err)
	}
}

// Funnel is its own decision, so it never comes back with an entry.
func TestServeResumesWithoutFunnel(t *testing.T) {
	f := newFakeServe(t, `{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Text":"x"}}}},
		"AllowFunnel":{"pc.example.ts.net:443":true}}`)
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 443, Host: servePC, Path: "/"})
	p := f.change(t, protocol.ServeChange{Action: protocol.ServeResume, Paused: f.paused(t)[0].ID})
	if slices.Contains(p.Risks, protocol.ServeRiskInternet) || len(decodeServe(t, f.config).AllowFunnel) != 0 {
		t.Errorf("%+v, %s", p, f.config)
	}
}

// What is paused is neither lost nor used if something fails.
func TestServePauseThatFails(t *testing.T) {
	pause := protocol.ServeChange{Action: protocol.ServePause, Port: 5432}
	apply := func(f *fakeServe, c protocol.ServeChange) error {
		p := f.plan(t, c)
		return f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: c, ETag: p.ETag, Accept: p.Risks})
	}
	f := newFakeServe(t, serveMany)
	f.refuse = "must be root"
	if err := apply(f, pause); err == nil || !strings.Contains(err.Error(), "must be root") || len(f.paused(t)) != 0 {
		t.Errorf("refused: %v, %+v", err, f.paused(t))
	}
	f.refuse, f.before = "", func() { f.config = "null" }
	if err := apply(f, pause); codeOf(err) != protocol.CodeServeChanged {
		t.Errorf("another program was faster: %v", err)
	}
	f.before = nil
	if got := f.paused(t); len(got) != 0 {
		t.Errorf("it is not from here any more: %+v", got)
	}

	// If it is not known whether it was removed, the copy stays.
	f = newFakeServe(t, serveMany)
	f.before = func() { f.config = "null" }
	f.refuse = "the answer got lost"
	if err := apply(f, pause); err == nil || codeOf(err) != "" {
		t.Errorf("unclear: %v", err)
	}
	f.before, f.refuse = nil, ""
	all := f.paused(t)
	if len(all) != 1 {
		t.Fatalf("it is lost: %+v", all)
	}

	// If resuming fails, it is still paused.
	f.refuse = "no"
	resume := protocol.ServeChange{Action: protocol.ServeResume, Paused: all[0].ID}
	if err := apply(f, resume); err == nil || len(f.paused(t)) != 1 {
		t.Errorf("resuming: %v, %+v", err, f.paused(t))
	}
	f.refuse = ""

	// A plan is also about what is paused.
	forget := protocol.ServeChange{Action: protocol.ServeForget, Paused: all[0].ID}
	p, writes := f.plan(t, resume), f.writes
	f.change(t, forget)
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: resume, ETag: p.ETag, Accept: p.Risks})
	if codeOf(err) != protocol.CodeServeChanged || f.writes != writes || len(f.paused(t)) != 0 {
		t.Errorf("it was deleted meanwhile: %v, %d writes", err, f.writes-writes)
	}
}

func TestServeResumeIsCheckedAgain(t *testing.T) {
	newPaused := func() (*fakeServe, protocol.ServeChange) {
		f := newFakeServe(t, `{"TCP":{"7000":{"TCPForward":"127.0.0.1:7001"}}}`)
		f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 7000})
		return f, protocol.ServeChange{Action: protocol.ServeResume, Paused: f.paused(t)[0].ID}
	}
	for _, tt := range []struct {
		what, code string
		change     func(f *fakeServe)
	}{
		{"something else is there", protocol.CodeServeListen, func(f *fakeServe) { f.config = `{"TCP":{"7000":{"TCPForward":"127.0.0.1:1"}}}` }},
		{"another kind is there", protocol.CodeServeListen, func(f *fakeServe) { f.config = `{"TCP":{"7000":{"HTTP":true}}}` }},
		{"another program is there", protocol.CodeServeFixed, func(f *fakeServe) { f.config = `{"Foreground":{"s":{"TCP":{"7000":{"HTTP":true}}}}}` }},
		{"unknown parts", protocol.CodeServeFixed, func(f *fakeServe) { f.config = `{"New":1}` }},
		{"the target is a proxy now", protocol.CodeServeOwnProxy, func(f *fakeServe) { f.i.cfg.ports.Store(&[]int{7001}) }},
		{"no name", protocol.CodeServeListen, func(f *fakeServe) { f.status.Self.DNSName = "" }},
	} {
		f, resume := newPaused()
		tt.change(f)
		if _, err := f.i.ServePlan(t.Context(), resume); codeOf(err) != tt.code {
			t.Errorf("%s: %v, want %s", tt.what, err, tt.code)
		}
	}
	// With a new name the question has the new address.
	f, resume := newPaused()
	f.status.Self.DNSName = "new.example.ts.net."
	if p := f.plan(t, resume); p.Opens[0].Address != "new.example.ts.net:7000" {
		t.Errorf("a new name: %+v", p)
	}
	// A path takes the place of one that differs only by a slash.
	f = newFakeServe(t, `{"TCP":{"80":{"HTTP":true}},"Web":{"pc.example.ts.net:80":{"Handlers":{"/a":{"Text":"a"},"/b":{"Text":"b"}}}}}`)
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 80, Host: servePC, Path: "/a"})
	f.change(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 80, Listen: protocol.ServeHTTP, Path: "/a/", Text: "new"})
	resume.Paused = f.paused(t)[0].ID
	if _, err := f.i.ServePlan(t.Context(), resume); codeOf(err) != protocol.CodeServeListen {
		t.Errorf("/a and /a/: %v", err)
	}

	// Changed while it is paused, it still opens nothing.
	writes := f.writes
	edit := protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 81, Path: "/c", Listen: protocol.ServeHTTP, From: &protocol.ServeRef{Paused: resume.Paused},
	}
	p := f.change(t, edit)
	got := f.paused(t)
	if len(p.Opens) != 0 || len(p.Risks) != 0 || f.writes != writes || len(got) != 1 || got[0].Entry.Port != 81 || got[0].Entry.Target != "a" {
		t.Errorf("changed while it is paused: %+v, %+v", p, got)
	}
	if p = f.change(t, resume); p.Opens[0].Address != "http://pc.example.ts.net:81/c" {
		t.Errorf("and resumed: %+v", p)
	}
}

func TestServePauseOnlyWhatCanComeBack(t *testing.T) {
	f := newFakeServe(t, serveMany)
	for _, tt := range []struct {
		port       uint16
		host, path string
		code       string
	}{
		{443, servePC, "/files/", protocol.CodeServeFixed},
		{443, "old.example.ts.net", "/", protocol.CodeServeFixed}, // another name
		{80, servePC, "/", protocol.CodeServeFixed},               // a socket
		{99, servePC, "/", protocol.CodeServeFixed},               // not used
		{81, "", "", protocol.CodeServeChanged},                   // nothing is there
		{8080, servePC, "/", protocol.CodeServeChanged},           // of another program
	} {
		c := protocol.ServeChange{Action: protocol.ServePause, Port: tt.port, Host: tt.host, Path: tt.path}
		if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != tt.code {
			t.Errorf("%+v: %v, want %s", tt, err, tt.code)
		}
	}
}

// A file that cannot be read is not taken for an empty one, nor replaced.
func TestServePausedFile(t *testing.T) {
	f := newFakeServe(t, serveMany)
	for _, text := range []string{"", "{", `[{"id":"a","new":1}]`, `[] []`} {
		if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.i.pausedPath(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if e := f.i.Exposure(t.Context()); e.Serve == nil || e.Serve.PausedProblem == "" {
			t.Errorf("%q: %+v", text, e.Serve)
		}
		for _, c := range []protocol.ServeChange{
			{Action: protocol.ServePause, Port: 5432},
			{Action: protocol.ServeResume, Paused: "a"},
			{Action: protocol.ServeForget, Paused: "a"},
			{Action: protocol.ServeEdit, Port: 1, Listen: protocol.ServeTCP, From: &protocol.ServeRef{Paused: "a"}},
		} {
			if _, err := f.i.ServePlan(t.Context(), c); err == nil {
				t.Errorf("%q: %+v was planned", text, c)
			}
		}
		// All else still works.
		f.plan(t, protocol.ServeChange{Action: protocol.ServeRemove, Port: 5432})
	}
}

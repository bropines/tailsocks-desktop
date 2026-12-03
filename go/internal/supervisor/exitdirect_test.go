package supervisor

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestExitDecide(t *testing.T) {
	gone := exitLook{Selected: "nA", KillOff: true, Judged: true, Auto: true, GoneFor: exitDirectGrace}
	waiting := exitLook{Wait: exitWait{Node: "nA"}, KillOff: true, Judged: true}
	with := func(l exitLook, f func(*exitLook)) exitLook { f(&l); return l }
	for _, c := range []struct {
		what string
		look exitLook
		want exitStep
	}{
		{"gone long enough", gone, exitDirect},
		{"the kill switch is on or not known", with(gone, func(l *exitLook) { l.KillOff = false }), exitStay},
		{"not long enough", with(gone, func(l *exitLook) { l.GoneFor-- }), exitStay},
		{"not automatic", with(gone, func(l *exitLook) { l.Auto = false }), exitStay},
		{"not judged", with(gone, func(l *exitLook) { l.Judged = false }), exitStay},
		{"it works", with(gone, func(l *exitLook) { l.Usable = true }), exitStay},
		{"none selected", with(gone, func(l *exitLook) { l.Selected = "" }), exitStay},
		{"still gone", waiting, exitStay},
		{"back", with(waiting, func(l *exitLook) { l.Usable = true }), exitBack},
		{"back, not judged", with(waiting, func(l *exitLook) { l.Usable, l.Judged = true, false }), exitStay},
		{"the kill switch while direct", with(waiting, func(l *exitLook) { l.KillOff = false }), exitBack},
		{"ended", with(waiting, func(l *exitLook) { l.Wait.End = true }), exitBack},
		{"another choice", with(waiting, func(l *exitLook) { l.Selected, l.Usable = "nB", true }), exitForget},
	} {
		if got := exitDecide(c.look); got != c.want {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}

// exitFake has the exit node nA selected in tailscaled, and offline.
func exitFake(t *testing.T) (*fakeAPI, *ipnstate.PeerStatus) {
	f := newFakeAPI(t)
	exit := &ipnstate.PeerStatus{ID: "nA", HostName: "amsterdam", ExitNodeOption: true}
	f.status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{key.NewNode().Public(): exit}
	f.prefs = `{"ExitNodeID":"nA"}`
	f.i.view.ExitNode = "nA"
	return f, exit
}

func (f *fakeAPI) patches() (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.edits {
		if strings.HasPrefix(e, "PATCH ") {
			out = append(out, e)
		}
	}
	return out
}

func (f *fakeAPI) follow(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	st := f.status
	f.mu.Unlock()
	f.i.exitFollow(t.Context(), &st, func() {})
}

func (f *fakeAPI) online(exit *ipnstate.PeerStatus) {
	f.mu.Lock()
	exit.Online = true
	f.mu.Unlock()
}

func recorded(i *Instance) bool {
	_, err := os.Stat(i.exitWaitPath())
	return err == nil
}

func shortGrace(t *testing.T) {
	exitDirectGrace = 0
	t.Cleanup(func() { exitDirectGrace = protocol.ExitDirectGrace * time.Second })
}

func TestExitDirectNeedsTheKillSwitchCertainlyOff(t *testing.T) {
	shortGrace(t)
	for what, change := range map[string]func(i *Instance){
		"on":        func(i *Instance) { i.acc.Options.KillSwitch = true },
		"protects":  func(i *Instance) { i.view.KillSwitch = &protocol.KillSwitch{} },
		"not known": func(i *Instance) { i.coreNote = "another tailscaled runs" },
		"stopped":   func(i *Instance) { i.view.Process = protocol.ProcessStarting },
	} {
		f, _ := exitFake(t)
		change(f.i)
		if err := f.i.ExitDirect(t.Context(), "nA"); !errors.Is(err, ErrState) {
			t.Errorf("%s: %v", what, err)
		}
		f.i.acc.Settings.ExitDirectAuto = true
		f.follow(t)
		if p := f.patches(); len(p) != 0 || recorded(f.i) || f.i.View().ExitDirect != nil {
			t.Errorf("%s: it went direct: %v", what, p)
		}
	}
	f, _ := exitFake(t)
	if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
		t.Errorf("CONTROL: %v", err)
	}
}

func TestExitDirectAndBack(t *testing.T) {
	f, exit := exitFake(t)
	if err := f.i.ExitDirect(t.Context(), "nB"); !errors.Is(err, ErrState) {
		t.Errorf("not the selected one: %v", err)
	}
	if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
		t.Fatal(err)
	}
	if p := f.patches(); len(p) != 1 || !strings.Contains(p[0], "ExitNodeID:") || strings.Contains(p[0], "ExitNodeID:nA") {
		t.Fatalf("the changes are %v", p)
	}
	if d := f.i.View().ExitDirect; d == nil || d.Node != "nA" || d.Name != "amsterdam" || d.Auto || !recorded(f.i) {
		t.Fatalf("%+v", d)
	}
	f.i.view.ExitNode = ""
	f.follow(t)
	if len(f.patches()) != 1 {
		t.Fatal("it is still offline")
	}
	f.online(exit)
	if err := f.i.ExitDirect(t.Context(), "nA"); !errors.Is(err, ErrState) {
		t.Errorf("it works now: %v", err)
	}
	f.follow(t)
	if p := f.patches(); len(p) != 2 || !strings.Contains(p[1], "ExitNodeID:nA") {
		t.Fatalf("not selected again: %v", p)
	}
	if f.i.View().ExitDirect != nil || recorded(f.i) {
		t.Error("it still waits")
	}
}

func TestExitDirectEndsWithTheKillSwitch(t *testing.T) {
	f, _ := exitFake(t)
	if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
		t.Fatal(err)
	}
	f.i.view.ExitNode = ""
	f.i.acc.Options.KillSwitch = true
	f.follow(t)
	if p := f.patches(); len(p) != 2 || !strings.Contains(p[1], "ExitNodeID:nA") || recorded(f.i) {
		t.Fatalf("it stays direct: %v", p)
	}
}

func TestTheUsersChoiceWins(t *testing.T) {
	for _, choice := range []string{"", "nB"} {
		f, exit := exitFake(t)
		if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
			t.Fatal(err)
		}
		if err := f.i.Set(t.Context(), protocol.SetParams{ExitNode: &choice}); err != nil {
			t.Fatal(err)
		}
		if recorded(f.i) || f.i.View().ExitDirect != nil {
			t.Errorf("%q: it still waits", choice)
		}
		f.i.view.ExitNode = choice
		f.online(exit)
		f.follow(t)
		if p := f.patches(); len(p) != 2 {
			t.Errorf("%q: the node came back over the choice: %v", choice, p)
		}
	}
}

// A new layer goes on waiting, or ends it.
func TestExitDirectAfterARestart(t *testing.T) {
	f, exit := exitFake(t)
	if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
		t.Fatal(err)
	}
	again, err := New(f.i.cfg, f.i.acc)
	if err != nil {
		t.Fatal(err)
	}
	if d := again.View().ExitDirect; d == nil || d.Node != "nA" {
		t.Fatalf("it has forgotten: %+v", d)
	}
	f.i.exit = exitState{}
	f.i.loadExitWait()
	f.i.view.ExitNode = ""
	f.online(exit)
	f.follow(t)
	if p := f.patches(); len(p) != 2 || !strings.Contains(p[1], "ExitNodeID:nA") || recorded(f.i) {
		t.Fatalf("not selected again: %v", p)
	}
	// A damaged record is no reason to stay direct.
	if err := os.WriteFile(f.i.exitWaitPath(), []byte(`{"node":"nA",`), 0o600); err != nil {
		t.Fatal(err)
	}
	if again, err = New(f.i.cfg, f.i.acc); err != nil {
		t.Fatal(err)
	}
	if d := again.View().ExitDirect; d != nil {
		t.Errorf("%+v", d)
	}
}

func TestExitDirectByItself(t *testing.T) {
	f, _ := exitFake(t)
	f.i.acc.Settings.ExitDirectAuto = true
	f.follow(t)
	if len(f.patches()) != 0 {
		t.Fatal("before the grace")
	}
	shortGrace(t)
	f.follow(t)
	if d := f.i.View().ExitDirect; len(f.patches()) != 1 || d == nil || !d.Auto {
		t.Fatalf("%v %+v", f.patches(), d)
	}
}

func TestStopEndsExitDirect(t *testing.T) {
	f, _ := exitFake(t)
	if err := f.i.ExitDirect(t.Context(), "nA"); err != nil {
		t.Fatal(err)
	}
	if err := f.i.ExitReturn(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p := f.patches(); len(p) != 2 || !strings.Contains(p[1], "ExitNodeID:nA") || recorded(f.i) {
		t.Fatalf("%v", p)
	}
}

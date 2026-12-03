package managed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// failUndo lets the next write fail without doing anything.
func (r *rig) failUndo(id string) {
	r.t.Helper()
	r.host.set(func() { r.host.onWrite = func() error { return errors.New("busy") } })
	if err := r.m.Undo(r.t.Context(), id); err == nil || !strings.Contains(r.recorded(), `"undoing": true`) {
		r.t.Errorf("the control: the undo has not failed: %v, %s", err, r.recorded())
	}
	r.host.set(func() { r.host.onWrite = nil })
}

// lateUndo writes it, but without an answer.
func (r *rig) lateUndo(id string) {
	r.t.Helper()
	r.host.set(func() { r.host.late = errors.New("timeout") })
	if err := r.m.Undo(r.t.Context(), id); err == nil || !strings.Contains(r.recorded(), `"undoing": true`) {
		r.t.Errorf("the control: the undo has an answer: %v, %s", err, r.recorded())
	}
	r.host.set(func() { r.host.late = nil })
}

// An IP was chosen before, so an ID can be the old value. But after a failed
// write it is not just any ID: the device's is still the device's, and of the
// others only that of the node with this IP is certain.
func TestUndoToAnIPAfterAFailure(t *testing.T) {
	const ip = "100.64.0.9"
	for _, restart := range []bool{false, true} {
		for name, tt := range map[string]struct {
			now            Value
			stays, problem bool
		}{
			"the device's":  {now: Value{Node: "nB"}},
			"with the IP":   {now: Value{Node: "nIP"}, stays: true},
			"without it":    {now: Value{Node: "nX"}, stays: true, problem: true},
			"still with IP": {now: Value{IP: ip}, stays: true},
		} {
			what := fmt.Sprintf("%s, restart %v", name, restart)
			r, token := changing(t)
			r.host.set(func() { r.host.callers[ip] = Caller{Node: "nIP", Key: "nodekey:5"} })
			r.setExitNode(Value{IP: ip})
			id, _, _ := r.guard(r.choose(phone, token, "nB"))
			r.failUndo(id)
			r.setExitNode(tt.now)
			r.host.set(func() { r.host.writes = nil })
			if restart {
				r.restart()
			}
			err := r.m.Undo(t.Context(), id)
			if tt.problem {
				if c := r.m.View().Change; !errors.Is(err, errWhoseIP) || c == nil || c.Problem == "" || r.logged("reverted") || r.logged("taken") {
					t.Errorf("%s: %v, %+v, %q", what, err, c, r.ops())
				}
			} else if r.settled(what); !r.logged("reverted") {
				t.Errorf("%s: %v, %q", what, err, r.ops())
			}
			if tt.stays {
				r.wantExitNode(what, tt.now)
			} else {
				r.wantExitNode(what, Value{IP: ip})
			}
			if writes := len(r.host.writes); writes > 0 == tt.stays {
				t.Errorf("%s: %d writes", what, writes)
			}
		}
	}
	// tailscaled puts the ID in its place itself, also if it is the device's.
	r, token := changing(t)
	r.setExitNode(Value{IP: ip})
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.host.set(func() { r.host.becomes = &Value{Node: "nB"} })
	if err := r.m.Undo(t.Context(), id); err != nil || r.m.View().Change != nil {
		t.Errorf("its own ID: %v", err)
	}
}

// An undo fails without doing anything. What is the old value later is the
// user's then, and stays.
func TestOldMarkIsNotAnAnswer(t *testing.T) {
	for _, restart := range []bool{false, true} {
		// seen says that a try has seen the device's value in between.
		for _, seen := range []bool{true, false} {
			what := fmt.Sprintf("restart %v, seen %v", restart, seen)
			r, token := changing(t)
			r.host.set(func() {
				r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nA"}, Value{Text: "false"}
			})
			id, _, _ := r.guard(r.choose(phone, token, "nB"))
			r.failUndo(id)
			r.host.set(func() { r.host.values[KeyLAN] = Value{Text: "true"} })
			if seen {
				if err := r.m.Undo(t.Context(), id); !errors.Is(err, errAroundChanged) {
					t.Errorf("%s, the control: %v", what, err)
				}
				if strings.Contains(r.recorded(), `"undoing": true`) {
					t.Errorf("%s: the mark is still there: %s", what, r.recorded())
				}
			}
			r.host.set(func() { r.host.writes = nil })
			if restart {
				r.restart()
			}
			r.setExitNode(Value{Node: "nA"}) // tailscale set --exit-node=nA
			err := r.m.Undo(t.Context(), id)
			if seen {
				r.settled(what)
			} else if c := r.m.View().Change; !errors.Is(err, errWhose) || c == nil || !strings.Contains(c.Problem, errWhose.Error()) {
				t.Errorf("%s: %v, %+v", what, err, c)
			}
			r.wantExitNode(what, Value{Node: "nA"})
			if len(r.host.writes) > 0 {
				t.Errorf("%s: the writes: %+v", what, r.host.writes)
			}
		}
	}

	// If it cannot be saved that the mark is over, nothing goes on.
	r, token := changing(t)
	r.setExitNode(Value{Node: "nA"})
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.failUndo(id)
	full, write := errors.New("no space"), r.m.writeFile
	r.m.writeFile = func(string, *record) error { return full }
	r.host.set(func() { r.host.tried = nil })
	if err := r.m.Undo(t.Context(), id); !errors.Is(err, full) || len(r.host.tried) > 0 || !r.m.pending.Undoing {
		t.Errorf("it goes on without saving it: %v, %+v", err, r.host.tried)
	}
	r.m.writeFile = write
	if err := r.m.Undo(t.Context(), id); err != nil {
		t.Errorf("the control: %v", err)
	}
}

// Once it is being written, it does not matter if the app that asked is gone.
func TestUndoGoesOnWithoutTheApp(t *testing.T) {
	r, token := changing(t)
	r.withoutCondition()
	r.host.set(func() {
		r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nA"}, Value{Text: "true"}
	})
	r.want("off", r.set(phone, token, KeyLAN, "false"), 200, "")
	ctx, cancel := context.WithCancel(t.Context())
	r.host.set(func() {
		r.host.checkCtx = true
		r.host.onWrite = func() error {
			cancel()
			r.host.set(func() { r.host.onWrite, r.host.values[KeyExitNode] = nil, Value{Node: "nX"} })
			return nil
		}
	})
	if err := r.m.Undo(ctx, r.m.View().Change.ID); !errors.Is(err, errExitChanged) || r.value(KeyLAN) != "false" {
		t.Errorf("it stays open: %v, %q", err, r.value(KeyLAN))
	}
}

// Keep never deletes what is still needed to close something, and the user is
// told which value it keeps.
func TestKeepDuringAnUndo(t *testing.T) {
	open := func() (*rig, string) {
		r, token := changing(t)
		r.withoutCondition()
		r.host.set(func() {
			r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nA"}, Value{Text: "true"}
		})
		r.want("off", r.set(phone, token, KeyLAN, "false"), 200, "")
		return r, r.m.View().Change.ID
	}
	// During the undo and while it closes it again, also in the next try.
	for _, late := range []bool{false, true} {
		r, id := open()
		if late {
			r.lateUndo(id)
			r.setExitNode(Value{Node: "nX"})
		}
		writes := 0
		r.host.set(func() {
			r.host.onWrite = func() error {
				writes++
				if err := r.m.Keep(t.Context(), id); err == nil || !strings.Contains(err.Error(), "just being changed") {
					t.Errorf("late %v, write %d: it was kept: %v", late, writes, err)
				}
				r.setExitNode(Value{Node: "nX"})
				return nil
			}
		})
		if err := r.m.Undo(t.Context(), id); !errors.Is(err, errExitChanged) || r.value(KeyLAN) != "false" || writes == 0 {
			t.Errorf("late %v: %v, %q after %d writes", late, err, r.value(KeyLAN), writes)
		}
		r.host.set(func() { r.host.onWrite = nil })
		if err := r.m.Keep(t.Context(), id); err != nil { // the control
			t.Errorf("late %v, after it: %v", late, err)
		}
	}

	// Between two tries.
	r, id := open()
	r.lateUndo(id)
	for _, now := range []string{"true", "maybe", "true"} {
		r.host.set(func() { r.host.values[KeyLAN] = Value{Text: now} })
		if err := r.m.Keep(t.Context(), id); err == nil || !strings.Contains(err.Error(), `"`+now+`"`) || ReasonCode(err) != protocol.ManagedReasonKeepValue || r.recorded() == "" {
			t.Errorf("it does not ask about %q: %v", now, err)
		}
	}
	r.host.op <- struct{}{} // another operation
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.m.Keep(ctx, id); err == nil || r.recorded() == "" {
		t.Errorf("without the lock: %v", err)
	}
	<-r.host.op
	r.host.set(func() { r.host.readErr = errors.New("busy") })
	if err := r.m.Keep(t.Context(), id); err == nil || r.recorded() == "" {
		t.Errorf("without its value: %v", err)
	}
	r.host.set(func() { r.host.readErr = nil })
	if err := r.m.Keep(t.Context(), id); err != nil || r.m.View().Change != nil || r.recorded() != "" {
		t.Errorf("the same answer again: %v", err)
	}
	// The device's needs no question, and another login has one of its own.
	r, id = open()
	r.failUndo(id)
	if err := r.m.Keep(t.Context(), id); err != nil {
		t.Errorf("the device's: %v", err)
	}
	r, id = open()
	r.failUndo(id)
	r.host.set(func() { r.host.self.Node = "nOTHER" })
	if err := r.m.Keep(t.Context(), id); !errors.Is(err, errOtherID) || ReasonCode(err) != protocol.ManagedReasonKeepUnknown || r.recorded() == "" {
		t.Errorf("another login: %v", err)
	}
	if err := r.m.Keep(t.Context(), id); err != nil || r.recorded() != "" {
		t.Errorf("another login again: %v", err)
	}
}

// The login changes while the undo is written. Then it is not over, and
// nothing more is written there.
func TestLoginChangesDuringTheUndo(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(h *fakeHost)
		why    error
	}{
		"another profile":    {func(h *fakeHost) { h.profiles = Profiles{"p2", []string{"p1", "p2"}} }, errOtherProfile},
		"the profile is new": {func(h *fakeHost) { h.profiles = Profiles{"p2", []string{"p2"}} }, errGone},
		"another node":       {func(h *fakeHost) { h.self.Node = "nOTHER" }, errOtherID},
		"not known":          {func(h *fakeHost) { h.selfErr = errors.New("not connected") }, errNotKnown},
	} {
		for _, opens := range []bool{false, true} {
			r, token := changing(t)
			r.withoutCondition()
			r.host.set(func() {
				r.host.sw, r.host.values[KeyExitNode], r.host.values[KeyLAN] = SwitchOn, Value{Node: "nA"}, Value{Text: "true"}
			})
			r.want("off", r.set(phone, token, KeyLAN, "false"), 200, "")
			id := r.m.View().Change.ID
			r.host.set(func() {
				r.host.writes = nil
				r.host.onWrite = func() error {
					r.host.set(func() {
						r.host.onWrite = nil
						if opens { // so it would be closed again
							r.host.values[KeyExitNode] = Value{Node: "nX"}
						}
						tt.change(r.host)
					})
					return nil
				}
			})
			for try := range 2 {
				err := r.m.Undo(t.Context(), id)
				c := r.m.View().Change
				if !errors.Is(err, tt.why) || c == nil || c.Waits || c.Problem == "" || r.recorded() == "" {
					t.Errorf("%s, opens %v, try %d: %v, %+v", name, opens, try, err, c)
				}
			}
			if len(r.host.writes) != 1 || r.logged("reverted") || r.logged("gone") {
				t.Errorf("%s, opens %v: %+v, %q", name, opens, r.host.writes, r.ops())
			}
		}
	}
}

// What is missing would mean something, such as no exit node or nothing that
// was blocked. Only all of "around" may be missing.
func TestRecordHasAll(t *testing.T) {
	r, token := changing(t)
	r.setExitNode(Value{Node: "nA"})
	r.want("the change", r.choose(phone, token, "nB"), 200, "")
	var whole map[string]any
	if err := json.Unmarshal([]byte(r.recorded()), &whole); err != nil {
		t.Fatal(err)
	}
	around := whole["around"].(map[string]any)
	if n := reflect.TypeFor[Around]().NumField(); len(around) != n {
		t.Errorf("%d of %d are recorded: %v", len(around), n, around)
	}
	read := func(m map[string]any) (*record, error) {
		t.Helper()
		b, err := json.Marshal(m)
		path := filepath.Join(t.TempDir(), "record")
		if err = errors.Join(err, os.WriteFile(path, b, 0o600)); err != nil {
			t.Fatal(err)
		}
		return readRecord(path)
	}
	if _, err := read(whole); err != nil {
		t.Errorf("the control: %v", err)
	}
	for _, null := range []bool{false, true} {
		without := func(m map[string]any, name string) map[string]any {
			m = maps.Clone(m)
			if delete(m, name); null {
				m[name] = nil
			}
			return m
		}
		for _, name := range []string{"old", "new"} {
			if _, err := read(without(whole, name)); err == nil {
				t.Errorf("without %s, null %v: it is whole", name, null)
			}
		}
		for name := range around {
			m := maps.Clone(whole)
			m["around"] = without(around, name)
			if _, err := read(m); err == nil {
				t.Errorf("around without %s, null %v: it is whole", name, null)
			}
		}
		if got, err := read(without(whole, "around")); err != nil || got.Around != nil {
			t.Errorf("without around, null %v: %v", null, err)
		}
	}
}

// Nobody knows what a confirmation would keep, so there is none. And it can
// still be the first change of the device, with its right.
func TestUnknownIsNotConfirmed(t *testing.T) {
	r, token := changing(t)
	r.host.set(func() { r.host.late = errors.New("timeout") })
	id, _, _ := r.guard(r.choose(phone, token, "nB"))
	r.host.set(func() { r.host.late = nil })
	r.clock.advance(settleTime)
	r.want("without an answer", r.confirm(phone, token, id), 409, "refused")
	if r.recorded() == "" {
		t.Error("it was kept")
	}
	r.clock.advance(guardTime)
	r.settled("not confirmed")
	r.wantExitNode("undone", Value{})

	for _, unsure := range []bool{true, false} {
		r, token := changing(t)
		r.allowFull()
		r.host.set(func() { r.host.values[KeyOfferNets] = Value{Text: "10.0.0.0/8"} })
		r.want("more", r.set(phone, token, KeyOfferNets, "10.0.0.0/8,192.168.5.0/24"), 200, "")
		if unsure {
			r.host.set(func() {
				r.host.onWrite = func() error { // and it cannot be read either
					r.host.set(func() { r.host.readErr = errors.New("busy") })
					return errors.New("timeout")
				}
			})
		}
		a := r.set(phone, token, KeyOfferNets, "") // which needs no full control
		if want := map[bool]int{true: 504, false: 200}[unsure]; a.status != want {
			t.Fatalf("none: %d %s", a.status, a.raw)
		}
		r.host.set(func() { r.host.onWrite, r.host.readErr = nil, nil })
		r.host.op <- struct{}{}
		if err := r.m.SetFull(false, r.m.Page("").Offers.Same); err != nil {
			t.Fatal(err)
		}
		c := r.m.View().Change
		<-r.host.op
		if c == nil || (c.Left == 0) != unsure {
			t.Errorf("unsure %v, without full control: %+v", unsure, c)
		}
	}
}

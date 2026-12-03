package tunservice

import (
	"errors"
	"testing"
	"testing/synctest"
)

// routeFake is a computer that has the choice, as Linux does.
type routeFake struct{ *fake }

func (f routeFake) BeforeRoutes(allow bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if allow {
		f.calls = append(f.calls, "direct before the routes")
	}
}

func TestBeforeRoutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, dir := newFake(), t.TempDir()
		s, err := Open(dir, routeFake{f}, t.Logf)
		ok(t, err)
		t.Cleanup(func() { s.Close() })
		want := func(when string, want bool) {
			t.Helper()
			if got := s.Status().BeforeRoutes; got == nil || *got != want {
				t.Fatalf("%s: %v, want %v", when, got, want)
			}
		}
		on, off := true, false
		want("by default", false)
		ok(t, s.Take(root, "1000"))
		if err := s.settings(ben, Request{BeforeRoutes: &on}); !errors.Is(err, ErrDenied) {
			t.Errorf("another user changed it: %v", err)
		}
		// With something wrong beside it, nothing changes.
		wrong := "other"
		if err := s.settings(ann, Request{BeforeRoutes: &on, OnFailure: &wrong}); err == nil {
			t.Error("a wrong value was accepted")
		}
		want("after the refusals", false)

		// Without the kill switch it does nothing, so nothing is restarted.
		ok(t, s.On(ann))
		wantState(t, s, StateRunning, "")
		f.took()
		ok(t, s.settings(ann, Request{BeforeRoutes: &on}))
		wantState(t, s, StateRunning, "")
		want("after the change", true)
		wantCalls(t, f, "")

		ok(t, s.Settings(ann, &on, nil))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "block, stop, check, direct before the routes, start 1000 guarded")

		// It is saved, and the next service goes on with the same tailscaled.
		abandon(s)
		s, err = Open(dir, routeFake{f}, t.Logf)
		ok(t, err)
		wantState(t, s, StateRunning, "")
		want("in the next service", true)
		wantCalls(t, f, "")

		// The tailscaled that has it is restarted without it.
		ok(t, s.settings(ann, Request{BeforeRoutes: &off}))
		wantState(t, s, StateRunning, "")
		want("off again", false)
		wantCalls(t, f, "stop, check, start 1000 guarded")

		// A new owner starts with the protection.
		ok(t, s.settings(ann, Request{BeforeRoutes: &on}))
		ok(t, s.Take(root, "1001"))
		want("for a new owner", false)
	})
}

// A system without the choice says so, instead of showing a switch that does
// nothing.
func TestBeforeRoutesIsNotThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := open(t, t.TempDir(), newFake())
		ok(t, s.Take(root, "1000"))
		for _, v := range []bool{true, false} {
			if err := s.settings(ann, Request{BeforeRoutes: &v}); err == nil {
				t.Errorf("%v was accepted", v)
			}
		}
		if got := s.Status().BeforeRoutes; got != nil {
			t.Errorf("the status has it: %v", *got)
		}
	})
}

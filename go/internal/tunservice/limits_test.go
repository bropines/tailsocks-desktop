package tunservice

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

type limited struct{ *fake }

func (limited) BlockLimits() []string { return []string{"one", "two"} }

// The limits of the block are in the status from the start, before anybody
// has turned TUN on, and for every user.
func TestLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := Open(t.TempDir(), limited{newFake()}, t.Logf)
		ok(t, err)
		defer s.Close()
		st := s.Status()
		if !slices.Equal(st.Limits, []string{"one", "two"}) || st.Enabled || st.Owner != "" {
			t.Errorf("status %+v", st)
		}
		b, err := json.Marshal(st)
		ok(t, err)
		if !strings.Contains(string(b), `"limits":["one","two"]`) {
			t.Errorf("the status as a client gets it: %s", b)
		}
		ok(t, s.Take(root, "1000"))
		ok(t, s.On(ann))
		wantState(t, s, StateRunning, "")
		if !slices.Equal(s.Status().Limits, []string{"one", "two"}) {
			t.Errorf("the limits changed: %q", s.Status().Limits)
		}
	})
	// CONTROL: a system that names no limits has none, and no empty field.
	synctest.Test(t, func(t *testing.T) {
		s := open(t, t.TempDir(), newFake())
		b, err := json.Marshal(s.Status())
		ok(t, err)
		if s.Status().Limits != nil || strings.Contains(string(b), "limits") {
			t.Errorf("status %s", b)
		}
	})
}

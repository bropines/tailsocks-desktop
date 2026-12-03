package managed

import (
	"errors"
	"strings"
	"testing"
)

// meanwhile lets another client change DNS right before the next write, once.
func (r *rig) meanwhile() {
	r.host.set(func() {
		r.host.onWrite = func() error {
			r.host.set(func() { r.host.onWrite, r.host.values[KeyDNS] = nil, Value{Text: "false"} })
			return nil
		}
	})
}

// A device's change is written only if nothing that its rules have looked at
// has changed since. Otherwise tailscaled refuses it in the same step, the
// device is told, and nothing stays to be undone.
func TestChangeRefusedIfChangedMeanwhile(t *testing.T) {
	r, token := changing(t)
	r.meanwhile()
	a := r.set(phone, token, KeyLAN, "false")
	r.want("changed meanwhile", a, 409, "refused")
	if !strings.Contains(a.raw, "another client has changed") {
		t.Errorf("the reason is not said: %s", a.raw)
	}
	if r.value(KeyLAN) != "true" || len(r.host.writes) != 0 || r.host.conds != 1 {
		t.Errorf("LAN %q, writes %+v, with a condition %d", r.value(KeyLAN), r.host.writes, r.host.conds)
	}
	if r.recorded() != "" || r.m.View().Change != nil {
		t.Errorf("a refused change is recorded: %s", r.recorded())
	}
	// The control: without a change in between it is made.
	r.want("the control", r.set(phone, token, KeyLAN, "false"), 200, "")
	if r.value(KeyLAN) != "false" || r.m.View().Change == nil {
		t.Errorf("the control: LAN %q, %+v", r.value(KeyLAN), r.m.View().Change)
	}
}

// An undo is refused the same way. The record stays with the reason, says that
// nothing is being undone, and the next try looks at what there is then.
func TestUndoRefusedIfChangedMeanwhile(t *testing.T) {
	r, token := changing(t)
	r.want("off", r.set(phone, token, KeyLAN, "false"), 200, "")
	id := r.m.View().Change.ID
	r.meanwhile()
	err := r.m.Undo(t.Context(), id)
	c := r.m.View().Change
	if !errors.Is(err, ErrChanged) || c == nil || !strings.Contains(c.Problem, "another client") || r.value(KeyLAN) != "false" {
		t.Fatalf("changed meanwhile: %v, %+v, LAN %q", err, c, r.value(KeyLAN))
	}
	if rec := r.recorded(); rec == "" || strings.Contains(rec, `"undoing"`) {
		t.Errorf("the record after a refusal: %s", rec)
	}
	if len(r.host.writes) != 1 {
		t.Errorf("a refused undo was written: %+v", r.host.writes)
	}
	// DNS does not change what the old LAN value means, so the next try
	// undoes it.
	if err := r.m.Undo(t.Context(), id); err != nil || r.value(KeyLAN) != "true" || r.m.View().Change != nil {
		t.Errorf("the next try: %v, LAN %q, %+v", err, r.value(KeyLAN), r.m.View().Change)
	}
}

// With a tailscaled without patch 99l the write is made, as before: then what
// it answers is checked by the rules (the tests that call withoutCondition).
func TestOldTailscaledWritesWithoutCondition(t *testing.T) {
	r, token := changing(t)
	r.withoutCondition()
	r.meanwhile()
	r.want("old tailscaled", r.set(phone, token, KeyLAN, "false"), 200, "")
	if r.value(KeyLAN) != "false" || r.host.conds != 1 {
		t.Errorf("LAN %q, with a condition %d", r.value(KeyLAN), r.host.conds)
	}
}

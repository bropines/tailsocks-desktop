package account

import (
	"encoding/json"
	"testing"
)

func TestManaged(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	free := func(int) error { return nil }
	one, err := s.Add("one", "", free)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("two", "", free); err != nil {
		t.Fatal(err)
	}
	want := func(what string, managed, wipe [2]bool) {
		t.Helper()
		again, err := Open(root) // what is on the disk
		if err != nil {
			t.Fatal(err)
		}
		for n, a := range again.List() {
			if bool(a.Managed) != managed[n] || a.ManagedWipe != wipe[n] {
				t.Errorf("%s, account %d: on %v, wipe %v", what, n, a.Managed, a.ManagedWipe)
			}
		}
	}
	want("new", [2]bool{}, [2]bool{})
	before := one.Settings
	if err := s.SetManaged(one.ID, true); err != nil {
		t.Fatal(err)
	}
	want("on", [2]bool{true, false}, [2]bool{})
	if err := s.EndManaged(); err != nil {
		t.Fatal(err)
	}
	want("the end", [2]bool{}, [2]bool{true, true})
	// Old settings, read before it, do not turn it on again.
	if err := s.SetSettings(one.ID, before); err != nil {
		t.Fatal(err)
	}
	if err := s.SetManaged(one.ID, false); err != nil {
		t.Fatal(err)
	}
	want("off after it", [2]bool{}, [2]bool{true, true})
	if err := s.SetManaged(one.ID, true); err != nil {
		t.Fatal(err)
	}
	want("on again", [2]bool{true, false}, [2]bool{false, true})

	for _, damaged := range []string{`"true"`, `1`, `{}`, `null`} {
		a := Account{Managed: true}
		if err := json.Unmarshal([]byte(`{"managed":`+damaged+`}`), &a); err != nil || bool(a.Managed) {
			t.Errorf("%s: %v, %v", damaged, a.Managed, err)
		}
	}
}

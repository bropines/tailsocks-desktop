package supervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// nextManaged is a new layer that finds an "on" in accounts.json.
func nextManaged(t *testing.T, i *Instance, retry func(id string, wipe bool) error) *Instance {
	t.Helper()
	cfg := &Config{Root: i.cfg.Root, Logf: t.Logf, OnChange: func() {}, ManagedOff: retry}
	next, err := New(cfg, account.Account{ID: i.acc.ID, Managed: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.leaveManaged)
	return next
}

// accounts.json cannot be written. The "off" is in the other file, whatever is
// left of that on a full disk, and each next layer stays off.
func TestManagedOffAfterARestart(t *testing.T) {
	full := errors.New("the disk is full")
	for name, left := range map[string]func(file string) error{
		"whole":     func(string) error { return nil },
		"empty":     func(file string) error { return os.Truncate(file, 0) },
		"half":      func(file string) error { return os.Truncate(file, 20) },
		"gone":      os.Remove,
		"read-only": func(file string) error { return os.Chmod(file, 0o400) },
	} {
		for _, end := range []bool{false, true} {
			what := fmt.Sprintf("%s, end %v", name, end)
			f := managedRig(t)
			if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
				t.Fatal(err)
			}
			if !nextManaged(t, f.i, nil).View().Managed.On {
				t.Fatalf("%s, the control: the next layer is off", what)
			}
			record := func() error { return full }
			off := f.i.ManagedOff
			if end {
				off = func(record func() error) error { return f.i.cfg.EndManaged([]*Instance{f.i}, record) }
			}
			if err := off(record); err != nil || f.i.View().Managed.Problem != "" {
				t.Errorf("%s: it is saved in the other file: %v, %+v", what, err, f.i.View().Managed)
			}
			f.i.leaveManaged()
			file := filepath.Join(f.i.cfg.Dir(f.i.acc.ID), "managed.json")
			if name == "read-only" && os.Getuid() <= 0 {
				continue // NOT CHECKED: this needs rights that count
			}
			if err := left(file); err != nil {
				t.Fatal(err)
			}
			for range 3 { // whatever each of them saves
				next := nextManaged(t, f.i, nil)
				if v := next.View().Managed; v.On || v.State != protocol.ManagedOff {
					t.Errorf("%s: the next layer is on: %+v", what, v)
				}
				if name == "gone" && len(next.View().Managed.Notices) == 0 {
					t.Errorf("%s: it does not say why", what)
				}
				next.managing.m.Seen(0, nil) // nothing, but it may save
				next.leaveManaged()
			}
		}
	}
}

// accounts.json gets the "off" as soon as it can be written, from each layer.
// It never gets one that is over.
func TestManagedOffIsRecordedLater(t *testing.T) {
	old := managedRetryEvery
	managedRetryEvery = time.Millisecond
	t.Cleanup(func() { managedRetryEvery = old })
	for _, restart := range []bool{false, true} {
		for _, end := range []bool{false, true} {
			f := managedRig(t)
			fail, done := 2, make(chan bool, 10)
			retry := func(id string, wipe bool) error {
				if fail--; fail >= 0 || id != f.i.acc.ID {
					return errors.New("the disk is full")
				}
				done <- wipe
				return nil
			}
			if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
				t.Fatal(err)
			}
			record, off := func() error { return errors.New("the disk is full") }, f.i.ManagedOff
			if end {
				off = func(record func() error) error { return f.i.cfg.EndManaged([]*Instance{f.i}, record) }
			}
			if !restart {
				f.i.cfg.ManagedOff = retry
			}
			if err := off(record); err != nil {
				t.Error(err)
			}
			if restart {
				f.i.leaveManaged()
				nextManaged(t, f.i, retry)
			}
			select {
			case wipe := <-done:
				if want := end && !restart; wipe != want { // the pairings are gone in any case
					t.Errorf("restart %v, end %v: wipe %v", restart, end, wipe)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("restart %v, end %v: it is not tried again", restart, end)
			}
		}
	}

	// An "on" comes before the next try.
	f := managedRig(t)
	f.i.cfg.ManagedOff = func(string, bool) error { t.Error("it has recorded an old off"); return nil }
	managedRetryEvery = time.Hour
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Fatal(err)
	}
	if err := f.i.ManagedOff(func() error { return errors.New("full") }); err != nil {
		t.Error(err)
	}
	if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
		t.Fatal(err)
	}
	f.i.managedRetry()
}

// Neither file could be written. Once one of them can, the warning ends.
func TestManagedOffSavedLater(t *testing.T) {
	if os.Getuid() <= 0 {
		t.Skip("NOT CHECKED: this needs rights that count")
	}
	for _, mark := range []bool{false, true} {
		f := managedRig(t)
		record := errors.New("the disk is full")
		f.i.cfg.ManagedOff = func(string, bool) error { return record }
		if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
			t.Fatal(err)
		}
		managedLocked(t, f.i, true)
		if err := f.i.ManagedOff(func() error { return record }); err == nil {
			t.Error("no error")
		}
		f.i.managedRetry()
		if f.i.View().Managed.Problem == "" {
			t.Error("the warning is gone although nothing is saved")
		}
		if mark {
			managedLocked(t, f.i, false)
		} else {
			record = nil
		}
		f.i.managedRetry()
		if v := f.i.View().Managed; v.Problem != "" || v.On {
			t.Errorf("the mark %v: %+v", mark, v)
		}
		managedLocked(t, f.i, false)
	}
}

// A crash between the two files of an "on", or an error there, leaves it off.
func TestManagedOnInTwoSteps(t *testing.T) {
	f := managedRig(t)
	between := func() error {
		if nextManaged(t, f.i, nil).View().Managed.On {
			t.Error("it is on after the first step")
		}
		return nil
	}
	if err := f.i.ManagedOn(t.Context(), nil, between); err != nil || !f.i.View().Managed.On {
		t.Errorf("the control: %v", err)
	}
	if err := f.i.ManagedOff(func() error { return errors.New("full") }); err != nil {
		t.Error(err)
	}
	if err := f.i.ManagedOn(t.Context(), nil, between); err != nil || !nextManaged(t, f.i, nil).View().Managed.On {
		t.Errorf("on again: %v", err)
	}

	if os.Getuid() <= 0 {
		t.Skip("NOT CHECKED: the rest needs rights that count")
	}
	for _, was := range []bool{false, true} {
		f := managedRig(t)
		if err := f.i.ManagedOn(t.Context(), nil, ok); err != nil {
			t.Fatal(err)
		}
		if !was {
			if err := f.i.ManagedOff(ok); err != nil {
				t.Fatal(err)
			}
			if err := f.i.managing.m.MarkOff(); err != nil {
				t.Fatal(err)
			}
		}
		managedLocked(t, f.i, true)
		if err := f.i.ManagedOn(t.Context(), nil, ok); err == nil || f.i.View().Managed.On {
			t.Errorf("was on %v: on without its second step: %v, %+v", was, err, f.i.View().Managed)
		}
		if f.i.View().Managed.Problem == "" {
			t.Errorf("was on %v: there is no warning", was)
		}
		managedLocked(t, f.i, false)
	}
}

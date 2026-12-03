package supervisor

import (
	"os"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestTrustedNetworkPause(t *testing.T) {
	f := newFakePrefs(t)
	if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0700); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.prefs.WantRunning = true })
	enabled := func() bool { return true }
	check := func(want bool) {
		t.Helper()
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.prefs.WantRunning != want {
			t.Fatalf("WantRunning = %v, want %v", f.prefs.WantRunning, want)
		}
	}
	if err := f.i.TrustedNetwork(t.Context(), true, enabled); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, err := os.Stat(f.i.trustedPauseFile()); err != nil {
		t.Fatal(err)
	}
	// A new layer reads the marker from the same account folder.
	previous := f.i
	restarted, err := New(previous.cfg, account.Account{ID: previous.acc.ID})
	if err != nil {
		t.Fatal(err)
	}
	restarted.lc.Dial = previous.lc.Dial
	restarted.view.Process = protocol.ProcessRunning
	f.i = restarted
	if err := f.i.TrustedNetwork(t.Context(), false, enabled); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := os.Stat(f.i.trustedPauseFile()); !os.IsNotExist(err) {
		t.Fatalf("marker remains: %v", err)
	}
	if err := f.i.TrustedNetwork(t.Context(), true, enabled); err != nil {
		t.Fatal(err)
	}
	if err := f.i.Set(t.Context(), protocol.SetParams{Connected: new(false)}); err != nil {
		t.Fatal(err)
	}
	if err := f.i.TrustedNetwork(t.Context(), false, enabled); err != nil {
		t.Fatal(err)
	}
	check(false)
	// A connection already down before reaching a trusted network stays down.
	if err := f.i.TrustedNetwork(t.Context(), true, enabled); err != nil {
		t.Fatal(err)
	}
	if err := f.i.TrustedNetwork(t.Context(), false, enabled); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestTrustedNetworkStoppedAccountDoesNotReconnect(t *testing.T) {
	f := newFakePrefs(t)
	if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0700); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.prefs.WantRunning = true })
	if err := f.i.TrustedNetwork(t.Context(), true, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := f.i.TrustedNetwork(t.Context(), false, func() bool { return false }); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.prefs.WantRunning {
		t.Fatal("a stopped account was connected")
	}
}

func TestTrustedNetworkDifferentProfileDoesNotReconnect(t *testing.T) {
	f := newFakePrefs(t)
	if err := os.MkdirAll(f.i.cfg.Dir(f.i.acc.ID), 0700); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.prefs.WantRunning = true })
	if err := f.i.TrustedNetwork(t.Context(), true, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.profile.ID = "other" })
	if err := f.i.TrustedNetwork(t.Context(), false, func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.prefs.WantRunning {
		t.Fatal("another profile was connected")
	}
}

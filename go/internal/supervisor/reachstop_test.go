package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// Only the dangerous state counts, only without a break, and only after the
// whole time.
func TestOpenTooLong(t *testing.T) {
	c := new(Config)
	began := time.Now()
	at := func(d time.Duration, failed map[string]string) []string {
		c.failed = map[string]protocol.Reach{}
		for id, state := range failed {
			c.failed[id] = protocol.Reach{State: state}
		}
		c.noteOpen(began.Add(d))
		ids := c.openTooLong(began.Add(d))
		slices.Sort(ids)
		return ids
	}
	const open, closed, later = protocol.ReachMayBeOpen, protocol.ReachAllClosed, protocol.ReachNotApplied
	all := map[string]string{"a": open, "b": open, "c": closed, "d": later}
	for _, step := range []struct {
		at     time.Duration
		failed map[string]string
		want   []string
	}{
		{0, all, nil},
		{reachStopAfter - time.Second, all, nil},
		{reachStopAfter, map[string]string{"a": open, "b": closed, "c": closed, "d": later}, []string{"a"}},
		{reachStopAfter + time.Second, all, nil}, // a is tried again after the same time, and b begins anew
		{2*reachStopAfter - time.Second, all, nil},
		{2 * reachStopAfter, all, []string{"a"}},
		{2*reachStopAfter + time.Second, all, []string{"b"}},
		{10 * reachStopAfter, nil, nil},
		{11 * reachStopAfter, all, nil},
	} {
		if got := at(step.at, step.failed); !slices.Equal(got, step.want) {
			t.Errorf("after %v: %q, want %q", step.at, got, step.want)
		}
	}
}

// openInstance is an instance whose policy cannot be written or taken away.
// Its LocalAPI answers without a record, so it is not known which daemon runs:
// the stop is tried, and must not be claimed.
func openInstance(t *testing.T, on bool) (i *Instance, free func()) {
	t.Helper()
	_, i = fake(t)
	i.acc.SocksPort, i.acc.HTTPPort = 41005, 41006
	i.acc.Settings.StopIfOpen = on
	i.cfg.Accounts = func() []account.Account { return []account.Account{i.acc} }
	path := filepath.Join(i.cfg.reachFile(i.acc.ID), "x")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.cfg.Close)
	if err := i.cfg.UpdateReach(); err == nil || i.cfg.reachOf(i.acc.ID) == nil {
		t.Fatalf("the policy must not be writable here: %v", err)
	}
	return i, func() { os.RemoveAll(filepath.Dir(path)) }
}

func TestStopIfStillOpen(t *testing.T) {
	var saved []string
	var codes []string
	save := func(why, code string) error {
		saved = append(saved, why)
		codes = append(codes, code)
		return nil
	}

	i, _ := openInstance(t, false)
	if i.StopIfStillOpen(save) || saved != nil || i.View().Process != protocol.ProcessStopped {
		t.Errorf("without the setting: saved %q, the account is %+v", saved, i.View())
	}

	// The last try before the stop works.
	i, free := openInstance(t, true)
	free()
	if i.StopIfStillOpen(save) || saved != nil || i.View().Problem != "" {
		t.Errorf("after the last try worked: saved %q, the account is %+v", saved, i.View())
	}

	// No daemon runs, so nothing is open.
	i, _ = openInstance(t, true)
	socket := i.socket
	i.socket = ""
	if i.StopIfStillOpen(save) || saved != nil {
		t.Errorf("without a daemon: saved %q", saved)
	}
	// The layer is ending.
	i.socket, i.left = socket, true
	if i.StopIfStillOpen(save) || saved != nil {
		t.Errorf("after Leave: saved %q", saved)
	}

	// It is recorded first. This stop fails, and that is what is shown.
	i.left = false
	if i.StopIfStillOpen(save) || len(saved) != 1 || !strings.Contains(saved[0], reachName) {
		t.Errorf("saved %q", saved)
	}
	v := i.View()
	if v.Process != protocol.ProcessFailed || !strings.Contains(v.Problem, "that failed") || v.ReachStopped != nil {
		t.Errorf("after a stop that failed: %+v", v)
	}
	// Now the daemon is gone, and the user stops what is left.
	i.socket = ""
	if err := i.Stop(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if v := i.View(); v.ReachStopped == nil || v.ReachStopped.Reason != saved[0] || v.ReachStopped.ReasonCode != codes[0] || v.ReachStopped.NotSaved != "" {
		t.Errorf("the reason is not shown: %+v", v)
	}
}

// With a full disk the stop cannot be recorded. It is tried again, but never
// after the user has started the account.
func TestKeepReachStop(t *testing.T) {
	i, _ := openInstance(t, true)
	full := reason.Because(protocol.ReasonDisk, errors.New("no space left on device"))
	var err error
	saves := 0
	save := func(string, string) error { saves++; return err }
	if err = full; !i.StopIfStillOpen(save) {
		t.Error("a stop that is not recorded is taken for done")
	}
	i.socket = ""
	if err := i.Stop(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if v := i.View(); v.ReachStopped == nil || v.ReachStopped.NotSaved != full.Error() || v.ReachStopped.NotSavedCode != protocol.ReasonDisk {
		t.Errorf("the account does not say that the stop is not recorded: %+v", v)
	}
	if !i.KeepReachStop(save) {
		t.Error("the disk is still full")
	}
	err = nil
	if i.KeepReachStop(save) || i.View().ReachStopped == nil || i.View().ReachStopped.NotSaved != "" || i.View().ReachStopped.NotSavedCode != "" {
		t.Errorf("after it was recorded: %+v", i.View().ReachStopped)
	}
	before := saves
	if i.KeepReachStop(save) || saves != before {
		t.Error("it is recorded again and again")
	}
	// What Start does, without a daemon.
	i.setReachStopped(&protocol.ReachStopped{Reason: "x", NotSaved: "y"})
	i.mu.Lock()
	i.reachStopped = nil
	i.mu.Unlock()
	if i.KeepReachStop(save) || saves != before {
		t.Error("the user's start was undone")
	}
}

// The next layer knows why the account is stopped.
func TestReachStoppedIsKept(t *testing.T) {
	_, with := fake(t)
	i, err := New(with.cfg, account.Account{ID: "ba9876543210", ReachStopped: "the disk is full", ReachStoppedCode: protocol.ReasonDisk})
	if err != nil {
		t.Fatal(err)
	}
	if v := i.View(); v.ReachStopped == nil || v.ReachStopped.Reason != "the disk is full" || v.ReachStopped.ReasonCode != protocol.ReasonDisk {
		t.Errorf("%+v", v)
	}
	i.setProcess(protocol.ProcessStarting, "")
	if v := i.View(); v.ReachStopped != nil {
		t.Errorf("a running account says that it is stopped: %+v", v)
	}
}

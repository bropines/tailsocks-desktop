package supervisor

import (
	"errors"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A port is given up only after nothing was there in several looks in a row.
func TestClosedLooks(t *testing.T) {
	closed := []account.ClosedPort{{Port: 1, Account: "a"}, {Port: 2, Account: "a"}, {Port: 3, Account: "b"}}
	inUse := map[int]bool{2: true}
	looks := ClosedLooks{}
	look := func(used ...int) []int {
		return looks.look(closed, used, func(port int) bool { return inUse[port] })
	}
	for n := 1; n < closedLooks; n++ {
		if free := look(3); free != nil {
			t.Fatalf("look %d: %v", n, free)
		}
	}
	// 2 is in use, and 3 is an account's now.
	if free := look(3); !slices.Equal(free, []int{1}) {
		t.Errorf("free: %v, want only 1", free)
	}
	// Once in use again, the looks begin again.
	inUse[1], inUse[2] = true, false
	look()
	inUse[1] = false
	for n := 2; n < closedLooks; n++ {
		if free := look(); free != nil {
			t.Fatalf("look %d after a change: %v", n, free)
		}
	}
	if free := look(); !slices.Equal(free, []int{2, 3}) {
		t.Errorf("free: %v, want 2 and 3 and not yet 1", free)
	}
	// A port that comes back into the list starts anew.
	closed = closed[:1]
	look()
	if len(looks) != 1 {
		t.Errorf("looks are kept for ports that are not in the list: %v", looks)
	}
}

// With an answer from the account's own LocalAPI and no record of a process,
// nothing is started, stopped, cleaned up or removed, and the reason says what
// the user can do.
func TestDaemonWithoutARecord(t *testing.T) {
	_, i := fake(t)
	if err := os.MkdirAll(i.cfg.Dir(i.acc.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	relay := i.cfg.relaysPrefix(i.acc.ID) + "5000"
	if err := errors.Join(i.cleanRelays(), os.WriteFile(relay, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	self, err := proc.Identify(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]func() error{
		"no record": func() error { return nil },
		// The same number as a running process, but another one.
		"an ended process": func() error {
			return account.WriteFile(i.pidFile(), []byte(`{"pid":`+strconv.Itoa(self.PID)+`,"started":"another time"}`))
		},
	}
	for name, record := range records {
		if err := record(); err != nil {
			t.Fatal(err)
		}
		p, err := i.find()
		if err == nil || p.PID != 0 || !strings.Contains(err.Error(), "--socket="+i.socket) || !strings.Contains(err.Error(), "restart the computer") {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
		recorded := false
		if err := i.Stop(func() error { return nil }); err == nil {
			t.Errorf("%s: the stop claims that nothing runs", name)
		}
		if v := i.View(); v.Process != protocol.ProcessFailed || !strings.Contains(v.Problem, "missing or names another process") {
			t.Errorf("%s: the account is %s: %s", name, v.Process, v.Problem)
		}
		if err := i.Remove(func() error { recorded = true; return nil }); !errors.Is(err, ErrState) || recorded {
			t.Errorf("%s: the account was removed: %v", name, err)
		}
		if _, err := os.Stat(relay); err != nil {
			t.Errorf("%s: the UDP port of the daemon is not closed any more: %v", name, err)
		}
		os.Remove(i.pidFile())
	}

	// CONTROL: nothing answers, so there is certainly no reason to stop here.
	other, err := New(i.cfg, account.Account{ID: "ba9876543210"})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := other.find(); p.PID != 0 || err != nil {
		t.Errorf("without a daemon: %+v, %v", p, err)
	}
	if err := other.Stop(func() error { return nil }); err != nil {
		t.Errorf("the stop of an account without a daemon: %v", err)
	}
}

func TestStillInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := stillInUse(port); err == nil || !strings.Contains(err.Error(), "the account is removed") ||
		!strings.Contains(err.Error(), strconv.Itoa(port)) || !strings.Contains(err.Error(), "another program") {
		t.Errorf("a port in use: %v", err)
	}
	ln.Close()
	if err := stillInUse(port); err != nil {
		t.Errorf("CONTROL, a free port: %v", err)
	}
}

package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

func TestOpensMore(t *testing.T) {
	for _, tt := range []struct {
		old, next string
		want      bool
	}{
		// The same, and what only opens.
		{"mode default|close tcp 1|close tcp 2", "mode default|close tcp 1|close tcp 2", false},
		{"mode default|close tcp 1|close tcp 2", "mode default|close tcp 2", false},
		{"mode strict", "mode strict|open tcp 1", false},
		{"mode strict|open tcp 1", "mode default|close tcp 2", false},
		{"mode strict", "mode default|close tcp 1", false},
		// Names in strict mode change nothing about what is allowed.
		{"mode strict", "mode strict|close tcp 1", false},
		{"mode strict|open tcp 1|close tcp 1", "mode strict|open tcp 1", false},
		{"mode strict|open tcp 1|close tcp 2", "mode strict|close tcp 1|close tcp 2", true},
		{"mode default|close tcp 1", "proxy-udp open|mode default|close tcp 1", false},
		// A proxy is closed again, here or by a new account.
		{"mode default|close tcp 2", "mode default|close tcp 1|close tcp 2", true},
		{"mode default", "mode default|close tcp 1", true},
		{"mode strict|open tcp 1|open tcp 22", "mode strict|open tcp 22", true},
		{"mode strict|open tcp 1", "mode default|close tcp 1", true},
		{"mode strict|open udp 5", "mode strict|open tcp 5", true},
		// Strict mode is turned on.
		{"mode default|close tcp 1", "mode strict", true},
		{"mode default|close tcp 1", "mode strict|open tcp 22", true},
		// The protection of UDP is turned on again.
		{"proxy-udp open|mode default|close tcp 1", "mode default|close tcp 1", true},
		{"proxy-udp open|mode strict", "mode strict", true},
	} {
		old, ok1 := readPolicy([]byte("# a comment\n" + strings.ReplaceAll(tt.old, "|", "\n") + "\n"))
		next, ok2 := readPolicy([]byte(strings.ReplaceAll(tt.next, "|", "\r\n")))
		if got := opensMore(old, next); !ok1 || !ok2 || got != tt.want {
			t.Errorf("%q, then %q: %v, read %v and %v", tt.old, tt.next, got, ok1, ok2)
		}
	}
	// What tailscaled would not use is not taken for a policy.
	for _, text := range []string{
		"", "# only a comment\n", "close tcp 1\n", "mode default\nmode strict\n", "mode other\n", "mode default strict\n",
		"mode default\nclose tcp 0\n", "mode default\nclose tcp 65536\n", "mode default\nclose sctp 1\n",
		"mode default\nclose tcp\n", "mode default\nproxy-udp closed\n", "mode default\nsomething\n",
	} {
		if _, ok := readPolicy([]byte(text)); ok {
			t.Errorf("%q counts as a policy", text)
		}
	}
	// What reachPolicy writes is read.
	own := account.Account{ID: "own", SocksPort: 1, HTTPPort: 2, Settings: account.Settings{Strict: true, OpenSocks: true, OpenPorts: "22,udp:5", OpenUDP: true}}
	b, err := reachPolicy([]account.Account{own}, own, nil)
	p, ok := readPolicy(b)
	if err != nil || !ok || !p.strict || !p.udpOpen || !p.allows("tcp 1") || p.allows("tcp 2") || !p.allows("tcp 22") || !p.allows("udp 5") {
		t.Errorf("our own policy: %+v, %v, %v", p, ok, err)
	}
}

func TestNotWritten(t *testing.T) {
	const closed, open = "mode default\nclose tcp 1\nclose tcp 2\n", "mode default\nclose tcp 2\n"
	why := reason.Because(protocol.ReasonDisk, errors.New("no space left on device"))
	for _, tt := range []struct {
		what      string
		old, want string
		state     string
		left      string // in the file afterwards; "-" for none
	}{
		{"a proxy is being closed", open, closed, protocol.ReachAllClosed, "-"},
		{"a proxy is being opened", closed, open, protocol.ReachNotApplied, closed},
		{"the same again", "-", closed, protocol.ReachAllClosed, "-"},
		{"an empty file", " \n", closed, protocol.ReachAllClosed, " \n"},
		{"a damaged file", "mode default\nnonsense\n", open, protocol.ReachAllClosed, "-"},
		{"strict mode is being turned on", open, "mode strict\n", protocol.ReachAllClosed, "-"},
	} {
		path := filepath.Join(t.TempDir(), reachName)
		var old []byte
		readErr := error(os.ErrNotExist)
		if tt.old != "-" {
			if err := os.WriteFile(path, []byte(tt.old), 0o600); err != nil {
				t.Fatal(err)
			}
			old, readErr = []byte(tt.old), nil
		}
		r := notWritten(path, old, readErr, []byte(tt.want), why)
		left := "-"
		if b, err := os.ReadFile(path); err == nil {
			left = string(b)
		}
		if r.State != tt.state || r.Reason != path+" cannot be written: "+why.Error() || r.ReasonCode != protocol.ReasonDisk || left != tt.left {
			t.Errorf("%s: %+v, the file has %q; want %s and %q", tt.what, r, left, tt.state, tt.left)
		}
	}

	// The old policy cannot be read, and cannot be taken away either.
	path := filepath.Join(t.TempDir(), reachName)
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, readErr := os.ReadFile(path)
	if r := notWritten(path, nil, readErr, []byte(closed), os.ErrPermission); readErr == nil || r.State != protocol.ReachMayBeOpen || r.ReasonCode != protocol.ReasonReachWrite {
		t.Errorf("nothing is certain, but: %+v, %v", r, readErr)
	}
}

// A policy that cannot be written is in the account's view until it can, the
// layer tries again by itself, and that ends with the account and with Close.
func TestReachIsTriedAgain(t *testing.T) {
	first, most := reachRetryFirst, reachRetryMost
	reachRetryFirst, reachRetryMost = 10*time.Millisecond, 40*time.Millisecond
	t.Cleanup(func() { reachRetryFirst, reachRetryMost = first, most })

	one := account.Account{ID: "aaaaaaaaaaaa", SocksPort: 41001, HTTPPort: 41002}
	two := account.Account{ID: "bbbbbbbbbbbb", SocksPort: 41003, HTTPPort: 41004}
	var mu sync.Mutex
	accounts := []account.Account{one, two}
	var told atomic.Int32
	c := &Config{
		Root: t.TempDir(), Logf: t.Logf, OnChange: func() { told.Add(1) },
		Accounts: func() []account.Account {
			mu.Lock()
			defer mu.Unlock()
			return accounts
		},
	}
	t.Cleanup(c.Close)
	for _, a := range accounts {
		if err := os.MkdirAll(c.Dir(a.ID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.UpdateReach(); err != nil || c.reachOf(one.ID) != nil || told.Load() != 0 {
		t.Fatalf("at first: %v, %+v, told %d times", err, c.reachOf(one.ID), told.Load())
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never: %s; one has %+v", what, c.reachOf(one.ID))
			}
		}
	}
	retrying := func() bool {
		c.reachMu.Lock()
		defer c.reachMu.Unlock()
		return c.retrying
	}
	// block puts a folder that is not empty where the policy is: nothing can
	// replace it, read it or take it away.
	block := func(a account.Account) {
		t.Helper()
		if err := errors.Join(os.Remove(c.reachFile(a.ID)), os.MkdirAll(filepath.Join(c.reachFile(a.ID), "x"), 0o700)); err != nil {
			t.Fatal(err)
		}
	}
	free := func(a account.Account) {
		t.Helper()
		if err := os.RemoveAll(c.reachFile(a.ID)); err != nil {
			t.Fatal(err)
		}
	}

	block(one)
	if err := c.UpdateReach(); err == nil {
		t.Fatal("a policy that cannot be written gave no error")
	}
	r := c.reachOf(one.ID)
	if r == nil || r.State != protocol.ReachMayBeOpen || r.Reason == "" || c.reachOf(two.ID) != nil || told.Load() != 1 {
		t.Fatalf("one has %+v, two has %+v, told %d times", r, c.reachOf(two.ID), told.Load())
	}
	// It stays while it fails, and no client is told the same again.
	time.Sleep(20 * reachRetryMost)
	if c.reachOf(one.ID) == nil || told.Load() != 1 || !retrying() {
		t.Fatalf("while it fails: %+v, told %d times, retrying %v", c.reachOf(one.ID), told.Load(), retrying())
	}
	// By itself, once it can be written.
	free(one)
	until("the policy is written", func() bool { return c.reachOf(one.ID) == nil })
	until("the retries end", func() bool { return !retrying() })
	until("the clients are told", func() bool { return told.Load() == 2 })
	if b, err := os.ReadFile(c.reachFile(one.ID)); err != nil || !strings.Contains(string(b), "close tcp 41001\n") {
		t.Errorf("afterwards: %q, %v", b, err)
	}

	// The account is removed: nothing is left to try.
	block(two)
	if err := c.UpdateReach(); err == nil || c.reachOf(two.ID) == nil || !retrying() {
		t.Fatalf("two: %v, %+v", err, c.reachOf(two.ID))
	}
	mu.Lock()
	accounts = accounts[:1]
	mu.Unlock()
	until("the removed account is forgotten", func() bool { return c.reachOf(two.ID) == nil })
	until("the retries end", func() bool { return !retrying() })

	// Close ends them, and nothing begins them again.
	block(one)
	if err := c.UpdateReach(); err == nil || !retrying() {
		t.Fatalf("one again: %v", err)
	}
	done := make(chan struct{})
	go func() {
		c.Close()
		c.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close waits for something")
	}
	free(one)
	if err := c.UpdateReach(); err != nil { // a write that somebody asks for still works
		t.Error(err)
	}
	block(one)
	if err := c.UpdateReach(); err == nil || c.reachOf(one.ID) == nil {
		t.Errorf("after Close: %v, %+v", err, c.reachOf(one.ID))
	}
	c.work.Wait() // no goroutine was started for it
}

// A view never waits for a write.
func TestReachOfDoesNotWait(t *testing.T) {
	c := new(Config)
	failed := map[string]protocol.Reach{"a": {State: protocol.ReachAllClosed, Reason: "why"}}
	c.reachMu.Lock()
	defer c.reachMu.Unlock()
	c.closed = true // no retries here
	c.setReachFailed(failed)
	got := c.reachOf("a")
	if got == nil || *got != failed["a"] || c.reachOf("b") != nil {
		t.Errorf("%+v", got)
	}
	got.State = "changed" // a copy
	if c.reachOf("a").State != protocol.ReachAllClosed {
		t.Error("a view can change what the others see")
	}
}

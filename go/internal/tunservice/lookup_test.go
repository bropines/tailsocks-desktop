package tunservice

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/netask"
)

const (
	recordURL  = "http://headscale.example:8080"
	goodRecord = `{"url":"` + recordURL + `","address":"192.168.1.5","key":"mkey:e1e2e3e4e5e6e7e8e9e0e1e2e3e4e5e6e7e8e9e0e1e2e3e4e5e6e7e8e9e0e1e2"}`
	goodAnswer = `{"addresses":["192.168.1.7"]}` + "\n"
)

// lookFake is a computer that can look a name up. steps has what the service
// did, in order. Its block lets the program out from OpenLookup until
// CloseLookup, a new block or none. Like Linux it also ends that by itself
// after netask.Life, or like Windows with the service's process.
type lookFake struct {
	*fake
	profiles string
	windows  bool // the exception ends with the service

	steps   []string
	crashAt string // where the service ends, see at
	until   time.Time
	answer  string
	run     func(ctx context.Context) error // while the program runs
	netErr  error
	openErr error
	// onNetwork happens while the network is looked at.
	onNetwork func()
	// closeErrs are the errors of the next calls of CloseLookup.
	closeErrs []error
}

// at is a point between two steps. The service can end there: nothing that
// would come after it happens.
func (f *lookFake) at(point string) {
	if f.crashAt == point {
		runtime.Goexit()
	}
}

func (f *lookFake) step(format string, a ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, fmt.Sprintf(format, a...))
}

func (f *lookFake) tookSteps() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := strings.Join(f.steps, ", ")
	f.steps = nil
	return s
}

// letsOut reports whether the program could ask now.
func (f *lookFake) letsOut() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return time.Now().Before(f.until)
}

func (f *lookFake) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.until = time.Time{}
}

func (f *lookFake) Block(lan bool) error {
	err := f.fake.Block(lan)
	if err == nil {
		f.end()
	}
	return err
}

func (f *lookFake) Unblock() error {
	f.end()
	return f.fake.Unblock()
}

func (f *lookFake) Profiles(owner string) string { return filepath.Join(f.profiles, owner) }

func (f *lookFake) Network() (netask.Network, error) {
	f.at("before the network")
	f.step("network")
	if f.onNetwork != nil {
		f.onNetwork()
	}
	return netask.Network{Interface: "eth0", Index: 2, Servers: []netip.Addr{netip.MustParseAddr("192.168.1.1")},
		Own: []netip.Addr{netip.MustParseAddr("192.168.1.20")}}, f.netErr
}

func (f *lookFake) OpenLookup(_ bool, n netask.Network) error {
	f.at("before it is opened")
	f.step("open %v", n.Servers)
	if f.openErr != nil {
		return f.openErr
	}
	f.mu.Lock()
	if !f.blocked {
		f.steps = append(f.steps, "WITHOUT THE BLOCK")
	}
	f.until = time.Now().Add(netask.Life)
	f.mu.Unlock()
	f.at("after it is opened")
	return nil
}

func (f *lookFake) CloseLookup(bool) error {
	f.at("before it is closed")
	f.step("close")
	if len(f.closeErrs) > 0 {
		err := f.closeErrs[0]
		f.closeErrs = f.closeErrs[1:]
		if err != nil {
			return err
		}
	}
	f.end()
	f.at("after it is closed")
	return nil
}

func (f *lookFake) RunLookup(ctx context.Context, question []byte) ([]byte, error) {
	q, err := netask.ParseQuestion(question)
	if err != nil {
		panic(err)
	}
	if !f.letsOut() {
		f.step("WITHOUT ITS WAY OUT")
	}
	if end, ok := ctx.Deadline(); !ok || time.Until(end) >= netask.Life {
		f.step("IT MAY RUN LONGER THAN ITS WAY OUT")
	}
	f.at("before the program")
	f.step("ask %s", q.Name)
	if f.run != nil {
		if err := f.run(ctx); err != nil {
			return nil, err
		}
	}
	f.at("after the program")
	return []byte(f.answer), nil
}

// record writes a profile's record.
func (f *lookFake) record(t *testing.T, owner, profile, text string) {
	t.Helper()
	dir := filepath.Join(f.Profiles(owner), profile)
	ok(t, os.MkdirAll(dir, 0o700))
	ok(t, os.WriteFile(filepath.Join(dir, recordName), []byte(text), 0o600))
}

// lookService has TUN on with the kill switch, an exit node and the lookup.
func lookService(t *testing.T) (*Service, *lookFake, string) {
	t.Helper()
	dir := t.TempDir()
	f := &lookFake{fake: newFake(), profiles: t.TempDir(), answer: goodAnswer}
	s, err := Open(dir, f, t.Logf)
	ok(t, err)
	t.Cleanup(func() { s.Close() })
	on := true
	ok(t, s.Take(root, "1000"))
	ok(t, s.settings(ann, Request{KillSwitch: &on, ControlLookup: &on}))
	ok(t, s.On(ann))
	wantState(t, s, StateRunning, "")
	ok(t, s.ExitNode(f.tailscaled(), true, false))
	f.record(t, "1000", "ab12", goodRecord)
	f.took()
	f.tookSteps()
	return s, f, dir
}

// wantSteps also checks that nothing is let out and the block stands.
func wantSteps(t *testing.T, s *Service, f *lookFake, when, steps string) {
	t.Helper()
	if got := f.tookSteps(); got != steps {
		t.Errorf("%s: %s, want %s", when, got, steps)
	}
	if f.letsOut() {
		t.Errorf("%s: the way out is still there", when)
	}
	if st := s.Status(); st.Block != BlockOn {
		t.Errorf("%s: the block is %s", when, st.Block)
	}
}

// wantAfter wants the status to say that the next lookup may be after wait,
// rounded up to a second.
func wantAfter(t *testing.T, s *Service, when string, wait time.Duration) {
	t.Helper()
	got, err := time.Parse(time.RFC3339, s.Status().LookupAfter)
	if d := time.Until(got); err != nil || d < wait || d >= wait+time.Second {
		t.Errorf("%s: the status says %q, so a wait of %v, want %v: %v", when, s.Status().LookupAfter, d, wait, err)
	}
}

const allSteps = "network, open [192.168.1.1], ask headscale.example., close"

func TestLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, dir := lookService(t)
		if got := s.Status().LookupAfter; got != "" {
			t.Errorf("without any lookup the next is after %s", got)
		}
		time.Sleep(time.Second / 3) // the time in the status is in whole seconds
		f.onNetwork = func() { wantAfter(t, s, "before anything is asked", lookupRetry) }
		f.run = func(context.Context) error {
			wantAfter(t, s, "while it is asked", lookupEvery)
			return nil
		}
		found, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
		f.onNetwork, f.run = nil, nil
		wantAfter(t, s, "after the first", lookupEvery)
		if err != nil || found.URL != recordURL || !slices.Equal(found.Addresses, []netip.Addr{netip.MustParseAddr("192.168.1.7")}) {
			t.Fatalf("%+v, %v", found, err)
		}
		wantSteps(t, s, f, "the first", allSteps)
		if note := s.Status().LookupNote; !strings.Contains(note, "its answer is tried") || strings.Contains(note, "headscale") {
			t.Errorf("the status says %q", note)
		}

		// Not again for a while, also in another service and after a crash of
		// tailscaled.
		again := func(when string, steps string) {
			t.Helper()
			_, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
			if (err == nil) != (steps != "") {
				t.Errorf("%s: %v", when, err)
			}
			wantSteps(t, s, f, when, steps)
		}
		again("at once", "")
		f.crash()
		time.Sleep(2 * time.Second)
		synctest.Wait()
		wantState(t, s, StateRunning, "")
		ok(t, s.ExitNode(f.tailscaled(), true, false))
		again("from the next tailscaled", "")
		after := s.Status().LookupAfter
		abandon(s)
		s, err = Open(dir, f, t.Logf)
		ok(t, err)
		t.Cleanup(func() { s.Close() })
		if got := s.Status().LookupAfter; got != after {
			t.Errorf("the next service says %q, the first one %q", got, after)
		}
		wantState(t, s, StateRunning, "")
		f.tookSteps()
		again("from the next service", "")
		time.Sleep(lookupEvery - 4*time.Second)
		again("just before the time", "")
		time.Sleep(4 * time.Second)
		again("after the time", allSteps)
		time.Sleep(lookupEvery)
		again("and again", allSteps)
	})
}

// With the setting off there is no program, no way out and no packet, and
// the network is not even looked at.
func TestLookupIsOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		off, on := false, true
		ok(t, s.settings(ann, Request{ControlLookup: &off}))
		wantState(t, s, StateRunning, "")
		if got := s.Status().ControlLookup; got == nil || *got {
			t.Errorf("the status says %v", got)
		}
		if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
			t.Error("it was done")
		}
		wantSteps(t, s, f, "off", "")
		if note := s.Status().LookupNote; note != "" {
			t.Errorf("the status says %q", note)
		}
		if err := s.settings(ben, Request{ControlLookup: &on}); !errors.Is(err, ErrDenied) {
			t.Errorf("another user turned it on: %v", err)
		}
		if err := s.settings(root, Request{ControlLookup: &on}); !errors.Is(err, ErrDenied) {
			t.Errorf("an administrator who is not the owner turned it on: %v", err)
		}

		// It does not restart tailscaled, it is saved, and a new owner does
		// not get it.
		ok(t, s.settings(ann, Request{ControlLookup: &on}))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f.fake, "")
		if !s.want.ControlLookup {
			t.Error("it was not saved")
		}
		ok(t, s.Take(root, "1001"))
		if got := s.Status().ControlLookup; got == nil || *got {
			t.Errorf("the new owner has %v", got)
		}
	})
}

// A system that cannot end its exception by itself, such as macOS, has no
// such setting.
func TestLookupIsNotThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := open(t, t.TempDir(), newFake())
		ok(t, s.Take(root, "1000"))
		for _, v := range []bool{true, false} {
			if err := s.settings(ann, Request{ControlLookup: &v}); !errors.Is(err, errNoLookup) {
				t.Errorf("%v: %v", v, err)
			}
		}
		if got := s.Status().ControlLookup; got != nil {
			t.Errorf("the status has it: %v", *got)
		}
		if _, err := s.ControlLookup(t.Context(), root, "ab12"); !errors.Is(err, errNoLookup) {
			t.Errorf("a lookup: %v", err)
		}
	})
}

// A new owner does not get the old one's note, also if the number is the same
// and the lookup ends only after the change.
func TestLookupNoteOfOwner(t *testing.T) {
	for _, owner := range []string{"1001", "1000"} {
		for _, during := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				s, f, _ := lookService(t)
				change := func() {
					f.change(func() { f.names = map[string]string{owner: "carl"} })
					ok(t, s.Take(root, owner))
				}
				if during {
					f.run = func(context.Context) error {
						change()
						return nil
					}
				}
				_, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
				if note := s.Status().LookupNote; !during && (err != nil || note == "") {
					t.Fatalf("no note, so this proves nothing: %v", err)
				}
				if !during {
					change()
				}
				if note := s.Status().LookupNote; note != "" {
					t.Errorf("the new owner %s, during it %v: %q", owner, during, note)
				}
				if s.Status().LookupAfter == "" {
					t.Errorf("the new owner %s, during it %v: the time is forgotten", owner, during)
				}
			})
		}
	}
}

// Only our own tailscaled may ask, and it names a profile, never a name.
func TestWhoMayLookUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		f.record(t, "1001", "ab12", goodRecord) // another owner's
		self := f.tailscaled()
		for what, p := range map[string]Peer{
			"the owner": ann, "another user": ben, "root, but another process": {ID: "0", Admin: true, PID: self.PID + 1},
			"root without a number": root, "the owner with its number": {ID: "1000", PID: self.PID},
		} {
			if _, err := s.ControlLookup(t.Context(), p, "ab12"); !errors.Is(err, ErrDenied) {
				t.Errorf("%s: %v", what, err)
			}
		}
		for _, profile := range []string{"", ".", "..", "../1001/ab12", "a/b", `a\b`, "headscale.example", strings.Repeat("a", 33)} {
			// Without the check there is mostly no record, which is an error too.
			_, err := s.ControlLookup(t.Context(), self, profile)
			if err == nil || !strings.HasSuffix(err.Error(), "is not a profile") {
				t.Errorf("the profile %q: %v", profile, err)
			}
		}
		wantSteps(t, s, f, "the refusals", "")
	})
}

func TestLookupOnlyWithTheBlock(t *testing.T) {
	for what, change := range map[string]func(*Service, *lookFake) error{
		"no exit node": func(s *Service, f *lookFake) error { return s.ExitNode(f.tailscaled(), false, false) },
		"the block cannot be looked at": func(_ *Service, f *lookFake) error {
			f.change(func() { f.lookErr = errors.New("the kernel says no") })
			return nil
		},
		"the block is gone and cannot come back": func(_ *Service, f *lookFake) error {
			f.change(func() { f.blocked, f.blockErr = false, errors.New("the kernel says no") })
			return nil
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			s, f, _ := lookService(t)
			ok(t, change(s, f))
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
				t.Errorf("%s: it was done", what)
			}
			if got := f.tookSteps(); got != "" || f.letsOut() {
				t.Errorf("%s: %s", what, got)
			}
		})
	}

	// The block that changes while the network is looked at counts too.
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		f.onNetwork = func() { ok(t, s.ExitNode(f.tailscaled(), false, false)) }
		if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
			t.Error("it was done")
		}
		if got := f.tookSteps(); got != "network" || f.letsOut() {
			t.Errorf("%s", got)
		}
	})
}

// Every failure closes the way out, uses no answer and keeps the block.
func TestLookupFails(t *testing.T) {
	no := errors.New("the kernel says no")
	for what, tt := range map[string]struct {
		change func(*lookFake)
		steps  string
		note   string
	}{
		"the network is not certain": {func(f *lookFake) { f.netErr = errors.New("two networks") }, "network", "two networks"},
		"it cannot be opened":        {func(f *lookFake) { f.openErr = no }, "network, open [192.168.1.1], close", "was not asked"},
		"the program fails":          {func(f *lookFake) { f.run = func(context.Context) error { return no } }, allSteps, "failed"},
		"a bad answer":               {func(f *lookFake) { f.answer = "{}" }, allSteps, "not one line"},
		"only our own address":       {func(f *lookFake) { f.answer = `{"addresses":["192.168.1.20"]}` + "\n" }, allSteps, "no usable answer"},
		"a loopback address":         {func(f *lookFake) { f.answer = `{"addresses":["127.0.0.1"]}` + "\n" }, allSteps, "cannot be used"},
		"it cannot be closed at once": {func(f *lookFake) { f.closeErrs = []error{no} },
			allSteps + ", close", "could not be removed"},
	} {
		synctest.Test(t, func(t *testing.T) {
			s, f, _ := lookService(t)
			tt.change(f)
			found, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
			if err == nil || found != nil {
				t.Errorf("%s: %+v", what, found)
			}
			wantSteps(t, s, f, what, tt.steps)
			if note := s.Status().LookupNote; !strings.Contains(note, tt.note) {
				t.Errorf("%s: the status says %q", what, note)
			}
			if what == "it cannot be closed at once" {
				if note := s.Status().BlockNote; !strings.Contains(note, "the whole block was set up again") {
					t.Errorf("%s: the status says %q", what, note)
				}
			}

			// If nothing was asked, it may be tried again after a minute.
			if tt.steps == "network" {
				wantAfter(t, s, what, lookupRetry)
				f.netErr = nil
				if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
					t.Errorf("%s: it was tried again at once", what)
				}
				time.Sleep(lookupRetry)
				if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err != nil {
					t.Errorf("%s: a minute later: %v", what, err)
				}
				wantSteps(t, s, f, what, allSteps)
			}
		})
	}
}

// If neither the way out nor the block can be set right, that is shown, the
// block is not taken away, and it is tried again.
func TestLookupCannotBeClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		no := errors.New("the kernel says no")
		f.run = func(context.Context) error {
			f.change(func() { f.blockErr = no })
			return nil
		}
		f.closeErrs = []error{no, no}
		if found, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil || found != nil {
			t.Errorf("its answer is used: %+v", found)
		}
		st := s.Status()
		if st.Block != BlockUnknown || !strings.Contains(st.BlockNote, "could not be set up again") {
			t.Errorf("%s, %q", st.Block, st.BlockNote)
		}
		f.mu.Lock()
		blocked := f.blocked
		f.mu.Unlock()
		if !blocked {
			t.Error("the block was taken away")
		}
		f.change(func() { f.blockErr = nil })
		time.Sleep(2 * pollEvery)
		synctest.Wait()
		if st := s.Status(); st.Block != BlockOn || f.letsOut() {
			t.Errorf("later: %s, the way out is there: %v", st.Block, f.letsOut())
		}
	})

	// After "off" nothing brings the block back.
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		s.bmu.Lock()
		ok(t, s.setBlock(levelOff))
		s.mu.Lock()
		s.status.Block = BlockUnknown // taking it away had failed
		s.mu.Unlock()
		f.closeErrs = []error{errors.New("the kernel says no")}
		if err := s.closeLookup(f); err == nil || f.blocked {
			t.Errorf("%v, the block is back: %v", err, f.blocked)
		}
		s.bmu.Unlock()
	})
}

// Whatever ends TUN, or what the lookup was for, ends it too.
func TestWhatEndsALookup(t *testing.T) {
	off := false
	for what, change := range map[string]func(*Service, *lookFake) error{
		"off":            func(s *Service, _ *lookFake) error { return s.Off(ann) },
		"take":           func(s *Service, _ *lookFake) error { return s.Take(root, "1001") },
		"the setting":    func(s *Service, _ *lookFake) error { return s.settings(ann, Request{ControlLookup: &off}) },
		"no kill switch": func(s *Service, _ *lookFake) error { return s.Settings(ann, &off, nil) },
		"no exit node":   func(s *Service, f *lookFake) error { return s.ExitNode(f.tailscaled(), false, false) },
		"a crash of tailscaled": func(_ *Service, f *lookFake) error {
			f.crash()
			return nil
		},
		"the service's end": func(s *Service, _ *lookFake) error { return s.Close() },
	} {
		synctest.Test(t, func(t *testing.T) {
			s, f, _ := lookService(t)
			running := make(chan struct{})
			f.run = func(ctx context.Context) error {
				close(running)
				<-ctx.Done()
				return ctx.Err()
			}
			result := make(chan error)
			go func() {
				_, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
				result <- err
			}()
			<-running
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil || !strings.Contains(err.Error(), "already runs") {
				t.Errorf("%s: two at once: %v", what, err)
			}
			// While it runs, the block's own lock is free: tailscaled can
			// say which exit node it uses, and the status is known.
			start := time.Now()
			ok(t, s.ExitNode(f.tailscaled(), true, false))
			if d := time.Since(start); d > 0 {
				t.Errorf("%s: ExitNode waited %v", what, d)
			}
			ok(t, change(s, f))
			err := <-result
			if d := time.Since(start); err == nil || d > 2*pollEvery {
				t.Errorf("%s: %v after %v", what, err, d)
			}
			if f.letsOut() {
				t.Errorf("%s: the way out is still there", what)
			}
		})
	}
}

// When tailscaled closes its connection, the lookup ends at once: before
// anything was asked there is no question, and after that the exception is
// closed, the block stands, and the limit counts. A connection that stays
// open ends nothing, however long the lookup takes.
func TestLookupWithoutClient(t *testing.T) {
	const line = `{"version":1,"method":"control-lookup","profile":"ab12"}` + "\n"
	for _, when := range []string{"the network is looked at", "the program runs"} {
		synctest.Test(t, func(t *testing.T) {
			s, f, _ := lookService(t)
			_, admins, end := serveTwo(s)
			defer end()
			client := connect(admins, f.tailscaled())
			time.Sleep(time.Second / 3) // the time in the status is in whole seconds
			steps, after := "network", lookupRetry
			if when == "the program runs" {
				steps, after = allSteps, lookupEvery
				f.run = func(ctx context.Context) error {
					if !f.letsOut() {
						t.Errorf("%s: there is no way out, so this proves nothing", when)
					}
					client.Close()
					<-ctx.Done()
					return ctx.Err()
				}
			} else {
				f.onNetwork = func() {
					client.Close()
					time.Sleep(time.Millisecond) // until the service has seen it
				}
			}
			if _, err := client.Write([]byte(line)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Millisecond) // it has ended by now
			synctest.Wait()
			wantSteps(t, s, f, when, steps)
			wantAfter(t, s, when, after)
			if note := s.Status().LookupNote; !strings.Contains(note, errLookupEnded.Error()) {
				t.Errorf("%s: the status says %q", when, note)
			}
			f.run, f.onNetwork = nil, nil
			time.Sleep(after - time.Second)
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
				t.Errorf("%s: the limit does not count", when)
			}
			wantSteps(t, s, f, when+", too early", "")
			time.Sleep(time.Second)
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err != nil {
				t.Errorf("%s: after the limit: %v", when, err)
			}
			wantSteps(t, s, f, when+", after the limit", allSteps)
		})
	}

	// CONTROL: all that takes longer than a request may take to arrive.
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := lookService(t)
		_, admins, end := serveTwo(s)
		defer end()
		f.onNetwork = func() { time.Sleep(ioTimeout + time.Second) }
		r, err := Call(connect(admins, f.tailscaled()), Request{Method: MethodControlLookup, Profile: "ab12"})
		if err != nil || r.Error != nil || r.Lookup == nil || r.Lookup.URL != recordURL {
			t.Errorf("a client that waits: %+v, %v", r, err)
		}
		wantSteps(t, s, f, "a client that waits", allSteps)
	})
}

// The service can end between any two steps. Its exception does not stay: on
// Windows it ends with the service, on Linux after a short time, and the next
// service ends it at once. The time of the lookup was saved before it could
// begin, so a service that ends again and again cannot ask again and again.
func TestCrashDuringALookup(t *testing.T) {
	integ.Need(t)
	for point, opened := range map[string]bool{
		"before the network": false, "before it is opened": false, "after it is opened": true, "before the program": true,
		"after the program": true, "before it is closed": true, "after it is closed": false,
	} {
		for _, windows := range []bool{false, true} {
			for _, next := range []bool{false, true} {
				what := fmt.Sprintf("%s, Windows %v, another service %v", point, windows, next)
				synctest.Test(t, func(t *testing.T) {
					s, f, dir := lookService(t)
					f.windows, f.crashAt = windows, point
					ended := make(chan struct{})
					go func() {
						defer close(ended)
						s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
						t.Errorf("%s: the service did not end there", what)
					}()
					<-ended
					if f.letsOut() != opened {
						t.Fatalf("%s: open is %v, so this proves nothing", what, f.letsOut())
					}
					abandon(s)
					if f.windows {
						f.end()
						if f.letsOut() {
							t.Errorf("%s: it is there after the process", what)
						}
					}
					f.crashAt = ""
					saved := point != "before the network" // when it was
					if !next {
						time.Sleep(netask.Life)
						if f.letsOut() {
							t.Errorf("%s: it stays", what)
						}
						return
					}
					s, err := Open(dir, f, t.Logf)
					ok(t, err)
					t.Cleanup(func() { s.Close() })
					wantState(t, s, StateRunning, "")
					f.tookSteps()
					wantSteps(t, s, f, what, "")
					_, err = s.ControlLookup(t.Context(), f.tailscaled(), "ab12")
					if (err == nil) == saved {
						t.Errorf("%s: asked again in the next service: %v", what, err)
					}
				})
			}
		}
	}
}

func TestLookupTime(t *testing.T) {
	for what, text := range map[string]string{
		"damaged": "{", "from a time to come": `{"at":"2200-01-01T00:00:00Z"}`,
	} {
		synctest.Test(t, func(t *testing.T) {
			s, f, dir := lookService(t)
			path := filepath.Join(dir, "lookup.json")
			ok(t, os.WriteFile(path, []byte(text), 0o600))
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
				t.Errorf("%s: it was done", what)
			}
			wantSteps(t, s, f, what, "")
			wantAfter(t, s, what, lookupEvery)
			time.Sleep(lookupEvery)
			if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err != nil {
				t.Errorf("%s: later: %v", what, err)
			}
			wantSteps(t, s, f, what, allSteps)
		})
	}

	// A time that cannot be saved means no lookup.
	synctest.Test(t, func(t *testing.T) {
		s, f, dir := lookService(t)
		ok(t, os.MkdirAll(filepath.Join(dir, "lookup.json", "x"), 0o700)) // a folder in its place
		if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err == nil {
			t.Error("it was done")
		}
		if steps := f.tookSteps(); strings.Contains(steps, "ask") || strings.Contains(steps, "open") || f.letsOut() {
			t.Errorf("%s", steps)
		}
	})
}

func TestLookupReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, dir := lookService(t)
		if _, err := s.ControlLookup(t.Context(), f.tailscaled(), "ab12"); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "lookup.json")
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		f.until = time.Now().Add(netask.Life) // a leftover
		f.mu.Unlock()
		abandon(s)
		ok(t, Reset(dir, f, t.Logf))
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the time of the lookup stays: %v", err)
		}
		if f.letsOut() || f.blocked {
			t.Errorf("way out %v, block %v", f.letsOut(), f.blocked)
		}
	})
}

// Only a proven record has a name that may be asked.
func TestControlRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, recordName)
	if _, _, err := controlRecord(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no record: %v", err)
	}
	for url, host := range map[string]string{
		recordURL: "headscale.example", "https://h.example:443": "h.example", "http://headscale:80": "headscale",
	} {
		ok(t, os.WriteFile(path, []byte(strings.Replace(goodRecord, recordURL, url, 1)), 0o600))
		if u, h, err := controlRecord(path); err != nil || u != url || h != host {
			t.Errorf("%s: %s, %s, %v", url, u, h, err)
		}
	}
	with := func(url string) string { return strings.Replace(goodRecord, recordURL, url, 1) }
	for what, text := range map[string]string{
		"nothing": "", "text": "x", "no URL": with(""),
		"an address":        with("http://192.168.1.5:8080"),
		"an IPv6 address":   with("http://[fd00::1]:8080"),
		"Tailscale's own":   with("https://controlplane.tailscale.com:443"),
		"no port":           with("http://headscale.example"),
		"another scheme":    with("ftp://headscale.example:21"),
		"a path":            with("http://headscale.example:8080/x"),
		"a user":            with("http://a@headscale.example:8080"),
		"capital letters":   with("http://Headscale.example:8080"),
		"a strange name":    with("http://head scale.example:8080"),
		"a name in Unicode": with("http://пример.example:8080"),
		"no key":            `{"url":"` + recordURL + `","address":"192.168.1.5"}`,
		"a zero key":        strings.Replace(goodRecord, goodRecord[strings.Index(goodRecord, "mkey:")+5:len(goodRecord)-2], strings.Repeat("0", 64), 1),
		"a short key":       strings.Replace(goodRecord, "mkey:e1", "mkey:", 1),
		"no address":        strings.Replace(goodRecord, "192.168.1.5", "", 1),
		"too long":          goodRecord + strings.Repeat(" ", netask.MaxLine),
	} {
		ok(t, os.WriteFile(path, []byte(text), 0o600))
		u, h, err := controlRecord(path)
		if err == nil {
			t.Errorf("%s: %s, %s", what, u, h)
		} else if e := err.Error(); strings.Contains(e, "example") || strings.Contains(e, "scale") {
			t.Errorf("%s: every user can see the name: %v", what, err)
		}
	}
	ok(t, os.Remove(path))
	ok(t, os.WriteFile(filepath.Join(dir, "other"), []byte(goodRecord), 0o600))
	if err := os.Symlink(filepath.Join(dir, "other"), path); err == nil { // Windows may not allow it
		if _, _, err := controlRecord(path); err == nil {
			t.Error("a link is followed")
		}
	}
}

// The request has its profile and nothing else has one.
func TestParseLookup(t *testing.T) {
	for line, good := range map[string]bool{
		`{"version":1,"method":"control-lookup","profile":"ab12"}`:                        true,
		`{"version":1,"method":"settings","control_lookup":true}`:                         true,
		`{"version":1,"method":"control-lookup"}`:                                         false,
		`{"version":1,"method":"control-lookup","profile":"ab12","name":"other.example"}`: false,
		`{"version":1,"method":"control-lookup","profile":"ab12","control_lookup":true}`:  false,
		`{"version":1,"method":"status","profile":"ab12"}`:                                false,
		`{"version":1,"method":"on","control_lookup":true}`:                               false,
		`{"version":2,"method":"control-lookup","profile":"ab12"}`:                        false,
	} {
		if _, e := parse([]byte(line)); (e == nil) != good {
			t.Errorf("%s: %v", line, e)
		}
	}
}

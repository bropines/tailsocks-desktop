package tunservice

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

func wantBlock(t *testing.T, s *Service, f *fake, want bool) {
	t.Helper()
	synctest.Wait()
	f.mu.Lock()
	blocked := f.blocked
	f.mu.Unlock()
	if got := s.Status().Block; blocked != want || got != map[bool]string{true: BlockOn, false: BlockOff}[want] {
		t.Fatalf("blocked %v, status %q, want %v", blocked, got, want)
	}
}

// protected returns a service with TUN and the kill switch. tailscaled has not
// said yet that no exit node is selected, so one counts as selected.
func protected(t *testing.T, dir string, f *fake) *Service {
	t.Helper()
	s := open(t, dir, f)
	on := true
	ok(t, s.Take(root, "1000"))
	ok(t, s.Settings(ann, &on, nil))
	ok(t, s.On(ann))
	wantState(t, s, StateRunning, "")
	wantCalls(t, f, "block, check, start 1000 guarded") // the block comes first
	wantBlock(t, s, f, true)
	return s
}

func TestKillSwitchIsOffByDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		f.blocked = true // a block that an old service left
		s := open(t, t.TempDir(), f)
		if st := s.Status(); st.KillSwitch || st.OnFailure != OnFailureBlock {
			t.Errorf("defaults: %+v", st)
		}
		wantCalls(t, f, "unblock")
		ok(t, s.Take(root, "1000"))
		ok(t, s.On(ann))
		wantBlock(t, s, f, false)
		f.crash()
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "tailscaled ended")
		wantBlock(t, s, f, false)
	})
}

// Whatever fails, the block stays. Only "off" takes it away.
func TestBlockStays(t *testing.T) {
	for name, fail := range map[string]func(f *fake){
		"crash":           func(f *fake) {},
		"start fails":     func(f *fake) { f.startErr = errors.New("broken") },
		"cleanup fails":   func(f *fake) { f.cleanErr = errors.New("broken") },
		"another client":  func(f *fake) { f.others = []string{"tailscale0"} },
		"unknown clients": func(f *fake) { f.othersErr = errors.New("broken") },
		"unknown process": func(f *fake) { f.aliveErr = errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := protected(t, dir, f)
				f.change(func() { fail(f); clear(f.alive) })
				for range 100 { // all attempts to start, until it gives up
					wantBlock(t, s, f, true)
					time.Sleep(time.Second)
				}
				// The service and the app end, the computer restarts.
				f.change(func() { fail(f); clear(f.alive); f.blocked = false })
				abandon(s)
				s = open(t, dir, f)
				wantBlock(t, s, f, true)
				ok(t, f.recover(s.Off(ann)))
				if got := s.Status().Block; got != BlockOff || f.blocked {
					t.Errorf("after off: %q, %v", got, f.blocked)
				}
			})
		})
	}
}

// recover ignores the failures of Off that the test made.
func (f *fake) recover(err error) error {
	if f.cleanErr != nil || f.others != nil || f.othersErr != nil || f.aliveErr != nil {
		if err == nil {
			return errors.New("Off hides a failure")
		}
		return nil
	}
	return err
}

// Only our tailscaled's own word opens the block. It is believed after a crash
// too, because tailscaled waits for the answer before it uses an exit node.
func TestExitNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		say := func(selected, lan bool) {
			t.Helper()
			ok(t, s.ExitNode(f.tailscaled(), selected, lan))
		}
		for _, p := range []Peer{ann, {ID: "1000", PID: f.pid}, {ID: "0", Admin: true}, {ID: "0", Admin: true, PID: f.pid + 1}} {
			if err := s.ExitNode(p, false, false); !errors.Is(err, ErrDenied) {
				t.Errorf("%+v said that no exit node is selected: %v", p, err)
			}
		}
		wantBlock(t, s, f, true)

		say(false, false)
		wantBlock(t, s, f, false)
		say(true, false)
		wantBlock(t, s, f, true)
		say(true, true)
		say(true, true)
		say(true, false)
		say(false, true)
		wantCalls(t, f, "unblock, block, block but the LAN, block, unblock")

		// A crash without an exit node: nothing to protect.
		f.crash()
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "tailscaled ended")
		wantBlock(t, s, f, false)
		time.Sleep(time.Minute)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "check, start 1000 guarded")
		// A crash with one, and then a restart of the computer.
		say(true, true)
		f.crash()
		time.Sleep(time.Minute)
		if st := s.Status(); st.Block != BlockOn || !st.BlockLAN {
			t.Errorf("after a crash: %+v", st)
		}
		abandon(s)
		f.change(func() { clear(f.alive); f.blocked, f.lan = false, false })
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "block but the LAN, check, start 1000 guarded")
		say(true, true) // it still knows the exit node
		say(false, false)
		wantCalls(t, f, "unblock")
		abandon(s)
		f.change(func() { clear(f.alive) })
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "check, start 1000 guarded")
		wantBlock(t, s, f, false)

		// Another owner's tailscaled has said nothing yet.
		on := true
		ok(t, s.Take(root, "1001"))
		ok(t, s.Settings(ben, &on, nil))
		ok(t, s.On(ben))
		wantState(t, s, StateRunning, "")
		wantBlock(t, s, f, true)
	})
}

// A new tailscaled that has lost the choice, such as with its file, says that
// none is selected. Nobody chose that, so the block stays and says why.
func TestExitNodeLost(t *testing.T) {
	for name, leave := range map[string]struct {
		do    func(t *testing.T, s *Service, f *fake)
		block bool
	}{
		"another exit node": {func(t *testing.T, s *Service, f *fake) {
			ok(t, s.ExitNode(f.tailscaled(), true, false))
		}, true},
		"another one, and then none": {func(t *testing.T, s *Service, f *fake) {
			ok(t, s.ExitNode(f.tailscaled(), true, false))
			ok(t, s.ExitNode(f.tailscaled(), false, false))
		}, false},
		"off and on": {func(t *testing.T, s *Service, f *fake) {
			ok(t, s.Off(ann))
			wantBlock(t, s, f, false)
			ok(t, s.On(ann))
			wantState(t, s, StateRunning, "")
			wantBlock(t, s, f, true) // until the new one has spoken
			ok(t, s.ExitNode(f.tailscaled(), false, false))
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := protected(t, dir, f)
				// CONTROL: the same tailscaled may stop using it, also if
				// the service was started again in between.
				ok(t, s.ExitNode(f.tailscaled(), true, false))
				abandon(s)
				s = open(t, dir, f)
				wantState(t, s, StateRunning, "")
				ok(t, s.ExitNode(f.tailscaled(), false, false))
				wantBlock(t, s, f, false)
				ok(t, s.ExitNode(f.tailscaled(), true, false))

				for range 2 { // the second one knows nothing either
					f.crash()
					time.Sleep(time.Minute)
					wantState(t, s, StateRunning, "")
					if w := s.Status().Warning; s.exit.Lost == (w == "") {
						t.Errorf("lost %v, warning %q", s.exit.Lost, w)
					}
					for range 2 {
						ok(t, s.ExitNode(f.tailscaled(), false, false))
						wantBlock(t, s, f, true)
					}
					time.Sleep(pollEvery + time.Millisecond)
					if st := s.Status(); !strings.Contains(st.Warning, "Select an exit node again") || st.WarningCode != WarningExitLost {
						t.Errorf("warning %q, code %q", st.Warning, st.WarningCode)
					}
				}
				// Also after a restart of the service with the same tailscaled.
				abandon(s)
				s = open(t, dir, f)
				wantState(t, s, StateRunning, "")
				ok(t, s.ExitNode(f.tailscaled(), false, false))
				time.Sleep(pollEvery + time.Millisecond)
				wantBlock(t, s, f, true)
				if w := s.Status().Warning; !strings.Contains(w, "Select an exit node again") {
					t.Errorf("warning after a restart of the service: %q", w)
				}

				leave.do(t, s, f)
				time.Sleep(pollEvery + time.Millisecond)
				wantBlock(t, s, f, leave.block)
				if st := s.Status(); st.Warning != "" || st.WarningCode != "" {
					t.Errorf("warning at the end: %q, code %q", st.Warning, st.WarningCode)
				}
			})
		})
	}
}

// If it cannot be written down that an exit node is selected now, tailscaled
// must not use it: the old file would open the block after a restart.
func TestExitNodeNotRecorded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		path, old := filepath.Join(dir, "exit.json"), filepath.Join(dir, "old")
		// Like a full disk, but the file cannot be deleted either. A folder
		// that is not empty does that on every system, also for root.
		jam := func() {
			t.Helper()
			ok(t, os.Rename(path, old))
			ok(t, os.MkdirAll(filepath.Join(path, "in the way"), 0o700))
			if err := writeJSON(path, s.exit); err == nil {
				t.Fatal("this checks nothing: the file can be written")
			}
			if err := os.Remove(path); err == nil {
				t.Fatal("this checks nothing: what is there can be deleted")
			}
		}
		ok(t, s.ExitNode(f.tailscaled(), false, false))
		jam()
		for try := range 5 { // tailscaled asks so often before it gives up
			if err := s.ExitNode(f.tailscaled(), true, false); err == nil || !strings.Contains(err.Error(), "could not be recorded") {
				t.Errorf("try %d: the exit node may be used: %v", try+1, err)
			}
		}
		wantBlock(t, s, f, true) // this service knows it
		// The other way round the old file is the more careful one.
		ok(t, os.RemoveAll(path))
		ok(t, os.Rename(old, path))
		ok(t, s.ExitNode(f.tailscaled(), true, false))
		next := newService(dir, f, t.Logf)
		if next.loadExit(); next.exit.Owner != ann.ID || next.exit.None {
			t.Errorf("the exit node may be used, but the next service reads %+v", next.exit)
		}
		jam()
		ok(t, s.ExitNode(f.tailscaled(), false, false))
		wantBlock(t, s, f, false)
	})
}

// A tailscaled without the kill switch selects exit nodes without asking. So
// what an earlier one said must not open the block when the switch comes back.
func TestExitNodeForgottenWithoutKillSwitch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		ok(t, s.ExitNode(f.tailscaled(), false, false))
		wantBlock(t, s, f, false)
		on, off := true, false
		ok(t, s.Settings(ann, &off, nil))
		wantState(t, s, StateRunning, "")
		if _, err := os.Stat(filepath.Join(dir, "exit.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the old word is still there: %v", err)
		}
		f.took()
		ok(t, s.Settings(ann, &on, nil))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "block, stop, check, start 1000 guarded") // the block first
		wantBlock(t, s, f, true)
	})
}

// Another program may delete all firewall rules. The block comes back, and
// the status says that it was gone.
func TestBlockIsPutBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := protected(t, t.TempDir(), f)
		f.change(func() { f.blocked = false })
		f.events <- struct{}{}
		wantBlock(t, s, f, true)
		if note := s.Status().BlockNote; !strings.Contains(note, "(1 times") || !strings.Contains(note, "it was put back") {
			t.Errorf("note %q", note)
		}
		// A change that nothing reported, and to the wrong kind.
		f.change(func() { f.lan = true })
		time.Sleep(verifyEvery + time.Millisecond)
		wantBlock(t, s, f, true)
		if f.lan || !strings.Contains(s.Status().BlockNote, "(2 times") {
			t.Errorf("LAN %v, note %q", f.lan, s.Status().BlockNote)
		}
		wantCalls(t, f, "block")
		// It never comes back after "off".
		ok(t, s.Off(ann))
		f.events <- struct{}{}
		time.Sleep(time.Minute)
		wantBlock(t, s, f, false)
		if note := s.Status().BlockNote; note != "" {
			t.Errorf("note after off: %q", note)
		}
	})
}

// Before tailscaled may use an exit node, the service looks at the system's
// block, not only at its own status: the block may have been removed since.
func TestExitNodeLooksAtTheBlock(t *testing.T) {
	for name, c := range map[string]struct {
		set    func(f *fake)
		calls  string
		refuse string // in the error, "" if the exit node may be used
		block  string
	}{
		"CONTROL: it is there":       {func(f *fake) {}, "", "", BlockOn},
		"removed":                    {func(f *fake) { f.blocked = false }, "block", "", BlockOn},
		"the local network was open": {func(f *fake) { f.lan = true }, "block", "", BlockOn},
		"removed, and it cannot be put back": {func(f *fake) {
			f.blocked, f.blockErr = false, errors.New("no firewall")
		}, "", "no firewall", BlockUnknown},
		"the local network stays open": {func(f *fake) {
			f.lan, f.blockErr = true, errors.New("no firewall")
		}, "", "no firewall", BlockUnknown},
		"removed, and Block says that it worked": {func(f *fake) {
			f.blocked, f.lies = false, true
		}, "", "not there after", BlockUnknown},
		"it cannot be read": {func(f *fake) {
			f.blocked, f.lookErr = false, errors.New("no answer")
		}, "", "no answer", BlockUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFake()
				s := protected(t, t.TempDir(), f)
				ok(t, s.ExitNode(f.tailscaled(), true, false))
				f.change(func() { c.set(f); f.looks = 0 })
				err := s.ExitNode(f.tailscaled(), true, false) // nothing reported the change
				if c.refuse == "" && err != nil || c.refuse != "" && (err == nil || !strings.Contains(err.Error(), c.refuse)) {
					t.Errorf("the answer to tailscaled: %v", err)
				}
				st := s.Status()
				// Only what another program did has the code, and it stays
				// while the block cannot be put back.
				code := ""
				if c.block == BlockUnknown && name != "it cannot be read" {
					code = BlockOtherProgram
				}
				if st.BlockCode != code {
					t.Errorf("the code is %q, want %q", st.BlockCode, code)
				}
				if code != "" && f.blockErr != nil {
					if err := s.guard(s.spoken); err == nil || s.Status().BlockCode != code {
						t.Errorf("after the next attempt: %v, code %q", err, s.Status().BlockCode)
					}
					f.change(func() {})
				}
				if st.Block != c.block || c.refuse != "" && !strings.Contains(st.BlockNote, "may not use the exit node") {
					t.Errorf("status %+v", st)
				}
				looks := 0
				if calls := f.change(func() { looks = f.looks }); calls != c.calls || looks == 0 {
					t.Errorf("calls %q, want %q; it looked %d times", calls, c.calls, looks)
				}
				// Without an exit node nothing has to be confirmed.
				f.change(func() { f.blockErr = nil })
				ok(t, s.ExitNode(f.tailscaled(), false, false))
			})
		})
	}
}

// Boot is the block before the network at the start of the computer.
func TestBoot(t *testing.T) {
	const on = `{"version":1,"owner":"1000","enabled":true,"kill_switch":true,"on_failure":"block"}`
	for name, c := range map[string]struct{ state, exit, want string }{
		"nothing installed":    {"", "", ""},
		"exit node not known":  {on, "", "block"},
		"exit node":            {on, `{"owner":"1000"}`, "block"},
		"exit node and LAN":    {on, `{"owner":"1000","lan":true}`, "block but the LAN"},
		"no exit node":         {on, `{"owner":"1000","none":true}`, ""},
		"another owner's word": {on, `{"owner":"1001","none":true}`, "block"},
		"damaged word":         {on, `{"owner":"1000","none":tr`, "block"},
		"damaged settings":     {`{"version":1,`, `{"owner":"1000","none":true}`, "block"},
		"TUN is off":           {`{"version":1,"owner":"1000","kill_switch":true,"on_failure":"block"}`, "", ""},
		"no kill switch":       {`{"version":1,"owner":"1000","enabled":true,"kill_switch":false,"on_failure":"block"}`, "", ""},
		"direct":               {`{"version":1,"owner":"1000","enabled":true,"kill_switch":true,"on_failure":"direct"}`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir, f := t.TempDir(), newFake()
			for file, text := range map[string]string{"state.json": c.state, "exit.json": c.exit} {
				if text != "" {
					ok(t, os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600))
				}
			}
			ok(t, Boot(dir, f, t.Logf))
			if got := f.took(); got != c.want {
				t.Errorf("calls %q, want %q", got, c.want)
			}
			f.blockErr = errors.New("no firewall")
			if err := Boot(dir, f, t.Logf); (err != nil) != (c.want != "") {
				t.Errorf("a failure: %v", err)
			}
		})
	}
}

// Linux gives the number of a deleted user to the next new one. They must get
// neither TUN nor a way out of the old owner's block.
func TestOwnerGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		f.change(func() { f.names["1000"] = "eve" })
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateFailed, "gone or belongs to someone else")
		wantCalls(t, f, "stop")
		denied := func() {
			t.Helper()
			off := false
			for _, err := range []error{s.On(ann), s.Off(ann), s.Settings(ann, &off, nil)} {
				if !errors.Is(err, ErrDenied) {
					t.Errorf("the new user is taken for the owner: %v", err)
				}
			}
			wantState(t, s, StateFailed, "gone or belongs to someone else")
			wantCalls(t, f, "")
			wantBlock(t, s, f, true)
		}
		denied()
		f.change(func() { f.names["1000"] = "ann" }) // the same name again proves nothing
		denied()
		abandon(s)
		s = open(t, dir, f)
		denied()
		ok(t, s.Take(root, "1000"))
		wantBlock(t, s, f, false)
		ok(t, s.On(ann))
		wantState(t, s, StateRunning, "")
	})
}

func TestOwnerGoneWhileOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := open(t, dir, f)
		ok(t, s.Take(root, "1000"))
		f.change(func() { delete(f.names, "1000") })
		if err := s.On(ann); !errors.Is(err, ErrDenied) {
			t.Errorf("a deleted user turned TUN on: %v", err)
		}
		f.change(func() { f.names["1000"] = "ann"; f.accountErr = errors.New("no list") })
		if err := s.Take(root, "1000"); err == nil {
			t.Error("an owner was chosen without knowing the account")
		}
		f.change(func() { f.accountErr = nil })
		if err := s.On(ann); !errors.Is(err, ErrDenied) || s.Status().Enabled {
			t.Errorf("the user with the old name turned TUN on: %v", err)
		}
		wantCalls(t, f, "")

		// A user that the system does not list cannot be watched.
		f.change(func() { delete(f.names, "1001") })
		ok(t, s.Take(root, "1001"))
		ok(t, s.On(ben))
		f.change(func() { f.names["1001"] = "eve" })
		time.Sleep(time.Minute)
		wantState(t, s, StateRunning, "")
		ok(t, s.Off(ben))
	})
}

func TestDirect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := protected(t, t.TempDir(), f)
		direct, block, other, off := OnFailureDirect, OnFailureBlock, "other", false
		if err := s.Settings(ben, &off, &direct); !errors.Is(err, ErrDenied) {
			t.Errorf("another user changed the settings: %v", err)
		}
		if err := s.Settings(ann, &off, &other); err == nil || !s.Status().KillSwitch {
			t.Errorf("a wrong value: %v, %+v", err, s.Status())
		}
		wantBlock(t, s, f, true)
		ok(t, s.Settings(ann, nil, &direct))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "unblock") // the same tailscaled goes on
		f.crash()
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "tailscaled ended")
		wantBlock(t, s, f, false)
		time.Sleep(time.Minute)
		f.took()
		ok(t, s.Settings(ann, nil, &block))
		wantCalls(t, f, "block")

		// tailscaled has its own part of the kill switch, read at its start.
		ok(t, s.Settings(ann, &off, nil))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "unblock, stop, check, cleanup, check, start 1000")
	})
}

// After it gave up, the settings change the block but start nothing.
func TestSettingsAfterFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := protected(t, t.TempDir(), f)
		f.change(func() { f.others = []string{"tailscale0"}; clear(f.alive) })
		time.Sleep(time.Minute)
		wantState(t, s, StateConflict, "tailscale0")
		f.change(func() { f.others = nil })
		direct, block := OnFailureDirect, OnFailureBlock
		ok(t, s.Settings(ann, nil, &direct))
		wantState(t, s, StateConflict, "tailscale0")
		wantCalls(t, f, "check, cleanup, unblock")
		ok(t, s.Settings(ann, nil, &block))
		wantCalls(t, f, "block")
	})
}

// The cleanup brings back the ordinary DNS, which goes around the exit node.
// So nothing but a choice of direct access may run it.
func TestNoCleanupWhileBlocking(t *testing.T) {
	integ.Need(t)
	direct := OnFailureDirect
	for name, choose := range map[string]func(dir string, f *fake, s *Service) error{
		"off":    func(_ string, _ *fake, s *Service) error { return s.Off(ann) },
		"take":   func(_ string, _ *fake, s *Service) error { return s.Take(root, "1001") },
		"direct": func(_ string, _ *fake, s *Service) error { return s.Settings(ann, nil, &direct) },
		"uninstall": func(dir string, f *fake, s *Service) error {
			abandon(s)
			return Reset(dir, f, t.Logf)
		},
	} {
		for _, fails := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", fails"}[fails], func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					dir, f := t.TempDir(), newFake()
					s := protected(t, dir, f)
					var calls string
					never := func(when string) {
						t.Helper()
						synctest.Wait()
						if calls = f.took(); strings.Contains(calls, "cleanup") {
							t.Fatalf("%s: %s", when, calls)
						}
						wantBlock(t, s, f, true)
					}
					f.crash()
					time.Sleep(time.Minute)
					never("crash and restart")
					if !strings.Contains(calls, "start") {
						t.Fatalf("it was not started again: %s", calls)
					}
					f.change(func() { f.startErr = errors.New("broken"); clear(f.alive) })
					time.Sleep(time.Hour)
					wantState(t, s, StateFailed, "broken")
					never("gave up")
					abandon(s) // the service crashes, or the computer restarts
					s = open(t, dir, f)
					time.Sleep(time.Hour)
					never("the next service")
					ok(t, s.Close()) // an update or a shutdown
					never("a normal end")
					s = open(t, dir, f)
					time.Sleep(time.Hour)
					never("after a normal end")

					if fails {
						f.change(func() { f.cleanErr = errors.New("DNS stays") })
					}
					err := choose(dir, f, s)
					if calls := f.took(); strings.Count(calls, "cleanup") != 1 || !strings.HasSuffix(calls, "check, cleanup, unblock") {
						t.Errorf("the choice of direct access: %s", calls)
					}
					if (err != nil) != fails || fails && !strings.Contains(err.Error(), "direct access may not work") {
						t.Errorf("error %v", err)
					}
					if p := s.Status().Problem; fails && name != "uninstall" && !strings.Contains(p, "DNS stays") {
						t.Errorf("the status does not say why: %q", p)
					}
				})
			})
		}
	}
}

// Files that cannot be read never lead to a cleanup, not even at the end.
func TestNoCleanupIfUnknown(t *testing.T) {
	for _, name := range []string{"state.json", "run.json"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				abandon(protected(t, dir, f))
				f.crash()
				ok(t, os.WriteFile(filepath.Join(dir, name), []byte("{"), 0o600))
				for range 2 {
					s := open(t, dir, f)
					time.Sleep(time.Hour)
					wantState(t, s, StateFailed, name)
					wantBlock(t, s, f, true)
					if err := s.Close(); (err != nil) != (name == "run.json") {
						t.Errorf("Close: %v", err)
					}
					wantCalls(t, f, "")
				}
			})
		})
	}
}

// With a tailscaled that may still run, even "off" must not clean up.
func TestNoCleanupIfItMayRun(t *testing.T) {
	for name, fail := range map[string]func(f *fake){
		"hangs":   func(f *fake) { f.stopErr = errors.New("broken") },
		"unknown": func(f *fake) { f.aliveErr = errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFake()
				s := protected(t, t.TempDir(), f)
				f.change(func() { fail(f) })
				if err := s.Off(ann); err == nil {
					t.Error("Off hides a failure")
				}
				if calls := f.took(); strings.Contains(calls, "cleanup") {
					t.Errorf("calls: %s", calls)
				}
				wantBlock(t, s, f, false)
			})
		})
	}
}

func TestUnknownValuesBlock(t *testing.T) {
	for text, want := range map[string]bool{
		`"kill_switch":true,"on_failure":"block"`:   true,
		`"kill_switch":true,"on_failure":"direct"`:  false,
		`"kill_switch":false,"on_failure":"block"`:  false,
		`"kill_switch":false,"on_failure":"what"`:   false,
		`"kill_switch":true,"on_failure":"what"`:    true,
		`"kill_switch":true`:                        true,
		`"kill_switch":"off"`:                       true,
		`"kill_switch":0`:                           true,
		`"kill_switch":null`:                        true,
		`"on_failure":"what"`:                       true,
		`"kill_switch":"what","on_failure":"block"`: true,
	} {
		t.Run(text, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				f.startErr = errors.New("broken")
				text := `{"version":1,"owner":"1000","enabled":true,` + text + `}`
				ok(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(text), 0o600))
				s := open(t, dir, f)
				wantBlock(t, s, f, want)
			})
		})
	}
}

// If it cannot block, it changes nothing and says so.
func TestBlockFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := open(t, t.TempDir(), f)
		on := true
		ok(t, s.Take(root, "1000"))
		ok(t, s.Settings(ann, &on, nil))
		f.change(func() { f.blockErr = errors.New("no firewall") })
		ok(t, s.On(ann))
		time.Sleep(time.Hour)
		wantState(t, s, StateFailed, "no firewall")
		wantCalls(t, f, "")
		if got := s.Status().Block; got != BlockUnknown {
			t.Errorf("block %q", got)
		}
		// Off must not hide that the block may still be there.
		if err := s.Off(ann); err == nil {
			t.Error("Off hides a failure")
		}
		wantState(t, s, StateStopped, "no firewall")
		f.change(func() { f.blockErr = nil })
		ok(t, s.Off(ann))
		wantState(t, s, StateStopped, "")
		wantBlock(t, s, f, false)
	})
}

// A running tailscaled is better than none, so it goes on without the block.
func TestBlockFailsWhileRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		abandon(protected(t, dir, f))
		f.change(func() { f.blockErr = errors.New("no firewall") })
		s := open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "")
		if st := s.Status(); !strings.Contains(st.Warning, "no firewall") || st.Block != BlockUnknown {
			t.Errorf("status %+v", st)
		}
	})
}

// The block is the user's only until they turn TUN off, whatever else fails.
func TestOffAlwaysUnblocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := protected(t, t.TempDir(), f)
		f.change(func() { f.stopErr = errors.New("it hangs") })
		if err := s.Off(ann); err == nil {
			t.Error("Off hides a failure")
		}
		wantState(t, s, StateFailed, "it hangs")
		wantBlock(t, s, f, false)
	})
}

// An update or a restart of the computer ends the service on purpose.
func TestCloseKeepsTheBlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		ok(t, s.Close())
		wantCalls(t, f, "stop") // no cleanup
		wantBlock(t, s, f, true)
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		// Without an exit node there is nothing to block, also afterwards.
		ok(t, s.ExitNode(f.tailscaled(), false, false))
		f.took()
		ok(t, s.Close())
		wantCalls(t, f, "stop")
		wantBlock(t, s, f, false)
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		ok(t, s.Take(root, "1001"))
		wantBlock(t, s, f, false)
		if st := s.Status(); st.KillSwitch {
			t.Error("the new owner got the old one's settings")
		}
	})
}

func TestReset(t *testing.T) {
	for _, name := range []string{"normal", "damaged", "run.json", "run.json, running", "folder gone", "folder gone, running"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := protected(t, dir, f)
				if err := Reset(dir, f, t.Logf); err == nil {
					t.Error("it did not refuse while the service runs")
				}
				wantBlock(t, s, f, true)
				abandon(s)
				want := "stop, check, cleanup, unblock"
				switch name {
				case "damaged":
					ok(t, os.WriteFile(filepath.Join(dir, "state.json"), nil, 0o600))
				case "run.json", "run.json, running":
					ok(t, os.WriteFile(filepath.Join(dir, "run.json"), []byte("{"), 0o600))
					want = "check, cleanup, unblock"
				case "folder gone", "folder gone, running":
					dir, want = filepath.Join(dir, "gone"), "check, cleanup, unblock"
				}
				running := strings.HasSuffix(name, ", running")
				if running { // the check finds our own tailscaled
					f.change(func() { f.others = []string{"tailscaled (PID 1)"} })
					want = "check, unblock"
				}
				if err := Reset(dir, f, t.Logf); (err != nil) != running {
					t.Errorf("Reset: %v", err)
				}
				wantCalls(t, f, want)
				if running || name == "folder gone" {
					return
				}
				s = open(t, dir, f) // it does not come back
				wantState(t, s, StateStopped, "")
				wantBlock(t, s, f, false)
			})
		})
	}
}

// Even if nothing is known about the process, the user gets out.
func TestResetWithUnknownProcess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		put(t, dir, "run.json", started{Owner: "1000", Process: Process{ID: proc.ID{PID: 5, Started: "t"}}})
		f.blocked, f.aliveErr = true, errors.New("who knows")
		if err := Reset(dir, f, t.Logf); err == nil {
			t.Error("it hides a failure")
		}
		wantCalls(t, f, "unblock")
	})
}

// Reset ends a tailscaled that is certainly our own program though no
// run.json names it, and cleans up after it. Nothing else ends one.
func TestResetEndsLeftover(t *testing.T) {
	ours := Process{ID: proc.ID{PID: 9, Started: "t"}}
	leftover := func() *fake {
		f := newFake()
		f.blocked, f.alive[9], f.left = true, true, []Process{ours}
		f.othersErr = errors.Join(ErrLeftover, errors.New("tailscaled (PID 9)"))
		return f
	}
	for _, name := range []string{"normal", "folder gone", "beside another client", "it does not end", "not known"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), leftover()
				want, fails, ended := "stop, check, cleanup, unblock", false, true
				switch name {
				case "folder gone":
					dir = filepath.Join(dir, "gone")
				case "beside another client": // ours is ended, but nothing is cleaned up
					f.others, f.othersErr = []string{"tailscaled (PID 9)", "the official client"}, nil
					want, fails = "stop, check, unblock", true
				case "it does not end":
					f.stopErr = errors.New("no")
					want, fails, ended = "stop, unblock", true, false
				case "not known":
					f.leftErr = errors.New("no list")
					want, fails, ended = "unblock", true, false
				}
				if err := Reset(dir, f, t.Logf); (err != nil) != fails {
					t.Errorf("Reset: %v", err)
				}
				wantCalls(t, f, want)
				if f.alive[9] == ended {
					t.Errorf("our tailscaled runs: %v", f.alive[9])
				}
				if _, err := os.Stat(filepath.Join(dir, "run.json")); ended && !fails && err == nil {
					t.Error("run.json stayed after the cleanup")
				}
			})
		})
	}
	// CONTROL: a tailscaled that is not certainly ours is never ended.
	synctest.Test(t, func(t *testing.T) {
		f := leftover()
		f.left, f.others, f.othersErr = nil, []string{"tailscaled (PID 9)"}, nil
		ok(t, Reset(t.TempDir(), f, t.Logf)) // nothing of ours was there to clean up
		wantCalls(t, f, "unblock")
		if !f.alive[9] {
			t.Error("another program's tailscaled was ended")
		}
	})
	// CONTROL: the service itself waits for a leftover and never ends it.
	synctest.Test(t, func(t *testing.T) {
		f := leftover()
		s := open(t, t.TempDir(), f)
		ok(t, s.Take(root, "1000"))
		ok(t, s.On(ann))
		time.Sleep(time.Hour)
		wantState(t, s, StateFailed, "has not ended yet")
		if calls := f.took(); strings.Contains(calls, "stop") || !f.alive[9] {
			t.Errorf("the service ended a leftover: %s", calls)
		}
	})
}

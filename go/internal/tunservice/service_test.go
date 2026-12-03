package tunservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// fake is a computer. calls has what was done to it, in order.
type fake struct {
	mu                            sync.Mutex
	calls                         []string
	others                        []string
	othersErr, aliveErr, cleanErr error
	startErr, stopErr             error
	blockErr, accountErr          error
	lookErr                       error
	blocked, lan                  bool
	lies                          bool // Block says that it worked and changes nothing
	looks                         int  // calls of Blocking; they change nothing, so they are not in calls
	pid                           int
	alive                         map[int]bool
	names                         map[string]string // accounts by ID
	events                        chan struct{}
	left                          []Process // tailscaleds that are certainly ours
	leftErr                       error
	onStart, onStop, onCleanup    func()        // called with mu
	onBlock                       func(on bool) // called with mu by Block and Unblock
}

func (f *fake) Account(id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.names[id], f.accountErr
}

func (f *fake) Blocking() (on, lan bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.looks++
	if f.lookErr != nil {
		return false, false, f.lookErr
	}
	return f.blocked, f.lan, nil
}

func (f *fake) BlockEvents(context.Context) <-chan struct{} { return f.events }

// tailscaled is the running one as the service's socket sees it.
func (f *fake) tailscaled() Peer {
	f.mu.Lock()
	defer f.mu.Unlock()
	return Peer{ID: "0", Admin: true, PID: f.pid}
}

func (f *fake) CheckUser(id string) error {
	if id != "1000" && id != "1001" {
		return errors.New("bad user")
	}
	return nil
}

func (f *fake) Others(own int) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if own == 0 {
		f.calls = append(f.calls, "check")
	}
	return f.others, f.othersErr
}

func (f *fake) Leftovers() ([]Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.left), f.leftErr
}

func (f *fake) Cleanup() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "cleanup")
	if f.onCleanup != nil {
		f.onCleanup()
	}
	return f.cleanErr
}

func (f *fake) Block(lan bool) error { return f.setBlock(true, lan) }
func (f *fake) Unblock() error       { return f.setBlock(false, false) }

func (f *fake) setBlock(on, lan bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.onBlock != nil {
		f.onBlock(on)
	}
	if f.blockErr == nil && !f.lies && (f.blocked != on || f.lan != lan) {
		f.blocked, f.lan = on, lan
		call := map[bool]string{true: "block", false: "unblock"}[on]
		if lan {
			call += " but the LAN"
		}
		f.calls = append(f.calls, call)
	}
	return f.blockErr
}

func (f *fake) Start(owner string, killSwitch, ssh bool) (Process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if killSwitch {
		owner += " guarded"
	}
	if ssh {
		owner += " with SSH"
	}
	f.calls = append(f.calls, "start "+owner)
	if f.onStart != nil {
		f.onStart()
	}
	if f.startErr != nil {
		return Process{}, f.startErr
	}
	f.pid++
	f.alive[f.pid] = true
	return Process{ID: proc.ID{PID: f.pid, Started: "t"}}, nil
}

func (f *fake) Alive(p Process) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.alive[p.PID], f.aliveErr
}

func (f *fake) Stop(p Process) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "stop")
	if f.onStop != nil {
		f.onStop()
	}
	if f.stopErr == nil {
		delete(f.alive, p.PID)
		f.left = slices.DeleteFunc(f.left, func(l Process) bool { return l == p })
		if len(f.left) == 0 && errors.Is(f.othersErr, ErrLeftover) {
			f.othersErr = nil
		}
	}
	return f.stopErr
}

// change changes the computer and returns the calls until then.
func (f *fake) change(c func()) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := strings.Join(f.calls, ", ")
	f.calls = nil
	c()
	return calls
}

func (f *fake) took() string { return f.change(func() {}) }

func (f *fake) crash() { f.change(func() { clear(f.alive) }) }

var (
	ann  = Peer{ID: "1000"}
	ben  = Peer{ID: "1001"}
	root = Peer{ID: "0", Admin: true}
)

func newFake() *fake {
	return &fake{alive: map[int]bool{}, names: map[string]string{"1000": "ann", "1001": "ben"}, events: make(chan struct{}, 1)}
}

func open(t *testing.T, dir string, f *fake) *Service {
	t.Helper()
	s, err := Open(dir, f, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// abandon ends s like a crash: nothing is stopped, cleaned up or recorded.
func abandon(s *Service) {
	if s.done != nil {
		s.cancel()
		<-s.done
		s.done = nil
	}
	s.unkeep()
	<-s.kept
	s.closed = true
	s.lock.Close()
}

func put(t *testing.T, dir, name string, v any) {
	t.Helper()
	if err := writeJSON(filepath.Join(dir, name), v); err != nil {
		t.Fatal(err)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantState(t *testing.T, s *Service, state, problem string) {
	t.Helper()
	synctest.Wait()
	st := s.Status()
	if st.State != state || !strings.Contains(st.Problem, problem) || problem == "" && st.Problem != "" {
		t.Fatalf("state %q, problem %q; want %q, %q", st.State, st.Problem, state, problem)
	}
}

func wantCalls(t *testing.T, f *fake, want string) {
	t.Helper()
	synctest.Wait()
	if got := f.took(); got != want {
		t.Fatalf("calls: %s\nwant:  %s", got, want)
	}
}

// running returns a service where ann has turned TUN on.
func running(t *testing.T, dir string, f *fake) *Service {
	t.Helper()
	s := open(t, dir, f)
	ok(t, s.Take(root, "1000"))
	ok(t, s.On(ann))
	wantState(t, s, StateRunning, "")
	wantCalls(t, f, "check, start 1000")
	return s
}

func TestOnAndOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := running(t, dir, f)
		ok(t, s.On(ann)) // it already runs
		wantCalls(t, f, "")
		ok(t, s.Off(ann))
		wantState(t, s, StateStopped, "")
		wantCalls(t, f, "stop, check, cleanup")
		ok(t, s.Off(ann))
		wantCalls(t, f, "") // there is nothing left to clean up

		// The stop is final, also for the next service.
		ok(t, s.Close())
		s = open(t, dir, f)
		wantState(t, s, StateStopped, "")
		wantCalls(t, f, "")
		if st := s.Status(); st.Owner != "1000" || st.Enabled {
			t.Errorf("status %+v", st)
		}
	})
}

func TestWhoMayControl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := open(t, t.TempDir(), f)
		denied := func(err error) {
			t.Helper()
			if !errors.Is(err, ErrDenied) {
				t.Errorf("%v, want a refusal", err)
			}
		}
		// Without an owner nobody can turn it on, also one without an ID.
		for _, p := range []Peer{ann, root, {}} {
			denied(s.On(p))
			denied(s.Off(p))
		}
		denied(s.Take(ann, "1000"))
		if err := s.Take(root, "../x"); err == nil {
			t.Error("a bad user became the owner")
		}
		ok(t, s.Take(root, "1000"))
		ok(t, s.On(ann))
		wantCalls(t, f, "check, start 1000")
		// Not even an administrator, without taking it over.
		for _, p := range []Peer{ben, root, {}} {
			denied(s.On(p))
			denied(s.Off(p))
		}
		denied(s.Take(ben, "1001"))
		ok(t, s.Take(root, "1000")) // the same owner: nothing happens
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "")

		// A takeover turns it off. The new owner starts with another state.
		ok(t, s.Take(root, "1001"))
		wantState(t, s, StateStopped, "")
		wantCalls(t, f, "stop, check, cleanup")
		denied(s.On(ann))
		denied(s.Off(ann))
		ok(t, s.On(ben))
		wantCalls(t, f, "check, start 1001")
	})
}

// A request that waits for a takeover must be checked against the new owner.
func TestRequestDuringTakeover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := running(t, t.TempDir(), f)
		f.mu.Lock()
		took, on := make(chan error, 1), make(chan error, 1)
		f.onCleanup = func() {
			go func() { on <- s.On(ann) }()
		}
		f.mu.Unlock()
		go func() { took <- s.Take(root, "1001") }()
		ok(t, <-took)
		if err := <-on; !errors.Is(err, ErrDenied) {
			t.Errorf("the old owner turned TUN on again: %v", err)
		}
	})
}

// Nothing may be started or cleaned up next to another client.
func TestOtherClient(t *testing.T) {
	for name, set := range map[string]func(f *fake){
		"runs":    func(f *fake) { f.others = []string{"tailscaled (PID 7)"} },
		"unknown": func(f *fake) { f.othersErr = errors.New("no list") },
	} {
		want := map[string]string{"runs": "tailscaled (PID 7)", "unknown": "no list"}[name]
		free := func(f *fake) { f.others, f.othersErr = nil, nil }
		t.Run("before the start, "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFake()
				s := open(t, t.TempDir(), f)
				set(f)
				ok(t, s.Take(root, "1000"))
				ok(t, s.On(ann))
				wantState(t, s, StateConflict, want)
				wantCalls(t, f, "check")
				f.change(func() { free(f) })
				time.Sleep(time.Hour) // it must not start by itself
				wantState(t, s, StateConflict, want)
				wantCalls(t, f, "")
				ok(t, s.On(ann))
				wantState(t, s, StateRunning, "")
			})
		})
		t.Run("after a crash, "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFake()
				s := running(t, t.TempDir(), f)
				f.change(func() { set(f); clear(f.alive) })
				time.Sleep(time.Minute)
				wantState(t, s, StateConflict, want)
				wantCalls(t, f, "check")
				f.change(func() { free(f) })
				ok(t, s.Off(ann)) // the cleanup was not forgotten
				wantState(t, s, StateStopped, "")
				wantCalls(t, f, "check, cleanup")
			})
		})
		t.Run("at the stop, "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := running(t, dir, f)
				f.change(func() { set(f) })
				if err := s.Off(ann); err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("Off: %v", err)
				}
				wantState(t, s, StateStopped, want)
				wantCalls(t, f, "stop, check")
				abandon(s)
				f.change(func() { free(f) })
				s = open(t, dir, f)
				wantState(t, s, StateStopped, "")
				wantCalls(t, f, "check, cleanup")
			})
		})
		t.Run("later, "+name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFake()
				s := running(t, t.TempDir(), f)
				f.change(func() { set(f) })
				time.Sleep(othersEvery + 2*pollEvery)
				wantState(t, s, StateRunning, "")
				if w := s.Status().Warning; !strings.Contains(w, want) {
					t.Errorf("warning %q", w)
				}
				f.change(func() { free(f) })
				time.Sleep(othersEvery + 2*pollEvery)
				if w := s.Status().Warning; w != "" {
					t.Errorf("an old warning stays: %q", w)
				}
				wantCalls(t, f, "")
			})
		})
	}
}

// The other client may start while the cleanup runs.
func TestOtherClientDuringCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Enabled: true})
		put(t, dir, "run.json", started{Owner: "1000"})
		f.onCleanup = func() { f.others = []string{"tailscale0"} }
		s := open(t, dir, f)
		wantState(t, s, StateConflict, "tailscale0")
		wantCalls(t, f, "check, cleanup, check")
	})
}

func TestCrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := running(t, t.TempDir(), f)
		f.crash()
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "tailscaled ended")
		wantCalls(t, f, "check, cleanup") // at once, not only before the start
		time.Sleep(2 * time.Second)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "check, start 1000")

		// Off while it waits.
		f.crash()
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "tailscaled ended")
		wantCalls(t, f, "check, cleanup")
		ok(t, s.Off(ann))
		time.Sleep(time.Hour)
		wantState(t, s, StateStopped, "")
		wantCalls(t, f, "")
	})
}

func TestGivesUp(t *testing.T) {
	for name, set := range map[string]func(f *fake){
		"start":   func(f *fake) { f.startErr = errors.New("broken") },
		"cleanup": func(f *fake) { f.cleanErr = errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Enabled: true})
				put(t, dir, "run.json", started{Owner: "1000"})
				set(f)
				s := open(t, dir, f)
				time.Sleep(time.Hour)
				wantState(t, s, StateFailed, "broken")
				calls := f.change(func() { f.startErr, f.cleanErr = nil, nil })
				if n := strings.Count(calls, "start "); name == "start" && n != maxRestarts+1 || name == "cleanup" && n != 0 {
					t.Errorf("%d starts: %s", n, calls)
				}
				ok(t, s.On(ann))
				wantState(t, s, StateRunning, "")
			})
		})
	}
}

func TestCleanupFailsAtStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := running(t, t.TempDir(), f)
		f.change(func() { f.cleanErr = errors.New("DNS stays") })
		if err := s.Off(ann); err == nil {
			t.Error("a failed cleanup is not an error")
		}
		wantState(t, s, StateStopped, "DNS stays")
		f.change(func() { f.cleanErr = nil })
		ok(t, s.Off(ann)) // tries again
		wantState(t, s, StateStopped, "")
		wantCalls(t, f, "check, cleanup")
	})
}

// What a new service does with the tailscaled that the last one left.
func TestFindsProcess(t *testing.T) {
	for _, c := range []struct {
		name, owner  string // who wants it on, "" if it is off
		alive        bool
		aliveErr     error
		calls, state string
	}{
		{"goes on", "1000", true, nil, "", StateRunning},
		{"ended", "1000", false, nil, "check, cleanup, check, start 1000", StateRunning},
		{"another owner", "1001", true, nil, "stop, check, cleanup, check, start 1001", StateRunning},
		{"stop not finished", "", true, nil, "stop, check, cleanup", StateStopped},
		{"cleanup not finished", "", false, nil, "check, cleanup", StateStopped},
		{"unknown, on", "1000", false, errors.New("who knows"), "", StateFailed},
		{"unknown, off", "", false, errors.New("who knows"), "", StateFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				f.pid, f.alive[5], f.aliveErr = 5, c.alive, c.aliveErr
				w := wanted{Version: formatVersion, Owner: c.owner, Enabled: true}
				if c.owner == "" {
					w = wanted{Version: formatVersion, Owner: "1000"}
				}
				put(t, dir, "state.json", w)
				put(t, dir, "run.json", started{Owner: "1000", Process: Process{ID: proc.ID{PID: 5, Started: "t"}}})
				s := open(t, dir, f)
				synctest.Wait()
				if st := s.Status().State; st != c.state {
					t.Errorf("state %s, want %s: %s", st, c.state, s.Status().Problem)
				}
				wantCalls(t, f, c.calls)
			})
		})
	}
}

func TestStopFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := running(t, t.TempDir(), f)
		f.change(func() { f.stopErr = errors.New("it hangs") })
		if err := s.Off(ann); err == nil {
			t.Error("no error")
		}
		wantState(t, s, StateFailed, "it hangs")
		wantCalls(t, f, "stop") // no cleanup under a running tailscaled
		f.change(func() { f.stopErr = nil })
		ok(t, s.Off(ann))
		wantState(t, s, StateStopped, "")
	})
}

// The wish is saved before anything is done, and an ending service keeps it.
func TestRecordedFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		var atStart, atCleanup wanted
		var run started
		read := func(name string, v any) {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || json.Unmarshal(b, v) != nil {
				t.Errorf("%s cannot be read", name)
			}
		}
		f.onStart = func() { read("state.json", &atStart); read("run.json", &run) }
		f.onCleanup = func() { read("state.json", &atCleanup) }
		s := running(t, dir, f)
		if !atStart.Enabled || run.Owner != "1000" {
			t.Errorf("at the start: %+v, %+v", atStart, run)
		}
		ok(t, s.Off(ann))
		if atCleanup.Enabled {
			t.Error("Off was not saved first")
		}
		ok(t, s.On(ann))
		synctest.Wait()
		ok(t, s.Close())
		if err := s.On(ann); err == nil {
			t.Error("a closed service turned TUN on")
		}
		f.took()
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "check, start 1000")
	})
}

// If the wish cannot be saved, nothing is done.
func TestNotSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := running(t, dir, f)
		restore := unwritable(t, filepath.Join(dir, "state.json"))
		if err := s.Take(root, "1001"); err == nil {
			t.Error("no error")
		}
		if err := s.On(ann); err != nil { // nothing new to save
			t.Error(err)
		}
		on := true
		if err := s.Settings(ann, &on, nil); err == nil {
			t.Error("no error")
		}
		wantCalls(t, f, "")
		if st := s.Status(); st.Owner != "1000" || !st.Enabled || st.KillSwitch || st.State != StateRunning {
			t.Errorf("status %+v", st)
		}
		// "off" alone is done even if it cannot be saved: the owner must
		// always get out. The error says that it may come back.
		err := s.Off(ann)
		if err == nil || !strings.Contains(err.Error(), "could not be saved") {
			t.Errorf("Off: %v", err)
		}
		wantCalls(t, f, "stop, check, cleanup")
		if st := s.Status(); st.Enabled || st.State != StateStopped || st.Block != BlockOff {
			t.Errorf("status after off: %+v", st)
		}
		restore()
		abandon(s)
		s = open(t, dir, f) // and it does come back
		wantState(t, s, StateRunning, "")
	})
}

// With the block on and a disk that is full, "off" still lifts it.
func TestOffNotSavedUnblocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := protected(t, dir, f)
		f.crash()
		f.change(func() { f.startErr = errors.New("broken") })
		time.Sleep(time.Hour)
		wantBlock(t, s, f, true) // a failure keeps the block
		defer unwritable(t, filepath.Join(dir, "state.json"))()
		if err := s.Off(ann); err == nil {
			t.Error("Off hides that it was not saved")
		}
		wantBlock(t, s, f, false)
	})
}

// unwritable puts a folder in a file's place, so that nothing can be saved
// there, as on a full disk. The function it returns brings the file back.
func unwritable(t *testing.T, path string) (restore func()) {
	t.Helper()
	good, err := os.ReadFile(path)
	ok(t, err)
	ok(t, os.Remove(path))
	ok(t, os.MkdirAll(filepath.Join(path, "full"), 0o700))
	return func() {
		t.Helper()
		ok(t, os.RemoveAll(path))
		ok(t, os.WriteFile(path, good, 0o600))
	}
}

// Only an administrator may allow Tailscale SSH, and a new owner keeps it.
func TestSSH(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		s := running(t, dir, f)
		if err := s.SSH(ann, true); !errors.Is(err, ErrDenied) || s.Status().SSH {
			t.Errorf("the owner allowed SSH: %v", err)
		}
		wantCalls(t, f, "")
		ok(t, s.SSH(root, true))
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "stop, check, cleanup, check, start 1000 with SSH")
		ok(t, s.SSH(root, true)) // nothing new
		wantCalls(t, f, "")
		abandon(s)
		s = open(t, dir, f) // the same tailscaled goes on
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "")
		ok(t, s.Take(root, "1001"))
		ok(t, s.On(ben))
		wantState(t, s, StateRunning, "")
		if !s.Status().SSH || !strings.HasSuffix(f.took(), "start 1001 with SSH") {
			t.Error("SSH did not stay with the new owner")
		}
		ok(t, s.SSH(root, false))
		wantState(t, s, StateRunning, "")
		if calls := f.took(); !strings.HasSuffix(calls, "start 1001") {
			t.Errorf("SSH is still on: %s", calls)
		}
	})
}

// Right after a crash our own old tailscaled may still be ending. That is no
// other client: the service tries again by itself.
func TestLeftover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := running(t, t.TempDir(), f)
		f.change(func() { clear(f.alive); f.othersErr = fmt.Errorf("%w: tailscaled (PID 9)", ErrLeftover) })
		time.Sleep(pollEvery + time.Millisecond)
		wantState(t, s, StateWaiting, "has not ended yet")
		f.change(func() { f.othersErr = nil })
		time.Sleep(time.Minute)
		wantState(t, s, StateRunning, "")
		if calls := f.took(); !strings.HasSuffix(calls, "check, cleanup, check, start 1000") {
			t.Errorf("calls: %s", calls)
		}
		// One that stays: it gives up with the reason, and is not a conflict.
		f.change(func() { clear(f.alive); f.othersErr = fmt.Errorf("%w: tailscaled (PID 9)", ErrLeftover) })
		time.Sleep(time.Hour)
		wantState(t, s, StateFailed, "has not ended yet")
		if calls := f.took(); strings.Contains(calls, "start") || strings.Contains(calls, "cleanup") {
			t.Errorf("something was changed beside it: %s", calls)
		}
	})
}

func TestOwnerNote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := open(t, t.TempDir(), f)
		ok(t, s.Take(root, "1000"))
		if note := s.Status().OwnerNote; note != "" {
			t.Errorf("a listed owner: %q", note)
		}
		f.change(func() { delete(f.names, "1001") })
		ok(t, s.Take(root, "1001"))
		if note := s.Status().OwnerNote; !strings.Contains(note, "would not be noticed") {
			t.Errorf("an owner that the system does not list: %q", note)
		}
	})
}

// A file that cannot be understood must never count as an empty one, nor the
// kill switch in it as off.
func TestDamagedFiles(t *testing.T) {
	for _, text := range []string{
		"", "{", `{"version":2,"kill_switch":false}`, `{"version":1,"enabled":true,"kill_switch":false}`,
		`{"version":1,"owner":"../x","kill_switch":false}`, `{"version":1,"owner":"1000","on_failure":5}`,
	} {
		synctest.Test(t, func(t *testing.T) {
			dir, f := t.TempDir(), newFake()
			f.pid, f.alive[5] = 5, true
			ok(t, os.WriteFile(filepath.Join(dir, "state.json"), []byte(text), 0o600))
			put(t, dir, "run.json", started{Owner: "1000", Process: Process{ID: proc.ID{PID: 5, Started: "t"}}})
			s := open(t, dir, f)
			wantState(t, s, StateFailed, "state.json")
			wantCalls(t, f, "block")
			for _, p := range []Peer{ann, root, {}} {
				if s.On(p) == nil || s.Off(p) == nil {
					t.Errorf("%q: %+v may control it", text, p)
				}
			}
			wantCalls(t, f, "")
			// This is the way out, and it repairs the file.
			ok(t, s.Take(root, "1000"))
			wantState(t, s, StateStopped, "")
			wantCalls(t, f, "stop, check, cleanup, unblock")
			ok(t, s.On(ann))
			wantState(t, s, StateRunning, "")
		})
	}
	for _, text := range []string{"", "{}", `{"owner":"1000","pid":-1,"started":"t"}`, `{"owner":"1000","pid":5}`} {
		synctest.Test(t, func(t *testing.T) {
			dir, f := t.TempDir(), newFake()
			put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Enabled: true})
			ok(t, os.WriteFile(filepath.Join(dir, "run.json"), []byte(text), 0o600))
			s := open(t, dir, f)
			wantState(t, s, StateFailed, "run.json")
			wantCalls(t, f, "")
		})
	}
}

func TestOneService(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, newFake())
	if _, err := Open(dir, newFake(), t.Logf); err == nil {
		t.Error("two services use one folder")
	}
	ok(t, s.Close())
	open(t, dir, newFake())
}

func TestNoTemporaryFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		s := running(t, dir, newFake())
		ok(t, s.Off(ann))
		files, err := os.ReadDir(dir)
		ok(t, err)
		var names []string
		for _, f := range files {
			names = append(names, f.Name())
		}
		if !slices.Equal(names, []string{"lock", "state.json"}) {
			t.Errorf("files: %v", names)
		}
	})
}

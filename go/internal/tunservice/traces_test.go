package tunservice

import (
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

var errUnsafe = errors.New("tailscaled must be in another folder")

const nothingLeft = "tailscaled was not started, so it left nothing in the system to clean up: "

// wantProblem compares the whole text, so that nothing may stand before it.
func wantProblem(t *testing.T, s *Service, state, problem string) {
	t.Helper()
	synctest.Wait()
	if st := s.Status(); st.State != state || st.Problem != problem {
		t.Fatalf("state %q, problem %q; want %q, %q", st.State, st.Problem, state, problem)
	}
}

// The service refuses to run the program that the cleanup needs too. The only
// reason stays the first thing that is said, and nothing about traces. What
// is done is what is done after every other failed start.
func TestNeverStarted(t *testing.T) {
	for _, cleanErr := range []error{errUnsafe, errors.New("it is locked")} {
		synctest.Test(t, func(t *testing.T) {
			dir, f := t.TempDir(), newFake()
			f.startErr, f.cleanErr = NotStarted(errUnsafe), cleanErr
			want := errUnsafe.Error()
			s := open(t, dir, f)
			ok(t, s.Take(root, "1000"))
			ok(t, s.On(ann))
			wantProblem(t, s, StateWaiting, want)
			wantCalls(t, f, "check, start 1000")
			time.Sleep(time.Second)
			if cleanErr != errUnsafe {
				want += "; the cleanup failed too: it is locked"
			}
			wantProblem(t, s, StateWaiting, want)
			wantCalls(t, f, "check, cleanup")
			time.Sleep(time.Hour)
			wantProblem(t, s, StateFailed, "gave up after 6 attempts: "+want)
			wantCalls(t, f, "check, cleanup, check, cleanup, check, cleanup, check, cleanup")

			// The same for each way to end it, and for the next service.
			direct := OnFailureDirect
			if err := s.Settings(ann, nil, &direct); err == nil || err.Error() != nothingLeft+want {
				t.Errorf("Settings: %v", err)
			}
			wantCalls(t, f, "check, cleanup")
			abandon(s)
			s = open(t, dir, f)
			wantProblem(t, s, StateWaiting, want)
			if err := s.Off(ann); err == nil || err.Error() != nothingLeft+want {
				t.Errorf("Off: %v", err)
			}
			wantProblem(t, s, StateStopped, nothingLeft+want)
			wantCalls(t, f, "check, cleanup, check, cleanup")
			if err := s.Close(); err == nil || err.Error() != nothingLeft+want {
				t.Errorf("Close: %v", err)
			}
			if err := Reset(dir, f, t.Logf); err == nil || err.Error() != nothingLeft+want {
				t.Errorf("Reset: %v", err)
			}

			// Once the cleanup works, nothing is left of it.
			f.change(func() { f.startErr, f.cleanErr = nil, nil })
			s = open(t, dir, f)
			wantProblem(t, s, StateStopped, "")
			wantCalls(t, f, "check, cleanup")
			ok(t, s.On(ann))
			wantState(t, s, StateRunning, "")
			wantCalls(t, f, "check, start 1000")
		})
	}
}

// Whenever a tailscaled may have run since the last cleanup, a failed cleanup
// still says what may remain, also if the last start was refused.
func TestTracesMayRemain(t *testing.T) {
	ours := Process{ID: proc.ID{PID: 9, Started: "t"}}
	refuse := func(f *fake) { f.change(func() { f.startErr = NotStarted(errUnsafe) }) }
	// on turns TUN on without the block, unless protect says otherwise.
	on := func(t *testing.T, dir string, f *fake, protect bool) *Service {
		s := open(t, dir, f)
		ok(t, s.Take(root, "1000"))
		ok(t, s.Settings(ann, &protect, nil))
		ok(t, s.On(ann))
		synctest.Wait()
		return s
	}
	for name, prepare := range map[string]func(t *testing.T, dir string, f *fake) *Service{
		"the start failed, but it may have run": func(t *testing.T, dir string, f *fake) *Service {
			f.startErr = errors.New("ended at once")
			return on(t, dir, f, false)
		},
		"TUN worked and crashed": func(t *testing.T, dir string, f *fake) *Service {
			s := on(t, dir, f, false)
			f.change(func() { f.cleanErr = errUnsafe })
			refuse(f)
			f.crash()
			return s
		},
		// While it blocks, nothing is cleaned up before the refused start.
		"TUN worked and crashed with the block": func(t *testing.T, dir string, f *fake) *Service {
			s := on(t, dir, f, true)
			refuse(f)
			f.crash()
			return s
		},
		"the same, seen by the next service": func(t *testing.T, dir string, f *fake) *Service {
			s := on(t, dir, f, true)
			refuse(f)
			f.crash()
			time.Sleep(time.Hour)
			abandon(s)
			return open(t, dir, f)
		},
		"an earlier service crashed at the start": func(t *testing.T, dir string, f *fake) *Service {
			put(t, dir, "run.json", started{Owner: "1000"})
			put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", KillSwitch: true, Enabled: true})
			refuse(f)
			return open(t, dir, f)
		},
		"a record with a process": func(t *testing.T, dir string, f *fake) *Service {
			put(t, dir, "run.json", started{Owner: "1000", NotStarted: "no", Process: ours})
			put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Enabled: true})
			f.cleanErr = errUnsafe
			return open(t, dir, f)
		},
		"it was refused, then it ran and crashed": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			s := on(t, dir, f, true)
			f.change(func() { f.startErr = nil })
			time.Sleep(10 * time.Second)
			wantState(t, s, StateRunning, "")
			refuse(f)
			f.crash()
			return s
		},
		"after it was refused, our leftover was found": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			s := on(t, dir, f, false)
			f.change(func() { f.cleanErr, f.othersErr = errUnsafe, ErrLeftover })
			time.Sleep(time.Second)
			wantState(t, s, StateWaiting, "has not ended yet")
			f.change(func() { f.othersErr = nil })
			return s
		},
		"the same, seen by the next service, which finds nothing": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			s := on(t, dir, f, false)
			f.change(func() { f.cleanErr, f.othersErr = errUnsafe, ErrLeftover })
			time.Sleep(time.Second)
			abandon(s)
			f.change(func() { f.othersErr = nil })
			return open(t, dir, f)
		},
		"before it was refused, our leftover was found": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			f.othersErr = ErrLeftover
			s := on(t, dir, f, false)
			wantState(t, s, StateWaiting, "has not ended yet")
			f.change(func() { f.othersErr = nil })
			return s
		},
		"the same, and the next service knows it too": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			f.cleanErr, f.othersErr = errUnsafe, ErrLeftover
			s := on(t, dir, f, false)
			f.change(func() { f.othersErr = nil })
			time.Sleep(time.Hour)
			abandon(s)
			return open(t, dir, f)
		},
		"it was not known what ran": func(t *testing.T, dir string, f *fake) *Service {
			refuse(f)
			s := on(t, dir, f, false)
			f.change(func() { f.othersErr = errors.New("no list") })
			time.Sleep(time.Second)
			wantState(t, s, StateConflict, "no list")
			f.change(func() { f.othersErr = nil })
			return s
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := prepare(t, dir, f)
				f.change(func() { f.cleanErr = errUnsafe })
				time.Sleep(time.Hour)
				if err := s.Off(ann); err == nil || !strings.HasPrefix(err.Error(), notTidy+": the cleanup failed: ") {
					t.Errorf("Off: %v", err)
				}
				wantState(t, s, StateStopped, notTidy)
				// After a cleanup that worked it is certain again.
				f.change(func() { f.cleanErr, f.startErr = nil, NotStarted(errUnsafe) })
				ok(t, s.Off(ann))
				ok(t, s.On(ann))
				time.Sleep(time.Second)
				f.change(func() { f.cleanErr = errUnsafe })
				if err := s.Off(ann); err == nil || strings.Contains(err.Error(), "may remain") {
					t.Errorf("Off after a cleanup that worked: %v", err)
				}
			})
		})
	}
	// The doubt counts also if it could not be saved.
	marked := &started{Owner: "1000", NotStarted: errUnsafe.Error()}
	s := newService(t.TempDir(), newFake(), t.Logf)
	if err := untidy(notTidy, s.cleanupFailed(marked, errUnsafe)); strings.Contains(err.Error(), "may remain") {
		t.Errorf("CONTROL: %v", err)
	}
	s.doubt()
	if err := untidy(notTidy, s.cleanupFailed(marked, errUnsafe)); !strings.Contains(err.Error(), "may remain") {
		t.Errorf("a doubt that is not saved: %v", err)
	}
	// Reset looks for tailscaleds that nobody knows of.
	for name, set := range map[string]func(f *fake){
		"it ends one":     func(f *fake) { f.left, f.alive[9] = []Process{ours}, true },
		"it is not known": func(f *fake) { f.leftErr = errors.New("no list") },
	} {
		t.Run("Reset, "+name, func(t *testing.T) {
			dir, f := t.TempDir(), newFake()
			put(t, dir, "run.json", started{Owner: "1000", NotStarted: errUnsafe.Error()})
			f.cleanErr = errUnsafe
			set(f)
			for range 2 { // also the next time, when nothing is found any more
				if err := Reset(dir, f, t.Logf); err == nil || !strings.Contains(err.Error(), notTidy) {
					t.Errorf("Reset: %v", err)
				}
				f.left, f.leftErr = nil, nil
			}
		})
	}
}

// Before the start run.json must already say that one may run: the service
// can crash right after it.
func TestNotStartedIsSaidOnlyAfterwards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		f.startErr = NotStarted(errUnsafe)
		starts := 0
		f.onStart = func() {
			starts++
			b, err := os.ReadFile(filepath.Join(dir, "run.json"))
			if err != nil || strings.Contains(string(b), "not_started") {
				t.Errorf("at the start: %s, %v", b, err)
			}
		}
		s := open(t, dir, f)
		ok(t, s.Take(root, "1000"))
		on := true
		ok(t, s.Settings(ann, &on, nil))
		ok(t, s.On(ann))
		time.Sleep(time.Hour)
		if b, err := os.ReadFile(filepath.Join(dir, "run.json")); starts < 2 || err != nil || !strings.Contains(string(b), errUnsafe.Error()) {
			t.Errorf("after %d starts: %s, %v", starts, b, err)
		}
	})
}

// "waiting" and "failed" also say why the attempts began, whatever the later
// ones fail with, and the text does not grow with them.
func TestFirstReasonStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		n := 0
		f.onStart = func() {
			n++
			f.startErr = fmt.Errorf("reason %d", n)
		}
		s := open(t, t.TempDir(), f)
		ok(t, s.Take(root, "1000"))
		ok(t, s.On(ann))
		wantProblem(t, s, StateWaiting, "reason 1")
		time.Sleep(time.Second)
		wantProblem(t, s, StateWaiting, "reason 1; then: reason 2")
		time.Sleep(time.Hour)
		wantProblem(t, s, StateFailed, "gave up after 6 attempts: reason 1; then: reason 6")

		// Also if it is not known any more what runs.
		ok(t, s.On(ann))
		wantProblem(t, s, StateWaiting, "reason 7")
		f.change(func() { f.startErr, f.onStart = nil, nil })
		time.Sleep(time.Second)
		f.change(func() { f.aliveErr = errors.New("who knows") })
		time.Sleep(pollEvery)
		wantState(t, s, StateFailed, "reason 7; then: ")
		wantState(t, s, StateFailed, "who knows")

		// A crash after it ran for long is a new beginning.
		f.change(func() { f.aliveErr, f.startErr = nil, errors.New("old") })
		f.crash()
		ok(t, s.Off(ann))
		ok(t, s.On(ann))
		wantProblem(t, s, StateWaiting, "old")
		f.change(func() { f.startErr = nil })
		time.Sleep(2 * stableAfter)
		wantState(t, s, StateRunning, "")
		f.change(func() { f.cleanErr = errUnsafe; clear(f.alive) })
		time.Sleep(pollEvery)
		ended := "tailscaled ended; the cleanup failed: " + errUnsafe.Error()
		wantProblem(t, s, StateWaiting, ended)
		time.Sleep(time.Hour) // the later ones fail at the cleanup alone
		wantProblem(t, s, StateFailed, "gave up after 6 attempts: "+ended)
	})
}

// service.log shows each stop and cleanup with the time it took, and so also
// that there was none.
func TestStopsAndCleanupsAreLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		logf := func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			if line := fmt.Sprintf(format, args...); strings.HasPrefix(line, "cleanup") || strings.HasPrefix(line, "tailscaled (") {
				lines = append(lines, line)
			}
		}
		want := func(when string, want ...string) {
			t.Helper()
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(lines, want) {
				t.Errorf("%s: the log has %q, want %q", when, lines, want)
			}
			lines = nil
		}
		dir, f := t.TempDir(), newFake()
		f.onStop = func() { time.Sleep(2 * time.Second) }
		f.onCleanup = func() { time.Sleep(3 * time.Second) }
		put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Enabled: true})
		s, err := Open(dir, f, logf)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		synctest.Wait()
		wantState(t, s, StateRunning, "")
		want("a start without anything to clean up")
		f.change(func() { f.stopErr = errors.New("it hangs") })
		if err := s.Off(ann); err == nil {
			t.Error("a failed stop is not an error")
		}
		want("a stop that fails", "tailscaled (PID 1): asked to end", "tailscaled (PID 1): has not ended after 2s: it hangs")
		f.change(func() { f.stopErr, f.cleanErr = nil, errors.New("DNS stays") })
		if err := s.Off(ann); err == nil {
			t.Error("a failed cleanup is not an error")
		}
		want("a cleanup that fails", "tailscaled (PID 1): asked to end", "tailscaled (PID 1): ended after 2s",
			"cleanup: started", "cleanup: failed after 3s: DNS stays")
		f.change(func() { f.cleanErr = nil })
		ok(t, s.Off(ann))
		want("the next one", "cleanup: started", "cleanup: done after 3s")
		ok(t, s.Off(ann))
		want("nothing to clean up any more")
	})
}

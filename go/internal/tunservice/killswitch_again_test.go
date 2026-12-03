package tunservice

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// The failure on Windows in kit 8: TUN ran with the kill switch, the owner
// turned it off and at once on again, and the service ended without a line
// while it set up the block again. 50 of the 52 objects of the block were
// missing, so traffic went directly while the kill switch was on.

// TestKillSwitchOffOn is that order, also with a block or a start that fails
// for a while. The block must be on whenever the kill switch is and the
// firewall works.
func TestKillSwitchOffOn(t *testing.T) {
	for name, fail := range map[string]func(f *fake){
		"normal":      func(f *fake) {},
		"block fails": func(f *fake) { f.blockErr = errors.New("no firewall") },
		"start fails": func(f *fake) { f.startErr = errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir, f := t.TempDir(), newFake()
				s := protected(t, dir, f)
				on, off := true, false
				for range 3 {
					ok(t, s.Settings(ann, &off, nil))
					wantState(t, s, StateRunning, "")
					wantBlock(t, s, f, false)
					f.change(func() { fail(f) })
					ok(t, s.Settings(ann, &on, nil))
					time.Sleep(10 * time.Second)
					synctest.Wait()
					if st := s.Status(); f.blockErr == nil && st.Block != BlockOn || f.blockErr != nil && st.Block != BlockUnknown {
						t.Fatalf("status %+v", st)
					}
					f.change(func() { f.blockErr, f.startErr = nil, nil })
					time.Sleep(time.Minute)
					wantState(t, s, StateRunning, "")
					wantBlock(t, s, f, true)
					f.took()
				}
			})
		})
	}
}

type lines struct {
	mu   sync.Mutex
	text []string
}

func (l *lines) logf(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.text = append(l.text, fmt.Sprintf(format, a...))
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.text, "\n")
}

// panicked replaces Panicked for one test.
func panicked(t *testing.T) *lines {
	t.Helper()
	got, old := &lines{}, Panicked
	Panicked = func(text string) { got.logf("%s", text) }
	t.Cleanup(func() { Panicked = old })
	return got
}

// A panic while the block is set up again must be logged with its stack and
// end the process with an error, never silently. The next start sets up the
// block before anything else.
func TestPanicIsLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f, log := t.TempDir(), newFake(), &lines{}
		exits := panicked(t)
		s, err := Open(dir, f, log.logf)
		ok(t, err)
		on, off := true, false
		ok(t, s.Take(root, "1000"))
		ok(t, s.Settings(ann, &on, nil))
		ok(t, s.On(ann))
		ok(t, s.Settings(ann, &off, nil))
		wantState(t, s, StateRunning, "")
		f.change(func() {
			f.onBlock = func(on bool) {
				var m map[string]int
				if on {
					m["filter"]++ // a runtime error, as one in the firewall's library would be
				}
			}
		})
		ok(t, s.Settings(ann, &on, nil))
		synctest.Wait()
		text := log.String()
		if !strings.Contains(text, "panic in the start of tailscaled: assignment to entry in nil map") ||
			!strings.Contains(text, "killswitch_again_test.go") {
			t.Errorf("the log has no panic with its stack:\n%s", text)
		}
		if got := exits.String(); !strings.Contains(got, "the start of tailscaled: assignment to entry in nil map") || strings.Contains(got, "goroutine") {
			t.Errorf("the process was not ended with a short text: %q", got)
		}

		// What the service manager does next. tailscaled ended with the
		// service; state.json says that the kill switch is on.
		f.change(func() { f.onBlock = nil; clear(f.alive) })
		abandon(s)
		f.took()
		s = open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "block, check, start 1000 guarded")
	})
}

// A panic in a request is caught too. Its text is not a runtime error, so it
// does not go into the short text, which every user may read.
func TestPanicInRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f, log := t.TempDir(), newFake(), &lines{}
		exits := panicked(t)
		s, err := Open(dir, f, log.logf)
		ok(t, err)
		defer s.Close()
		on := true
		ok(t, s.Take(root, "1000"))
		ok(t, s.Settings(ann, &on, nil))
		ok(t, s.On(ann))
		wantState(t, s, StateRunning, "")
		f.change(func() {
			f.onBlock = func(on bool) {
				if !on {
					panic(`C:\Users\ben\secret.exe`)
				}
			}
		})
		ln, served := newPipes(), make(chan struct{})
		go func() {
			defer close(served)
			s.Serve(ln, func(net.Conn) (Peer, error) { return ann, nil })
		}()
		client, server := net.Pipe()
		ln.conns <- server
		go client.Write([]byte(`{"method":"off"}` + "\n"))
		io.ReadAll(client) // the connection closes without an answer
		synctest.Wait()
		if text := log.String(); !strings.Contains(text, `panic in a request: C:\Users\ben\secret.exe`) {
			t.Errorf("log %q", text)
		}
		if got := exits.String(); got != "The TUN service ended after an internal error in a request; service.log has its text and stack." {
			t.Errorf("exit %q", got)
		}
		f.change(func() { f.onBlock = nil })
		ln.Close()
		<-served
	})
}

// The kill switch is on in state.json and tailscaled ran without it, as after
// the failure in kit 8. The next service blocks first, then starts.
func TestBlockFirstAfterUnexpectedEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, f := t.TempDir(), newFake()
		put(t, dir, "state.json", wanted{Version: formatVersion, Owner: "1000", Name: "ann", Enabled: true, KillSwitch: true, OnFailure: OnFailureBlock})
		put(t, dir, "run.json", started{Owner: "1000", Process: Process{ID: proc.ID{PID: 7, Started: "t"}}})
		s := open(t, dir, f)
		wantState(t, s, StateRunning, "")
		wantCalls(t, f, "block, check, start 1000 guarded")
		wantBlock(t, s, f, true)
	})
}

// After the start has given up, the block that failed is still set up as soon
// as the firewall works again.
func TestBlockComesBackAfterGivingUp(t *testing.T) {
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
		if st := s.Status(); st.Block != BlockUnknown || !strings.Contains(st.BlockNote, "no firewall") {
			t.Errorf("status %+v", st)
		}
		f.change(func() { f.blockErr = nil })
		time.Sleep(verifyEvery + time.Millisecond)
		wantBlock(t, s, f, true)
		wantCalls(t, f, "block")
		// "off" still takes it away.
		ok(t, s.Off(ann))
		wantBlock(t, s, f, false)
	})
}

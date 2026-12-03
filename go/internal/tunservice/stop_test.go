package tunservice

import (
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// stuck is a listener whose Close waits until the test ends it.
type stuck struct {
	*pipes
	asked, end chan struct{}
}

func (l *stuck) Close() error {
	close(l.asked)
	<-l.end
	return l.pipes.Close()
}

func newPipes() *pipes {
	return &pipes{conns: make(chan net.Conn), fail: make(chan error), done: make(chan struct{})}
}

// A listener that does not close must not keep another one open, and it must
// not keep tailscaled from being ended cleanly. go-winio's had that bug.
func TestServeUntil(t *testing.T) {
	nobody := func(net.Conn) (Peer, error) { return Peer{}, ErrDenied }
	closed := func(p *pipes) bool {
		select {
		case <-p.done:
			return true
		default:
			return false
		}
	}
	synctest.Test(t, func(t *testing.T) {
		f, stop := newFake(), make(chan struct{})
		s := protected(t, t.TempDir(), f)
		first, second := &stuck{newPipes(), make(chan struct{}), make(chan struct{})}, newPipes()
		ended := make(chan struct{})
		go func() {
			s.ServeUntil(stop, nobody, first, second)
			close(ended)
		}()
		time.Sleep(time.Hour)
		select {
		case <-ended:
			t.Fatal("it has ended before the stop")
		default:
		}
		began := time.Now()
		close(stop)
		synctest.Wait()
		select {
		case <-first.asked:
		default:
			t.Error("the first listener was not closed")
		}
		if !closed(second) {
			t.Error("the first listener holds up the second one")
		}
		select {
		case <-ended:
		case <-time.After(serveGrace + time.Minute):
			t.Error("it waits for the listener that does not close")
			close(first.end) // so that the test ends
			second.Close()
			<-ended
			return
		}
		if took := time.Since(began); took != serveGrace {
			t.Errorf("it took %v", took)
		}
		ok(t, s.Close())
		if calls := f.took(); !strings.Contains(calls, "stop") || !f.blocked {
			t.Errorf("after the stop: %s; blocked %v", calls, f.blocked)
		}
		// The listener is still there, but nothing can be changed.
		if err := s.Off(ann); err == nil {
			t.Error("a request after the stop has turned the block off")
		}
		close(first.end)
	})
	// CONTROL: without one that hangs there is no wait. The same if they are
	// closed by somebody else.
	for _, byStop := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			s, stop := open(t, t.TempDir(), newFake()), make(chan struct{}, 1)
			one, two := newPipes(), newPipes()
			began := time.Now()
			if byStop {
				stop <- struct{}{} // as Windows' service manager does it
			} else {
				one.Close()
				two.Close()
			}
			s.ServeUntil(stop, nobody, one, two)
			if took := time.Since(began); took != 0 || !closed(one) || !closed(two) {
				t.Errorf("by the stop: %v, it took %v, closed %v and %v", byStop, took, closed(one), closed(two))
			}
		})
	}
}

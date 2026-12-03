package supervisor

import (
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// tailcatEvents are the latest changes of a tunnel, for its page. They are
// never written to a file, and come only from what the layer itself says
// about the tunnel. Android's appctr/tailcat.go (a9dae8cc) also keeps the
// library's log, which has addresses and keys.
type tailcatEvents []protocol.TailcatEvent

// add does nothing if only numbers have changed, such as the connections.
func (e *tailcatEvents) add(at time.Time, state, problem, path string) {
	event := protocol.TailcatEvent{State: state, Problem: cat.Clean(problem), Path: path}
	if n := len(*e); n > 0 {
		last := (*e)[n-1]
		if last.At = 0; last == event {
			return
		}
	}
	event.At = at.Unix()
	*e = append(*e, event)
	if more := len(*e) - protocol.TailcatLogSize; more > 0 {
		*e = slices.Delete(*e, 0, more)
	}
}

// Log is what this layer has seen of the tunnel.
func (t *TailcatTunnel) Log() protocol.TailcatLog {
	t.mu.Lock()
	defer t.mu.Unlock()
	return protocol.TailcatLog{Events: append([]protocol.TailcatEvent{}, t.events...)}
}

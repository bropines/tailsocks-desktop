package supervisor

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// A policy that cannot be written (a full disk, a folder without rights, on
// Windows a file that stays in use) leaves a running daemon with its last
// one. The account's settings are saved by then, so without this the app
// would show a proxy as closed that the tailnet still reaches.
//
// So for every account whose policy is not what it should be:
//
//   - Its view has protocol.Reach until a write works: the settings are shown
//     as not confirmed, with the reason.
//   - The layer tries again by itself, with a growing pause, until it works,
//     until the account is removed (it is then no longer in the list), or
//     until Close. That holds only reachMu, like every other write, and never
//     an instance's locks.
//   - If the old policy lets the tailnet reach something that the new one
//     closes, or if nobody can tell, the old file is deleted, or made empty
//     if it cannot be deleted. That needs no room on the disk. A daemon
//     without a policy that it can use closes every port of this computer to
//     its tailnet within about a second and shows its own warning (the core's
//     patch 51, loadDesktop). This is safe for every account: a daemon reads
//     only its own file, so no other tailnet is touched, and the only change
//     for this one is that it reaches less, also other programs' services
//     and a proxy that was to stay open, until the policy can be written.
//     The UDP protection of SOCKS5 is on in that state, and the proxies work
//     for this computer's own programs as when they are closed.
//   - If that is not possible either, the state is ReachMayBeOpen. A stopped
//     daemon is the one thing that is certain at once. The app says so, but
//     by default the layer does not stop it by itself: that would cut the
//     user's connections. The user can choose that it does, see reachstop.go.
//   - An old policy that opens nothing more than the new one stays: what was
//     to be opened is just not open yet (ReachNotApplied).
//
// Which daemon a new port matters to is not looked at: if the old policy
// lacks the "close" of a new account's proxy, it counts as too open, although
// that account cannot start before every policy is written.

var (
	reachRetryFirst = 500 * time.Millisecond
	reachRetryMost  = 30 * time.Second
)

// reachWatch is a part of Config. All of it is guarded by reachMu, except
// shown.
type reachWatch struct {
	failed   map[string]protocol.Reach // by account
	changed  bool                      // since the last reachTold
	retrying bool                      // retryReach runs
	closed   bool
	stop     chan struct{} // closed by Close
	work     sync.WaitGroup

	openSince map[string]time.Time // see reachstop.go

	// shown is failed for the views, which must not wait for reachMu: a write
	// can take a while, and it asks for the accounts under the server's lock.
	shown atomic.Pointer[map[string]protocol.Reach]
}

func (c *Config) logf(format string, a ...any) {
	if c.Logf != nil {
		c.Logf(format, a...)
	}
}

// reachOf is nil while the account's policy is as it should be, as far as the
// layer knows.
func (c *Config) reachOf(id string) *protocol.Reach {
	if shown := c.shown.Load(); shown != nil {
		if r, ok := (*shown)[id]; ok {
			return &r
		}
	}
	return nil
}

// setReachFailed takes the result of an updateReach and starts the retries.
// It needs reachMu.
func (c *Config) setReachFailed(failed map[string]protocol.Reach) {
	if !maps.Equal(failed, c.failed) {
		for id, r := range failed {
			if c.failed[id] != r {
				c.logf("account %s: its settings for the tailnet could not be written (%s): %s", id, r.State, r.Reason)
			}
		}
		for id := range c.failed {
			if _, still := failed[id]; !still {
				c.logf("account %s: its settings for the tailnet are written, or it is gone", id)
			}
		}
		c.failed, c.changed = failed, true
		c.shown.Store(&failed)
	}
	c.noteOpen(time.Now())
	if len(failed) == 0 || c.retrying || c.closed {
		return
	}
	if c.stop == nil {
		c.stop = make(chan struct{})
	}
	c.retrying = true
	stop := c.stop
	c.work.Go(func() { c.retryReach(stop) })
}

// reachTold needs reachMu. What it returns must be called without it: it
// tells the clients if a view has changed.
func (c *Config) reachTold() func() {
	changed := c.changed
	c.changed = false
	if !changed || c.OnChange == nil {
		return func() {}
	}
	return c.OnChange
}

// retryReach writes all policies again until none is left over.
func (c *Config) retryReach(stop chan struct{}) {
	for pause := reachRetryFirst; ; pause = min(2*pause, reachRetryMost) {
		select {
		case <-stop:
			return
		case <-time.After(pause):
		}
		c.reachMu.Lock()
		if !c.closed {
			c.updateReach(nil) // the error is in the views
			for _, id := range c.openTooLong(time.Now()) {
				if c.OnMayBeOpen != nil {
					// It waits for the account's operation, and stops it.
					c.work.Go(func() { c.OnMayBeOpen(id) })
				}
			}
		}
		done := c.closed || len(c.failed) == 0
		if done {
			c.retrying = false
		}
		told := c.reachTold()
		c.reachMu.Unlock()
		told()
		if done {
			return
		}
	}
}

// Close ends the retries. The daemons keep the policies that they have; the
// next layer writes them again when it starts.
func (c *Config) Close() {
	c.reachMu.Lock()
	if !c.closed {
		c.closed = true
		if c.stop == nil {
			c.stop = make(chan struct{})
		}
		close(c.stop)
	}
	c.reachMu.Unlock()
	c.work.Wait()
}

// notWritten says what the daemon does now, and closes everything to its
// tailnet if the old policy may be too open.
func notWritten(path string, old []byte, readErr error, want []byte, why error) protocol.Reach {
	code := cmp.Or(reason.Of(why), protocol.ReasonReachWrite)
	// Without the name of the temporary file, which is another one each time:
	// the same reason must stay the same text.
	var link *os.LinkError
	var file *fs.PathError
	switch {
	case errors.As(why, &link):
		why = link.Err
	case errors.As(why, &file):
		why = file.Err
	}
	r := protocol.Reach{
		State:      protocol.ReachMayBeOpen,
		Reason:     fmt.Sprintf("%s cannot be written: %v", path, why),
		ReasonCode: code,
	}
	was, known := readPolicy(old)
	will, _ := readPolicy(want)
	switch {
	case errors.Is(readErr, fs.ErrNotExist), readErr == nil && len(bytes.TrimSpace(old)) == 0:
		r.State = protocol.ReachAllClosed // tailscaled has nothing to go by
	case readErr == nil && known && !opensMore(was, will):
		r.State = protocol.ReachNotApplied
	case closeAll(path) == nil:
		r.State = protocol.ReachAllClosed
	}
	return r
}

// closeAll leaves the daemon without a policy that it can use.
func closeAll(path string) error {
	err := os.Remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if terr := os.Truncate(path, 0); terr != nil {
		return errors.Join(err, terr)
	}
	return nil
}

// policy is a policy as reachPolicy writes it.
type policy struct {
	strict, udpOpen bool
	open, closed    map[string]bool // "tcp 1055"
}

func (p policy) allows(port string) bool {
	if p.strict {
		return p.open[port]
	}
	return !p.closed[port]
}

// readPolicy reads only what tailscaled also reads (parseTailnetReach in the
// core). With anything else it is not known what tailscaled makes of it.
func readPolicy(b []byte) (p policy, ok bool) {
	p.open, p.closed = map[string]bool{}, map[string]bool{}
	modes := 0
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		switch {
		case len(f) == 0 || strings.HasPrefix(f[0], "#"):
		case len(f) == 2 && f[0] == "mode" && (f[1] == "default" || f[1] == "strict"):
			modes++
			p.strict = f[1] == "strict"
		case len(f) == 2 && f[0] == "proxy-udp" && f[1] == "open":
			p.udpOpen = true
		case len(f) == 3 && (f[0] == "open" || f[0] == "close") && (f[1] == "tcp" || f[1] == "udp"):
			n, err := strconv.ParseUint(f[2], 10, 16)
			if err != nil || n == 0 {
				return p, false
			}
			port := f[1] + " " + strconv.FormatUint(n, 10)
			if f[0] == "open" {
				p.open[port] = true
			} else {
				p.closed[port] = true
			}
		default:
			return p, false
		}
	}
	return p, modes == 1
}

// opensMore says whether old lets the tailnet reach something that the new
// one does not.
func opensMore(old, next policy) bool {
	if old.udpOpen && !next.udpOpen {
		return true
	}
	if !next.strict {
		for port := range next.closed {
			if old.allows(port) {
				return true
			}
		}
		return false
	}
	if !old.strict {
		return true // nearly every port
	}
	for port := range old.open {
		if !next.open[port] {
			return true
		}
	}
	return false
}

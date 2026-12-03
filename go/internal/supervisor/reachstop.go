package supervisor

import (
	"cmp"
	"fmt"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// With Settings.StopIfOpen the layer stops an account whose policy could not
// be closed, because a stopped daemon is certain. It is off by default: the
// stop cuts the user's connections.
//
//   - Only for ReachMayBeOpen. What was only not opened yet (ReachNotApplied),
//     and a daemon that closes everything (ReachAllClosed), are not dangerous.
//   - Only after the state has lasted reachStopAfter without a break. The
//     layer has then tried at least seven times (reachRetryFirst doubles up to
//     reachRetryMost). It looks after each try, so it stops the account after
//     one minute to one and a half. Right before that it tries once more.
//   - Only if a daemon runs, or if that cannot be known. Another start waits
//     for the policies anyway (closeToTailnet).
//   - The stop is recorded first, with its reason, so no layer starts the
//     account again. If it cannot be recorded, perhaps because the disk is
//     full, the account is stopped all the same: a full disk is the likely
//     reason for all of this. The account says so, and KeepReachStop tries to
//     record it again until that works or the user starts the account.
//   - If the daemon cannot be stopped, the account is failed and shows both,
//     and as long as the state stays it is tried again every reachStopAfter.
//
// Turning the setting on while the state has already lasted takes effect at
// the next look.

// reachStopAfter is in docs/SETTINGS.md and the app's texts.
var reachStopAfter = time.Minute

// noteOpen follows since when each account has been ReachMayBeOpen. It needs
// reachMu.
func (c *Config) noteOpen(now time.Time) {
	for id := range c.openSince {
		if c.failed[id].State != protocol.ReachMayBeOpen {
			delete(c.openSince, id)
		}
	}
	for id, r := range c.failed {
		if _, known := c.openSince[id]; !known && r.State == protocol.ReachMayBeOpen {
			if c.openSince == nil {
				c.openSince = map[string]time.Time{}
			}
			c.openSince[id] = now
		}
	}
}

// openTooLong returns the accounts that have been ReachMayBeOpen for
// reachStopAfter, and counts anew for them. It needs reachMu.
func (c *Config) openTooLong(now time.Time) (ids []string) {
	for id, since := range c.openSince {
		if now.Sub(since) >= reachStopAfter {
			ids = append(ids, id)
			c.openSince[id] = now
		}
	}
	return ids
}

// StopIfStillOpen is called when the account has been ReachMayBeOpen for
// reachStopAfter. save records the stop. again is true if it could not.
func (i *Instance) StopIfStillOpen(save func(why, code string) error) (again bool) {
	i.op.Lock()
	defer i.op.Unlock()
	if i.left || !i.settings().StopIfOpen {
		return false
	}
	if p, err := i.find(); err == nil && p.PID == 0 {
		return false
	}
	i.cfg.UpdateReach() // the error is in the views
	r := i.cfg.reachOf(i.acc.ID)
	if r == nil || r.State != protocol.ReachMayBeOpen {
		return false
	}
	i.logf("is stopped, because closing something to the tailnet could not be confirmed for %v: %s", reachStopAfter, r.Reason)
	stopped := protocol.ReachStopped{Reason: r.Reason, ReasonCode: r.ReasonCode}
	if err := save(r.Reason, r.ReasonCode); err != nil {
		stopped.NotSaved = err.Error()
		stopped.NotSavedCode = cmp.Or(reason.Of(err), protocol.ReasonStopSave)
		i.logf("the stop is not recorded: %v", err)
	}
	if err := i.stopLocked(); err != nil {
		i.logf("%v", err)
		// Its words, but not its code: this says more.
		err = fmt.Errorf("closing something to the tailnet could not be confirmed, so the account should be stopped, but that failed: %v", err)
		i.setProcess(protocol.ProcessFailed, i.because(reason.Because(protocol.ReasonReachStop, err)))
	}
	// Also after a failure: it is not shown before the account is stopped.
	i.setReachStopped(&stopped)
	return stopped.NotSaved != ""
}

// KeepReachStop tries again to record a stop of StopIfStillOpen. again is
// true if it failed. A start by the user in between wins.
func (i *Instance) KeepReachStop(save func(why, code string) error) (again bool) {
	i.op.Lock()
	defer i.op.Unlock()
	i.mu.Lock()
	s := i.reachStopped
	i.mu.Unlock()
	if i.left || s == nil || s.NotSaved == "" {
		return false
	}
	if err := save(s.Reason, s.ReasonCode); err != nil {
		return true
	}
	i.setReachStopped(&protocol.ReachStopped{Reason: s.Reason, ReasonCode: s.ReasonCode})
	return false
}

func (i *Instance) setReachStopped(s *protocol.ReachStopped) {
	i.mu.Lock()
	i.reachStopped = s
	i.mu.Unlock()
	i.cfg.OnChange()
}

// addReachStopped needs mu.
func (i *Instance) addReachStopped(v *protocol.Account) {
	if v.Process == protocol.ProcessStopped {
		v.ReachStopped = i.reachStopped // it is never changed, only replaced
	}
}

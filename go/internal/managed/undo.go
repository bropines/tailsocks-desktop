package managed

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// undo tries to put the old value back. It is nil if no undo is needed any
// more.
func (m *Manager) undo(ctx context.Context) error {
	defer m.changed()
	waiting, cancel := context.WithTimeout(ctx, lockTime)
	defer cancel()
	unlock, err := m.host.Lock(waiting)
	if err != nil {
		return m.undoFailed(err)
	}
	defer unlock()
	asking, cancelAsk := context.WithTimeout(ctx, 2*askTimeout)
	defer cancelAsk()
	m.mu.Lock()
	c, closed := m.pending, m.closed
	if closed || c == nil || c.due == "" {
		m.mu.Unlock()
		if closed {
			return errOff
		}
		return nil // Undo looks at how it has ended
	}
	r, why := c.record, c.due
	m.mu.Unlock()

	// Nothing else changes r while this has the lock: what the user does
	// waits for it, except for Keep, and startWriting asks about that.
	if err := m.sameLogin(asking, &r); err != nil {
		if !errors.Is(err, errGone) {
			return m.undoFailed(err)
		}
		if r.Undoing { // its old value may be in the new profile
			return m.undoFailed(fmt.Errorf("%w: %w", errUnchecked, err))
		}
		m.endUndo(r.ID, protocol.ManagedGone, "", true)
		return err
	}
	now, err := m.host.Read(asking, r.Key)
	if err != nil {
		return m.undoFailed(err)
	}
	how := m.proof(asking, &r, now)
	switch of, err := r.from(now, how); of {
	case ofNobody:
		return m.undoFailed(err)
	case ofBefore:
		if r.Undoing { // the last try had no answer, or was cut short
			if err := m.startWriting(r.ID, r.Undoing, false); err != nil {
				return m.undoFailed(err)
			}
			defer m.doneWriting(r.ID)
			return m.undone(ctx, r, now, why, how)
		}
		// It was not made, or the user has undone it.
		m.endUndo(r.ID, protocol.ManagedReverted, why, true)
		return nil
	case ofUser:
		m.endUndo(r.ID, protocol.ManagedTaken, "", true)
		return errTaken
	}
	if r.Undoing {
		// The last try has changed nothing. If the old value comes from now
		// on, it is the user's.
		if err := m.edit(r.ID, true, func(r *record) { r.Undoing = false }); err != nil {
			return m.undoFailed(fmt.Errorf("nothing was undone, because it could not be recorded that the last try has changed nothing: %w", err))
		}
		r.Undoing = false
	}
	sw := m.host.Switch()
	if err := r.mayBecome(now, now.with(r.Key, r.Old), sw); err != nil {
		return m.undoFailed(err)
	}
	opening := opens(r.Key, now.Value, r.Old, sw)
	if err := m.startWriting(r.ID, true, opening); err != nil {
		return m.undoFailed(err)
	}
	defer m.doneWriting(r.ID)
	r.Undoing = true
	var got State
	writing, done := step(ctx)
	defer done()
	cond := &Cond{Profile: r.Profile, Identity: r.Identity, State: now}
	if opening && r.Key == KeyExitNode {
		got, err = m.host.ClearExitNode(writing, cond)
	} else {
		got, err = m.host.Write(writing, r.Key, r.Old, cond)
	}
	if errors.Is(err, ErrChanged) {
		// Nothing was written. The record stays, and the next try looks at
		// what is there now; until then the user sees why.
		if e := m.edit(r.ID, true, func(r *record) { r.Undoing = false }); e != nil {
			return m.undoFailed(fmt.Errorf("%w; that nothing was undone could not be recorded: %w", err, e))
		}
		return m.undoFailed(err)
	}
	if err != nil {
		return m.undoFailed(err) // if it was done, the next try looks at it
	}
	return m.undone(ctx, r, got, why, answered)
}

// step is for what must happen once an undo is being written, also if the app
// that has asked for it is gone.
func step(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), writeTime)
}

// sameLogin says why tailscaled is not certainly signed in as at the change.
func (m *Manager) sameLogin(ctx context.Context, r *record) error {
	profiles, err := m.host.Profiles(ctx)
	switch {
	case err != nil:
		return err
	case r.Profile == profiles.Now:
	case profiles.Now == "" || slices.Contains(profiles.All, r.Profile):
		return errOtherProfile
	default:
		return errGone
	}
	if r.Identity == (Identity{}) {
		return errOtherID
	}
	self, err := m.host.Self(ctx)
	switch {
	case errors.Is(err, ErrTUN):
		return err
	case err != nil:
		return fmt.Errorf("%w: %w", errNotKnown, err)
	case self.Identity != r.Identity:
		return errOtherID
	}
	return nil
}

// proof is about an old value that was an IP: tailscaled puts the ID of the
// node that has it in its place.
func (m *Manager) proof(ctx context.Context, r *record, now State) proof {
	addr, err := netip.ParseAddr(r.Old.IP)
	if err != nil || !r.Undoing || now.Node == "" {
		return unproven
	}
	if c, err := m.host.WhoIs(ctx, addr); err != nil || c.Node != now.Node {
		return unproven
	}
	return hasIP
}

// undone checks what an undo has led to. It needs Host.Lock and startWriting.
// If another client was faster, what must not be open is closed again. Until
// that has worked, Undoing stays, and the next try comes back here. Then it
// can also be the user's value (how is not answered), so it is only changed if
// it would leave a way around the exit node open.
func (m *Manager) undone(ctx context.Context, r record, got State, why string, how proof) error {
	asking, cancel := step(ctx)
	defer cancel()
	if err := m.sameLogin(asking, &r); err != nil {
		return m.undoFailed(fmt.Errorf("%w: %w", errUnchecked, err))
	}
	sw := m.host.Switch()
	set := func(v Value) error {
		writing, done := step(ctx)
		defer done()
		back, err := m.host.Write(writing, r.Key, v, nil) // it closes what is open
		if err == nil && !same(v, back.Value) {
			err = errInstead
		}
		return err
	}
	if r.Key == KeyExitNode && got.Value == (Value{}) && sw != SwitchOff && got.Last != (Value{}) && !r.ours(got.Last) {
		if err := set(got.Last); err != nil { // it was the user's
			return m.undoFailed(fmt.Errorf("another exit node was chosen at the same moment, but it was turned off and could not be turned on again, so there is none. Choose it yourself: %w", err))
		}
		m.endUndo(r.ID, protocol.ManagedTaken, "", true)
		return errTaken
	}
	if open := r.mayBecome(got.with(r.Key, r.New), got, sw); open != nil {
		if how != answered && (sw == SwitchOff || !weaker(r.Key, r.New, got.Value)) {
			return m.undoFailed(fmt.Errorf("%w. %w", errWhose, open))
		}
		if err := set(r.New); err != nil {
			return m.undoFailed(fmt.Errorf("%w. But the old value is set by now, and the device's could not be set again: %w", open, err))
		}
		m.edit(r.ID, false, func(r *record) { r.Undoing = false })
		return m.undoFailed(open)
	}
	of, err := r.from(got, how)
	switch of {
	case ofBefore:
		m.endUndo(r.ID, protocol.ManagedReverted, why, true)
		return nil
	case ofNobody:
		m.edit(r.ID, false, func(r *record) { r.Undoing = false })
		return m.undoFailed(err)
	}
	m.edit(r.ID, false, func(r *record) {
		r.Undoing = false
		// After ClearExitNode it can be another client's choice.
		if r.Key != KeyExitNode || r.Old != (Value{}) {
			r.Instead = &got.Value
		}
	})
	return m.undoFailed(errInstead)
}

// edit changes the record. After an error, the file can still have the old
// one, and with must so has the memory.
func (m *Manager) edit(id string, must bool, change func(r *record)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.pending
	if m.closed || c == nil || c.ID != id {
		return errNoChange
	}
	before := c.record
	change(&c.record)
	err := m.writeFile(m.changePath, &c.record)
	if err != nil {
		m.logf("remote management: the record of a change: %v", err)
		if must {
			c.record = before
		}
	}
	return err
}

// startWriting keeps Keep away until doneWriting. With undoing the record says
// first that an undo is being written. If it opens something, it is not done
// without that.
func (m *Manager) startWriting(id string, undoing, opens bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.pending
	if m.closed || c == nil || c.ID != id {
		return errNoChange
	}
	before := c.record
	if undoing && !c.Undoing {
		c.Undoing = true
		if err := m.writeFile(m.changePath, &c.record); err != nil && opens {
			c.record = before
			return fmt.Errorf("nothing was undone, because that could not be recorded first: %w", err)
		}
	}
	c.writing = true
	return nil
}

func (m *Manager) doneWriting(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != nil && m.pending.ID == id {
		m.pending.writing = false
	}
}

func (m *Manager) endUndo(id, op, why string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != nil && m.pending.ID == id && !m.closed { // the next layer finds it done
		m.dropChange(op, why, ok)
	}
}

// undoFailed keeps the change as it is, shows why, and tries again. The first
// failure is also a line of the journal. Its reason stays while the account
// does not run, which solves nothing. Once an undo was being written, it is
// never only waiting to be connected: the old value may be open.
func (m *Manager) undoFailed(err error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.pending
	if m.closed || c == nil || c.due == "" { // it can be another one by now
		return err
	}
	unknown := errors.Is(err, errNotKnown) && !c.Undoing
	c.waits = errors.Is(err, ErrStopped) || unknown
	if c.waits {
		if unknown {
			m.check(undoLongest) // usually Ready comes first
		}
		return err // Wake
	}
	if c.problem == "" {
		m.noteChange(c, protocol.ManagedNotReverted, "", false)
	}
	c.problem = err.Error()
	c.problemCode = ReasonCode(err)
	c.tries++
	m.check(min(retryEvery<<min(c.tries-1, 10), undoLongest))
	return err
}

// keepUndoing is Keep while it is not known whether the undo was written. The
// record may be needed to close something, so the user is told first what is
// kept. The same answer again keeps it.
func (m *Manager) keepUndoing(ctx context.Context, id string) error {
	waiting, cancel := context.WithTimeout(ctx, lockTime)
	defer cancel()
	unlock, err := m.host.Lock(waiting)
	if err != nil {
		return fmt.Errorf("an undo was just being written, and it cannot be checked now which value is set: %w", err)
	}
	defer unlock()
	asking, cancelAsk := context.WithTimeout(ctx, 2*askTimeout)
	defer cancelAsk()
	m.mu.Lock()
	c := m.pending
	if c == nil || c.ID != id {
		m.mu.Unlock()
		return errNoChange
	}
	r := c.record
	m.mu.Unlock()

	keeps, kept, ask := "", "", error(nil)
	if err := m.sameLogin(asking, &r); err != nil {
		keeps = err.Error()
		ask = question{fmt.Errorf("an undo was just being written, and it cannot be checked which value is set: %w. To end this anyway, keep it again", err), protocol.ManagedReasonKeepUnknown}
	} else if now, err := m.host.Read(asking, r.Key); err != nil {
		return fmt.Errorf("an undo was just being written, and tailscaled does not say which value is set: %w", err)
	} else if kept = "=" + now.shown(); !r.ours(now.Value) {
		keeps = fmt.Sprintf("%+v", now.Value)
		value := now.shown()
		if value == "" {
			value = "none"
		}
		ask = question{fmt.Errorf("the value is %q now, and not the device's. To keep %q, keep it again", value, value), protocol.ManagedReasonKeepValue}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != c {
		return errNoChange
	}
	if ask != nil && c.keeps != keeps {
		c.keeps = keeps
		return ask
	}
	return m.keep(protocol.ManagedKept, kept)
}

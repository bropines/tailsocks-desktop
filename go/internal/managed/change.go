package managed

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// A change by a device is undone unless the same device, with the same token,
// confirms it. This is appctr/remote_guard.go with other rules where it was
// not strict enough:
//
//   - The record for the undo is written first. Without it there is no change.
//   - The old value comes back exactly, also if its exit node is gone. Android
//     then uses none, which would open a way around it.
//   - The user wins. What the user changes deletes the record first (Taken),
//     and a value that is not from the device is never replaced.
//   - It is also undone at once when the device may not make it any more.
//   - Nothing weakens an exit node that the kill switch protects, also not an
//     undo, see undorules.go. Then the change stays and the user sees why.
//
// Only one change waits at a time. All that reads or writes the account's
// settings has Host.Lock, so it never overlaps with the user's operations.
// An undo never starts an account: it waits until the user does (Wake).

const (
	guardTime   = 60 * time.Second
	settleTime  = 5 * time.Second // before a confirmation can prove anything
	guardCheck  = time.Second     // also finds out that the computer has slept
	undoLongest = time.Minute     // between two tries
	writeTime   = 5 * time.Second
	lockTime    = 30 * time.Second // the user's operations, such as a login, come first
)

// change is the one that waits.
type change struct {
	record
	boot  string
	made  time.Duration
	epoch uint64
	// due says why it is undone. "" is not yet.
	due string
	// writing says that a value is just being set. Nothing else may decide
	// about the change until that has ended.
	writing bool
	// unsure says that tailscaled did not answer, so it can still be made.
	unsure      bool
	problem     string // why the last try to undo it failed
	problemCode string
	waits       bool // for the account to run and to be connected
	tries       int
	ended       string // the event of its end
	keeps       string // what the user was told that Keep would keep
}

// Reasons of an undo. They are written to the journal.
const (
	dueTime     = "not_confirmed"
	dueRestart  = "restarted"
	dueOff      = "turned_off"
	dueUnpaired = "pairing_ended"
	dueRight    = "right_ended"
	dueUser     = "undone_here"
	dueInstead  = "other_value"
)

// openChange finds what an earlier layer has left. Nobody can confirm it.
func (m *Manager) openChange() {
	r, err := readRecord(m.changePath)
	switch {
	case err != nil:
		m.changeLost = fmt.Errorf("the record of a device's last change cannot be read, so it is not undone. Check the exit node and the settings of this account: %w", err)
		m.logf("remote management: %v", m.changeLost)
	case r != nil:
		m.pending = &change{record: *r, due: dueRestart}
	}
}

// left needs mu.
func (m *Manager) changeTimes(c *change) (left, after time.Duration) {
	boot, up := m.clock.Boot()
	if c.due != "" || boot != c.boot {
		return 0, 0
	}
	left = max(guardTime-(up-c.made), 0)
	return left, min(max(settleTime-(up-c.made), 0), left)
}

func seconds(d time.Duration) int64 { return int64((d + time.Second - 1) / time.Second) }

// judge needs mu. A reason to undo the change stays, also if it goes away
// again. Everything that can be such a reason calls it.
func (m *Manager) judge() {
	c := m.pending
	if c == nil || c.due != "" {
		return
	}
	p := m.store.find(c.Node)
	left, _ := m.changeTimes(c)
	switch {
	case !m.on || c.epoch != m.epoch:
		c.due = dueOff
	case p == nil || p.Hash != c.Hash:
		c.due = dueUnpaired
	case !m.store.data.Access.allows(rightOf(c.Right), m.effective(p)),
		// The value of the change before it may still be there.
		c.Before != nil && c.BeforeRight != "" && !m.store.data.Access.allows(rightOf(c.BeforeRight), m.effective(p)):
		c.due = dueRight
	case left == 0:
		c.due = dueTime
	default:
		return
	}
	m.check(0)
}

// check needs mu. It looks at the change again after d.
func (m *Manager) check(d time.Duration) {
	if m.checking != nil {
		m.checking.Stop()
	}
	if !m.closed {
		m.checking = time.AfterFunc(d, m.tick)
	}
}

// Wake is called when the account's tailscaled has begun to answer.
func (m *Manager) Wake() {
	if m == nil { // only in tests
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != nil || m.eraseOwed {
		m.check(0)
	}
}

// Ready is called whenever the account is seen to be connected.
func (m *Manager) Ready() {
	if m == nil { // only in tests
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != nil && m.pending.waits {
		m.check(0)
	}
}

func (m *Manager) tick() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.eraseOwed && m.erase() != nil {
		m.check(retryEvery)
	}
	m.expire()
	m.judge()
	c := m.pending
	switch {
	case c == nil:
		m.mu.Unlock()
		return
	case c.due == "":
		m.check(guardCheck)
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	m.undo(context.Background())
}

// erase needs mu. If it fails, the record could be found by the next layer,
// so it is tried again.
func (m *Manager) erase() error {
	err := m.eraseFile(m.changePath)
	m.eraseOwed = err != nil
	if err != nil {
		m.changeLost = fmt.Errorf("a change that is over is still on the disk. It is tried again, but after a restart it could be undone: %w", err)
		m.logf("remote management: %v", m.changeLost)
	} else {
		m.changeLost = nil
	}
	return err
}

// drop needs mu. The change is over, whatever happens to its file.
func (m *Manager) dropChange(op, detail string, ok bool) {
	c := m.pending
	if c == nil {
		return
	}
	m.pending, c.ended = nil, op
	if m.erase() != nil {
		m.check(retryEvery)
	}
	if op != "" {
		m.noteChange(c, op, detail, ok)
	}
}

// noteChange needs mu.
func (m *Manager) noteChange(c *change, op, why string, ok bool) {
	detail := c.Key
	if why != "" {
		detail = why + ": " + c.Key
	}
	m.logf("remote management: %s of %s: %s", c.Key, c.Node, op)
	m.note(protocol.ManagedEvent{Op: op, Node: c.Node, Name: c.Name, Class: c.Class, Detail: detail, OK: ok})
}

// Taken is called before the user changes something, with Host.Lock held.
// From then on nothing is undone there: the user's choice is final. No key is
// all of them.
func (m *Manager) Taken(keys ...string) {
	if m == nil { // only in tests
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.pending; c != nil && (len(keys) == 0 || slices.Contains(keys, c.Key)) {
		m.dropChange(protocol.ManagedTaken, "", true)
	}
}

// LoggedOut is Clear after the profile was deleted. Its old values mean
// nothing to another one.
func (m *Manager) LoggedOut(profile string) {
	m.mu.Lock()
	if c := m.pending; c != nil && c.Profile == profile {
		m.dropChange(protocol.ManagedGone, "", true)
	}
	m.mu.Unlock()
	m.Clear()
}

var errNoChange = errors.New("this change is not open any more")

// Keep is the user's decision, like a confirmation. Without an ID it is that
// the user has looked at what a lost record was about. The error can be a
// question, see keepUndoing.
func (m *Manager) Keep(ctx context.Context, id string) error {
	m.mu.Lock()
	c := m.pending
	var err error
	switch {
	case id == "" && c == nil:
		err = m.erase()
	case c == nil || c.ID != id:
		err = errNoChange
	case c.writing:
		err = errors.New("it is just being changed, try again")
	case c.Undoing:
		m.mu.Unlock()
		return m.keepUndoing(ctx, id)
	default:
		value := "=" + c.Label
		if c.unsure || !c.Made {
			value = "" // it may be another one
		}
		err = m.keep(protocol.ManagedKept, value)
	}
	m.mu.Unlock()
	return err
}

// keep needs mu. A record that stays would undo the change after a restart,
// so then it is not kept. value is "=" and what is kept, or "" if that is not
// known.
func (m *Manager) keep(op, value string) error {
	c := m.pending
	if err := m.erase(); err != nil {
		m.eraseOwed, m.changeLost = false, nil // it is still open
		err = fmt.Errorf("it could not be recorded, so the change will still be undone: %w", err)
		if lost := m.writeFile(m.changePath, &c.record); lost != nil { // it may be half gone
			err = fmt.Errorf("%w. But if TailSocks ends before that, the change may stay: %w", err, lost)
		}
		return err
	}
	m.pending, c.ended = nil, op
	m.logf("remote management: %s of %s: %s", c.Key, c.Node, op)
	m.note(protocol.ManagedEvent{Op: op, Node: c.Node, Name: c.Name, Class: c.Class, Detail: c.Key + value, OK: true})
	return nil
}

// Undo is the user's decision to undo the change now. It is an error if
// something else has decided about it meanwhile.
func (m *Manager) Undo(ctx context.Context, id string) error {
	m.mu.Lock()
	c := m.pending
	if c == nil || c.ID != id {
		m.mu.Unlock()
		return errNoChange
	}
	if c.due == "" {
		c.due = dueUser
	}
	m.mu.Unlock()
	if err := m.undo(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	switch c.ended {
	case protocol.ManagedTaken, protocol.ManagedKept, protocol.ManagedConfirmed:
		return errTaken
	case protocol.ManagedGone:
		return errGone
	}
	return nil
}

// viewChange needs mu.
func (m *Manager) viewChange() *protocol.ManagedChange {
	c := m.pending
	if c == nil {
		return nil
	}
	left, _ := m.changeTimes(c)
	return &protocol.ManagedChange{
		ID: c.ID, Key: c.Key, Old: c.Old.shown(), New: c.New.shown(), Node: c.Node, Name: c.Name, Class: c.Class,
		Left: seconds(left), Waits: c.waits, Problem: c.problem, ProblemCode: c.problemCode,
	}
}

type guardAnswer struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Seconds int64  `json:"seconds,omitempty"` // in the answer to a change
	Left    int64  `json:"left,omitempty"`    // in the status
	After   int64  `json:"after"`
}

type guarded struct {
	Error   string       `json:"error,omitempty"`
	Message string       `json:"message,omitempty"`
	Guard   *guardAnswer `json:"guard,omitempty"`
}

// guardOf needs mu. Only the device that made the change sees it.
func (m *Manager) guardOf(rq *request) *guardAnswer {
	m.judge()
	c := m.pending
	if c == nil || c.due != "" || c.Node != rq.caller.Node || c.Hash != hashToken(rq.token) {
		return nil
	}
	left, after := m.changeTimes(c)
	return &guardAnswer{ID: c.ID, Key: c.Key, Left: seconds(left), After: seconds(after)}
}

// wanted is a change that a device asks for.
type wanted struct {
	key, right string
	to         Value
	op, detail string // for the journal
	// forGood is for what only allows less, so it is not undone. But if the
	// same setting has an open change, it becomes a part of that.
	forGood bool
}

// askAgain asks tailscaled again who the request is from, with Host.Lock.
// begin then checks the token and the rights again.
func (m *Manager) askAgain(rq *request) (status int, why refusal) {
	caller, self, err := m.who(rq.ctx, rq.addr)
	if err != nil || !rq.conn.same(caller, self) || caller.Node != rq.caller.Node {
		return http.StatusForbidden, refusal{Error: "forbidden"}
	}
	rq.caller, rq.self = caller, self
	return 0, refusal{}
}

// unchanged is for all that fails before anything was changed.
func unchanged(status int, word, text string) (int, any) {
	return status, refusal{word, text + "; nothing was changed"}
}

// makeChange makes one that is undone unless it is confirmed. prepare runs
// with Host.Lock, without mu.
func (m *Manager) makeChange(rq *request, prepare func() (w wanted, status int, refused any)) (int, any) {
	defer m.changed()
	unlock, err := m.host.Lock(rq.ctx)
	if err != nil {
		return unchanged(http.StatusServiceUnavailable, "unavailable", "the account is busy or does not run")
	}
	defer unlock()
	if status, why := m.askAgain(rq); status != 0 {
		return status, why
	}
	w, status, refused := prepare()
	if status != 0 {
		return status, refused
	}
	profiles, err := m.host.Profiles(rq.ctx)
	if err != nil || profiles.Now == "" {
		return unchanged(http.StatusServiceUnavailable, "unavailable", "tailscaled does not say which profile it uses")
	}
	now, err := m.host.Read(rq.ctx, w.key)
	if err != nil {
		return unchanged(http.StatusServiceUnavailable, "unavailable", "tailscaled does not say what the setting is now")
	}
	c, before, status, refused := m.begin(rq, w, profiles.Now, now, m.host.Switch())
	switch {
	case status != 0:
		return status, refused
	}
	cond := &Cond{Profile: profiles.Now, Identity: rq.self.Identity, State: now}
	if c == nil {
		return m.makeForGood(rq, w, cond)
	}

	// From here on nothing depends on the device any more.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(rq.ctx), writeTime)
	defer cancel()
	got, err := m.host.Write(ctx, w.key, w.to, cond)
	if errors.Is(err, ErrChanged) { // certainly nothing was changed
		return m.notMade(c, before, w, err, nil, true)
	}
	var instead *Value
	if err == nil && !sameSetting(w.key, got, now.with(w.key, w.to)) {
		err = errInstead
		if got.Connector == now.Connector { // otherwise it would mean something else
			instead = &got.Value
		}
	}
	if err != nil {
		answered := ctx.Err() == nil
		ctx, cancel := context.WithTimeout(context.WithoutCancel(rq.ctx), writeTime)
		defer cancel()
		is, readErr := m.host.Read(ctx, w.key)
		// Without an answer it can still be made later.
		return m.notMade(c, before, w, err, instead, answered && readErr == nil && sameSetting(w.key, is, now))
	}
	return m.made(c, w)
}

// makeForGood needs Host.Lock and a begin that allows it.
func (m *Manager) makeForGood(rq *request, w wanted, cond *Cond) (int, any) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(rq.ctx), writeTime)
	defer cancel()
	got, err := m.host.Write(ctx, w.key, w.to, cond)
	if err == nil && !same(got.Value, w.to) {
		err = errInstead
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.note(protocol.ManagedEvent{
		Op: w.op, Node: rq.caller.Node, Name: rq.caller.Name, Class: rq.class.String(), Detail: w.detail, OK: err == nil,
	})
	switch {
	case err == nil:
		return http.StatusOK, guarded{}
	case ctx.Err() != nil && !errors.Is(err, ErrChanged):
		return http.StatusGatewayTimeout, refusal{"pending", remote.Clean(err.Error(), 200)}
	}
	return http.StatusConflict, refusal{"refused", remote.Clean(err.Error(), 200)}
}

// begin checks everything that can have changed and writes the record, in one
// step. status is not 0 if nothing is made, and refused is its answer. Without
// c it is made for good. before is the change that c replaces, if there is
// one.
func (m *Manager) begin(rq *request, w wanted, profile string, now State, sw Switch) (c, before *change, status int, refused any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if status, why := m.authorize(rq); status != 0 {
		return nil, nil, status, why
	}
	class := rq.class.String()
	right := rightOf(w.right)
	if why, answer := m.store.data.Access.may(right, rq.class, rq.modern); why != "" {
		m.denied(rq.caller, class, why)
		return nil, nil, http.StatusForbidden, answer
	}
	if weaker(w.key, now.Value, w.to) && sw != SwitchOff {
		m.denied(rq.caller, class, "kill_switch: "+w.key)
		return nil, nil, http.StatusForbidden, refusal{"forbidden", errProtected.Error()}
	}
	if m.changeLost != nil && !m.eraseOwed {
		status, refused := unchanged(http.StatusServiceUnavailable, "unavailable", "an earlier change is not known any more. The user has to look at it first")
		return nil, nil, status, refused
	}
	hash := hashToken(rq.token)
	known := true
	if p := m.pending; p != nil && p.Key == w.key && p.Profile == profile && p.Identity == rq.self.Identity {
		of, _ := p.from(now, unproven)
		if known = of != ofNobody; of == ofUser {
			m.dropChange(protocol.ManagedTaken, "", true) // not through TailSocks
		}
	}
	m.judge()
	before = m.pending
	if w.forGood && (before == nil || before.Key != w.key) {
		if same(now.Value, w.to) {
			return nil, nil, http.StatusOK, guarded{}
		}
		return nil, nil, 0, nil
	}
	switch {
	case before == nil:
	case before.due != "" || before.unsure || !known || before.Node != rq.caller.Node || before.Hash != hash ||
		before.Key != w.key || before.Profile != profile || before.Identity != rq.self.Identity:
		return nil, nil, http.StatusConflict, refusal{"guard_pending", "another change is waiting to be confirmed"}
	case same(now.Value, w.to):
		return nil, nil, http.StatusOK, guarded{Guard: m.guardMade(before)}
	}
	if same(now.Value, w.to) { // there is nothing to make
		return nil, nil, http.StatusOK, guarded{}
	}
	boot, up := m.clock.Boot()
	c = &change{
		record: record{
			Version: storeVersion, ID: "g" + strings.ToLower(rand.Text()), Key: w.key, Right: w.right, Old: now.Value, New: w.to,
			Profile: profile, Identity: rq.self.Identity, Switch: sw, Around: &now.Around,
			Node: rq.caller.Node, Name: remote.Clean(rq.caller.Name, maxName), Class: class, Hash: hash,
		},
		boot: boot, made: up, epoch: m.epoch, writing: true,
	}
	if before != nil {
		c.Old, c.Switch, c.Around, c.Before, c.BeforeRight = before.Old, before.Switch, before.Around, &now.Value, before.Right
	}
	if c.Label = w.to.shown(); w.key == KeyExitNode {
		c.Label = w.detail
	}
	if err := m.writeFile(m.changePath, &c.record); err != nil {
		m.logf("remote management: a change was not made, because it could not be recorded: %v", err)
		if before != nil { // the file may have the new one, which would also do
			m.writeFile(m.changePath, &before.record)
		} else if m.erase() != nil {
			m.check(retryEvery)
		}
		status, refused := unchanged(http.StatusInternalServerError, "not_saved", "what is needed to undo the change could not be written to the disk")
		return nil, nil, status, refused
	}
	m.eraseOwed, m.changeLost = false, nil // the file has another record now
	m.pending = c
	m.check(guardCheck)
	return c, before, 0, nil
}

// made is after the change. If that has put the first value back, there is
// nothing to undo any more.
func (m *Manager) made(c *change, w wanted) (int, any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending != c { // only LoggedOut can do that, which has waited for the lock
		return http.StatusOK, guarded{}
	}
	c.writing = false
	m.event(c, w, true)
	if same(c.Old, c.New) {
		m.dropChange("", "", true)
		return http.StatusOK, guarded{}
	}
	if c.due == "" {
		_, c.made = m.clock.Boot()
	}
	c.Before, c.BeforeRight, c.Made = nil, "", true
	if err := m.writeFile(m.changePath, &c.record); err != nil { // the other one only says less
		m.logf("remote management: %v", err)
	}
	m.judge()
	return http.StatusOK, guarded{Guard: m.guardMade(c)}
}

func (m *Manager) guardMade(c *change) *guardAnswer {
	left, after := m.changeTimes(c)
	return &guardAnswer{ID: c.ID, Key: c.Key, Seconds: seconds(left), After: seconds(after)}
}

func (m *Manager) event(c *change, w wanted, ok bool) {
	m.note(protocol.ManagedEvent{Op: w.op, Node: c.Node, Name: c.Name, Class: c.Class, Detail: w.detail, OK: ok})
}

// notMade is after an error. If it is certain that nothing was changed, the
// change before it is what waits again. If somebody has decided meanwhile that
// it is undone, that is true for the one before. Otherwise this one is undone
// like any other, and at once if it is not what the device asked for.
func (m *Manager) notMade(c, before *change, w wanted, err error, instead *Value, certain bool) (int, any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	text := remote.Clean(err.Error(), 200)
	c.writing = false
	m.event(c, w, false)
	if !certain {
		c.unsure = true
		if instead != nil && m.pending == c {
			c.Instead = instead
			if err := m.writeFile(m.changePath, &c.record); err != nil { // without Made it is not the user's either
				m.logf("remote management: %v", err)
			}
			if c.due == "" {
				c.due = dueInstead
			}
			m.check(0)
			return http.StatusGatewayTimeout, guarded{Error: "pending", Message: text}
		}
		m.judge()
		return http.StatusGatewayTimeout, guarded{"pending", text, m.guardMade(c)}
	}
	if m.pending == c {
		m.pending = before
		if before == nil {
			if m.erase() != nil {
				m.check(retryEvery)
			}
		} else {
			if err := m.writeFile(m.changePath, &before.record); err != nil {
				// c's record has the same old value and knows both others.
				m.logf("remote management: %v", err)
			}
			if before.due = c.due; before.due != "" {
				m.check(0)
			}
			m.judge()
		}
	}
	return http.StatusConflict, refusal{"refused", text}
}

func (m *Manager) confirm(rq *request) (int, any) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(rq.body, &in) || in.ID == "" || len(in.ID) > 32 {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	defer m.changed()
	m.mu.Lock()
	defer m.mu.Unlock()
	if status, why := m.authorize(rq); status != 0 {
		return status, why
	}
	m.judge()
	c := m.pending
	// Another device's, one that never was, or one that was undone: all are
	// the same answer.
	if c == nil || c.ID != in.ID || c.Node != rq.caller.Node || c.Hash != hashToken(rq.token) || c.due != "" || c.writing {
		return http.StatusNotFound, refusal{"not_found", "no change is waiting for that confirmation; if one was, it has been put back"}
	}
	if c.unsure { // nobody knows what it would keep
		return http.StatusConflict, refusal{"refused", "it is not known whether the change was made, so it cannot be confirmed and is undone"}
	}
	if _, after := m.changeTimes(c); after > 0 {
		return http.StatusConflict, struct {
			refusal
			After int64 `json:"after"`
		}{refusal{"too_early", "the change has not had time to take effect"}, seconds(after)}
	}
	if err := m.keep(protocol.ManagedConfirmed, "="+c.Label); err != nil {
		return http.StatusInternalServerError, refusal{"not_saved", err.Error()}
	}
	return http.StatusOK, struct{}{}
}

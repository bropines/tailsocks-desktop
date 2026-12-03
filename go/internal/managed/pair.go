package managed

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The code and what it buys, as in appctr/remote_pair.go. Every pairing needs
// the code, also that of the user's own devices. The wrong ones are counted
// for all devices together, and the last one that is allowed ends it. A device
// that the tailnet's rules let through can so prevent a pairing, but never get
// one. Of several devices with the right code the first one is paired.
//
// Unlike on Android the code also ends soon after its page is gone, or the app
// is: nobody sees then who else tries it.

const leaseTime = protocol.ManagedCodeLease * time.Second

var errUnknown = errors.New("tailscaled does not know this device")

type window struct {
	id, code  string
	boot      string
	deadline  time.Duration
	wrong     int
	lastWrong string
	lease     *time.Timer
}

func (m *Manager) over(w *window) bool {
	boot, up := m.clock.Boot()
	return boot != w.boot || up >= w.deadline
}

func (m *Manager) windowLeft(w *window) int64 {
	_, up := m.clock.Boot()
	return max(int64((w.deadline-up+time.Second-1)/time.Second), 0)
}

// endWindow needs mu.
func (m *Manager) endWindow(how protocol.ManagedEnded) {
	if m.window != nil {
		m.window.lease.Stop()
		m.window, m.ended = nil, &how
	}
}

// Code shows a new code instead of any other. said is what the question has
// shown, or nil from an app that only knows the first version.
func (m *Manager) Code(ctx context.Context, said *protocol.ManagedRights) (c protocol.ManagedCode, err error) {
	m.mu.Lock()
	epoch, serving := m.epoch, m.on && m.server != nil
	m.mu.Unlock()
	if !serving {
		return c, errors.New("remote management is not open")
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	self, err := m.host.Self(ctx)
	if err != nil {
		return c, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.on || m.server == nil || m.epoch != epoch {
		return c, errors.New("remote management has just been changed, try again")
	}
	if !m.adopt(self.Identity) {
		return c, fmt.Errorf("the old pairings could not be deleted: %w", m.store.problem)
	}
	if said != nil {
		if err := m.agree(func(*access) {}, *said); err != nil {
			return c, err
		}
	}
	boot, up := m.clock.Boot()
	m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeCancelled})
	w := &window{id: rand.Text(), code: m.newCode(), boot: boot, deadline: up + codeTime}
	w.lease = time.AfterFunc(leaseTime, func() { m.Hide(w.id) })
	m.window = w
	if s := m.spent; s != nil && (s.code == w.code || m.over(s)) {
		m.spent = nil // it is the new one now
	}
	// As remoteParseQR in appctr/remote_pair.go reads it.
	q := url.Values{"n": {self.Node}, "c": {w.code}}
	if self.Name != "" {
		q.Set("h", self.Name)
	}
	return protocol.ManagedCode{ID: w.id, Code: w.code, QR: "tsremote:1?" + q.Encode(), Left: m.windowLeft(w)}, nil
}

// Hide ends the code if it still is this one.
func (m *Manager) Hide(id string) {
	m.mu.Lock()
	hidden := m.window != nil && m.window.id == id
	if hidden {
		m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeCancelled})
	}
	m.mu.Unlock()
	if hidden {
		m.changed()
	}
}

type pairRefusal struct {
	Error        string `json:"error"`
	AttemptsLeft *int   `json:"attemptsLeft,omitempty"`
}

type paired struct {
	Token   string `json:"token"` // only here, only once
	Class   string `json:"class"`
	Left    int64  `json:"left"`
	Expires int64  `json:"expires"`
	Node    string `json:"nodeId"`
	Name    string `json:"name"`
}

func (m *Manager) pairRequest(rq *request) (int, any) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(rq.body, &in) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	if !m.pairs.allow(rq.caller.Node) {
		return http.StatusTooManyRequests, refusal{Error: "slow_down"}
	}
	m.mu.Lock()
	status, answer := m.pair(rq, in.Code)
	m.mu.Unlock()
	m.changed()
	return status, answer
}

// pair needs mu.
func (m *Manager) pair(rq *request, code string) (int, any) {
	c, class := rq.caller, rq.caller.class(rq.self)
	refuse := func(status int, why string) (int, any) { return status, pairRefusal{Error: why} }
	if !m.current(rq) {
		return refuse(http.StatusServiceUnavailable, "unavailable")
	}
	if class == Nobody {
		return refuse(http.StatusForbidden, "not_allowed")
	}
	w := m.window
	event := protocol.ManagedEvent{Node: c.Node, Name: c.Name, Class: class.String()}
	switch {
	case !isCode(code): // so it is no guess
		return refuse(http.StatusBadRequest, "bad_request")
	case m.spent != nil && !m.over(m.spent) && sameCode(code, m.spent.code):
		return refuse(http.StatusConflict, "used")
	case w == nil:
		return refuse(http.StatusForbidden, "closed")
	case !sameCode(code, w.code):
		w.wrong++
		w.lastWrong = c.Name
		left := max(codeAttempts-w.wrong, 0)
		answer := pairRefusal{"wrong", &left}
		event.Op = protocol.ManagedPairFailed
		if left == 0 {
			m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeLocked, Name: c.Name, Class: class.String()})
			event.Op, answer.Error = protocol.ManagedPairLocked, "locked"
		}
		m.note(event)
		return http.StatusForbidden, answer
	}

	old := m.store.find(c.Node)
	var before pairing
	if old != nil {
		before = *old
	} else if len(m.store.data.Pairings) >= maxPairings {
		return refuse(http.StatusConflict, "full") // the code can still be used
	}
	token, hash := newToken()
	p := pairing{Node: c.Node, User: c.User, Login: c.Login, Name: c.Name, Class: class.String(), Hash: hash}
	if class != Owner {
		m.store.arm(&p, guestTime)
	} else {
		m.store.arm(&p, 0)
	}
	m.store.put(p)
	events := slices.Clone(m.store.data.Events) // one of them may have to go
	event.Op, event.OK = protocol.ManagedPaired, true
	m.store.add(event)
	if m.save(false) != nil {
		// It is not on the disk, so it was not given.
		m.store.remove(c.Node)
		if old != nil {
			m.store.put(before)
		}
		m.store.data.Events = events
		return refuse(http.StatusInternalServerError, "unavailable")
	}
	m.judge() // the old token has ended
	m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodePaired, Name: c.Name, Class: class.String()})
	m.spent = w
	m.logf("remote management: the device %s is paired as %s", c.Node, class)
	answer := paired{Token: token, Class: p.Class, Left: m.store.left(&p), Node: rq.self.Node, Name: rq.self.Name}
	if answer.Left >= 0 {
		answer.Expires = p.Expires
	}
	return http.StatusOK, answer
}

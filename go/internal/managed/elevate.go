package managed

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The rights of an owner for a while (F115), as appctr/remote_elevate.go has
// them, but stricter in two ways:
//
//   - A guest can only ask (POST /v1/elevate/request). The user of this
//     computer sees the question in the app, and the app grants it only after
//     the system has confirmed who is at the computer (Touch ID, Windows Hello,
//     polkit). The layer cannot ask the system: it takes the grant from the
//     app, and without a request of that very device there is nothing to
//     grant.
//   - The rights live in memory. A restart of the layer ends them, which is
//     never later than their time. Android keeps them across a restart.
//
// While they last the guest is an owner of this computer, with exactly what
// the user has agreed to for owners: not more, and full control only if the
// user has turned it on. They end when their time is over, when the user ends
// them, when the pairing ends (removed, expired, unpaired, replaced) and when
// remote management is turned off. A change that the guest made as an owner
// is judged again at that moment, so it is undone unless it was confirmed.

const (
	// askLife is how long a request waits for the user.
	askLife = 5 * time.Minute
	// elevateMax caps a grant: a guest's pairing lasts a day.
	elevateMax = 24 * time.Hour
)

// elevateLengths are the lengths in seconds that can be asked for, as on
// Android. 0 is until the pairing ends, but never more than elevateMax.
var elevateLengths = []int64{15 * 60, 60 * 60, 8 * 60 * 60, 0}

// Why rights ended, the Detail of ManagedElevateEnded.
const (
	endTime    = "time"
	endUser    = "user"
	endPairing = "pairing" // removed, unpaired, replaced, expired
	endOff     = "off"     // remote management is off, or the account is another one
)

type elevation struct {
	node, name, hash string
	boot             string
	deadline         time.Duration
	seconds          int64 // the length that was given
}

type elevateAsk struct {
	node, name, hash string
	boot             string
	deadline         time.Duration
	seconds          int64
}

// over needs nothing. It is also true after another start of the computer.
func (m *Manager) elevationLeft(e *elevation) time.Duration {
	boot, up := m.clock.Boot()
	if boot != e.boot {
		return 0
	}
	return max(e.deadline-up, 0)
}

// elevationOf needs mu. It is the rights that this pairing has now, or nil.
func (m *Manager) elevationOf(p *pairing) *elevation {
	e := m.elevated[p.Node]
	if e == nil || e.hash != p.Hash || classOf(p.Class) != Guest || !m.on || m.closed || m.elevationLeft(e) == 0 {
		return nil
	}
	return e
}

// effective is what the pairing is to this computer at this moment.
func (m *Manager) effective(p *pairing) Class {
	if m.elevationOf(p) != nil {
		return Owner
	}
	return classOf(p.Class)
}

// endElevation needs mu. It ends the rights of a device, or of all with "".
// It writes the journal, and judges an open change again. The caller saves.
func (m *Manager) endElevation(node, why string) {
	for n, e := range m.elevated {
		if node != "" && n != node {
			continue
		}
		delete(m.elevated, n)
		class := ""
		if p := m.store.find(n); p != nil {
			class = p.Class
		}
		m.store.add(protocol.ManagedEvent{Op: protocol.ManagedElevateEnded, Node: n, Name: e.name, Class: class, Detail: why, OK: true})
	}
	for n := range m.asked {
		if node == "" || n == node {
			delete(m.asked, n)
		}
	}
	m.judge()
}

// lapse needs mu. What is over ends, and what has lost its pairing too.
func (m *Manager) lapse() {
	for n, e := range m.elevated {
		p := m.store.find(n)
		switch {
		case m.closed:
			return
		case p == nil || p.Hash != e.hash:
			m.endElevation(n, endPairing)
		case m.elevationLeft(e) == 0:
			m.endElevation(n, endTime)
		}
	}
	boot, up := m.clock.Boot()
	for n, a := range m.asked {
		if a.boot != boot || up >= a.deadline || m.store.find(n) == nil {
			delete(m.asked, n)
		}
	}
	m.armElevation()
}

// armElevation needs mu. A timer ends the rights on time, so the end is in the
// journal and an open change is undone then, and not at the next request.
func (m *Manager) armElevation() {
	if m.elevating != nil {
		m.elevating.Stop()
		m.elevating = nil
	}
	if m.closed || len(m.elevated) == 0 {
		return
	}
	next := elevateMax
	for _, e := range m.elevated {
		next = min(next, m.elevationLeft(e))
	}
	m.elevating = time.AfterFunc(next+time.Second, func() {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return
		}
		m.expire()
		m.mu.Unlock()
		m.changed()
	})
}

func elevateLengthOK(seconds int64) bool { return slices.Contains(elevateLengths, seconds) }

// elevateRequest is what a guest sends. Nothing is given by it.
func (m *Manager) elevateRequest(rq *request) (int, any) {
	var in struct {
		Seconds int64 `json:"seconds"`
	}
	if !decode(rq.body, &in) || !elevateLengthOK(in.Seconds) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	if !m.elevAsks.allow(rq.caller.Node) {
		return http.StatusTooManyRequests, refusal{Error: "slow_down"}
	}
	m.mu.Lock()
	defer m.changed()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	p := m.store.find(rq.caller.Node)
	switch {
	case p == nil:
		return http.StatusUnauthorized, refusal{Error: "unauthorized"}
	case classOf(p.Class) != Guest:
		return http.StatusConflict, refusal{"refused", "an owner's device has the rights of an owner already"}
	case m.elevationOf(p) != nil:
		return http.StatusConflict, refusal{"refused", "the rights of an owner are given already"}
	}
	boot, up := m.clock.Boot()
	m.asked[p.Node] = &elevateAsk{
		node: p.Node, name: p.Name, hash: p.Hash, boot: boot, deadline: up + askLife, seconds: in.Seconds,
	}
	m.note(protocol.ManagedEvent{
		Op: protocol.ManagedElevateAsked, Node: p.Node, Name: rq.caller.Name, Class: p.Class, Detail: lengthText(in.Seconds), OK: true,
	})
	// Nobody knows whether the app is open and somebody looks at it.
	return http.StatusOK, struct {
		Result string `json:"result"`
	}{"waiting"}
}

// lengthText is the length for the journal, in seconds. 0 is until the
// pairing ends.
func lengthText(seconds int64) string { return strconv.FormatInt(seconds, 10) }

var (
	errNoAsk    = errors.New("this device does not ask for the rights of an owner now. The request may have ended")
	errNotGuest = errors.New("this device is not paired as a guest any more")
)

// Elevate gives the rights that the device has asked for. The app calls it
// once the system has confirmed the user. seconds must be what the request
// asked for, as the page showed it.
func (m *Manager) Elevate(node string, seconds int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.on || m.closed {
		return errOff
	}
	m.expire()
	a, p := m.asked[node], m.store.find(node)
	switch {
	case a == nil || a.seconds != seconds:
		return errNoAsk
	case p == nil || p.Hash != a.hash || classOf(p.Class) != Guest:
		delete(m.asked, node)
		return errNotGuest
	}
	length := int64(elevateMax / time.Second)
	if seconds > 0 {
		length = min(length, seconds)
	}
	if left := m.store.left(p); left >= 0 {
		length = min(length, left) // never past the pairing
	}
	if length <= 0 {
		delete(m.asked, node)
		return errNotGuest
	}
	boot, up := m.clock.Boot()
	m.elevated[node] = &elevation{
		node: node, name: p.Name, hash: p.Hash, boot: boot, deadline: up + time.Duration(length)*time.Second, seconds: length,
	}
	delete(m.asked, node)
	m.store.add(protocol.ManagedEvent{
		Op: protocol.ManagedElevated, Node: node, Name: p.Name, Class: p.Class, Detail: lengthText(length), OK: true,
	})
	m.save(false)
	m.armElevation()
	m.logf("remote management: the device %s has the rights of an owner for %d seconds", node, length)
	return nil
}

// RefuseElevate refuses a request. why is "cancelled" or "failed" if the
// system did not confirm the user, and "user" or "" if the user said no.
func (m *Manager) RefuseElevate(node, why string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errOff
	}
	a := m.asked[node]
	if a == nil {
		return nil
	}
	delete(m.asked, node)
	if !slices.Contains([]string{"cancelled", "failed"}, why) {
		why = endUser
	}
	m.store.add(protocol.ManagedEvent{Op: protocol.ManagedElevateRefused, Node: node, Name: a.name, Detail: why, OK: true})
	return m.save(false)
}

// EndElevation takes the rights back at once. Nothing is asked for it.
func (m *Manager) EndElevation(node string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errOff
	}
	if m.elevated[node] == nil {
		return nil
	}
	m.endElevation(node, endUser)
	m.armElevation()
	return m.save(false)
}

// elevationViews needs mu.
func (m *Manager) elevationViews() (asks []protocol.ManagedElevateAsk) {
	_, up := m.clock.Boot()
	for _, a := range m.asked {
		asks = append(asks, protocol.ManagedElevateAsk{
			Node: a.node, Name: a.name, Seconds: a.seconds, Left: max(int64((a.deadline-up+time.Second-1)/time.Second), 0),
		})
	}
	slices.SortFunc(asks, func(a, b protocol.ManagedElevateAsk) int { return cmp.Compare(a.Node, b.Node) })
	return asks
}

package managed

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Who can reach this: every device of the account's tailnet that its rules let
// through. A device cannot choose the address that it comes from: WireGuard
// checks it, and tailscaled hands it over (handoff.go). Other users of this
// computer cannot connect at all, and neither can a program that uses this
// account's proxies: that one comes from this node.
//
// So tailscaled says which device asks, but any program on that device can
// ask. Alone this allows nothing: everything needs the token that the device
// got, and a token needs the code from this computer's screen. The names of
// devices are text from outside.
//
// Nothing that tailscaled says is kept between requests. An account can log
// out, or in as another node, while a request waits for tailscaled. So each
// request also remembers the epoch from before it asked. If that is over, it
// changes nothing, whatever it has read.

// Host asks the account's tailscaled, each time again. An error is a refusal.
//
// It has nothing that starts, stops or restarts an account, and must never get
// it: a start can open the proxies to the local network, which only the user
// allows (lan.go of the supervisor).
// Cond is what a write depends on: what Read has said, in the profile and
// with the identity that it was read with. A tailscaled without patch 99l
// cannot check it: then the write is made without it, which its Host says in
// the log, and the checks of what Write answers stay the only ones.
type Cond struct {
	Profile  string
	Identity Identity
	State    State
}

// ErrChanged says that another client has changed what a write depends on
// since it was read. Nothing was changed then.
var ErrChanged = errors.New("another client has changed the settings since they were read, so nothing was changed")

type Host interface {
	WhoIs(ctx context.Context, addr netip.Addr) (Caller, error)
	Self(ctx context.Context) (Self, error)
	Status(ctx context.Context) (Status, error)
	// ExitNodes are those that the account can use, also offline.
	ExitNodes(ctx context.Context) ([]ExitNode, error)
	// Settings has the texts of all keys of Read but the exit node.
	Settings(ctx context.Context) (map[string]string, error)

	// Lock keeps the user's operations away until unlock. Without a running
	// tailscaled it is ErrStopped. The rest needs it.
	Lock(ctx context.Context) (unlock func(), err error)
	Profiles(ctx context.Context) (Profiles, error)
	// Switch may be wrong in one direction only: to SwitchUnknown.
	Switch() Switch
	Read(ctx context.Context, key string) (State, error)
	// Write changes it in one step, and says what there is right after it. An
	// error can also come after the change. With a condition it changes
	// nothing and says ErrChanged if tailscaled has other values than those
	// of the condition, checked in the same step.
	Write(ctx context.Context, key string, v Value, cond *Cond) (State, error)
	// ClearExitNode turns the exit node off, and State.Last says which one
	// that was. It does nothing to one that is only known by its IP. The
	// condition is that of Write.
	ClearExitNode(ctx context.Context, cond *Cond) (State, error)
	// ReconnectRelays restarts nothing.
	ReconnectRelays(ctx context.Context) error
}

// Profiles has IDs of tailscaled's profiles. Now is "" before a login.
type Profiles struct {
	Now string
	All []string
}

// Status is what a paired device is told about this computer.
type Status struct {
	State, Version, AppVersion string
	OS                         string
	Health                     []string
	ExitNode                   *ExitNode
	KeyExpiry                  int64
	Since                      int64
	Offers                     Offers
}

// Offers is what this computer offers to its tailnet, as remoteAdvertise in
// appctr/remote_device.go.
type Offers struct {
	ExitNode struct {
		On       bool `json:"on"`
		Approved bool `json:"approved"`
	} `json:"exitNode"`
	Routes []OfferedRoute `json:"routes"`
}

type OfferedRoute struct {
	CIDR     string `json:"cidr"`
	Approved bool   `json:"approved"`
}

// ExitNode is one that this account uses or can use.
type ExitNode struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	Selected bool   `json:"selected,omitempty"`
	// These are only in the list.
	Country   string `json:"country,omitempty"`
	City      string `json:"city,omitempty"`
	Suggested bool   `json:"suggested,omitempty"` // by tailscaled
}

// The limits are those of appctr/remote.go. What tailscaled keeps waiting has
// its own, see handoff.go.
const (
	maxBody         = 4 << 10
	maxHeaderBytes  = 8 << 10
	maxConns        = 32
	maxConnsPerNode = 4
	askTimeout      = 5 * time.Second
)

var errOff = errors.New("remote management is off")

// Manager is the remote management of one account.
type Manager struct {
	host    Host
	clock   Clock
	changed func() // without mu
	logf    func(format string, a ...any)
	newCode func() string

	global, perNode, pairs, asks, relays, elevAsks *limiter

	mu            sync.Mutex
	on            bool
	closed        bool
	epoch         uint64
	store         *store
	window, spent *window // spent is the last one that paired, until its time is over
	ended         *protocol.ManagedEnded
	server        *server
	again         *time.Timer // a write that has failed

	// See elevate.go. They are never written down.
	elevated  map[string]*elevation
	asked     map[string]*elevateAsk
	elevating *time.Timer

	// See change.go.
	changePath string
	writeFile  func(path string, r *record) error
	eraseFile  func(path string) error
	pending    *change
	checking   *time.Timer
	eraseOwed  bool  // the file still has a change that is over
	changeLost error // what is wrong with the file
}

type server struct {
	http *http.Server
	gate *gate
}

func (s *server) close() {
	s.gate.Close()
	s.http.Close()
}

// New opens the pairings in the account's folder. Nothing is reachable before
// Serve.
func New(dir string, on bool, host Host, changed func(), logf func(format string, a ...any)) *Manager {
	return open(dir, on, host, systemClock{}, changed, logf)
}

func open(dir string, on bool, host Host, clock Clock, changed func(), logf func(format string, a ...any)) *Manager {
	m := &Manager{
		host: host, clock: clock, changed: changed, logf: logf, newCode: newCode, on: on,
		store:  openStore(filepath.Join(dir, "managed.json"), clock),
		global: newLimiter(40, 80), perNode: newLimiter(8, 24), pairs: newLimiter(1, 3),
		asks:   newLimiter(0.05, 3), // as for what is shown on Android's screen
		relays: newLimiter(0.2, 1),  // manualKickInterval in appctr/recovery.go
		// remoteElevateAskRate in appctr/remote_elevate.go
		elevAsks: newLimiter(1.0/60, 2),
		elevated: map[string]*elevation{}, asked: map[string]*elevateAsk{},

		changePath: filepath.Join(dir, "managed-change.json"), writeFile: writeFile, eraseFile: eraseFile,
	}
	m.openChange()
	if err := m.store.problem; err != nil {
		m.logf("remote management: %v", err)
		m.tryAgain()
	}
	if on && m.store.data.Off {
		m.on = false
		m.logf("remote management: accounts.json says on, but the file of the pairings does not, so it is off")
		if m.store.missing { // what is wrong with another one is a notice already
			m.note(protocol.ManagedEvent{Op: protocol.ManagedReset, Detail: "missing"})
		}
	}
	return m
}

// MarkOff records an "off" that could not be recorded in accounts.json. After
// an error the next layer may find neither.
func (m *Manager) MarkOff() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store.data.Off = true
	return m.save(true)
}

// MarkOn is after the "on" is recorded in accounts.json, so that a crash in
// between leaves it off. After an error it is off, and has to be recorded so.
func (m *Manager) MarkOn() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store.data.Off = false
	err := m.save(false)
	if err != nil {
		m.store.data.Off = true
		return errors.Join(err, m.save(true)) // it may be half written
	}
	return nil
}

// On lets Serve begin. The pairings from before are still there.
func (m *Manager) On() {
	m.mu.Lock()
	m.on = !m.closed
	m.mu.Unlock()
}

// Off ends everything that goes on at once, and refuses everything from now
// on. What waits for tailscaled meanwhile finds that its epoch is over. An
// open change is undone as soon as no operation runs.
func (m *Manager) Off() {
	m.mu.Lock()
	m.on = false
	old := m.stopLocked()
	m.mu.Unlock()
	old()
}

// stopLocked ends the code and the epoch. Call what it returns without mu: it
// ends the connections.
func (m *Manager) stopLocked() func() {
	m.epoch++
	m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeCancelled})
	m.spent = nil
	m.endElevation("", endOff)
	m.armElevation()
	m.judge()
	old := m.server
	m.server = nil
	return func() {
		if old != nil {
			old.close()
		}
	}
}

// Close is Off when the layer ends or the account is removed. Nothing is
// written any more.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	for _, timer := range []*time.Timer{m.again, m.checking, m.elevating} {
		if timer != nil {
			timer.Stop()
		}
	}
	m.mu.Unlock()
	m.Off()
}

// End is Off and deletes the pairings. After an error they can come back with
// the next layer.
func (m *Manager) End() error {
	m.Off()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed { // its folder may be gone
		return nil
	}
	return m.wipe(protocol.ManagedEvent{Op: protocol.ManagedRevokedAll, OK: true})
}

// Clear deletes the pairings after a logout. The account may go on.
func (m *Manager) Clear() {
	m.mu.Lock()
	old := m.stopLocked()
	err := m.wipe(protocol.ManagedEvent{Op: protocol.ManagedReset, Detail: "logged_out"})
	m.mu.Unlock()
	old()
	if err != nil {
		m.logf("remote management: %v", err)
	}
}

// Follow deletes the pairings of any other identity.
func (m *Manager) Follow(id Identity) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store.data.Identity != (Identity{}) {
		m.adopt(id)
	}
}

// Empty says that there is nothing to delete for a logout or a new identity.
func (m *Manager) Empty() bool {
	if m == nil { // only in tests
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.store.data.Pairings) == 0 && !m.store.owed && m.window == nil
}

// wipe needs mu. The journal stays. What the user has agreed to ends too, as
// it was for these devices. A record of a change stays until it is undone.
func (m *Manager) wipe(why protocol.ManagedEvent) error {
	s := m.store
	if len(s.data.Pairings) == 0 && !s.owed && s.data.Identity == (Identity{}) && s.data.Access.empty() {
		return nil
	}
	m.endElevation("", endPairing)
	m.armElevation()
	if len(s.data.Pairings) > 0 {
		s.add(why)
		m.logf("remote management: all pairings are deleted (%s)", why.Op)
	}
	s.data.Pairings, s.data.Identity, s.data.Access = nil, Identity{}, access{}
	return m.removed()
}

// adopt needs mu. The pairings of another identity are deleted before anybody
// is let in. It reports whether the request may go on.
func (m *Manager) adopt(id Identity) bool {
	s := m.store
	if s.data.Identity == id {
		return true
	}
	m.epoch++
	m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeCancelled})
	m.spent = nil
	m.endElevation("", endOff)
	m.armElevation()
	first := access{}
	if s.data.Identity == (Identity{}) && len(s.data.Pairings) == 0 {
		first = s.data.Access // the user has just agreed, and this is the first device
	}
	m.wipe(protocol.ManagedEvent{Op: protocol.ManagedReset, Detail: "another_node"})
	s.data.Identity, s.data.Access = id, first
	return m.removed() == nil
}

// removed writes the file after something was removed. It needs mu. What was
// removed is refused in any case, and an open change that it has allowed is
// undone.
func (m *Manager) removed() error {
	m.judge()
	return m.save(true)
}

func (m *Manager) save(removal bool) error {
	if m.closed {
		return errOff
	}
	err := m.store.save(removal)
	if m.store.unsaved {
		m.logf("remote management: %v", m.store.problem)
		m.tryAgain()
	}
	return err
}

// tryAgain needs mu.
func (m *Manager) tryAgain() {
	if m.again != nil {
		m.again.Stop()
	}
	m.again = time.AfterFunc(retryEvery, func() {
		m.mu.Lock()
		if m.closed || !m.store.unsaved {
			m.mu.Unlock()
			return
		}
		m.save(false)
		m.mu.Unlock()
		m.changed()
	})
}

// note needs mu.
func (m *Manager) note(e protocol.ManagedEvent) {
	m.store.add(e)
	m.save(false)
}

// offAnyway is an error after something was allowed no more.
func offAnyway(err error) error {
	if err != nil {
		err = fmt.Errorf("it is not allowed from now on, but that is not on the disk yet and would be back after a restart of TailSocks. It is tried again: %w", err)
	}
	return err
}

// expire needs mu. Nearly everything begins with it, also a request of the
// device itself, which still gets its refusal. So no connection ends here.
func (m *Manager) expire() {
	if w := m.window; w != nil && m.over(w) {
		m.endWindow(protocol.ManagedEnded{Result: protocol.ManagedCodeExpired})
	}
	if m.closed {
		return
	}
	gone := m.store.expire()
	m.lapse()
	for _, p := range gone {
		m.store.add(protocol.ManagedEvent{Op: protocol.ManagedExpired, Node: p.Node, Name: p.Name, Class: p.Class, OK: true})
	}
	if len(gone) > 0 {
		m.removed()
	}
}

// drop ends the connections of a device. It needs mu.
func (m *Manager) drop(node string) {
	if m.server != nil {
		m.server.gate.drop(node)
	}
}

// Serve answers on ln until it ends, or until Off. It owns ln. It does not
// begin if ctx is done: that was before an Off, and On does not bring it back.
func (m *Manager) Serve(ctx context.Context, ln net.Listener) error {
	g := newGate(ln, m)
	s := &server{&http.Server{
		Handler:           http.HandlerFunc(m.serveHTTP),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          quiet,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, connKey{}, c)
		},
	}, g}
	m.mu.Lock()
	if !m.on || m.server != nil || ctx.Err() != nil {
		m.mu.Unlock()
		s.close()
		return errOff
	}
	m.server = s
	m.mu.Unlock()
	go g.run()
	err := s.http.Serve(g)
	s.close()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != s {
		return errOff
	}
	m.server = nil
	return fmt.Errorf("remote management has ended: %w", err)
}

// View needs neither tailscaled nor the disk.
func (m *Manager) View() protocol.Managed {
	if m == nil { // only in tests
		return protocol.Managed{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.view()
}

func (m *Manager) view() protocol.Managed {
	s := m.store
	v := protocol.Managed{On: m.on, Code: m.window != nil && !m.over(m.window)}
	for n := range s.data.Pairings {
		if s.left(&s.data.Pairings[n]) != 0 {
			v.Paired++
		}
	}
	if s.problem != nil {
		v.Unsaved = s.problem.Error()
	}
	v.Change = m.viewChange()
	if m.changeLost != nil {
		v.ChangeLost = m.changeLost.Error()
	}
	v.GuestExit, v.Full = s.data.Access.GuestExit, s.data.Access.Full
	v.Notices = s.notices()
	v.ElevateAsks = len(m.asked)
	return v
}

// Page also keeps the code with this ID.
func (m *Manager) Page(code string) protocol.ManagedPage {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expire()
	p := protocol.ManagedPage{
		Managed: m.view(), Devices: []protocol.ManagedDevice{}, Events: slices.Clone(m.store.data.Events),
		Ended:  m.ended, // it is never changed, only replaced
		Rights: m.store.data.Access.now(), Offers: m.offers(),
	}
	slices.Reverse(p.Events)
	if p.Events == nil {
		p.Events = []protocol.ManagedEvent{}
	}
	p.Asks = m.elevationViews()
	for n := range m.store.data.Pairings {
		d := &m.store.data.Pairings[n]
		p.Devices = append(p.Devices, protocol.ManagedDevice{
			Node: d.Node, Name: d.Name, Login: d.Login, Class: d.Class,
			Created: d.Created, LastUsed: d.LastUsed, Left: m.store.left(d),
		})
		if e := m.elevationOf(d); e != nil {
			p.Devices[len(p.Devices)-1].ElevatedLeft = int64((m.elevationLeft(e) + time.Second - 1) / time.Second)
		}
	}
	if w := m.window; w != nil && code != "" && w.id == code {
		w.lease.Reset(leaseTime)
		p.Window = &protocol.ManagedWindow{Left: m.windowLeft(w), AttemptsLeft: codeAttempts - w.wrong, LastWrong: w.lastWrong}
	}
	return p
}

// Remove ends a pairing. After an error it can come back with the next layer.
func (m *Manager) Remove(node string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, found := m.store.remove(node)
	if !found {
		return nil
	}
	m.drop(node)
	m.endElevation(node, endPairing)
	m.armElevation()
	m.store.add(protocol.ManagedEvent{Op: protocol.ManagedRevoked, Node: p.Node, Name: p.Name, Class: p.Class, OK: true})
	if err := m.removed(); err != nil {
		return fmt.Errorf("the device is refused from now on, but its pairing is still on the disk and would be back after a restart of TailSocks. It is tried again: %w", err)
	}
	return nil
}

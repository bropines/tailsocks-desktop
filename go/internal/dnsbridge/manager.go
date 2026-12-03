package dnsbridge

import (
	"errors"
	"fmt"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Host is what the layer gives the manager.
type Host struct {
	// Route is the proxy of the account now, or why it cannot be used.
	Route func(account string) (Route, error)
	// Exists says whether the account is there.
	Exists  func(account string) bool
	Changed func()
	Logf    func(string, ...any)
	// Dial is for tests; see Config.Dial.
	Dial Dialer
}

// Manager keeps the settings and runs the one bridge for them.
type Manager struct {
	host  Host
	store *Store

	mu       sync.Mutex
	settings Settings
	bridge   *Bridge
	running  string // the address that bridge was opened with
	problem  string // why it does not listen, or why the settings are not known
	closed   bool
	// unreadable: the file could not be read. A change then writes it anew.
	unreadable bool
}

// Open reads the settings. Call Start to listen if they say so.
func Open(root string, h Host) *Manager {
	if h.Logf == nil {
		h.Logf = func(string, ...any) {}
	}
	if h.Changed == nil {
		h.Changed = func() {}
	}
	m := &Manager{host: h, store: OpenStore(root)}
	var err error
	if m.settings, err = m.store.Load(); err != nil {
		// What the user wanted is not known, so nothing listens, and it is said.
		m.unreadable = true
		m.settings, m.problem = Settings{}, "the settings of the DNS bridge cannot be used, so it is off: "+err.Error()
	}
	return m
}

// Start listens if the settings say so. Its error is also in View.
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unreadable {
		return errors.New(m.problem)
	}
	return m.applyLocked()
}

// Close stops listening. The settings stay.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	b := m.bridge
	m.bridge = nil
	m.mu.Unlock()
	if b != nil {
		b.Close()
	}
}

func (m *Manager) route() func() (Route, error) {
	account := m.settings.Account
	return func() (Route, error) {
		if !m.host.Exists(account) {
			return Route{}, errors.New("the account of the DNS bridge is gone")
		}
		return m.host.Route(account)
	}
}

// applyLocked makes what runs the same as the settings. It needs mu.
func (m *Manager) applyLocked() error {
	want := m.settings
	if m.closed {
		return nil
	}
	if m.bridge != nil && (!want.On || m.running != want.Listen() || m.bridge.account != want.Account) {
		old := m.bridge
		m.bridge, m.running = nil, ""
		m.mu.Unlock()
		old.Close() // the port must be free before it is opened again
		m.mu.Lock()
	}
	m.problem = ""
	if !want.On || m.bridge != nil {
		return nil
	}
	switch {
	case want.Account == "":
		m.problem = "no account is chosen for the DNS bridge"
	case !m.host.Exists(want.Account):
		m.problem = "the account of the DNS bridge is gone"
	default:
		b, err := Start(Config{Listen: want.Listen(), Route: m.route(), Dial: m.host.Dial, Logf: m.host.Logf})
		if err != nil {
			m.problem = err.Error()
			break
		}
		b.account = want.Account
		m.bridge, m.running = b, want.Listen()
		return nil
	}
	return errors.New(m.problem)
}

// Set saves the change and then does it. If the bridge cannot listen, the
// error says why, and what was saved stays.
func (m *Manager) Set(p protocol.DNSBridgeParams) error {
	m.mu.Lock()
	next := m.settings
	if p.On != nil {
		next.On = *p.On
	}
	if p.Account != nil {
		if *p.Account != "" && !m.host.Exists(*p.Account) {
			m.mu.Unlock()
			return &BadError{"there is no such account"}
		}
		next.Account = *p.Account
	}
	if p.Address != nil {
		address, err := CheckAddress(*p.Address)
		if err != nil {
			m.mu.Unlock()
			return &BadError{err.Error()}
		}
		next.Address = address
	}
	if p.Port != nil {
		if err := CheckPort(*p.Port); err != nil {
			m.mu.Unlock()
			return &BadError{err.Error()}
		}
		next.Port = *p.Port
	}
	if next.On && next.Account == "" {
		m.mu.Unlock()
		return &BadError{"choose an account first"}
	}
	if next.On && next.Port == 0 {
		next.Port = DefaultPort // from now on it is the user's, and stays
	}
	if next == m.settings && !m.unreadable && m.problem == "" {
		m.mu.Unlock()
		return nil
	}
	if err := m.store.Save(next); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("the settings of the DNS bridge could not be saved, nothing changed: %w", err)
	}
	m.settings, m.unreadable = next, false
	err := m.applyLocked()
	m.mu.Unlock()
	m.host.Changed()
	if err != nil {
		return fmt.Errorf("the DNS bridge was saved but does not listen: %w", err)
	}
	return nil
}

// BadError is a wrong request.
type BadError struct{ Msg string }

func (e *BadError) Error() string { return e.Msg }

// View is for the snapshot.
func (m *Manager) View() *protocol.DNSBridge {
	m.mu.Lock()
	s, b, problem := m.settings, m.bridge, m.problem
	m.mu.Unlock()
	v := &protocol.DNSBridge{
		On: s.On, Account: s.Account, Address: s.host(), Port: s.port(),
		State: protocol.DNSBridgeOff, Outside: s.Outside(), Problem: problem,
	}
	switch {
	case b != nil:
		st := b.Stats()
		v.State, v.Listen, v.Problem = protocol.DNSBridgeOn, s.Listen(), st.LastProblem
		v.Queries, v.Failures = st.Queries, st.Failures
	case problem != "":
		v.State = protocol.DNSBridgeError
	case s.On:
		v.State = protocol.DNSBridgeStarting
	}
	return v
}

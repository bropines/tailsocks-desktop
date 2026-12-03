package server

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// An agent's change must be about the account exactly as it was checked, and
// as the user has seen it in a question. An operation of one account already
// waits for another one (Instance.op), but that begins only after the check.
// So an agent holds the turn of the account from its last check until its call
// has ended. All other calls that may change the account share the turn. They
// do not wait for each other, and only wait for an agent's change, as they
// would for its operation.
//
// An agent never waits in line for the turn: a lock that waits would also hold
// up those that come after it, such as a stop.

type turn struct {
	lock       sync.RWMutex
	generation uint64 // guarded by turns.mu
}

type turns struct {
	mu  sync.Mutex
	all map[string]*turn // only of accounts that exist or existed
}

func (t *turns) of(account string) *turn {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.all == nil {
		t.all = map[string]*turn{}
	}
	if t.all[account] == nil {
		t.all[account] = &turn{}
	}
	return t.all[account]
}

func (t *turns) next(one *turn) {
	t.mu.Lock()
	one.generation++
	t.mu.Unlock()
}

// looksOnly are calls about an account that cannot change it. A call that is
// not here counts as one that may, so a new one is never missed.
var looksOnly = map[string]bool{
	protocol.MethodAccountTraffic: true, protocol.MethodAccountDevice: true, protocol.MethodAccountSuggest: true,
	protocol.MethodAccountLive: true, protocol.MethodAccountExposure: true, protocol.MethodAccountLock: true,
	protocol.MethodAccountNetworks: true, protocol.MethodAccountPlaces: true, protocol.MethodAccountPing: true,
	protocol.MethodAccountNetcheck: true, protocol.MethodAccountDNS: true, protocol.MethodAccountDNSQuery: true,
	protocol.MethodNodeOptions: true, protocol.MethodNetmapCache: true, protocol.MethodLANAddresses: true,
	protocol.MethodAccountListeners: true, protocol.MethodAccountCLI: true, protocol.MethodAccountWebCheck: true,
	protocol.MethodAccountWhoIs: true, protocol.MethodAccountServePlan: true, protocol.MethodDriveProxyLogin: true,
	protocol.MethodAccountVersion: true, protocol.MethodAccountWake: true,
	// The app asks for these all the time while they are shown.
	protocol.MethodAccountSpeed: true, protocol.MethodAccountHistory: true,
}

// tailcatTurn is the turn key for TailCat tunnels, which belong to no account.
const tailcatTurn = "tailcat:"

// changedAccount says which account a call may change, or "". The parameters
// of others are not even read: turning off remote management, for example,
// must never wait.
func changedAccount(r protocol.Request) string {
	if !strings.HasPrefix(r.Method, "account.") && r.Method != protocol.MethodBackupRestore && r.Method != protocol.MethodDriveShareApply || looksOnly[r.Method] {
		return ""
	}
	var p struct {
		ID     string `json:"id"`
		Target string `json:"target"` // of a backup
		Change struct {
			ID string `json:"id"`
		} `json:"change"` // of Serve and Taildrive
	}
	json.Unmarshal(r.Params, &p) // the call itself says what is wrong with them
	for _, id := range []string{p.ID, p.Target, p.Change.ID} {
		if id != "" {
			return id
		}
	}
	return ""
}

func turnTarget(s *Server, r protocol.Request) string {
	if id := changedAccount(r); id != "" && s.hasAccount(id) {
		return id
	}
	if strings.HasPrefix(r.Method, "tailcat.") &&
		r.Method != protocol.MethodTailcatGet && r.Method != protocol.MethodTailcatAsk && r.Method != protocol.MethodTailcatLog {
		return tailcatTurn
	}
	return ""
}

// user is for a call of everybody but an agent. Call what it returns after it.
func (t *turns) user(s *Server, r protocol.Request) (done func()) {
	id := turnTarget(s, r)
	if id == "" {
		return func() {}
	}
	one := t.of(id)
	one.lock.RLock()
	return t.shared(one)
}

// shared is for who has just shared the turn.
func (t *turns) shared(one *turn) (done func()) {
	// Already now, so a question that is answered meanwhile is out of date.
	t.next(one)
	return func() {
		t.next(one)
		one.lock.RUnlock()
	}
}

// device is like user, for a change of a paired device. It does not wait
// longer than ctx, see supervisor.Config.Turn.
func (t *turns) device(ctx context.Context, account string) (done func(), ok bool) {
	one := t.of(account)
	for !one.lock.TryRLock() {
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(turnTry):
		}
	}
	return t.shared(one), true
}

const (
	turnWait = 3 * time.Second
	turnTry  = 20 * time.Millisecond
)

func (h agentHost) Turn(ctx context.Context, account string) (release func(), ok bool) {
	one := h.s.turns.of(account)
	for end := time.Now().Add(turnWait); !one.lock.TryLock(); {
		if time.Now().After(end) {
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(turnTry):
		}
	}
	return func() {
		h.s.turns.next(one)
		one.lock.Unlock()
	}, true
}

func (h agentHost) Generation(account string) uint64 {
	one := h.s.turns.of(account)
	h.s.turns.mu.Lock()
	defer h.s.turns.mu.Unlock()
	return one.generation
}

type goneKey struct{}

// withGone keeps a channel that is closed when the client has gone. Its calls
// go on, because a change that has begun must not end halfway.
func withGone(ctx context.Context, gone <-chan struct{}) context.Context {
	return context.WithValue(ctx, goneKey{}, gone)
}

func goneOf(ctx context.Context) <-chan struct{} {
	gone, _ := ctx.Value(goneKey{}).(<-chan struct{})
	return gone
}

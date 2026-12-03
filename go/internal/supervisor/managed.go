package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// Managing this computer from the account's tailnet, see docs/REMOTE.md and
// the package managed.
//
// Without a layer that listens, tailscaled would give the port's connections
// to 127.0.0.1. There another user of this computer could listen, and would
// get what a paired device sends, with its token. So:
//
//   - Whether it is on is recorded first, and while it is, reachPolicy closes
//     the port. So the next layer writes the same after a crash, and until
//     then the daemon keeps the policy that it has. It is only on if the file
//     of the pairings is there and does not say off (Manager.MarkOff).
//   - Nothing is taken before the daemon has had the time to read the policy
//     that has that line (managedClosed), each time again.
//   - The line only goes away once an "off" is recorded.
//
// Turning it on waits for the account's operations, and turning it off never
// does. An "off" that comes while an "on" waits wins.

// managing is an Instance's. Config.managedMu guards the records, and is only
// held for what does not wait for tailscaled. It is taken after Instance.op.
type managing struct {
	m    *managed.Manager
	kick chan struct{}

	mu      sync.Mutex
	on      bool
	offs    int                // how often it was turned off
	cancel  context.CancelFunc // of what managedLoop does now
	wipe    bool               // the pairings must be deleted before the next "on"
	state   string             // while it is on and tailscaled runs
	problem string             // of state
	// unsaved says that the last "off" is on the disk neither in accounts.json
	// nor as Manager.MarkOff. Only what is saved changes it. What becomes of
	// tailscaled or of state says nothing about the disk.
	unsaved string
	// recorded is what accounts.json says, and wipeOwed that an end is not in
	// it. An "off" that is missing there is tried again, see managedRetry.
	recorded, wipeOwed bool
	retry              *time.Timer
	tries              int
	left               bool
}

func (i *Instance) openManaged() {
	g := &i.managing
	g.kick = make(chan struct{}, 1)
	g.recorded, g.wipe, g.state = bool(i.acc.Managed), i.acc.ManagedWipe, protocol.ManagedWaiting
	g.m = managed.New(i.cfg.Dir(i.acc.ID), g.recorded, managedHost{i}, i.cfg.OnChange, i.logf)
	g.on = g.m.View().On
	g.mu.Lock()
	i.managedOwed()
	g.mu.Unlock()
	if g.wipe {
		// The last layer may have ended in between. The next "on" tries again.
		if err := g.m.End(); err != nil {
			i.logf("%v", err)
		}
	}
}

func (g *managing) set(state, problem string) {
	g.mu.Lock()
	g.state, g.problem = state, problem
	g.mu.Unlock()
}

// managedView needs neither i.mu nor tailscaled.
func (i *Instance) managedView(v protocol.Managed, process string) protocol.Managed {
	g := &i.managing
	g.mu.Lock()
	defer g.mu.Unlock()
	v.On, v.State, v.Problem = g.on, g.state, g.problem
	switch {
	case !g.on:
		v.State, v.Problem = protocol.ManagedOff, g.unsaved
	case process != protocol.ProcessRunning:
		v.State = protocol.ManagedWaiting
	}
	return v
}

// ManagedOn turns it on after checking that connections would come here. said
// is what the question has shown, see Manager.Agree. With nil the paired
// devices may do no more than before.
func (i *Instance) ManagedOn(ctx context.Context, said *protocol.ManagedRights, record func() error) error {
	g := &i.managing
	g.mu.Lock()
	offs := g.offs
	g.mu.Unlock()
	i.op.Lock()
	defer i.op.Unlock()
	if i.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if _, err := (managedHost{i}).Self(ctx); err != nil {
		return err
	}
	if err := i.managedServe(ctx, false); err != nil {
		return err
	}
	if err := i.managedFree(ctx); err != nil {
		return err
	}
	i.cfg.managedMu.Lock()
	defer i.cfg.managedMu.Unlock()
	g.mu.Lock()
	off, wipe := g.offs != offs, g.wipe
	g.mu.Unlock()
	if off {
		return fmt.Errorf("%w: it was turned off meanwhile", ErrState)
	}
	if wipe {
		if err := g.m.End(); err != nil {
			return fmt.Errorf("the old pairings could not be deleted, so it stays off: %w", err)
		}
	}
	if said != nil {
		if err := g.m.Agree(*said); err != nil {
			return err
		}
	}
	if err := record(); err != nil {
		return err
	}
	g.mu.Lock()
	g.recorded, g.wipeOwed = true, false
	g.mu.Unlock()
	if err := g.m.MarkOn(); err != nil { // also after a crash before this, it is off
		i.managedStop(false)
		g.m.Off()
		return errors.Join(fmt.Errorf("it is off, because it could not be saved: %w", err), i.managedSaved(err, false))
	}
	g.mu.Lock()
	g.on, g.wipe, g.unsaved = true, false, ""
	g.state, g.problem = protocol.ManagedStarting, ""
	g.m.On() // before the loop sees g.on
	g.mu.Unlock()
	select {
	case g.kick <- struct{}{}:
	default:
	}
	i.cfg.OnChange()
	return nil
}

// ManagedOff turns it off, also if that cannot be saved anywhere. Only then
// it is an error, and it would be on again with the next layer. The port
// stays closed until accounts.json says off.
func (i *Instance) ManagedOff(record func() error) error {
	i.cfg.managedMu.Lock()
	err := record()
	i.managedStop(false)
	i.managing.m.Off()
	err = i.managedSaved(err, false)
	i.cfg.managedMu.Unlock()
	return i.cfg.managedStopped(err)
}

// EndManaged is ManagedOff for all of them, and also deletes their pairings.
// record records both in one step for every account.
func (c *Config) EndManaged(all []*Instance, record func() error) error {
	c.managedMu.Lock()
	err := record()
	var lost, kept error
	for _, i := range all {
		i.managedStop(true)
	}
	for _, i := range all {
		i.managing.m.Off() // all of them, before the disk can be slow
	}
	for _, i := range all {
		if wiped := i.managing.m.End(); wiped != nil {
			kept = errors.Join(kept, fmt.Errorf("the pairings of %q are refused, but they are still on the disk. "+
				"It is tried again, and it cannot be turned on before that: %w", i.View().Name, wiped))
		}
		lost = cmp.Or(lost, i.managedSaved(err, true))
	}
	c.managedMu.Unlock()
	return errors.Join(c.managedStopped(lost), kept)
}

// managedStop needs Config.managedMu.
func (i *Instance) managedStop(wipe bool) {
	g := &i.managing
	g.mu.Lock()
	defer g.mu.Unlock()
	g.on = false
	g.offs++
	g.wipe = g.wipe || wipe
	if g.cancel != nil {
		g.cancel()
	}
}

// managedSaved is after an "off". It needs Config.managedMu. recorded says
// whether accounts.json has it. If not, the file of the pairings gets it too.
// It only returns an error if neither has it.
func (i *Instance) managedSaved(recorded error, wipe bool) error {
	g := &i.managing
	g.mu.Lock()
	if recorded == nil {
		g.recorded, g.wipeOwed = false, g.wipeOwed && !wipe
	}
	on := g.recorded
	g.wipeOwed = g.wipeOwed || wipe && recorded != nil
	g.mu.Unlock()
	var lost error
	if on { // without it, there is nothing that could turn it on
		i.logf("accounts.json still says that remote management is on: %v", recorded)
		if err := g.m.MarkOff(); err != nil {
			lost = errors.Join(recorded, err)
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.unsaved, g.tries = "", 0
	if lost != nil {
		g.unsaved = managedNotRecorded(lost).Error()
	}
	i.managedOwed()
	return lost
}

// managedOwed needs managing.mu.
func (i *Instance) managedOwed() {
	g := &i.managing
	if g.retry != nil {
		g.retry.Stop()
	}
	if i.cfg.ManagedOff != nil && !g.left && !g.on && (g.recorded || g.wipeOwed) {
		g.retry = time.AfterFunc(min(managedRetryEvery<<min(g.tries, 10), time.Minute), i.managedRetry)
	}
}

// managedRetryEvery is a variable for the tests.
var managedRetryEvery = 5 * time.Second

// managedRetry records an "off" in accounts.json, unless it is on by now.
func (i *Instance) managedRetry() {
	g := &i.managing
	i.cfg.managedMu.Lock()
	g.mu.Lock()
	owed, wipe, lost := !g.left && !g.on && (g.recorded || g.wipeOwed), g.wipeOwed, g.unsaved != ""
	g.mu.Unlock()
	if !owed {
		i.cfg.managedMu.Unlock()
		return
	}
	err := i.cfg.ManagedOff(i.acc.ID, wipe)
	marked := err != nil && lost && g.m.MarkOff() == nil
	g.mu.Lock()
	if err == nil {
		g.recorded, g.wipeOwed = false, false
	}
	if err == nil || marked {
		g.unsaved = ""
	}
	g.tries++
	i.managedOwed()
	g.mu.Unlock()
	i.cfg.managedMu.Unlock()
	if err == nil || marked {
		i.cfg.managedStopped(nil)
	}
}

func managedNotRecorded(err error) error {
	return fmt.Errorf("remote management is off now, but that could not be recorded, so it would be on again after a restart of TailSocks. Turn it off again: %w", err)
}

// managedStopped opens the port again if accounts.json says off. lost is of
// managedSaved.
func (c *Config) managedStopped(lost error) error {
	defer c.OnChange()
	if lost != nil {
		return managedNotRecorded(lost)
	}
	if err := c.UpdateReach(); err != nil {
		// Nothing is open because of it: the port only stays closed.
		c.logf("after turning off remote management: %v", err)
	}
	return nil
}

// leaveManaged ends it for good. Nothing is recorded.
func (i *Instance) leaveManaged() {
	g := &i.managing
	g.mu.Lock()
	if g.left = true; g.retry != nil {
		g.retry.Stop()
	}
	if g.cancel != nil {
		g.cancel()
	}
	g.mu.Unlock()
	g.m.Close()
}

// managedLoop belongs to a tailscaled that runs.
func (i *Instance) managedLoop(ctx context.Context) {
	g := &i.managing
	defer g.set(protocol.ManagedWaiting, "")
	for failures := 0; ; {
		try, cancel := context.WithCancel(ctx)
		g.mu.Lock()
		on := g.on
		g.cancel = cancel // so an "off" from now on ends this try
		g.mu.Unlock()
		var again <-chan time.Time
		if on {
			began := time.Now()
			err := i.serveManaged(try)
			if err != nil && try.Err() == nil {
				if time.Since(began) > stableAfter {
					failures = 0
				}
				failures++
				i.logf("remote management does not answer: %v", err)
				i.managedState(try, protocol.ManagedFailed, err.Error())
				again = time.After(restartDelay(failures))
			}
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-g.kick:
			failures = 0
		case <-again:
		}
	}
}

// managedState says nothing any more once its try has ended.
func (i *Instance) managedState(try context.Context, state, problem string) {
	g := &i.managing
	g.mu.Lock()
	if try.Err() == nil {
		g.state, g.problem = state, problem
	}
	g.mu.Unlock()
	i.cfg.OnChange()
}

// serveManaged returns when it has ended, or with why it cannot begin.
func (i *Instance) serveManaged(ctx context.Context) error {
	i.managedState(ctx, protocol.ManagedStarting, "")
	if err := i.managedClosed(); err != nil {
		return err
	}
	ln, err := managed.Listen(ctx, i.lc)
	if err != nil {
		return err
	}
	defer ln.Close()
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	i.managedState(ctx, protocol.ManagedOpen, "")
	return i.managing.m.Serve(ctx, ln)
}

// managedClosed returns nil once this account's daemon certainly closes the
// port to its tailnet.
func (i *Instance) managedClosed() error {
	if i.settings().ManagedPortOpen {
		return nil
	}
	if err := i.cfg.closeAndWait(nil, func() error { return nil }); err != nil {
		return fmt.Errorf("it is not certain that its port is closed to other programs: %w", err)
	}
	b, err := os.ReadFile(i.cfg.reachFile(i.acc.ID))
	if err != nil {
		return err
	}
	if p, ok := readPolicy(b); !ok || !p.closed[fmt.Sprintf("tcp %d", remote.Port)] {
		return errors.New("its port is not closed to other programs")
	}
	return nil
}

// managedFree says why tailscaled would not hand the connections over, before
// anything is recorded: it is too old, or another program takes them. It asks
// for them and lets go at once. One that comes meanwhile is closed. A phone
// that was paired before can send its token then, but nobody reads it.
func (i *Instance) managedFree(ctx context.Context) error {
	i.managing.mu.Lock()
	on := i.managing.on
	i.managing.mu.Unlock()
	if on {
		return nil // its state says it
	}
	for end := time.Now().Add(managedFreed); ; {
		ln, err := managed.Listen(ctx, i.lc)
		if err == nil {
			ln.Close()
			return nil
		}
		// After an "off" it can be our own for a moment.
		if !errors.Is(err, managed.ErrTaken) || time.Now().After(end) {
			return fmt.Errorf("%w: %w", ErrState, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// managedFreed is a variable for the tests.
var managedFreed = 3 * time.Second

// managedServe says why connections go to Serve, or that it is not known.
// Serve comes before us in tailscaled. With incoming it also says that the
// account lets none in.
func (i *Instance) managedServe(ctx context.Context, incoming bool) error {
	s, err := i.serveNow(ctx)
	if err != nil {
		return fmt.Errorf("it is not known whether Serve uses port %d: %w", remote.Port, err)
	}
	if servesManaged(s.config) {
		return fmt.Errorf("%w: Serve uses port %d of this account, so devices would get that and not TailSocks. Remove it there first", ErrState, remote.Port)
	}
	if incoming && s.prefs.ShieldsUp {
		return fmt.Errorf("%w: this account blocks incoming connections, so no device gets here", ErrState)
	}
	return nil
}

// servesManaged leaves out Services: those have their own addresses.
func servesManaged(sc *ipn.ServeConfig) bool {
	if sc == nil {
		return false
	}
	if sc.TCP[remote.Port] != nil {
		return true
	}
	for _, f := range sc.Foreground {
		if servesManaged(f) {
			return true
		}
	}
	return false
}

// keepsManaged refuses a change of Serve that would take the connections.
func (i *Instance) keepsManaged(next *ipn.ServeConfig) error {
	g := &i.managing
	g.mu.Lock()
	on := g.on
	g.mu.Unlock()
	if on && servesManaged(next) {
		return serveError(protocol.CodeServeListen, "port %d is for managing this computer, which is on for this account. Choose another port, or turn that off first", remote.Port)
	}
	return nil
}

// ManagedPage is also there without a connection.
func (i *Instance) ManagedPage(ctx context.Context, code string) protocol.ManagedPage {
	p := i.managing.m.Page(code)
	p.Managed = i.managedView(p.Managed, i.View().Process)
	if p.Managed.State == protocol.ManagedOpen {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		if err := i.managedServe(ctx, true); err != nil {
			p.Unreachable = err.Error()
		}
	}
	return p
}

// ManagedCode makes no code that nobody could use.
func (i *Instance) ManagedCode(ctx context.Context, said *protocol.ManagedRights) (protocol.ManagedCode, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.managedServe(ctx, true); err != nil {
		return protocol.ManagedCode{}, err
	}
	c, err := i.managing.m.Code(ctx, said)
	i.cfg.OnChange()
	return c, err
}

func (i *Instance) ManagedHide(code string) { i.managing.m.Hide(code) }

func (i *Instance) ManagedRemove(node string) error {
	defer i.cfg.OnChange()
	return i.managing.m.Remove(node)
}

func (i *Instance) ManagedSeen(last int64, events []int64) error {
	defer i.cfg.OnChange()
	return i.managing.m.Seen(last, events)
}

// managedFollow deletes the pairings like pairingsFollow. Nobody is let in
// with them in any case: each request checks the identity itself.
func (i *Instance) managedFollow(ctx context.Context, loggedOut bool) {
	if i.managing.m.Empty() {
		return
	}
	if loggedOut {
		i.managing.m.Clear()
	} else if self, err := (managedHost{i}).Self(ctx); err == nil {
		i.managing.m.Follow(self.Identity)
	}
	i.cfg.OnChange()
}

// managedReady lets an undo go on that has waited for it.
func (i *Instance) managedReady(st *ipnstate.Status) {
	if connected(st) == nil {
		i.managing.m.Ready()
	}
}

// managedHost is managed.Host.
type managedHost struct{ i *Instance }

var errManagedUnknown = errors.New("tailscaled does not say for certain which device this is")

func (h managedHost) WhoIs(ctx context.Context, addr netip.Addr) (c managed.Caller, err error) {
	who, err := h.i.lc.WhoIs(ctx, addr.String())
	if err != nil {
		return c, err
	}
	n := who.Node
	if n == nil || !remote.IsNodeID(string(n.StableID)) || n.Key.IsZero() || n.Expired || n.UnsignedPeerAPIOnly ||
		// It must be its own address, not one behind it.
		!slices.Contains(n.Addresses, netip.PrefixFrom(addr, addr.BitLen())) {
		return c, errManagedUnknown
	}
	c = managed.Caller{
		Node: string(n.StableID), Key: n.Key.String(), User: int64(n.User),
		Tagged: len(n.Tags) > 0, Shared: n.Sharer != 0,
	}
	name := n.ComputedName
	if n.Hostinfo.Valid() {
		c.Shared = c.Shared || n.Hostinfo.ShareeNode()
		name = cmp.Or(name, n.Hostinfo.Hostname())
	}
	label, _, _ := strings.Cut(n.Name, ".")
	c.Name = remote.Clean(cmp.Or(name, label), 64)
	if who.UserProfile != nil {
		c.Login = remote.Clean(who.UserProfile.LoginName, 128)
	}
	return c, nil
}

// Self needs a connected account, and answers nothing that it is not told.
func (h managedHost) Self(ctx context.Context) (s managed.Self, err error) {
	if err := h.i.needRunning(); err != nil {
		return s, err
	}
	st, err := h.i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return s, err
	}
	if st.TUN {
		return s, managed.ErrTUN
	}
	if st.Self == nil || st.Self.ID == "" || !st.HaveNodeKey {
		return s, errors.New("tailscaled does not say which device this computer is")
	}
	prefs, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return s, err
	}
	return managed.Self{
		Identity: managed.Identity{Account: h.i.acc.ID, Node: string(st.Self.ID), Control: prefs.ControlURL},
		User:     int64(st.Self.UserID), Tagged: st.Self.IsTagged(),
		Name:    remote.Clean(st.Self.HostName, 64),
		DNSName: remote.Clean(strings.TrimSuffix(st.Self.DNSName, "."), 255),
	}, nil
}

func (h managedHost) Status(ctx context.Context) (s managed.Status, err error) {
	st, err := h.i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return s, err
	}
	prefs, err := h.i.lc.GetPrefs(ctx)
	if err != nil {
		return s, err
	}
	s = managed.Status{
		State: st.BackendState, Version: st.Version, AppVersion: h.i.cfg.Version, Health: st.Health, OS: osName(),
		Offers: managedOffers(prefs, st),
	}
	if st.Self != nil && st.Self.KeyExpiry != nil {
		s.KeyExpiry = unixOrZero(*st.Self.KeyExpiry)
	}
	// Also one that is selected but not there.
	id, online := string(prefs.ExitNodeID), false
	if e := st.ExitNodeStatus; e != nil {
		id, online = string(e.ID), e.Online
	}
	if id != "" {
		s.ExitNode = &managed.ExitNode{ID: id, Online: online, Selected: true}
		for _, p := range h.i.View().Peers {
			if p.ID == id {
				name, _, _ := strings.Cut(p.Name, ".")
				s.ExitNode.Name = remote.Clean(name, 64)
			}
		}
	}
	h.i.mu.Lock()
	process := h.i.id
	h.i.mu.Unlock()
	if process.PID != 0 {
		if started, err := process.StartedAt(); err == nil {
			s.Since = started.Unix()
		}
	}
	return s, nil
}

func osName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return runtime.GOOS
}

// Package server answers tailsocksd's clients.
package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/admin"
	"github.com/bropines/tailsocks-desktop/go/internal/agents"
	"github.com/bropines/tailsocks-desktop/go/internal/dnsbridge"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/managed"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/trustednet"
	"github.com/bropines/tailsocks-desktop/go/internal/update"
)

const (
	writeTimeout = 10 * time.Second // then the client is dropped
	maxParallel  = 16               // requests of one client
	lockWait     = 3 * time.Second
)

type Options struct {
	// TrustedNetwork is replaced in tests; nil reads the host network.
	TrustedNetwork func(context.Context) (trustednet.Network, error)
	Root           string
	Tailscaled     string
	Version        string
	Build          string   // see protocol.Layer
	Env            []string // added to each tailscaled's environment
	Logf           func(format string, a ...any)
	Downloads      func() (string, error) // nil for the user's own downloads folder
	Environ        []string               // see supervisor.Config
	TUN            TUNHost                // in tests, instead of the real service
	TUNNode        TUNNodeHost            // in tests, its tailscaled
	Tailcat        string                 // tailsocks-cat; empty is the one next to tailscaled
	TailcatMap     string                 // in tests, see supervisor.TailcatConfig
	AlsoKept       []string               // see supervisor.Config
	// Managed allows turning on remote management of this computer. It is
	// still off for each account at first. Turning it off always works.
	Managed bool
	// Spawned is when the program that wanted this layer started it. A stop by
	// the user after it ends this layer before it starts anything. Zero is the
	// time New is called.
	Spawned time.Time
	// BeforeLock runs before the folder is taken; in tests.
	BeforeLock func()
}

func nothing() error { return nil }

type Server struct {
	opt  Options
	cfg  *supervisor.Config
	lock *os.File
	ln   net.Listener
	ctx  context.Context
	stop context.CancelFunc

	mu        sync.Mutex // the accounts: store, order and instances
	store     *account.Store
	instances map[string]*supervisor.Instance
	closing   bool

	subMu sync.Mutex
	seq   uint64
	subs  map[chan struct{}]struct{}

	conns sync.WaitGroup

	checks doctor.Runner

	updates update.Checker

	presets *account.Presets

	tun     *tun     // nil without the preview
	tunNode *tunNode // the same

	admin   *admin.Console
	tailcat tailcats
	tv      tvSignIn
	agents  *agents.Keeper
	turns   turns
	trusted trustedWatch
	pac     pacWatch
	dns     *dnsbridge.Manager
}

// Folder makes the data folder and returns its one name: the socket's name
// depends on it.
func Folder(root string) (string, error) {
	if err := os.MkdirAll(filepath.Join(root, "accounts"), 0o700); err != nil {
		return "", err
	}
	// First Abs: the current folder may have been reached through a link.
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(root)
}

// New takes the folder, starts the enabled accounts and listens. Call Serve.
func New(opt Options) (*Server, error) {
	born := time.Now()
	if !opt.Spawned.IsZero() && opt.Spawned.Before(born) {
		born = opt.Spawned
	}
	root, err := Folder(opt.Root)
	if err != nil {
		return nil, err
	}
	opt.Root = root
	if _, err := os.Stat(opt.Tailscaled); err != nil {
		return nil, fmt.Errorf("tailscaled is missing: %w", err)
	}
	s := &Server{opt: opt, instances: map[string]*supervisor.Instance{}, subs: map[chan struct{}]struct{}{}}
	s.tailcat.kick = make(chan struct{}, 1) // before anything calls changed
	s.updates.Environ = opt.Environ
	s.updates.Account = s.accountProxy
	s.presets = account.OpenPresets(root)
	s.admin = admin.New(root, adminHost{s}, opt.Environ)
	s.admin.Changed = s.changed
	s.agents = agents.Open(root, s.changed)
	s.tun = newTUN(opt.TUN, opt.Environ)
	s.tunNode = newTUNNode(s.tun, opt.TUNNode)
	path, err := ipc.Path(root, "layer")
	if err != nil {
		return nil, err
	}
	// A layer that is ending no longer listens but still has the lock for a
	// moment. After an update this is the normal case. Never wait for one that
	// listens: if the user ended it meanwhile, this one would start everything
	// again.
	if opt.BeforeLock != nil {
		opt.BeforeLock()
	}
	for end := time.Now().Add(lockWait); ; time.Sleep(50 * time.Millisecond) {
		s.lock, err = lock.Take(filepath.Join(root, "lock"))
		if err == nil {
			break
		}
		if !errors.Is(err, lock.ErrHeld) || time.Now().After(end) || listens(path) {
			return nil, err
		}
	}
	fail := func(err error) (*Server, error) {
		s.lock.Close()
		return nil, err
	}
	// The layer that had the folder may have been ended by the user while this
	// one waited for it. Then this one must not take its place.
	if stopped, err := stoppedSince(root, born); err != nil {
		return fail(err)
	} else if stopped {
		return fail(ErrStopped)
	}
	if s.store, err = account.Open(root); err != nil {
		return fail(err)
	}
	s.cfg = &supervisor.Config{Root: root, Tailscaled: opt.Tailscaled, Env: opt.Env, Logf: opt.Logf, OnChange: s.changed, Downloads: opt.Downloads, Environ: opt.Environ, Accounts: s.accounts, Closed: s.closedPorts, Follows: s.followsReach, OnMayBeOpen: s.mayBeOpen, AlsoKept: opt.AlsoKept, LoginPrefsUsed: s.loginPrefsUsed, Version: opt.Version}
	s.cfg.ManagedOff = s.managedOff
	s.openDNSBridge()
	s.cfg.Turn = s.turns.device
	if err := s.openTailcats(); err != nil {
		return fail(err)
	}
	s.finishRemovals()
	s.finishRestore()
	for _, a := range s.store.List() {
		if s.instances[a.ID], err = supervisor.New(s.cfg, a); err != nil {
			return fail(err)
		}
	}
	for _, a := range s.store.List() {
		// The last tailsocksd may have died between recording a stop and
		// stopping. An error is shown in the account.
		if !a.Enabled {
			if err := s.instances[a.ID].Stop(nothing); err != nil {
				opt.Logf("account %s: %v", a.ID, err)
			}
		}
	}
	if s.ln, err = ipc.Listen(path); err != nil {
		return fail(err)
	}
	s.ctx, s.stop = context.WithCancel(context.Background()) // mayBeOpen needs it
	s.conns.Go(s.watchTrustedNetworks)
	s.conns.Go(s.watchPAC)
	s.startDNSBridge()
	s.updateReach()
	s.conns.Go(s.trimLogs)
	s.conns.Go(s.watchClosedPorts)
	for _, a := range s.store.List() {
		if a.Enabled {
			s.instances[a.ID].Start(nothing) // only record can fail
		}
		s.instances[a.ID].OpenDriveProxy()
	}
	s.startTailcats()
	opt.Logf("listening on %s", path)
	return s, nil
}

func listens(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	c, err := ipc.Dial(ctx, path)
	if err == nil {
		c.Close()
	}
	return err == nil
}

// Serve answers clients until Close or a "shutdown" request. The daemons of
// accounts that were not stopped go on running.
func (s *Server) Serve() error {
	var err error
	for {
		var c net.Conn
		if c, err = s.ln.Accept(); err != nil {
			break
		}
		s.conns.Go(func() { s.handle(c) })
	}
	closed := s.ctx.Err() != nil
	s.Close()
	s.conns.Wait()
	s.mu.Lock()
	s.closing = true // no more starts
	all := slices.Collect(maps.Values(s.instances))
	s.mu.Unlock()
	for _, i := range all {
		i.Leave()
	}
	for _, t := range s.allTailcats() {
		t.Leave()
	}
	s.cfg.Close() // after the last start, which may begin them again
	s.lock.Close()
	if closed || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

// Close makes Serve return. It may be called more than once.
func (s *Server) Close() {
	s.stop()
	s.ln.Close()
}

// changed tells every subscriber that there is a new snapshot. Several changes
// may become one event, so a slow client only misses what is old anyway.
func (s *Server) changed() {
	s.tailcat.wake()
	s.subMu.Lock()
	defer s.subMu.Unlock()
	s.seq++
	for c := range s.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (s *Server) snapshot() protocol.Snapshot {
	// The number first: a change in between makes another event, so a client
	// never ends with an old view under the newest number.
	s.subMu.Lock()
	snap := protocol.Snapshot{Seq: s.seq, Accounts: []protocol.Account{}}
	s.subMu.Unlock()
	snap.DNSBridge = s.dns.View() // before s.mu: the manager asks for accounts with its own lock
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.store.List() {
		snap.Accounts = append(snap.Accounts, s.instances[a.ID].View())
	}
	snap.Tailcat = s.tailcat.view()
	snap.Admin = s.admin.Found()
	snap.Agents = s.agents.View()
	return snap
}

type client struct {
	s  *Server
	c  net.Conn
	mu sync.Mutex // one line at a time
}

func (c *client) send(m protocol.Message) {
	b, err := json.Marshal(m)
	if err == nil && len(b) >= protocol.MaxMessage {
		err = fmt.Errorf("a message of %d bytes is too long", len(b))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.c.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err = c.c.Write(append(b, '\n'))
	}
	if err != nil {
		if !errors.Is(err, net.ErrClosed) {
			c.s.opt.Logf("client dropped: %v", err)
		}
		c.c.Close() // half a line would make everything after it unreadable
	}
}

func (c *client) reply(id uint64, result any, err error) {
	m := protocol.Message{ID: id}
	if err == nil {
		m.Result, err = json.Marshal(result)
	}
	if err != nil {
		m.Result, m.Error = nil, asError(err)
	}
	c.send(m)
}

func asError(err error) *protocol.Error {
	var e *protocol.Error
	switch {
	case errors.As(err, &e):
		return e
	case errors.Is(err, supervisor.ErrState):
		return &protocol.Error{Code: protocol.CodeState, Message: err.Error()}
	}
	return &protocol.Error{Code: protocol.CodeFailed, Message: err.Error(), ReasonCode: managed.ReasonCode(err)}
}

func bad(format string, a ...any) error {
	return &protocol.Error{Code: protocol.CodeBadRequest, Message: fmt.Sprintf(format, a...)}
}

func (s *Server) handle(conn net.Conn) {
	c := &client{s: s, c: conn}
	ctx, cancel := context.WithCancel(s.ctx)
	var wg sync.WaitGroup
	// On shutdown let the answers out first, then close.
	stopClose := context.AfterFunc(s.ctx, func() { conn.SetReadDeadline(time.Now()) })
	defer func() {
		stopClose()
		wg.Wait()
		cancel()
		conn.Close()
	}()
	gone := make(chan struct{}) // before the calls that still run have ended
	defer close(gone)
	ctx = withGone(ctx, gone)
	in := bufio.NewScanner(conn)
	in.Buffer(make([]byte, 0, 4096), protocol.MaxRequest)
	slots := make(chan struct{}, maxParallel)
	greeted := false
	for in.Scan() {
		var r protocol.Request
		if err := json.Unmarshal(in.Bytes(), &r); err != nil || r.ID == 0 || r.Method == "" {
			c.reply(r.ID, nil, bad("not a request with an id and a method"))
			return
		}
		if !greeted && r.Method == protocol.MethodShutdown {
			result, after, err := s.call(ctx, r)
			c.reply(r.ID, result, err)
			if after != nil {
				after()
			}
			return
		}
		if !greeted {
			p, err := s.hello(r)
			if err != nil {
				m := protocol.Message{ID: r.ID, Error: asError(err)}
				if m.Error.Code == protocol.CodeProtocol {
					m.Layer = &protocol.Layer{Version: s.opt.Version, Build: s.opt.Build}
				}
				c.send(m)
				return
			}
			greeted = true
			var events chan struct{}
			if p.Events { // subscribe before the snapshot, so nothing is lost between
				events = s.subscribe()
				defer s.unsubscribe(events)
			}
			if p.Events && p.Questions {
				s.agents.AppCame()
				defer s.agents.AppGone()
			}
			snap := protocol.Snapshot{Accounts: []protocol.Account{}}
			if p.Events || !p.Brief {
				snap = s.snapshot()
			}
			c.reply(r.ID, protocol.HelloResult{Protocol: protocol.Version, Version: s.opt.Version, Snapshot: snap, Build: s.opt.Build, Capabilities: s.capabilities()}, nil)
			// The app makes a new connection for each request. If those were
			// logged, whoever follows this log would always find something
			// new in it, only because of asking.
			if p.Events {
				s.opt.Logf("client %.40q connected", p.Client)
			}
			if p.Events {
				evCtx, evCancel := context.WithCancel(ctx)
				defer evCancel()
				wg.Go(func() { c.events(evCtx, events) })
			}
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			result, after, err := s.call(ctx, r)
			c.reply(r.ID, result, err)
			if after != nil {
				after()
			}
		})
	}
	if err := in.Err(); errors.Is(err, bufio.ErrTooLong) {
		c.reply(0, nil, bad("a message is longer than %d bytes", protocol.MaxRequest))
	}
}

func (s *Server) subscribe() chan struct{} {
	c := make(chan struct{}, 1)
	s.subMu.Lock()
	s.subs[c] = struct{}{}
	s.subMu.Unlock()
	return c
}

func (s *Server) unsubscribe(c chan struct{}) {
	s.subMu.Lock()
	delete(s.subs, c)
	s.subMu.Unlock()
}

func (c *client) events(ctx context.Context, changed <-chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			if c.s.ctx.Err() != nil {
				c.send(protocol.Message{Event: protocol.EventShutdown})
			}
			return
		case <-changed:
			snap := c.s.snapshot()
			c.send(protocol.Message{Event: protocol.EventSnapshot, Snapshot: &snap})
		}
	}
}

func (s *Server) hello(r protocol.Request) (p protocol.HelloParams, err error) {
	if r.Method != protocol.MethodHello {
		return p, bad("the first request must be %q", protocol.MethodHello)
	}
	// Other fields of hello may be new, so only here unknown ones are fine.
	if err := json.Unmarshal(r.Params, &p); err != nil {
		return p, bad("hello: %v", err)
	}
	if p.Client == protocol.ClientOldMCP {
		return p, &protocol.Error{Code: protocol.CodeAgentToken, Message: "this \"tailsocks mcp\" is from before an update of TailSocks and knows no tokens, " +
			"and nothing works without one. Restart the program of the AI agent, and create a token in TailSocks, under Settings, AI agents (MCP)"}
	}
	if p.Protocol != protocol.Version {
		return p, &protocol.Error{
			Code:    protocol.CodeProtocol,
			Message: fmt.Sprintf("the client speaks protocol %d, tailsocksd %s speaks %d: restart TailSocks", p.Protocol, s.opt.Version, protocol.Version),
		}
	}
	return p, nil
}

// params rejects unknown fields: a misspelled one must not be ignored. The
// error never repeats the parameters, which may hold a key.
func params[T any](r protocol.Request) (p T, err error) {
	d := json.NewDecoder(bytes.NewReader(r.Params))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		var syntax *json.SyntaxError
		var typ *json.UnmarshalTypeError
		switch {
		case errors.As(err, &typ):
			return p, bad("%s: the field %q has the wrong type", r.Method, typ.Field)
		case errors.As(err, &syntax), len(r.Params) == 0:
			return p, bad("%s: the parameters are missing or not JSON", r.Method)
		}
		return p, bad("%s: unknown or wrong parameters", r.Method)
	}
	return p, nil
}

type empty struct{}

// handlers holds the methods; each feature adds its own in an init.
// "hello" and "shutdown" are special and not here.
var handlers = map[string]func(s *Server, ctx context.Context, r protocol.Request) (any, error){}

// handle adds a method whose parameters are a T.
func handle[T any](method string, f func(s *Server, ctx context.Context, p T) (any, error)) {
	if handlers[method] != nil {
		panic("two handlers for " + method)
	}
	handlers[method] = func(s *Server, ctx context.Context, r protocol.Request) (any, error) {
		p, err := params[T](r)
		if err != nil {
			return nil, err
		}
		return f(s, ctx, p)
	}
}

// call runs one request. after, if not nil, runs once the answer is out.
func (s *Server) call(ctx context.Context, r protocol.Request) (result any, after func(), err error) {
	if r.Method == protocol.MethodShutdown {
		p, err := params[protocol.ShutdownParams](r)
		if err == nil && p.StopAccounts {
			err = s.stopAll()
		}
		if err != nil {
			return nil, nil, err // go on running, so that the reason can be seen
		}
		return empty{}, func() {
			// Before Close, so before the lock is released. Without the mark
			// the layer still ends, as asked.
			if err := recordStop(s.opt.Root, time.Now()); err != nil {
				s.opt.Logf("cannot record the stop: %v", err)
			}
			s.Close()
		}, nil
	}
	h := handlers[r.Method]
	if h == nil {
		return nil, nil, bad("unknown method %.40q", r.Method)
	}
	defer s.turns.user(s, r)()
	result, err = h(s, ctx, r)
	return result, nil, err
}

func notFound(id string) error {
	return &protocol.Error{Code: protocol.CodeNotFound, Message: fmt.Sprintf("there is no account %.40q", id)}
}

func (s *Server) instance(id string) (*supervisor.Instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.instances[id]
	if !ok {
		return nil, notFound(id)
	}
	return i, nil
}

func (s *Server) add(ctx context.Context, p protocol.AddParams) (protocol.Account, error) {
	way, err := s.firstWay(p.Way)
	if err != nil {
		return protocol.Account{}, err
	}
	busy := s.notTailcat(portBusy(ctx)) // not with s.mu
	s.mu.Lock()
	i, err := s.addWith(p, way, busy)
	s.mu.Unlock()
	if err != nil {
		return protocol.Account{}, err
	}
	s.updateReach()
	s.changed()
	return i.View(), nil
}

// record changes the stored accounts for an operation on one of them.
func (s *Server) record(id string, change func() error) func() error {
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.instances[id]; !ok {
			return notFound(id)
		}
		return change()
	}
}

// enable records first what the user wants. If tailsocksd dies in between, the
// next one does that and not the opposite.
func (s *Server) enable(id string, on bool) error {
	i, err := s.instance(id)
	if err != nil {
		return err
	}
	record := s.record(id, func() error {
		if on && s.closing {
			return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
		}
		return s.store.SetEnabled(id, on)
	})
	if on {
		return i.StartUser(record)
	}
	// A stop by the user ends going direct: the exit node is selected again,
	// now or with the next start.
	if err := i.ExitReturn(context.Background()); err != nil {
		s.opt.Logf("account %s: %v", id, err)
	}
	return i.StopUser(record)
}

func (s *Server) rename(p protocol.RenameParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	name, err := account.CheckName(p.Name)
	if err != nil {
		return bad("%v", err)
	}
	return i.Rename(name, s.record(p.ID, func() error { return s.store.Rename(p.ID, name) }))
}

// stopAll stops the daemons but keeps what the user wants: the same accounts
// start with the next tailsocksd.
func (s *Server) stopAll() error {
	s.mu.Lock()
	s.closing = true // no new starts meanwhile
	all := slices.Collect(maps.Values(s.instances))
	s.mu.Unlock()
	tunnels := s.allTailcats()
	errs := make([]error, len(all)+len(tunnels))
	var wg sync.WaitGroup
	for n, i := range all {
		wg.Go(func() { errs[n] = i.Stop(nothing) })
	}
	for n, t := range tunnels {
		wg.Go(func() { errs[len(all)+n] = t.Pause() })
	}
	wg.Wait()
	err := errors.Join(errs...)
	if err != nil {
		s.mu.Lock()
		s.closing = false
		s.mu.Unlock()
	}
	return err
}

// remove deletes the account with its keys. The node stays in the tailnet
// until it is removed there.
func (s *Server) remove(id string) error {
	i, err := s.instance(id)
	if err != nil {
		return err
	}
	s.closePAC(id)
	err = i.Remove(s.record(id, func() error {
		if err := s.store.Remove(id); err != nil {
			return err
		}
		delete(s.instances, id)
		return nil
	}))
	s.updateReach()
	s.changed()
	return err
}

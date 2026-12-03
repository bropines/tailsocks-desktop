package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/types/key"
)

// The rules for a TailCat tunnel are in tailcat.go of the supervisor. Here is
// what needs the accounts too.

const (
	tailcatUser    = "tailcat" // of its SOCKS5 proxy
	maxTailcatName = 100
)

type tailcats struct {
	cfg     *supervisor.TailcatConfig // like problem, set once in openTailcats
	problem string

	// Guarded by Server.mu. Never call a tunnel with it, except for its View.
	store   *account.Tailcats
	tunnels map[string]*supervisor.TailcatTunnel

	// ports are read without Server.mu: the accounts ask for them with it.
	ports atomic.Pointer[tailcatPorts]
	kick  chan struct{} // see watchTailcats
}

type tailcatPorts struct {
	listens []int          // closed to every tailnet
	targets []int          // of servers; those belong to other programs
	names   map[int]string // which no account may get, and the tunnel's name
}

func init() {
	handle(protocol.MethodTailcatSave, func(s *Server, ctx context.Context, p protocol.TailcatSettings) (any, error) {
		return s.saveTailcat(ctx, p)
	})
	handle(protocol.MethodTailcatGet, func(s *Server, _ context.Context, p protocol.TailcatParams) (any, error) {
		return s.tailcatSettings(p.ID)
	})
	handle(protocol.MethodTailcatAsk, func(s *Server, ctx context.Context, p protocol.TailcatParams) (any, error) {
		t, err := s.tailcatTunnel(p.ID)
		if err != nil {
			return nil, err
		}
		plan, _, err := t.Plan(ctx)
		return plan, err
	})
	handle(protocol.MethodTailcatStart, func(s *Server, ctx context.Context, p protocol.TailcatStartParams) (any, error) {
		t, err := s.tailcatTunnel(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, t.Start(ctx, p.Token)
	})
	handle(protocol.MethodTailcatStop, func(s *Server, _ context.Context, p protocol.TailcatParams) (any, error) {
		t, err := s.tailcatTunnel(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, t.Stop()
	})
	handle(protocol.MethodTailcatRemove, func(s *Server, _ context.Context, p protocol.TailcatParams) (any, error) {
		return empty{}, s.removeTailcat(p.ID)
	})
	handle(protocol.MethodTailcatForget, func(s *Server, _ context.Context, p protocol.TailcatParams) (any, error) {
		return empty{}, s.forgetTailcatRelay(p.ID)
	})
	handle(protocol.MethodTailcatCreate, func(s *Server, ctx context.Context, p protocol.TailcatParams) (any, error) {
		return empty{}, s.createTailcat(ctx, p.ID)
	})
	handle(protocol.MethodTailcatCopy, func(s *Server, _ context.Context, p protocol.TailcatCopyParams) (any, error) {
		return s.copyTailcat(p)
	})
	handle(protocol.MethodTailcatLog, func(s *Server, _ context.Context, p protocol.TailcatParams) (any, error) {
		t, err := s.tailcatTunnel(p.ID)
		if err != nil {
			return nil, err
		}
		return t.Log(), nil
	})
}

// openTailcats reads the tunnels and starts nothing. It comes before the
// first policy is written. Without the list, nobody would know which ports
// must be closed, so that is an error.
func (s *Server) openTailcats() error {
	store, err := account.OpenTailcats(s.opt.Root)
	if err != nil {
		return err
	}
	name := "tailsocks-cat"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cfg := &supervisor.TailcatConfig{
		Config:     s.cfg,
		Program:    cmp.Or(s.opt.Tailcat, filepath.Join(filepath.Dir(s.opt.Tailscaled), name)),
		Map:        s.opt.TailcatMap,
		Get:        s.getTailcat,
		Save:       s.changeTailcat,
		Check:      s.checkTailcat,
		Ports:      s.tailcat.listens,
		Protection: s.tailcatProtection,
		Follows:    s.followsReach,
		TUN:        s.tailcatTUN,
	}
	if _, err := os.Stat(cfg.Program); err != nil {
		s.tailcat.problem = fmt.Sprintf("a part of TailSocks, tailsocks-cat, is missing: %v", err)
	}
	tunnels := map[string]*supervisor.TailcatTunnel{}
	for _, t := range store.List() {
		if tunnels[t.ID], err = supervisor.NewTailcat(cfg, t.ID); err != nil {
			return err
		}
	}
	if err := cfg.CleanTailcats(store.List()); err != nil {
		s.opt.Logf("something of a removed TailCat tunnel is still there: %v", err)
	}
	s.mu.Lock()
	s.tailcat.cfg, s.tailcat.store, s.tailcat.tunnels = cfg, store, tunnels
	s.tailcat.note()
	s.mu.Unlock()
	s.cfg.AlsoClosed = s.tailcat.listens
	return nil
}

// startTailcats looks for the processes of all tunnels, and starts those that
// the user wants. The layer does not wait for them.
func (s *Server) startTailcats() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tailcat.store.List() {
		tunnel := s.tailcat.tunnels[t.ID]
		s.conns.Go(func() {
			if err := tunnel.Begin(); err != nil { // the tunnel shows it too
				s.opt.Logf("TailCat tunnel %s: %v", t.ID, err)
			}
		})
	}
	s.conns.Go(s.watchTailcats)
}

func (s *Server) allTailcats() []*supervisor.TailcatTunnel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Collect(maps.Values(s.tailcat.tunnels))
}

// note needs Server.mu. Call it after each change of the store.
func (c *tailcats) note() {
	p := tailcatPorts{names: map[int]string{}}
	for _, t := range c.store.List() {
		for _, port := range t.Listens() {
			p.listens = append(p.listens, port)
			p.names[port] = t.Name
		}
		for _, port := range t.AllTargets() {
			p.targets = append(p.targets, port)
			p.names[port] = t.Name
		}
	}
	c.ports.Store(&p)
}

func (c *tailcats) listens() []int {
	if p := c.ports.Load(); p != nil {
		return slices.Clone(p.listens)
	}
	return nil
}

// view needs Server.mu.
func (c *tailcats) view() *protocol.Tailcat {
	if c.store == nil {
		return nil
	}
	v := &protocol.Tailcat{Tunnels: []protocol.TailcatTunnel{}, Problem: c.problem}
	for _, t := range c.store.List() {
		v.Tunnels = append(v.Tunnels, c.tunnels[t.ID].View(t))
	}
	return v
}

// wake never waits.
func (c *tailcats) wake() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// watchTailcats looks at the running tunnels again after every change of a
// kill switch, whatever has changed it. The look itself is cheap.
func (s *Server) watchTailcats() {
	last := killSwitches(s.accounts())
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.tailcat.kick:
		}
		now := killSwitches(s.accounts())
		if now == last {
			continue
		}
		last = now
		s.recheckTV()
		var wg sync.WaitGroup
		for _, t := range s.allTailcats() {
			wg.Go(t.Recheck)
		}
		wg.Wait()
	}
}

// killSwitches changes when one is turned on or off, or with its settings.
// Choosing another exit node does not change the protection itself: the
// question says that the tunnel goes around all of them.
func killSwitches(accounts []account.Account) string {
	var b strings.Builder
	for _, a := range accounts {
		if a.Options.KillSwitch {
			b.WriteString(killSwitch(a))
		}
	}
	return b.String()
}

func killSwitch(a account.Account) string {
	o := a.Options
	return fmt.Sprintf("%s %t %t %t %t %q\n", a.ID, o.KillSwitch, o.KillSwitchDNS, o.KillSwitchCGNAT, o.KillSwitchSearch, o.KillSwitchAllow)
}

func (s *Server) accountsWithInstances() ([]account.Account, map[string]*supervisor.Instance) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.List(), maps.Clone(s.instances)
}

// tailcatProtection also counts the kill switch of a daemon that still runs
// with it, and what is not known.
func (s *Server) tailcatProtection() (p supervisor.TailcatProtection) {
	accounts, instances := s.accountsWithInstances()
	var all strings.Builder
	for _, a := range accounts {
		on := true
		if i := instances[a.ID]; i != nil {
			on, _ = i.FollowsReach() // true after an error about the process
		}
		if on || a.Options.KillSwitch {
			p.Names = append(p.Names, a.Name)
			all.WriteString(killSwitch(a))
		}
	}
	if len(p.Names) > 0 {
		p.Print = supervisor.Fingerprint([]byte(all.String()))
	}
	return p
}

func (s *Server) followsReach() error {
	_, instances := s.accountsWithInstances()
	var errs []error
	for _, i := range instances {
		_, err := i.FollowsReach()
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// tailcatTUN asks the TUN service, also with the override (tunGate): it may have been
// installed by hand. It only reads, and only before a start of a tunnel.
func (s *Server) tailcatTUN(ctx context.Context) error {
	t := s.tun
	if t == nil {
		t = &tun{host: s.opt.TUN}
		if t.host == nil {
			t.host = tunHost{}
		}
	}
	now := t.status(ctx, tunStatusLimit)
	switch {
	case now.Service == protocol.TUNAbsent:
		return nil
	case now.Service != protocol.TUNAnswers || now.Status == nil:
		return fmt.Errorf("%w: it is not known whether TUN is on, and how TailCat works beside it is not checked yet. Reason: %s", supervisor.ErrState, now.Problem)
	case now.Status.Enabled || now.Status.State != tunservice.StateStopped || now.Status.Block != tunservice.BlockOff:
		return fmt.Errorf("%w: TUN or its block is on, and how TailCat works beside it is not checked yet. Turn TUN off first", supervisor.ErrState)
	}
	return nil
}

func noTailcat(id string) error {
	return &protocol.Error{Code: protocol.CodeNotFound, Message: fmt.Sprintf("there is no TailCat tunnel %.40q", id)}
}

func (s *Server) tailcatTunnel(id string) (*supervisor.TailcatTunnel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tailcat.tunnels[id]
	if !ok {
		return nil, noTailcat(id)
	}
	return t, nil
}

func (s *Server) getTailcat(id string) (account.Tailcat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.tailcat.store.Get(id)
	if errors.Is(err, fs.ErrNotExist) {
		err = noTailcat(id)
	}
	return t, err
}

func (s *Server) changeTailcat(id string, change func(t *account.Tailcat)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.tailcat.store.Get(id)
	if err != nil {
		return noTailcat(id)
	}
	was := t.Enabled
	change(&t)
	if s.closing && t.Enabled && !was {
		return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
	}
	return s.putTailcat(t)
}

// putTailcat needs s.mu.
func (s *Server) putTailcat(t account.Tailcat) error {
	err := s.tailcat.store.Put(t)
	if err == nil {
		s.tailcat.note()
	}
	return err
}

// proxyAt needs s.mu. It says whose proxy is, or may still be, at a port.
// ByeDPI is one too, and has no password.
func (s *Server) proxyAt(port int) string {
	for _, a := range s.store.List() {
		switch {
		case port != 0 && port == a.Options.ByeDPIPort:
			return fmt.Sprintf("for ByeDPI of the account %q", a.Name)
		case port != 0 && port == a.Settings.DrivePort: // also while it is off
			return fmt.Sprintf("for the WebDAV proxy of the account %q", a.Name)
		case slices.Contains(a.AllPorts(), port):
			return fmt.Sprintf("a proxy of the account %q", a.Name)
		}
	}
	for _, c := range s.store.Closed() {
		if port == c.Port {
			return "an old proxy of an account, and it is not certain yet that its tailscaled has ended"
		}
	}
	return ""
}

func (s *Server) checkTailcat(t account.Tailcat) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tailcatConflict(t)
}

// tailcatConflict needs s.mu. The other way around, notTailcat keeps the
// accounts away from these ports.
func (s *Server) tailcatConflict(t account.Tailcat) error {
	others := slices.DeleteFunc(s.tailcat.store.List(), func(o account.Tailcat) bool { return o.ID == t.ID })
	for _, port := range t.Listens() {
		if whose := s.proxyAt(port); whose != "" {
			return bad("port %d is %s. Choose another one", port, whose)
		}
		for _, o := range others {
			if slices.Contains(o.Listens(), port) {
				return bad("the TailCat tunnel %q already has port %d, which it keeps even while it is stopped", o.Name, port)
			}
		}
		for _, a := range s.store.List() {
			_, open, err := account.ParsePorts(a.Settings.OpenPorts)
			if err != nil {
				continue // then none is open
			}
			if slices.Contains(open, account.Port{Number: port}) {
				return bad("the account %q opens port %d to its tailnet. Take it out there, or choose another one", a.Name, port)
			}
		}
		for _, o := range others {
			if slices.Contains(o.AllTargets(), port) {
				return bad("the TailCat server %q leads its clients to port %d, so no tunnel may listen there", o.Name, port)
			}
		}
	}
	// A proxy of ours would lead strangers into a tailnet, through its exit
	// node and past its password, and a tunnel of ours into another one. A
	// port in UDP is checked like one in TCP: the numbers are what is known.
	for _, port := range t.AllTargets() {
		if whose := s.proxyAt(port); whose != "" {
			return bad("a server must not lead to port %d: it is %s. Through a proxy its clients would get into other networks, also through an exit node", port, whose)
		}
		for _, o := range append(others, t) {
			if slices.Contains(o.Listens(), port) {
				return bad("a server must not lead to port %d: the TailCat tunnel %q has it", port, o.Name)
			}
		}
	}
	return nil
}

// notTailcat is for the ports of accounts. It may be called with s.mu.
func (s *Server) notTailcat(busy func(port int) error) func(port int) error {
	return func(port int) error {
		if err := s.tailcat.has(port); err != nil {
			return err
		}
		return busy(port)
	}
}

func (c *tailcats) has(port int) error {
	if p := c.ports.Load(); p != nil {
		if slices.Contains(p.targets, port) {
			return fmt.Errorf("the TailCat server %q leads its clients to port %d, so it must not become a proxy", p.names[port], port)
		}
	}
	return c.listensAt(port)
}

// listensAt does not count the targets: the programs there may be open to a
// tailnet, like any other.
func (c *tailcats) listensAt(port int) error {
	if p := c.ports.Load(); p != nil && slices.Contains(p.listens, port) {
		return fmt.Errorf("port %d belongs to the TailCat tunnel %q, which keeps it even while it is stopped", port, p.names[port])
	}
	return nil
}

// readTailcat checks the settings without the address.
func readTailcat(p protocol.TailcatSettings) (t account.Tailcat, err error) {
	t.Name, t.Kind = strings.TrimSpace(p.Name), p.Kind
	if t.Name == "" || utf8.RuneCountInString(t.Name) > maxTailcatName {
		return t, bad("a tunnel needs a name of at most %d characters", maxTailcatName)
	}
	switch p.Kind {
	case cat.Client:
		if p.Ports != "" || p.Access != "" || p.Allow != "" {
			return t, bad("a client has no settings of a server")
		}
	case cat.Server:
		return readTailcatServer(t, p)
	default:
		return t, bad("there is no such kind of tunnel")
	}
	if p.UDPPorts != "" {
		return t, bad("a client has no settings of a server")
	}
	forwards, err := cat.ParseForwards(p.Forwards)
	if err != nil {
		return t, bad("%v", err)
	}
	udp, err := cat.ParseForwards(p.UDPForwards)
	if err != nil {
		return t, bad("UDP: %v", err)
	}
	t.Forwards, t.UDPForwards, t.Socks = cat.FormatForwards(forwards), cat.FormatForwards(udp), p.Socks
	hasSocks := func(f cat.Forward) bool { return f.Listen == p.Socks }
	switch {
	case p.Socks < 0 || p.Socks > 65535:
		return t, bad("the SOCKS5 port must be a number from 1 to 65535, or 0 for no proxy")
	case len(forwards) == 0 && len(udp) == 0 && p.Socks == 0:
		return t, bad("a tunnel needs at least one forward or a SOCKS5 port")
	case slices.ContainsFunc(forwards, hasSocks) || slices.ContainsFunc(udp, hasSocks):
		return t, bad("SOCKS5 and a forward cannot have the same port %d", p.Socks)
	}
	return t, nil
}

// readTailcatServer takes an empty list with TailcatListed, because the keys
// of the clients may only come later. Such a server does not start.
func readTailcatServer(t account.Tailcat, p protocol.TailcatSettings) (account.Tailcat, error) {
	if p.Address != "" || p.Forwards != "" || p.UDPForwards != "" || p.Socks != 0 {
		return t, bad("a server has no settings of a client")
	}
	ports, err := cat.ParsePorts(p.Ports)
	if err != nil {
		return t, bad("%v", err)
	}
	udp, err := cat.ParsePorts(p.UDPPorts)
	if err != nil {
		return t, bad("UDP: %v", err)
	}
	if len(ports) == 0 && len(udp) == 0 {
		return t, bad("a server needs at least one port of this computer")
	}
	keys, err := cat.ParseKeys(p.Allow)
	if err != nil {
		return t, bad("%v", err)
	}
	if p.Access != cat.Listed || len(keys) > 0 {
		if err := cat.CheckAccess(p.Access, keys); err != nil {
			return t, bad("%v", err)
		}
	}
	t.Ports, t.UDPPorts, t.Access, t.Allow = formatPorts(ports), formatPorts(udp), p.Access, strings.Join(keys, "\n")
	return t, nil
}

func formatPorts(ports []int) string {
	var text []string
	for _, port := range ports {
		text = append(text, strconv.Itoa(port))
	}
	return strings.Join(text, ", ")
}

// readAddress lets tailsocks-cat read it, so that nothing from outside can
// break the layer. It connects to nothing.
func (s *Server) readAddress(ctx context.Context, address string) (info cat.AddressInfo, err error) {
	if len(address) > cat.MaxAddress {
		return info, bad("a TailCat address has at most %d characters", cat.MaxAddress)
	}
	if err := s.tailcat.cfg.Tool(ctx, cat.Read, cat.AddressRequest{Address: address}, &info); err != nil {
		return info, bad("%v", err)
	}
	if info.Relay == nil && info.Region <= 0 {
		return info, bad("the address has no relay")
	}
	if info.Relay != nil {
		info.Region = 0
		if err := cat.CheckRelay(info.Relay); err != nil {
			return info, bad("%v", err)
		}
	}
	return info, nil
}

// saveTailcat never puts the address into an error or the log.
func (s *Server) saveTailcat(ctx context.Context, p protocol.TailcatSettings) (out protocol.TailcatParams, err error) {
	t, err := readTailcat(p)
	if err != nil {
		return out, err
	}
	var info cat.AddressInfo
	address := strings.TrimSpace(p.Address)
	if address != "" {
		if info, err = s.readAddress(ctx, address); err != nil {
			return out, err
		}
	}
	if p.ID == "" {
		out.ID, err = s.addTailcat(t, address, info)
	} else {
		out.ID, err = p.ID, s.editTailcat(p.ID, t, address, info)
	}
	s.updateReach() // also after an error: it may have been saved before it
	s.changed()
	return out, err
}

func (s *Server) addTailcat(t account.Tailcat, address string, info cat.AddressInfo) (id string, err error) {
	if address == "" && t.Kind == cat.Client {
		return "", bad("the address of the server is missing")
	}
	private, err := key.NewNode().MarshalText()
	if err != nil {
		return "", err
	}
	t.ID, t.Region, t.Relay = account.NewID(), info.Region, info.Relay
	tunnel, err := supervisor.NewTailcat(s.tailcat.cfg, t.ID)
	if err != nil {
		return "", err
	}
	if t.Kind == cat.Client { // a server gets its secrets with createTailcat
		secret := account.TailcatSecret{Address: address, Key: string(private)}
		socks := account.TailcatSocks{User: tailcatUser, Password: rand.Text()}
		if t.Secret, err = account.WriteTailcatSecrets(tunnel.Dir(), secret, socks); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	if err = s.tailcatConflict(t); err == nil {
		if err = s.putTailcat(t); err == nil {
			s.tailcat.tunnels[t.ID] = tunnel
		}
	}
	s.mu.Unlock()
	if err != nil {
		return "", errors.Join(err, os.RemoveAll(tunnel.Dir()))
	}
	return t.ID, tunnel.Pause() // it was never started
}

// editTailcat also takes back the last yes: it was for the old settings.
func (s *Server) editTailcat(id string, t account.Tailcat, address string, info cat.AddressInfo) error {
	tunnel, err := s.tailcatTunnel(id)
	if err != nil {
		return err
	}
	return tunnel.Change(func() error {
		old, err := s.getTailcat(id)
		if err != nil {
			return err
		}
		if old.Kind != t.Kind {
			return bad("the kind of a tunnel cannot be changed")
		}
		t.ID, t.Secret, t.Region, t.Relay = id, old.Secret, old.Region, old.Relay
		if address != "" {
			secret, socks, err := account.ReadTailcatSecrets(tunnel.Dir(), old.Secret)
			if err != nil {
				return err
			}
			secret.Address = address
			if t.Secret, err = account.WriteTailcatSecrets(tunnel.Dir(), secret, socks); err != nil {
				return errors.Join(err, errors.New("remove the tunnel and add it again if this stays so"))
			}
			t.Region, t.Relay = info.Region, info.Relay
		}
		s.mu.Lock()
		if err = s.tailcatConflict(t); err == nil {
			err = s.putTailcat(t)
		}
		s.mu.Unlock()
		keep := t.Secret
		if err != nil {
			keep = old.Secret
		}
		return errors.Join(err, account.CleanTailcatSecrets(tunnel.Dir(), keep))
	})
}

func (s *Server) tailcatSettings(id string) (p protocol.TailcatSettings, err error) {
	t, err := s.getTailcat(id)
	if err != nil {
		return p, err
	}
	return protocol.TailcatSettings{
		ID: t.ID, Name: t.Name, Kind: t.Kind, Forwards: t.Forwards, UDPForwards: t.UDPForwards, Socks: t.Socks,
		Ports: t.Ports, UDPPorts: t.UDPPorts, Access: t.Access, Allow: t.Allow,
	}, nil
}

// createTailcat gives a server its identity, and takes back the last yes: it
// was for the old one. It is only for a click that names cat.Site.
func (s *Server) createTailcat(ctx context.Context, id string) error {
	tunnel, err := s.tailcatTunnel(id)
	if err != nil {
		return err
	}
	err = tunnel.Change(func() error {
		old, err := s.getTailcat(id)
		if err != nil {
			return err
		}
		if old.Kind != cat.Server {
			return bad("only a server has an address of its own")
		}
		if err := s.tailcatTUN(ctx); err != nil {
			return err
		}
		var k cat.ServerKey
		if err := s.tailcat.cfg.Tool(ctx, cat.Create, cat.LookupRequest{Map: s.tailcat.cfg.Map}, &k); err != nil {
			return err
		}
		if err := cat.CheckRelay(k.Relay); err != nil {
			return err
		}
		name, err := account.WriteTailcatSecrets(tunnel.Dir(), account.TailcatSecret{Address: k.Address, Key: k.Private, PSK: k.PSK}, account.TailcatSocks{})
		if err != nil {
			return err
		}
		err = s.changeTailcat(id, func(t *account.Tailcat) {
			t.Secret, t.Region, t.Relay, t.Enabled, t.Approved = name, int64(k.Relay.RegionID), k.Relay, false, ""
		})
		if err != nil {
			name = old.Secret
		}
		return errors.Join(err, account.CleanTailcatSecrets(tunnel.Dir(), name))
	})
	s.changed()
	return err
}

func (s *Server) removeTailcat(id string) error {
	t, err := s.tailcatTunnel(id)
	if err != nil {
		return err
	}
	err = t.Remove(func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.tailcat.store.Remove(id); err != nil {
			return err
		}
		delete(s.tailcat.tunnels, id)
		s.tailcat.note()
		return nil
	})
	s.updateReach()
	s.changed()
	return err
}

func (s *Server) forgetTailcatRelay(id string) error {
	t, err := s.tailcatTunnel(id)
	if err != nil {
		return err
	}
	err = t.Change(func() error {
		old, err := s.getTailcat(id)
		if err != nil {
			return err
		}
		if old.Region == 0 {
			return fmt.Errorf("%w: the relay is a part of the address", supervisor.ErrState)
		}
		return s.changeTailcat(id, func(t *account.Tailcat) { t.Relay, t.Enabled, t.Approved = nil, false, "" })
	})
	s.changed()
	return err
}

// copyTailcat is only for a click. Its errors have no secret.
func (s *Server) copyTailcat(p protocol.TailcatCopyParams) (out protocol.TailcatSecret, err error) {
	tunnel, err := s.tailcatTunnel(p.ID)
	if err != nil {
		return out, err
	}
	t, err := s.getTailcat(p.ID)
	if err != nil {
		return out, err
	}
	isClient := t.Kind == cat.Client
	switch {
	case p.What == protocol.TailcatCopyAddress, p.What == protocol.TailcatCopyCommand, p.What == protocol.TailcatCopyKey && isClient, p.What == protocol.TailcatCopySocks && isClient && t.Socks != 0:
	default:
		return out, bad("%s: this tunnel has nothing like that", protocol.MethodTailcatCopy)
	}
	if t.Secret == "" {
		return out, fmt.Errorf("%w: the server has no address yet", supervisor.ErrState)
	}
	if p.For != "" && p.For != t.Access {
		return out, fmt.Errorf("%w: whom the server lets in has changed since you were told. Look at it again", supervisor.ErrState)
	}
	secret, socks, err := account.ReadTailcatSecrets(tunnel.Dir(), t.Secret)
	if err != nil {
		return out, err
	}
	switch p.What {
	case protocol.TailcatCopyAddress:
		out.Text = secret.Address
	case protocol.TailcatCopyCommand:
		out.Text = tailcatCommand(t, secret.Address)
	case protocol.TailcatCopyKey:
		var k key.NodePrivate
		if k.UnmarshalText([]byte(secret.Key)) != nil {
			return out, errors.New("the tunnel's key is damaged")
		}
		out.Text = k.Public().String()
	case protocol.TailcatCopySocks:
		host := net.JoinHostPort("127.0.0.1", strconv.Itoa(t.Socks))
		u := url.URL{Scheme: "socks5", User: url.UserPassword(socks.User, socks.Password), Host: host}
		out.Text = u.String()
	}
	return out, nil
}

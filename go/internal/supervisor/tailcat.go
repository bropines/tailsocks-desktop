package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
)

// A TailCat tunnel is a process of tailsocks-cat, see package cat. It is run
// like an account's tailscaled, with the same limits: it outlives the layer, a
// new one finds it by its record, and if it is not certain which process runs,
// nothing is started and nothing is stopped. Its lock file says for certain
// that none runs, also if the record is lost.
//
// Before each start, also one by itself:
//
//   - The TUN service must be off. How a tunnel behaves beside it is not
//     checked, so if that is not known, nothing starts either.
//   - Its ports are still no others of ours (Check).
//   - Its ports are closed to all tailnets. Every daemon that runs must be
//     known to follow the policy that this layer writes, every policy must
//     have been written, and then enough time must have passed. One error is
//     enough, and nothing listens. The ports are in the policies for as long
//     as the tunnel exists, so this also holds for accounts that start later
//     and for a layer that finds the tunnel. They leave the policies only
//     when the tunnel is changed or removed. That needs the lock, and the
//     lock means that no process has them.
//   - The user has seen every kill switch that is on, see mustAsk. If not,
//     nothing starts, and a process that runs is ended: the tunnel goes around
//     every exit node. It then waits for the user (protocol.TailcatAsk).
//   - The relay is known. Only a start by the user may look for it.

const (
	tailcatFolder   = "tailcat"
	tailcatAskLimit = 30 * time.Second // a little more than tailsocks-cat takes
	// tailcatSilent is how long a process may say nothing before that is a
	// problem, and tailcatAgain how often to connect to it meanwhile.
	tailcatSilent = 10 * time.Second
	tailcatAgain  = 500 * time.Millisecond
)

// TailcatProtection are the kill switches that are on.
type TailcatProtection struct {
	Names []string // of the accounts
	// Print changes with them and with their settings. It is "" if none is on.
	Print string
}

// TailcatConfig is what all tunnels use. Its functions are called without the
// locks that View takes.
type TailcatConfig struct {
	*Config
	Program string // path of tailsocks-cat
	Map     string // in tests, instead of cat.MapURL

	Get  func(id string) (account.Tailcat, error)
	Save func(id string, change func(t *account.Tailcat)) error
	// Check says why the ports cannot be used, or nil.
	Check func(t account.Tailcat) error
	// Ports are all that the tunnels listen on.
	Ports func() []int
	// Protection counts what is not known as on.
	Protection func() TailcatProtection
	// Follows says which daemon may not follow its policy, or nil.
	Follows func() error
	// TUN says why TUN is in the way, or nil.
	TUN func(ctx context.Context) error
}

func (c *TailcatConfig) dir(id string) string { return filepath.Join(c.Root, tailcatFolder, id) }

// tailcatRelays begins the names of the files for the UDP ports of a client's
// SOCKS5 proxy, in the folder of relaysPrefix. No daemon has this beginning,
// so every one closes these ports to its tailnet.
func (c *TailcatConfig) tailcatRelays(id string) string {
	return filepath.Join(c.Root, "udp-relays", "tailcat-"+id+".")
}

// cleanRelays deletes what a process that crashed has left, and makes the
// folder. There must be no process.
func (t *TailcatTunnel) cleanRelays() error {
	prefix := t.cfg.tailcatRelays(t.id)
	if err := os.MkdirAll(filepath.Dir(prefix), 0o700); err != nil {
		return err
	}
	return removeRelays(prefix)
}

// mustAsk: there is a kill switch, and they are not those of the last yes.
func (c *TailcatConfig) mustAsk(t account.Tailcat, now TailcatProtection) bool {
	return len(now.Names) > 0 && now.Print != t.Approved
}

// env is for every process of tailsocks-cat, and the proxy is for the
// question. It is as for tailscaled: proxies of the system stay, and proxies
// of our own do not.
func (c *TailcatConfig) env() (env []string, proxy string) {
	env, _ = withoutOwn(daemonEnv(c.environ()), append(slices.Clone(c.proxyPorts()), c.Ports()...))
	p := systemEnv(env, &url.URL{Scheme: "https", Host: cat.Site})
	return p.env, p.inUse
}

// Tool runs one of the commands of tailsocks-cat that answer and end. What it
// is asked, and its answer, may be secret, so they only go through pipes.
func (c *TailcatConfig) Tool(ctx context.Context, command string, request, result any) error {
	in, err := json.Marshal(request)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, tailcatAskLimit)
	defer cancel()
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Program, command)
	cmd.Env, _ = c.env()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, &errOut
	cmd.WaitDelay = time.Second
	proc.Detach(cmd) // without a console window
	err = cmd.Run()
	why := cat.Clean(errOut.String())
	var ended *exec.ExitError
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return errors.New("tailsocks-cat did not answer in time, or it was stopped")
	case errors.As(err, &ended) && why != "":
		return errors.New(why)
	default:
		return fmt.Errorf("tailsocks-cat cannot be used: %w", err)
	}
	if json.Unmarshal(out.Bytes(), result) != nil {
		return errors.New("the answer of tailsocks-cat cannot be understood")
	}
	return nil
}

// CleanTailcats deletes the folders of removed tunnels, which a crash may
// have left with their secrets. A folder whose process may run stays.
func (c *TailcatConfig) CleanTailcats(all []account.Tailcat) error {
	files, err := os.ReadDir(filepath.Join(c.Root, tailcatFolder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, f := range files {
		if slices.ContainsFunc(all, func(t account.Tailcat) bool { return t.ID == f.Name() }) {
			continue
		}
		dir := c.dir(f.Name())
		l, err := takeTailcatLock(dir)
		if err == nil {
			err = errors.Join(removeRelays(c.tailcatRelays(f.Name())), removeTailcat(dir, l))
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func takeTailcatLock(dir string) (*os.File, error) {
	l, err := cat.TakeLock(dir)
	if errors.Is(err, lock.ErrHeld) {
		err = errors.New("a TailCat process of this tunnel runs, and it is not certain which one it is. So TailSocks neither starts nor ends anything. " +
			"End the tailsocks-cat that was started with " + cat.DirArg + dir + ", or restart the computer")
	}
	return l, err
}

// removeTailcat deletes everything. The secrets go first, while nobody else
// can have the lock. A process that starts after that finds no Config.
func removeTailcat(dir string, l *os.File) error {
	err := account.CleanTailcatSecrets(dir, "")
	if closeErr := l.Close(); err == nil { // Windows deletes no open file
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// TailcatTunnel is one tunnel. Its settings are only in tailcat.json.
type TailcatTunnel struct {
	cfg    *TailcatConfig
	id     string
	dir    string
	socket string

	op     sync.Mutex // one operation at a time
	cancel context.CancelFunc
	done   chan struct{} // nil if run does not run; guarded by op
	left   bool          // after Leave; guarded by op
	used   bool          // Begin has nothing to do any more; guarded by op

	mu      sync.Mutex
	state   string
	problem string
	status  cat.Status // only counts in the states of a process
	events  tailcatEvents
}

func NewTailcat(cfg *TailcatConfig, id string) (*TailcatTunnel, error) {
	socket, err := ipc.Path(cfg.Root, "cat-"+id)
	if err != nil {
		return nil, err
	}
	// Until Begin or Pause nobody knows whether a process runs.
	return &TailcatTunnel{cfg: cfg, id: id, dir: cfg.dir(id), socket: socket, state: protocol.TailcatStarting}, nil
}

func (t *TailcatTunnel) Dir() string { return t.dir }

func (t *TailcatTunnel) logf(format string, a ...any) {
	t.cfg.logf("TailCat tunnel %s: "+format, append([]any{t.id}, a...)...)
}

func (t *TailcatTunnel) set(state, problem string) { t.setStatus(state, problem, cat.Status{}) }

func (t *TailcatTunnel) setStatus(state, problem string, status cat.Status) {
	t.mu.Lock()
	changed := t.state != state || t.problem != problem || t.status != status
	t.state, t.problem, t.status = state, problem, status
	t.events.add(time.Now(), state, problem, status.Path)
	t.mu.Unlock()
	if changed && t.cfg.OnChange != nil {
		t.cfg.OnChange()
	}
}

// View shows the settings s with what is known about the process.
func (t *TailcatTunnel) View(s account.Tailcat) protocol.TailcatTunnel {
	t.mu.Lock()
	defer t.mu.Unlock()
	forwards, socks := tailcatListens(s)
	return protocol.TailcatTunnel{
		ID: s.ID, Name: s.Name, Kind: s.Kind,
		State: t.state, Problem: t.problem, Path: t.status.Path, LatencyMS: t.status.LatencyMS, Active: t.status.Active,
		Forwards: forwards, Socks: socks,
		Relays: cat.Relays(s.Relay), LookedUp: s.Region != 0 && s.Relay != nil,
		TailcatServes: tailcatServes(s), Address: s.Secret != "", Served: t.status.Served,
		Clients: t.status.Clients,
	}
}

func tailcatServes(s account.Tailcat) (out protocol.TailcatServes) {
	if s.Kind != cat.Server {
		return out
	}
	for _, port := range s.Targets() {
		out.Targets = append(out.Targets, addr(port))
	}
	for _, port := range s.UDPTargets() {
		out.UDPTargets = append(out.UDPTargets, addr(port))
	}
	keys, _ := cat.ParseKeys(s.Allow) // a start looks at them again
	out.Access, out.Keys = s.Access, len(keys)
	return out
}

func tailcatListens(s account.Tailcat) (forwards []protocol.TailcatForward, socks string) {
	all, _ := cat.ParseForwards(s.Forwards) // checked by the store
	for _, f := range all {
		forwards = append(forwards, protocol.TailcatForward{From: addr(f.Listen), To: f.To()})
	}
	udp, _ := cat.ParseForwards(s.UDPForwards)
	for _, f := range udp {
		forwards = append(forwards, protocol.TailcatForward{From: addr(f.Listen), To: f.To(), UDP: true})
	}
	if s.Socks != 0 {
		socks = addr(s.Socks)
	}
	return forwards, socks
}

// Plan says what a start does now, or why it is not possible.
func (t *TailcatTunnel) Plan(ctx context.Context) (p protocol.TailcatPlan, now TailcatProtection, err error) {
	s, err := t.cfg.Get(t.id)
	if err == nil {
		err = t.cfg.TUN(ctx)
	}
	if err == nil {
		err = t.cfg.Check(s)
	}
	if err != nil {
		return p, now, err
	}
	complete := s
	if s.Relay == nil && s.Region != 0 {
		// The start looks for it. Only the rest is checked now.
		complete.Relay = &tailcfg.DERPRegion{Nodes: []*tailcfg.DERPNode{{HostName: cat.Site}}}
	}
	if _, err := t.config(complete); err != nil {
		return p, now, fmt.Errorf("%w: %w", ErrState, err)
	}
	now = t.cfg.Protection()
	p = protocol.TailcatPlan{
		ID: s.ID, Name: s.Name, Kind: s.Kind,
		Relays: cat.Relays(s.Relay), Insecure: cat.Insecure(s.Relay), Protected: now.Names,
		TailcatServes: tailcatServes(s),
	}
	p.Forwards, p.Socks = tailcatListens(s)
	if s.Relay == nil {
		p.Site = cat.Site
	}
	_, p.Proxy = t.cfg.env()
	// Also what is not shown, such as which secrets and keys it has.
	b, err := json.Marshal([]any{p, now.Print, s.Secret, s.Relay, s.Allow})
	if err != nil {
		return p, now, err
	}
	p.Token = Fingerprint(b)
	return p, now, nil
}

// Start is for a yes to the plan with this token. It records first what the
// user wants.
func (t *TailcatTunnel) Start(ctx context.Context, token string) error {
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.idle(); err != nil {
		return err
	}
	p, now, err := t.Plan(ctx)
	if err != nil {
		return err
	}
	if p.Token != token {
		return fmt.Errorf("%w: something has changed since the question, so nothing was started. Look at it again", ErrState)
	}
	err = t.cfg.Save(t.id, func(s *account.Tailcat) { s.Enabled, s.Approved = true, now.Print })
	if err != nil {
		return err
	}
	t.start(true)
	return nil
}

// Begin is for a new layer. It starts or finds a tunnel that the user wants,
// and looks for no relay. One that the user does not want is ended: the last
// layer may have died between recording a stop and stopping. It does nothing
// if the user was quicker.
func (t *TailcatTunnel) Begin() error {
	t.op.Lock()
	defer t.op.Unlock()
	if t.left || t.used {
		return nil
	}
	t.used = true
	s, err := t.cfg.Get(t.id)
	if err != nil {
		return err
	}
	if !s.Enabled {
		return t.stop()
	}
	t.start(false)
	return nil
}

// Recheck is for changed kill switches. It does nothing unless the tunnel runs
// or is about to. A yes to other ones does not count any more, also if the
// same ones come back later.
func (t *TailcatTunnel) Recheck() {
	t.op.Lock()
	defer t.op.Unlock()
	if t.left || !t.follows() {
		return
	}
	now := t.cfg.Protection()
	s, err := t.cfg.Get(t.id)
	if err == nil && s.Approved != "" && s.Approved != now.Print {
		err = t.cfg.Save(t.id, func(s *account.Tailcat) { s.Approved = "" })
	}
	if err != nil {
		t.logf("what the user has allowed could not be changed: %v", err)
	}
	if err != nil || t.cfg.mustAsk(s, now) {
		t.leave()
		t.start(false)
	}
}

// follows says whether run does something. It needs op.
func (t *TailcatTunnel) follows() bool {
	if t.done == nil {
		return false
	}
	t.mu.Lock()
	last := t.state == protocol.TailcatAsk || t.state == protocol.TailcatFailed
	t.mu.Unlock()
	if last { // run sets these right before its end, and the user may be quick
		<-t.done
	}
	select {
	case <-t.done:
		return false
	default:
		return true
	}
}

// start needs op.
func (t *TailcatTunnel) start(lookup bool) {
	t.leave()
	t.used = true
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel, t.done = cancel, make(chan struct{})
	t.set(protocol.TailcatStarting, "")
	go func(done chan struct{}) {
		defer close(done)
		t.run(ctx, lookup)
	}(t.done)
}

func (t *TailcatTunnel) leave() {
	if t.done != nil {
		t.cancel()
		<-t.done
		t.done = nil
	}
}

// Leave stops following the process but lets it run.
func (t *TailcatTunnel) Leave() {
	t.op.Lock()
	defer t.op.Unlock()
	t.leave()
	t.left = true
}

// Stop is final: only the user starts it again.
func (t *TailcatTunnel) Stop() error {
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.cfg.Save(t.id, func(s *account.Tailcat) { s.Enabled, s.Approved = false, "" }); err != nil {
		return err
	}
	return t.stop()
}

// Pause ends the process but keeps what the user wants, for the end of the
// layer together with all accounts.
func (t *TailcatTunnel) Pause() error {
	t.op.Lock()
	defer t.op.Unlock()
	return t.stop()
}

func (t *TailcatTunnel) stop() error {
	t.leave()
	t.used = true
	if err := t.end(); err != nil {
		t.set(protocol.TailcatFailed, err.Error())
		return err
	}
	t.set(protocol.TailcatStopped, "")
	return nil
}

// end ends the process and returns once it is certain that there is none.
func (t *TailcatTunnel) end() error {
	id, err := t.find()
	if err == nil && id.PID != 0 {
		if err = id.Stop(stopGrace); err == nil {
			t.logf("stopped process %d", id.PID)
			err = t.unlocked()
		}
	}
	if err != nil {
		return fmt.Errorf("TailCat could not be stopped: %w", err)
	}
	return t.forget()
}

// idle says why the tunnel cannot be started, changed or removed now. After
// nil, it is certain that there is no process. It needs op.
func (t *TailcatTunnel) idle() error {
	if t.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if t.follows() {
		return fmt.Errorf("%w: stop the tunnel first", ErrState)
	}
	id, err := t.find()
	if err != nil {
		return err
	}
	if id.PID != 0 {
		return fmt.Errorf("%w: stop the tunnel first, its process %d runs", ErrState, id.PID)
	}
	return nil
}

// Change calls record, which saves other settings, only while there is
// certainly no process. The tunnel is stopped after it.
func (t *TailcatTunnel) Change(record func() error) error {
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.idle(); err != nil {
		return err
	}
	if err := record(); err != nil {
		return err
	}
	t.set(protocol.TailcatStopped, "")
	return nil
}

// Remove deletes the tunnel with its secrets.
func (t *TailcatTunnel) Remove(record func() error) error {
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.idle(); err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	l, err := takeTailcatLock(t.dir)
	if err != nil {
		return err
	}
	if err := record(); err != nil {
		l.Close()
		return err
	}
	t.left = true
	if err := errors.Join(removeRelays(t.cfg.tailcatRelays(t.id)), removeTailcat(t.dir, l)); err != nil {
		return fmt.Errorf("the tunnel is removed, but its folder with the secrets is not. TailSocks tries again when it starts: %w", err)
	}
	return nil
}

func (t *TailcatTunnel) pidFile() string { return filepath.Join(t.dir, "process.json") }

// isOurs reports whether these are the arguments of this tunnel's process. The
// ID is random, and the rest of the path may be written in another way.
func (t *TailcatTunnel) isOurs(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		dir, ok := strings.CutPrefix(arg, cat.DirArg)
		return ok && strings.Contains(dir, t.id)
	})
}

// find returns the running process, or a zero one if it is certain that there
// is none.
func (t *TailcatTunnel) find() (id proc.ID, err error) {
	b, err := os.ReadFile(t.pidFile())
	if errors.Is(err, fs.ErrNotExist) {
		return id, t.unlocked()
	}
	if err == nil {
		err = json.Unmarshal(b, &id)
	}
	if err != nil || id.PID <= 0 || id.Started == "" {
		return proc.ID{}, t.unlocked() // it names nobody, and the lock is certain
	}
	now, alive, err := id.AliveAs(t.isOurs)
	if err != nil {
		return proc.ID{}, fmt.Errorf("it is not known whether process %d still runs: %w", id.PID, err)
	}
	if !alive {
		return proc.ID{}, t.unlocked()
	}
	return now, nil
}

// unlocked is nil if it is certain that no process of this tunnel can listen.
func (t *TailcatTunnel) unlocked() error {
	if _, err := os.Stat(t.dir); errors.Is(err, fs.ErrNotExist) {
		return nil // it never had one
	}
	l, err := takeTailcatLock(t.dir)
	if err != nil {
		return err
	}
	return l.Close()
}

func (t *TailcatTunnel) forget() error {
	if err := os.Remove(t.pidFile()); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// config reads the secrets. Its error has none.
func (t *TailcatTunnel) config(s account.Tailcat) (c cat.Config, err error) {
	if s.Kind == cat.Server && s.Secret == "" {
		return c, errors.New("the server has no address yet. Create one first")
	}
	secret, socks, err := account.ReadTailcatSecrets(t.dir, s.Secret)
	if err != nil {
		return c, err
	}
	c = cat.Config{Kind: s.Kind, Key: secret.Key, Relay: s.Relay}
	if s.Kind == cat.Server {
		c.PSK, c.Ports, c.UDPPorts, c.Access = secret.PSK, s.Targets(), s.UDPTargets(), s.Access
		c.Allow, err = cat.ParseKeys(s.Allow)
	}
	if s.Kind == cat.Client {
		c.Address, c.Socks = secret.Address, s.Socks
		c.Forwards, err = cat.ParseForwards(s.Forwards)
		if err == nil {
			c.UDPForwards, err = cat.ParseForwards(s.UDPForwards)
		}
		if s.Socks != 0 {
			c.SocksUser, c.SocksPassword, c.UDPRelays = socks.User, socks.Password, t.cfg.tailcatRelays(t.id)
		}
	}
	if err == nil {
		err = c.Check()
	}
	return c, err
}

// lookup asks for the details of the relay and keeps them, so that a start by
// itself never needs to ask.
func (t *TailcatTunnel) lookup(ctx context.Context, s *account.Tailcat) error {
	var relay tailcfg.DERPRegion
	err := t.cfg.Tool(ctx, cat.Lookup, cat.LookupRequest{Region: s.Region, Map: t.cfg.Map}, &relay)
	if err == nil {
		err = cat.CheckRelay(&relay)
	}
	if err != nil {
		return fmt.Errorf("the relay could not be looked up at %s: %w", cat.Site, err)
	}
	s.Relay = &relay
	return t.cfg.Save(t.id, func(saved *account.Tailcat) {
		saved.Relay = &relay
		if cat.Insecure(&relay) {
			// The yes was not for this, so the next layer must not start it.
			saved.Enabled, saved.Approved = false, ""
		}
	})
}

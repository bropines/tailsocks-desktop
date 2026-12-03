// Package supervisor runs one account's tailscaled and follows its state.
//
// The daemon outlives tailsocksd. A new tailsocksd finds it again by the PID,
// start time and boot in process.json. If it is not certain whether the old daemon
// runs, nothing is started and nothing is killed: two daemons must never use
// the same state.
package supervisor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/lanaddr"
)

const (
	stableAfter = time.Minute      // a longer life starts the count again
	slowStart   = 20 * time.Second // then say that it does not answer
	stopGrace   = 5 * time.Second
	callTimeout = 15 * time.Second
	settleTime  = 5 * time.Second
	statusRetry = 5 * time.Second
)

// ErrState is wrapped by errors about what is not possible right now.
var ErrState = errors.New("not possible now")

type Config struct {
	Root       string // the installation's data folder
	Tailscaled string // path of the program
	Env        []string
	Logf       func(format string, a ...any)
	OnChange   func()                   // called without locks after each visible change
	Downloads  func() (string, error)   // nil for the user's own downloads folder
	Environ    []string                 // in tests, instead of our own environment
	WebPort    int                      // in tests, for WebCheck instead of 80
	Accounts   func() []account.Account // all of them, see UpdateReach
	// Closed are ports that no account has any more, see closedports.go.
	Closed func() []account.ClosedPort
	// AlsoClosed are the ports of the TailCat tunnels. Nil is none.
	AlsoClosed func() []int
	// Follows says which daemon may not follow this layer's policies, see
	// FollowsReach. Nil is for tests. Call it without Instance.mu.
	Follows func() error
	// OnMayBeOpen is called without locks, see reachstop.go.
	OnMayBeOpen func(id string)
	// LoginPrefsUsed records that, see loginprefs.go. Nil is for tests. It is
	// called without Instance.mu.
	LoginPrefsUsed func(id string) error

	reachMu      sync.Mutex
	reachChanged time.Time // when a policy was last written
	reachWatch             // what could not be written, see reachwatch.go

	ports atomic.Pointer[[]int] // see proxyPorts

	moved      []int    // guarded by reachMu, see ports.go
	otherPorts sync.Map // IDs of accounts, see ports.go

	coreMu   sync.Mutex
	coreSeen *coreSeen // see core.go

	RemotePort uint16 // in tests, see remote.go

	// AlsoKept are folders like Root of which nothing is ever shared.
	AlsoKept        []string
	ownNodesMu      sync.Mutex
	ownNodes        map[string]string              // what this layer has seen, by account
	ownNodesProblem atomic.Pointer[string]         // see lan.go
	Clocks          func() (lanaddr.Clocks, error) // in tests, instead of the system's

	// Turn is for what changes an account without a call of the user, such as
	// a paired device. Take it before Instance.op, and call done at the end.
	// It fails if an agent's change takes longer than ctx. Nil is for tests.
	Turn func(ctx context.Context, id string) (done func(), ok bool)

	managedMu sync.Mutex // see managing
	Version   string     // of TailSocks, for the devices that manage this computer
	// ManagedOff records in accounts.json that remote management is off, and
	// with wipe also its end. Nil is for tests.
	ManagedOff func(id string, wipe bool) error
}

// Dir is an account's folder; it holds the node's keys.
func (c *Config) Dir(id string) string { return filepath.Join(c.Root, "accounts", id) }

type Instance struct {
	cfg *Config
	// The name, the options and the settings are guarded by mu. The ports
	// change only with op and mu and while run does not run, see SetPorts.
	acc    account.Account
	socket string
	lc     *local.Client
	drop   *taildrop.Box // never call it with mu

	op     sync.Mutex // one operation at a time, such as Start or Login
	cancel context.CancelFunc
	done   chan struct{} // nil if run does not run; guarded by op
	left   bool          // after Leave; guarded by op

	mu   sync.Mutex
	view protocol.Account
	id   proc.ID // zero without a process

	problem problem // the last one, see because

	traffic trafficCache
	// Of that process, see controlPath. An unknown proxy is nil.
	proxy     *string
	proxyAuth bool
	ignored   []string
	control   *controlWatch // of the last follow
	// coreNote says why it is not known whether that process runs this
	// layer's tailscaled, see core.go. Empty if it does.
	coreNote string

	reachStopped *protocol.ReachStopped // until the next start, see reachstop.go

	pairings     *remote.Store   // see remote.go
	byeDPI       protocol.ByeDPI // without what addByeDPI adds
	netcheck     netcheckCache
	relays       relayNames
	cacheProblem string // see netmapcache.go

	webdav     driveProxy          // has its own locks
	driveState protocol.DriveProxy // without what addDriveProxy adds
	share      folderServer
	lan        lan // see lan.go

	managing managing // has its own locks, see managed.go

	exit exitState // guarded by mu, see exitdirect.go

	history history        // guarded by mu
	clocks  lanaddr.Clocks // the last ones of momentNow; guarded by mu
	sleeps  int64          // guarded by mu, see moment
}

func New(cfg *Config, acc account.Account) (*Instance, error) {
	socket, err := ipc.Path(cfg.Root, acc.ID)
	if err != nil {
		return nil, err
	}
	i := &Instance{cfg: cfg, acc: acc, socket: socket}
	if acc.ReachStopped != "" {
		i.reachStopped = &protocol.ReachStopped{Reason: acc.ReachStopped, ReasonCode: acc.ReachStoppedCode}
	}
	i.lc = &local.Client{
		Socket:        socket,
		UseSocketOnly: true, // never the official client on macOS
		// Our tailscaled wants no password. On macOS each request would first
		// run lsof to find the one of the official client, and then send it.
		OmitAuth: true,
		Dial:     func(ctx context.Context, _, _ string) (net.Conn, error) { return ipc.Dial(ctx, socket) },
	}
	i.lan = i.lanBefore()
	i.loadExitWait()
	i.view = i.blank(protocol.ProcessStopped, "")
	i.notePorts()
	if err := i.cleanProxyAuth(acc.Options.ProxyAuth); err != nil { // after a crash
		i.logf("%v", err)
	}
	if err := i.cleanDriveProxy(acc.Settings.DriveAuth); err != nil { // the same
		i.logf("%v", err)
	}
	if i.pairings, err = remote.OpenStore(cfg.Dir(acc.ID)); err != nil {
		i.logf("pairings with managed devices: %v", err)
	}
	i.openSharing()
	i.openManaged()
	i.drop = i.openTaildrop()
	i.drop.Kick() // files may have come without us
	return i, nil
}

func addr(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// proxyArgs are the arguments for the two proxies. SOCKS5 is always there.
// Without the HTTP proxy tailscaled gets no flag for it, and its port stays
// recorded in the account.
func proxyArgs(socks, http int, o account.Options) []string {
	args := []string{"--socks5-server=" + addr(socks)}
	if !o.HTTPOff {
		args = append(args, "--outbound-http-proxy-listen="+addr(http))
	}
	return args
}

// httpAddr is what the view shows as the HTTP proxy: nothing while it is off,
// so that nobody connects to a port that is not meant to listen.
func httpAddr(a account.Account) string {
	if !a.HTTPOn() {
		return ""
	}
	return addr(a.HTTPPort)
}

// webAddr is the account's SOCKS5 proxy, which the checks, the pairing and the
// admin tunnels use whether or not the HTTP proxy is on. It has a login too,
// so a password is no reason to use another proxy, see webTunnel.
func (i *Instance) webAddr() (string, error) {
	v := i.View()
	if v.SocksAddr == "" {
		return "", fmt.Errorf("%w: this account has no SOCKS5 address", ErrState)
	}
	return v.SocksAddr, nil
}

// blank needs mu, except in New.
func (i *Instance) blank(process, problem string) protocol.Account {
	return protocol.Account{
		ID: i.acc.ID, Name: i.acc.Name, ControlURL: i.acc.ControlURL,
		SocksAddr: addr(i.acc.SocksPort), HTTPAddr: httpAddr(i.acc), HTTPPort: i.acc.HTTPPort,
		Process: process, Problem: problem,
		Options:  viewOptions(i.acc.Options),
		Settings: viewSettings(i.acc.Settings),
	}
}

func (i *Instance) View() protocol.Account {
	drop, drive := i.drop.View(), i.drop.Drive()
	bundled := i.cfg.bundledByeDPI() != ""
	managed := i.managing.m.View() // before mu, it may wait for the disk
	i.mu.Lock()
	defer i.mu.Unlock()
	v := i.view
	managed = i.managedView(managed, v.Process)
	v.Taildrop, v.Drive, v.Managed = drop, drive, &managed
	i.addByeDPI(&v, bundled)
	i.addDriveProxy(&v)
	v.Peers = slices.Clone(v.Peers)
	v.Health = confirmLogin(v.State, v.Health)
	i.addControl(&v)
	v.Reach = i.cfg.reachOf(i.acc.ID)
	i.addReachStopped(&v)
	i.addLAN(&v)
	i.addExitDirect(&v)
	v.RemotePaired = i.pairings.Count()
	i.addSharing(&v)
	if i.id.PID != 0 && i.coreNote != "" && v.Problem == "" {
		v.Problem = i.coreNote // it stays for as long as that process runs
	}
	v.ProblemCode = i.problemCode(&v)
	return v
}

func (i *Instance) update(f func(v *protocol.Account)) {
	i.mu.Lock()
	f(&i.view)
	i.noteHistory()
	i.mu.Unlock()
	i.cfg.OnChange()
}

func (i *Instance) setProcess(process, problem string) {
	i.update(func(v *protocol.Account) {
		*v = i.blank(process, problem)
		v.PID = i.id.PID
		i.history.begun, i.history.watched = true, false
	})
}

func (i *Instance) logf(format string, a ...any) {
	i.cfg.Logf("account %s: "+format, append([]any{i.acc.ID}, a...)...)
}

// Start starts or finds the daemon and keeps it running. Like in Stop and
// Remove, record first saves what the user wants. It runs under the same lock,
// so what is saved and what runs cannot end up different.
func (i *Instance) Start(record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := record(); err != nil {
		return err
	}
	i.mu.Lock()
	i.reachStopped = nil
	i.mu.Unlock()
	i.startLocked(lanGrant{})
	return nil
}

// StartUser cancels a previous automatic pause even if it could not be
// removed when the user stopped the account.
func (i *Instance) StartUser(record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.clearTrustedPause(); err != nil {
		return err
	}
	if err := record(); err != nil {
		return err
	}
	i.mu.Lock()
	i.reachStopped = nil
	i.mu.Unlock()
	i.startLocked(lanGrant{})
	return nil
}

// startLocked is for a start with grant, see lan.go. If run already runs, it
// is dropped.
func (i *Instance) startLocked(grant lanGrant) {
	if i.done != nil {
		select {
		case <-i.done: // it had given up
			i.cancel()
		default:
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	i.cancel, i.done = cancel, make(chan struct{})
	i.setProcess(protocol.ProcessStarting, "")
	go func(done chan struct{}) {
		defer close(done)
		i.run(ctx, grant)
	}(i.done)
}

// Leave stops following the daemon but lets it run.
func (i *Instance) Leave() {
	i.leaveManaged()
	i.leaveDriveProxy()
	// What is opening it may still write policies, which the next layer does
	// too. It can wait for op, so this must be before op.
	i.webdav.op.Lock()
	i.webdav.op.Unlock()
	i.op.Lock()
	defer i.op.Unlock()
	i.leaveLocked()
	i.left = true
	i.leaveSharing()
	i.drop.Close()
}

func (i *Instance) leaveLocked() {
	if i.done != nil {
		i.cancel()
		<-i.done
		i.done = nil
	}
}

// Stop ends the daemon. It works also after a restart of tailsocksd, when the
// daemon has not been found yet.
func (i *Instance) Stop(record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := record(); err != nil {
		return err
	}
	return i.stopLocked()
}

// StopUser also cancels a trusted-network disconnect before stopping.
func (i *Instance) StopUser(record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := record(); err != nil {
		return err
	}
	err := i.clearTrustedPause()
	return errors.Join(err, i.stopLocked())
}

// Remove deletes a stopped account's folder with its keys.
func (i *Instance) Remove(record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if p := i.View().Process; p != protocol.ProcessStopped {
		return fmt.Errorf("%w: stop the account first, it is %s", ErrState, p)
	}
	if err := i.stopLocked(); err != nil { // there must really be no daemon
		return err
	}
	if err := i.drop.Rescue(); err != nil {
		return err
	}
	if err := record(); err != nil {
		return err
	}
	i.drop.Close()
	i.leaveManaged()
	i.leaveDriveProxy()
	i.leaveSharing()
	i.cfg.reachMu.Lock() // nobody may write into the folder meanwhile
	defer i.cfg.reachMu.Unlock()
	// After stopLocked there is no daemon that is known. If there is one that
	// is not, its ports are closed to the tailnets since record.
	left := stillInUse(i.acc.AllPorts()...)
	if err := os.RemoveAll(i.cfg.Dir(i.acc.ID)); err != nil {
		return errors.Join(fmt.Errorf("the account is removed, but its folder with the keys is not. TailSocks tries again later: %w", err), left)
	}
	return left
}

// Rename changes the account's local name. tailscaled does not know it.
func (i *Instance) Rename(name string, record func() error) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := record(); err != nil {
		return err
	}
	i.update(func(v *protocol.Account) { i.acc.Name, v.Name = name, name })
	return nil
}

func (i *Instance) stopLocked() error {
	i.drop.CancelAll(becauseStopped)
	i.leaveLocked()
	p, err := i.find()
	i.noteLAN(p, err)
	id := p.ID
	if err == nil && id.PID != 0 {
		i.drop.Settle()
		err = id.Stop(stopGrace)
	}
	if err != nil {
		err = reason.Because(protocol.ReasonStop, fmt.Errorf("could not stop tailscaled: %w", err))
		i.mu.Lock()
		open := len(i.lan.addrs) > 0 || i.lan.unknown
		i.mu.Unlock()
		if open {
			err = fmt.Errorf("%w. %s", err, lanMayBeOpen)
		}
		i.setProcess(protocol.ProcessFailed, i.because(err))
		return err
	}
	if id.PID != 0 {
		i.logf("stopped process %d", id.PID)
	}
	if err := i.stopByeDPI(); err != nil { // only after tailscaled
		err = reason.Because(protocol.ReasonByeDPIStop, err)
		return errors.Join(err, i.forget(protocol.ProcessFailed, i.because(err)))
	}
	return i.forget(protocol.ProcessStopped, "")
}

func (i *Instance) pidFile() string { return filepath.Join(i.cfg.Dir(i.acc.ID), "process.json") }

// process is process.json: the daemon, and the options that it started with.
type process struct {
	proc.ID
	Options account.Options `json:"options,omitzero"`
	// The next tailsocksd may have another environment, so it cannot know
	// these by itself. See controlPath.
	Proxy     *string  `json:"proxy,omitempty"`
	ProxyAuth bool     `json:"proxy_auth,omitempty"`
	Reach     reach    `json:"reach,omitzero"`
	Ignored   []string `json:"proxy_ignored,omitempty"`
	// One from before this setting has none, see port443First.
	Port443 bool `json:"port_443,omitempty"`
	// Core is which tailscaled program it runs, see core.go. Empty is not
	// known: an older layer started it, or the file changed during the start.
	Core string `json:"core,omitempty"`
	// LAN says that it was told to open LANAddresses, see lan.go. Without them
	// it is all of Options.LAN.
	LAN          bool              `json:"lan,omitempty"`
	LANAddresses []lanaddr.Address `json:"lan_addresses,omitempty"`
}

// recorded reads process.json. Its process may have ended.
func (i *Instance) recorded() (p process, err error) {
	b, err := os.ReadFile(i.pidFile())
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err == nil && (p.PID <= 0 || p.Started == "") {
		err = errors.New("it names no process")
	}
	return p, err
}

// find returns the running daemon from process.json, or a zero process if
// none is known. One that runs without a record is an error, if it can be
// seen; see closedports.go.
func (i *Instance) find() (process, error) {
	p, err := i.recorded()
	if errors.Is(err, fs.ErrNotExist) {
		return process{}, i.unrecorded()
	}
	if err != nil {
		return process{}, fmt.Errorf("%s: %w", i.pidFile(), err)
	}
	id, alive, err := p.AliveAs(i.isDaemon)
	if err != nil {
		return process{}, fmt.Errorf("it is not known whether process %d still runs: %w", p.PID, err)
	}
	if !alive {
		return process{}, i.unrecorded()
	}
	// Only in memory: without the lock of an operation, writing it could
	// replace the record of a newer process.
	p.ID = id
	return p, nil
}

// stateDirArg is tailscaled's argument for an account's state folder. Every
// layer has used it.
const stateDirArg = "--statedir="

// isDaemon reports whether these are the arguments of this account's daemon.
// The account's ID is random and in the path of its folder. The rest of the
// path can be written in another way than when the daemon was started.
func (i *Instance) isDaemon(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		dir, ok := strings.CutPrefix(arg, stateDirArg)
		return ok && strings.Contains(dir, i.acc.ID)
	})
}

// forget records that there is no process any more.
func (i *Instance) forget(process, problem string) error {
	err := os.Remove(i.pidFile())
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	i.mu.Lock()
	auth := i.proxyAuth
	i.id, i.proxy, i.proxyAuth, i.ignored, i.coreNote = proc.ID{}, nil, false, nil, ""
	i.lan = lan{ended: true}
	i.history.fresh = true
	i.mu.Unlock()
	i.drop.Stopped()
	if err := i.cleanRelays(); err != nil {
		i.logf("%v", err)
	}
	if auth {
		i.redactLogFrom(0)
	}
	i.setProcess(process, problem)
	return err
}

// run is for one start. Only its first attempt gets grant.
func (i *Instance) run(ctx context.Context, grant lanGrant) {
	failures := 0
	for ; ctx.Err() == nil; grant = (lanGrant{}) {
		began := time.Now()
		// SetOptions can change them at any moment, and ends this run only
		// after that. A daemon and its ByeDPI must have the same ones, and so
		// must the policies that close their ports first. Others come with
		// the next daemon.
		options := i.options()
		p, err := i.find()
		i.noteLAN(p, err)
		otherCore, coreNote := false, ""
		if err == nil && p.PID != 0 {
			otherCore, coreNote = i.cfg.otherCore(p.Core)
		}
		if err == nil && p.PID != 0 && (p.Options != options || p.Reach != i.reach() || i.usesOwn(p) ||
			p.Port443 != port443First(i.acc.ControlURL, options) || otherCore) {
			// The last tailsocksd ended between recording the options and the
			// restart. Going on would show, for example, a kill switch that
			// this daemon does not have. With other ports the tailnet could
			// reach its proxies. Our own proxy could lead back to itself. And
			// after an update it would go on without the fixes of the new
			// tailscaled, see core.go. The next one is started below like any
			// other, so its ports are first closed to the tailnet.
			why := "it has other options or ports, or uses our own proxy"
			if otherCore {
				why = "it runs another tailscaled program than this TailSocks has (" + cmp.Or(short(p.Core), "not known") + ")"
				i.setProcess(protocol.ProcessStarting, restartedForCore)
			}
			i.logf("process %d is started again once: %s", p.PID, why)
			if err = p.Stop(stopGrace); err == nil {
				p = process{}
				i.noteLAN(p, nil)
			}
			err = reason.Because(protocol.ReasonStop, err)
		}
		id := p.ID
		if err != nil {
			i.logf("%v", err)
			i.setProcess(protocol.ProcessFailed, i.because(reason.Because(protocol.ReasonProcess, err)))
			return
		}
		if id.PID != 0 {
			i.logf("found process %d", id.PID)
			options = p.Options
			i.samePorts()
			i.mu.Lock()
			i.proxy, i.proxyAuth, i.ignored, i.coreNote = p.Proxy, p.ProxyAuth, p.Ignored, coreNote
			i.history.fresh = false
			i.mu.Unlock()
			if coreNote != "" {
				i.logf("%s", coreNote)
			}
		} else if id, err = i.launch(options, grant); err == nil {
			i.logf("started process %d", id.PID)
		}
		if err == nil {
			i.mu.Lock()
			i.id = id
			i.mu.Unlock()
			i.setProcess(protocol.ProcessStarting, "")
			err = i.follow(ctx, id, options)
			if ctx.Err() != nil {
				return // Leave or Stop
			}
			if errors.Is(err, errUnknown) {
				i.logf("%v", err)
				i.setProcess(protocol.ProcessFailed, i.because(reason.Because(protocol.ReasonProcess, err)))
				return
			}
		}
		if time.Since(began) > stableAfter {
			failures = 0
		}
		failures++
		i.logf("%v (%d in a row)", err, failures)
		if limit := i.settings().RestartLimit(); limit > 0 && failures > limit {
			i.giveUpByeDPI()
			i.forget(protocol.ProcessFailed, i.because(fmt.Errorf("gave up after %d attempts: %w", failures, err)))
			return
		}
		i.forget(protocol.ProcessWaiting, i.because(err))
		select {
		case <-ctx.Done():
		case <-time.After(restartDelay(failures)):
		}
	}
}

// launch starts a new daemon, and its ByeDPI first. Their options must be one
// copy, see run. The log goes to a file, because the daemon outlives us.
func (i *Instance) launch(options account.Options, grant lanGrant) (id proc.ID, err error) {
	if _, err := proc.BootID(); err != nil {
		return id, err // Identify would fail below
	}
	dir := i.cfg.Dir(i.acc.ID)
	state, logs := filepath.Join(dir, "state"), filepath.Join(dir, "logs")
	for _, d := range []string{state, logs} { // TS_LOGS_DIR is ignored unless it exists
		if err := os.MkdirAll(d, 0o700); err != nil {
			return id, err
		}
	}
	if err := i.noOtherPorts(); err != nil {
		return id, err
	}
	if err := i.closeToTailnet(options); err != nil {
		return id, reason.Because(protocol.ReasonClosing, err)
	}
	// tailscaled would only say it in its log and exit.
	if err := i.portsFree(); err != nil {
		return id, err
	}
	// tailscaled must get this ByeDPI, and must not start without it.
	if _, err := i.ensureByeDPI(options); err != nil {
		return id, reason.Because(protocol.ReasonByeDPI, fmt.Errorf("the account does not start without its ByeDPI: %w", err))
	}
	// First cover what an ended layer left: Trim copies the log.
	i.redactLogFrom(0)
	if err := logfile.Trim(i.LogPath(), logfile.MaxSize); err != nil {
		i.logf("%v", err)
	}
	// logfile needs O_APPEND: it makes this file empty while it is open.
	lf, err := os.OpenFile(i.LogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return id, err
	}
	defer lf.Close() // the daemon has its own handle

	args := []string{
		"--tun=userspace-networking", "--port=0",
		stateDirArg + state, "--socket=" + i.socket,
	}
	args = append(args, proxyArgs(i.acc.SocksPort, i.acc.HTTPPort, options)...)
	if options.HTTPOff {
		i.logf("the HTTP proxy is off: tailscaled starts without it, port %d is kept", i.acc.HTTPPort)
	}
	if runtime.GOOS == "windows" {
		args = append(args, "--windows-mode=dev")
	}
	c := exec.Command(i.cfg.Tailscaled, args...)
	c.Dir = dir
	password := ""
	if options.ByeDPIPort == 0 { // otherwise the proxy that it is for is not used
		if password, err = controlPassword(dir, options); err != nil {
			return id, reason.Because(protocol.ReasonControlPassword, err)
		}
	}
	control, err := i.cfg.controlPath(daemonEnv(i.cfg.environ()), i.acc.ControlURL, options, password)
	if err != nil {
		return id, err
	}
	if len(control.ignored) > 0 {
		i.logf("ignored proxies of the environment that are our own: %q", control.ignored)
	}
	c.Env = append(control.env, "TS_LOGS_DIR="+logs, "TS_NO_LOGS_NO_SUPPORT=true",
		"TS_TAILNET_REACH_FILE="+i.reach().File, "TS_UDP_RELAYS="+i.reach().Relays)
	effective := options
	effective.KillSwitchDNS = options.KillSwitchDNS && !control.socks // see useRoutesOff
	c.Env = append(c.Env, optionsEnv(effective)...)
	c.Env = append(c.Env, tunnelBypassEnv(runtime.GOOS)...)
	allow, err := allowEnv(options)
	if err != nil {
		return id, reason.Because(protocol.ReasonKillSwitch, err)
	}
	c.Env = append(c.Env, allow...)
	auth, err := i.proxyAuthEnv(options)
	if err != nil {
		return id, reason.Because(protocol.ReasonProxyPassword, err)
	}
	c.Env = append(c.Env, auth...)
	lanEnv, told, err := i.lanEnv(options, grant)
	if err != nil {
		return id, err
	}
	c.Env = append(c.Env, lanEnv...)
	c.Env = append(c.Env, i.taildropEnv())
	first443 := port443First(i.acc.ControlURL, options)
	c.Env = append(c.Env, controlPortEnv(first443)...)
	c.Env = append(c.Env, i.windowsLog(logs)...)
	c.Env = append(c.Env, i.logLimitEnv()...)
	c.Env = append(c.Env, i.cfg.Env...)
	c.Stdout, c.Stderr = lf, lf
	proc.Detach(c)
	// Which program this will be. A file that cannot be read may still run,
	// so that is no reason not to start: the start itself says if it cannot.
	core, coreErr := i.cfg.core()
	i.mu.Lock()
	i.lan = lan{lanTold: told} // after an error run forgets it
	i.mu.Unlock()
	if err := c.Start(); err != nil {
		return id, reason.Because(protocol.ReasonCoreStart, fmt.Errorf("could not start tailscaled: %w", err))
	}
	core, coreNote := i.cfg.startedCore(core, coreErr)
	if coreNote != "" {
		i.logf("%s", coreNote)
	}
	// Until process.json is written nobody else knows this process, so every
	// error below must end it.
	id, err = proc.Identify(c.Process.Pid)
	var b []byte
	if err == nil {
		b, err = json.Marshal(process{id, options, &control.inUse, control.auth, i.reach(), control.ignored, first443, core, len(told.addrs) > 0, told.addrs})
	}
	if err == nil {
		err = account.WriteFile(i.pidFile(), b)
	}
	if err != nil {
		c.Process.Kill()
		c.Wait()
		if errors.Is(err, proc.ErrGone) {
			err = reason.Because(protocol.ReasonCoreEnded, errors.New("tailscaled ended at once"+i.lastLog()))
		}
		return proc.ID{}, err
	}
	i.mu.Lock()
	i.proxy, i.proxyAuth, i.ignored, i.coreNote = &control.inUse, control.auth, control.ignored, coreNote
	i.history.fresh = true
	i.mu.Unlock()
	go c.Wait() // collect it, so that it does not stay as a zombie
	return id, nil
}

// daemonEnv drops TS_ variables: they change tailscaled, and the ones in our
// environment were meant for another one. Proxy settings stay.
func daemonEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(s string) bool {
		return strings.HasPrefix(strings.ToUpper(s), "TS_")
	})
}

// lastLog returns the daemon's last log line for an error message.
func (i *Instance) lastLog() string { return lastLine(i.LogPath(), 0) }

// lastLine looks only at what is in the file after from.
func lastLine(path string, from int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if fi, err := f.Stat(); err == nil {
		f.Seek(max(from, fi.Size()-4096), io.SeekStart)
	}
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	b = bytes.TrimSpace(b)
	if err != nil || len(b) == 0 {
		return ""
	}
	return "; its last log line: " + redact.Keys(logfile.Clean(b[bytes.LastIndexByte(b, '\n')+1:]))
}

var errUnknown = errors.New("the state of tailscaled is not known")

// follow holds the IPN bus until the process ends or ctx is done. The open
// bus also keeps the node connected on Windows, where tailscaled disconnects
// when the last LocalAPI request ends and Unattended is off. The options are
// what the process was started with.
func (i *Instance) follow(ctx context.Context, id proc.ID, options account.Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	refresh := make(chan struct{}, 1)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	wg.Go(func() { i.refreshLoop(ctx, refresh) })
	wg.Go(func() { i.redactLoop(ctx) })
	control := newControlWatch()
	wg.Go(func() { i.controlLoop(ctx, control) })
	wg.Go(func() { i.byeDPILoop(ctx, options) })
	wg.Go(func() { i.shareLoop(ctx) })
	wg.Go(func() { i.managedLoop(ctx) })

	began, delay := time.Now(), 50*time.Millisecond
	for {
		w, err := i.lc.WatchIPNBus(ctx, ipn.NotifyInitialState|ipn.NotifyInitialPrefs|ipn.NotifyPeerChanges|ipn.NotifyInitialHealthState)
		if err == nil {
			delay = 50 * time.Millisecond
			i.update(func(v *protocol.Account) {
				v.Process = protocol.ProcessRunning
				clearProblem(v)
			})
			wg.Go(func() { i.dropNetmapCache(ctx, options) })
			i.kickShares()
			i.managing.m.Wake()
			for err == nil {
				var n ipn.Notify
				if n, err = w.Next(); err == nil {
					i.taildropNotify(n)
					i.shareNotify(n)
					i.notify(control.note(n, time.Now()), options)
					i.loginPrefsUsed()
					control.changed()
					select {
					case refresh <- struct{}{}:
					default: // one is already due
					}
				}
			}
			w.Close()
			i.update(func(v *protocol.Account) { // not known until the next bus
				v.KillSwitch = nil
				i.lan.states = nil
				i.history.watched = false
			})
			began = time.Now()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		alive, aerr := id.Alive()
		if aerr != nil {
			return fmt.Errorf("%w: %w", errUnknown, aerr)
		}
		if !alive {
			return reason.Because(protocol.ReasonCoreEnded, errors.New("tailscaled ended"+i.lastLog()))
		}
		if time.Since(began) > slowStart {
			i.update(func(v *protocol.Account) {
				v.Process, v.Problem = protocol.ProcessStarting, silentProblem+err.Error()
			})
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(2*delay, 5*time.Second)
	}
}

// notify needs the options of the tailscaled that says this.
func (i *Instance) notify(n ipn.Notify, options account.Options) {
	i.update(func(v *protocol.Account) {
		i.history.watched, i.history.fresh = true, false // the first one has the state
		if n.Health != nil {
			v.KillSwitch = killSwitch(options, n.Health)
		}
		if n.ErrMessage != nil {
			v.Problem = logsProblem(*n.ErrMessage)
			i.problem = problem{text: v.Problem, core: true}
		}
		if n.State != nil {
			v.State = n.State.String()
			if *n.State == ipn.Running {
				v.LoginURL = ""
				clearProblem(v)
			}
		}
		if n.LoginFinished != nil {
			v.LoginURL = ""
		}
		if n.BrowseToURL != nil {
			v.LoginURL = *n.BrowseToURL
		}
		if n.Prefs != nil && n.Prefs.Valid() {
			v.ExitNode = string(n.Prefs.ExitNodeID())
			// Always a new one: copies of the old view point to the old one.
			v.Prefs = viewPrefs(*n.Prefs)
		}
		if n.Health != nil { // always all of them, or none
			v.Health = viewHealth(n.Health)
		}
	})
}

// refreshLoop reads the status after changes, at most once a second. Without
// changes it does nothing, unless the last reading failed.
func (i *Instance) refreshLoop(ctx context.Context, refresh chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh:
		}
		callCtx, cancel := context.WithTimeout(ctx, callTimeout)
		st, err := i.lc.Status(callCtx)
		cancel()
		wait := time.Second
		if err == nil {
			i.update(func(v *protocol.Account) {
				fill(v, st)
				if strings.HasPrefix(v.Problem, statusProblem) {
					v.Problem = ""
				}
			})
			i.pairingsFollow(ctx, st)
			i.managedFollow(ctx, !st.HaveNodeKey && st.BackendState == ipn.NeedsLogin.String())
			i.managedReady(st)
			i.noteNode(st)
			i.exitFollow(ctx, st, func() {
				select {
				case refresh <- struct{}{}:
				default:
				}
			})
			if i.readLAN(ctx) {
				select {
				case refresh <- struct{}{}:
				default:
				}
			}
		} else if ctx.Err() == nil {
			i.logf("%s%v", statusProblem, err)
			i.update(func(v *protocol.Account) {
				// Another problem says more, and it may be the cause.
				if v.Problem == "" || strings.HasPrefix(v.Problem, statusProblem) {
					v.Problem = statusProblem + err.Error()
				}
			})
			wait = statusRetry
			select {
			case refresh <- struct{}{}: // try again without a change
			default:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func fill(v *protocol.Account, st *ipnstate.Status) {
	v.User, v.Self, v.Peers = "", nil, nil
	if st.Self != nil && len(st.TailscaleIPs) > 0 {
		self := node(st.Self)
		v.Self = &self
		if u, ok := st.User[st.Self.UserID]; ok {
			v.User = u.LoginName
		}
	}
	for _, p := range st.Peer {
		v.Peers = append(v.Peers, peer(st, p))
	}
	slices.SortFunc(v.Peers, func(a, b protocol.Node) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
}

func node(p *ipnstate.PeerStatus) protocol.Node {
	n := protocol.Node{
		ID: string(p.ID), Name: cmp.Or(strings.TrimSuffix(p.DNSName, "."), p.HostName), OS: p.OS,
		Online: p.Online, ExitNodeOption: p.ExitNodeOption, Expired: p.Expired,
		Taildrop: taildropStatus(p.TaildropTarget),
	}
	if p.KeyExpiry != nil && !p.KeyExpiry.IsZero() {
		n.KeyExpiry = p.KeyExpiry.Unix() // also this device's: the app warns before it
	}
	for _, ip := range p.TailscaleIPs {
		n.IPs = append(n.IPs, ip.String())
	}
	return n
}

func (i *Instance) needRunning() error {
	if v := i.View(); v.Process != protocol.ProcessRunning {
		return fmt.Errorf("%w: the account's tailscaled is %s", ErrState, v.Process)
	}
	return nil
}

// Login starts a login. Without a key the link arrives as LoginURL.
func (i *Instance) Login(ctx context.Context, authKey string) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if _, err := FinishLogout(ctx, i.lc); err != nil {
		return err
	}
	l, err := ReadLogin(ctx, i.lc)
	if err != nil {
		return err
	}
	l.Prepare(i.acc.NodeName, i.acc.ControlURL)
	if l.Profile.ID == "" {
		setLoginPrefs(l.Prefs, i.loginPrefs())
	}
	i.update(func(v *protocol.Account) { v.LoginURL, v.Problem = "", "" })
	cancelled := i.loginStarts()
	if err := i.lc.Start(ctx, ipn.Options{AuthKey: authKey, UpdatePrefs: l.Prefs}); err != nil {
		cancelled()
		return err
	}
	// Until Start had replaced the old control client, an error of the last
	// login could still come. tailscaled repeats a new one.
	i.update(func(v *protocol.Account) { v.Problem = "" })
	return l.Interactive(ctx, i.lc, authKey)
}

func (i *Instance) Set(ctx context.Context, p protocol.SetParams) error {
	i.op.Lock()
	defer i.op.Unlock()
	if p.Connected != nil {
		if err := i.clearTrustedPause(); err != nil {
			return err
		}
	}
	return i.setLocked(ctx, p)
}

func (i *Instance) setLocked(ctx context.Context, p protocol.SetParams) error {
	if err := i.needRunning(); err != nil {
		return err
	}
	var mp ipn.MaskedPrefs
	if p.Connected != nil {
		mp.WantRunning, mp.WantRunningSet = *p.Connected, true
		if !*p.Connected {
			i.cutSends(becauseDisconnected)
		}
	}
	if p.ExitNode != nil {
		selectExitNode(&mp, *p.ExitNode)
		if err := i.exitChosen(*p.ExitNode, true); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if p.Connected != nil && *p.Connected {
		finished, err := FinishLogout(ctx, i.lc)
		if err != nil {
			return err
		}
		if finished {
			return fmt.Errorf("%w: this account was logged out; log in again", ErrState)
		}
		if err := i.needServer(ctx); err != nil {
			return err
		}
	}
	i.managedTaken(&mp)
	_, err := i.lc.EditPrefs(ctx, &mp)
	if err == nil && p.ExitNode != nil {
		err = i.exitChosen(*p.ExitNode, false)
	}
	return becauseOfSSH(&mp, err)
}

// needServer refuses to connect if tailscaled would ask another control server
// than the account's. Before the first login and after a logout it has no
// profile, and then its server is Tailscale's own: connecting would send this
// computer's keys and name there, and the link for the login would be for a
// tailnet of Tailscale. Only Login sets the account's server. Once it has,
// the account can also be disconnected and connected during the login. The
// same is true for the settings that wait for the first login.
func (i *Instance) needServer(ctx context.Context) error {
	waiting := i.loginPrefs()
	if i.acc.ControlURL == "" && waiting == (account.LoginPrefs{}) {
		return nil
	}
	profile, _, err := i.lc.ProfileStatus(ctx)
	if err != nil {
		return err
	}
	prefs, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	otherServer := i.acc.ControlURL != "" && prefs.ControlURL != i.acc.ControlURL
	if profile.ID == "" && (otherServer || !hasLoginPrefs(prefs, waiting)) {
		return fmt.Errorf("%w: log in to this account first", ErrState)
	}
	return nil
}

// SetPrefs changes the settings that do something with userspace networking,
// see protocol.Prefs for what the less obvious ones do.
func (i *Instance) SetPrefs(ctx context.Context, p protocol.PrefsParams) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var mp ipn.MaskedPrefs
	if p.Hostname != nil {
		mp.Hostname, mp.HostnameSet = *p.Hostname, true
	}
	if p.AcceptRoutes != nil {
		mp.RouteAll, mp.RouteAllSet = *p.AcceptRoutes, true
	}
	if p.ShieldsUp != nil {
		mp.ShieldsUp, mp.ShieldsUpSet = *p.ShieldsUp, true
	}
	if p.ExitNodeLAN != nil {
		mp.ExitNodeAllowLANAccess, mp.ExitNodeAllowLANAccessSet = *p.ExitNodeLAN, true
	}
	if p.TailnetDNSOff != nil {
		mp.CorpDNS, mp.CorpDNSSet = !*p.TailnetDNSOff, true
	}
	return i.editSaved(ctx, &mp)
}

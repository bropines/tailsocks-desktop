package tunwin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/bropines/tailsocks-desktop/go/internal/wfpblock"
	"tailscale.com/tsconst"
)

const (
	// ServiceName is the service's name for Windows. "TailSocks" alone is
	// what tailscaled would call itself as a service (patch 80).
	ServiceName = tsconst.OwnName + "TUN"

	// Only administrators can make pipes below this prefix, so no user can
	// take one of these names before the service does.
	pipePrefix = `\\.\pipe\ProtectedPrefix\Administrators\` + tsconst.OwnName + `\`
	PipePath   = pipePrefix + "service"
	// AdminPipe answers the same, but only the system and administrators
	// with their rights on can open it. So no user can keep their commands
	// or our tailscaled waiting (tunservice's ServeAll).
	AdminPipe  = pipePrefix + "admin"
	DaemonPipe = pipePrefix + "tailscaled" // tailscaled's default, see paths.DefaultTailscaledSocket

	port = "41642" // the official client has 41641

	officialName = "Tailscale" // its service and its adapter

	stopGrace      = 20 * time.Second
	killGrace      = 10 * time.Second
	cleanupTimeout = 30 * time.Second
	watchEvery     = time.Second
)

// Command is a program to start.
type Command struct {
	Path string
	Args []string
	Env  []string
	Log  string // where its output goes; empty for Run, which returns it
}

// Daemon is a running tailscaled.exe that has the rights to change the
// computer's network: it runs as the system or as an administrator with the
// rights turned on.
type Daemon struct {
	PID         int
	Path        string
	CommandLine string // empty if it could not be read
}

// Adapter is a network adapter.
type Adapter struct{ Name, Description string }

// Host is what the service asks of Windows. host_windows.go is the real one.
type Host interface {
	// Security of a file or folder.
	Security(path string) (Security, error)
	// Launch starts c with a pipe as its standard input and returns the
	// other end. Closing it is how tailscaled is asked to end: see Stop.
	// After an error c was not started, not even for a moment.
	Launch(c Command) (pid int, stdin io.Closer, err error)
	// Run waits for c and returns what it printed.
	Run(ctx context.Context, c Command) ([]byte, error)
	Identify(pid int) (proc.ID, error)
	Alive(id proc.ID) (bool, error)
	// Kill ends the process without asking it.
	Kill(id proc.ID) error
	Daemons() ([]Daemon, error)
	Adapters() ([]Adapter, error)
	// ServiceRuns is false for a service that does not exist.
	ServiceRuns(name string) (bool, error)
	// TunnelLUID is the number of our tunnel's adapter. ok is false if
	// there is none now.
	TunnelLUID() (luid uint64, ok bool, err error)
	Environ() []string
}

// Firewall is the block; see wfpblock.Block.
type Firewall interface {
	Install() error
	Remove() error
	SetTunnel(luid uint64) (warning string, err error)
	State() (wfpblock.State, error)
}

// System is tunservice.System for Windows.
type System struct {
	tailscaled string // the full path
	dir        string // the service's own folder
	host       Host
	fw         Firewall
	logf       func(string, ...any)

	mu       sync.Mutex
	stdin    map[int]io.Closer // of the processes that this one started
	last     *proc.ID          // the tailscaled that runs, as far as known
	looking  bool              // a lookup may be open, see lookup.go
	blocking bool              // the last call was Block, and it worked
	tunnel   uint64            // the adapter that the block lets through
	tunnelOK bool              // tunnel is what is in Windows
	said     map[string]string // the last message about each thing
	hev      *winHev           // see hev.go, made by Hev
}

var _ tunservice.System = (*System)(nil)

// NewSystem needs the full paths of tailscaled.exe and of the service's
// folder. Reset must work even if tailscaled.exe is already removed, so only
// Start, Cleanup and Block need it.
func NewSystem(tailscaled, dir string, host Host, fw Firewall, logf func(string, ...any)) *System {
	return &System{tailscaled: tailscaled, dir: dir, host: host, fw: fw, logf: logf,
		stdin: map[int]io.Closer{}, said: map[string]string{}}
}

// say logs a problem when it starts, changes or ends, not every second.
func (s *System) say(about, text string) {
	if s.said[about] == text {
		return
	}
	s.said[about] = text
	if text == "" {
		text = "works again"
	}
	s.logf("%s: %s", about, text)
}

func (s *System) CheckUser(id string) error { return CheckUserSID(id) }

// Account is the SID itself: Windows never gives a SID to another account, so
// there is no second name to compare, and nothing is left unchecked.
func (s *System) Account(id string) (string, error) { return id, CheckUserSID(id) }

// checkProgram keeps the service from running, and the block from letting
// out, a program that someone without an administrator's rights can replace.
// wintun.dll is loaded from the same folder, which the check covers.
func (s *System) checkProgram() error {
	if err := checkChain(s.tailscaled, 2, s.host.Security); err != nil {
		return fmt.Errorf("tailscaled.exe must be in a folder that only administrators can change: %w", err)
	}
	return nil
}

// Others finds the official client, and a tailscaled of ours that nobody
// knows of. Those without an administrator's rights cannot use TUN and do
// not count, or any user could keep TUN from starting; our proxy accounts
// are such processes.
func (s *System) Others(own int) (found []string, err error) {
	daemons, err := s.host.Daemons()
	if err != nil {
		return nil, fmt.Errorf("the running programs cannot be listed: %w", err)
	}
	// leftover: only tailscaleds of ours were found, each certainly the very
	// program that Start runs, which only administrators can replace. After
	// a crash of the service the old one may still be ending.
	leftover := true
	for _, d := range daemons {
		if d.PID != own && usesTUN(d.CommandLine) {
			found = append(found, fmt.Sprintf("%s (PID %d)", d.Path, d.PID))
			leftover = leftover && d.Path != "" && strings.EqualFold(filepath.Clean(d.Path), filepath.Clean(s.tailscaled))
		}
	}
	ours := len(found)
	adapters, err := s.host.Adapters()
	if err != nil {
		return nil, fmt.Errorf("the network adapters cannot be listed: %w", err)
	}
	for _, a := range adapters {
		if a.Name == officialName || strings.Contains(a.Description, tsconst.WintunInterfaceDesc) {
			found = append(found, fmt.Sprintf("the network adapter %q", a.Name))
		}
	}
	runs, err := s.host.ServiceRuns(officialName)
	if err != nil {
		return nil, fmt.Errorf("the service %s cannot be asked: %w", officialName, err)
	}
	if runs {
		found = append(found, "the service "+officialName)
	}
	if leftover && ours > 0 && len(found) == ours {
		return nil, fmt.Errorf("%w: %s", tunservice.ErrLeftover, strings.Join(found, ", "))
	}
	return found, nil
}

// Leftovers is every tailscaled.exe with TUN that certainly runs the very
// program that Start runs. A folder that a user can change proves nothing, so
// then it is an error. The list is read again after the start times: a number
// may belong to another process since the first look.
func (s *System) Leftovers() (left []tunservice.Process, err error) {
	if err := s.checkProgram(); err != nil {
		return nil, err
	}
	ours := func(d Daemon) bool {
		return d.Path != "" && strings.EqualFold(filepath.Clean(d.Path), filepath.Clean(s.tailscaled)) && usesTUN(d.CommandLine)
	}
	daemons, err := s.host.Daemons()
	if err != nil {
		return nil, fmt.Errorf("the running programs cannot be listed: %w", err)
	}
	for _, d := range daemons {
		if !ours(d) {
			continue
		}
		id, err := s.host.Identify(d.PID)
		if errors.Is(err, proc.ErrGone) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("process %d: %w", d.PID, err)
		}
		left = append(left, tunservice.Process{ID: id})
	}
	if len(left) == 0 {
		return nil, nil
	}
	if daemons, err = s.host.Daemons(); err != nil {
		return nil, fmt.Errorf("the running programs cannot be listed: %w", err)
	}
	return slices.DeleteFunc(left, func(p tunservice.Process) bool {
		return !slices.ContainsFunc(daemons, func(d Daemon) bool { return d.PID == p.PID && ours(d) })
	}), nil
}

// usesTUN is true if it is not certain. The line is split at spaces, which is
// enough to find a flag.
//
// "tailscaled.exe /firewall GUID" is a helper that every tailscaled with an
// exit node starts and ends again, ours too (router_windows.go). It has no
// tunnel of its own, and its parent is found anyway.
func usesTUN(commandLine string) bool {
	args := strings.Fields(strings.ReplaceAll(commandLine, `"`, " "))
	if n := len(args); n >= 3 && args[n-2] == "/firewall" {
		return false
	}
	tun := ""
	for n, a := range args {
		a, ok := strings.CutPrefix(a, "-")
		a = strings.TrimPrefix(a, "-")
		if v, has := strings.CutPrefix(a, "tun="); ok && has {
			tun = v
		} else if ok && a == "tun" && n+1 < len(args) {
			tun = args[n+1]
		}
	}
	return tun != "userspace-networking"
}

// Block sets up the block. The tunnel's part follows the running tailscaled,
// see Watch. It is also how tunservice repairs a block that Blocking found
// damaged: Install puts back what is missing.
//
// The block has no part for the local network on Windows, so lan is not
// used: the local network is closed with the rest, which is the safe side.
// tailscaled never asks for it here (patch 84), so that the status does not
// say that it is open.
func (s *System) Block(lan bool) error {
	if err := s.checkProgram(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.looking = false // Install also deletes the filters of a lookup
	if err := s.fw.Install(); err != nil {
		return err
	}
	s.blocking, s.tunnelOK = true, false
	s.syncLocked()
	return nil
}

// Unblock removes everything of ours from the Windows Filtering Platform.
// After it nothing sets the block up again, also if it failed half way.
func (s *System) Unblock() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blocking, s.tunnelOK, s.looking = false, false, false
	return s.fw.Remove()
}

// syncLocked makes the block let through the tunnel of the running
// tailscaled and no other adapter. Windows gives the tunnel another number
// at every start, and may give the old one to another program's adapter, so
// it is closed as soon as tailscaled is known to have ended.
func (s *System) syncLocked() {
	if !s.blocking {
		return
	}
	var want uint64
	if s.last != nil {
		alive, err := s.host.Alive(*s.last)
		if err != nil { // not known: leave it as it is
			s.say("tailscaled", fmt.Sprintf("it is not known whether it runs: %v", err))
			return
		}
		s.say("tailscaled", "")
		if !alive {
			s.last = nil
		} else {
			luid, ok, err := s.host.TunnelLUID()
			if err != nil {
				s.say("the tunnel's adapter", err.Error())
				return
			}
			s.say("the tunnel's adapter", "")
			if ok {
				want = luid
			}
		}
	}
	if s.tunnelOK && s.tunnel == want {
		return
	}
	warning, err := s.fw.SetTunnel(want)
	if err != nil {
		s.tunnelOK = false
		s.say("the kill switch", fmt.Sprintf("the tunnel could not be opened or closed in the block: %v", err))
		return
	}
	s.tunnel, s.tunnelOK = want, true
	s.say("the kill switch", warning)
}

// Blocking asks Windows what is there now, object by object. A block of
// which another program removed a part is not on: tunservice then calls
// Block again and says in the status that it was gone. The local network is
// never open, see Block.
func (s *System) Blocking() (on, lan bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.fw.State()
	if err != nil {
		return false, false, err
	}
	// Filters of a lookup that no lookup of ours has are a leftover, and
	// Block deletes them.
	return state.On() && (s.looking || !state.Lookup), false, nil
}

// BlockLimits is tunservice.Limited. The filters name tailscaled.exe by its
// path, which only administrators can replace, so there is no limit like the
// group of macOS. LimitTailscaledWithoutRoute stays: patch 88 keeps
// tailscaled's own dials in the tunnel, but has never run on Windows, and it
// leaves out what netstack forwards for a subnet router (docs/TUN.md).
func (s *System) BlockLimits() []string {
	return append(tunservice.EveryBlockLimits(),
		tunservice.LimitBootNotKnown, tunservice.LimitNoticedLate, tunservice.LimitTailscaledWithoutRoute,
		tunservice.LimitVirtualMachinesNotKnown, tunservice.LimitLANClosed, tunservice.LimitLookupException)
}

// BlockEvents has nothing to tell: nothing here listens to changes of the
// filtering platform yet, so tunservice finds a removed filter only at its
// own regular look.
func (s *System) BlockEvents(context.Context) <-chan struct{} { return nil }

// Watch keeps the tunnel's part of the block right until ctx ends. The
// service calls it once. The rest of the block is watched by tunservice,
// through Blocking.
func (s *System) Watch(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(watchEvery):
		}
		s.mu.Lock()
		s.syncLocked()
		s.mu.Unlock()
	}
}

// BlockState is for a status that can show it.
func (s *System) BlockState() (wfpblock.State, error) { return s.fw.State() }

// environ is the service's own environment without what would change
// tailscaled's behaviour.
func (s *System) environ(more ...string) []string {
	env := slices.DeleteFunc(s.host.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		return strings.HasPrefix(name, "TS_") || name == "PORT"
	})
	return append(env, more...)
}

// Cleanup runs the cleanup of patch 81: it removes only our own DNS rules
// and fails if it could not. tunservice decides when it may run.
func (s *System) Cleanup() error {
	if err := s.checkProgram(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	out, err := s.host.Run(ctx, Command{Path: s.tailscaled, Args: []string{"--cleanup"}, Env: s.environ("TS_NO_LOGS_NO_SUPPORT=true")})
	if err != nil {
		out = bytes.TrimSpace(out)
		return fmt.Errorf("%w: %.300q", err, out[bytes.LastIndexByte(out, '\n')+1:])
	}
	return nil
}

// Start runs tailscaled the way the official service runs its own: as
// "/subproc", which takes no flags, uses the names of patch 80 and ends
// cleanly when its standard input closes. Only the owner may then use its
// LocalAPI (patch 82).
func (s *System) Start(owner string, killSwitch, ssh bool) (p tunservice.Process, err error) {
	ran := false
	defer func() {
		if err != nil && !ran {
			err = tunservice.NotStarted(err)
		}
	}()
	if err := s.CheckUser(owner); err != nil {
		return p, err
	}
	if err := s.checkProgram(); err != nil {
		return p, err
	}
	log := filepath.Join(s.dir, "tailscaled.log")
	if err := logfile.Trim(log, logfile.MaxSize); err != nil {
		return p, err
	}
	env := s.environ("TS_NO_LOGS_NO_SUPPORT=true", "PORT="+port, "TS_LOCALAPI_OWNER="+owner)
	if !ssh {
		// tailscaled has no SSH server on Windows today. If it gets one, it
		// stays off unless an administrator allowed it (tunservice's SSH).
		env = append(env, "TS_DISABLE_SSH_SERVER=1")
	}
	if killSwitch {
		// It asks the service before it uses an exit node, and ends if it
		// gets no answer (patch 84, tunservice's ExitNode).
		env = append(env, "TS_EXIT_GUARD=1", "TS_EXIT_GATE="+AdminPipe)
	}
	pid, stdin, err := s.host.Launch(Command{Path: s.tailscaled, Args: []string{"/subproc", "none"}, Env: env, Log: log})
	if err != nil {
		return p, err
	}
	ran = true
	id, err := s.host.Identify(pid)
	if err != nil {
		// Without its start time nobody could tell it from a later process
		// with the same number.
		stdin.Close()
		return p, fmt.Errorf("tailscaled ended at once or cannot be watched: %w", err)
	}
	s.mu.Lock()
	s.stdin[pid], s.last = stdin, &id
	s.mu.Unlock()
	return tunservice.Process{ID: id}, nil
}

// Alive needs no boot ID: Windows counts start times from 1601, not from the
// start of the computer.
func (s *System) Alive(p tunservice.Process) (bool, error) {
	alive, err := s.host.Alive(p.ID)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if alive {
		s.last = &p.ID
	} else {
		if s.last != nil && *s.last == p.ID {
			s.last = nil
		}
		if c := s.stdin[p.PID]; c != nil {
			c.Close()
			delete(s.stdin, p.PID)
		}
	}
	s.syncLocked()
	return alive, nil
}

// Stop asks tailscaled to end by closing its standard input, as the official
// service does. Then it takes its DNS rules and routes away itself. Only if
// it has not ended after stopGrace is it ended by force, and the caller's
// cleanup has to remove what it left.
//
// A tailscaled that an earlier service started has no input left to close:
// that closed when the earlier service ended, so it is already ending.
func (s *System) Stop(p tunservice.Process) error {
	if alive, err := s.host.Alive(p.ID); err != nil || !alive {
		return err
	}
	s.mu.Lock()
	stdin := s.stdin[p.PID]
	delete(s.stdin, p.PID)
	s.mu.Unlock()
	if stdin != nil {
		if err := stdin.Close(); err != nil {
			s.logf("tailscaled (PID %d) could not be asked to end: %v", p.PID, err)
		}
	}
	ended, err := s.wait(p.ID, stopGrace)
	if err != nil {
		return err
	}
	if !ended {
		s.logf("tailscaled (PID %d) has not ended %v after it was asked to. Ending it by force; it leaves its DNS rules behind", p.PID, stopGrace)
		if err := s.host.Kill(p.ID); err != nil {
			if alive, aliveErr := s.host.Alive(p.ID); aliveErr != nil || alive {
				return err
			}
		}
		if ended, err = s.wait(p.ID, killGrace); err != nil {
			return err
		}
		if !ended {
			return errors.New("the process does not end")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = nil
	s.syncLocked()
	return nil
}

func (s *System) wait(id proc.ID, limit time.Duration) (ended bool, err error) {
	for end := time.Now().Add(limit); ; time.Sleep(100 * time.Millisecond) {
		alive, err := s.host.Alive(id)
		if err != nil || !alive {
			return err == nil, err
		}
		if !time.Now().Before(end) {
			return false, nil
		}
	}
}

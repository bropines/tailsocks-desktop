//go:build !windows

package tunmac

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

const (
	// Label is the service's name for launchd. tailscaled's own name for
	// itself as a daemon (patch 80) ends in ".tailscaled" and is not used.
	Label = "io.github.bropines.tailsocks-desktop.tun"

	// ProgramDir has tailsocks-service and tailscaled. Like its parent, only
	// root can change it. /Applications will not do: every administrator can
	// change it without a password.
	ProgramDir = "/Library/PrivilegedHelperTools/TailSocks"
	// Dir is the service's own folder, only for root.
	Dir = "/Library/Application Support/TailSocks/tun"
	// RunDir is made by the service at each start: macOS empties /var/run
	// when it starts.
	RunDir = "/var/run/tailsocks"
	Socket = RunDir + "/service.sock"
	// AdminSocket answers the same, but only root can connect to it. So no
	// user can keep root's commands or our tailscaled waiting (tunservice's
	// ServeAll).
	AdminSocket = RunDir + "/admin.sock"

	// DaemonSocket is the LocalAPI of our tailscaled. Who may do what there,
	// tailscaled decides (patch 82).
	DaemonSocket = RunDir + "/tailscaled.sock"
	port         = "41642" // the official client has 41641

	stopGrace      = 10 * time.Second
	cleanupTimeout = 30 * time.Second
	groupEvery     = time.Minute
)

// usesTUN is tunservice's, under the name that clients.go has in tailscaled.
var usesTUN = tunservice.UsesTUN

// Command is a program to start.
type Command struct {
	Path string
	Args []string
	Env  []string
	Dir  string
	Log  string // where its output goes; empty for Run, which returns it
	GID  int    // its group, if not 0; see BlockGID
}

// Host is what the service asks of macOS. host_darwin.go is the real one.
type Host interface {
	Runner
	Lstat(path string) (Owner, error)
	// Resolve returns the path without symbolic links.
	Resolve(path string) (string, error)
	MkdirAll(path string, mode fs.FileMode) error
	// Launch starts c so that it outlives the service, and returns it with
	// its start time. After an error no process runs, and
	// tunservice.NotStarted marks one before c was started.
	Launch(c Command) (proc.ID, error)
	// Run waits for c and returns what it printed.
	Run(ctx context.Context, c Command) ([]byte, error)
	Identify(pid int) (proc.ID, error)
	Alive(id proc.ID) (bool, error)
	// Stop asks the process to end and ends it by force after grace.
	Stop(id proc.ID, grace time.Duration) error
	Processes() ([]macProcess, error)
	// Account is the name of the account with this UID, or "" if there is
	// none.
	Account(uid string) (string, error)
	// Boot names this run of the computer.
	Boot() (string, error)
	Environ() []string
	// GroupName is the name of the group with this GID, or "" if the
	// directories that the system asks know none.
	GroupName(gid int) (string, error)
	// LocalUsersWithGroup names the accounts of this computer's own
	// directory that have gid as their primary group.
	LocalUsersWithGroup(gid int) ([]string, error)
	// UserGroups returns the GIDs of the account with this UID, its primary
	// group and all others, or an error if there is no such account.
	UserGroups(uid string) ([]string, error)
}

// Firewall is the block; see PF.
type Firewall interface {
	Install(lan bool) error
	Remove() error
	State() (BlockState, error)
}

// System is tunservice.System for macOS.
type System struct {
	tailscaled string // the full path
	dir        string // the service's own folder
	host       Host
	fw         Firewall
	logf       func(string, ...any)

	mu       sync.Mutex
	owner    string    // of the last Start, "" before it
	checked  time.Time // when Blocking last looked at the group
	groupErr error     // and what it found
	hev      *macHev   // see hev.go, made by Hev
}

var _ tunservice.System = (*System)(nil)

// NewSystem needs the full paths of tailscaled and of the service's folder.
// Reset must work even if tailscaled is already removed, so only Start,
// Cleanup and the look for our own leftover need it.
func NewSystem(tailscaled, dir string, host Host, fw Firewall, logf func(string, ...any)) *System {
	return &System{tailscaled: tailscaled, dir: dir, host: host, fw: fw, logf: logf}
}

// CheckUser accepts a UID as the socket reports it. It is also the name of a
// folder.
func (s *System) CheckUser(id string) error {
	n, err := strconv.ParseUint(id, 10, 32)
	if err != nil || n == 1<<32-1 || strconv.FormatUint(n, 10) != id { // -1 is nobody
		return fmt.Errorf("%.40q is not a user's number (UID)", id)
	}
	return nil
}

// Account asks the system's directory. macOS gives the number of a deleted
// user to the next new one, so tunservice compares the name.
func (s *System) Account(id string) (string, error) {
	if err := s.CheckUser(id); err != nil {
		return "", err
	}
	return s.host.Account(id)
}

// program returns the file that Start runs, and an error unless only root
// can replace it.
func (s *System) program() (string, error) {
	path, err := s.host.Resolve(s.tailscaled)
	if err == nil {
		err = checkChain(path, s.host.Lstat)
	}
	if err != nil {
		return "", fmt.Errorf("tailscaled must be a file that only root can replace, in folders that only root can change: %w", err)
	}
	return path, nil
}

// certain returns the processes that macClients counts and that certainly
// run the very program that Start runs. The path of a process is what it was
// started with; a process can change it in its own memory, but these are all
// root's, and root is trusted.
func (s *System) certain(all []macProcess, own int) ([]macProcess, error) {
	want, err := s.program()
	if err != nil {
		return nil, err
	}
	var ours []macProcess
	for _, p := range all {
		if p.PID != own && p.Root && !macExtension(p.Name) && strings.Contains(p.Name, "tailscaled") &&
			p.Path == want && len(p.Args) > 0 && usesTUN(p.Args) {
			ours = append(ours, p)
		}
	}
	return ours, nil
}

// Others finds the official apps' network extension, the open source
// tailscaled, and a tailscaled of ours that nobody knows of; see macClients.
func (s *System) Others(own int) ([]string, error) {
	all, err := s.host.Processes()
	if err != nil {
		return nil, fmt.Errorf("the running programs cannot be listed: %w", err)
	}
	found := macClients(all, own)
	if len(found) == 0 {
		return nil, nil
	}
	// Only tailscaleds of ours: after a crash of the service the old one may
	// still be ending. If the program cannot be checked, nothing is certain.
	if ours, err := s.certain(all, own); err == nil && len(ours) == len(found) {
		return nil, fmt.Errorf("%w: %s", tunservice.ErrLeftover, strings.Join(found, ", "))
	}
	return found, nil
}

// Leftovers reads the list again after the start times: a number may belong
// to another process since the first look.
func (s *System) Leftovers() (left []tunservice.Process, err error) {
	list := func() ([]macProcess, error) {
		all, err := s.host.Processes()
		if err != nil {
			return nil, fmt.Errorf("the running programs cannot be listed: %w", err)
		}
		return s.certain(all, 0)
	}
	first, err := list()
	if err != nil || len(first) == 0 {
		return nil, err
	}
	boot, err := s.host.Boot()
	if err != nil {
		return nil, err
	}
	for _, p := range first {
		id, err := s.host.Identify(p.PID)
		if errors.Is(err, proc.ErrGone) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("process %d: %w", p.PID, err)
		}
		id.Boot = boot
		left = append(left, tunservice.Process{ID: id})
	}
	again, err := list()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(left, func(l tunservice.Process) bool {
		return !slices.ContainsFunc(again, func(p macProcess) bool { return p.PID == l.PID })
	}), nil
}

// Block loads our rules into pf, see PF. It is also how tunservice repairs a
// block that Blocking found changed. The rules are loaded also if the group
// that they let out is not ours alone: they still block everybody else. But
// then it is an error, so that tunservice shows "unknown" with the reason and
// starts no tailscaled.
func (s *System) Block(lan bool) error {
	s.mu.Lock()
	owner := s.owner
	s.mu.Unlock()
	return errors.Join(s.fw.Install(lan), s.groupFree(owner))
}

// Unblock removes our rules and gives up our reference to pf. It needs
// neither tailscaled nor the service's folder.
func (s *System) Unblock() error { return s.fw.Remove() }

// Blocking asks pf what is there now. A block that pf does not use counts as
// off, whatever the reason: pf was disabled, another program replaced the
// main rules, or our own rules were changed. tunservice then calls Block,
// which says which of these it is if it cannot repair it.
func (s *System) Blocking() (on, lan bool, err error) {
	st, err := s.fw.State()
	if err != nil {
		return false, false, err
	}
	if !st.InPlace() {
		return false, false, nil
	}
	// Our rules are there and used, but it is not known that they hold. An
	// error makes tunservice show that and repair nothing: there is nothing
	// of ours to repair. With rules of another program before ours the block
	// is not "on". With the group taken it stays as it is, with the reason.
	if err := st.Shadowed(); err != nil {
		return false, false, err
	}
	return true, st.LAN, s.groupLater()
}

// groupLater is groupFree for Blocking, which is asked every few seconds: it
// looks once a minute.
func (s *System) groupLater() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checked.IsZero() || time.Since(s.checked) >= groupEvery {
		s.checked, s.groupErr = time.Now(), s.groupFree(s.owner)
	}
	return s.groupErr
}

// groupFree returns an error unless BlockGID is certainly ours alone. The
// block lets out every TCP and UDP socket of root with this group, so nothing
// else on the computer may have a reason to run with it. Checked:
//   - no group has this number, in any directory that the system asks
//     (the computer's own and, if it is bound to one and can reach it, a
//     network directory such as LDAP or Active Directory),
//   - no account of the computer's own directory has it as its primary group,
//   - the owner of TUN, if one is given, is not in it, by the primary or any
//     other group.
//
// Not checked, because the system has no question for it that surely ends:
// accounts of a network directory, other than the owner, that have this
// number as their primary group without a group of that number existing; and
// a directory that cannot be reached now. What is not known is an error.
func (s *System) groupFree(owner string) error {
	const why = "the block lets out programs of root with the group %d, so nothing else may use it: %w"
	name, err := s.host.GroupName(BlockGID)
	if err != nil {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("it is not known whether a group has this number: %w", err))
	}
	if name != "" {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("the group %.80q has this number", name))
	}
	users, err := s.host.LocalUsersWithGroup(BlockGID)
	if err != nil {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("it is not known whether an account has it as its group: %w", err))
	}
	if len(users) > 0 {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("these accounts have it as their group: %.200q", users))
	}
	if owner == "" {
		return nil
	}
	groups, err := s.host.UserGroups(owner)
	if err != nil {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("the groups of the owner of TUN (user %s) are not known: %w", owner, err))
	}
	if slices.Contains(groups, strconv.Itoa(BlockGID)) {
		return fmt.Errorf(why, BlockGID, fmt.Errorf("the owner of TUN (user %s) is in it", owner))
	}
	return nil
}

// groupGone is for a group that this process has found. macOS lets a process
// remember a group that was deleted (for over 7 minutes in a test), but it
// sees a new one at once, so only "taken" needs a second look. ask runs
// dscacheutil, which also succeeds with an empty answer when it fails. So the
// group is gone only if the answer has nothing at all and the same question
// about the group 0, which every Mac has, is answered. Otherwise it is taken.
func groupGone(ask func(gid int) (string, error), gid int) bool {
	out, err := ask(gid)
	if err != nil || strings.TrimSpace(out) != "" {
		return false
	}
	out, err = ask(0)
	return err == nil && slices.Contains(strings.Split(out, "\n"), "gid: 0")
}

// usersWithGroup reads what "dscl . -list /Users PrimaryGroupID" prints, a
// name and a number in each line, and returns the names that have gid. A line
// that is not understood, or no line at all, is an error: then it is not
// known.
func usersWithGroup(out string, gid int) (names []string, err error) {
	lines := 0
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		lines++
		n, err := strconv.Atoi(f[len(f)-1])
		if len(f) < 2 || err != nil {
			return nil, fmt.Errorf("the list of accounts has a line that is not understood: %.80q", line)
		}
		if n == gid {
			names = append(names, strings.Join(f[:len(f)-1], " "))
		}
	}
	if lines == 0 {
		return nil, errors.New("the list of accounts is empty")
	}
	return names, nil
}

// BlockLimits is tunservice.Limited. Another program can end the block by
// replacing pf's main ruleset or disabling pf. LimitTailscaledWithoutRoute
// stays: patch 88 and the rules for the tunnel's address have never run, and
// what netstack forwards for a subnet router has another address
// (docs/TUN.md).
func (s *System) BlockLimits() []string {
	return append(tunservice.EveryBlockLimits(),
		tunservice.LimitNotAtBoot, tunservice.LimitNoticedLate, tunservice.LimitRootWithOurGroup, tunservice.LimitTailscaledWithoutRoute,
		tunservice.LimitNeighbourDiscoveryAnywhere, tunservice.LimitEarlierConnections)
}

// BlockEvents has nothing to tell: pf reports no changes, so tunservice finds
// one only at its own regular look.
func (s *System) BlockEvents(context.Context) <-chan struct{} { return nil }

// environ is the service's own environment without what would change
// tailscaled's behaviour.
func (s *System) environ(more ...string) []string {
	env := slices.DeleteFunc(s.host.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return strings.HasPrefix(name, "TS_") || name == "PORT"
	})
	return append(env, more...)
}

// Cleanup removes what an ended tailscaled of ours left: its resolver in the
// system's dynamic store, its files in /etc/resolver (patch 80 gave both our
// own names) and the default routes of patch 86 that are bound to an
// interface. tunservice decides when it may run. Like upstream's, it ends
// with 0 also when something is left.
func (s *System) Cleanup() error {
	program, err := s.program()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	out, err := s.host.Run(ctx, Command{
		Path: program,
		Args: []string{"--cleanup", "--tun=" + TunName, "--socket=" + DaemonSocket},
		Env:  s.environ("TS_NO_LOGS_NO_SUPPORT=true"),
		Dir:  s.dir,
	})
	if err != nil {
		out = bytes.TrimSpace(out)
		return fmt.Errorf("%w: %.300q", err, out[bytes.LastIndexByte(out, '\n')+1:])
	}
	return nil
}

// Start runs tailscaled as root with the group that the block lets out, on
// the tunnel that the block names. Only the owner may then change it through
// LocalAPI (patch 82).
func (s *System) Start(owner string, killSwitch, ssh bool) (p tunservice.Process, err error) {
	launching := false // then Launch says what its error means
	defer func() {
		if err != nil && !launching {
			err = tunservice.NotStarted(err)
		}
	}()
	if err := s.CheckUser(owner); err != nil {
		return p, err
	}
	program, err := s.program()
	if err != nil {
		return p, err
	}
	// Also without the kill switch: it may be turned on later, and the group
	// of a running process does not change.
	if err := s.groupFree(owner); err != nil {
		return p, err
	}
	s.mu.Lock()
	s.owner, s.checked = owner, time.Time{}
	s.mu.Unlock()
	boot, err := s.host.Boot()
	if err != nil {
		return p, err
	}
	home := filepath.Join(s.dir, "users", owner)
	state, logs := filepath.Join(home, "state"), filepath.Join(home, "logs")
	for _, dir := range []string{state, logs} { // tailscaled ignores TS_LOGS_DIR unless it exists
		if err := s.host.MkdirAll(dir, 0o700); err != nil {
			return p, err
		}
	}
	log := filepath.Join(s.dir, "tailscaled.log")
	if err := logfile.Trim(log, logfile.MaxSize); err != nil {
		return p, err
	}
	env := s.environ("TS_LOGS_DIR="+logs, "TS_NO_LOGS_NO_SUPPORT=true",
		// The owner may use LocalAPI like an operator, whatever the profile
		// says, and membership in the group "admin" gives nothing (patch 82).
		"TS_LOCALAPI_OWNER="+owner)
	if !ssh {
		// Tailscale SSH would let whoever controls the tailnet, so the owner,
		// log in here as root. Only an administrator can allow it.
		env = append(env, "TS_DISABLE_SSH_SERVER=1")
	}
	if killSwitch {
		// It asks the service before it uses an exit node (patch 84).
		env = append(env, "TS_EXIT_GUARD=1", "TS_EXIT_GATE="+AdminSocket)
	}
	launching = true
	id, err := s.host.Launch(Command{
		Path: program,
		Args: []string{"--tun=" + TunName, "--port=" + port, "--statedir=" + state, "--socket=" + DaemonSocket},
		Env:  env,
		Dir:  home,
		Log:  log,
		GID:  BlockGID,
	})
	if err != nil {
		return p, err
	}
	id.Boot = boot
	return tunservice.Process{ID: id}, nil
}

// Alive compares the run of the computer too, like on Linux, though macOS
// counts start times from 1970: the clock may have been set back.
func (s *System) Alive(p tunservice.Process) (bool, error) {
	boot, err := s.host.Boot()
	if err != nil || p.Boot != boot {
		return false, err
	}
	return s.host.Alive(p.ID)
}

func (s *System) Stop(p tunservice.Process) error {
	if alive, err := s.Alive(p); err != nil || !alive {
		return err
	}
	return s.host.Stop(p.ID, stopGrace)
}

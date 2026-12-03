// Package tunservice is the system service that runs the one tailscaled with
// TUN. It runs as root, so it does little: it decides who may turn TUN on and
// off, and starts, watches, stops and cleans up tailscaled. It carries no
// traffic and no LocalAPI calls. docs/TUN.md has the design.
//
// Every start of tailscaled and every --cleanup changes rules that all
// Tailscale clients share. So each one comes after a check that no other
// client runs, and if that is not known, nothing is started or cleaned up.
package tunservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

const (
	formatVersion = 1
	maxRestarts   = 5 // in a row, then the owner decides
	stableAfter   = time.Minute
	pollEvery     = time.Second      // is tailscaled alive
	othersEvery   = 30 * time.Second // has another client started
)

// Process is the running tailscaled. Its boot ID is compared too: Linux counts
// start times from the boot, and on macOS the clock may have been set back.
type Process struct{ proc.ID }

// System is what the service needs from the operating system. None of its
// calls may wait forever.
type System interface {
	// CheckUser accepts an ID only in the form that Peer has. It is also the
	// name of a folder.
	CheckUser(id string) error
	// Others describes the other clients that share the system's network
	// settings. own is the PID of our tailscaled, or 0. An error means that
	// it is not known. If all that it finds is certainly our own program,
	// running with TUN though own does not name it, the error is ErrLeftover:
	// right after a crash the old tailscaled may still be ending. What is
	// not certainly ours counts as another client.
	Others(own int) ([]string, error)
	// Leftovers names every running tailscaled with TUN that is certainly
	// our own program (see ErrLeftover), each with its start time, so that
	// Stop ends that process and no later one with its number. What is not
	// certainly ours is left out. An error means that it is not known. Only
	// Reset uses it, see leftover.go.
	Leftovers() ([]Process, error)
	// Account returns the name of the account that has this ID now, or ""
	// if the system lists none. It tells a new user with an old number from
	// the owner.
	Account(id string) (string, error)
	// Block lets traffic out only through our tunnel and from our tailscaled
	// itself, until Unblock, even when all our processes end. With lan the
	// local network stays reachable, but not its DNS. Both touch only our own
	// rules, may be repeated, and Block replaces the other kind at once.
	Block(lan bool) error
	Unblock() error
	// Blocking says what is in the system now. A block that another program
	// has changed is not on.
	Blocking() (on, lan bool, err error)
	// BlockEvents gets a value whenever Blocking may say something new. It
	// may miss changes, and ends with ctx.
	BlockEvents(ctx context.Context) <-chan struct{}
	// Cleanup undoes what an ended tailscaled left in the system.
	Cleanup() error
	// Start starts tailscaled with the state of this owner. After an error no
	// process runs, and NotStarted marks one before the program was started.
	// Without ssh it must not offer Tailscale SSH.
	Start(owner string, killSwitch, ssh bool) (Process, error)
	// Alive returns an error if it is not known.
	Alive(p Process) (bool, error)
	// Stop returns once the process has ended.
	Stop(p Process) error
}

// Peer is who is at the other end of a connection, as the system says it.
type Peer struct {
	ID    string // a UID or SID
	Admin bool   // has an administrator's rights now, not only could get them
	PID   int    // the process that connected, if the system says it
}

// States. Running only means that the process runs. Whether the network
// works, only tailscaled knows.
const (
	StateStopped  = "stopped"
	StateStarting = "starting"
	StateRunning  = "running"
	StateWaiting  = "waiting"  // it ended and will be started again
	StateFailed   = "failed"   // gave up, or it is not known what runs
	StateConflict = "conflict" // see errConflict; "on" or a restart tries again
)

// Status is for every user of the computer. It holds no secrets.
type Status struct {
	State   string `json:"state"`
	Enabled bool   `json:"enabled"` // what the owner wants
	Owner   string `json:"owner,omitempty"`
	// OwnerNote says what is not checked about the owner, see wanted's Name.
	OwnerNote string `json:"owner_note,omitempty"`
	Problem   string `json:"problem,omitempty"`
	Warning   string `json:"warning,omitempty"` // it runs, but may break
	// WarningCode names a part of Warning that a client can do something
	// about, see WarningExitLost. Its meaning never changes.
	WarningCode string `json:"warning_code,omitempty"`
	// SSH: an administrator has allowed Tailscale SSH for TUN, see SSH.
	SSH bool `json:"ssh,omitempty"`

	KillSwitch bool   `json:"kill_switch"`
	OnFailure  string `json:"on_failure"`
	// Block may be on also while TUN runs. If it is on and TUN does not run,
	// nothing gets out: a client must say so and offer "off". A browser
	// cannot open a login page then either.
	Block string `json:"block"`
	// BlockLAN: the block lets the local network through, as the owner chose
	// in tailscaled ("allow LAN access" beside the exit node).
	BlockLAN bool `json:"block_lan,omitempty"`
	// BlockNote says that the block was found missing or could not be checked.
	BlockNote string `json:"block_note,omitempty"`
	// BlockCode says why Block is unknown, if that is one of the known
	// reasons, see BlockOtherProgram. Its meaning never changes.
	BlockCode string `json:"block_code,omitempty"`
	// Limits says what the block of this system cannot do, as codes that
	// never change their meaning; see Limited. They are there from the start
	// of the service, also while TUN is off, so that a client can show them
	// before TUN is turned on. A client shows a code that it does not know as
	// "a limit that this version does not know". Empty: no limit is known.
	Limits []string `json:"limits,omitempty"`
	// BeforeRoutes is the owner's choice, see RouteChoice. It is only there
	// on a system that has it, and only matters with the kill switch.
	BeforeRoutes *bool `json:"before_routes,omitempty"`
	// ControlLookup is the owner's choice, see Looker. It is only there on a
	// system that can do it. True: if nothing else finds the control server
	// while the block is on, the current network's DNS is asked for its name,
	// and that server, and whoever can see its DNS, learn the name and the
	// real address. LookupNote has the time and the result of the owner's
	// last try. Before LookupAfter the next one would be refused; tailscaled
	// reads that in patch 96, so that it does not wait for a refusal.
	ControlLookup *bool  `json:"control_lookup,omitempty"`
	LookupNote    string `json:"lookup_note,omitempty"`
	LookupAfter   string `json:"lookup_after,omitempty"`
	// Hev is TUN via hev, only on a system that can run it, see hev.go.
	Hev *HevStatus `json:"hev,omitempty"`
}

// Codes of Status. A client ignores one that it does not know, and then still
// has the words.
const (
	// WarningExitLost: tailscaled does not know the selected exit node any
	// more, so the block stays until one is selected again, or until "off".
	WarningExitLost = "exit_node_lost"
	// BlockOtherProgram: another program has removed the block, replaced the
	// rules that it needs or put its own first, and the service cannot undo
	// that. Traffic may go directly.
	BlockOtherProgram = "other_program"
)

// RouteChoice is a System that lets the owner turn a protection off: with the
// kill switch, tailscaled's own connections that belong in the tunnel are
// refused until the system was given their route. If they may go out directly
// then, such as DNS over HTTPS, they go around the exit node (patch 93). On
// macOS and Windows patch 88 refuses them whatever this is, so those systems
// do not have it.
type RouteChoice interface {
	// BeforeRoutes is for the next Start, and called before each one.
	BeforeRoutes(allow bool)
}

// Limited is a System whose block has known limits. The list is fixed for a
// system and a version: it describes the kind of block, not its state now.
type Limited interface {
	BlockLimits() []string
}

var (
	// ErrDenied is wrapped by the errors for a user who may not do this.
	ErrDenied = errors.New("not allowed")

	errOwnerGone = fmt.Errorf("%w: the account of the owner of TUN is gone or belongs to someone else now, so an administrator must choose the owner again", ErrDenied)

	// ErrLeftover is for System's Others.
	ErrLeftover = errors.New("our own tailscaled still runs")

	// ErrOtherProgram is wrapped by the errors of System's Block and Blocking
	// if another program opens what the block should close, see
	// BlockOtherProgram. It stands in the middle of their sentence.
	ErrOtherProgram = errors.New("another program")

	errClosed   = errors.New("the TUN service is ending")
	errConflict = errors.New("TUN cannot be used now")
	errUnknown  = errors.New("the state of tailscaled is not known")
)

// wanted is state.json.
type wanted struct {
	Version int    `json:"version"`
	Owner   string `json:"owner,omitempty"`
	// Name is the owner's account when they became the owner, see System's
	// Account. Lost is set once it was seen to be another one or gone: Linux
	// gives the number of a deleted user to the next new one, who must get
	// neither TUN nor the old owner's node. It stays set if the name comes
	// back.
	Name    string `json:"name,omitempty"`
	Lost    bool   `json:"lost,omitempty"`
	Enabled bool   `json:"enabled"`
	// SSH is the administrator's, not the owner's, and stays with a new owner.
	SSH bool `json:"ssh,omitempty"`
	// These are always saved. If they are missing or have other values, they
	// count as on and as "block".
	KillSwitch flag   `json:"kill_switch"`
	OnFailure  string `json:"on_failure"`
	// BeforeRoutes is false unless the owner chose it, see RouteChoice.
	BeforeRoutes bool `json:"before_routes,omitempty"`
	// ControlLookup is false unless the owner chose it, see Looker.
	ControlLookup bool `json:"control_lookup,omitempty"`
}

// beforeRoutes is what tailscaled gets. Without the kill switch it is nothing,
// so a change then restarts nothing.
func (w wanted) beforeRoutes() bool { return bool(w.KillSwitch) && w.BeforeRoutes }

// sameOwner: a number alone may now be another user's.
func (w wanted) sameOwner(o wanted) bool { return w.Owner == o.Owner && w.Name == o.Name }

// started is run.json. It exists from just before tailscaled starts until a
// cleanup after its end has worked. Without a PID it is not known whether it
// was started. If it was, Others finds it.
type started struct {
	Owner      string `json:"owner"`
	KillSwitch bool   `json:"kill_switch"`
	SSH        bool   `json:"ssh,omitempty"`

	BeforeRoutes bool `json:"before_routes,omitempty"`
	// NotStarted is why the program was not started, if certainly none has
	// run since the last cleanup, see traces.go. Without it one may have.
	NotStarted string `json:"not_started,omitempty"`
	Process
}

func (r *started) valid() bool {
	return r.Owner != "" && r.PID >= 0 && (r.PID == 0) == (r.Started == "")
}

type Service struct {
	dir  string
	sys  System
	logf func(format string, a ...any)
	lock *os.File

	op     sync.Mutex // one operation at a time; guards the five below
	want   wanted
	broken error // why want could not be read
	closed bool
	cancel context.CancelFunc
	done   chan struct{} // nil if run was not started
	unkeep context.CancelFunc
	kept   chan struct{} // nil if keep was not started

	// doubted is for run, and while run does not run it needs op; see doubt.
	doubted bool

	// bmu guards the block: the four below, the calls of Block and Unblock
	// and the block in status. Nothing slow happens under it, and of the
	// other locks only mu is taken.
	bmu     sync.Mutex
	exit    exits
	saved   exits   // what exit.json says; empty if it is not there or cannot be read
	speaker Process // the tailscaled that may call ExitNode
	spoken  wanted
	repairs int
	// retry: the block is unknown because asked could not be set up or taken
	// away, and keep tries again, also when run has given up.
	retry bool
	asked int
	// The lookup of lookup.go: not nil while one runs, and when the next may
	// begin. They also need bmu.
	lookupStop context.CancelFunc
	lookupNext time.Time

	mu     sync.Mutex
	status Status
	shown  wanted // what status was made from

	// TUN via hev, see hev.go. hevWant needs op; the other two are like
	// cancel and done.
	hevWant   hevWanted
	hevCancel context.CancelFunc
	hevDone   chan struct{}

	guests guests     // see server.go
	turn   sync.Mutex // before op, only for requests of those who are not administrators
}

func newService(dir string, sys System, logf func(string, ...any)) *Service {
	s := &Service{dir: dir, sys: sys, logf: logf}
	s.status.Block = BlockUnknown // the last service may have set it up
	if l, ok := sys.(Limited); ok {
		s.status.Limits = l.BlockLimits()
	}
	return s
}

// Open takes the folder, which only root may open, and does what the owner
// wanted last. If that cannot be read, it starts and stops nothing, but it
// blocks: the kill switch may have been on.
func Open(dir string, sys System, logf func(string, ...any)) (*Service, error) {
	l, err := lock.Take(filepath.Join(dir, "lock"))
	if err != nil {
		return nil, err
	}
	s := newService(dir, sys, logf)
	s.lock = l
	s.op.Lock()
	defer s.op.Unlock()
	s.broken = s.load()
	s.loadExit()
	s.showWant()
	if _, ok := sys.(Looker); ok {
		s.bmu.Lock()
		s.lookupWait(time.Now()) // only for the status: each lookup checks it again
		s.bmu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.unkeep, s.kept = cancel, make(chan struct{})
	go func() {
		defer close(s.kept)
		defer s.catch("the watch of the block")
		s.keep(ctx)
	}()
	if s.broken != nil {
		s.bmu.Lock()
		err := s.setBlock(levelAll)
		s.bmu.Unlock()
		s.set(StateFailed, join(s.broken, err).Error())
	} else if s.want.Lost || s.gone() == errOwnerGone {
		s.loseLocked()
	} else if s.want.Enabled {
		s.startLocked()
	} else if s.hevWantedOnDisk() {
		// The block belongs to TUN via hev now (on Windows they share the
		// filters), so the native side takes nothing away; hev-on refused
		// while native TUN had anything to clean up.
		s.set(StateStopped, "")
	} else if err := s.offLocked(); err != nil { // a stop may not have finished
		logf("%v", err) // the status has it too
	}
	s.openHev()
	return s, nil
}

// load takes only a missing file for an empty one.
func (s *Service) load() error {
	path := s.wantFile()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		s.want = wanted{Version: formatVersion, OnFailure: OnFailureBlock}
		return nil
	}
	w := wanted{KillSwitch: true} // if the file does not say it
	s.want = w
	if err == nil {
		err = json.Unmarshal(b, &w)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if w.Version != formatVersion {
		return fmt.Errorf("%s has format %d, this version reads %d", path, w.Version, formatVersion)
	}
	if w.Owner != "" {
		err = s.sys.CheckUser(w.Owner)
	} else if w.Enabled {
		err = errors.New("TUN is on but has no owner")
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	s.want = w
	return nil
}

func (s *Service) wantFile() string { return filepath.Join(s.dir, "state.json") }
func (s *Service) runFile() string  { return filepath.Join(s.dir, "run.json") }

// record saves what is wanted before anything is done. It needs op.
func (s *Service) record(w wanted) error {
	if w == s.want {
		return nil
	}
	if err := writeJSON(s.wantFile(), w); err != nil {
		return err
	}
	s.want = w
	s.showWant()
	return nil
}

func (s *Service) showWant() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.shown.sameOwner(s.want) {
		s.status.LookupNote = ""
	}
	s.shown = s.want
	s.status.Owner, s.status.Enabled = s.want.Owner, s.want.Enabled
	s.status.KillSwitch, s.status.OnFailure = bool(s.want.KillSwitch), OnFailureBlock
	if s.want.OnFailure == OnFailureDirect {
		s.status.OnFailure = OnFailureDirect
	}
	if _, ok := s.sys.(RouteChoice); ok {
		allow := s.want.BeforeRoutes
		s.status.BeforeRoutes = &allow // a new one: the old one may be in use
	}
	if _, ok := s.sys.(Looker); ok {
		allow := s.want.ControlLookup
		s.status.ControlLookup = &allow
	}
	s.status.SSH, s.status.OwnerNote = s.want.SSH, ""
	if s.want.Owner != "" && s.want.Name == "" {
		s.status.OwnerNote = "this computer's own list of users does not have the owner's account, so it would not be noticed if the owner's number were given to another user"
	}
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return account.WriteFile(path, b)
}

// join keeps the errors on one line. Nil ones are left out.
func join(a, b error) error {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return fmt.Errorf("%w; %w", a, b)
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) set(state, problem string) {
	s.mu.Lock()
	changed := s.status.State != state || s.status.Problem != problem
	s.status.State, s.status.Problem = state, problem
	s.status.Warning, s.status.WarningCode = "", ""
	s.mu.Unlock()
	if changed {
		s.logf("%s %s", state, problem)
	}
}

func (s *Service) warn(text, code string) {
	s.mu.Lock()
	changed := s.status.Warning != text
	s.status.Warning, s.status.WarningCode = text, code
	s.mu.Unlock()
	if changed && text != "" {
		s.logf("warning: %s", text)
	}
}

// allowed needs op, so that the owner cannot change before the action.
func (s *Service) allowed(p Peer) error {
	switch {
	case s.closed:
		return errClosed
	case s.broken != nil:
		return fmt.Errorf("%w: an administrator must choose the owner again, the settings cannot be read: %w", ErrDenied, s.broken)
	case s.want.Owner == "":
		return fmt.Errorf("%w: TUN has no owner yet, an administrator must choose one", ErrDenied)
	case p.ID != s.want.Owner:
		return fmt.Errorf("%w: TUN belongs to user %s, only an administrator can hand it over", ErrDenied, s.want.Owner)
	case s.want.Lost:
		return errOwnerGone
	}
	err := s.gone()
	if err == errOwnerGone {
		s.loseLocked()
	}
	return err
}

// gone returns errOwnerGone if the owner's number belongs to another account
// now, or to none. It needs op.
func (s *Service) gone() error {
	if s.want.Owner == "" || s.want.Name == "" {
		return nil
	}
	name, err := s.sys.Account(s.want.Owner)
	if err != nil {
		return fmt.Errorf("%w: it cannot be checked that user %s is still the owner of TUN: %w", ErrDenied, s.want.Owner, err)
	}
	if name != s.want.Name {
		return errOwnerGone
	}
	return nil
}

// loseLocked ends TUN for an owner who is gone. The block stays as it is.
// Only "take" and Reset go on from here.
func (s *Service) loseLocked() {
	w := s.want
	w.Lost = true
	if err := s.record(w); err != nil {
		s.logf("%v", err)
		s.want = w
	}
	err := s.guard(s.want) // a new service does not know yet what is there
	err = join(err, s.stopLocked(!s.want.Enabled || s.want.mayTidy()))
	if s.hevWant.Enabled {
		err = join(err, s.stopHevLocked(false)) // its guard stays
	}
	s.set(StateFailed, join(errOwnerGone, err).Error())
}

// lost is for run, which cannot wait for op.
func (s *Service) lost(w wanted) {
	s.op.Lock()
	defer s.op.Unlock()
	if !s.closed && s.want.Owner == w.Owner && !s.want.Lost {
		s.loseLocked()
	}
}

// On returns once the wish is saved. Status says how the start goes.
func (s *Service) On(p Peer) error {
	s.op.Lock()
	defer s.op.Unlock()
	if err := s.allowed(p); err != nil {
		return err
	}
	if s.hevWant.Enabled {
		return errors.New("TUN via hev is on: turn it off before native TUN")
	}
	if r, err := s.readHevRun(); err != nil || r != nil {
		return join(errors.New("TUN via hev has not finished taking its routes and its guard away: turn it off again first"), err)
	}
	w := s.want
	w.Enabled = true
	if err := s.record(w); err != nil {
		return err
	}
	s.startLocked()
	return nil
}

// Off returns once tailscaled has ended and its traces are cleaned up. It is
// also how a client allows direct traffic: the block ends with TUN. The next
// "on" has the same kill switch again.
func (s *Service) Off(p Peer) error {
	s.op.Lock()
	defer s.op.Unlock()
	if err := s.allowed(p); err != nil {
		return err
	}
	w := s.want
	w.Enabled = false
	// The owner must always get out, also with a full disk. So this is the
	// one wish that is done even if it cannot be saved. A failure never does
	// what "off" does: it keeps the block.
	saved := s.record(w)
	if saved != nil {
		s.want = w // for this service, until it ends
		s.showWant()
		saved = fmt.Errorf("TUN is off now and its block is lifted, but that could not be saved, so both may come back when the service or the computer starts again: %w", saved)
	}
	// "off" ends TUN via hev too: a user's stop is final, whatever mode.
	herr := s.hevOffLocked()
	err := join(herr, s.offLocked())
	if ferr := s.forgetExit(); ferr != nil {
		// Then the next "on" may block more than it needs to.
		s.logf("%v", ferr)
	}
	return join(saved, err)
}

// SSHWarning is what a client must show before it asks for SSH.
const SSHWarning = "With Tailscale SSH, whoever controls the tailnet that TUN is logged in to can log in to this computer as any of its users, also as root. The owner of TUN chooses that tailnet."

// SSH lets tailscaled offer Tailscale SSH, or not. Only an administrator may
// change it, since it can give the owner of TUN an administrator's rights:
// see SSHWarning. It is off unless it was turned on, and a running tailscaled
// is started again.
func (s *Service) SSH(p Peer, on bool) error {
	s.op.Lock()
	defer s.op.Unlock()
	if s.closed {
		return errClosed
	}
	if !p.Admin {
		return fmt.Errorf("%w: only an administrator can allow Tailscale SSH for TUN", ErrDenied)
	}
	if s.broken != nil {
		return fmt.Errorf("%w: an administrator must choose the owner first, the settings cannot be read: %w", ErrDenied, s.broken)
	}
	w := s.want
	w.SSH = on
	if w == s.want {
		return nil
	}
	if err := s.record(w); err != nil {
		return err
	}
	s.logf("administrator %s turned Tailscale SSH %s", p.ID, map[bool]string{true: "on", false: "off"}[on])
	if s.done == nil {
		return nil
	}
	select {
	case <-s.done: // it had given up; only "on" starts it again
		return nil
	default:
	}
	s.leaveLocked()
	s.startLocked() // finds tailscaled and starts it again with the new setting
	return nil
}

// Take makes user the owner. Even an administrator must do it before any other
// change. It turns TUN off. The new owner never gets the old one's node, since
// each has a state folder of their own, and starts with the default settings.
func (s *Service) Take(p Peer, user string) error {
	s.op.Lock()
	defer s.op.Unlock()
	if s.closed {
		return errClosed
	}
	if !p.Admin {
		return fmt.Errorf("%w: only an administrator can choose the owner of TUN", ErrDenied)
	}
	if err := s.sys.CheckUser(user); err != nil {
		return err
	}
	name, err := s.sys.Account(user)
	if err != nil {
		return err
	}
	if user == s.want.Owner && name == s.want.Name && !s.want.Lost {
		// Native TUN stays as it is, as before, but "take" always ends TUN
		// via hev, also for the same owner (PC run 8b): an administrator's
		// way to end it for whoever turned it on.
		return s.takeEndsHevLocked()
	}
	if name == "" {
		s.logf("the system lists no user %s, so it will not be noticed if this number gets another user", user)
	}
	ssh := s.broken == nil && s.want.SSH
	if err := s.record(wanted{Version: formatVersion, Owner: user, Name: name, OnFailure: OnFailureBlock, SSH: ssh}); err != nil {
		return err
	}
	s.broken = nil
	s.logf("administrator %s made %s the owner", p.ID, user)
	return join(s.hevOffLocked(), s.offLocked())
}

// takeEndsHevLocked is the part of "take" for TUN via hev when the owner
// stays. It needs op.
func (s *Service) takeEndsHevLocked() error {
	if s.hevSys() == nil {
		return nil
	}
	if r, err := s.readHevRun(); !s.hevWant.Enabled && err == nil && r == nil {
		return nil // nothing of it is there: "take" again changes nothing
	}
	err := s.hevOffLocked()
	if err == nil && !s.want.Enabled {
		err = s.offLocked() // as HevOff: the native block's state is known again
	}
	return err
}

// Close stops tailscaled. It keeps what the owner wants for the next start,
// and the block: an update must not open a way around the exit node.
func (s *Service) Close() error {
	s.op.Lock()
	defer s.op.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	s.leaveLocked()
	// hev runs on and its guard stays; the next service finds it.
	s.leaveHevLocked()
	if s.kept != nil {
		s.unkeep()
		<-s.kept
	}
	// What tailscaled said last stays true: it ends now, or it cannot use an
	// exit node without a service that answers.
	var err error
	if s.broken == nil && s.want.Enabled {
		err = s.guard(s.want)
	}
	// Nobody asked for direct access here, so see mayTidy.
	err = join(err, s.stopLocked(s.broken == nil && (!s.want.Enabled || s.want.mayTidy())))
	s.lock.Close()
	return err
}

func (s *Service) startLocked() {
	if s.done != nil {
		select {
		case <-s.done: // it had given up, or found another client
			s.cancel()
		default:
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	s.set(StateStarting, "")
	go func(done chan struct{}, w wanted) {
		defer close(done)
		defer s.catch("the start of tailscaled")
		s.run(ctx, w)
	}(s.done, s.want)
}

// leaveLocked ends run but lets tailscaled run.
func (s *Service) leaveLocked() {
	if s.done != nil {
		s.cancel()
		<-s.done
		s.done = nil
	}
}

// stopLocked does not change the block. Without tidy, run.json stays for a
// later cleanup.
func (s *Service) stopLocked(tidy bool) error {
	s.leaveLocked()
	r, alive, err := s.find()
	if err == nil && alive {
		err = s.end(r.Process)
	}
	if err != nil {
		err = fmt.Errorf("could not stop tailscaled: %w", err)
		s.set(StateFailed, err.Error())
		return err
	}
	if tidy {
		if err := s.tidy(); err != nil {
			err = untidy(notTidy, err)
			s.set(StateStopped, err.Error())
			return err
		}
	}
	s.set(StateStopped, "")
	return nil
}

const notTidy = "tailscaled is stopped, but its traces in the system may remain, so direct access may not work"

// read returns run.json, or nil without one.
func (s *Service) read() (*started, error) {
	b, err := os.ReadFile(s.runFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	r := new(started)
	if err == nil {
		err = json.Unmarshal(b, r)
	}
	if err == nil && !r.valid() {
		err = errors.New("it makes no sense")
	}
	return r, err
}

// find returns run.json, or nil without one, and whether its process runs.
func (s *Service) find() (r *started, alive bool, err error) {
	r, err = s.read()
	if err == nil && r != nil && r.PID != 0 {
		alive, err = s.sys.Alive(r.Process)
	}
	if err != nil {
		return nil, false, fmt.Errorf("%w: %s: %w", errUnknown, s.runFile(), err)
	}
	return r, alive, nil
}

// check must come right before everything that changes shared rules. Our own
// tailscaled must not run then. One that run.json does not know is found here.
func (s *Service) check() (err error) {
	defer func() {
		if err != nil {
			s.doubt()
		}
	}()
	others, err := s.sys.Others(0)
	if errors.Is(err, ErrLeftover) {
		// Not a conflict, which only "on" ends: run tries again, and gives
		// up with this reason if it stays.
		return fmt.Errorf("a tailscaled of ours from an earlier start has not ended yet, and it is not stopped because it is not known what it does: %w", err)
	}
	if err != nil {
		return fmt.Errorf("%w: it is not known whether another Tailscale client runs: %w", errConflict, err)
	}
	if len(others) > 0 {
		return fmt.Errorf("%w: another Tailscale client runs: %s", errConflict, strings.Join(others, ", "))
	}
	return nil
}

// tidy cleans up after an ended tailscaled, also after a normal end: it is not
// known whether that one could undo everything. tailscaled must certainly not
// run, and it may only be called if mayTidy or if the user or an administrator
// has chosen direct access.
func (s *Service) tidy() error {
	r, alive, err := s.find()
	if err != nil || r == nil {
		return err
	}
	if alive {
		return fmt.Errorf("%w: process %d still runs", errUnknown, r.PID)
	}
	if err := s.check(); err != nil {
		return err
	}
	if err := s.cleanup(); err != nil {
		return s.cleanupFailed(r, err)
	}
	if err := os.Remove(s.runFile()); err != nil {
		return err
	}
	s.doubted = false
	return nil
}

func (s *Service) run(ctx context.Context, w wanted) {
	failures, first := 0, ""
	for {
		began := time.Now()
		err := s.once(ctx, w)
		if ctx.Err() != nil {
			return // the one who cancelled it goes on from here
		}
		if time.Since(began) > stableAfter {
			failures, first = 0, ""
		}
		why := withFirst(first, err.Error())
		if first == "" {
			first = why
		}
		switch {
		case errors.Is(err, errConflict):
			// Never start by itself when the other client ends: it may only
			// be restarting, and then the two would break each other.
			s.set(StateConflict, err.Error())
			return
		case errors.Is(err, errOwnerGone):
			s.set(StateFailed, err.Error())
			go func() {
				defer s.catch("the end of a lost owner")
				s.lost(w)
			}()
			return
		case errors.Is(err, errUnknown):
			s.set(StateFailed, why)
			return
		}
		failures++
		if failures > maxRestarts {
			s.set(StateFailed, fmt.Sprintf("gave up after %d attempts: %s", failures, why))
			return
		}
		s.set(StateWaiting, why)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second << (failures - 1)):
		}
	}
}

// once starts or finds tailscaled and returns after its end and the cleanup.
// The block comes before everything that can fail.
func (s *Service) once(ctx context.Context, w wanted) error {
	if !w.KillSwitch {
		// This tailscaled does not ask before it uses an exit node, so
		// what an earlier one said is not true any more.
		if err := s.forgetExit(); err != nil {
			return err
		}
	}
	gerr := s.guard(w)
	r, alive, err := s.find()
	if err != nil {
		return join(err, gerr)
	}
	// If not, a handover or a change of the settings did not finish.
	same := alive && r.Owner == w.Owner && r.KillSwitch == bool(w.KillSwitch) && r.SSH == w.SSH &&
		r.BeforeRoutes == w.beforeRoutes()
	if !same {
		if gerr != nil {
			return gerr // without the block nothing is stopped or started
		}
		if alive {
			if err := s.end(r.Process); err != nil {
				return fmt.Errorf("%w: could not stop the old tailscaled: %w", errUnknown, err)
			}
		}
		p, err := s.launch(ctx, w)
		if err != nil {
			return err
		}
		r = &started{Owner: w.Owner, KillSwitch: bool(w.KillSwitch), SSH: w.SSH, Process: p}
	}
	s.speak(r.Process, w)
	s.set(StateRunning, "")
	err = s.watch(ctx, r.Process, w)
	s.speak(Process{}, wanted{})
	if ctx.Err() != nil {
		return err
	}
	if errors.Is(err, errOwnerGone) {
		if serr := s.end(r.Process); serr != nil {
			err = fmt.Errorf("%w; could not stop tailscaled: %w", err, serr)
		}
		return err
	}
	gerr = s.guard(w) // also before the cleanup
	if err != nil {
		return join(err, gerr)
	}
	err = join(errors.New("tailscaled ended"), gerr)
	if w.mayTidy() {
		err = join(err, s.tidy())
	}
	return err
}

func (s *Service) launch(ctx context.Context, w wanted) (p Process, err error) {
	if w.mayTidy() {
		if err := s.tidy(); err != nil {
			return p, err
		}
	}
	// Also after the cleanup, which takes time: a start changes the same
	// rules.
	if err := s.check(); err != nil {
		return p, err
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	clean := s.clean()
	r := started{Owner: w.Owner, KillSwitch: bool(w.KillSwitch), SSH: w.SSH, BeforeRoutes: w.beforeRoutes()}
	if err := writeJSON(s.runFile(), r); err != nil {
		return p, err
	}
	if c, ok := s.sys.(RouteChoice); ok {
		c.BeforeRoutes(r.BeforeRoutes)
	}
	if p, err = s.sys.Start(r.Owner, r.KillSwitch, r.SSH); err != nil {
		if clean && IsNotStarted(err) {
			r.NotStarted = err.Error()
			if werr := writeJSON(s.runFile(), r); werr != nil {
				s.logf("%v", werr) // then one may have run
			}
		}
		return p, err
	}
	s.speak(p, w) // it may call ExitNode at once
	r.Process = p
	if err := writeJSON(s.runFile(), r); err != nil {
		s.speak(Process{}, wanted{})
		if serr := s.end(p); serr != nil {
			err = fmt.Errorf("%w: %w; process %d: %w", errUnknown, err, p.PID, serr)
		}
		return p, err
	}
	return p, nil
}

// watch returns nil when the process has ended. Another client that starts
// later breaks ours, but stopping ours would not help it, so this only warns.
func (s *Service) watch(ctx context.Context, p Process, w wanted) error {
	var checked time.Time
	var clients error
	for {
		alive, err := s.sys.Alive(p)
		if err != nil {
			return fmt.Errorf("%w: process %d: %w", errUnknown, p.PID, err)
		}
		if !alive {
			return nil
		}
		if checked.IsZero() || time.Since(checked) >= othersEvery {
			checked, clients = time.Now(), nil
			others, err := s.sys.Others(p.PID)
			if err != nil {
				clients = fmt.Errorf("it is not known whether another Tailscale client runs: %w", err)
			} else if len(others) > 0 {
				clients = fmt.Errorf("another Tailscale client runs, and the two can break each other: %s", strings.Join(others, ", "))
			}
		}
		if w.Name != "" {
			if name, err := s.sys.Account(w.Owner); err == nil && name != w.Name {
				return errOwnerGone
			}
		}
		warning, code := "", ""
		err = join(join(s.guard(w), s.exitLost(w)), clients) // it tries again after a failure
		if err != nil {
			warning = err.Error()
		}
		if errors.Is(err, errExitLost) {
			code = WarningExitLost
		}
		s.warn(warning, code)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollEvery):
		}
	}
}

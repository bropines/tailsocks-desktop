package tunservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TUN via hev: hev-socks5-tunnel, started by this service as root, sends what
// enters its tunnel to one account's SOCKS5 port on 127.0.0.1. The account's
// tailscaled stays the layer's proxy without rights. It is a mode of its own
// beside the native one (the tailscaled with TUN above); only one of them may
// be on. docs/TUN.md, "TUN через hev", has the design.
//
// What it promises while it is wanted, also when hev, the account's SOCKS5
// or this service ends: traffic that is not loopback leaves only through
// the tunnel or from a socket that is bound to a physical interface, which is
// how tailscaled keeps its own connections out of the tunnel. The guard of
// HevSystem does that. Only "hev-off", "off", "take" and Reset take it away.

// HevSystem is what a System that can run hev also has, see HevHost.
type HevSystem interface {
	// Plan is the same for every call.
	Plan() hev.Plan
	// Exec runs a step's command. The error has the program's own words.
	Exec(c hev.Cmd) error
	// Guard sets up what is not a command of the plan, such as pf or WFP,
	// for this owner. It may be repeated. The plan's guard steps are the
	// service's: Guard never does them, so that each runs once (VM run
	// 03.12: Linux did them in Guard and the service again, and the second
	// "File exists" failed the guard). Guarding says whether all of the
	// guard, the steps too, is there now.
	Guard(g HevGuard) error
	Unguard() error
	Guarding(g HevGuard) (bool, error)
	// Dynamic returns the steps that follow the system now, such as one for
	// each interface on Linux; nil where there are none.
	Dynamic() ([]hev.Step, error)
	// Start writes the configuration into the service's folder and starts
	// hev. After an error no hev runs.
	Start(c hev.Config) (Process, error)
	Alive(p Process) (bool, error)
	Stop(p Process) error
	// Link reports whether the tunnel's interface is there.
	Link() (bool, error)
	// Config fills in what the system decides, such as the tunnel's name.
	Config(c hev.Config) hev.Config
}

// HevLinker is a HevSystem whose guard must know the tunnel once it is there,
// such as WFP's filters for the adapter on Windows. Linked may be repeated.
type HevLinker interface {
	Linked() error
}

// HevChecker is a HevSystem whose guard needs something of the request that
// can be refused before anything changes, such as the folder of the
// account's tailscaled.exe on Windows. "hev-on" asks it first, so that a
// request whose guard could not be set up is refused with the reason and
// never leaves the owner with TUN via hev "on" but no guard.
type HevChecker interface {
	CheckGuard(g HevGuard) error
}

// HevAdopter is a HevSystem whose Dynamic must know which of the recorded
// steps are its own, such as the scoped default routes of macOS, which it
// tells apart from the system's. watchHev gives it the recorded dynamic steps.
type HevAdopter interface {
	Adopt(steps []hev.Step)
}

// HevHost is a System that can also run hev.
type HevHost interface {
	Hev() HevSystem
}

// HevGuard is what Guard needs to know.
type HevGuard struct {
	Owner string `json:"owner"`
	// LAN lets the owner's programs reach the local network directly where
	// the system has a route for it outside the tunnel (macOS, Windows).
	LAN bool `json:"lan,omitempty"`
	// Tailscaled is the full path of the account's tailscaled, for Windows,
	// whose block lets out only that program past the tunnel.
	Tailscaled string `json:"tailscaled,omitempty"`
}

// HevRequest is what the owner sends with "hev-on".
type HevRequest struct {
	Account string `json:"account"`
	Name    string `json:"name,omitempty"`
	Port    int    `json:"port"`
	// The proxy's name and password, if it has them. They are kept in a
	// file that only root can read, so that hev starts again after a crash
	// or a restart of the computer without the app.
	User       string `json:"user,omitempty"`
	Password   string `json:"password,omitempty"`
	LAN        bool   `json:"lan,omitempty"`
	Tailscaled string `json:"tailscaled,omitempty"`
}

// HevStatus is part of Status on a system that can run hev. It holds no
// password. Guard is on, off or unknown, like Block.
type HevStatus = protocol.TUNHev

// hevWanted is hev.json.
type hevWanted struct {
	Version int        `json:"version"`
	Owner   string     `json:"owner,omitempty"` // whose wish it is
	Enabled bool       `json:"enabled"`
	Request HevRequest `json:"request,omitzero"`
}

// hevRun is hevrun.json. It exists from the first change of the system until
// everything is undone. Steps are recorded before they are done.
type hevRun struct {
	Guard   HevGuard   `json:"guard"`
	Guarded bool       `json:"guarded,omitempty"` // Guard may have been called
	Steps   []hev.Step `json:"steps,omitempty"`
	Hev     Process    `json:"hev,omitzero"`
	// Config is what hev was started with, without the password.
	Port int `json:"port,omitempty"`
}

const (
	hevLinkWait   = 10 * time.Second
	hevCheckEvery = 5 * time.Second
	// hevWarnKeep is how long a repair of the guard stays in the status, so
	// that a client that asks every few seconds sees it.
	hevWarnKeep = 30 * time.Second
)

var errHevNative = errors.New("native TUN is on: turn it off before TUN via hev")

func (s *Service) hevFile() string    { return filepath.Join(s.dir, "hev.json") }
func (s *Service) hevRunFile() string { return filepath.Join(s.dir, "hevrun.json") }

// hevSys is nil on a system without hev.
func (s *Service) hevSys() HevSystem {
	if h, ok := s.sys.(HevHost); ok {
		return h.Hev()
	}
	return nil
}

func (s *Service) loadHev() error {
	b, err := os.ReadFile(s.hevFile())
	if errors.Is(err, fs.ErrNotExist) {
		s.hevWant = hevWanted{Version: formatVersion}
		return nil
	}
	var w hevWanted
	if err == nil {
		err = json.Unmarshal(b, &w)
	}
	if err == nil && w.Version != formatVersion {
		err = fmt.Errorf("format %d, this version reads %d", w.Version, formatVersion)
	}
	if err != nil {
		// Unknown is not "off": the guard stays, and nothing starts.
		s.hevWant = hevWanted{Version: formatVersion, Enabled: true}
		return fmt.Errorf("%s: %w", s.hevFile(), err)
	}
	s.hevWant = w
	return nil
}

func (s *Service) readHevRun() (*hevRun, error) {
	b, err := os.ReadFile(s.hevRunFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	r := new(hevRun)
	if err == nil {
		err = json.Unmarshal(b, r)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errUnknown, s.hevRunFile(), err)
	}
	return r, nil
}

func (s *Service) showHev() {
	if s.hevSys() == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.status.Hev
	if h == nil {
		h = &HevStatus{State: StateStopped, Guard: BlockUnknown}
	} else {
		c := *h
		h = &c
	}
	r := s.hevWant.Request
	h.Enabled, h.Account, h.Name, h.Port, h.LAN = s.hevWant.Enabled, r.Account, r.Name, r.Port, r.LAN
	s.status.Hev = h
}

func (s *Service) setHev(state, problem, warning string) {
	s.mu.Lock()
	var changed bool
	if s.status.Hev != nil {
		h := *s.status.Hev
		changed = h.State != state || h.Problem != problem || h.Warning != warning
		h.State, h.Problem, h.Warning = state, problem, warning
		s.status.Hev = &h
	}
	s.mu.Unlock()
	if changed {
		s.logf("hev: %s %s %s", state, problem, warning)
	}
}

func (s *Service) setHevGuard(g string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.Hev != nil {
		h := *s.status.Hev
		h.Guard = g
		s.status.Hev = &h
	}
}

// recordHev saves the wish first. It needs op.
func (s *Service) recordHev(w hevWanted) error {
	if err := writeJSON(s.hevFile(), w); err != nil {
		return err
	}
	s.hevWant = w
	s.showHev()
	return nil
}

// openHev does what the owner wanted last. It needs op.
func (s *Service) openHev() {
	if s.hevSys() == nil {
		return
	}
	err := s.loadHev()
	s.showHev()
	switch {
	case err != nil:
		gerr := s.hevGuardFromRun()
		s.setHev(StateFailed, join(err, gerr).Error(), "")
	case s.hevWant.Enabled && s.hevWant.Owner == s.want.Owner && !s.want.Lost && s.broken == nil:
		s.startHevLocked()
	case s.hevWant.Enabled:
		// Another owner, or the owner is gone: stop, but keep the guard.
		s.stopHevLocked(false)
		s.setHev(StateFailed, "the owner of TUN has changed or is gone, so TUN via hev does not start; its guard stays until \"off\"", "")
	default:
		if err := s.stopHevLocked(true); err != nil {
			s.logf("hev: %v", err)
		}
	}
}

// hevGuardFromRun keeps what hevrun.json says was guarded, also after a
// restart of the computer, which forgot the routes.
func (s *Service) hevGuardFromRun() error {
	r, err := s.readHevRun()
	if err != nil || r == nil || !r.Guarded {
		return err
	}
	if err := s.applyGuard(r, r.Guard); err != nil {
		s.setHevGuard(BlockUnknown)
		return err
	}
	s.setHevGuard(BlockOn)
	return nil
}

// HevOn turns TUN via hev on for one account. It returns once the wish is
// saved; the status says how the start goes.
func (s *Service) HevOn(p Peer, r HevRequest) error {
	s.op.Lock()
	defer s.op.Unlock()
	h := s.hevSys()
	if h == nil {
		return errors.New("this system has no TUN via hev")
	}
	if err := s.allowed(p); err != nil {
		return err
	}
	if s.want.Enabled {
		return errHevNative
	}
	if run, err := s.read(); err != nil || run != nil {
		return join(errors.New("native TUN has not finished its cleanup: turn it off again first"), err)
	}
	if r.Account == "" {
		return errors.New("which account TUN via hev is for is missing")
	}
	if err := h.Config(hevConfig(r)).Validate(); err != nil {
		return err
	}
	w := hevWanted{Version: formatVersion, Owner: s.want.Owner, Enabled: true, Request: r}
	if c, ok := h.(HevChecker); ok {
		if err := c.CheckGuard(s.hevGuard(w)); err != nil {
			return fmt.Errorf("TUN via hev was not turned on, nothing changed: %w", err)
		}
	}
	if w == s.hevWant {
		s.startHevLocked() // after it gave up, "on" tries again
		return nil
	}
	if err := s.recordHev(w); err != nil {
		return err
	}
	s.stopHevLocked(false) // another account or setting: hev starts again, the guard stays
	s.startHevLocked()
	return nil
}

func hevConfig(r HevRequest) hev.Config {
	return hev.Config{Port: r.Port, User: r.User, Password: r.Password}
}

// HevOff is final: hev ends, routes, DNS and the guard are taken away, also if
// that cannot be saved.
func (s *Service) HevOff(p Peer) error {
	s.op.Lock()
	defer s.op.Unlock()
	if s.hevSys() == nil {
		return errors.New("this system has no TUN via hev")
	}
	if err := s.allowed(p); err != nil {
		return err
	}
	err := s.hevOffLocked()
	if err == nil && !s.want.Enabled {
		// While TUN via hev was wanted, a new service left the native block
		// alone and its status "unknown" (Open); now it is the native side's
		// again. mac-tun, 02.12: "block: unknown" stayed after hev-off.
		err = s.offLocked()
	}
	return err
}

// hevOffLocked needs op. "off" and "take" use it too.
func (s *Service) hevOffLocked() error {
	if s.hevSys() == nil {
		return nil
	}
	w := s.hevWant
	w.Enabled = false
	saved := s.recordHev(w)
	if saved != nil {
		s.hevWant = w
		s.showHev()
		saved = fmt.Errorf("TUN via hev is off now, but that could not be saved, so it may come back when the service starts again: %w", saved)
	}
	return join(saved, s.stopHevLocked(true))
}

func (s *Service) startHevLocked() {
	if s.hevDone != nil {
		select {
		case <-s.hevDone:
			s.hevCancel()
		default:
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.hevCancel, s.hevDone = cancel, make(chan struct{})
	s.setHev(StateStarting, "", "")
	go func(done chan struct{}, w hevWanted) {
		defer close(done)
		defer s.catch("TUN via hev")
		s.runHev(ctx, w)
	}(s.hevDone, s.hevWant)
}

// leaveHevLocked ends runHev but changes nothing in the system.
func (s *Service) leaveHevLocked() {
	if s.hevDone != nil {
		s.hevCancel()
		<-s.hevDone
		s.hevDone = nil
	}
}

// stopHevLocked ends hev and undoes the routes and DNS. With final the guard
// goes too and hevrun.json is removed: only for a wish of the owner or an
// administrator.
func (s *Service) stopHevLocked(final bool) error {
	h := s.hevSys()
	if h == nil {
		return nil
	}
	s.leaveHevLocked()
	r, err := s.readHevRun()
	if err != nil {
		if final {
			// Unknown is not off: nothing is undone that is not known.
			err = fmt.Errorf("TUN via hev could not be taken away: %w", err)
		}
		s.setHev(StateFailed, err.Error(), "")
		return err
	}
	if r == nil {
		if final {
			s.setHevGuard(BlockOff)
		}
		s.setHev(StateStopped, "", "")
		return nil
	}
	err = s.endHev(r)
	err = join(err, s.detachHev(r, false))
	if final && err == nil {
		err = s.detachHev(r, true)
		if err == nil {
			if uerr := h.Unguard(); uerr != nil {
				err = uerr
			} else {
				r.Guarded = false
				s.setHevGuard(BlockOff)
			}
		}
		if err == nil {
			err = os.Remove(s.hevRunFile())
		} else {
			s.writeHevRun(r)
		}
	}
	if err != nil {
		err = fmt.Errorf("TUN via hev: %w", err)
		s.setHev(StateFailed, err.Error(), "")
		return err
	}
	s.setHev(StateStopped, "", "")
	return nil
}

func (s *Service) endHev(r *hevRun) error {
	if r.Hev.PID == 0 {
		return nil
	}
	h := s.hevSys()
	alive, err := h.Alive(r.Hev)
	if err == nil && alive {
		err = h.Stop(r.Hev)
	}
	if err != nil {
		return fmt.Errorf("%w: hev (process %d): %w", errUnknown, r.Hev.PID, err)
	}
	r.Hev = Process{}
	s.writeHevRun(r)
	return nil
}

// detachHev undoes the recorded steps in reverse order: those of Attach and
// the dynamic ones, or with guard only those of the guard. A step that fails
// stays recorded.
func (s *Service) detachHev(r *hevRun, guard bool) error {
	h := s.hevSys()
	plan := h.Plan()
	isGuard := func(st hev.Step) bool {
		return slices.ContainsFunc(plan.Guard, func(g hev.Step) bool { return g.Name == st.Name })
	}
	var errs error
	kept := r.Steps[:0:0]
	for i := len(r.Steps) - 1; i >= 0; i-- {
		st := r.Steps[i]
		if isGuard(st) != guard {
			kept = append(kept, st)
			continue
		}
		if err := s.undoStep(st); err != nil {
			errs = join(errs, err)
			kept = append(kept, st)
		}
	}
	slices.Reverse(kept)
	r.Steps = kept
	s.writeHevRun(r)
	return errs
}

func (s *Service) undoStep(st hev.Step) error {
	h := s.hevSys()
	if st.Link != "" {
		if up, err := h.Link(); err == nil && !up {
			return nil // it went with the tunnel
		}
	}
	err := h.Exec(st.Undo)
	if err != nil && st.IsGone(err.Error()) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", st.Undo, err)
	}
	return nil
}

// doStep records the step first, so that a crash leaves nothing unrecorded,
// and does it once: a recorded step is not done again.
func (s *Service) doStep(r *hevRun, st hev.Step) error {
	if slices.ContainsFunc(r.Steps, func(o hev.Step) bool { return o.Name == st.Name }) {
		return nil
	}
	return s.ensureStep(r, st)
}

// ensureStep records the step if it is not, and does it. A change that is
// there already counts as done.
func (s *Service) ensureStep(r *hevRun, st hev.Step) error {
	if !slices.ContainsFunc(r.Steps, func(o hev.Step) bool { return o.Name == st.Name }) {
		r.Steps = append(r.Steps, st)
		if err := s.writeHevRun(r); err != nil {
			r.Steps = r.Steps[:len(r.Steps)-1]
			return err
		}
	}
	if err := s.hevSys().Exec(st.Do); err != nil && !st.IsThere(err.Error()) {
		return fmt.Errorf("%s: %w", st.Do, err)
	}
	return nil
}

// applyGuard sets up the system's part of the guard and then each of the
// plan's guard steps once. Recorded steps are done again, as the system may
// have lost them (a restart of the computer, another program): that is safe,
// as they are there or not, see hev.Step.Exists.
func (s *Service) applyGuard(r *hevRun, g HevGuard) error {
	h := s.hevSys()
	errs := h.Guard(g)
	for _, st := range h.Plan().Guard {
		errs = join(errs, s.ensureStep(r, st))
	}
	return errs
}

func (s *Service) writeHevRun(r *hevRun) error {
	err := writeJSON(s.hevRunFile(), r)
	if err != nil {
		s.logf("hev: %v", err)
	}
	return err
}

// runHev keeps hev running until ctx ends. The guard stays after every
// failure; only the owner's "off" takes it away.
func (s *Service) runHev(ctx context.Context, w hevWanted) {
	failures, first := 0, ""
	for {
		began := time.Now()
		err := s.hevOnce(ctx, w)
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > stableAfter {
			failures, first = 0, ""
		}
		why := withFirst(first, err.Error())
		if first == "" {
			first = why
		}
		if errors.Is(err, errUnknown) {
			s.setHev(StateFailed, why+"; traffic stays blocked until TUN via hev is turned off", "")
			return
		}
		failures++
		if failures > maxRestarts {
			s.setHev(StateFailed, fmt.Sprintf("gave up after %d attempts: %s; traffic stays blocked until TUN via hev is turned off", failures, why), "")
			return
		}
		s.setHev(StateWaiting, why, "")
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second << (failures - 1)):
		}
	}
}

func (s *Service) hevGuard(w hevWanted) HevGuard {
	return HevGuard{Owner: w.Owner, LAN: w.Request.LAN, Tailscaled: w.Request.Tailscaled}
}

// guardHev sets up the guard and its steps, before anything that can fail.
func (s *Service) guardHev(r *hevRun, g HevGuard) error {
	r.Guard, r.Guarded = g, true
	if err := s.writeHevRun(r); err != nil {
		return err
	}
	if errs := s.applyGuard(r, g); errs != nil {
		s.setHevGuard(BlockUnknown)
		return fmt.Errorf("the guard of TUN via hev could not be set up: %w", errs)
	}
	s.setHevGuard(BlockOn)
	return nil
}

// hevOnce starts or finds hev, attaches the system and watches it until it
// ends.
func (s *Service) hevOnce(ctx context.Context, w hevWanted) error {
	h := s.hevSys()
	r, err := s.readHevRun()
	if err != nil {
		return err
	}
	if r == nil {
		r = &hevRun{}
	}
	g := s.hevGuard(w)
	if err := s.guardHev(r, g); err != nil {
		return err
	}
	alive := false
	if r.Hev.PID != 0 {
		if alive, err = h.Alive(r.Hev); err != nil {
			return fmt.Errorf("%w: hev (process %d): %w", errUnknown, r.Hev.PID, err)
		}
	}
	if alive && r.Port != w.Request.Port {
		if err := s.endHev(r); err != nil {
			return err
		}
		alive = false
	}
	if !alive {
		if err := s.detachHev(r, false); err != nil {
			return err
		}
		r.Hev, r.Port = Process{}, 0
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err := h.Start(h.Config(hevConfig(w.Request)))
		if err != nil {
			return fmt.Errorf("hev did not start: %w", err)
		}
		r.Hev, r.Port = p, w.Request.Port
		if err := s.writeHevRun(r); err != nil {
			return join(err, s.endHev(r))
		}
		if err := s.waitLink(ctx); err != nil {
			return join(fmt.Errorf("%w%s", err, s.hevSaid()), s.endHev(r))
		}
	}
	// Windows opens its block for the tunnel, which only now has its number.
	if l, ok := h.(HevLinker); ok {
		if err := l.Linked(); err != nil {
			return join(fmt.Errorf("the guard could not be opened for hev's tunnel: %w", err), s.endHev(r))
		}
	}
	for _, st := range h.Plan().Attach {
		if err := s.doStep(r, st); err != nil {
			return join(err, s.endHev(r))
		}
	}
	err = s.watchHev(ctx, r, g)
	if ctx.Err() != nil {
		return err
	}
	// The tunnel is gone with hev; what it left is undone, the guard stays.
	derr := s.detachHev(r, false)
	if err == nil {
		err = errors.New("hev ended" + s.hevSaid())
	}
	return join(err, derr)
}

// HevSayer is a HevSystem that keeps what hev printed since its start.
type HevSayer interface {
	// Said is the end of it, or "".
	Said() string
}

// hevSaid is what hev printed last, for an error that says that it ended.
func (s *Service) hevSaid() string {
	if t, ok := s.hevSys().(HevSayer); ok {
		if said := t.Said(); said != "" {
			return "; it said: " + said
		}
	}
	return ""
}

func (s *Service) waitLink(ctx context.Context) error {
	end := time.Now().Add(hevLinkWait)
	for {
		up, err := s.hevSys().Link()
		if err == nil && up {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("hev's tunnel did not appear within %v: %v", hevLinkWait, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// watchHev returns nil when hev has ended. It keeps the guard and the
// dynamic steps up to date. "running" comes only from hev's process and its
// tunnel, looked at right before it is said (VM run 03.12: "running" while
// there was neither).
func (s *Service) watchHev(ctx context.Context, r *hevRun, g HevGuard) error {
	h := s.hevSys()
	var checked time.Time
	linkGone := 0 // checks in a row without the tunnel
	var dynamic []hev.Step
	for _, st := range r.Steps {
		if !slices.ContainsFunc(slices.Concat(h.Plan().Guard, h.Plan().Attach), func(o hev.Step) bool { return o.Name == st.Name }) {
			dynamic = append(dynamic, st)
		}
	}
	if a, ok := h.(HevAdopter); ok {
		a.Adopt(dynamic)
	}
	var repaired string // the last repair of the guard, shown for hevWarnKeep
	var repairedAt time.Time
	for {
		alive, err := h.Alive(r.Hev)
		if err != nil {
			return fmt.Errorf("%w: hev (process %d): %w", errUnknown, r.Hev.PID, err)
		}
		if !alive {
			return nil
		}
		if checked.IsZero() || time.Since(checked) >= hevCheckEvery {
			checked = time.Now()
			var warn error
			if on, err := h.Guarding(g); err != nil || !on {
				warn = join(fmt.Errorf("the guard of TUN via hev was changed by another program and is set up again"), err)
				gerr := s.applyGuard(r, g)
				if gerr == nil {
					// Only what is there again counts, not what was done.
					if on, err := h.Guarding(g); err != nil || !on {
						gerr = join(errors.New("it is still not complete"), err)
					}
				}
				if gerr != nil {
					warn = join(warn, fmt.Errorf("it could not be restored: %w", gerr))
					s.setHevGuard(BlockUnknown)
				} else {
					s.setHevGuard(BlockOn)
				}
				repaired, repairedAt = warn.Error(), time.Now()
			} else if repaired != "" && time.Since(repairedAt) < hevWarnKeep {
				warn = errors.New(repaired)
			}
			want, err := h.Dynamic()
			if err != nil {
				warn = join(warn, err)
			} else {
				add, remove := hev.Diff(dynamic, want)
				for _, st := range remove {
					if uerr := s.undoStep(st); uerr != nil {
						warn = join(warn, uerr)
						continue
					}
					r.Steps = slices.DeleteFunc(r.Steps, func(o hev.Step) bool { return o.Name == st.Name })
					dynamic = slices.DeleteFunc(dynamic, func(o hev.Step) bool { return o.Name == st.Name })
				}
				if len(remove) > 0 {
					s.writeHevRun(r)
				}
				for _, st := range add {
					if derr := s.doStep(r, st); derr != nil {
						warn = join(warn, derr)
					}
					dynamic = append(dynamic, st)
				}
			}
			// hev runs, but without its tunnel nothing passes: twice in a
			// row, so that a slow system is not taken for it, hev is
			// ended and started again.
			if up, err := h.Link(); err == nil && !up {
				linkGone++
			} else {
				linkGone = 0
			}
			if linkGone >= 2 {
				return join(fmt.Errorf("hev ran without its tunnel, so it was ended and starts again"), s.endHev(r))
			}
			if alive, err := h.Alive(r.Hev); err != nil {
				return fmt.Errorf("%w: hev (process %d): %w", errUnknown, r.Hev.PID, err)
			} else if !alive {
				return nil
			}
			text := ""
			if warn != nil {
				text = warn.Error()
			}
			s.setHev(StateRunning, "", text)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollEvery):
		}
	}
}

// resetHev is Reset's part: hev ends and everything recorded is undone.
func (s *Service) resetHev() error {
	h := s.hevSys()
	if h == nil {
		return nil
	}
	s.loadHev()
	w := s.hevWant
	w.Enabled = false
	saved := s.recordHev(w)
	r, err := s.readHevRun()
	if err != nil || r == nil {
		return join(saved, join(err, h.Unguard()))
	}
	err = s.endHev(r)
	err = join(err, s.detachHev(r, false))
	err = join(err, s.detachHev(r, true))
	err = join(err, h.Unguard())
	if err == nil {
		err = os.Remove(s.hevRunFile())
	}
	return join(saved, err)
}

// hevWantedOnDisk is for Open, before openHev: whether TUN via hev may own the
// block now. What cannot be read counts as yes.
func (s *Service) hevWantedOnDisk() bool {
	if s.hevSys() == nil {
		return false
	}
	if err := s.loadHev(); err != nil || s.hevWant.Enabled {
		return true
	}
	r, err := s.readHevRun()
	return err != nil || r != nil
}

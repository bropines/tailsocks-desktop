package tunservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/lock"
)

// The block is what the kill switch does while TUN has failed (Q31). Rules of
// our own in the system's firewall let traffic out only through our tunnel,
// and they stay when all our processes end. So they must be there before
// tailscaled starts: after its crash it would be too late.
//
// Nothing that fails takes them away. Only these do:
//   - our tailscaled, when it says that no exit node is selected. That stays
//     true after its crash, see ExitNode. But a new one may have lost the
//     choice, see exits.Lost,
//   - the owner, with "off" or with other settings,
//   - an administrator, with "take" or Reset.

// What to do while TUN has failed and the kill switch is on.
const (
	OnFailureBlock  = "block"
	OnFailureDirect = "direct" // the exit node is then bypassed
)

// States of the block.
const (
	BlockOff     = "off"
	BlockOn      = "on"
	BlockUnknown = "unknown" // setting it up or taking it away has failed
)

// LastWay is what an administrator can still do when this program is gone.
const LastWay = "sudo nft delete table inet tailsocks_block"

// flag is off only if it says so. All else that it could be counts as on.
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	*f = string(b) != "false"
	return nil
}

// blocks also counts every other value of OnFailure as "block".
func (w wanted) blocks() bool { return bool(w.KillSwitch) && w.OnFailure != OnFailureDirect }

// mayTidy says whether the service may clean up by itself, such as after a
// crash. The cleanup brings the ordinary DNS back, which goes around the exit
// node. So while the kill switch blocks, DNS stays broken until the new
// tailscaled works or someone chooses direct access.
func (w wanted) mayTidy() bool { return !w.blocks() }

// exits is exit.json: what our tailscaled last said for certain about the
// exit node of this owner. Everything else, also a file that cannot be read,
// counts as an exit node without the local network.
type exits struct {
	Owner string `json:"owner"`
	None  bool   `json:"none"` // no exit node is selected
	LAN   bool   `json:"lan"`  // the local network stays reachable beside one
	// By is the tailscaled that said it. Only the one that has an exit node
	// can stop using it.
	By Process `json:"by"`
	// Lost says that a new tailscaled does not know the exit node of an
	// earlier one: it does not save a choice made before the login, and its
	// file can be lost or damaged. Nobody chose to go without the exit node,
	// so the rest of this stays as it was until one is selected, or "off".
	Lost bool `json:"lost,omitempty"`
}

var errExitLost = errors.New("tailscaled does not know the selected exit node any more, so the kill switch still blocks. Select an exit node again, or turn TUN off and on to go on without one")

// How much the block lets out, in order.
const (
	levelOff = iota
	levelLAN // only the local network, without its DNS
	levelAll
)

func (s *Service) exitFile() string { return filepath.Join(s.dir, "exit.json") }

func (s *Service) loadExit() {
	b, err := os.ReadFile(s.exitFile())
	if err == nil {
		err = json.Unmarshal(b, &s.exit)
	}
	if err != nil {
		s.exit = exits{}
	}
	s.saved = s.exit
}

// saveExit leaves no file rather than an old one: that counts as an exit node.
func (s *Service) saveExit() error {
	err := writeJSON(s.exitFile(), s.exit)
	if err == nil {
		s.saved = s.exit
	} else {
		if rerr := os.Remove(s.exitFile()); rerr == nil || errors.Is(rerr, fs.ErrNotExist) {
			s.saved = exits{}
			s.logf("what tailscaled said about the exit node was not saved, so after a restart one counts as selected: %v", err)
			return nil
		}
	}
	return err
}

// exitLost is the warning for w while the choice is lost.
func (s *Service) exitLost(w wanted) error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if s.exit.Lost && s.exit.Owner == w.Owner && w.blocks() {
		return errExitLost
	}
	return nil
}

// forgetExit is for a tailscaled that runs without the kill switch: it selects
// exit nodes without telling us. If the kill switch is turned on later, the
// block must be there until the new tailscaled has spoken. It is also for
// "off", with which the owner has chosen to go without the exit node.
func (s *Service) forgetExit() error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	s.exit = exits{}
	if err := os.Remove(s.exitFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("what an earlier tailscaled said about the exit node could not be deleted: %w", err)
	}
	s.saved = exits{}
	return nil
}

// level needs bmu. Without the kill switch there is nothing to protect. With
// it, only our tailscaled's own word that no exit node is selected opens the
// block, and that word stays true after a crash: tailscaled cannot use an
// exit node before ExitNode has returned.
func (s *Service) level(w wanted) int {
	switch {
	case !w.Enabled || !w.blocks():
		return levelOff
	case s.exit.Owner != w.Owner:
		return levelAll
	case s.exit.None:
		return levelOff
	case s.exit.LAN:
		return levelLAN
	}
	return levelAll
}

// guard makes the block what w and tailscaled's last word ask for.
func (s *Service) guard(w wanted) error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	return s.setBlock(s.level(w))
}

// unblock is for "off" and the like, see offLocked.
func (s *Service) unblock() error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	return s.setBlock(levelOff)
}

// setBlock needs bmu.
func (s *Service) setBlock(level int) error {
	want, lan := BlockOn, level == levelLAN
	if level == levelOff {
		want = BlockOff
		s.endLookup() // it is only for while the block is on
	}
	s.asked, s.retry = level, false
	st := s.Status()
	if st.Block == want && st.BlockLAN == lan {
		return nil
	}
	var err error
	if level == levelOff {
		if err = s.sys.Unblock(); err != nil {
			err = fmt.Errorf("the block of the internet could not be taken away: %w", err)
		}
	} else if err = s.sys.Block(lan); err != nil {
		err = fmt.Errorf("the kill switch could not block, so traffic may go around the exit node: %w", err)
	}
	if err != nil {
		want, lan, s.retry = BlockUnknown, false, true
	}
	code := ""
	if errors.Is(err, ErrOtherProgram) || level != levelOff && err != nil && st.BlockCode == BlockOtherProgram {
		code = BlockOtherProgram // also while it cannot be put back for another reason
	}
	s.mu.Lock()
	changed := s.status.Block != want || s.status.BlockLAN != lan
	s.status.Block, s.status.BlockLAN = want, lan
	s.status.BlockNote, s.status.BlockCode = "", code
	s.mu.Unlock()
	if changed {
		s.logf("block: %s%s", want, map[bool]string{true: ", the local network is open"}[lan])
	}
	return err
}

// speak says which tailscaled may call ExitNode, with the settings it runs
// for. The PID 0 is none.
func (s *Service) speak(p Process, w wanted) {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if p != s.speaker || w != s.spoken {
		s.endLookup() // it was for another tailscaled or other settings
	}
	s.speaker, s.spoken = p, w
}

// ExitNode is called by our tailscaled, and it waits for the answer: before
// it uses an exit node, and after it has stopped using one. lan says whether
// the local network stays reachable beside the exit node. After nil the block
// is what this needs, and the kernel has it. After an error tailscaled must
// not use the exit node. p is who called, as the system says it.
func (s *Service) ExitNode(p Peer, selected, lan bool) error {
	if !p.Admin {
		return fmt.Errorf("%w: only tailscaled may say which exit node it uses", ErrDenied)
	}
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if p.PID == 0 || p.PID != s.speaker.PID {
		return fmt.Errorf("%w: process %d is not the tailscaled of this service", ErrDenied, p.PID)
	}
	err := s.exitNode(selected, lan)
	if err != nil && selected {
		// tailscaled ends now instead of using the exit node, and the
		// service starts it again. The status must say why, and what helps.
		note := fmt.Sprintf("tailscaled may not use the exit node and was ended: %v. Until this is repaired, select no exit node, or turn the kill switch off to use one without it", err)
		s.mu.Lock()
		s.status.BlockNote = note
		s.mu.Unlock()
		s.logf("block: %s", note)
	}
	return err
}

// exitNode needs bmu and a caller that may speak.
func (s *Service) exitNode(selected, lan bool) error {
	w := s.spoken
	old, next := s.exit, exits{Owner: w.Owner, None: !selected, LAN: selected && lan, By: s.speaker}
	switch {
	case old.Owner != w.Owner:
		old = exits{}
	case !selected && !old.None && old.By != s.speaker:
		if !old.Lost {
			s.logf("%v", errExitLost)
		}
		next = old
		next.Lost = true
	}
	s.exit = next
	// The kernel first: if we end before the file is written, the next
	// service finds the block at least as closed as the file says.
	level := s.level(w)
	err := s.setBlock(level)
	if err == nil && level != levelOff {
		// setBlock does nothing if the status already says so. Another
		// program may have removed the block since the last look.
		err = s.look()
	}
	// Not "next == old": tailscaled asks again after a failure. What was not
	// written then must not count as written now.
	if next == s.saved {
		return err
	}
	saved := s.saved
	if saved.Owner != w.Owner {
		saved = exits{}
	}
	if serr := s.saveExit(); serr != nil {
		if next.open() < saved.open() {
			// The old file says that more is open than is true now.
			return join(err, fmt.Errorf("the exit node could not be recorded: %w", serr))
		}
		s.logf("%v", serr) // the old file is the more careful one
	}
	return err
}

// open orders what tailscaled said by how much may go out directly.
func (e exits) open() int {
	switch {
	case e.None:
		return 2
	case e.LAN:
		return 1
	}
	return 0
}

// verifyEvery is how often the block is compared with the system if nothing
// reports a change.
const verifyEvery = 5 * time.Second

// keep puts the block back when another program has removed or changed it,
// and says so.
func (s *Service) keep(ctx context.Context) {
	events := s.sys.BlockEvents(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-events:
		case <-time.After(verifyEvery):
		}
		s.verify()
	}
}

// verify also sets up or takes away again what could not be: while run
// watches tailscaled, guard does that every second, but not after run has
// given up or found another client. The kill switch must not stay open then
// (kit 8: a block that failed half way let traffic out directly).
func (s *Service) verify() {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	switch {
	case s.retry:
		old := s.Status().BlockNote
		if err := s.setBlock(s.asked); err != nil {
			s.mu.Lock()
			changed := old != err.Error()
			s.status.BlockNote = err.Error()
			s.mu.Unlock()
			if changed {
				s.logf("block: %v", err)
			}
		}
	case s.Status().Block == BlockOn:
		s.look() // the status has the error
	}
}

// levelOf is the level of a block that is on.
func levelOf(lan bool) int {
	if lan {
		return levelLAN
	}
	return levelAll
}

// look compares the block that the status says is on with the system's, and
// puts it back if it is gone or another one. After nil the system has
// confirmed exactly this block. It needs bmu.
func (s *Service) look() error {
	want := s.Status().BlockLAN
	on, lan, err := s.sys.Blocking()
	held := on && lan == want // also beside an error: it may be about something else
	if err == nil && held {
		return nil
	}
	note, code := "the block could not be checked", ""
	if err == nil {
		code = BlockOtherProgram
		s.repairs++
		note = fmt.Sprintf("another program removed or changed the block (%d times so far), traffic may have gone around the exit node", s.repairs)
		if err = s.sys.Block(want); err == nil {
			on, lan, err = s.sys.Blocking()
			if held = on && lan == want; err == nil && !held {
				err = errors.New("it is not there after it was set up")
			}
		}
		if err == nil {
			note += "; it was put back"
		} else {
			note += "; it could not be put back"
		}
	}
	s.mu.Lock()
	if err != nil {
		note = fmt.Sprintf("%s: %v", note, err)
		if errors.Is(err, ErrOtherProgram) {
			code = BlockOtherProgram
		}
		if !held {
			s.status.Block, s.status.BlockLAN, s.status.BlockCode = BlockUnknown, false, code
			s.retry, s.asked = true, levelOf(want)
		}
	}
	changed := s.status.BlockNote != note
	s.status.BlockNote = note
	s.mu.Unlock()
	if changed {
		s.logf("block: %s", note)
	}
	return err
}

// Boot is for the start of the computer, before the network is up and long
// before the service: it sets up the block that the service would. It never
// takes one away and needs no tailscaled.
func Boot(dir string, sys System, logf func(string, ...any)) error {
	s := newService(dir, sys, logf)
	level := levelAll
	if err := s.load(); err != nil {
		logf("%v", err) // not known, so block
	} else {
		s.loadExit()
		level = s.level(s.want)
	}
	if level == levelOff {
		return nil
	}
	return s.setBlock(level)
}

// Settings changes the given ones. A nil or wrong one changes nothing.
func (s *Service) Settings(p Peer, killSwitch *bool, onFailure *string) error {
	return s.settings(p, Request{KillSwitch: killSwitch, OnFailure: onFailure})
}

// settings takes all settings that r can have, and changes all or none.
func (s *Service) settings(p Peer, r Request) error {
	s.op.Lock()
	defer s.op.Unlock()
	if err := s.allowed(p); err != nil {
		return err
	}
	w := s.want
	if r.KillSwitch != nil {
		w.KillSwitch = flag(*r.KillSwitch)
	}
	if v := r.OnFailure; v != nil {
		if *v != OnFailureBlock && *v != OnFailureDirect {
			return fmt.Errorf("%.40q is neither %q nor %q", *v, OnFailureBlock, OnFailureDirect)
		}
		w.OnFailure = *v
	}
	if r.BeforeRoutes != nil {
		if _, ok := s.sys.(RouteChoice); !ok {
			return errors.New("this system has no such choice: without a route tailscaled's connections into the tunnel are always refused")
		}
		w.BeforeRoutes = *r.BeforeRoutes
	}
	if r.ControlLookup != nil {
		if _, ok := s.sys.(Looker); !ok {
			return errNoLookup
		}
		w.ControlLookup = *r.ControlLookup
	}
	if w == s.want {
		return nil
	}
	if err := s.record(w); err != nil {
		return err
	}
	if s.done == nil {
		return nil // TUN is off; the next start uses them
	}
	select {
	case <-s.done:
		// It had given up or found another client. Only "on" may start it
		// again. But with direct access the ordinary DNS must come back.
		var err error
		if w.mayTidy() {
			if err = s.tidy(); err != nil {
				err = untidy("direct access may not work", err)
			}
		}
		if err = join(err, s.guard(w)); err != nil {
			s.set(s.Status().State, err.Error())
		}
		return err
	default:
	}
	s.leaveLocked()
	s.startLocked() // finds tailscaled, and restarts it if it must
	return nil
}

// offLocked is for a wish that is already saved, and that chooses direct
// access. So it cleans up, whatever the kill switch is. It takes the block
// away even if something else fails: the user must always get out of it.
func (s *Service) offLocked() error {
	err := s.stopLocked(true)
	if uerr := s.unblock(); uerr != nil {
		err = join(err, uerr)
		s.set(s.Status().State, err.Error())
	}
	return err
}

// Reset is an administrator's way out without the service, also for removing
// the program. It turns TUN off, cleans up and takes the block away. If the
// settings cannot be read, the owner is lost too. It also ends a tailscaled
// that an earlier service left behind, if that is certainly our own program.
func Reset(dir string, sys System, logf func(string, ...any)) error {
	l, err := lock.Take(filepath.Join(dir, "lock"))
	if errors.Is(err, lock.ErrHeld) {
		return errors.New("the TUN service runs: stop it first")
	}
	s := newService(dir, sys, logf)
	if err != nil { // for example because the folder is already gone
		logf("%v", err)
		left := s.endLeftovers()
		err := s.check() // it also finds our own tailscaled
		if err == nil {
			err = s.cleanup()
		}
		if err != nil {
			err = fmt.Errorf("%s: %w", notTidy, err)
		}
		return join(join(left, err), s.unblock())
	}
	defer l.Close()
	// A damaged run.json becomes one without a PID. Then the check for other
	// clients is what finds our own tailscaled, before the cleanup.
	b, err := os.ReadFile(s.runFile())
	var r started
	if err == nil && (json.Unmarshal(b, &r) != nil || !r.valid()) {
		if err := writeJSON(s.runFile(), started{Owner: "unknown"}); err != nil {
			logf("%v", err) // the cleanup will fail and say why
		}
	}
	if err := s.load(); err != nil {
		logf("%v", err)
		s.want = wanted{Version: formatVersion, OnFailure: OnFailureBlock}
	}
	w := s.want
	w.Enabled = false
	saved := writeJSON(s.wantFile(), w) // also in place of a damaged one
	if saved != nil {
		saved = fmt.Errorf("this was not saved, so TUN and the block may come back: %w", saved)
	}
	// The exception of a lookup goes with the block below.
	looked := os.Remove(s.lookupFile())
	if errors.Is(looked, fs.ErrNotExist) {
		looked = nil
	}
	// An administrator asked for the end of TUN, so a tailscaled that is
	// certainly ours is ended here, and only here: see leftover.go.
	left := s.endLeftovers()
	hev := s.resetHev()
	return errors.Join(saved, looked, left, hev, s.offLocked())
}

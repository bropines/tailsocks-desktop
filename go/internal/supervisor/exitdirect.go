package supervisor

// Going direct while the selected exit node is gone (F055), by a click or by
// Settings.ExitDirectAuto. It is only allowed while the kill switch is
// certainly off: then programs already connect directly while the node is
// gone, as far as tailscaled lets them, and this only makes it work. The node
// that is waited for is recorded in the account's folder before tailscaled
// changes, so a new layer goes on waiting, or ends it. When the node is back,
// or the kill switch is on or not known, or the user stops the account, it is
// selected again. Any other choice of an exit node ends the waiting.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/atomicfile"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

const exitWaitFile = "exit-direct.json"

var exitDirectGrace = protocol.ExitDirectGrace * time.Second // tests shorten it

// exitWait is what is recorded. The zero value is "not waiting".
type exitWait struct {
	Node string `json:"node"`
	Name string `json:"name,omitempty"`
	Auto bool   `json:"auto,omitempty"`
	// End: select Node again as soon as tailscaled answers, then forget it.
	End bool `json:"end,omitempty"`
}

// exitState is the state of an Instance, guarded by mu.
type exitState struct {
	wait     exitWait
	problem  string    // why the last step failed
	goneFrom time.Time // since when the selected node is seen gone; zero if it is not
	timer    *time.Timer
}

func (i *Instance) exitWaitPath() string { return filepath.Join(i.cfg.Dir(i.acc.ID), exitWaitFile) }

// loadExitWait is for New. A damaged file is read as "end the waiting": the
// node in it, if any, is selected again.
func (i *Instance) loadExitWait() {
	b, err := os.ReadFile(i.exitWaitPath())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var w exitWait
	if err == nil {
		err = json.Unmarshal(b, &w)
	}
	if err != nil {
		i.logf("exit node to wait for: %v", err)
		i.exit.problem = "the record of the exit node to wait for is damaged: " + err.Error()
	}
	if w.Node == "" {
		w = exitWait{}
	}
	i.exit.wait = w
}

// saveExitWait records w before anything else changes. The zero value
// deletes the record.
func (i *Instance) saveExitWait(w exitWait) error {
	path := i.exitWaitPath()
	if w == (exitWait{}) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	} else {
		b, err := json.Marshal(w)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0o700)
		}
		if err == nil {
			err = atomicfile.WriteFile(path, b, 0o600)
		}
		if err != nil {
			return fmt.Errorf("the exit node to wait for could not be recorded, so nothing was changed: %w", err)
		}
	}
	i.mu.Lock()
	i.exit.wait = w
	i.mu.Unlock()
	return nil
}

func (i *Instance) setExitProblem(p string) {
	i.mu.Lock()
	changed := i.exit.problem != p
	i.exit.problem = p
	i.mu.Unlock()
	if changed {
		i.cfg.OnChange()
	}
}

// addExitDirect needs mu.
func (i *Instance) addExitDirect(v *protocol.Account) {
	if w := i.exit.wait; w.Node != "" {
		v.ExitDirect = &protocol.ExitDirect{Node: w.Node, Name: w.Name, Auto: w.Auto, Ending: w.End, Problem: i.exit.problem}
	}
}

// killSwitchOff says why the kill switch is not certainly off, or nil. The
// options are the layer's own record, and a daemon that was started with
// others is restarted, see run. What the process is must be known.
func killSwitchOff(killSwitch bool, v protocol.Account, coreNote string) error {
	switch {
	case killSwitch:
		return fmt.Errorf("%w: the kill switch of this account is on, so its exit node is never left by itself", ErrState)
	case v.KillSwitch != nil:
		return fmt.Errorf("%w: tailscaled says that the kill switch protects the exit node", ErrState)
	case v.Process != protocol.ProcessRunning:
		return fmt.Errorf("%w: it is not known whether the kill switch is off, because the account's tailscaled is %s", ErrState, v.Process)
	case coreNote != "":
		return fmt.Errorf("%w: it is not known whether the kill switch is off: %s", ErrState, coreNote)
	}
	return nil
}

// KillSwitchOff is killSwitchOff now. It takes only mu, so SetSettings can
// call it in its change.
func (i *Instance) KillSwitchOff() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	return killSwitchOff(i.acc.Options.KillSwitch, i.view, i.coreNote)
}

// exitStep is what exitDecide says.
type exitStep int

const (
	exitStay   exitStep = iota // nothing to do now
	exitDirect                 // record the node, then select none
	exitBack                   // select the waited node again, then forget it
	exitForget                 // another choice was made: only forget it
)

// exitLook is what exitDecide decides from.
type exitLook struct {
	Selected string // tailscaled's exit node now
	Wait     exitWait
	KillOff  bool // killSwitchOff said nil
	Judged   bool // tailscaled is connected, so Online can be trusted
	// Usable: Wait.Node, or Selected if nothing is waited for, is in the
	// network, online and offered as an exit node.
	Usable  bool
	Auto    bool          // Settings.ExitDirectAuto
	GoneFor time.Duration // how long Selected has been seen gone
}

func exitDecide(l exitLook) exitStep {
	if l.Wait.Node == "" {
		if l.Auto && l.KillOff && l.Judged && l.Selected != "" && !l.Usable && l.GoneFor >= exitDirectGrace {
			return exitDirect
		}
		return exitStay
	}
	switch {
	case l.Selected != "":
		return exitForget // the user, a paired device or our own exitBack chose one
	case l.Wait.End || !l.KillOff:
		return exitBack
	case l.Judged && l.Usable:
		return exitBack
	}
	return exitStay
}

// ExitDirect is the click: node must be the selected one, and gone.
func (i *Instance) ExitDirect(ctx context.Context, node string) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	if err := i.KillSwitchOff(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return err
	}
	prefs, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	switch {
	case node == "" || string(prefs.ExitNodeID) != node:
		return fmt.Errorf("%w: this is not the selected exit node any more, so nothing was changed", ErrState)
	case CheckExitNode(st, node) == nil:
		return fmt.Errorf("%w: this exit node works, so nothing was changed", ErrState)
	}
	return i.goDirect(ctx, exitWait{Node: node, Name: peerName(st, node)}, true)
}

// goDirect needs op. The record comes first.
func (i *Instance) goDirect(ctx context.Context, w exitWait, user bool) error {
	if err := i.saveExitWait(w); err != nil {
		return err
	}
	var mp ipn.MaskedPrefs
	selectExitNode(&mp, "")
	if user {
		i.managedTaken(&mp)
	}
	if _, err := i.lc.EditPrefs(ctx, &mp); err != nil {
		if undo := i.saveExitWait(exitWait{}); undo != nil {
			i.logf("the exit node to wait for stays recorded: %v", undo)
		}
		return becauseOfSSH(&mp, err)
	}
	i.logf("goes direct until the exit node %s is back (auto %t)", w.Node, w.Auto)
	i.setExitProblem("")
	return nil
}

// goBack needs op: it selects the waited node again, then forgets it.
func (i *Instance) goBack(ctx context.Context, w exitWait) error {
	var mp ipn.MaskedPrefs
	selectExitNode(&mp, w.Node)
	if _, err := i.lc.EditPrefs(ctx, &mp); err != nil {
		return fmt.Errorf("the exit node could not be selected again: %w", err)
	}
	i.logf("the exit node %s is selected again", w.Node)
	if err := i.saveExitWait(exitWait{}); err != nil {
		return fmt.Errorf("the exit node is selected again, but the record could not be deleted: %w", err)
	}
	i.setExitProblem("")
	return nil
}

// ExitReturn is the user's "select it again now". It is also the stop by the
// user. The end is recorded first.
func (i *Instance) ExitReturn(ctx context.Context) error {
	i.op.Lock()
	defer i.op.Unlock()
	return i.exitReturnLocked(ctx)
}

func (i *Instance) exitReturnLocked(ctx context.Context) error {
	i.mu.Lock()
	w := i.exit.wait
	i.mu.Unlock()
	if w.Node == "" {
		return nil
	}
	if !w.End {
		w.End = true
		if err := i.saveExitWait(w); err != nil {
			return err
		}
		i.cfg.OnChange()
	}
	if err := i.needRunning(); err != nil {
		return nil // it is selected when it runs again
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.goBack(ctx, w); err != nil {
		i.setExitProblem(err.Error())
		return err
	}
	return nil
}

// exitChosen is for the user's own choice of an exit node: it ends the
// waiting for good. For none it is recorded first.
func (i *Instance) exitChosen(id string, before bool) error {
	i.mu.Lock()
	waiting := i.exit.wait.Node != ""
	i.mu.Unlock()
	if !waiting || before != (id == "") {
		return nil
	}
	return i.saveExitWait(exitWait{})
}

// exitFollow is called by refreshLoop with a fresh status. It never waits
// for another operation: again asks for another look.
func (i *Instance) exitFollow(ctx context.Context, st *ipnstate.Status, again func()) {
	i.mu.Lock()
	w, auto := i.exit.wait, bool(i.acc.Settings.ExitDirectAuto)
	selected := i.view.ExitNode
	i.mu.Unlock()
	if w.Node == "" && !auto {
		i.mu.Lock()
		i.exit.goneFrom = time.Time{}
		i.mu.Unlock()
		return
	}
	look := exitLook{Selected: selected, Wait: w, KillOff: i.KillSwitchOff() == nil, Judged: connected(st) == nil, Auto: auto}
	which := w.Node
	if which == "" {
		which = selected
	}
	look.Usable = CheckExitNode(st, which) == nil
	now := time.Now()
	i.mu.Lock()
	if w.Node != "" || selected == "" || look.Usable || !look.Judged {
		i.exit.goneFrom = time.Time{}
	} else if i.exit.goneFrom.IsZero() {
		i.exit.goneFrom = now
	}
	if !i.exit.goneFrom.IsZero() {
		look.GoneFor = now.Sub(i.exit.goneFrom)
		if left := exitDirectGrace - look.GoneFor; left > 0 && i.exit.timer == nil {
			i.exit.timer = time.AfterFunc(left, func() {
				i.mu.Lock()
				i.exit.timer = nil
				i.mu.Unlock()
				again()
			})
		}
	}
	i.mu.Unlock()
	step := exitDecide(look)
	if step == exitStay {
		return
	}
	if !i.op.TryLock() {
		time.AfterFunc(time.Second, again)
		return
	}
	defer i.op.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	var err error
	switch step {
	case exitDirect:
		if err = i.KillSwitchOff(); err == nil { // again under op
			err = i.goDirect(ctx, exitWait{Node: selected, Name: peerName(st, selected), Auto: true}, false)
		}
	case exitBack:
		err = i.goBack(ctx, w)
	case exitForget:
		err = i.saveExitWait(exitWait{})
	}
	if err != nil {
		i.logf("exit node: %v", err)
		i.setExitProblem(err.Error())
	}
	i.cfg.OnChange()
}

func peerName(st *ipnstate.Status, id string) string {
	for _, p := range st.Peer {
		if string(p.ID) == id {
			return node(p).Name
		}
	}
	return ""
}

// exitEndForKillSwitch needs op. The kill switch is turned on: the waited
// node is selected again before tailscaled restarts with it, so the new one
// starts protected. If that fails, exitFollow does it once it runs.
func (i *Instance) exitEndForKillSwitch() {
	if err := i.exitReturnLocked(context.Background()); err != nil {
		i.logf("exit node: %v", err)
	}
}

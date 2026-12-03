package supervisor

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Fingerprint is for comparing only.
func Fingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:16])
}

// tailcatRefused is an error that the next try would not change.
type tailcatRefused struct{ error }

func (e tailcatRefused) Unwrap() error { return e.error }

// run keeps the tunnel running until ctx ends, the user must be asked, or it
// gives up. lookup is for the first start after the user's yes.
func (t *TailcatTunnel) run(ctx context.Context, lookup bool) {
	failures := 0
	for ctx.Err() == nil {
		began := time.Now()
		id, ask, err := t.next(ctx, &lookup)
		switch {
		case ctx.Err() != nil && id.PID == 0:
			return
		case ask != "":
			t.logf("%s", ask)
			t.set(protocol.TailcatAsk, "")
			return
		case err == nil:
			err = t.follow(ctx, id)
			if ctx.Err() != nil {
				return // Leave, Stop or a new look
			}
		}
		var refused tailcatRefused
		if errors.As(err, &refused) {
			t.logf("%v", err)
			t.set(protocol.TailcatFailed, err.Error())
			return
		}
		if time.Since(began) > stableAfter {
			failures = 0
		}
		failures++
		t.logf("%v (%d in a row)", err, failures)
		if limit := (account.Settings{}).RestartLimit(); failures > limit {
			t.set(protocol.TailcatFailed, fmt.Sprintf("gave up after %d attempts: %v", failures, err))
			return
		}
		t.set(protocol.TailcatWaiting, err.Error())
		select {
		case <-ctx.Done():
		case <-time.After(restartDelay(failures)):
		}
	}
}

// next finds the process or starts one. ask says why the user must be asked.
// Then it is certain that there is no process.
func (t *TailcatTunnel) next(ctx context.Context, lookup *bool) (id proc.ID, ask string, err error) {
	s, err := t.cfg.Get(t.id)
	if err != nil {
		return id, "", tailcatRefused{err}
	}
	if id, err = t.find(); err != nil {
		return proc.ID{}, "", tailcatRefused{err}
	}
	if t.cfg.mustAsk(s, t.cfg.Protection()) {
		ask = "a kill switch is on that was not there when the user said yes, so it does not run"
	} else if s.Relay == nil && id.PID == 0 && !*lookup {
		ask = "its relay is not known, and only a start by the user may ask for it"
	}
	if ask != "" {
		if err := t.end(); err != nil {
			return proc.ID{}, "", tailcatRefused{err}
		}
		return proc.ID{}, ask, nil
	}
	if id.PID != 0 {
		t.logf("found process %d", id.PID)
		return id, "", nil
	}
	if err := t.cfg.TUN(ctx); err != nil {
		return id, "", tailcatRefused{err}
	}
	if err := t.cfg.Check(s); err != nil {
		return id, "", tailcatRefused{err}
	}
	if s.Relay == nil {
		// Only once for each yes, also if it fails.
		*lookup = false
		if err := t.lookup(ctx, &s); err != nil {
			return id, "", tailcatRefused{err}
		}
		if cat.Insecure(s.Relay) {
			return id, "TLS does not check who its relay is, and the question could not say that yet", t.forget()
		}
	}
	*lookup = false
	c, err := t.config(s)
	if err != nil {
		return id, "", tailcatRefused{err}
	}
	if err := t.closeToTailnets(); err != nil {
		return id, "", err
	}
	// That and the question for the relay took some time.
	if ctx.Err() != nil {
		return id, "", ctx.Err()
	}
	if t.cfg.mustAsk(s, t.cfg.Protection()) {
		return id, "a kill switch was turned on during the start", t.forget()
	}
	if err := t.cleanRelays(); err != nil {
		return id, "", fmt.Errorf("the files that close the UDP ports of SOCKS5 to the tailnets: %w", err)
	}
	if id, err = t.launch(c); err == nil {
		t.logf("started process %d", id.PID)
	}
	return id, "", err
}

// closeToTailnets returns nil once no tailnet can reach the ports, as far as
// it can be known at all.
func (t *TailcatTunnel) closeToTailnets() error {
	err := t.cfg.Follows()
	if err == nil {
		err = t.cfg.closeAndWait(nil, func() error { return nil })
	}
	if err != nil {
		return fmt.Errorf("the tunnel does not start, because it is not certain that its ports are closed to every tailnet: %w", err)
	}
	return nil
}

// FollowsReach is nil if this account has no daemon, or one that follows the
// policy that this layer writes. It also says whether the kill switch is on,
// or may be.
func (i *Instance) FollowsReach() (killSwitch bool, err error) {
	p, err := i.find()
	i.mu.Lock()
	name, want, o := i.acc.Name, i.reach(), i.acc.Options
	i.mu.Unlock()
	switch {
	case err != nil:
		return true, fmt.Errorf("the account %q: %w", name, err)
	case p.PID != 0 && p.Reach != want:
		err = fmt.Errorf("the account %q is about to be started again with other ports. Try again in a moment, or stop it", name)
	}
	return o.KillSwitch || p.PID != 0 && p.Options.KillSwitch, err
}

func (t *TailcatTunnel) errorFile() string { return filepath.Join(t.dir, "error.log") }

// launch starts a process. It does nothing until it gets its Config, and that
// comes after the record. If the layer dies in between, it ends.
func (t *TailcatTunnel) launch(c cat.Config) (id proc.ID, err error) {
	if _, err := proc.BootID(); err != nil {
		return id, err // Identify would fail below
	}
	// Only its last words, which have no secrets, see package cat.
	errOut, err := os.OpenFile(t.errorFile(), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return id, err
	}
	defer errOut.Close()
	cmd := exec.Command(t.cfg.Program, cat.Run, cat.DirArg+t.dir, cat.SocketArg+t.socket)
	cmd.Dir, cmd.Stderr = t.dir, errOut
	cmd.Env, _ = t.cfg.env()
	proc.Detach(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return id, err
	}
	defer in.Close()
	if err := cmd.Start(); err != nil {
		return id, fmt.Errorf("tailsocks-cat could not be started: %w", err)
	}
	id, err = proc.Identify(cmd.Process.Pid)
	var b []byte
	if err == nil {
		b, err = json.Marshal(id)
	}
	if err == nil {
		err = account.WriteFile(t.pidFile(), b)
	}
	if err == nil {
		if err = json.NewEncoder(in).Encode(c); err == nil {
			go cmd.Wait() // collect it, so that it does not stay as a zombie
			return id, nil
		}
		err = errors.New("the settings could not be given to it")
	}
	in.Close() // without all of its Config it ends, if it has not already
	cmd.Process.Kill()
	cmd.Wait()
	return proc.ID{}, fmt.Errorf("tailsocks-cat did not start: %w%s", err, t.lastWords())
}

// lastWords returns what the process has said at its end.
func (t *TailcatTunnel) lastWords() string {
	f, err := os.Open(t.errorFile())
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if text := cat.Clean(string(b)); err == nil && text != "" {
		return ": " + text
	}
	return ""
}

// follow shows the process's state until it ends, or ctx does. It never takes
// a lost connection for the end of the process.
func (t *TailcatTunnel) follow(ctx context.Context, id proc.ID) error {
	silent := time.Now()
	t.set(protocol.TailcatStarting, "")
	for ctx.Err() == nil {
		said, err := t.read(ctx, id)
		if ctx.Err() != nil {
			break
		}
		alive, aliveErr := id.Alive()
		if aliveErr != nil {
			return fmt.Errorf("%w: process %d: %w", errTailcatUnknown, id.PID, aliveErr)
		}
		if !alive {
			return fmt.Errorf("tailsocks-cat has ended%s", t.lastWords())
		}
		if said {
			silent = time.Now()
		}
		problem := ""
		if time.Since(silent) > tailcatSilent {
			problem = fmt.Sprintf("process %d runs but does not say its state: %v", id.PID, err)
		}
		// Whatever it said before may not be so any more.
		t.set(protocol.TailcatStarting, problem)
		select {
		case <-ctx.Done():
		case <-time.After(tailcatAgain):
		}
	}
	return ctx.Err()
}

var errTailcatUnknown = tailcatRefused{errors.New("it is not known whether TailCat runs")}

// read shows what the process says until the connection ends.
func (t *TailcatTunnel) read(ctx context.Context, id proc.ID) (said bool, err error) {
	dialCtx, cancel := context.WithTimeout(ctx, unrecordedTimeout)
	conn, err := ipc.Dial(dialCtx, t.socket)
	cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	in := bufio.NewScanner(conn)
	in.Buffer(make([]byte, 0, 1024), 16<<10)
	for in.Scan() {
		var st cat.Status
		if json.Unmarshal(in.Bytes(), &st) != nil {
			return said, errors.New("its answer cannot be understood")
		}
		if st.PID != id.PID {
			return said, fmt.Errorf("another process, %d, answers for it", st.PID)
		}
		said = true
		if ctx.Err() == nil {
			t.setStatus(tailcatState(st.State), cat.Clean(st.Error), st)
		}
	}
	if err = in.Err(); err == nil {
		err = io.ErrUnexpectedEOF
	}
	return said, err
}

// tailcatState never shows an unknown state as a good one.
func tailcatState(state string) string {
	switch state {
	case cat.StateConnected:
		return protocol.TailcatConnected
	case cat.StateNoAnswer:
		return protocol.TailcatNoAnswer
	case cat.StateServing:
		return protocol.TailcatServing
	}
	return protocol.TailcatStarting
}

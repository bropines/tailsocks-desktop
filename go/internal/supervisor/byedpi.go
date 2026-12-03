package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// ByeDPI is a SOCKS5 proxy on 127.0.0.1 that makes the connections itself, in
// a way that some censors do not recognise. An account that uses it has its
// own process of it, as its control proxy. The flags are per account, and so
// is the decision to run it; a shared process would have to outlive some
// accounts and end with others. What it gets is in byedpi.go of account.
//
// What tailscaled sends through it. It is a SOCKS5 proxy in ALL_PROXY, so
// everything at the top of controlproxy.go is true for it: control, the relays
// (DERP) over TCP, questions to 100.100.100.100 that are passed on over TCP
// or DoH without a protected exit node, and the targets of Serve. Never what
// programs send through the account's proxies (useRoutesOff).
//
// Beside an exit node that the kill switch protects, ByeDPI opens nothing that
// tailscaled would not open directly without it:
//   - Programs' connections are dialed by tsdial.UserDial. Through the exit
//     node that is netstack. What the guard allows directly goes through a
//     plain net.Dialer, because useRoutesOff leaves tsdial without routes.
//     Neither looks at ALL_PROXY.
//   - The DNS forwarder uses UserDial while the guard enforces
//     (forwarder.getDialerType). What it asks directly (KillSwitchDNS) would
//     use SystemDial, and so would the proxies' own lookups: launch takes that
//     permission away with any SOCKS5 control proxy.
//   - What is left is SystemDial and netns.NewDialer: control, DERP and its
//     fallback for names, Serve's targets and the port mapper. They always go
//     around the exit node. ALL_PROXY only replaces their last step, with the
//     same target. ByeDPI looks up a relay's name with the system, as
//     tailscaled does without a proxy.
//
// So the feature needs no new permission and stays available with the kill
// switch. Its sockets are not marked or bound, like those of any program. With
// TUN they take the tunnel or are blocked with everything else: no rule lets
// ByeDPI out around it. TUN's own tailscaled never uses it.
//
// Private addresses, *.ts.net and the other privateZones never go through it
// (byeDPIPath), nor does an own control server with a private name. NO_PROXY
// cannot say "a name without a dot", so the Docker name of another relay or
// of a target of Serve still goes through it.
//
// It has no password: it knows only SOCKS5's "no authentication".
// So any program and any user of this computer can connect through it as this
// user. They can connect to the internet anyway, but a firewall with rules for
// each user or program sees ByeDPI. The tailnets cannot reach it: its port is
// one of account.AllPorts, which every policy closes (reach.go), and it takes
// no UDP, see account.ByeDPIArgs. After it is turned off its port stays closed
// like that of a proxy (closedports.go).
//
// Its life:
//   - launch starts it before tailscaled, and stopLocked ends it after that.
//     If it does not start, tailscaled is not started either.
//   - It outlives the layer. The next one finds it by byedpi.json: PID, start
//     time and boot. If that cannot tell, nothing is started or ended. One that
//     was started but not recorded keeps its port, so nothing else starts.
//   - If it ends by itself, it is started again (byeDPILoop), as often as
//     tailscaled would be. tailscaled goes on meanwhile and afterwards. Its
//     proxy stays the port on which nobody listens, so it cannot connect to
//     its control server, instead of going around ByeDPI.
//   - A running one is kept until its account is stopped or the options
//     change, also after an update of this package. It keeps its program and
//     so the meaning of its flags. Only one that was started without -U is
//     replaced.
//   - If no file descriptors are left, it closes new connections and goes on.
//     For that it keeps two in reserve. It also raises its own limit, within
//     the hard one of the system. One older than its commit eac5001 ends, and
//     so can this one if a connection goes away at that very moment.

const (
	byeDPIName = "ciadpi" // what its Makefile calls it

	// Its exit code -2, if it does not take the flags.
	byeDPIRefused = 0xfe
)

// byeDPIEvery is how often to look whether it still runs, only while its
// tailscaled does. byeDPIStart is how long it may take to start, and then to
// end if it did not. Only tests change them.
var (
	byeDPIEvery = 5 * time.Second
	byeDPIStart = 5 * time.Second
)

// byeDPIGrace is how long a program may take to end after SIGTERM, before it
// is ended by force. ByeDPI has no state that needs time. All that its handler
// does is shutdown of its listening socket. On macOS that does nothing to such
// a socket, and its loop goes on after the interrupted poll: it keeps
// listening, so waiting would only make each stop slower. On Linux it should
// end there. The user's own program may do something else on SIGTERM.
func byeDPIGrace(own string) time.Duration {
	if runtime.GOOS == "darwin" && own == "" {
		return 0
	}
	return time.Second
}

var errByeDPIUnknown = errors.New("it is not certain which process is this account's ByeDPI")

// byeDPIWant is what decides whether a running one can stay. Keep it
// comparable.
type byeDPIWant struct {
	Port    int    `json:"port"`
	Flags   string `json:"flags,omitempty"`
	NoIPv6  bool   `json:"no_ipv6,omitempty"`
	Program string `json:"program,omitempty"`
	// NoUDP is always true now. One from before -U must be replaced: the
	// tailnet can use its UDP ports.
	NoUDP bool `json:"no_udp"`
}

func wantByeDPI(o account.Options) byeDPIWant {
	return byeDPIWant{o.ByeDPIPort, o.ByeDPIFlags, o.ByeDPINoIPv6, o.ByeDPIProgram, true}
}

// byeDPIRun is byedpi.json.
type byeDPIRun struct {
	proc.ID
	Want byeDPIWant `json:"want"`
	// What it really runs with, see protocol.ByeDPI.
	BuiltIn bool     `json:"built_in,omitempty"`
	Ignored []string `json:"ignored,omitempty"`
	// LogFrom is where its messages begin in the log.
	LogFrom int64 `json:"log_from,omitempty"`
}

func (i *Instance) byeDPIFile() string { return filepath.Join(i.cfg.Dir(i.acc.ID), "byedpi.json") }

// ByeDPILog is small unless the user's flags turn on its messages.
func (i *Instance) ByeDPILog() string {
	return filepath.Join(i.cfg.Dir(i.acc.ID), "logs", "byedpi.log")
}

// byeDPIPath is the controlPath through ByeDPI.
func byeDPIPath(env []string, u *url.URL, port int) controlPath {
	var direct []string
	for _, p := range privateNets {
		direct = append(direct, p.String())
	}
	for _, zone := range privateZones {
		direct = append(direct, "*."+zone) // also the zone itself
	}
	proxy := "socks5://" + addr(port)
	c := controlPath{inUse: proxy, socks: true}
	if host := u.Hostname(); privateHost(host) {
		direct = append(direct, host)
		c.inUse = ""
	}
	list := strings.Join(direct, ",")
	c.env = append(env, "ALL_PROXY="+proxy, "NO_PROXY="+list, "no_proxy="+list, useRoutesOff)
	return c
}

// bundledByeDPI is the program of this package, or "". It can only be next to
// tailscaled.
func (c *Config) bundledByeDPI() string {
	path := filepath.Join(filepath.Dir(c.Tailscaled), byeDPIName)
	if windows {
		path += ".exe"
	}
	if !filepath.IsAbs(path) || checkProgram(path) != nil {
		return ""
	}
	return path
}

func checkProgram(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file", path)
	}
	if !windows && fi.Mode()&0o111 == 0 {
		return fmt.Errorf("%s is not a program: you may not run it", path)
	}
	return nil
}

// byeDPIProgram returns the full path of what to start: the user's program, or
// this package's if there is none.
func (c *Config) byeDPIProgram(own string) (string, error) {
	if own == "" {
		if path := c.bundledByeDPI(); path != "" {
			return path, nil
		}
		return "", errors.New("this package has no ByeDPI: choose its program in the settings, or turn ByeDPI off")
	}
	path, err := account.CheckByeDPIProgram(own) // accounts.json may have been edited
	if err == nil {
		err = checkProgram(path)
	}
	if err != nil {
		return "", fmt.Errorf("the program for ByeDPI cannot be used, choose another one or turn ByeDPI off: %w", err)
	}
	return path, nil
}

// ByeDPIChange changes only the fields that are present. The values come from
// account.CheckByeDPIFlags and account.CheckByeDPIProgram.
type ByeDPIChange struct {
	On      *bool
	Flags   *string
	NoIPv6  *bool
	Program *string
}

// SetByeDPI is SetOptions for these settings. freePort is only called when
// ByeDPI is turned on. Without a program it stays off.
func (i *Instance) SetByeDPI(c ByeDPIChange, freePort func() (int, error), record func(account.Options) error) error {
	var refused error
	err := i.SetOptions(func(o *account.Options) {
		next := *o
		if c.Flags != nil {
			next.ByeDPIFlags = *c.Flags
		}
		if c.NoIPv6 != nil {
			next.ByeDPINoIPv6 = *c.NoIPv6
		}
		if c.Program != nil {
			next.ByeDPIProgram = *c.Program
		}
		on := next.ByeDPIPort != 0
		starts := c.On != nil && *c.On && !on
		if c.On != nil && !*c.On {
			next.ByeDPIPort = 0
		} else if starts || on && next.ByeDPIProgram != o.ByeDPIProgram {
			if _, refused = i.cfg.byeDPIProgram(next.ByeDPIProgram); refused != nil {
				refused = fmt.Errorf("%w: nothing was changed, because %w", ErrState, refused)
			}
		}
		if refused == nil && starts {
			next.ByeDPIPort, refused = freePort()
		}
		if refused == nil {
			*o = next
		}
	}, record)
	if refused != nil {
		return refused
	}
	return err
}

// addByeDPI needs mu.
func (i *Instance) addByeDPI(v *protocol.Account, bundled bool) {
	s := i.byeDPI
	s.State = cmp.Or(s.State, protocol.ByeDPIStopped)
	s.Ignored = slices.Clone(s.Ignored)
	s.Bundled = bundled
	if i.acc.Options.ByeDPIPort != 0 {
		s.Addr = addr(i.acc.Options.ByeDPIPort)
	}
	v.ByeDPI = &s
}

func (i *Instance) setByeDPI(s protocol.ByeDPI) {
	i.update(func(*protocol.Account) { i.byeDPI = s })
}

func byeDPIProblemCode(err error, fallback string) string {
	if code := reason.Of(err); code != "" {
		return code
	}
	if errors.Is(err, errByeDPIUnknown) {
		return protocol.ReasonByeDPIProcess
	}
	return fallback
}

// findByeDPI returns the process from byedpi.json, which is zero if none runs.
func (i *Instance) findByeDPI() (p byeDPIRun, err error) {
	b, err := os.ReadFile(i.byeDPIFile())
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	alive := false
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err == nil && (p.PID <= 0 || p.Started == "") {
		err = errors.New("it names no process")
	}
	if err == nil {
		alive, err = p.Alive()
	}
	if err != nil {
		err = fmt.Errorf("%w, so TailSocks neither starts nor ends one. End the ByeDPI of TailSocks or restart the computer. "+
			"If this stays so, delete %s: %w", errByeDPIUnknown, i.byeDPIFile(), err)
		i.setByeDPI(protocol.ByeDPI{
			State:       protocol.ByeDPIUnknown,
			Problem:     err.Error(),
			ProblemCode: byeDPIProblemCode(err, protocol.ReasonByeDPIProcess),
		})
		return byeDPIRun{}, err
	}
	if !alive {
		return byeDPIRun{}, nil
	}
	return p, nil
}

// stopByeDPI ends it, also if it is turned off. Nothing may start one
// meanwhile.
func (i *Instance) stopByeDPI() error {
	if err := i.endByeDPI(); err != nil {
		return err
	}
	i.mu.Lock()
	shown := i.byeDPI.State != ""
	i.mu.Unlock()
	if shown {
		i.setByeDPI(protocol.ByeDPI{})
	}
	return nil
}

// endByeDPI is stopByeDPI for another one that comes next: without an error
// what is shown stays.
func (i *Instance) endByeDPI() error {
	p, err := i.findByeDPI()
	if err != nil {
		return err
	}
	if p.PID != 0 {
		if err := p.Stop(byeDPIGrace(p.Want.Program)); err != nil {
			err = fmt.Errorf("could not end ByeDPI, process %d: %w", p.PID, err)
			i.setByeDPI(protocol.ByeDPI{
				State:       protocol.ByeDPIUnknown,
				Problem:     err.Error(),
				ProblemCode: byeDPIProblemCode(err, protocol.ReasonByeDPIStop),
			})
			return err
		}
		i.logf("ended ByeDPI, process %d", p.PID)
	}
	if err := os.Remove(i.byeDPIFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// giveUpByeDPI ends it when its account is not started again, and keeps the
// reason if that was ByeDPI.
func (i *Instance) giveUpByeDPI() {
	i.mu.Lock()
	last := i.byeDPI
	i.mu.Unlock()
	if err := i.stopByeDPI(); err != nil {
		i.logf("%v", err)
	} else if last.State == protocol.ByeDPIWaiting {
		last.State = protocol.ByeDPIFailed
		i.setByeDPI(last)
	}
}

// ensureByeDPI returns the running one that these options want, and starts it
// if necessary. Any other one is ended first. Without ByeDPI in the options it
// returns a zero process. The port must be closed to the tailnets, see
// closeToTailnet.
func (i *Instance) ensureByeDPI(o account.Options) (byeDPIRun, error) {
	want := wantByeDPI(o)
	if want.Port == 0 {
		return byeDPIRun{}, i.stopByeDPI()
	}
	p, err := i.findByeDPI()
	if err != nil {
		return p, err
	}
	if p.PID == 0 || p.Want != want {
		if err := i.endByeDPI(); err != nil {
			return byeDPIRun{}, err
		}
		if p, err = i.launchByeDPI(want); err != nil {
			i.setByeDPI(protocol.ByeDPI{
				State:       protocol.ByeDPIWaiting,
				Problem:     err.Error(),
				ProblemCode: byeDPIProblemCode(err, protocol.ReasonByeDPIStart),
			})
			return byeDPIRun{}, err
		}
		i.logf("started ByeDPI, process %d on port %d", p.PID, want.Port)
	}
	i.setByeDPI(protocol.ByeDPI{State: protocol.ByeDPIRunning, BuiltIn: p.BuiltIn, Ignored: p.Ignored})
	return p, nil
}

// launchByeDPI tries the user's flags, and then the built-in ones if ByeDPI
// has refused those, as on Android.
func (i *Instance) launchByeDPI(want byeDPIWant) (byeDPIRun, error) {
	if _, err := proc.BootID(); err != nil {
		return byeDPIRun{}, err // Identify would fail below
	}
	program, err := i.cfg.byeDPIProgram(want.Program)
	if err != nil {
		return byeDPIRun{}, noByeDPIProgram(err)
	}
	// Also because on Windows ByeDPI could listen on a port that is in use.
	if err := portFree("port of ByeDPI", want.Port); err != nil {
		return byeDPIRun{}, fmt.Errorf("%w. If that is a ByeDPI of TailSocks, end it. Otherwise turn ByeDPI off and on: it then gets another port", err)
	}
	if err := os.MkdirAll(filepath.Dir(i.ByeDPILog()), 0o700); err != nil {
		return byeDPIRun{}, err
	}
	flags, ignored, builtIn := account.ChooseByeDPI(want.Flags)
	if _, err := account.CheckByeDPIFlags(want.Flags); err != nil { // saved before this check
		i.logf("ByeDPI gets the flags %q instead of %q: %v", flags, want.Flags, err)
	} else if len(ignored) > 0 {
		i.logf("ByeDPI does not get these flags, only those for the connections themselves are accepted: %q", ignored)
	}
	p := byeDPIRun{Want: want, BuiltIn: builtIn, Ignored: ignored}
	refused, err := i.startByeDPI(program, flags, &p)
	if refused && !builtIn {
		i.logf("ByeDPI refused the flags %q, so it is started with the built-in ones (%s): %v", flags, account.DefaultByeDPI, err)
		p = byeDPIRun{Want: want, BuiltIn: true, Ignored: append(ignored, flags...)}
		_, err = i.startByeDPI(program, strings.Fields(account.DefaultByeDPI), &p)
	}
	return p, err
}

// startByeDPI returns when the program answers as a SOCKS5 proxy. It records
// p with the new process. After an error there is no process and no record.
// refused says that the program did not take the flags.
func (i *Instance) startByeDPI(program string, flags []string, p *byeDPIRun) (refused bool, err error) {
	if err := logfile.Trim(i.ByeDPILog(), logfile.MaxSize); err != nil {
		i.logf("%v", err)
	}
	lf, err := os.OpenFile(i.ByeDPILog(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	defer lf.Close() // the program has its own handle

	// What is in the log already is not the reason if it ends.
	p.LogFrom = 0
	if fi, err := lf.Stat(); err == nil {
		p.LogFrom = fi.Size()
	}

	// The path is absolute, so nothing is looked up, and there is no shell.
	c := exec.Command(program, account.ByeDPIArgs(p.Want.Port, p.Want.NoIPv6, flags)...)
	c.Dir, c.Env = i.cfg.Dir(i.acc.ID), byeDPIEnviron(i.cfg.environ())
	c.Stdout, c.Stderr = lf, lf
	proc.Detach(c)
	if err := c.Start(); err != nil {
		return false, fmt.Errorf("could not start ByeDPI: %w", err)
	}
	// As in launch: until it is recorded, every error must end it.
	p.ID, err = proc.Identify(c.Process.Pid)
	ended := make(chan int, 1) // its exit code
	go func() {
		c.Wait()
		ended <- c.ProcessState.ExitCode()
	}()
	var b []byte
	if err == nil {
		b, err = json.Marshal(p)
	}
	if err == nil {
		err = account.WriteFile(i.byeDPIFile(), b)
	}
	if err == nil {
		err = waitForSOCKS5(p.Want.Port, ended)
	}
	if err == nil {
		return false, nil
	}
	c.Process.Kill() // nothing, if it has ended
	var code int
	select {
	case code = <-ended:
	case <-time.After(byeDPIStart):
		// The record stays, so the next try ends it, or says why not.
		return false, fmt.Errorf("ByeDPI did not work and does not end, process %d: %w", p.PID, err)
	}
	if rerr := os.Remove(i.byeDPIFile()); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		i.logf("%v", rerr) // its process is certainly gone
	}
	p.ID = proc.ID{}
	var exited exitedError
	if errors.As(err, &exited) || errors.Is(err, proc.ErrGone) {
		return byte(code) == byeDPIRefused, fmt.Errorf("ByeDPI ended at once with the code %d%s", code, lastLine(i.ByeDPILog(), p.LogFrom))
	}
	return false, err
}

// byeDPIEnviron leaves out what ByeDPI reads as a plugin of Shadowsocks:
// SS_PLUGIN_OPTIONS would replace all of its arguments, and SS_LOCAL_PORT its
// port.
func byeDPIEnviron(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(s string) bool {
		return strings.HasPrefix(strings.ToUpper(s), "SS_")
	})
}

type exitedError struct{}

func (exitedError) Error() string { return "the program has ended" }

// waitForSOCKS5 returns nil once the port answers. It puts an exit code that
// it has read back.
func waitForSOCKS5(port int, ended chan int) error {
	var err error
	for end := time.Now().Add(byeDPIStart); time.Now().Before(end); {
		err = greetSOCKS5(port)
		wait := 20 * time.Millisecond
		if err == nil {
			wait = 0
		}
		select {
		case code := <-ended:
			ended <- code
			return exitedError{}
		case <-time.After(wait):
		}
		if err == nil {
			return nil
		}
	}
	return fmt.Errorf("the program did not answer as a SOCKS5 proxy without a password on port %d within %v, so it was ended. "+
		"It must be ByeDPI (ciadpi), and its flags must let it start: %w", port, byeDPIStart, err)
}

// greetSOCKS5 asks for a connection without a password, and for nothing else.
func greetSOCKS5(port int) error {
	c, err := net.DialTimeout("tcp", addr(port), time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	answer := make([]byte, 2)
	if _, err = c.Write([]byte{5, 1, 0}); err == nil {
		_, err = io.ReadFull(c, answer)
	}
	if err == nil && (answer[0] != 5 || answer[1] != 0) {
		err = fmt.Errorf("unexpected answer %v", answer)
	}
	return err
}

// byeDPILoop keeps ByeDPI running next to a tailscaled that uses it. After it
// has given up, tailscaled goes on without a way to its control server.
func (i *Instance) byeDPILoop(ctx context.Context, o account.Options) {
	if o.ByeDPIPort == 0 {
		return
	}
	for failures := 0; ctx.Err() == nil; {
		began := time.Now()
		p, err := i.ensureByeDPI(o)
		if err == nil {
			if err = waitForEnd(ctx, p.ID); ctx.Err() != nil {
				return
			}
			// An older ByeDPI ends after "accept: Too many open files".
			err = reason.Because(protocol.ReasonByeDPIEnded, fmt.Errorf("%w%s", err, lastLine(i.ByeDPILog(), p.LogFrom)))
		}
		if errors.Is(err, errByeDPIUnknown) {
			err = fmt.Errorf("%w. TailSocks does not start it again until the account is started", err)
			i.logf("%v", err)
			i.setByeDPI(protocol.ByeDPI{
				State:       protocol.ByeDPIUnknown,
				Problem:     err.Error(),
				ProblemCode: byeDPIProblemCode(err, protocol.ReasonByeDPIProcess),
			})
			return
		}
		if time.Since(began) > stableAfter {
			failures = 0
		}
		failures++
		i.logf("ByeDPI: %v (%d in a row)", err, failures)
		code := byeDPIProblemCode(err, protocol.ReasonByeDPIStart)
		if limit := i.settings().RestartLimit(); limit > 0 && failures > limit {
			i.setByeDPI(protocol.ByeDPI{
				State:       protocol.ByeDPIFailed,
				Problem:     fmt.Sprintf("gave up after %d attempts: %v. Stop the account and start it again, or change the settings of ByeDPI", failures, err),
				ProblemCode: code,
			})
			return
		}
		i.setByeDPI(protocol.ByeDPI{State: protocol.ByeDPIWaiting, Problem: err.Error(), ProblemCode: code})
		select {
		case <-ctx.Done():
		case <-time.After(restartDelay(failures)):
		}
	}
}

// waitForEnd never returns nil. An older layer may have started the process,
// so it can only be asked for, with a cheap call to the system.
func waitForEnd(ctx context.Context, id proc.ID) error {
	for {
		alive, err := id.Alive()
		if err != nil {
			return fmt.Errorf("%w: %w", errByeDPIUnknown, err)
		}
		if !alive {
			return errors.New("it ended by itself")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(byeDPIEvery):
		}
	}
}

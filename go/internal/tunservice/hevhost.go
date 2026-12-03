package tunservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// HevBase is the part of a HevSystem that is the same on every system: hev's
// process, its configuration and the commands of the plan. A system adds its
// guard. Nothing of it has run outside tests (docs/TUN-TESTS.md).
type HevBase struct {
	// Program is the full path of hev-socks5-tunnel. Whoever can replace it
	// runs as root, so Check must make sure that only an administrator can.
	Program string
	Dir     string // the service's folder, only for root
	Tun     string
	GUID    string
	Steps   hev.Plan
	// Check refuses a program that others than administrators can change.
	Check func(path string) error
	// Wrap comes before Program and its arguments and must become hev by
	// exec, so that the process stays the same: systemd-run --scope on
	// Linux, which puts hev into a scope of its own, outside the service's
	// cgroup that systemd ends with the service. Wrap[0] is a full path,
	// and Check is asked about it too.
	Wrap []string
	// Execd reports whether the process runs Program now, past the exec of
	// Wrap. It is needed with Wrap.
	Execd func(pid int) (bool, error)
	// Run is for tests: it replaces running the commands of the plan.
	Run func(c hev.Cmd) (string, error)
}

// HevProgram is hev's file name next to tailscaled, without ".exe".
const HevProgram = "hev-socks5-tunnel"

const (
	hevExecTimeout = 20 * time.Second
	hevStopGrace   = 5 * time.Second
	hevConfigFile  = "hev.yml"
	hevLogFile     = "hev.log"
	// hevOutFile has what hev and Wrap print, which is not in hev's log:
	// why it could not start. It is emptied at each start.
	hevOutFile  = "hev.out"
	hevExecWait = 5 * time.Second
	hevSaidMax  = 300
)

func (b *HevBase) Plan() hev.Plan { return b.Steps }

func (b *HevBase) Config(c hev.Config) hev.Config {
	c.TunName, c.GUID, c.LogFile = b.Tun, b.GUID, filepath.Join(b.Dir, hevLogFile)
	return c
}

// Exec runs a command of the plan. Its output is in the error.
func (b *HevBase) Exec(c hev.Cmd) error {
	_, err := b.Output(c)
	return err
}

// Output runs a command and returns what it printed.
func (b *HevBase) Output(c hev.Cmd) (string, error) {
	if b.Run != nil {
		return b.Run(c)
	}
	ctx, cancel := context.WithTimeout(context.Background(), hevExecTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Args[0], c.Args[1:]...)
	cmd.Stdin = strings.NewReader(c.Stdin)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		return text, fmt.Errorf("%w: %.300s", err, text)
	}
	return text, nil
}

// Start writes the configuration, which has the proxy's password, into the
// service's folder, and starts hev in a session of its own, so that it
// outlives the service like tailscaled does.
func (b *HevBase) Start(c hev.Config) (p Process, err error) {
	if err := c.Validate(); err != nil {
		return p, err
	}
	if b.Check != nil {
		if err := b.Check(b.Program); err != nil {
			return p, err
		}
	}
	path := filepath.Join(b.Dir, hevConfigFile)
	if err := account.WriteFile(path, c.YAML()); err != nil { // 0600
		return p, err
	}
	if err := logfile.Trim(c.LogFile, logfile.MaxSize); err != nil && !errors.Is(err, os.ErrNotExist) {
		return p, err
	}
	if len(b.Wrap) > 0 && b.Check != nil {
		if err := b.Check(b.Wrap[0]); err != nil {
			return p, err
		}
	}
	// A file, not a pipe: hev outlives the service, and a pipe would end
	// it with the service.
	// Appended, so what an earlier hev said before it ended survives its
	// restart; started afresh once it grows past 1 MiB.
	name := filepath.Join(b.Dir, hevOutFile)
	flag := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if fi, err := os.Stat(name); err == nil && fi.Size() > 1<<20 {
		flag |= os.O_TRUNC
	}
	out, err := os.OpenFile(name, flag, 0o600)
	if err != nil {
		return p, err
	}
	defer out.Close()
	args := append(slices.Clone(b.Wrap), b.Program, path)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = b.Dir
	cmd.Stdout, cmd.Stderr = out, out
	proc.Detach(cmd)
	if err := cmd.Start(); err != nil {
		return p, err
	}
	ended := make(chan struct{})
	go func() { // only reaps it; the service watches it by its ID
		cmd.Wait()
		close(ended)
	}()
	id, err := proc.Identify(cmd.Process.Pid)
	if err != nil {
		cmd.Process.Kill()
		return p, fmt.Errorf("hev started, but it cannot be told apart from later processes, so it was ended: %w", err)
	}
	if len(b.Wrap) > 0 {
		if err := b.waitExec(cmd.Process, ended); err != nil {
			return p, err
		}
	}
	return Process{id}, nil
}

// waitExec waits until Wrap has become hev. If Wrap ends instead, its words
// are the reason.
func (b *HevBase) waitExec(p *os.Process, ended <-chan struct{}) error {
	end := time.Now().Add(hevExecWait)
	for {
		select {
		case <-ended:
			return fmt.Errorf("%s ended before it started hev: %s", filepath.Base(b.Wrap[0]), b.Said())
		default:
		}
		ok, err := b.Execd(p.Pid)
		if err == nil && ok {
			return nil
		}
		if time.Now().After(end) {
			p.Kill()
			return fmt.Errorf("%s did not start hev within %v, so it was ended: %v %s", filepath.Base(b.Wrap[0]), hevExecWait, err, b.Said())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Said is the end of what hev (and Wrap) printed since the last start. It is
// HevSayer.
func (b *HevBase) Said() string {
	f, err := os.Open(filepath.Join(b.Dir, hevOutFile))
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 4*hevSaidMax)
	if st, err := f.Stat(); err == nil && st.Size() > int64(len(buf)) {
		f.Seek(st.Size()-int64(len(buf)), io.SeekStart)
	}
	n, _ := io.ReadFull(f, buf)
	text := strings.Join(strings.Fields(strings.ToValidUTF8(string(buf[:n]), "")), " ")
	if len(text) > hevSaidMax {
		text = "…" + strings.ToValidUTF8(text[len(text)-hevSaidMax:], "")
	}
	return text
}

func (b *HevBase) Alive(p Process) (bool, error) { return p.ID.Alive() }
func (b *HevBase) Stop(p Process) error          { return p.ID.Stop(hevStopGrace) }

// Link reports whether the tunnel is there and up.
func (b *HevBase) Link() (bool, error) {
	i, err := net.InterfaceByName(b.Tun)
	if err != nil {
		var ne *net.OpError
		if errors.As(err, &ne) || strings.Contains(err.Error(), "no such network interface") {
			return false, nil
		}
		return false, err
	}
	return i.Flags&net.FlagUp != 0, nil
}

// Dynamic has none by default.
func (b *HevBase) Dynamic() ([]hev.Step, error) { return nil, nil }

// hevScope is the Wrap that starts hev in a transient scope of its own, or
// nil without systemd-run. KillMode=control-group of tailsocks-tun.service
// ends every process in the service's cgroup with it, also one in a session
// of its own: hev ended with the service (VM run 03.12, case 7a), while on
// macOS and Windows it outlives it and the next service adopts it by its
// PID and start time. The unit keeps control-group for tailscaled, which
// must not outlive the service. systemd-run --scope moves itself into the
// scope and then execs hev, so the process, its PID and its start time stay
// the same. --collect lets systemd forget the scope also after a failure.
func hevScope(systemdRun string) []string {
	if systemdRun == "" {
		return nil
	}
	return []string{systemdRun, "--scope", "--quiet", "--collect", "--description=TailSocks TUN via hev", "--"}
}

// NoGuard is for a system whose guard is all in the plan's steps.
type NoGuard struct{}

func (NoGuard) Guard(HevGuard) error            { return nil }
func (NoGuard) Unguard() error                  { return nil }
func (NoGuard) Guarding(HevGuard) (bool, error) { return true, nil }

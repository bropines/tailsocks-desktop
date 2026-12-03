package tunservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"golang.org/x/sys/unix"
)

// The unit tailsocks-tun.service makes these folders.
const (
	Dir    = "/var/lib/tailsocks" // only for root
	Socket = "/run/tailsocks/service.sock"
	// AdminSocket answers the same, but only root can connect to it. So no
	// user can keep root's commands or our tailscaled waiting (ServeAll).
	AdminSocket = "/run/tailsocks/admin.sock"

	// DaemonSocket is the LocalAPI of our tailscaled. Who may do what there,
	// tailscaled decides (patch 82). Only root can change its folder.
	DaemonSocket = "/run/tailsocks/tailscaled.sock"
	tunName      = "tailsocks0"
	officialTUN  = "tailscale0"
	port         = "41642" // the official client has 41641

	stopGrace      = 10 * time.Second
	cleanupTimeout = 30 * time.Second
)

type linux struct {
	tailscaled string
	dir        string
	nft        // the block, see block_linux.go

	beforeRoutes atomic.Bool // for the next Start
}

// BeforeRoutes is RouteChoice.
func (l *linux) BeforeRoutes(allow bool) { l.beforeRoutes.Store(allow) }

// NewSystem returns the real computer. Reset and Boot must work even if
// tailscaled is already removed, so only Start and Cleanup need it.
func NewSystem(tailscaled, dir string) System {
	return &linux{tailscaled: tailscaled, dir: dir, nft: nft{lookup: new(atomic.Bool)}}
}

// Account reads /etc/passwd only. For a user of a directory service it
// returns "", and then a number that is used again goes unnoticed.
func (l *linux) Account(id string) (string, error) {
	if err := l.CheckUser(id); err != nil {
		return "", err
	}
	u, err := user.LookupId(id)
	if _, unknown := errors.AsType[user.UnknownUserIdError](err); unknown {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return u.Username, nil
}

func (l *linux) CheckUser(id string) error {
	n, err := strconv.ParseUint(id, 10, 32)
	if err != nil || n == 1<<32-1 || strconv.FormatUint(n, 10) != id { // -1 is nobody
		return fmt.Errorf("%.40q is not a user's number (UID)", id)
	}
	return nil
}

func (l *linux) Others(own int) ([]string, error) {
	found, err := daemons("/proc", own)
	if err != nil {
		return nil, err
	}
	// It also finds an official client with another program name.
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(all, func(i net.Interface) bool { return i.Name == officialTUN }) {
		found = append(found, "the network interface "+officialTUN)
	}
	if len(found) > 0 && !slices.ContainsFunc(found, func(f string) bool { return !l.ours(f) }) {
		return nil, fmt.Errorf("%w: %s", ErrLeftover, strings.Join(found, ", "))
	}
	return found, nil
}

// ours reports whether what daemons found, "NAME (PID N)", certainly runs
// our own tailscaled: the very file that Start runs, which only root can
// replace. Everything that is not certain is another client.
func (l *linux) ours(found string) bool {
	_, pid, ok := strings.Cut(strings.TrimSuffix(found, ")"), " (PID ")
	if _, err := strconv.Atoi(pid); !ok || err != nil {
		return false
	}
	exe, err := os.Readlink(filepath.Join("/proc", pid, "exe"))
	if err != nil {
		return false
	}
	// The kernel adds " (deleted)" after an update: then it is not the file
	// that Start runs now, and it is not known what it is.
	want, err := filepath.EvalSymlinks(l.tailscaled)
	return err == nil && exe == want
}

// Leftovers reads each process's start time and then looks at its program
// again: the number may belong to another process since the first look.
func (l *linux) Leftovers() (left []Process, err error) {
	found, err := daemons("/proc", 0)
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		if !l.ours(f) {
			continue
		}
		_, pid, _ := strings.Cut(strings.TrimSuffix(f, ")"), " (PID ")
		n, _ := strconv.Atoi(pid) // ours has read it
		id, err := proc.Identify(n)
		if errors.Is(err, proc.ErrGone) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("process %d: %w", n, err)
		}
		if l.ours(f) {
			left = append(left, Process{id})
		}
	}
	return left, nil
}

func (l *linux) command(ctx context.Context, owner string, args ...string) (*exec.Cmd, error) {
	// tailscaled ignores TS_LOGS_DIR unless it exists.
	home := filepath.Join(l.dir, "users", owner)
	logs := filepath.Join(home, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, l.tailscaled, args...)
	c.Dir = home
	c.Env = append(slices.DeleteFunc(os.Environ(), func(s string) bool {
		return strings.HasPrefix(s, "TS_") || strings.HasPrefix(s, "NOTIFY_SOCKET=")
	}), "TS_LOGS_DIR="+logs, "TS_NO_LOGS_NO_SUPPORT=true")
	return c, nil
}

// Cleanup only knows that the program ran: upstream's --cleanup also ends
// with 0 when something is left.
func (l *linux) Cleanup() error {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	c, err := l.command(ctx, "cleanup", "--cleanup", "--tun="+tunName, "--socket="+DaemonSocket)
	if err != nil {
		return err
	}
	c.WaitDelay = time.Second
	out, err := c.CombinedOutput()
	if err != nil {
		out = bytes.TrimSpace(out)
		return fmt.Errorf("%w: %.300q", err, out[bytes.LastIndexByte(out, '\n')+1:])
	}
	return nil
}

func (l *linux) Start(owner string, killSwitch, ssh bool) (p Process, err error) {
	ran := false
	defer func() {
		if err != nil && !ran {
			err = NotStarted(err)
		}
	}()
	if err := l.CheckUser(owner); err != nil {
		return p, err
	}
	if _, err := proc.BootID(); err != nil {
		return p, err // Identify would fail below
	}
	state := filepath.Join(l.dir, "users", owner, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		return p, err
	}
	c, err := l.command(context.Background(), owner,
		"--tun="+tunName, "--port="+port, "--statedir="+state, "--socket="+DaemonSocket)
	if err != nil {
		return p, err
	}
	c.Env = append(c.Env,
		// The owner may use LocalAPI like an operator, whatever the profile
		// says, but gets no rights of root from it (patch 82).
		"TS_LOCALAPI_OWNER="+owner,
	)
	if !ssh {
		// Tailscale SSH would let whoever controls the tailnet, so the owner,
		// log in here as root. Only an administrator can allow it (SSH).
		c.Env = append(c.Env, "TS_DISABLE_SSH_SERVER=1")
	}
	if killSwitch {
		// It asks us before it uses an exit node, see ExitNode (patch 84).
		c.Env = append(c.Env, "TS_EXIT_GUARD=1", "TS_EXIT_GATE="+AdminSocket)
		if l.beforeRoutes.Load() {
			c.Env = append(c.Env, "TS_EXIT_GUARD_BEFORE_ROUTES=1") // patch 93
		}
	}
	// Both are the journal's. A pipe of ours would end with us.
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	proc.Detach(c)
	if err := c.Start(); err != nil {
		return p, err
	}
	ran = true
	id, err := proc.Identify(c.Process.Pid)
	if err != nil {
		c.Process.Kill()
		c.Wait()
		return p, fmt.Errorf("tailscaled ended at once or cannot be watched: %w", err)
	}
	go c.Wait() // collect it, so that it does not stay as a zombie
	return Process{id}, nil
}

// Alive takes a record without a boot ID for an ended process: every version
// of this service has written one.
func (l *linux) Alive(p Process) (bool, error) {
	boot, err := proc.BootID()
	if err != nil || p.Boot != boot {
		return false, err
	}
	return p.ID.Alive()
}

func (l *linux) Stop(p Process) error {
	if alive, err := l.Alive(p); err != nil || !alive {
		return err
	}
	return p.ID.Stop(stopGrace)
}

// Listen lets every user connect: Identify and the owner decide what they may
// do. The caller must have the service's lock.
func Listen(path string) (net.Listener, error) { return listen(path, 0o666) }

// ListenAdmin lets only root connect. For a moment before its mode is set, the
// socket has the one that the umask leaves; a user who gets in then is still
// only a user.
func ListenAdmin(path string) (net.Listener, error) { return listen(path, 0o600) }

func listen(path string, mode os.FileMode) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, mode); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}

// Identify returns the user who connected. A socket that is handed on to
// another process still counts as theirs.
func Identify(c net.Conn) (p Peer, err error) {
	sc, ok := c.(syscall.Conn)
	if !ok {
		return p, errors.New("this is not a socket")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return p, err
	}
	var cred *unix.Ucred
	var cerr error
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return p, err
	}
	if cerr != nil {
		return p, cerr
	}
	return Peer{ID: strconv.FormatUint(uint64(cred.Uid), 10), Admin: cred.Uid == 0, PID: int(cred.Pid)}, nil
}

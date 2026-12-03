package tunmac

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
	"strconv"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"golang.org/x/sys/unix"
)

// Nothing in this file has run. It is the only code of the package that
// changes the system, and only tailsocks-service calls it, as root:
// docs/TUN-TESTS.md has the steps for a disposable VM.

const pfctlPath = "/sbin/pfctl"

type host struct{}

// NewHost returns the real computer.
func NewHost() Host { return host{} }

func (host) PFCtl(ctx context.Context, stdin string, args ...string) (string, string, error) {
	c := exec.CommandContext(ctx, pfctlPath, args...)
	c.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"} // its texts are read
	c.Stdin = bytes.NewReader([]byte(stdin))
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &out, &errOut
	c.WaitDelay = time.Second
	err := c.Run()
	return out.String(), errOut.String(), err
}

func (host) Lstat(path string) (Owner, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Owner{}, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return Owner{}, fmt.Errorf("%s: its owner is not known", path)
	}
	return Owner{UID: st.Uid, Mode: fi.Mode()}, nil
}

func (host) Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }

func (host) MkdirAll(path string, mode fs.FileMode) error { return os.MkdirAll(path, mode) }

func (host) Environ() []string { return os.Environ() }

// Launch gives the process a session of its own, so that launchd does not
// end it together with a service that has crashed: the next service finds it
// by its number and start time and goes on.
func (host) Launch(c Command) (id proc.ID, err error) {
	log, err := os.OpenFile(c.Log, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return id, tunservice.NotStarted(err)
	}
	defer log.Close()
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Env, cmd.Dir = c.Env, c.Dir
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if c.GID != 0 {
		// Root with this group and no others. pf sees the group at every
		// socket that the process opens.
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: 0, Gid: uint32(c.GID)}
	}
	if err := cmd.Start(); err != nil {
		return id, tunservice.NotStarted(err)
	}
	id, err = proc.Identify(cmd.Process.Pid)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return id, fmt.Errorf("tailscaled ended at once or cannot be watched: %w", err)
	}
	go cmd.Wait() // collect it, so that it does not stay as a zombie
	return id, nil
}

func (host) Run(ctx context.Context, c Command) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Env, cmd.Dir = c.Env, c.Dir
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

func (host) Identify(pid int) (proc.ID, error)          { return proc.Identify(pid) }
func (host) Alive(id proc.ID) (bool, error)             { return id.Alive() }
func (host) Stop(id proc.ID, grace time.Duration) error { return id.Stop(grace) }
func (host) Processes() ([]macProcess, error)           { return macProcesses() }

func (host) Account(uid string) (string, error) {
	u, err := user.LookupId(uid)
	if _, unknown := errors.AsType[user.UnknownUserIdError](err); unknown {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return u.Username, nil
}

// GroupName asks the system's directory service, which asks the computer's
// own directory and the network directories that it is bound to.
func (host) GroupName(gid int) (string, error) {
	g, err := user.LookupGroupId(strconv.Itoa(gid))
	if _, unknown := errors.AsType[user.UnknownGroupIdError](err); unknown {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if groupGone(askGroup, gid) {
		return "", nil
	}
	if g.Name == "" {
		return "without a name", nil
	}
	return g.Name, nil
}

// askGroup asks in a new process, which remembers nothing, see groupGone.
func askGroup(gid int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/usr/bin/dscacheutil", "-q", "group", "-a", "gid", strconv.Itoa(gid))
	c.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}
	c.WaitDelay = time.Second
	out, err := c.Output()
	return string(out), err
}

// LocalUsersWithGroup lists the computer's own directory with dscl, which
// only reads. There is no such list for a network directory that surely ends.
func (host) LocalUsersWithGroup(gid int) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/usr/bin/dscl", ".", "-list", "/Users", "PrimaryGroupID")
	c.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=C"}
	c.WaitDelay = time.Second
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("dscl: %w", err)
	}
	return usersWithGroup(string(out), gid)
}

func (host) UserGroups(uid string) ([]string, error) {
	u, err := user.LookupId(uid)
	if err != nil {
		return nil, err
	}
	groups, err := u.GroupIds()
	if err != nil {
		return nil, err
	}
	return append(groups, u.Gid), nil
}

// Boot is the system's own name for this run of the computer.
func (host) Boot() (string, error) {
	id, err := unix.Sysctl("kern.bootsessionuuid")
	if err == nil && id == "" {
		err = errors.New("the system's boot session ID is empty")
	}
	return id, err
}

// Listen makes the service's socket in a folder that only root can change.
// Every user may connect: Identify and the owner decide what they may do.
// The caller must have the service's lock.
func Listen(path string) (net.Listener, error) { return listen(path, 0o666) }

// ListenAdmin lets only root connect. For a moment before its mode is set, the
// socket has the one that the umask leaves; a user who gets in then is still
// only a user.
func ListenAdmin(path string) (net.Listener, error) { return listen(path, 0o600) }

func listen(path string, mode fs.FileMode) (net.Listener, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Whatever the service's umask is: users must get to the sockets in
	// it, and only root may change it.
	if err := os.Chown(dir, 0, 0); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		return nil, err
	}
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

// Identify returns the user who connected, as the kernel recorded it when
// the connection was made. Only root is an administrator here: a member of
// the group "admin" who has not used sudo has shown no password.
//
// The number of the process is only compared with that of the tailscaled
// that the service itself started, after the user is known to be root, so it
// never decides alone who the caller is.
func Identify(c net.Conn) (p tunservice.Peer, err error) {
	sc, ok := c.(syscall.Conn)
	if !ok {
		return p, errors.New("this is not a socket")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return p, err
	}
	var cred *unix.Xucred
	var pid int
	var cerr error
	if err := raw.Control(func(fd uintptr) {
		if cred, cerr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED); cerr == nil {
			pid, cerr = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
		}
	}); err != nil {
		return p, err
	}
	if cerr != nil {
		return p, cerr
	}
	const version = 0 // XUCRED_VERSION
	if cred.Version != version {
		return p, fmt.Errorf("the system reports the caller in form %d, which is not known", cred.Version)
	}
	return tunservice.Peer{ID: strconv.FormatUint(uint64(cred.Uid), 10), Admin: cred.Uid == 0, PID: pid}, nil
}

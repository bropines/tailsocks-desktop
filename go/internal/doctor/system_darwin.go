package doctor

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// network returns the kind of a network folder, or "" for a local disk.
func network(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	if st.Flags&unix.MNT_LOCAL != 0 {
		return "", nil
	}
	return unix.ByteSliceToString(st.Fstypename[:]), nil
}

// processes has their names with up to 16 letters.
func processes() (list []process, err error) {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	for _, k := range all {
		list = append(list, process{int(k.Proc.P_pid), unix.ByteSliceToString(k.Proc.P_comm[:])})
	}
	if len(list) == 0 {
		return nil, errors.New("the list of processes is empty")
	}
	return list, nil
}

// listeners always knows this user's processes. Whether it also knows those of
// others depends on the version of macOS, see listeners.go. They have no name.
func listeners(ctx context.Context) (all []listener, complete bool, err error) {
	// It also fails if it finds nothing.
	own, ownErr := output(ctx, "/usr/sbin/lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn")
	all = parseLsof(own)
	out, err := output(ctx, "/usr/sbin/netstat", "-na", "-p", "tcp")
	var list []listener
	if err == nil {
		list, err = parseNetstat(out)
	}
	if err == nil {
		return append(all, list...), true, nil
	}
	if len(all) == 0 {
		return nil, false, errors.Join(err, ownErr)
	}
	return all, false, nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = time.Second
	out, err := c.Output()
	return string(out), err
}

func installed() ([]string, error) {
	return exist(
		"/Applications/Tailscale.app",
		"/Library/LaunchDaemons/com.tailscale.tailscaled.plist",
		"/usr/local/bin/tailscaled",
		"/opt/homebrew/bin/tailscaled",
	)
}

package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// network returns the kind of a network folder, or "" for a local disk.
func network(path string) (string, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return "", err
	}
	switch uint32(st.Type) {
	case unix.NFS_SUPER_MAGIC:
		return "NFS", nil
	case unix.SMB_SUPER_MAGIC, unix.SMB2_SUPER_MAGIC, unix.CIFS_SUPER_MAGIC:
		return "SMB", nil
	case unix.AFS_SUPER_MAGIC, unix.AFS_FS_MAGIC:
		return "AFS", nil
	case unix.CEPH_SUPER_MAGIC:
		return "Ceph", nil
	case unix.V9FS_MAGIC:
		return "9P", nil
	case unix.FUSE_SUPER_MAGIC:
		return "", errors.New("it is on a FUSE file system, which may be local or not")
	}
	return "", nil
}

func processes() (list []process, err error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	first := false
	for _, n := range names {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
		if err != nil {
			continue // it has ended
		}
		first = first || pid == 1
		list = append(list, process{pid, strings.TrimSpace(string(b))})
	}
	if !first { // /proc is mounted with hidepid
		return list, errors.New("the system hides the processes of other users")
	}
	return list, nil
}

// listeners knows only the processes whose open files this user may see.
func listeners(ctx context.Context) (all []listener, complete bool, err error) {
	byInode := map[string][]int{}
	for _, name := range []string{"tcp", "tcp6"} {
		b, err := os.ReadFile("/proc/self/net/" + name)
		if name == "tcp6" && errors.Is(err, fs.ErrNotExist) {
			continue // without IPv6
		}
		if err != nil {
			return nil, false, err
		}
		list, inodes, err := parseProcNet(string(b))
		if err != nil {
			return nil, false, err
		}
		for n, l := range list {
			byInode[inodes[n]] = append(byInode[inodes[n]], len(all))
			all = append(all, l)
		}
	}
	list, _ := processes() // maybe not all, then some names are missing
	for _, p := range list {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		files, _ := filepath.Glob(fmt.Sprintf("/proc/%d/fd/*", p.pid))
		for _, f := range files {
			to, err := os.Readlink(f)
			if err != nil {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(to, "socket:["), "]")
			for _, n := range byInode[inode] {
				all[n].pid, all[n].process = p.pid, p.name
			}
		}
	}
	return all, true, nil
}

func installed() ([]string, error) {
	return exist(
		"/usr/sbin/tailscaled",
		"/usr/bin/tailscaled",
		"/usr/local/bin/tailscaled",
		"/usr/local/sbin/tailscaled",
		"/snap/bin/tailscale",
		"/run/current-system/sw/bin/tailscaled",
	)
}

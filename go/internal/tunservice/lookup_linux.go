package tunservice

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
)

// NOT CHECKED: nothing in this file has run. OpenLookup and CloseLookup are in
// block_lookup_linux.go.

const (
	lookupProgram = "tailsocks-lookup" // next to tailscaled
	toolTime      = 3 * time.Second
	netClass      = "/sys/class/net"
)

var _ Looker = (*linux)(nil)

// Profiles is in the --statedir that Start uses.
func (l *linux) Profiles(owner string) string {
	return filepath.Join(l.dir, "users", owner, "state", "profile-data")
}

func (l *linux) Network() (n netask.Network, err error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return n, err
	}
	var links []netask.Link
	tunnel := 0
	for _, i := range ifs {
		k := netask.Link{Name: i.Name, Index: i.Index, Tunnel: i.Name == tunName}
		k.Real = i.Flags&net.FlagUp != 0 && i.Flags&net.FlagRunning != 0 && isCard(netClass, i.Name)
		addrs, err := i.Addrs()
		if err != nil {
			return n, err // without its own addresses nothing is certain
		}
		for _, a := range addrs {
			if p, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(p.IP); ok {
					k.Addrs = append(k.Addrs, ip.Unmap())
				}
			}
		}
		if k.Tunnel {
			tunnel = k.Index
		}
		links = append(links, k)
	}
	rib, err := syscall.NetlinkRIB(syscall.RTM_GETROUTE, syscall.AF_UNSPEC)
	if err != nil {
		return n, fmt.Errorf("the routes: %w", err)
	}
	msgs, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return n, fmt.Errorf("the routes: %w", err)
	}
	var routes []netask.Route
	for _, m := range msgs {
		r, table, ok, err := parseRoute(m)
		if err != nil {
			return n, err
		}
		// Another table is used only for some packets. What counts of our
		// tunnel is every route into it: those are in a table of its own.
		if ok && (table == syscall.RT_TABLE_MAIN && r.Dst.Bits() == 0 || tunnel != 0 && r.Index == tunnel) {
			routes = append(routes, r)
		}
	}
	return netask.Find(links, routes, linkServers)
}

// isCard reports whether the kernel has a device, such as one on PCI or USB,
// behind this interface, and it is Ethernet, as Wi-Fi is too. Tunnels,
// bridges, bonds, VLANs and the interfaces of containers have none. A modem
// is another type.
func isCard(class, name string) bool {
	kind, err := os.ReadFile(filepath.Join(class, name, "type"))
	if err != nil || strings.TrimSpace(string(kind)) != "1" { // ARPHRD_ETHER
		return false
	}
	_, err = os.Stat(filepath.Join(class, name, "device"))
	return err == nil
}

// parseRoute reads a route from the kernel. ok is false for what is not an
// ordinary one.
func parseRoute(m syscall.NetlinkMessage) (r netask.Route, table int, ok bool, err error) {
	if m.Header.Type != syscall.RTM_NEWROUTE {
		return r, 0, false, nil
	}
	if len(m.Data) < syscall.SizeofRtMsg {
		return r, 0, false, errors.New("the kernel sent a route that is too short")
	}
	rt := (*syscall.RtMsg)(unsafe.Pointer(&m.Data[0]))
	any := netip.IPv4Unspecified()
	switch {
	case rt.Type != syscall.RTN_UNICAST || rt.Flags&syscall.RTM_F_CLONED != 0:
		return r, 0, false, nil
	case rt.Family == syscall.AF_INET6:
		any = netip.IPv6Unspecified()
	case rt.Family != syscall.AF_INET:
		return r, 0, false, nil
	}
	attrs, err := syscall.ParseNetlinkRouteAttr(&m)
	if err != nil {
		return r, 0, false, fmt.Errorf("a route: %w", err)
	}
	table = int(rt.Table)
	dst, hasOIF := any, false
	for _, a := range attrs {
		number := func() (uint32, error) {
			if len(a.Value) < 4 {
				return 0, errors.New("the kernel sent a route that is not understood")
			}
			return binary.NativeEndian.Uint32(a.Value), nil
		}
		var n uint32
		switch a.Attr.Type &^ 0xc000 { // without the flags for nested ones
		case syscall.RTA_DST:
			ip, is := netip.AddrFromSlice(a.Value)
			if !is || ip.Is4() != any.Is4() {
				return r, 0, false, errors.New("the kernel sent a route that is not understood")
			}
			dst = ip
		case syscall.RTA_OIF:
			n, err = number()
			r.Index, hasOIF = int(n), true
		case syscall.RTA_PRIORITY:
			n, err = number()
			r.Metric = uint64(n)
		case syscall.RTA_TABLE:
			n, err = number()
			table = int(n)
		case syscall.RTA_MULTIPATH:
			r.Many = true
		}
		if err != nil {
			return r, 0, false, err
		}
	}
	if !hasOIF {
		r.Many = true // such as a next hop that has its own number
	}
	if r.Dst, err = dst.Prefix(int(rt.Dst_len)); err != nil {
		return r, 0, false, fmt.Errorf("a route: %w", err)
	}
	return r, table, true, nil
}

// linkServers asks systemd-resolved and then NetworkManager for the servers
// of this one interface, not for those that the system uses now: TUN changes
// those. A program that is not there, or whose service does not run, is
// skipped. What is not understood is an error. There is no third way: DHCP
// clients keep their leases in formats of their own, and an old one looks
// like one that is in use.
func linkServers(l netask.Link) ([]netip.Addr, error) {
	if out, ok := tool("/usr/bin/resolvectl", "dns", l.Name); ok {
		servers, err := netask.ParseResolvectl(out, l)
		if err != nil || len(servers) > 0 {
			return servers, err
		}
	}
	if out, ok := tool("/usr/bin/nmcli", "-t", "-e", "no", "-f", "IP4.DNS,IP6.DNS", "device", "show", l.Name); ok {
		return netask.ParseNmcli(out, l)
	}
	return nil, nil // Find says that there are none
}

// tool runs a program of the system that only reads.
func tool(path string, args ...string) (out string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), toolTime)
	defer cancel()
	c := exec.CommandContext(ctx, path, args...)
	c.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "SYSTEMD_COLORS=0", "SYSTEMD_PAGER="}
	c.WaitDelay = time.Second
	b, err := c.Output()
	return string(b), err == nil
}

// RunLookup is Looker. The program has no arguments and no environment.
func (l *linux) RunLookup(ctx context.Context, question []byte) ([]byte, error) {
	path, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(l.tailscaled), lookupProgram))
	if err == nil {
		err = onlyRoot(path, rootOwned)
	}
	if err != nil {
		return nil, err
	}
	c := exec.CommandContext(ctx, path)
	c.Dir, c.Env = "/", []string{}
	return netask.Run(c, question)
}

// onlyRoot returns an error unless root alone can replace the file at path:
// it, and every folder above it. path must have no symbolic links.
func onlyRoot(path string, owned func(string) (fs.FileMode, bool, error)) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("%s is not a full, plain path", path)
	}
	for p := path; ; p = filepath.Dir(p) {
		mode, root, err := owned(p)
		switch {
		case err != nil:
			return err
		case p == path && !mode.IsRegular() || p != path && !mode.IsDir():
			return fmt.Errorf("%s is not what it must be", p)
		case !root || mode.Perm()&0o022 != 0:
			return fmt.Errorf("%s can be changed by others than root", p)
		case p == "/":
			return nil
		}
	}
}

func rootOwned(path string) (fs.FileMode, bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, false, err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return fi.Mode(), ok && st.Uid == 0, nil
}

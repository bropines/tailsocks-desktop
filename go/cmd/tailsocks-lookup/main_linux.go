package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"golang.org/x/sys/unix"
)

// NOT CHECKED: nothing in this file has run.

// nobody has no files and no rights.
const nobody = 65534

type which struct {
	network string
	server  netip.Addr
}

// sockets are all that the program can ever use: after open it has no right
// to make another one that the block lets out.
type sockets struct {
	index int // of the network interface

	mu  sync.Mutex
	fds map[which][]int
}

// open makes every socket as root, and then becomes nobody for good. The
// block's rule asks who made the socket, and its mark, which only root can
// set. SO_BINDTODEVICE keeps the packets out of the tunnel's route table.
//
// The change of the user without a new program also keeps other processes of
// nobody from tracing this one.
func open(q netask.Question) (netask.Dial, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("only the TUN service may start this program")
	}
	s := &sockets{index: q.Index, fds: map[which][]int{}}
	for _, server := range q.Servers {
		for _, network := range []string{"udp", "tcp"} {
			for range netask.Sockets {
				fd, err := socket(q.Interface, network, server)
				if err != nil {
					return nil, fmt.Errorf("a socket in the current network: %w", err)
				}
				w := which{network, server}
				s.fds[w] = append(s.fds[w], fd)
			}
		}
	}
	if err := drop(); err != nil {
		return nil, fmt.Errorf("the program could not give up its rights, so it asks nothing: %w", err)
	}
	return s.dial, nil
}

func socket(device, network string, server netip.Addr) (fd int, err error) {
	family, kind := unix.AF_INET, unix.SOCK_DGRAM
	if server.Is6() {
		family = unix.AF_INET6
	}
	if network == "tcp" {
		kind = unix.SOCK_STREAM
	}
	if fd, err = unix.Socket(family, kind|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0); err != nil {
		return -1, err
	}
	if err = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, netask.Mark); err == nil {
		err = unix.BindToDevice(fd, device)
	}
	if err == nil && family == unix.AF_INET6 {
		err = unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 1)
	}
	if err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

// drop changes all threads: package syscall does, package unix does not. It
// also loses every capability.
func drop() error {
	if err := syscall.Setgroups([]int{}); err != nil {
		return err
	}
	if err := syscall.Setresgid(nobody, nobody, nobody); err != nil {
		return err
	}
	if err := syscall.Setresuid(nobody, nobody, nobody); err != nil {
		return err
	}
	if os.Getuid() != nobody || os.Geteuid() != nobody || os.Getgid() != nobody || os.Getegid() != nobody {
		return errors.New("it still has another user or group")
	}
	if syscall.Setresuid(0, 0, 0) == nil {
		return errors.New("it could become root again")
	}
	return nil
}

func (s *sockets) dial(ctx context.Context, network string, server netip.Addr) (net.Conn, error) {
	w := which{network, server}
	s.mu.Lock()
	if len(s.fds[w]) == 0 {
		s.mu.Unlock()
		return nil, errors.New("there is no socket left")
	}
	fd := s.fds[w][0]
	s.fds[w] = s.fds[w][1:]
	s.mu.Unlock()
	if err := s.connect(ctx, fd, server); err != nil {
		unix.Close(fd)
		return nil, err
	}
	f := os.NewFile(uintptr(fd), network)
	defer f.Close() // the connection has its own copy
	return net.FileConn(f)
}

func (s *sockets) connect(ctx context.Context, fd int, server netip.Addr) error {
	any := netip.IPv4Unspecified()
	if server.Is6() {
		any = netip.IPv6Unspecified()
	}
	for try := 0; ; try++ {
		port, err := netask.RandomPort()
		if err != nil {
			return err
		}
		err = unix.Bind(fd, s.sockaddr(any, port))
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EADDRINUSE) || try == 9 {
			return err
		}
	}
	err := unix.Connect(fd, s.sockaddr(server, 53))
	if !errors.Is(err, unix.EINPROGRESS) {
		return err // UDP has nothing to wait for
	}
	for {
		wait := -1
		if end, ok := ctx.Deadline(); ok {
			wait = max(0, int(time.Until(end).Milliseconds()))
		}
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}, wait)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return err
		case n == 0:
			return os.ErrDeadlineExceeded
		}
		code, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ERROR)
		if err == nil && code != 0 {
			err = unix.Errno(code)
		}
		return err
	}
}

func (s *sockets) sockaddr(a netip.Addr, port int) unix.Sockaddr {
	if a.Is4() {
		return &unix.SockaddrInet4{Port: port, Addr: a.As4()}
	}
	to := &unix.SockaddrInet6{Port: port, Addr: a.As16()}
	if a.IsLinkLocalUnicast() {
		to.ZoneId = uint32(s.index)
	}
	return to
}

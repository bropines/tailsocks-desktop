package main

import (
	"context"
	"errors"
	"math/bits"
	"net"
	"net/netip"
	"strconv"
	"syscall"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"golang.org/x/sys/windows"
)

// NOT CHECKED: nothing in this file has run on Windows.

// The same number for IP_UNICAST_IF and IPV6_UNICAST_IF.
const unicastIF = 31

// open needs no rights, and the program has none to give up: the service
// starts it as LocalService. The block knows it by its file, that user and
// the network adapter. Each socket has the adapter's own address and goes out
// through it, so it does not get into the tunnel.
func open(q netask.Question) (netask.Dial, error) {
	return func(ctx context.Context, network string, server netip.Addr) (net.Conn, error) {
		source, ok := sourceFor(q.Addrs, server)
		if !ok {
			return nil, errors.New("the adapter has no address for this server")
		}
		zone, version := "", "4"
		if server.Is6() {
			version = "6"
		}
		if server.IsLinkLocalUnicast() && server.Is6() {
			zone = strconv.Itoa(q.Index)
		}
		for try := 0; ; try++ {
			port, err := netask.RandomPort()
			if err != nil {
				return nil, err
			}
			from := netip.AddrPortFrom(source.WithZone(zone), uint16(port))
			d := net.Dialer{
				LocalAddr: net.Addr(net.UDPAddrFromAddrPort(from)),
				Control: func(_, _ string, c syscall.RawConn) error {
					var serr error
					if err := c.Control(func(fd uintptr) { serr = bindAdapter(windows.Handle(fd), server, q.Index) }); err != nil {
						return err
					}
					return serr
				},
			}
			if network == "tcp" {
				d.LocalAddr = net.TCPAddrFromAddrPort(from)
			}
			c, err := d.DialContext(ctx, network+version, netip.AddrPortFrom(server.WithZone(zone), 53).String())
			// Windows also says "no access" for ports that it keeps.
			taken := errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
			if err == nil || !taken || try == 9 {
				return c, err
			}
		}
	}, nil
}

// bindAdapter: IPv4 wants the number in network byte order, IPv6 does not.
func bindAdapter(h windows.Handle, server netip.Addr, index int) error {
	if server.Is4() {
		return windows.SetsockoptInt(h, windows.IPPROTO_IP, unicastIF, int(bits.ReverseBytes32(uint32(index))))
	}
	return windows.SetsockoptInt(h, windows.IPPROTO_IPV6, unicastIF, index)
}

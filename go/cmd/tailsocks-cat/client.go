package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
	"tailscale.com/net/socks5"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// The client follows Android's appctr/tailcat.go (c2224f4b): the times, the
// second registration and how SOCKS5 finds a server are the same, also for
// UDP. Android has no UDP forwards; they are in udp.go. netmon sees changes of
// the network by itself.

// They are variables only for the tests.
var (
	pingLimit  = 20 * time.Second
	retryEvery = 30 * time.Second
)

const (
	probeEvery = time.Minute
	probeLimit = 10 * time.Second
	// quickProbes look again soon while there may still be a direct way.
	quickProbes = 5
	quickEvery  = 2 * time.Second
	againLimit  = 2 * time.Second
	// dialLimit has room for two repeated handshakes of WireGuard.
	dialLimit = 12 * time.Second

	// serverName is the server itself for a program that uses SOCKS5.
	serverName = "server.tailcat"
	// maxLabel: DNS has no longer part of a name. Addresses are longer.
	maxLabel = 63
)

var (
	errNoUDP     = errors.New("UDP is not supported")
	errNoNetwork = errors.New("only TCP and UDP are supported")
)

type client struct {
	h      *hub
	tc     *tailcat.Client
	addr   string // as the user has entered it
	ctx    context.Context
	conns  *conns
	work   sync.WaitGroup
	relays *udpRelays
}

// startClient listens on all ports or on none, and connects only after that.
func startClient(c cat.Config, h *hub, fail func(error)) (end func(), err error) {
	address, err := fullAddress(c.Address, c.Relay)
	if err != nil {
		return nil, err
	}
	var k key.NodePrivate
	if k.UnmarshalText([]byte(c.Key)) != nil {
		return nil, errors.New("the private key is damaged")
	}
	var all []net.Listener
	closeAll := func() {
		for _, ln := range all {
			ln.Close()
		}
	}
	listen := func(port int) (net.Listener, error) {
		ln, err := net.Listen("tcp", local(port))
		if err != nil {
			closeAll()
			return nil, fmt.Errorf("port %d is in use or not allowed: %w", port, err)
		}
		all = append(all, ln)
		return ln, nil
	}
	var udp []*net.UDPConn
	for _, f := range c.UDPForwards {
		pc, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(local(f.Listen))))
		if err != nil {
			closeAll()
			for _, pc := range udp {
				pc.Close()
			}
			return nil, fmt.Errorf("UDP port %d is in use or not allowed: %w", f.Listen, err)
		}
		udp = append(udp, pc)
	}
	closeUDP := func() {
		for _, pc := range udp {
			pc.Close()
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cl := &client{h: h, addr: c.Address, ctx: ctx, conns: newConns(h), relays: &udpRelays{prefix: c.UDPRelays}}
	cl.tc = &tailcat.Client{Server: address, Key: k, Logf: logger.Discard, DERPMapURL: noMap}
	var run []func()
	for i, f := range c.UDPForwards {
		run = append(run, func() { cl.forwardUDP(udp[i], f, fail) })
	}
	for _, f := range c.Forwards {
		ln, err := listen(f.Listen)
		if err != nil {
			cancel()
			closeUDP()
			return nil, err
		}
		run = append(run, func() { cl.forward(ln, f, fail) })
	}
	if c.Socks != 0 {
		ln, err := listen(c.Socks)
		if err != nil {
			cancel()
			closeUDP()
			return nil, err
		}
		run = append(run, func() { cl.socks(ln, c.SocksUser, c.SocksPassword, fail) })
	}
	for _, f := range append(run, cl.watch) {
		cl.work.Go(f)
	}
	return func() {
		cancel()
		closeAll()
		closeUDP()
		cl.relays.closeAll()
		cl.conns.closeAll()
		cl.work.Wait()
		cl.tc.Close()
	}, nil
}

// local is the only address that anything here listens on or connects to on
// this computer.
func local(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// why is an error without the names and addresses that somebody has connected
// to. It is "" if there was no answer: whether the server is off or does not
// know this key looks the same from here.
func why(err error) string {
	var dns *net.DNSError
	var op *net.OpError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return ""
	case errors.As(err, &dns):
		return cat.Clean("a name could not be looked up: " + dns.Err)
	case errors.As(err, &op) && op.Err != nil:
		return cat.Clean(op.Err.Error())
	}
	return cat.Clean(err.Error())
}

// sleep returns false if the tunnel ends.
func (c *client) sleep(d time.Duration) bool {
	select {
	case <-c.ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// watch connects at once, so that the state is known before anybody uses the
// tunnel, and goes on until the server answers. Then it finds out how the
// packets travel: often at first, and once a minute later.
func (c *client) watch() {
	for {
		ctx, cancel := context.WithTimeout(c.ctx, pingLimit)
		_, err := c.tc.Ping(ctx)
		cancel()
		if c.ctx.Err() != nil {
			return
		}
		if err == nil {
			c.answered()
			break
		}
		c.h.set(func(st *cat.Status) { st.State, st.Error = cat.StateNoAnswer, why(err) })
		if !c.sleep(retryEvery) {
			return
		}
	}
	for quick := quickProbes; ; {
		path := c.probe()
		wait := probeEvery
		if quick > 0 && path != cat.PathDirect {
			quick--
			wait = quickEvery
		}
		if !c.sleep(wait) {
			return
		}
	}
}

func (c *client) answered() {
	c.h.set(func(st *cat.Status) { st.State, st.Error = cat.StateConnected, "" })
}

// probe returns "" if there was no answer. Then the old path is not known to
// be right any more.
func (c *client) probe() (path string) {
	c.again()
	ctx, cancel := context.WithTimeout(c.ctx, probeLimit)
	defer cancel()
	r, err := c.tc.DiscoPing(ctx)
	if c.ctx.Err() != nil {
		return ""
	}
	if err != nil || r == nil || r.Err != "" {
		c.h.set(func(st *cat.Status) {
			st.State, st.Path, st.LatencyMS = cat.StateNoAnswer, "", 0
		})
		return ""
	}
	path = cat.PathDirect
	if r.Endpoint == "" {
		path = cat.PathRelay
	}
	c.answered()
	c.h.set(func(st *cat.Status) { st.Path, st.LatencyMS = path, int(r.LatencySeconds*1000) })
	return path
}

// again registers with the server once more. The library does it only once,
// and a server that was started again since then drops the packets of a
// client that it does not know. After the first time Ping does not wait.
func (c *client) again() {
	ctx, cancel := context.WithTimeout(c.ctx, againLimit)
	defer cancel()
	c.tc.Ping(ctx)
}

// dial tries once more after again.
func (c *client) dial(one func(ctx context.Context) (net.Conn, error)) (net.Conn, error) {
	try := func() (net.Conn, error) {
		ctx, cancel := context.WithTimeout(c.ctx, dialLimit)
		defer cancel()
		return one(ctx)
	}
	conn, err := try()
	if err != nil && c.ctx.Err() == nil {
		c.again()
		conn, err = try()
	}
	switch {
	case err == nil:
		c.answered()
	case c.ctx.Err() == nil:
		c.h.set(func(st *cat.Status) { st.Error = why(err) })
	}
	return conn, err
}

// forward gives up on every error but the end of the tunnel: a listener that
// does not accept looks as if it worked.
func (c *client) forward(ln net.Listener, f cat.Forward, fail func(error)) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			c.listenerFailed(f.Listen, err, fail)
			return
		}
		if !c.conns.add(conn) {
			return
		}
		c.work.Go(func() {
			defer c.conns.remove(conn)
			remote, err := c.dial(func(ctx context.Context) (net.Conn, error) {
				if f.Target.IsValid() {
					return c.tc.DialTCP(ctx, f.Target)
				}
				return c.tc.DialTCPPort(ctx, uint16(f.Port))
			})
			if err == nil {
				c.relay(conn, remote)
			}
		})
	}
}

// relay also ends when the tunnel does.
func (c *client) relay(conn, remote net.Conn) {
	stop := context.AfterFunc(c.ctx, func() { remote.Close() })
	defer stop()
	tailcat.ProxyConns(conn, remote)
}

func (c *client) listenerFailed(port int, err error, fail func(error)) {
	if c.ctx.Err() == nil {
		fail(fmt.Errorf("port %d does not take connections any more: %w", port, err))
	}
}

// socks always needs the password: without one the library takes everybody,
// so Config.Check refuses an empty one. Its UDP ports are on 127.0.0.1 too.
func (c *client) socks(ln net.Listener, user, password string, fail func(error)) {
	s := &socks5.Server{
		Logf:     logger.Discard,
		Username: user,
		Password: password,
		Dialer: func(_ context.Context, network, addr string) (net.Conn, error) {
			if network != "tcp" && network != "udp" {
				return nil, errNoNetwork
			}
			// Not with the context of socks5, whose 5 seconds are too short
			// for one lost packet of a handshake.
			return c.dial(func(ctx context.Context) (net.Conn, error) { return c.dialSocks(ctx, network, addr) })
		},
		// Without the files of relays the request for UDP fails, and the port
		// that it was given closes before the client learns it.
		OnUDPListen: func(_ net.Addr, port uint16) (func(), error) {
			closed, err := c.relays.opened(port)
			if err != nil && c.ctx.Err() == nil {
				text := cat.Clean("SOCKS5 refused UDP: " + err.Error())
				c.h.set(func(st *cat.Status) { st.Error = text })
			}
			return closed, err
		},
	}
	err := s.Serve(counted{ln, c.conns})
	if p, ok := ln.Addr().(*net.TCPAddr); ok {
		c.listenerFailed(p.Port, err, fail)
	}
}

// dialSocks follows dialSOCKS of Android. Names are looked up on this
// computer. An address of a tunnel is a secret, so it never gets to DNS.
func (c *client) dialSocks(ctx context.Context, network, addr string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errors.New("the address is wrong")
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return nil, errors.New("the port is wrong")
	}
	if host == "" || host == serverName || host == c.addr {
		if network == "udp" {
			return c.tc.DialUDPPort(ctx, uint16(port))
		}
		return c.tc.DialTCPPort(ctx, uint16(port))
	}
	if strings.HasPrefix(host, "tc") && !strings.Contains(host, ".") && len(host) > maxLabel {
		// Also one that is cut off or mistyped.
		return nil, errors.New("this is another TailCat server, and this proxy only reaches its own")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		if ip, err = lookupIP(ctx, host); err != nil {
			return nil, err
		}
	}
	if network == "udp" {
		return c.tc.DialUDP(ctx, netip.AddrPortFrom(ip.Unmap(), uint16(port)))
	}
	return c.tc.DialTCP(ctx, netip.AddrPortFrom(ip.Unmap(), uint16(port)))
}

// lookupIP prefers IPv4: the server may have no IPv6, and it maps IPv4.
func lookupIP(ctx context.Context, host string) (netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return netip.Addr{}, err
	}
	for _, ip := range ips {
		if ip.Unmap().Is4() {
			return ip, nil
		}
	}
	if len(ips) == 0 {
		return netip.Addr{}, errors.New("the name has no address")
	}
	return ips[0], nil
}

// counted counts the clients of SOCKS5, whose server accepts them itself.
type counted struct {
	net.Listener
	conns *conns
}

func (l counted) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.conns.add(c) // if it returns false, c is closed, and that ends the rest
	if tcp, ok := c.(*net.TCPConn); ok {
		return &countedConn{tcp, l.conns}, nil
	}
	l.conns.remove(c)
	return nil, errors.New("this is no TCP connection") // cannot be
}

// countedConn keeps CloseWrite of the connection. Without it a program would
// not see that the other side has nothing more to say.
type countedConn struct {
	*net.TCPConn
	conns *conns
}

func (c *countedConn) Close() error {
	c.conns.remove(c.TCPConn)
	return nil
}

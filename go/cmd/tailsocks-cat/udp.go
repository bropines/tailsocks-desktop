package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
)

// UDP has no connections. A flow is what comes from one address here, or one
// client of a server, and it ends after udpIdle without a datagram, as the
// library's server ends its own. Datagrams that wait for the tunnel are kept
// up to udpQueue, the rest is dropped, as UDP may.
//
// Whether a server takes a UDP port cannot be known here: it drops what it
// does not serve, and that looks like a server that does not answer.

// udpIdle is a variable only for the tests.
var udpIdle = tailcat.DefaultUDPIdleTimeout

const (
	udpQueue = 64
	// udpErrors in a row end a forward: its socket does not work any more.
	udpErrors = 100
)

type udpFlow struct {
	in   chan []byte
	last atomic.Int64 // Unix nanoseconds of the last datagram
}

func (f *udpFlow) touch() { f.last.Store(time.Now().UnixNano()) }

func (f *udpFlow) idle() bool { return time.Since(time.Unix(0, f.last.Load())) >= udpIdle }

// forwardUDP reads what programs here send to pc, and gives each sender a
// flow of its own through the tunnel.
func (c *client) forwardUDP(pc *net.UDPConn, f cat.Forward, fail func(error)) {
	var mu sync.Mutex
	flows := map[netip.AddrPort]*udpFlow{}
	buf := make([]byte, 1<<16)
	for failed := 0; ; {
		n, from, err := pc.ReadFromUDPAddrPort(buf)
		if err != nil {
			// Windows tells about an ICMP message of an earlier datagram here.
			if failed++; c.ctx.Err() != nil || errors.Is(err, net.ErrClosed) || failed > udpErrors {
				c.listenerFailed(f.Listen, err, fail)
				return
			}
			continue
		}
		failed = 0
		datagram := slices.Clone(buf[:n])
		mu.Lock()
		flow := flows[from]
		if flow == nil {
			flow = &udpFlow{in: make(chan []byte, udpQueue)}
			flow.touch()
			flows[from] = flow
			c.work.Go(func() {
				c.udpFlow(pc, from, f, flow)
				mu.Lock()
				delete(flows, from)
				mu.Unlock()
			})
		}
		select {
		case flow.in <- datagram:
		default:
		}
		mu.Unlock()
	}
}

// udpFlow carries one sender's datagrams until it is idle or the tunnel ends.
func (c *client) udpFlow(pc *net.UDPConn, from netip.AddrPort, f cat.Forward, flow *udpFlow) {
	remote, err := c.dial(func(ctx context.Context) (net.Conn, error) {
		if f.Target.IsValid() {
			return c.tc.DialUDP(ctx, f.Target)
		}
		return c.tc.DialUDPPort(ctx, uint16(f.Port))
	})
	if err != nil || !c.conns.add(remote) {
		return // the error is shown, and what has come is dropped
	}
	defer c.conns.remove(remote)
	answers := make(chan struct{})
	go func() {
		defer close(answers)
		buf := make([]byte, 1<<16)
		for {
			remote.SetReadDeadline(time.Now().Add(udpIdle))
			n, err := remote.Read(buf)
			var timeout net.Error
			switch {
			case err == nil:
				flow.touch()
				pc.WriteToUDPAddrPort(buf[:n], from)
			case errors.As(err, &timeout) && timeout.Timeout() && !flow.idle():
			default:
				return
			}
		}
	}()
	for {
		select {
		case datagram := <-flow.in:
			flow.touch()
			if _, err := remote.Write(datagram); err != nil {
				return
			}
		case <-answers:
			return
		case <-c.ctx.Done():
			return
		}
	}
}

// udpRelays are the files that close the UDP ports of SOCKS5 to every tailnet,
// see cat.Config.UDPRelays. A port can be given out again before its last
// user is done, so they are counted.
type udpRelays struct {
	prefix string

	mu     sync.Mutex
	users  map[uint16]int
	closed bool
}

// opened is socks5.Server.OnUDPListen. The file is there before the client
// learns the port. If it cannot be written, the request fails.
func (r *udpRelays) opened(port uint16) (closed func(), err error) {
	if r.prefix == "" {
		return nil, errNoUDP
	}
	file := r.prefix + strconv.Itoa(int(port))
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, errors.New("the tunnel is ending")
	}
	if r.users[port] == 0 {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			return nil, fmt.Errorf("a UDP port of SOCKS5 could not be closed to the tailnets: %w", err)
		}
	}
	if r.users == nil {
		r.users = map[uint16]int{}
	}
	r.users[port]++
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.users[port]--; r.users[port] <= 0 && !r.closed {
				delete(r.users, port)
				os.Remove(file) // if it stays, the port only stays closed
			}
		})
	}, nil
}

// closeAll is for the end of the tunnel. What a crash leaves, the layer
// deletes before the next start.
func (r *udpRelays) closeAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	for port := range r.users {
		os.Remove(r.prefix + strconv.Itoa(int(port)))
	}
	clear(r.users)
}

// onUDP returns nil for every UDP port that is not listed, which refuses it.
func (s *server) onUDP(port uint16) func(tailcat.ConnPacketConn) {
	if !slices.Contains(s.udpPorts, int(port)) {
		return nil
	}
	return func(c tailcat.ConnPacketConn) { s.forwardUDP(c, int(port)) }
}

// forwardUDP shows an error when nothing listens at the port here: the
// system then refuses the datagrams.
func (s *server) forwardUDP(c tailcat.ConnPacketConn, port int) {
	if !s.conns.add(c) {
		return
	}
	defer s.conns.remove(c)
	addr := net.UDPAddrFromAddrPort(netip.MustParseAddrPort(local(port)))
	target, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		s.udpFailed(port, err)
		return
	}
	stop := context.AfterFunc(s.ctx, func() { target.Close() })
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1<<16)
		for {
			n, err := c.Read(buf)
			if err != nil {
				target.Close()
				return
			}
			target.Write(buf[:n])
		}
	}()
	buf := make([]byte, 1<<16)
	for {
		n, err := target.Read(buf)
		if err != nil {
			if s.ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				s.udpFailed(port, err)
			}
			break
		}
		s.h.set(func(st *cat.Status) { st.Error = "" })
		if _, err := c.Write(buf[:n]); err != nil {
			break
		}
	}
	c.Close()
	<-done
}

func (s *server) udpFailed(port int, err error) {
	text := cat.Clean(fmt.Sprintf("UDP port %d of this computer does not answer: %v", port, err))
	s.h.set(func(st *cat.Status) { st.Error = text })
}

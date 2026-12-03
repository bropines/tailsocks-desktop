package managed

import (
	"context"
	"io"
	"log"
	"net"
	"net/netip"
	"sync"
)

// quiet is for net/http, which would log what a client has sent.
var quiet = log.New(io.Discard, "", 0)

type connKey struct{}

// gate lets a connection through once tailscaled has said whose it is, so that
// no device can take the places of all others (remoteGate in
// appctr/remote.go).
type gate struct {
	ln      net.Listener
	m       *Manager
	out     chan net.Conn
	done    chan struct{}
	once    sync.Once
	lookups chan struct{}

	mu     sync.Mutex
	closed bool
	conns  map[*gated]bool
}

func newGate(ln net.Listener, m *Manager) *gate {
	return &gate{
		ln: ln, m: m, out: make(chan net.Conn), done: make(chan struct{}),
		lookups: make(chan struct{}, maxLookups), conns: map[*gated]bool{},
	}
}

func (g *gate) run() {
	defer g.Close()
	for {
		c, err := g.ln.Accept()
		if err != nil {
			return
		}
		select {
		case g.lookups <- struct{}{}:
			go func() {
				defer func() { <-g.lookups }()
				if !g.admit(c) {
					c.Close()
				}
			}()
		default:
			c.Close()
		}
	}
}

func (g *gate) admit(c net.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	caller, self, err := g.m.who(ctx, c.RemoteAddr().String())
	if err != nil {
		return false
	}
	gc := &gated{Conn: c, gate: g, caller: caller, self: self}
	if !g.take(gc) {
		return false
	}
	select {
	case g.out <- gc:
	case <-g.done:
		gc.Close()
	}
	return true
}

func (g *gate) take(c *gated) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	same := 0
	for other := range g.conns {
		if other.caller.Node == c.caller.Node {
			same++
		}
	}
	if g.closed || len(g.conns) >= maxConns || same >= maxConnsPerNode {
		return false
	}
	g.conns[c] = true
	return true
}

// drop ends the connections of a device, or all if it is "".
func (g *gate) drop(node string) {
	g.mu.Lock()
	var all []*gated
	for c := range g.conns {
		if node == "" || c.caller.Node == node {
			all = append(all, c)
		}
	}
	g.mu.Unlock()
	for _, c := range all {
		c.Close()
	}
}

func (g *gate) Accept() (net.Conn, error) {
	select {
	case c := <-g.out:
		return c, nil
	case <-g.done:
		return nil, net.ErrClosed
	}
}

// Close also ends all connections. http.Server.Close alone would miss one
// that it accepts at the same moment.
func (g *gate) Close() error {
	g.once.Do(func() { close(g.done) })
	err := g.ln.Close()
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.drop("")
	return err
}

func (g *gate) Addr() net.Addr { return g.ln.Addr() }

// gated is a connection of a device that tailscaled knew when it began.
type gated struct {
	net.Conn
	gate   *gate
	caller Caller
	self   Self
}

func (c *gated) Close() error {
	c.gate.mu.Lock()
	delete(c.gate.conns, c)
	c.gate.mu.Unlock()
	return c.Conn.Close()
}

// same says that both ends are still the same nodes. A device with a new key
// begins a new connection.
func (c *gated) same(caller Caller, self Self) bool {
	return c.caller.Node == caller.Node && c.caller.Key == caller.Key && c.self.Identity == self.Identity
}

// who asks tailscaled which device has this address, and who this computer
// is. The port says nothing: tailscaled's map of ports is for its proxies.
func (m *Manager) who(ctx context.Context, addr string) (caller Caller, self Self, err error) {
	peer, err := netip.ParseAddrPort(addr)
	if err != nil {
		return caller, self, errUnknown
	}
	if caller, err = m.host.WhoIs(ctx, peer.Addr().Unmap()); err != nil {
		return caller, self, err
	}
	if self, err = m.host.Self(ctx); err != nil {
		return caller, self, err
	}
	if caller.class(self) == Nobody || caller.Key == "" {
		return caller, self, errUnknown // also this node itself
	}
	return caller, self, nil
}

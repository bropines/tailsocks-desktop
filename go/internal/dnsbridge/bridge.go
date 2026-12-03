// Package dnsbridge is a DNS server on this computer that asks the resolver of
// one account's tailscaled, 100.100.100.100, which knows the names of its
// tailnet, its split DNS, and forwards the rest through its exit node.
//
// Every query goes over TCP through that account's own SOCKS5 proxy, and never
// in another way. If the proxy cannot be used, because the account is stopped
// or not connected, the answer is SERVFAIL: the bridge never asks the system's
// resolver or anybody else. It is run by the layer, not by tailscaled.
package dnsbridge

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Resolver is the address that the account's tailscaled answers DNS on.
const Resolver = "100.100.100.100:53"

const (
	DefaultPort    = 1053
	DefaultAddress = "127.0.0.1"

	idleTime    = 30 * time.Second
	poolSize    = 4
	queryTime   = 10 * time.Second
	maxInFlight = 64
	maxTCP      = 64
)

// Route says where the proxy of the account is, at this moment. An error
// means that the account cannot be used now, and says why. Key changes when
// the account's tailscaled does, so that no connection to the old one is used.
type Route struct {
	Proxy string
	Login Login
	Key   string
}

type Config struct {
	// Listen is host:port, for both UDP and TCP.
	Listen string
	// Route is asked for each query: a stopped account is never used.
	Route func() (Route, error)
	// Dial connects to the proxy, and to nothing else. It is net.Dialer's if
	// it is nil.
	Dial Dialer
	Logf func(string, ...any)
	// Idle and Timeout are for tests.
	Idle, Timeout time.Duration
}

type Stats struct {
	Queries, Failures uint64
	// LastProblem is why the newest failed query failed, or "".
	LastProblem string
}

type Bridge struct {
	cfg     Config
	account string // whose proxy it uses, for the manager
	udp     net.PacketConn
	tcp     net.Listener
	ctx     context.Context
	stop    context.CancelFunc
	wg      sync.WaitGroup

	queries, failures atomic.Uint64
	inflight          chan struct{}
	tcpConns          chan struct{}

	mu      sync.Mutex
	problem string
	pool    []pooled
	key     string // of the connections in pool
}

type pooled struct {
	conn net.Conn
	at   time.Time
}

// Start listens on UDP and TCP. If either cannot, nothing is left open and the
// error says which one and why, for example that the port is busy.
func Start(cfg Config) (*Bridge, error) {
	if cfg.Dial == nil {
		cfg.Dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, addr)
		}
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Idle == 0 {
		cfg.Idle = idleTime
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = queryTime
	}
	var lc net.ListenConfig
	udp, err := lc.ListenPacket(context.Background(), "udp", cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("cannot listen on %s (UDP): %w", cfg.Listen, err)
	}
	tcp, err := lc.Listen(context.Background(), "tcp", cfg.Listen)
	if err != nil {
		udp.Close()
		return nil, fmt.Errorf("cannot listen on %s (TCP): %w", cfg.Listen, err)
	}
	b := &Bridge{cfg: cfg, udp: udp, tcp: tcp, inflight: make(chan struct{}, maxInFlight), tcpConns: make(chan struct{}, maxTCP)}
	b.ctx, b.stop = context.WithCancel(context.Background())
	b.wg.Go(b.serveUDP)
	b.wg.Go(b.serveTCP)
	return b, nil
}

// Addr is where it listens, as host:port. With port 0 it is the chosen one.
func (b *Bridge) Addr() string { return b.udp.LocalAddr().String() }

// TCPAddr is the same for TCP, which can differ if the port was 0.
func (b *Bridge) TCPAddr() string { return b.tcp.Addr().String() }

func (b *Bridge) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Stats{Queries: b.queries.Load(), Failures: b.failures.Load(), LastProblem: b.problem}
}

// Close stops listening and ends what is open, also to the proxy.
func (b *Bridge) Close() {
	b.stop()
	b.udp.Close()
	b.tcp.Close()
	b.dropPool()
	b.wg.Wait()
	b.dropPool() // a query that ended meanwhile may have put one back
}

func (b *Bridge) serveUDP() {
	buf := make([]byte, 65535)
	for {
		n, from, err := b.udp.ReadFrom(buf)
		if err != nil {
			if b.ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				b.cfg.Logf("dns bridge: UDP read: %v", err)
			}
			return
		}
		query := append([]byte(nil), buf[:n]...)
		select {
		case b.inflight <- struct{}{}:
			b.wg.Go(func() {
				defer func() { <-b.inflight }()
				if answer := fitUDP(b.answer(query), query); answer != nil {
					b.udp.WriteTo(answer, from)
				}
			})
		default: // too many at once: tell the client now, it can ask again
			b.queries.Add(1)
			b.fail(errors.New("too many queries at once"))
			if answer := servFail(query); answer != nil {
				b.udp.WriteTo(answer, from)
			}
		}
	}
}

func (b *Bridge) serveTCP() {
	for {
		conn, err := b.tcp.Accept()
		if err != nil {
			if b.ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				b.cfg.Logf("dns bridge: TCP accept: %v", err)
			}
			return
		}
		select {
		case b.tcpConns <- struct{}{}:
			b.wg.Go(func() {
				defer func() { <-b.tcpConns }()
				b.serveConn(conn)
			})
		default:
			conn.Close()
		}
	}
}

// serveConn answers the queries of one client connection, one after another.
func (b *Bridge) serveConn(conn net.Conn) {
	defer conn.Close()
	stop := context.AfterFunc(b.ctx, func() { conn.Close() })
	defer stop()
	for {
		conn.SetReadDeadline(time.Now().Add(b.cfg.Idle))
		query, err := readFramed(conn)
		if err != nil {
			return
		}
		answer := b.answer(query)
		if answer == nil {
			return
		}
		conn.SetWriteDeadline(time.Now().Add(b.cfg.Timeout))
		if err := writeFramed(conn, answer); err != nil {
			return
		}
	}
}

func readFramed(r io.Reader) ([]byte, error) {
	var n [2]byte
	if _, err := io.ReadFull(r, n[:]); err != nil {
		return nil, err
	}
	msg := make([]byte, binary.BigEndian.Uint16(n[:]))
	_, err := io.ReadFull(r, msg)
	return msg, err
}

func writeFramed(w io.Writer, msg []byte) error {
	if len(msg) > 0xFFFF {
		return errors.New("a message is too long")
	}
	_, err := w.Write(append(binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(msg)), uint16(len(msg))), msg...))
	return err
}

// answer is the resolver's answer to the query, or SERVFAIL if there is none.
// It is nil for something that is no query at all.
func (b *Bridge) answer(query []byte) []byte {
	if questionEnd(query) < 0 {
		return nil // not a DNS message: nobody could be told
	}
	b.queries.Add(1)
	ctx, cancel := context.WithTimeout(b.ctx, b.cfg.Timeout)
	defer cancel()
	answer, err := b.ask(ctx, query)
	if err != nil {
		b.fail(err)
		return servFail(query)
	}
	return answer
}

func (b *Bridge) fail(err error) {
	b.failures.Add(1)
	b.mu.Lock()
	b.problem = err.Error()
	b.mu.Unlock()
}

// ask makes one exchange over TCP. A connection that has been idle may have
// been closed by the other side, so a failure with one gets one more try with
// a new one.
func (b *Bridge) ask(ctx context.Context, query []byte) ([]byte, error) {
	route, err := b.cfg.Route()
	if err != nil {
		b.dropPool() // an account that is stopped keeps nothing of ours
		return nil, err
	}
	for try := 0; ; try++ {
		conn, reused, err := b.take(ctx, route)
		if err != nil {
			return nil, err
		}
		answer, err := exchange(ctx, conn, query)
		if err == nil {
			b.give(route.Key, conn)
			b.mu.Lock()
			b.problem = ""
			b.mu.Unlock()
			return answer, nil
		}
		conn.Close()
		if !reused || try > 0 {
			return nil, err
		}
	}
}

func exchange(ctx context.Context, conn net.Conn, query []byte) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := writeFramed(conn, query); err != nil {
		return nil, err
	}
	answer, err := readFramed(conn)
	if err != nil {
		return nil, fmt.Errorf("the resolver of the account did not answer: %w", err)
	}
	if len(answer) < headerLen || answer[0] != query[0] || answer[1] != query[1] {
		return nil, errors.New("the resolver of the account sent an answer that does not fit the query")
	}
	return answer, nil
}

// take gives an idle connection to the same proxy, or makes a new one.
func (b *Bridge) take(ctx context.Context, route Route) (net.Conn, bool, error) {
	b.mu.Lock()
	if b.key != route.Key {
		b.closeLocked()
		b.key = route.Key
	}
	for len(b.pool) > 0 {
		last := b.pool[len(b.pool)-1]
		b.pool = b.pool[:len(b.pool)-1]
		if time.Since(last.at) < b.cfg.Idle {
			b.mu.Unlock()
			return last.conn, true, nil
		}
		last.conn.Close()
	}
	b.mu.Unlock()
	conn, err := socksConnect(ctx, b.cfg.Dial, route.Proxy, route.Login, Resolver)
	return conn, false, err
}

// give keeps a connection for the next query, a few at most, for the idle
// time. After that, or if the account has changed, it is closed.
func (b *Bridge) give(key string, conn net.Conn) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx.Err() != nil || key != b.key || len(b.pool) >= poolSize {
		conn.Close()
		return
	}
	now := time.Now()
	b.pool = append(b.pool, pooled{conn, now})
	time.AfterFunc(b.cfg.Idle, b.expire)
}

// expire closes the connections that have been idle for long enough.
func (b *Bridge) expire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	kept := b.pool[:0]
	for _, p := range b.pool {
		if time.Since(p.at) >= b.cfg.Idle {
			p.conn.Close()
		} else {
			kept = append(kept, p)
		}
	}
	b.pool = kept
}

func (b *Bridge) dropPool() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closeLocked()
}

func (b *Bridge) closeLocked() {
	for _, p := range b.pool {
		p.conn.Close()
	}
	b.pool, b.key = nil, ""
}

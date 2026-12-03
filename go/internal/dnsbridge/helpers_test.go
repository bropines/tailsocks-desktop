package dnsbridge

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// wantResolver is written out here, so a change of Resolver is noticed.
const wantResolver = "100.100.100.100:53"

// fakeSocks is a SOCKS5 proxy that serves the one address that the bridge may
// ask for, as a resolver, and refuses everything else.
type fakeSocks struct {
	ln      net.Listener
	answer  func(query []byte) []byte // nil closes the connection
	user    string
	pass    string
	mu      sync.Mutex
	targets []string
	conns   int
	stray   []string // targets that are not the resolver
}

func newFakeSocks(t *testing.T, answer func([]byte) []byte) *fakeSocks {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSocks{ln: ln, answer: answer}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSocks) addr() string { return f.ln.Addr().String() }

func (f *fakeSocks) seen() (targets []string, conns int, stray []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.targets...), f.conns, append([]string(nil), f.stray...)
}

func (f *fakeSocks) serve(c net.Conn) {
	defer c.Close()
	var head [2]byte
	if _, err := io.ReadFull(c, head[:]); err != nil || head[0] != 5 {
		return
	}
	methods := make([]byte, head[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if f.pass != "" {
		c.Write([]byte{5, 2})
		var v [2]byte
		if _, err := io.ReadFull(c, v[:]); err != nil {
			return
		}
		user := make([]byte, v[1])
		io.ReadFull(c, user)
		var pl [1]byte
		io.ReadFull(c, pl[:])
		pass := make([]byte, pl[0])
		io.ReadFull(c, pass)
		if string(user) != f.user || string(pass) != f.pass {
			c.Write([]byte{1, 1})
			return
		}
		c.Write([]byte{1, 0})
	} else {
		c.Write([]byte{5, 0})
	}
	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	var host string
	switch req[3] {
	case 1:
		var ip [4]byte
		io.ReadFull(c, ip[:])
		host = net.IP(ip[:]).String()
	case 4:
		var ip [16]byte
		io.ReadFull(c, ip[:])
		host = net.IP(ip[:]).String()
	case 3:
		var n [1]byte
		io.ReadFull(c, n[:])
		name := make([]byte, n[0])
		io.ReadFull(c, name)
		host = string(name)
	}
	var port [2]byte
	if _, err := io.ReadFull(c, port[:]); err != nil {
		return
	}
	target := net.JoinHostPort(host, itoa(int(binary.BigEndian.Uint16(port[:]))))
	f.mu.Lock()
	f.targets = append(f.targets, target)
	if target != wantResolver {
		f.stray = append(f.stray, target)
	} else {
		f.conns++
	}
	f.mu.Unlock()
	if target != wantResolver {
		c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	for {
		query, err := readFramed(c)
		if err != nil {
			return
		}
		answer := f.answer(query)
		if answer == nil {
			return
		}
		if writeFramed(c, answer) != nil {
			return
		}
	}
}

func itoa(n int) string {
	return string(appendInt(nil, n))
}

func appendInt(b []byte, n int) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}

// recorder is a Dialer that remembers where it was asked to connect.
type recorder struct {
	mu    sync.Mutex
	addrs []string
}

func (r *recorder) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	r.mu.Lock()
	r.addrs = append(r.addrs, network+" "+addr)
	r.mu.Unlock()
	return new(net.Dialer).DialContext(ctx, network, addr)
}

func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.addrs...)
}

func name(host string) []byte {
	var b []byte
	start := 0
	for i := 0; i <= len(host); i++ {
		if i == len(host) || host[i] == '.' {
			b = append(b, byte(i-start))
			b = append(b, host[start:i]...)
			start = i + 1
		}
	}
	return append(b, 0)
}

// query is a query for an A record. edns is the size in its OPT record, or 0
// for none.
func query(id uint16, host string, edns int) []byte {
	q := binary.BigEndian.AppendUint16(nil, id)
	q = binary.BigEndian.AppendUint16(q, flagRD)
	q = binary.BigEndian.AppendUint16(q, 1)
	q = append(q, 0, 0, 0, 0)
	if edns > 0 {
		q = binary.BigEndian.AppendUint16(q, 1)
	} else {
		q = binary.BigEndian.AppendUint16(q, 0)
	}
	q = append(q, name(host)...)
	q = append(q, 0, 1, 0, 1)
	if edns > 0 {
		q = append(q, 0, 0, typeOPT)
		q = binary.BigEndian.AppendUint16(q, uint16(edns))
		q = append(q, 0, 0, 0, 0, 0, 0)
	}
	return q
}

// reply answers a query with n A records, 100.64.0.n.
func reply(q []byte, n int) []byte {
	end := questionEnd(q)
	a := append([]byte(nil), q[:end]...)
	binary.BigEndian.PutUint16(a[2:], flagQR|flagRD|flagRA)
	binary.BigEndian.PutUint16(a[6:], uint16(n))
	binary.BigEndian.PutUint16(a[8:], 0)
	binary.BigEndian.PutUint16(a[10:], 0)
	for i := range n {
		a = append(a, 0xC0, 0x0C, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 100, 64, 0, byte(i+1))
	}
	return a
}

func rcode(msg []byte) int      { return int(binary.BigEndian.Uint16(msg[2:]) & 0xF) }
func answers(msg []byte) int    { return int(binary.BigEndian.Uint16(msg[6:])) }
func truncated(msg []byte) bool { return binary.BigEndian.Uint16(msg[2:])&flagTC != 0 }

// askUDP sends the query to addr and returns the answer.
func askUDP(t *testing.T, addr string, q []byte) []byte {
	t.Helper()
	c, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(q); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 65535)
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("no answer over UDP: %v", err)
	}
	return buf[:n]
}

func askTCP(t *testing.T, addr string, qs ...[]byte) [][]byte {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var out [][]byte
	for _, q := range qs {
		if err := writeFramed(c, q); err != nil {
			t.Fatal(err)
		}
		a, err := readFramed(c)
		if err != nil {
			t.Fatalf("no answer over TCP: %v", err)
		}
		out = append(out, a)
	}
	return out
}

// start opens a bridge on a port of 127.0.0.1 that the system chooses.
func start(t *testing.T, cfg Config) *Bridge {
	t.Helper()
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:0"
	}
	b, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func routeTo(f *fakeSocks, key string) func() (Route, error) {
	return func() (Route, error) { return Route{Proxy: f.addr(), Key: key}, nil }
}

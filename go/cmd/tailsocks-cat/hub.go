package main

import (
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
)

const (
	// gather is how long changes that come in bursts, such as of a browser
	// behind SOCKS5, wait for each other. It is Android's tcNotifyCoalesce.
	gather    = 250 * time.Millisecond
	sendLimit = 10 * time.Second
)

// hub has the state and tells it to whoever connects. Nothing here waits for
// them. Without anybody there it costs nothing.
type hub struct {
	mu      sync.Mutex
	st      cat.Status
	changed chan struct{} // closed with the next change
}

func newHub(st cat.Status) *hub { return &hub{st: st, changed: make(chan struct{})} }

// set changes the state. f must not call the hub.
func (h *hub) set(f func(st *cat.Status)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.st
	f(&h.st)
	if h.st != old {
		close(h.changed)
		h.changed = make(chan struct{})
	}
}

func (h *hub) get() (cat.Status, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.st, h.changed
}

func (h *hub) serve(ln net.Listener) error {
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		go h.send(c)
	}
}

// send goes on until the other side is gone. It says nothing itself.
func (h *hub) send(c net.Conn) {
	defer c.Close()
	gone := make(chan struct{})
	go func() {
		io.Copy(io.Discard, c)
		close(gone)
	}()
	out := json.NewEncoder(c)
	for {
		st, changed := h.get()
		c.SetWriteDeadline(time.Now().Add(sendLimit))
		if out.Encode(st) != nil {
			return
		}
		select {
		case <-changed:
		case <-gone:
			return
		}
		select {
		case <-time.After(gather):
		case <-gone:
			return
		}
	}
}

// conns are the open connections, so that they can be counted and closed.
type conns struct {
	h      *hub
	mu     sync.Mutex
	open   map[net.Conn]netip.Addr // and who it is from: a closed one does not say it
	closed bool
	// clients has how many connections each client has open, or is nil if
	// they are not counted. The zero address is for what cannot be told apart.
	clients map[netip.Addr]int
}

func newConns(h *hub) *conns { return &conns{h: h, open: map[net.Conn]netip.Addr{}} }

// add returns false, and closes c, if the tunnel is ending.
func (s *conns) add(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		c.Close()
		return false
	}
	from := clientOf(c)
	s.open[c] = from
	s.count(from, 1)
	n, clients := len(s.open), s.known()
	s.h.set(func(st *cat.Status) { st.Active, st.Served, st.Clients = n, st.Served+1, clients })
	return true
}

// clientOf returns the address that the library has made from the client's
// key. WireGuard lets no client use another one's, so each has its own.
func clientOf(c net.Conn) netip.Addr {
	from := c.RemoteAddr()
	if from == nil {
		return netip.Addr{}
	}
	ap, _ := netip.ParseAddrPort(from.String())
	return ap.Addr()
}

// count needs mu.
func (s *conns) count(from netip.Addr, change int) {
	if s.clients == nil {
		return
	}
	if s.clients[from] += change; s.clients[from] == 0 {
		delete(s.clients, from)
	}
}

// known needs mu. It is how many clients there are, or 0 if that is not
// certain.
func (s *conns) known() int {
	if s.clients[netip.Addr{}] > 0 {
		return 0
	}
	return len(s.clients)
}

// remove closes c. It may be called more than once.
func (s *conns) remove(c net.Conn) {
	c.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	from, ok := s.open[c]
	if !ok {
		return
	}
	delete(s.open, c)
	s.count(from, -1)
	n, clients := len(s.open), s.known()
	s.h.set(func(st *cat.Status) { st.Active, st.Clients = n, clients })
}

func (s *conns) closeAll() {
	s.mu.Lock()
	s.closed = true
	all := s.open
	s.open = map[net.Conn]netip.Addr{}
	clear(s.clients)
	s.mu.Unlock()
	for c := range all {
		c.Close()
	}
	s.h.set(func(st *cat.Status) { st.Active, st.Clients = 0, 0 })
}

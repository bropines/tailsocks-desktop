package main

import (
	"context"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
)

// Only a client with an open connection is certain, and each counts once.
func TestServerCountsClients(t *testing.T) {
	port := echo(t, "served")
	c, address := serverConfig(t, port)
	c.Access = cat.Anyone
	one, _ := visitor(t, c, address)
	two, _ := visitor(t, c, address)
	h := begin(t, c)
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	open := func(client *tailcat.Client) net.Conn {
		t.Helper()
		conn, err := client.DialTCPPort(ctx, uint16(port))
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(limit))
		if _, err := io.ReadFull(conn, make([]byte, len("served "))); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	is := func(active, clients int) func(st cat.Status) bool {
		return func(st cat.Status) bool { return st.Active == active && st.Clients == clients }
	}
	if _, err := one.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := h.get(); st.Clients != 0 {
		t.Errorf("a client without a connection is counted: %+v", st)
	}
	first := open(one)
	until(t, h, "one client", is(1, 1))
	second := open(one)
	until(t, h, "the same client again", is(2, 1))
	third := open(two)
	until(t, h, "another client", is(3, 2))
	first.Close()
	until(t, h, "both are still there", is(2, 2))
	second.Close()
	until(t, h, "the first one has none left", is(1, 1))
	third.Close()
	until(t, h, "nobody", is(0, 0))
}

type connFrom struct {
	net.Conn
	from net.Addr
}

func (c *connFrom) RemoteAddr() net.Addr { return c.from }
func (c *connFrom) Close() error         { return nil }

// Connections that cannot be told apart make the number unknown, never wrong.
// Those of a client's own ports are no clients.
func TestUnknownClients(t *testing.T) {
	from := func(addr string) net.Conn {
		return &connFrom{from: net.TCPAddrFromAddrPort(netip.MustParseAddrPort(addr))}
	}
	h := newHub(cat.Status{})
	s := newConns(h)
	want := func(what string, active, clients int) {
		t.Helper()
		if st, _ := h.get(); st.Active != active || st.Clients != clients {
			t.Errorf("%s: %+v", what, st)
		}
	}
	local := from("127.0.0.1:1")
	s.add(local)
	want("not counted", 1, 0)
	s.remove(local)

	s.clients = map[netip.Addr]int{}
	strange := &connFrom{}
	for _, c := range []net.Conn{from("[fd7a:115c:a1e0::1]:1"), from("[fd7a:115c:a1e0::2]:1")} {
		s.add(c)
	}
	want("two", 2, 2)
	s.add(strange)
	want("one is not known", 3, 0)
	s.remove(strange)
	s.remove(strange)
	want("two again", 2, 2)
	s.closeAll()
	want("the end", 0, 0)
}

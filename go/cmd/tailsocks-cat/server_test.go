package main

import (
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// serverConfig has a new identity at the local relay, and lets nobody in.
func serverConfig(t *testing.T, ports ...int) (c cat.Config, address string) {
	t.Helper()
	k, err := create(t.Context(), cat.LookupRequest{Map: site(t, localRelay(t))})
	if err != nil {
		t.Fatal(err)
	}
	return cat.Config{Kind: cat.Server, Key: k.Private, PSK: k.PSK, Relay: k.Relay, Ports: ports}, k.Address
}

// visitor is a client with the library alone, so nothing of ours can be what
// refuses it.
func visitor(t *testing.T, c cat.Config, address string) (*tailcat.Client, key.NodePublic) {
	t.Helper()
	full, err := fullAddress(address, c.Relay)
	if err != nil {
		t.Fatal(err)
	}
	client := &tailcat.Client{Server: full, Key: key.NewNode(), Logf: logger.Discard, DERPMapURL: noMap}
	t.Cleanup(func() { client.Close() })
	return client, client.Key.Public()
}

// Our client reaches a listed port through our server, and no other one.
func TestServer(t *testing.T) {
	served, other := echo(t, "served"), echo(t, "not served")
	c, address := serverConfig(t, served)
	client, public := visitor(t, c, address)
	stranger, _ := visitor(t, c, address)
	c.Access, c.Allow = cat.Listed, []string{public.String()}
	h := begin(t, c)
	until(t, h, "it serves", func(st cat.Status) bool { return st.State == cat.StateServing })

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	conn, err := client.DialTCPPort(ctx, uint16(served))
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(limit))
	b := make([]byte, len("served "))
	if _, err := io.ReadFull(conn, b); err != nil || string(b) != "served " {
		t.Errorf("the served port: %q, %v", b, err)
	}
	conn.Close()
	until(t, h, "the connection is counted and closed", func(st cat.Status) bool { return st.Served == 1 && st.Active == 0 })

	// CONTROL: both other ports answer on this computer. Through the server
	// they must not, not even as an address of 127.0.0.1. The client is
	// known by now, so a short wait is enough for each.
	if askPort(t, other) != "not served hello" {
		t.Fatal("CONTROL: the other port does not answer")
	}
	tcp := func(dial func(ctx context.Context) (net.Conn, error)) func(ctx context.Context) error {
		return func(ctx context.Context) error {
			conn, err := dial(ctx)
			if err == nil {
				conn.Close()
			}
			return err
		}
	}
	behind := func(port int) func(ctx context.Context) error {
		return tcp(func(ctx context.Context) (net.Conn, error) {
			return client.DialTCP(ctx, netip.MustParseAddrPort(local(port)))
		})
	}
	for name, dial := range map[string]func(ctx context.Context) error{
		"another port":     tcp(func(ctx context.Context) (net.Conn, error) { return client.DialTCPPort(ctx, uint16(other)) }),
		"another address":  behind(other),
		"a served address": behind(served),
		"UDP": func(ctx context.Context) error {
			conn, err := client.DialUDPPort(ctx, uint16(served))
			if err != nil {
				return err
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(200 * time.Millisecond))
			if _, err := conn.Write([]byte("x")); err != nil {
				return err
			}
			_, err = conn.Read(make([]byte, 1))
			return err
		},
	} {
		short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		if err := dial(short); err == nil {
			t.Errorf("%s can be reached", name)
		}
		cancel()
	}

	// A key that is not listed gets no answer at all. CONTROL:
	// TestServerForAnyone, where the same kind of client gets one at once.
	short, cancel2 := context.WithTimeout(ctx, 2*time.Second)
	defer cancel2()
	if _, err := stranger.Ping(short); err == nil {
		t.Error("a client that is not listed was let in")
	}
	if st, _ := h.get(); st.Served != 1 || st.Active != 0 {
		t.Errorf("the state: %+v", st)
	}
}

// Anyone with the address is let in only after exactly that choice. A port
// here that does not answer is an error of the server, which goes on.
func TestServerForAnyone(t *testing.T) {
	port := freePort(t)
	c, address := serverConfig(t, port)
	c.Access = cat.Anyone
	client, _ := visitor(t, c, address)
	h := begin(t, c)
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	conn, err := client.DialTCPPort(ctx, uint16(port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	st := until(t, h, "the error", func(st cat.Status) bool { return st.Error != "" })
	if st.State != cat.StateServing || !strings.Contains(st.Error, strconv.Itoa(port)) {
		t.Errorf("the state: %+v", st)
	}
}

// What the library is given decides who gets in and how far. Each default of
// it that is open has a value here.
func TestNewServer(t *testing.T) {
	c, _ := serverConfig(t, 22, 8080)
	one := key.NewNode().Public()
	build := func(access string, allow ...string) (*tailcat.Server, error) {
		c.Access, c.Allow = access, allow
		return newServer(c, &server{ports: c.Ports})
	}
	s, err := build(cat.Listed, one.String())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.AllowedClients) != 1 || s.AllowedClients[0] != one {
		t.Errorf("the allowed clients: %v", s.AllowedClients)
	}
	if len(s.ServedTCPPorts) != 2 || portRanges(nil) == nil {
		t.Errorf("the filter: %v, and without ports %v", s.ServedTCPPorts, portRanges(nil))
	}
	if s.OnTCPForward != nil || s.OnUDPForward != nil || s.OnUDP != nil || s.AllowProxy != nil || s.DisablePresharedKey ||
		s.PresharedKey.IsZero() || s.Region == nil || s.DERPMapURL != noMap {
		t.Error("the server can do more than it should, or would look for something by itself")
	}
	for port, want := range map[uint16]bool{22: true, 8080: true, 0: false, 21: false, 23: false, 1080: false} {
		if got := s.OnTCP(port) != nil; got != want {
			t.Errorf("port %d is served: %v", port, got)
		}
	}
	if s, err := build(cat.Anyone); err != nil || s.AllowedClients != nil {
		t.Errorf("for anyone: %v", err)
	}
	for n, f := range []func() (*tailcat.Server, error){
		func() (*tailcat.Server, error) { return build(cat.Listed) }, // the library would let everybody in
		func() (*tailcat.Server, error) { return build("") },
		func() (*tailcat.Server, error) { return build("", one.String()) },
		func() (*tailcat.Server, error) { return build(cat.Anyone, one.String()) },
		func() (*tailcat.Server, error) { return build(cat.Listed, "nodekey:x") },
	} {
		if s, err := f(); err == nil {
			t.Errorf("wrong %d: %d clients", n, len(s.AllowedClients))
		}
	}
	const secret = "psk:secret"
	c.PSK = secret
	if _, err := build(cat.Anyone); err == nil || err.Error() != "the server's keys are damaged" {
		t.Errorf("a damaged key: %v", err)
	}
}

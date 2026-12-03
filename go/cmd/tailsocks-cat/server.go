package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/wgengine/filter"
)

// The server follows Android's appctr/tailcat_server.go (c2224f4b), without
// its exit node. It only connects to the listed TCP and UDP ports of
// 127.0.0.1; Android serves no UDP ports. None of the library's ways to go on
// to another address, for UDP, SSH, files or programs is set, and
// build-layer.sh leaves SSH and files out of the program.

const targetLimit = 15 * time.Second

type server struct {
	h        *hub
	ctx      context.Context
	ports    []int
	udpPorts []int
	conns    *conns
}

// newServer is apart from the start, so that a test can look at all of it.
func newServer(c cat.Config, s *server) (*tailcat.Server, error) {
	var k key.NodePrivate
	var psk tailcat.PresharedKey
	// The second error would have the key in it.
	if k.UnmarshalText([]byte(c.Key)) != nil || psk.UnmarshalText([]byte(c.PSK)) != nil || psk.IsZero() {
		return nil, errors.New("the server's keys are damaged")
	}
	if c.Relay == nil || len(c.Ports) == 0 && len(c.UDPPorts) == 0 {
		return nil, errors.New("the server has no relay or no ports")
	}
	out := &tailcat.Server{
		Key: k, PresharedKey: psk, Region: c.Relay, DERPMapURL: noMap, Logf: logger.Discard,
		// Nil would be all ports. OnTCP looks again for each connection.
		ServedTCPPorts: portRanges(c.Ports),
		OnTCP:          s.onTCP,
	}
	if len(c.UDPPorts) > 0 { // without OnUDP no UDP gets through at all
		out.ServedUDPPorts, out.OnUDP = portRanges(c.UDPPorts), s.onUDP
	}
	// For the library an empty list is everybody. So the choice counts here,
	// and never the length of the list alone.
	if err := cat.CheckAccess(c.Access, c.Allow); err != nil {
		return nil, err
	}
	if c.Access != cat.Anyone {
		for _, text := range c.Allow {
			var public key.NodePublic
			if public.UnmarshalText([]byte(text)) != nil || public.IsZero() {
				return nil, errors.New("the key of a client is damaged")
			}
			out.AllowedClients = append(out.AllowedClients, public)
		}
		if len(out.AllowedClients) == 0 {
			return nil, errors.New("no client key is listed")
		}
	}
	return out, nil
}

func startServer(c cat.Config, h *hub) (end func(), err error) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{h: h, ctx: ctx, ports: c.Ports, udpPorts: c.UDPPorts, conns: newConns(h)}
	s.conns.clients = map[netip.Addr]int{}
	tc, err := newServer(c, s)
	if err == nil {
		err = tc.Start()
	}
	if err != nil {
		cancel()
		return nil, err
	}
	// The library does not say whether it has reached the relay.
	h.set(func(st *cat.Status) { st.State = cat.StateServing })
	return func() {
		cancel()
		s.conns.closeAll()
		tc.Close()
	}, nil
}

// portRanges is never nil.
func portRanges(ports []int) []filter.PortRange {
	out := []filter.PortRange{}
	for _, p := range ports {
		out = append(out, filter.PortRange{First: uint16(p), Last: uint16(p)})
	}
	return out
}

// onTCP returns nil for every port that is not listed, which refuses it.
func (s *server) onTCP(port uint16) func(net.Conn) {
	if !slices.Contains(s.ports, int(port)) {
		return nil
	}
	return func(c net.Conn) { s.forward(c, int(port)) }
}

func (s *server) forward(c net.Conn, port int) {
	if !s.conns.add(c) {
		return
	}
	defer s.conns.remove(c)
	d := net.Dialer{Timeout: targetLimit}
	target, err := d.DialContext(s.ctx, "tcp", local(port))
	if s.ctx.Err() != nil {
		if err == nil {
			target.Close()
		}
		return
	}
	if err != nil {
		text := cat.Clean(fmt.Sprintf("port %d of this computer does not answer: %v", port, err))
		s.h.set(func(st *cat.Status) { st.Error = text })
		return
	}
	s.h.set(func(st *cat.Status) { st.Error = "" })
	stop := context.AfterFunc(s.ctx, func() { target.Close() })
	defer stop()
	tailcat.ProxyConns(c, target)
}

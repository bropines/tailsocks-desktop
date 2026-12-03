package server

import (
	"context"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// listenersMost is more than anybody reads.
const listenersMost = 200

func init() {
	handle(protocol.MethodAccountListeners, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		return s.listeners(ctx, p.ID)
	})
}

func (s *Server) listeners(ctx context.Context, id string) (r protocol.Listeners, err error) {
	i, err := s.instance(id)
	if err != nil {
		return r, err
	}
	// Without s.mu: this can take seconds.
	found, complete, err := doctor.ListeningPorts(ctx)
	if err != nil {
		return r, err
	}
	own, at := s.ownPorts(id)
	if at.ID == "" {
		return r, notFound(id) // it was removed meanwhile
	}
	r = listenerStates(found, at, own, i.View().Reach == nil)
	r.Incomplete = !complete
	return r, nil
}

// ownPorts are all that TailSocks has, or may still have, and the account.
func (s *Server) ownPorts(id string) (ports []int, own account.Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.store.List() {
		ports = append(ports, a.AllPorts()...)
		if a.ID == id {
			own = a
		}
	}
	for _, c := range s.store.Closed() {
		ports = append(ports, c.Port)
	}
	for _, t := range s.tailcat.store.List() {
		ports = append(ports, t.Listens()...)
	}
	return ports, own
}

// listenerStates follows reachPolicy and openPolicy of the supervisor.
// inForce says that tailscaled certainly follows the settings.
func listenerStates(found []doctor.ListeningPort, a account.Account, own []int, inForce bool) protocol.Listeners {
	_, open, err := account.ParsePorts(a.Settings.OpenPorts)
	isOpen := func(port int) bool {
		switch {
		case port == a.SocksPort:
			return a.Settings.OpenSocks
		case port == a.HTTPPort:
			return a.HTTPOpen()
		case slices.Contains(own, port):
			return false
		case !a.Settings.Strict:
			return true
		}
		return slices.ContainsFunc(open, func(p account.Port) bool { return !p.UDP && p.Number == port })
	}
	r := protocol.Listeners{Ports: []protocol.ListenerPort{}}
	for _, l := range found {
		if len(r.Ports) == listenersMost {
			r.More++
			continue
		}
		p := protocol.ListenerPort{
			Port: uint16(l.Port), Process: l.Process, State: protocol.ListenerClosed, Own: slices.Contains(own, l.Port),
		}
		switch {
		case !inForce || err != nil:
			p.State = protocol.ListenerUnknown
		case isOpen(l.Port):
			p.State = protocol.ListenerOpen
		}
		r.Ports = append(r.Ports, p)
	}
	return r
}

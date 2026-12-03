package server

import (
	"context"
	"errors"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/dnsbridge"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const dnsBridgeEvery = 3 * time.Second

// openDNSBridge makes the manager of the DNS bridge. It listens only after
// startDNSBridge.
func (s *Server) openDNSBridge() {
	s.dns = dnsbridge.Open(s.opt.Root, dnsbridge.Host{
		Exists: func(id string) bool {
			_, err := s.instance(id)
			return err == nil
		},
		Route: func(id string) (dnsbridge.Route, error) {
			i, err := s.instance(id)
			if err != nil {
				return dnsbridge.Route{}, err
			}
			addr, auth, key, err := i.SocksRoute()
			if err != nil {
				return dnsbridge.Route{}, err
			}
			return dnsbridge.Route{Proxy: addr, Login: dnsbridge.Login{User: auth.User, Password: auth.Password}, Key: key}, nil
		},
		Changed: s.changed,
		Logf:    s.opt.Logf,
	})
}

func (s *Server) startDNSBridge() {
	if err := s.dns.Start(); err != nil {
		s.opt.Logf("DNS bridge: %v", err)
	}
	s.conns.Go(func() {
		<-s.ctx.Done()
		s.dns.Close()
	})
	s.conns.Go(s.watchDNSBridge)
}

// watchDNSBridge tells clients about the counters, which change with every
// query, at most every few seconds and only while the bridge is on.
func (s *Server) watchDNSBridge() {
	ticker := time.NewTicker(dnsBridgeEvery)
	defer ticker.Stop()
	last := s.dns.View()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			now := s.dns.View()
			if *now != *last {
				s.changed()
			}
			last = now
		}
	}
}

func init() {
	handle(protocol.MethodDNSBridgeSet, func(s *Server, _ context.Context, p protocol.DNSBridgeParams) (any, error) {
		if p.On == nil && p.Account == nil && p.Address == nil && p.Port == nil {
			return nil, bad("nothing to change")
		}
		err := s.dns.Set(p)
		var wrong *dnsbridge.BadError
		if errors.As(err, &wrong) {
			return nil, bad("%s", wrong.Msg)
		}
		return s.dns.View(), err
	})
}

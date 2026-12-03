package server

import (
	"context"
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodAccountControl, func(s *Server, _ context.Context, p protocol.ControlParams) (any, error) {
		return empty{}, s.setControl(p)
	})
}

func (s *Server) setControl(p protocol.ControlParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	if p.Proxy == nil && p.Password == nil && p.DNSServers == nil && p.DNSRescueOff == nil && p.ProxyDoH == nil && p.DNSWithoutControlProxy == nil && p.NoSystemProxy == nil {
		return bad("%s: nothing to change", protocol.MethodAccountControl)
	}
	c := supervisor.ControlChange{
		Password: p.Password, DNSRescueOff: p.DNSRescueOff, DNSWithoutControlProxy: p.DNSWithoutControlProxy,
		NoSystemProxy: p.NoSystemProxy,
	}
	if p.Proxy != nil {
		address, password, err := account.ParseControlProxy(*p.Proxy)
		if err != nil {
			return bad("%v", err)
		}
		c.Proxy = &address
		if password != "" && p.Password == nil {
			c.Password = &password
		}
	}
	if p.DNSServers != nil {
		list, err := account.ParseDNSServers(*p.DNSServers)
		if err != nil {
			return bad("%v", err)
		}
		c.DNSServers = &list
	}
	if p.ProxyDoH != nil {
		doh, err := account.ParseProxyDoH(*p.ProxyDoH)
		if err != nil {
			return bad("%v", err)
		}
		c.ProxyDoH = &doh
	}
	return s.changeControl(i, p.ID, c)
}

func (s *Server) changeControl(i *supervisor.Instance, id string, c supervisor.ControlChange) error {
	err := i.SetControl(c, func(o account.Options) error {
		return s.record(id, func() error { return s.store.SetOptions(id, o) })()
	})
	if errors.Is(err, supervisor.ErrInvalid) {
		return bad("%v", err)
	}
	return err
}

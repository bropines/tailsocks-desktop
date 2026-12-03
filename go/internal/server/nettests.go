package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodAccountPing, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Ping(ctx, p.Node)
	})
	handle(protocol.MethodAccountNetcheck, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Netcheck(ctx)
	})
	handle(protocol.MethodAccountDNS, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.DNS(ctx)
	})
	handle(protocol.MethodAccountDNSQuery, func(s *Server, ctx context.Context, p protocol.DNSQueryParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		q, err := supervisor.ParseDNSQuestion(p.Name, p.Type)
		if err != nil {
			return nil, bad("%v", err)
		}
		return i.DNSQuery(ctx, q, p.Accept)
	})
}

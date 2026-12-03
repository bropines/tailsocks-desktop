package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountTraffic, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Traffic(ctx)
	})
	handle(protocol.MethodAccountDevice, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Device(ctx, p.Node)
	})
	handle(protocol.MethodAccountSuggest, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.SuggestExitNode(ctx)
	})
	handle(protocol.MethodAccountUseExitNode, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil && p.Node == "" {
			// Nothing may turn the exit node off by accident.
			err = bad("%s: the device is missing", protocol.MethodAccountUseExitNode)
		}
		if err != nil {
			return nil, err
		}
		return empty{}, i.UseExitNode(ctx, p.Node)
	})
}

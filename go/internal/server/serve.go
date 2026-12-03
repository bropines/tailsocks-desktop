package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountExposure, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Exposure(ctx), nil
	})
	handle(protocol.MethodAccountServePlan, func(s *Server, ctx context.Context, p protocol.ServeChange) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.ServePlan(ctx, p)
	})
	handle(protocol.MethodAccountServeApply, func(s *Server, ctx context.Context, p protocol.ServeApplyParams) (any, error) {
		i, err := s.instance(p.Change.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ServeApply(ctx, p)
	})
	handle(protocol.MethodAccountServeCert, func(s *Server, ctx context.Context, p protocol.ServeCertParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ServeCert(ctx, p)
	})
}

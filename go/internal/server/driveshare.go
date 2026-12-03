package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodDriveShares, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.DriveShares(ctx, true), nil
	})
	handle(protocol.MethodDriveSharePlan, func(s *Server, ctx context.Context, p protocol.DriveShareChange) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.DriveSharePlan(ctx, p)
	})
	handle(protocol.MethodDriveShareApply, func(s *Server, ctx context.Context, p protocol.DriveShareApplyParams) (any, error) {
		i, err := s.instance(p.Change.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.DriveShareApply(ctx, p)
	})
}

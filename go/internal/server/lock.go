package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/types/key"
)

func init() {
	handle(protocol.MethodAccountLock, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Lock(ctx)
	})
	handle(protocol.MethodAccountLockSign, func(s *Server, ctx context.Context, p protocol.LockSignParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		var k key.NodePublic
		if err := k.UnmarshalText([]byte(p.Key)); err != nil || k.IsZero() || p.Node == "" {
			return nil, bad("%s: the device or its key is missing or wrong", protocol.MethodAccountLockSign)
		}
		return empty{}, i.LockSign(ctx, p.Node, k)
	})
}

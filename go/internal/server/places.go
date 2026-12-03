package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountPlaces, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Places(ctx)
	})
}

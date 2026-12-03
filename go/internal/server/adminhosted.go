package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAdminHosted, func(s *Server, ctx context.Context, p protocol.AdminHostedParams) (any, error) {
		return s.admin.Hosted(ctx, p)
	})
}

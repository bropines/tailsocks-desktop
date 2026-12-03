package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAdminServerKeys, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.ServerKeys(ctx, p)
	})
}

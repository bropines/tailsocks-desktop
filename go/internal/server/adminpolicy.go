package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAdminPolicyRead, func(s *Server, ctx context.Context, p protocol.AdminParams) (any, error) {
		return s.admin.Policy(ctx, p)
	})
	handle(protocol.MethodAdminPolicyLint, func(s *Server, _ context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyLint(p)
	})
	handle(protocol.MethodAdminPolicyReview, func(s *Server, ctx context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyReview(ctx, p)
	})
	handle(protocol.MethodAdminPolicyMerge, func(s *Server, _ context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyMerge(p)
	})
	handle(protocol.MethodAdminPolicyTags, func(s *Server, ctx context.Context, p protocol.AdminParams) (any, error) {
		return s.admin.PolicyTags(ctx, p)
	})
	handle(protocol.MethodAdminPolicyAfter, func(s *Server, ctx context.Context, p protocol.AdminPolicyAfterParams) (any, error) {
		return s.admin.PolicyAfter(ctx, p)
	})
	handle(protocol.MethodAdminPolicyCovers, func(s *Server, ctx context.Context, p protocol.AdminPolicyCoversParams) (any, error) {
		return s.admin.PolicyCovers(ctx, p)
	})
	handle(protocol.MethodAdminPolicyDERP, func(s *Server, ctx context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyDERP(ctx, p)
	})
	handle(protocol.MethodAdminPolicyRegion, func(s *Server, ctx context.Context, p protocol.AdminPolicyRegionParams) (any, error) {
		return s.admin.PolicyRegion(ctx, p)
	})
}

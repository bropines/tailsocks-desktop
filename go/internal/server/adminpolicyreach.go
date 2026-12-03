package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAdminPolicyNames, func(s *Server, ctx context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyNames(ctx, p)
	})
	handle(protocol.MethodAdminPolicyReach, func(s *Server, ctx context.Context, p protocol.AdminPolicyReachParams) (any, error) {
		return s.admin.PolicyReach(ctx, p)
	})
	handle(protocol.MethodAdminPolicyPreview, func(s *Server, ctx context.Context, p protocol.AdminPolicyReachParams) (any, error) {
		return s.admin.PolicyPreview(ctx, p)
	})
	handle(protocol.MethodAdminPolicyMap, func(s *Server, ctx context.Context, p protocol.AdminPolicyMapParams) (any, error) {
		return s.admin.PolicyMap(ctx, p)
	})
	handle(protocol.MethodAdminPolicyTemplates, func(s *Server, _ context.Context, p protocol.AdminPolicyTemplatesParams) (any, error) {
		return s.admin.PolicyTemplates(p)
	})
	handle(protocol.MethodAdminPolicyTemplatesUpdate, func(s *Server, ctx context.Context, p protocol.AdminPolicyTemplatesParams) (any, error) {
		return s.admin.PolicyTemplatesUpdate(ctx, p)
	})
	handle(protocol.MethodAdminPolicyPlan, func(s *Server, ctx context.Context, p protocol.AdminPolicyPlanParams) (any, error) {
		return s.admin.PolicyPlan(ctx, p)
	})
	handle(protocol.MethodAdminPolicyModel, func(s *Server, _ context.Context, p protocol.AdminPolicyParams) (any, error) {
		return s.admin.PolicyModel(p)
	})
	handle(protocol.MethodAdminPolicyEdit, func(s *Server, _ context.Context, p protocol.AdminPolicyEditParams) (any, error) {
		return s.admin.PolicyEdit(p)
	})
}

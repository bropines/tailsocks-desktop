package server

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestEveryCallAboutThePolicyHasAHandler(t *testing.T) {
	for _, method := range []string{
		protocol.MethodAdminPolicyNames, protocol.MethodAdminPolicyReach, protocol.MethodAdminPolicyPreview,
		protocol.MethodAdminPolicyMap, protocol.MethodAdminPolicyTemplates, protocol.MethodAdminPolicyPlan, protocol.MethodAdminPolicyTemplatesUpdate,
		protocol.MethodAdminPolicyModel, protocol.MethodAdminPolicyEdit,
		protocol.MethodAdminPolicyAfter, protocol.MethodAdminPolicyCovers,
		protocol.MethodAdminPolicyDERP, protocol.MethodAdminPolicyRegion,
		protocol.MethodAdminDeviceNetwork, protocol.MethodAdminPolicyTags, protocol.MethodAdminRights,
		protocol.MethodAdminSocksPassword,
	} {
		if handlers[method] == nil {
			t.Errorf("%s has no handler", method)
		}
	}
}

package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/admin"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAdminProfiles, func(s *Server, _ context.Context, _ empty) (any, error) {
		return s.admin.Profiles()
	})
	handle(protocol.MethodAdminProfileSave, func(s *Server, _ context.Context, p protocol.AdminProfileParams) (any, error) {
		return s.admin.Save(p)
	})
	handle(protocol.MethodAdminProfileRemove, func(s *Server, _ context.Context, p protocol.AdminParams) (any, error) {
		return s.admin.Remove(p.Profile)
	})
	handle(protocol.MethodAdminSecret, func(s *Server, _ context.Context, p protocol.AdminSecretParams) (any, error) {
		return s.admin.SetSecret(p.Profile, p.Secret)
	})
	handle(protocol.MethodAdminSocksPassword, func(s *Server, _ context.Context, p protocol.AdminSocksPasswordParams) (any, error) {
		return s.admin.SetSocksPassword(p)
	})
	handle(protocol.MethodAdminAllow, func(s *Server, _ context.Context, p protocol.AdminAllowParams) (any, error) {
		return s.admin.Allow(p.Profile, p.Key)
	})
	handle(protocol.MethodAdminDevices, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Devices(ctx, p)
	})
	handle(protocol.MethodAdminUsers, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Users(ctx, p)
	})
	handle(protocol.MethodAdminKeys, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Keys(ctx, p)
	})
	handle(protocol.MethodAdminDNS, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.DNS(ctx, p)
	})
	handle(protocol.MethodAdminSettings, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Settings(ctx, p)
	})
	handle(protocol.MethodAdminWebhooks, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Webhooks(ctx, p)
	})
	handle(protocol.MethodAdminAttention, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Attention(ctx, p)
	})
	handle(protocol.MethodAdminAuditLog, func(s *Server, ctx context.Context, p protocol.AdminLogParams) (any, error) {
		return s.admin.AuditLog(ctx, p)
	})
	handle(protocol.MethodAdminFlowLog, func(s *Server, ctx context.Context, p protocol.AdminLogParams) (any, error) {
		return s.admin.FlowLog(ctx, p)
	})
	handle(protocol.MethodAdminServices, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Services(ctx, p)
	})
	handle(protocol.MethodAdminServiceHosts, func(s *Server, ctx context.Context, p protocol.AdminOneParams) (any, error) {
		return s.admin.ServiceHosts(ctx, p)
	})
	handle(protocol.MethodAdminInvites, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Invites(ctx, p)
	})
	handle(protocol.MethodAdminShares, func(s *Server, ctx context.Context, p protocol.AdminOneParams) (any, error) {
		return s.admin.Shares(ctx, p)
	})
	handle(protocol.MethodAdminRights, func(s *Server, ctx context.Context, p protocol.AdminParams) (any, error) {
		return s.admin.Rights(ctx, p)
	})
	handle(protocol.MethodAdminDeviceNetwork, func(s *Server, ctx context.Context, p protocol.AdminOneParams) (any, error) {
		return s.admin.DeviceNetwork(ctx, p)
	})
	handle(protocol.MethodAdminPosture, func(s *Server, ctx context.Context, p protocol.AdminListParams) (any, error) {
		return s.admin.Posture(ctx, p)
	})
	handle(protocol.MethodAdminChecks, func(s *Server, _ context.Context, p protocol.AdminChecksParams) (any, error) {
		return s.admin.SetChecks(p)
	})
	handle(protocol.MethodAdminPreview, func(s *Server, ctx context.Context, p protocol.AdminChangeParams) (any, error) {
		return s.admin.Preview(ctx, p)
	})
	handle(protocol.MethodAdminApply, func(s *Server, _ context.Context, p protocol.AdminApplyParams) (any, error) {
		return s.admin.Apply(s.ctx, p) // also if the client leaves
	})
	handle(protocol.MethodAdminJournal, func(s *Server, _ context.Context, _ empty) (any, error) {
		return s.admin.Journal(), nil
	})
	handle(protocol.MethodAccountVersion, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		if _, err := s.instance(p.ID); err != nil {
			return nil, err
		}
		return s.admin.Version(ctx, p.ID, p.Node)
	})
}

// adminHost is the layer for the admin console.
type adminHost struct{ s *Server }

func (h adminHost) Accounts() []protocol.Account { return h.s.snapshot().Accounts }

// TUN is for the question before a change of its device or exit node. It is no
// guard: its kill switch covers the whole computer, also this process.
func (h adminHost) TUN(ctx context.Context) *admin.TUN {
	if h.s.tunNode == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tun := &admin.TUN{Account: protocol.Account{Name: "TUN"}, AnyServer: true}
	if err := h.s.tunNode.mine(ctx); err != nil {
		var known *protocol.Error
		if errors.As(err, &known) && known.Code == protocol.CodeTUNAbsent {
			return nil
		}
		// Also if it does not run, or belongs to another user: it may still
		// have a device, which is this computer, but nobody says which.
		return tun
	}
	node := h.s.tunNode.read(ctx)
	if node.Profile == protocol.TUNProfileNone {
		return nil
	}
	tun.State, tun.User, tun.Self = node.State, node.User, node.Self
	if node.ControlURL != nil {
		tun.ControlURL, tun.AnyServer = *node.ControlURL, false
	}
	// One that was selected in another way has no ID, so it can be any.
	none := node.Exit.Status == protocol.TUNExitNone
	if none || node.Exit.Status == protocol.TUNExitSelected && node.Exit.ID != "" {
		tun.ExitNode, tun.Prefs = node.Exit.ID, &protocol.Prefs{}
	}
	return tun
}

// TUNWay knows everything about TUN that can change where the layer's own
// connections go: whether it is on, its kill switch and block, and its exit
// node. Anything else that may be there is not known.
func (h adminHost) TUNWay(ctx context.Context) (string, bool) {
	if h.s.tunNode == nil {
		return "none", true
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tun := h.s.tunNode.service.status(ctx, tunStatusLimit)
	if tun.Service == protocol.TUNAbsent {
		return "none", true
	}
	st := tun.Status
	if st == nil || st.Block != "off" && st.Block != "on" {
		return "", false
	}
	exit := ""
	if st.Enabled || st.State != "stopped" {
		if h.s.tunNode.mine(ctx) != nil {
			return "", false
		}
		node := h.s.tunNode.read(ctx).Exit
		// One without an ID can be any device.
		if node.Status != protocol.TUNExitNone && (node.Status != protocol.TUNExitSelected || node.ID == "") {
			return "", false
		}
		exit = node.Status + " " + node.ID
	}
	return fmt.Sprintf("%t %s %t %s %s %s", st.Enabled, st.State, st.KillSwitch, st.OnFailure, st.Block, exit), true
}

func (h adminHost) Regions(ctx context.Context, account string) ([]admin.Region, error) {
	i, err := h.s.instance(account)
	if err != nil {
		return nil, err
	}
	relays, status, err := i.DERP(ctx)
	if err != nil {
		return nil, err
	}
	return admin.RegionsOf(relays, status), nil
}

func (h adminHost) Dial(ctx context.Context, account, addr string) (net.Conn, error) {
	i, err := h.s.instance(account)
	if err != nil {
		return nil, err
	}
	return i.Dial(ctx, addr)
}

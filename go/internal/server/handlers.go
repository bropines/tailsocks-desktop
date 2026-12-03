package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"tailscale.com/util/dnsname"
)

func init() {
	handle(protocol.MethodAccountAdd, func(s *Server, ctx context.Context, p protocol.AddParams) (any, error) {
		return s.add(ctx, p)
	})
	handle(protocol.MethodAccountRemove, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		return empty{}, s.remove(p.ID)
	})
	handle(protocol.MethodAccountStart, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		return empty{}, s.enable(p.ID, true)
	})
	handle(protocol.MethodAccountStop, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		return empty{}, s.enable(p.ID, false)
	})
	handle(protocol.MethodAccountRename, func(s *Server, _ context.Context, p protocol.RenameParams) (any, error) {
		return empty{}, s.rename(p)
	})
	handle(protocol.MethodAccountLogin, func(s *Server, ctx context.Context, p protocol.LoginParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.Login(ctx, p.AuthKey)
	})
	handle(protocol.MethodAccountLogout, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		unconfirmed, err := i.Logout(ctx)
		return protocol.LogoutResult{Unconfirmed: unconfirmed}, err
	})
	handle(protocol.MethodAccountSet, func(s *Server, ctx context.Context, p protocol.SetParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil && p.Connected == nil && p.ExitNode == nil {
			err = bad("%s: nothing to change", protocol.MethodAccountSet)
		}
		if err != nil {
			return nil, err
		}
		return empty{}, i.Set(ctx, p)
	})
	handle(protocol.MethodAccountPrefs, func(s *Server, ctx context.Context, p protocol.PrefsParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil {
			err = checkPrefs(p)
		}
		if err != nil {
			return nil, err
		}
		return empty{}, i.SetPrefs(ctx, p)
	})
	handle(protocol.MethodAccountOptions, func(s *Server, _ context.Context, p protocol.OptionsParams) (any, error) {
		return empty{}, s.setOptions(p, nil)
	})
	handle(protocol.MethodAccountExitDirect, func(s *Server, ctx context.Context, p protocol.ExitDirectParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ExitDirect(ctx, p.Node)
	})
	handle(protocol.MethodAccountExitReturn, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ExitReturn(ctx)
	})
}

func checkPrefs(p protocol.PrefsParams) error {
	if p.Hostname == nil && p.AcceptRoutes == nil && p.ShieldsUp == nil && p.ExitNodeLAN == nil && p.TailnetDNSOff == nil {
		return bad("%s: nothing to change", protocol.MethodAccountPrefs)
	}
	if p.Hostname != nil && *p.Hostname != "" { // the same check as in "tailscale up"
		if err := dnsname.ValidHostname(*p.Hostname); err != nil {
			return bad("the computer's name: %v", err)
		}
	}
	return nil
}

// setOptions changes the given options. Nothing is restarted if they stay the
// same. may can be nil. It is called with Instance.op, and nothing is changed
// if it refuses.
func (s *Server) setOptions(p protocol.OptionsParams, may func(i *supervisor.Instance) error) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	if p == (protocol.OptionsParams{ID: p.ID}) {
		return bad("%s: nothing to change", protocol.MethodAccountOptions)
	}
	var refused error
	err = i.SetOptions(func(o *account.Options) {
		if may != nil {
			if refused = may(i); refused != nil {
				return
			}
		}
		setIf(&o.KillSwitch, p.KillSwitch)
		setIf(&o.KillSwitchDNS, p.KillSwitchDNS)
		setIf(&o.KillSwitchCGNAT, p.KillSwitchCGNAT)
		setIf(&o.ControlPort80, p.ControlPort80)
		setIf(&o.KillSwitchSearch, p.KillSwitchSearch)
		setIf(&o.TaildropWatch, p.TaildropWatch)
		setIf(&o.HTTPOff, p.HTTPOff)
		if p.LANAuthDelayOff != nil {
			o.LANAuthDelayOff = account.OnlyTrue(*p.LANAuthDelayOff)
		}
	}, func(o account.Options) error {
		return s.record(p.ID, func() error { return s.store.SetOptions(p.ID, o) })()
	})
	if refused != nil {
		return bad("%v", refused)
	}
	if err == nil {
		s.checkPAC() // its file names SOCKS5 or HTTP, which depends on these
	}
	return err
}

func setIf[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

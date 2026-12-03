package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountNetworks, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Networks(ctx), nil
	})
	handle(protocol.MethodAccountAllow, func(s *Server, _ context.Context, p protocol.AllowParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		list, err := account.ParseNetworks(p.Networks)
		if err != nil {
			return nil, bad("%v", err)
		}
		return empty{}, i.SetOptions(func(o *account.Options) { o.KillSwitchAllow = list }, func(o account.Options) error {
			return s.record(p.ID, func() error { return s.store.SetOptions(p.ID, o) })()
		})
	})
}

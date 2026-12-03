package server

import (
	"context"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodNodeOptions, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.NodeOptions(ctx)
	})
	handle(protocol.MethodSetNodeOptions, func(s *Server, ctx context.Context, p protocol.NodeOptionsParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		if err := supervisor.CheckNodeOptions(p); err != nil {
			return nil, bad("%v", err)
		}
		return empty{}, i.SetNodeOptions(ctx, p)
	})
	handle(protocol.MethodExtraArgs, func(s *Server, ctx context.Context, p protocol.ExtraArgsParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(p.Args) == "" {
			return nil, bad("%s: there are no arguments", protocol.MethodExtraArgs)
		}
		return i.ExtraArgs(ctx, p.Args)
	})
	handle(protocol.MethodNetmapCache, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.NetmapCache(ctx)
	})
	handle(protocol.MethodSetNetmapCache, func(s *Server, _ context.Context, p protocol.NetmapCacheParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		if p.Off == nil {
			return nil, bad("%s: nothing to change", protocol.MethodSetNetmapCache)
		}
		return empty{}, i.SetNetmapCache(*p.Off, func(o account.Options) error {
			return s.record(p.ID, func() error { return s.store.SetOptions(p.ID, o) })()
		})
	})
	handle(protocol.MethodClearNetmapCache, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ClearNetmapCache(ctx)
	})
}

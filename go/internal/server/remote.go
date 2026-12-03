package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A refusal of a device is an answer, not an error: the client has its own
// words for each one. Params are never logged, so the code of a pairing isn't.
func init() {
	handle(protocol.MethodRemoteList, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteList(), nil
	})
	handle(protocol.MethodRemoteProbe, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteProbe(ctx, p.Node), nil
	})
	handle(protocol.MethodRemotePair, func(s *Server, ctx context.Context, p protocol.RemotePairParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemotePair(ctx, p), nil
	})
	handle(protocol.MethodRemoteForget, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteForget(ctx, p.Node)
	})
	handle(protocol.MethodRemoteStatus, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteStatus(ctx, p.Node), nil
	})
	handle(protocol.MethodRemoteText, func(s *Server, ctx context.Context, p protocol.RemoteTextParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteText(ctx, p), nil
	})
	handle(protocol.MethodRemoteFiles, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteFiles(ctx, p.Node), nil
	})
	handle(protocol.MethodRemoteStorage, func(s *Server, ctx context.Context, p protocol.RemoteStorageParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteStorage(ctx, p), nil
	})
	handle(protocol.MethodRemoteChoices, func(s *Server, ctx context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteChoices(ctx, p.Node), nil
	})
	handle(protocol.MethodRemoteChange, func(s *Server, ctx context.Context, p protocol.RemoteChangeParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteChange(ctx, p), nil
	})
	handle(protocol.MethodRemoteConfirm, func(s *Server, ctx context.Context, p protocol.RemoteConfirmParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.RemoteConfirm(ctx, p), nil
	})
}

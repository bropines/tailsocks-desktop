package server

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func (s *Server) managedOff(id string, wipe bool) error {
	return s.record(id, func() error { return s.store.ManagedOff(id, wipe) })()
}

// Managing this computer, see managed.go of the supervisor. The answers with a
// code are never logged.
func init() {
	handle(protocol.MethodManagedSet, func(s *Server, ctx context.Context, p protocol.ManagedSetParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		record := s.record(p.ID, func() error {
			if p.On && s.closing {
				return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
			}
			return s.store.SetManaged(p.ID, p.On)
		})
		if p.On && !s.opt.Managed {
			return nil, fmt.Errorf("%w: this version of TailSocks cannot be managed yet", supervisor.ErrState)
		}
		if p.On {
			return empty{}, i.ManagedOn(ctx, p.Rights, record)
		}
		return empty{}, i.ManagedOff(record)
	})
	handle(protocol.MethodManagedEnd, func(s *Server, _ context.Context, _ empty) (any, error) {
		s.mu.Lock()
		all := slices.Collect(maps.Values(s.instances))
		s.mu.Unlock()
		return empty{}, s.cfg.EndManaged(all, func() error {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.store.EndManaged()
		})
	})
	handle(protocol.MethodManagedPage, func(s *Server, ctx context.Context, p protocol.ManagedPageParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.ManagedPage(ctx, p.Code), nil
	})
	handle(protocol.MethodManagedCode, func(s *Server, ctx context.Context, p protocol.ManagedNewCodeParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.ManagedCode(ctx, p.Rights)
	})
	handle(protocol.MethodManagedAccess, func(s *Server, _ context.Context, p protocol.ManagedAccessParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedAccess(p)
	})
	handle(protocol.MethodManagedKeep, func(s *Server, ctx context.Context, p protocol.ManagedChangeParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedKeep(ctx, p.Change)
	})
	handle(protocol.MethodManagedUndo, func(s *Server, ctx context.Context, p protocol.ManagedChangeParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedUndo(ctx, p.Change)
	})
	handle(protocol.MethodManagedElevate, func(s *Server, _ context.Context, p protocol.ManagedElevateParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedElevate(p.Node, p.Seconds)
	})
	handle(protocol.MethodManagedElevateNo, func(s *Server, _ context.Context, p protocol.ManagedElevateNoParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedElevateNo(p.Node, p.Why)
	})
	handle(protocol.MethodManagedElevateEnd, func(s *Server, _ context.Context, p protocol.ManagedElevateEndParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedElevateEnd(p.Node)
	})
	handle(protocol.MethodManagedHide, func(s *Server, _ context.Context, p protocol.ManagedCodeParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil {
			i.ManagedHide(p.Code)
		}
		return empty{}, err
	})
	handle(protocol.MethodManagedRemove, func(s *Server, _ context.Context, p protocol.DeviceParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedRemove(p.Node)
	})
	handle(protocol.MethodManagedSeen, func(s *Server, _ context.Context, p protocol.ManagedSeenParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return empty{}, i.ManagedSeen(p.Last, p.Events)
	})
}

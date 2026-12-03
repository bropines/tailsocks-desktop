package server

import (
	"context"
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
)

func init() {
	handle(protocol.MethodTaildropSend, func(s *Server, _ context.Context, p protocol.TaildropSendParams) (any, error) {
		i, err := s.instance(p.ID)
		if err == nil && len(p.Files) == 0 {
			err = bad("%s: no files", protocol.MethodTaildropSend)
		}
		if err != nil {
			return nil, err
		}
		ids, err := i.SendFiles(p.Node, p.Files)
		return protocol.TaildropSendResult{Sends: ids}, taildropError(err)
	})
	handle(protocol.MethodTaildropCancel, func(s *Server, _ context.Context, p protocol.TaildropSendID) (any, error) {
		return s.taildrop(p.ID, func(i *supervisor.Instance) error { return i.CancelSend(p.Send) })
	})
	handle(protocol.MethodTaildropRetry, func(s *Server, _ context.Context, p protocol.TaildropSendID) (any, error) {
		return s.taildrop(p.ID, func(i *supervisor.Instance) error { return i.RetrySend(p.Send) })
	})
	handle(protocol.MethodTaildropFolder, func(s *Server, _ context.Context, p protocol.TaildropFolderParams) (any, error) {
		return s.taildrop(p.ID, func(i *supervisor.Instance) error { return i.SetTaildropFolder(p.Folder) })
	})
	handle(protocol.MethodTaildropSave, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		return s.taildrop(p.ID, func(i *supervisor.Instance) error {
			i.SaveReceived()
			return nil
		})
	})
	handle(protocol.MethodTaildropHistory, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.TaildropHistory(), nil
	})
}

func (s *Server) taildrop(id string, f func(i *supervisor.Instance) error) (any, error) {
	i, err := s.instance(id)
	if err == nil {
		err = f(i)
	}
	return empty{}, taildropError(err)
}

func taildropError(err error) error {
	switch {
	case errors.Is(err, taildrop.ErrFile):
		return bad("%v", err)
	case errors.Is(err, taildrop.ErrState):
		return &protocol.Error{Code: protocol.CodeState, Message: err.Error()}
	}
	return err
}

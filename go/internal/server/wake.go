package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodAccountWake, func(s *Server, ctx context.Context, p protocol.WakeParams) (any, error) {
		mac, err := supervisor.ParseMAC(p.MAC)
		if err != nil {
			return nil, bad("%s", err.Error())
		}
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.Wake(ctx, p.Node, mac)
	})
}

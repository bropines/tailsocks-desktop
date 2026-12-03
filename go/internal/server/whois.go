package server

import (
	"context"
	"net/netip"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountWhoIs, func(s *Server, ctx context.Context, p protocol.WhoIsParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		_, noAddr := netip.ParseAddr(p.Addr)
		_, noPort := netip.ParseAddrPort(p.Addr)
		if noAddr != nil && noPort != nil {
			return nil, bad("this is no IP address, and no IP address with a port")
		}
		return i.WhoIs(ctx, p.Addr)
	})
}

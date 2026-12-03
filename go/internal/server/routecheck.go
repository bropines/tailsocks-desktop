package server

import (
	"context"
	"net/netip"

	"tailscale.com/net/tsaddr"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/routecheck"
)

func init() {
	handle(protocol.MethodRouteCheck, func(s *Server, ctx context.Context, _ empty) (any, error) {
		return s.routeCheck(ctx, s.snapshot()), nil
	})
}

// routeCheck needs no account, and sends nothing. Its text is hidden like the
// report is.
func (s *Server) routeCheck(ctx context.Context, snap protocol.Snapshot) protocol.RouteCheck {
	c := s.routeFacts(ctx, snap)
	c.Text = hider(snap).Hide(routeText(c))
	return c
}

func routeText(c protocol.RouteCheck) string { return routecheck.Text(c) }

func (s *Server) routeFacts(ctx context.Context, snap protocol.Snapshot) protocol.RouteCheck {
	return routecheck.Collect(ctx, routecheck.Options{Peer: peerAddress(snap)})
}

// peerAddress is the Tailscale address of a device that is online, to see
// where the traffic to the tailnet goes. "" if there is none.
func peerAddress(snap protocol.Snapshot) string {
	for _, a := range snap.Accounts {
		for _, p := range a.Peers {
			if !p.Online {
				continue
			}
			for _, ip := range p.IPs {
				if addr, err := netip.ParseAddr(ip); err == nil && addr.Is4() && tsaddr.IsTailscaleIP(addr) {
					return ip
				}
			}
		}
	}
	return ""
}

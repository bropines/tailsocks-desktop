package supervisor

import (
	"context"
	"fmt"
	"net"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Dial connects to addr through the account's own proxy, and never around it.
// A tailscaled that is not connected has no routes, and without the kill
// switch its proxy would connect directly. So it must be connected. It does
// not hold the lock for operations.
func (i *Instance) Dial(ctx context.Context, addr string) (net.Conn, error) {
	if err := i.needRunning(); err != nil {
		return nil, err
	}
	pid := i.View().PID
	auth, err := i.webAuth()
	if err != nil {
		return nil, err
	}
	// net/http also goes on without the context of its request.
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return nil, err
	}
	proxy, err := i.webAddr()
	if err != nil {
		return nil, err
	}
	conn, err := webTunnel(ctx, proxy, auth, addr)
	if err != nil {
		return nil, err
	}
	if v := i.View(); v.PID != pid || v.Process != protocol.ProcessRunning {
		conn.Close() // whoever has the port now may be another program
		return nil, fmt.Errorf("%w: the account was restarted meanwhile", ErrState)
	}
	return conn, nil
}

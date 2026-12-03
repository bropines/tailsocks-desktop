package server

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// portsWait is for the system's list of ports. Without it a change still
// tries to listen.
const portsWait = 3 * time.Second

func init() {
	handle(protocol.MethodAccountPorts, func(s *Server, ctx context.Context, p protocol.PortsParams) (any, error) {
		return s.setPorts(ctx, p)
	})
}

// setPorts: the order and the reasons are in ports.go of the supervisor.
func (s *Server) setPorts(ctx context.Context, p protocol.PortsParams) (a protocol.Account, err error) {
	i, err := s.instance(p.ID)
	if err != nil {
		return a, err
	}
	if p.Socks == nil && p.HTTP == nil {
		return a, bad("%s: nothing to change", protocol.MethodAccountPorts)
	}
	var busy func(port int) error
	err = i.SetPorts(func() (ports account.Ports, err error) {
		busy = s.notTailcat(portBusy(ctx)) // not with s.mu
		err = s.record(p.ID, func() error {
			if ports, err = s.store.ChoosePorts(p.ID, p.Socks, p.HTTP, busy); err != nil {
				return bad("%v", err)
			}
			return nil
		})()
		return ports, err
	}, func(ports account.Ports) error {
		// The check and the change are one step, so two accounts cannot get
		// the same port.
		return s.record(p.ID, func() error {
			if s.closing {
				return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
			}
			return s.store.SetPorts(p.ID, ports, busy)
		})()
	})
	if err != nil {
		return a, err
	}
	return i.View(), nil
}

// portBusy says why a port is not free. That is only true for a moment.
func portBusy(ctx context.Context) func(port int) error {
	ctx, cancel := context.WithTimeout(ctx, portsWait)
	defer cancel()
	listening := doctor.Listening(ctx)
	return func(port int) error {
		used, who := listening(port)
		switch {
		case who != "":
			return fmt.Errorf("port %d is in use by %s", port, who)
		case used:
			return fmt.Errorf("port %d is in use by another program", port)
		}
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return fmt.Errorf("port %d is in use or not allowed: %w", port, err)
		}
		return ln.Close()
	}
}

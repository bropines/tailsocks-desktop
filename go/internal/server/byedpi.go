package server

import (
	"context"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodAccountByeDPI, func(s *Server, ctx context.Context, p protocol.ByeDPIParams) (any, error) {
		return empty{}, s.setByeDPI(ctx, p)
	})
}

func (s *Server) setByeDPI(ctx context.Context, p protocol.ByeDPIParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	if p.On == nil && p.Flags == nil && p.NoIPv6 == nil && p.Program == nil {
		return bad("%s: nothing to change", protocol.MethodAccountByeDPI)
	}
	c := supervisor.ByeDPIChange{On: p.On, NoIPv6: p.NoIPv6}
	if p.Flags != nil {
		flags, err := account.CheckByeDPIFlags(*p.Flags)
		if err != nil {
			return bad("%v", err)
		}
		c.Flags = &flags
	}
	if p.Program != nil {
		program, err := account.CheckByeDPIProgram(*p.Program)
		if err != nil {
			return bad("%v", err)
		}
		c.Program = &program
	}
	err = i.SetByeDPI(c, func() (port int, err error) {
		busy := s.notTailcat(portBusy(ctx)) // not with s.mu
		err = s.record(p.ID, func() (err error) {
			port, err = s.store.FreePort(busy)
			return err
		})()
		return port, err
	}, func(o account.Options) error { return s.recordByeDPI(p.ID, o) })
	// The other accounts close the port too. For this one launch has done it.
	// What could not be written is in the views and the log.
	s.updateReach()
	return err
}

// recordByeDPI checks the port again: a TailCat tunnel may have got it since
// it was chosen.
func (s *Server) recordByeDPI(id string, o account.Options) error {
	return s.record(id, func() error {
		if s.closing {
			return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
		}
		if o.ByeDPIPort != 0 {
			if err := s.tailcat.has(o.ByeDPIPort); err != nil {
				return fmt.Errorf("%w. Try again", err)
			}
		}
		return s.store.SetByeDPI(id, o)
	})()
}

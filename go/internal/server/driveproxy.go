package server

import (
	"context"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodDriveProxy, func(s *Server, ctx context.Context, p protocol.DriveProxyParams) (any, error) {
		return empty{}, s.setDriveProxy(ctx, p)
	})
	handle(protocol.MethodDriveProxyLogin, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		return i.DriveProxyLogin()
	})
}

func (s *Server) setDriveProxy(ctx context.Context, p protocol.DriveProxyParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	if (p == protocol.DriveProxyParams{ID: p.ID}) {
		return bad("%s: nothing to change", protocol.MethodDriveProxy)
	}
	c := supervisor.DriveProxyChange{
		On: p.On, ReadOnly: p.ReadOnly, AllowRedirects: p.AllowRedirects, AllowAnyPages: p.AllowAnyPages,
		NewPort: p.NewPort, NewPassword: p.NewPassword,
	}
	return i.SetDriveProxy(c, func() (port int, err error) {
		busy := s.notTailcat(portBusy(ctx)) // not with s.mu
		err = s.record(p.ID, func() (err error) {
			port, err = s.store.FreePort(busy)
			return err
		})()
		return port, err
	}, func(n account.Settings) error { return s.recordDriveProxy(p.ID, n) })
}

// recordDriveProxy checks the port again, like recordByeDPI, if it is a new
// one or the proxy is turned on. Anything else must work even if somebody
// edited the files, such as to turn it off or a protection on.
func (s *Server) recordDriveProxy(id string, n account.Settings) error {
	return s.record(id, func() error {
		if s.closing {
			return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
		}
		var old account.Settings
		for _, a := range s.store.List() {
			if a.ID == id {
				old = a.Settings
			}
		}
		if port := n.DrivePort; port != 0 && (port != old.DrivePort || bool(n.DriveOn && !old.DriveOn)) {
			if err := s.tailcat.has(port); err != nil {
				return fmt.Errorf("%w. Choose a new port for the WebDAV proxy", err)
			}
		}
		return s.store.SetDriveProxy(id, n)
	})()
}

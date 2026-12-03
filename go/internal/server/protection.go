package server

import (
	"cmp"
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodAccountProxyAuth, func(s *Server, _ context.Context, p protocol.ProxyAuthParams) (any, error) {
		return s.proxyAuth(p)
	})
}

// proxyAuth never puts the password into an error or the log.
func (s *Server) proxyAuth(p protocol.ProxyAuthParams) (protocol.ProxyAuth, error) {
	var none protocol.ProxyAuth
	i, err := s.instance(p.ID)
	if err != nil {
		return none, err
	}
	want := &protocol.ProxyAuth{User: p.User, Password: p.Password}
	switch p.Action {
	case protocol.ProxyAuthGet, protocol.ProxyAuthClear:
		if *want != none {
			return none, bad("%s: %q takes no user name and no password", protocol.MethodAccountProxyAuth, p.Action)
		}
		if p.Action == protocol.ProxyAuthGet {
			return i.ProxyAuth()
		}
		want = nil
	case protocol.ProxyAuthGenerate:
		if p.Password != "" {
			return none, bad("%s: %q takes no password", protocol.MethodAccountProxyAuth, p.Action)
		}
		want.User = cmp.Or(p.User, supervisor.DefaultProxyUser)
		want.Password = supervisor.NewProxyPassword()
	case protocol.ProxyAuthSet:
	default:
		return none, bad("%s: there is no such action", protocol.MethodAccountProxyAuth)
	}
	if want != nil {
		if err := supervisor.CheckProxyAuth(*want); err != nil {
			return none, bad("%v", err)
		}
	}
	err = i.SetProxyAuth(want, func(o account.Options) error {
		return s.record(p.ID, func() error { return s.store.SetOptions(p.ID, o) })()
	})
	if err == nil {
		s.checkPAC() // a password decides whether its file can name SOCKS5
	}
	return none, err
}

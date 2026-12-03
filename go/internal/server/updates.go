package server

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodUpdateProxy, func(s *Server, ctx context.Context, p protocol.UpdateProxyParams) (any, error) {
		return s.updates.Proxy(ctx, p.Route), nil
	})
	handle(protocol.MethodUpdateCheck, func(s *Server, ctx context.Context, p protocol.UpdateParams) (any, error) {
		return s.updates.Check(ctx, p), nil
	})
}

// accountProxy is the address of the HTTP proxy of an account, or the reason
// why it cannot be used. The proxies listen on 127.0.0.1.
func (s *Server) accountProxy(id string) (string, error) {
	s.mu.Lock()
	list := s.store.List()
	s.mu.Unlock()
	i := slices.IndexFunc(list, func(a account.Account) bool { return a.ID == id })
	if i < 0 {
		return "", fmt.Errorf("the account %.40q for the way to GitHub does not exist any more", id)
	}
	a := list[i]
	switch {
	case !a.Enabled:
		return "", fmt.Errorf("the account %q is turned off, so its proxy is closed", a.Name)
	case a.Options.ProxyAuth != "":
		return "", fmt.Errorf("the proxy of the account %q needs a password, and a check has none", a.Name)
	}
	// SOCKS5 first, with the names asked through it. Its login is not used here
	// either, so a password is refused above for both.
	if a.SocksPort <= 0 {
		return "", fmt.Errorf("the account %q has no SOCKS5 port", a.Name)
	}
	return "socks5h://127.0.0.1:" + strconv.Itoa(a.SocksPort), nil
}

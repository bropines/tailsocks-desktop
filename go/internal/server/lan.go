package server

import (
	"context"
	"net/netip"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"tailscale.com/net/lanaddr"
)

func init() {
	handle(protocol.MethodLANAddresses, func(s *Server, _ context.Context, p protocol.AccountParams) (any, error) {
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		offers, err := i.LANAddresses()
		return protocol.LANAddresses{Offers: offers}, err
	})
	handle(protocol.MethodAccountLAN, func(s *Server, _ context.Context, p protocol.LANParams) (any, error) {
		return empty{}, s.setLAN(p)
	})
}

func (s *Server) setLAN(p protocol.LANParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	opens := p.Addresses != nil || p.Return != nil || p.ThisComputer != nil
	if len(p.Close) > 0 == opens {
		return bad("%s: there must be either something to close or another change", protocol.MethodAccountLAN)
	}
	change := supervisor.LANChange{Return: p.Return, ThisComputer: p.ThisComputer}
	for _, a := range p.Close {
		ip, err := netip.ParseAddr(a)
		if err != nil {
			return bad("%q is not an address", a)
		}
		change.Close = append(change.Close, ip)
	}
	if p.Addresses != nil {
		addrs := []lanaddr.Address{}
		for _, a := range *p.Addresses {
			ip, err := netip.ParseAddr(a.Address)
			if err != nil {
				return bad("%q is not an address", a.Address)
			}
			addrs = append(addrs, lanaddr.Address{Interface: a.Interface, Addr: ip})
		}
		if len(addrs) == 0 && (p.Return != nil || p.ThisComputer != nil) {
			return bad("%s: without an address there is nothing else to set", protocol.MethodAccountLAN)
		}
		if _, err := account.LANText(addrs); err != nil {
			return bad("%v", err)
		}
		change.Addresses = &addrs
	}
	// Only what would be offered now. tailscaled checks it again.
	check := func(addrs []lanaddr.Address) error {
		offers, err := i.LANAddresses()
		if err != nil {
			return err
		}
		for _, a := range addrs {
			if !slices.ContainsFunc(offers, func(o protocol.LANOffer) bool {
				return o.Interface == a.Interface && o.Address == a.Addr.String()
			}) {
				return bad("%v is not an address of the local network that can be opened now", a)
			}
			if err := i.LANPortsFree(a); err != nil {
				return bad("%v", err)
			}
		}
		return nil
	}
	return i.SetLAN(change, check, func(o account.Options) error {
		return s.record(p.ID, func() error { return s.store.SetOptions(p.ID, o) })()
	})
}

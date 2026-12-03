package server

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func init() {
	handle(protocol.MethodAccountSettings, func(s *Server, _ context.Context, p protocol.SettingsParams) (any, error) {
		return empty{}, s.setSettings(p)
	})
}

func (s *Server) setSettings(p protocol.SettingsParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	if (p == protocol.SettingsParams{ID: p.ID}) {
		return bad("%s: nothing to change", protocol.MethodAccountSettings)
	}
	var ports *string
	if p.OpenPorts != nil {
		text, list, err := account.ParsePorts(*p.OpenPorts)
		if err != nil {
			return bad("%v", err)
		}
		if err := s.checkOpenPorts(list); err != nil {
			return err
		}
		ports = &text
	}
	return i.SetSettings(func(n *account.Settings) error {
		if p.RestartLimit != nil {
			if err := n.SetRestartLimit(*p.RestartLimit); err != nil {
				return bad("%v", err)
			}
		}
		setIf(&n.OpenSocks, p.OpenSocks)
		setIf(&n.OpenHTTP, p.OpenHTTP)
		setIf(&n.Strict, p.Strict)
		setIf(&n.OpenPorts, ports)
		setIf((*bool)(&n.OpenUDP), p.OpenUDP)
		setIf(&n.StopIfOpen, p.StopIfOpen)
		if p.ExitDirectAuto != nil && *p.ExitDirectAuto && !bool(n.ExitDirectAuto) {
			if err := i.KillSwitchOff(); err != nil {
				return bad("going direct by itself: %v", err)
			}
		}
		setIf((*bool)(&n.ExitDirectAuto), p.ExitDirectAuto)
		return nil
	}, func(n account.Settings) error {
		return s.record(p.ID, func() error { return s.store.SetSettings(p.ID, n) })()
	})
}

// checkOpenPorts says no to the proxies, which have settings of their own.
func (s *Server) checkOpenPorts(ports []account.Port) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range ports {
		if err := s.tailcat.listensAt(p.Number); err != nil && !p.UDP {
			return bad("%v", err)
		}
		for _, a := range s.store.List() {
			if !p.UDP && (p.Number == a.SocksPort || p.Number == a.HTTPPort) {
				return bad("port %d is a proxy of the account %q: it has a setting of its own", p.Number, a.Name)
			}
			if !p.UDP && p.Number == a.Options.ByeDPIPort {
				return bad("port %d is for ByeDPI of the account %q: it stays closed to the tailnet, because it has no password", p.Number, a.Name)
			}
			if !p.UDP && p.Number == a.Settings.DrivePort {
				return bad("port %d is for the WebDAV proxy of the account %q: it always stays closed to the tailnet", p.Number, a.Name)
			}
			if !p.UDP && p.Number == a.Settings.PACPort {
				return bad("port %d is for the PAC file of the account %q: it always stays closed to the tailnet", p.Number, a.Name)
			}
		}
		for _, c := range s.store.Closed() {
			if !p.UDP && p.Number == c.Port {
				return bad("port %d belonged to a proxy of an account that has it no more, and it is not certain yet that its tailscaled has ended. "+
					"Try again about three minutes after nothing listens on this port any more, or use another port", p.Number)
			}
		}
	}
	return nil
}

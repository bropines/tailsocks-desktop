package server

import (
	"context"
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodByeDPIAvailable, func(s *Server, _ context.Context, _ empty) (any, error) {
		return protocol.ByeDPIAvailable{Bundled: s.cfg.BundledByeDPI() == nil}, nil
	})
}

// firstWay is what a new account is recorded with, see protocol.FirstWay.
type firstWay struct {
	byeDPI          bool
	proxy, password string
}

func (s *Server) firstWay(p *protocol.FirstWay) (w firstWay, err error) {
	if p == nil {
		return w, nil
	}
	chosen := 0
	for _, is := range []bool{p.ByeDPI, p.Proxy != "", p.Preset != ""} {
		if is {
			chosen++
		}
	}
	if chosen != 1 || p.Password != "" && p.Proxy == "" {
		return w, bad("%s: choose ByeDPI, a proxy or a saved one", protocol.MethodAccountAdd)
	}
	switch {
	case p.ByeDPI:
		w.byeDPI = true
		return w, s.cfg.BundledByeDPI()
	case p.Preset != "":
		preset, err := s.presets.Get(p.Preset)
		if err != nil {
			return w, presetError(p.Preset, err)
		}
		w.proxy, w.password = preset.Proxy, preset.Password
	default:
		if w.proxy, w.password, err = account.ParseControlProxy(p.Proxy); err != nil {
			return w, bad("%v", err)
		}
		if p.Password != "" {
			w.password = p.Password
		}
	}
	if err := account.CheckControlProxyPassword(w.proxy, w.password); err != nil {
		return w, bad("%v", err)
	}
	return w, nil
}

// addWith records the account together with its way, or nothing. It needs mu.
func (s *Server) addWith(p protocol.AddParams, w firstWay, busy func(port int) error) (*supervisor.Instance, error) {
	a, err := s.store.Prepare(p.Name, p.ControlURL, busy)
	if err != nil {
		return nil, bad("%v", err)
	}
	a.Options.ControlProxy = w.proxy
	if w.byeDPI {
		if a.Options.ByeDPIPort, err = s.store.FreePortFor(a, busy); err != nil {
			return nil, err
		}
	}
	var i *supervisor.Instance
	err = s.cfg.AddNew(a, w.password, s.exists, func(a account.Account) error {
		if err := s.store.Insert(a); err != nil {
			return bad("%v", err)
		}
		made, err := supervisor.New(s.cfg, a)
		if err != nil {
			return errors.Join(err, s.store.Remove(a.ID))
		}
		i, s.instances[a.ID] = made, made
		return nil
	})
	return i, err
}

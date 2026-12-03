package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodProxyPresets, func(s *Server, _ context.Context, _ empty) (any, error) {
		return s.listPresets(), nil
	})
	handle(protocol.MethodProxyPresetSave, func(s *Server, _ context.Context, p protocol.ProxyPresetSaveParams) (any, error) {
		if err := s.savePreset(p); err != nil {
			return nil, err
		}
		return s.listPresets(), nil
	})
	handle(protocol.MethodProxyPresetRemove, func(s *Server, _ context.Context, p protocol.ProxyPresetParams) (any, error) {
		if err := s.presets.Remove(p.Preset); err != nil {
			return nil, presetError(p.Preset, err)
		}
		return s.listPresets(), nil
	})
	handle(protocol.MethodProxyPresetUse, func(s *Server, _ context.Context, p protocol.ProxyPresetUseParams) (any, error) {
		return empty{}, s.usePreset(p)
	})
}

// listPresets leaves the passwords out.
func (s *Server) listPresets() protocol.ProxyPresets {
	all, err := s.presets.List()
	out := protocol.ProxyPresets{Presets: []protocol.ProxyPreset{}}
	for _, p := range all {
		out.Presets = append(out.Presets, protocol.ProxyPreset{ID: p.ID, Name: p.Name, Proxy: p.Proxy, Password: p.Password != ""})
	}
	if err != nil {
		out.Problem = err.Error()
	}
	return out
}

func presetError(id string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return &protocol.Error{Code: protocol.CodeNotFound, Message: fmt.Sprintf("there is no preset %.40q", id)}
	}
	return err
}

func (s *Server) savePreset(p protocol.ProxyPresetSaveParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	address, password, err := i.ControlProxy()
	if err != nil {
		return err
	}
	if address == "" || address == account.NoControlProxy {
		return fmt.Errorf("%w: this account has no proxy address to save", supervisor.ErrState)
	}
	return s.presets.Add(p.Name, address, password)
}

func (s *Server) usePreset(p protocol.ProxyPresetUseParams) error {
	i, err := s.instance(p.ID)
	if err != nil {
		return err
	}
	preset, err := s.presets.Get(p.Preset)
	if err != nil {
		return presetError(p.Preset, err)
	}
	// Both, so that a preset without a password also removes an old one.
	return s.changeControl(i, p.ID, supervisor.ControlChange{Proxy: &preset.Proxy, Password: &preset.Password})
}

package server

import (
	"context"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/trustednet"
)

const trustedInterval = 15 * time.Second

type trustedWatch struct {
	mu       sync.Mutex
	network  trustednet.Network
	problem  string
	accounts map[string]string
}

func matchesTrusted(key, list string) bool {
	if key == "" {
		return false
	}
	for _, entry := range strings.Split(list, "\n") {
		if key == entry {
			return true
		}
	}
	return false
}

func (s *Server) watchTrustedNetworks() {
	s.checkTrustedNetworks(s.ctx)
	ticker := time.NewTicker(trustedInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.checkTrustedNetworks(s.ctx)
		}
	}
}

func (s *Server) checkTrustedNetworks(ctx context.Context) {
	accounts, instances := s.accountsWithInstances()
	needNetwork := false
	for _, a := range accounts {
		if a.Enabled && a.Settings.TrustedOn {
			needNetwork = true
			break
		}
	}
	var network trustednet.Network
	var problem string
	if needNetwork {
		read := s.opt.TrustedNetwork
		if read == nil {
			read = trustednet.New().Read
		}
		var err error
		network, err = read(ctx)
		if err != nil {
			network = trustednet.Network{}
			problem = err.Error()
		}
	}
	problems := make(map[string]string)
	for _, a := range accounts {
		i := instances[a.ID]
		if i == nil {
			continue
		}
		paused, err := i.HasTrustedPause()
		if err != nil {
			problems[a.ID] = err.Error()
			continue
		}
		if !paused && (!a.Enabled || !a.Settings.TrustedOn) {
			continue
		}
		trusted := a.Settings.TrustedOn && matchesTrusted(network.Key, a.Settings.TrustedNetworks)
		enabled := func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.closing || s.instances[a.ID] != i {
				return false
			}
			for _, current := range s.store.List() {
				if current.ID == a.ID {
					return current.Enabled
				}
			}
			return false
		}
		if err := i.TrustedNetwork(ctx, trusted, enabled); err != nil {
			problems[a.ID] = err.Error()
		}
	}
	s.trusted.mu.Lock()
	changed := s.trusted.network != network || s.trusted.problem != problem || !maps.Equal(s.trusted.accounts, problems)
	s.trusted.network, s.trusted.problem, s.trusted.accounts = network, problem, problems
	s.trusted.mu.Unlock()
	if changed {
		s.changed()
	}
}

// trustedSettings returns a snapshot for the settings screen.
func (s *Server) trustedSettings(id string) (account.Settings, trustednet.Network, string, string, bool) {
	s.mu.Lock()
	var settings account.Settings
	found := false
	for _, a := range s.store.List() {
		if a.ID == id {
			settings, found = a.Settings, true
			break
		}
	}
	s.mu.Unlock()
	s.trusted.mu.Lock()
	defer s.trusted.mu.Unlock()
	return settings, s.trusted.network, s.trusted.problem, s.trusted.accounts[id], found
}

func init() {
	handle(protocol.MethodTrustedNetwork, func(s *Server, ctx context.Context, p protocol.AccountParams) (any, error) {
		settings, network, problem, actionProblem, found := s.trustedSettings(p.ID)
		if !found {
			return nil, notFound(p.ID)
		}
		// With the feature off there is no background polling. Read once for
		// the settings page, without switching it on.
		if !settings.TrustedOn {
			read := s.opt.TrustedNetwork
			if read == nil {
				read = trustednet.New().Read
			}
			var err error
			network, err = read(ctx)
			if err != nil {
				network = trustednet.Network{}
				problem = err.Error()
			}
		}
		networks := []string{}
		if settings.TrustedNetworks != "" {
			networks = strings.Split(settings.TrustedNetworks, "\n")
		}
		return protocol.TrustedNetwork{On: settings.TrustedOn, Networks: networks, Key: network.Key, Name: network.Name,
			Source: network.Source, FallbackReason: network.Problem, Problem: problem, ActionProblem: actionProblem,
			Trusted: settings.TrustedOn && matchesTrusted(network.Key, settings.TrustedNetworks)}, nil
	})
	handle(protocol.MethodSetTrustedNetwork, func(s *Server, ctx context.Context, p protocol.TrustedNetworkParams) (any, error) {
		if p.On == nil && p.Networks == nil {
			return nil, bad("nothing to change")
		}
		i, err := s.instance(p.ID)
		if err != nil {
			return nil, err
		}
		if p.Networks != nil {
			for _, n := range *p.Networks {
				if n == "" || strings.ContainsAny(n, "\r\n") {
					return nil, bad("invalid network identity")
				}
			}
		}
		err = i.SetSettings(func(n *account.Settings) error {
			if p.On != nil {
				n.TrustedOn = *p.On
			}
			if p.Networks != nil {
				n.TrustedNetworks = strings.Join(*p.Networks, "\n")
			}
			return nil
		}, func(n account.Settings) error {
			return s.record(p.ID, func() error { return s.store.SetSettings(p.ID, n) })()
		})
		if err != nil {
			return nil, err
		}
		s.checkTrustedNetworks(ctx)
		return empty{}, nil
	})
}

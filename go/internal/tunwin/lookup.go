package tunwin

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// One lookup in the network's DNS, see tunservice's Looker. The block's part
// is in wfpblock: two filters in a session of their own, which Windows ends
// with the service's process. They name the program by its path, the user
// LocalService, the network adapter and the servers.

// lookupProgram is next to tailscaled.exe.
const lookupProgram = "tailsocks-lookup.exe"

// LookupHost is the part of Host that only a lookup needs.
type LookupHost interface {
	// Networks returns all adapters, the DNS servers in the settings of each
	// by its number, and all routes. tunnel is the number (LUID) of our
	// adapter, or 0.
	Networks(tunnel uint64) (links []netask.Link, dns map[int][]netip.Addr, routes []netask.Route, err error)
	// RunLookup runs the program as LocalService, without arguments and
	// environment, and returns its output when it has ended.
	RunLookup(ctx context.Context, path string, question []byte) ([]byte, error)
}

// LookupFirewall is the part of Firewall that only a lookup needs.
type LookupFirewall interface {
	OpenLookup(program string, luid uint64, servers []netip.Addr) error
	CloseLookup() error
}

var _ tunservice.Looker = (*System)(nil)

var errNoLookup = errors.New("this Windows has no part for a lookup")

// Profiles is next to the service's folder: tailscaled, started without
// flags, keeps its state and its profiles there (docs/TUN.md). All owners
// share it, and tailscaled names one of its profiles, so the record is that
// of its current one.
func (s *System) Profiles(string) string {
	dir := strings.TrimRight(s.dir, `\/`)
	if i := strings.LastIndexAny(dir, `\/`); i > 0 {
		return dir[:i] + dir[i:i+1] + "profile-data"
	}
	return "" // a folder that does not exist
}

func (s *System) lookupProgram() string {
	return s.tailscaled[:strings.LastIndexByte(s.tailscaled, '\\')+1] + lookupProgram
}

// checkLookup keeps the service from starting a program that somebody else
// can replace. The program's folder is also what the block goes by.
func (s *System) checkLookup() error {
	if err := checkChain(s.lookupProgram(), 2, s.host.Security); err != nil {
		return fmt.Errorf("%s must be in a folder that only administrators can change: %w", lookupProgram, err)
	}
	return nil
}

func (s *System) Network() (n netask.Network, err error) {
	h, ok := s.host.(LookupHost)
	if !ok {
		return n, errNoLookup
	}
	// Without its number it is not known what is behind the tunnel.
	tunnel, _, err := s.host.TunnelLUID()
	if err != nil {
		return n, fmt.Errorf("our own adapter is not known: %w", err)
	}
	links, dns, routes, err := h.Networks(tunnel)
	if err != nil {
		return n, err
	}
	return netask.Find(links, routes, func(l netask.Link) ([]netip.Addr, error) { return dns[l.Index], nil })
}

// OpenLookup is only for while the block is on. The local network is always
// closed by it, so lan is not used.
func (s *System) OpenLookup(_ bool, n netask.Network) error {
	fw, ok := s.fw.(LookupFirewall)
	if !ok {
		return errNoLookup
	}
	if err := s.checkLookup(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.blocking {
		return errors.New("there is no block that a lookup could pass")
	}
	s.looking = true
	if err := fw.OpenLookup(s.lookupProgram(), n.LUID, n.Servers); err != nil {
		s.looking = false
		return err
	}
	return nil
}

func (s *System) CloseLookup(bool) error {
	fw, ok := s.fw.(LookupFirewall)
	if !ok {
		return nil // it could not open one
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.looking = false
	return fw.CloseLookup()
}

func (s *System) RunLookup(ctx context.Context, question []byte) ([]byte, error) {
	h, ok := s.host.(LookupHost)
	if !ok {
		return nil, errNoLookup
	}
	if err := s.checkLookup(); err != nil {
		return nil, err
	}
	return h.RunLookup(ctx, s.lookupProgram(), question)
}

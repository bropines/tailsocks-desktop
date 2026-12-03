package tunwin

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// TUN via hev on Windows (docs/TUN.md, "TUN через hev"). The guard is the
// block of the native kill switch (package wfpblock), made for the account's
// tailscaled.exe: persistent filters let out past the tunnel only that
// program, loopback, DHCP and neighbour discovery, and close DNS outside the
// tunnel. Once hev's adapter is there, Linked opens the block for it. The
// two modes never run together, and the native side touches the filters
// only while its own tailscaled runs with the block (syncLocked). The local
// network stays closed, as in the native mode (LimitLANClosed): HevGuard.LAN
// changes nothing here. NOT CHECKED on Windows.

// HevWindows is what the real Host has for hev, see host_windows.go.
type HevWindows interface {
	// HevFirewall is the block for this tailscaled.exe.
	HevFirewall(tailscaled string) Firewall
	// HevLUID is the number of hev's adapter; ok is false without one.
	HevLUID() (luid uint64, ok bool, err error)
}

type winHev struct {
	tunservice.HevBase
	sys  *System
	host HevWindows
	fw   Firewall // of the last Guard
	// forward is true once the filters for VMs and containers could be
	// added for the tunnel: then a missing one is a damage too.
	forward bool
	link    func() (bool, error) // for tests; nil is HevBase.Link
}

// Link is tunservice.HevSystem.
func (h *winHev) Link() (bool, error) {
	if h.link != nil {
		return h.link()
	}
	return h.HevBase.Link()
}

// Hev is tunservice.HevHost; nil if the host cannot run hev.
func (s *System) Hev() tunservice.HevSystem {
	host, ok := s.host.(HevWindows)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hev == nil {
		s.hev = &winHev{
			sys:  s,
			host: host,
			HevBase: tunservice.HevBase{
				Program: filepath.Join(filepath.Dir(s.tailscaled), tunservice.HevProgram+".exe"),
				Dir:     s.dir,
				Tun:     hev.WindowsTun,
				GUID:    hev.WindowsGUID,
				Steps:   hev.WindowsPlan(),
				Check: func(path string) error {
					if err := checkChain(path, 2, s.host.Security); err != nil {
						return fmt.Errorf("hev must be in a folder that only administrators can change: %w", err)
					}
					return nil
				},
			},
		}
	}
	return s.hev
}

// firewall checks the program that the block lets out: whoever can replace
// it gets around the block.
func (h *winHev) firewall(g tunservice.HevGuard) (Firewall, error) {
	if g.Tailscaled == "" { // checkChain refuses what is not a full local path
		return nil, errors.New("TUN via hev needs the full path of the account's tailscaled.exe")
	}
	if err := checkChain(g.Tailscaled, 2, h.sys.host.Security); err != nil {
		return nil, fmt.Errorf("the account's tailscaled.exe must be in a folder that only administrators can change, since the block lets it out: %w", err)
	}
	return h.host.HevFirewall(g.Tailscaled), nil
}

// CheckGuard is tunservice.HevChecker: "hev-on" refuses a tailscaled.exe that
// the block could not let out before anything changes (PC run, case 11).
func (h *winHev) CheckGuard(g tunservice.HevGuard) error {
	_, err := h.firewall(g)
	return err
}

// Guard sets up the block for the account's tailscaled.exe. If that program
// is refused, as when it was moved to a folder that users can change after
// "hev-on", the block is set up all the same, for the service's own
// tailscaled.exe, which does not run in this mode: everything is blocked
// until the path is fixed or TUN via hev is off, and the error says why.
// Never no block at all (PC run, case 11: traffic went direct).
func (h *winHev) Guard(g tunservice.HevGuard) error {
	fw, err := h.firewall(g)
	if err != nil {
		closed := h.host.HevFirewall(h.sys.tailscaled)
		h.fw = closed
		if ierr := closed.Install(); ierr != nil {
			return errors.Join(err, ierr)
		}
		return fmt.Errorf("%w; all traffic is blocked until then or until TUN via hev is turned off", err)
	}
	h.fw = fw
	if err := fw.Install(); err != nil {
		return err
	}
	if up, err := h.Link(); err == nil && up {
		return h.Linked() // Install keeps the tunnel's filters, but they may be gone
	}
	return nil
}

func (h *winHev) Unguard() error {
	fw := h.fw
	if fw == nil {
		fw = h.host.HevFirewall(h.sys.tailscaled) // removing needs no program
	}
	return fw.Remove()
}

// Guarding compares the filters that should be there with those that are:
// the block, and while hev's adapter is there the tunnel's, also those for
// VMs once they could be added. A missing filter makes it false, with an
// error that names it, so that the service restores it and says so (PC run
// 3c: a deleted tunnel/forward-v4/to-tunnel went unnoticed).
func (h *winHev) Guarding(g tunservice.HevGuard) (bool, error) {
	fw, err := h.firewall(g)
	if err != nil {
		return false, err
	}
	st, err := fw.State()
	if err != nil {
		return false, err
	}
	up, err := h.Link()
	if err != nil {
		return false, err
	}
	missing := slices.Clone(st.Missing)
	if up {
		missing = append(missing, st.TunnelMissing...)
		if h.forward {
			missing = append(missing, st.ForwardMissing...)
		}
		if !st.Tunnel && len(st.TunnelMissing) == 0 {
			missing = append(missing, "the tunnel's filters")
		}
	}
	if len(missing) > 0 {
		return false, fmt.Errorf("missing in the Windows Filtering Platform: %s", strings.Join(missing, ", "))
	}
	return true, nil
}

// Linked opens the block for hev's adapter.
func (h *winHev) Linked() error {
	if h.fw == nil {
		return errors.New("the block is not set up")
	}
	luid, ok, err := h.host.HevLUID()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("hev's adapter is not there")
	}
	warning, err := h.fw.SetTunnel(luid)
	if warning != "" {
		h.sys.logf("hev: %s", warning)
	}
	h.forward = err == nil && warning == ""
	return err
}

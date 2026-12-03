package tunwin

import (
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// hevComputer is a computer that can run hev. Each block it makes says for
// which tailscaled.exe.
type hevComputer struct{ *computer }

type blockFor struct {
	*computer
	path string
}

func (b blockFor) Install() error {
	err := b.computer.Install()
	if err == nil {
		b.change(func() { b.did("block lets out %s", b.path) })
	}
	return err
}

func (h hevComputer) HevFirewall(tailscaled string) Firewall { return blockFor{h.computer, tailscaled} }
func (h hevComputer) HevLUID() (uint64, bool, error)         { return h.TunnelLUID() }

func newHev(t *testing.T) (*winHev, *computer) {
	c := newComputer()
	s := NewSystem(exe, t.TempDir(), hevComputer{c}, c, (&logs{}).logf)
	h := s.Hev().(*winHev)
	return h, c
}

const portable = `C:\Users\ann\tailscaled.exe`

// PC run, case 11: a tailscaled.exe that users can change is refused before
// anything changes, and a recorded wish for one gets the whole block, never
// none.
func TestHevPortableTailscaled(t *testing.T) {
	h, c := newHev(t)
	g := tunservice.HevGuard{Owner: sidAnn, Tailscaled: portable}
	if err := h.CheckGuard(g); err == nil || !strings.Contains(err.Error(), "only administrators") {
		t.Fatalf("check: %v", err)
	}
	if got := c.took(); got != "" {
		t.Fatalf("the check changed something: %s", got)
	}
	err := h.Guard(g)
	if err == nil || !strings.Contains(err.Error(), "all traffic is blocked") {
		t.Fatalf("guard: %v", err)
	}
	// The block is there, and it lets out only the service's own
	// tailscaled.exe, which does not run in this mode.
	if got := c.took(); got != "install, block lets out "+exe {
		t.Fatalf("calls %s", got)
	}
	if on, err := h.Guarding(g); on || err == nil {
		t.Errorf("guarding %v, %v", on, err)
	}
	if err := h.CheckGuard(tunservice.HevGuard{Owner: sidAnn, Tailscaled: exe}); err != nil {
		t.Errorf("the installed one: %v", err)
	}
	if err := h.CheckGuard(tunservice.HevGuard{Owner: sidAnn, Tailscaled: "tailscaled.exe"}); err == nil {
		t.Error("a relative path")
	}
}

// PC run 3c: a filter of the tunnel that another program deletes, also one
// for VMs, makes Guarding false with its name; Guard restores it.
func TestHevGuardingSeesTunnelFilters(t *testing.T) {
	h, c := newHev(t)
	up := false
	h.link = func() (bool, error) { return up, nil }
	g := tunservice.HevGuard{Owner: sidAnn, Tailscaled: exe}
	if err := h.Guard(g); err != nil {
		t.Fatal(err)
	}
	if on, err := h.Guarding(g); !on || err != nil {
		t.Fatalf("without the tunnel: %v, %v", on, err)
	}
	up, c.luid = true, 7
	if on, err := h.Guarding(g); on || err == nil {
		t.Fatalf("the tunnel is there, its filters are not: %v, %v", on, err)
	}
	if err := h.Linked(); err != nil || c.tunnel != 7 {
		t.Fatal(err)
	}
	if on, err := h.Guarding(g); !on || err != nil {
		t.Fatalf("linked: %v, %v", on, err)
	}
	const fwd = "TailSocks kill switch: tunnel/forward-v4/to-tunnel"
	c.change(func() { c.forwardGone = []string{fwd} })
	on, err := h.Guarding(g)
	if on || err == nil || !strings.Contains(err.Error(), fwd) {
		t.Fatalf("a filter for VMs is gone: %v, %v", on, err)
	}
	if err := h.Guard(g); err != nil {
		t.Fatal(err)
	}
	if on, err := h.Guarding(g); !on || err != nil {
		t.Fatalf("restored: %v, %v", on, err)
	}
	c.change(func() { c.tunnelGone = []string{"TailSocks kill switch: tunnel/connect-v4/stray"} })
	if on, err := h.Guarding(g); on || err == nil || !strings.Contains(err.Error(), "stray") {
		t.Fatalf("stray is gone: %v, %v", on, err)
	}
	c.change(func() { c.tunnelGone = nil; c.damaged = true })
	if on, err := h.Guarding(g); on || err == nil || !strings.Contains(err.Error(), "a filter") {
		t.Fatalf("a filter of the block is gone: %v, %v", on, err)
	}
	// Where the filters for VMs could never be added, their absence is no
	// damage: it was said once when the tunnel was opened.
	c.change(func() { c.damaged = false; c.warning = "VMs and containers get no network" })
	if err := h.Linked(); err != nil {
		t.Fatal(err)
	}
	c.change(func() { c.forwardGone = []string{fwd} })
	if on, err := h.Guarding(g); !on || err != nil {
		t.Fatalf("without filters for VMs: %v, %v", on, err)
	}
}

package tunservice

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
)

// linuxHev is TUN via hev on Linux: policy routing, see hev.LinuxPlan, and
// the DNS guard, see hev_dns_linux.go.
type linuxHev struct {
	HevBase
	ipv6 bool
	dns  hevDNSGuard
}

// hevDNSGuard is hevDNS; tests replace it.
type hevDNSGuard interface {
	Put(uid uint32) error
	Remove() error
	On(uid uint32) (bool, error)
}

// Hev is HevHost.
func (l *linux) Hev() HevSystem {
	_, err := os.Stat("/proc/net/if_inet6")
	ipv6 := err == nil
	program := filepath.Join(filepath.Dir(l.tailscaled), HevProgram)
	wrap := hevScope(systemdRun())
	return &linuxHev{ipv6: ipv6, dns: hevDNS{}, HevBase: HevBase{
		Program: program,
		Wrap:    wrap,
		Execd:   func(pid int) (bool, error) { return runs(pid, program) },
		Dir:     l.dir,
		Tun:     hev.LinuxTun,
		Steps:   hev.LinuxPlan(ipv6),
		Check: func(path string) error {
			real, err := filepath.EvalSymlinks(path)
			if err == nil {
				err = onlyRoot(real, rootOwned)
			}
			return err
		},
	}}
}

// CheckGuard is HevChecker: "hev-on" refuses a kernel on which the account's
// tailscaled cannot bind its sockets past the tunnel (patch 99p), before
// anything changes.
func (h *linuxHev) CheckGuard(HevGuard) error {
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return nil // tailscaled then says why it cannot connect, if it cannot
	}
	return hev.LinuxBindable(strings.TrimSpace(string(release)))
}

// Guard sets up the DNS guard for the owner. The plan's steps are the
// service's, which it does and puts back (VM run 03.12: doing them here too
// failed the guard with "File exists"). The service records that the guard
// may be there before it calls Guard, so a crash leaves nothing unknown.
func (h *linuxHev) Guard(g HevGuard) error {
	uid, err := hevUID(g)
	if err != nil {
		return err
	}
	return h.dns.Put(uid)
}

// Unguard removes the DNS guard; the steps' undo is the service's.
func (h *linuxHev) Unguard() error { return h.dns.Remove() }

// Guarding looks for the DNS guard of this owner, and the rule and the
// blackhole of each family.
func (h *linuxHev) Guarding(g HevGuard) (bool, error) {
	uid, err := hevUID(g)
	if err != nil {
		return false, err
	}
	if on, err := h.dns.On(uid); err != nil || !on {
		return false, err
	}
	fs := []string{"-4"}
	if h.ipv6 {
		fs = append(fs, "-6")
	}
	for _, f := range fs {
		rules, err := h.Output(hev.Cmd{Args: []string{"ip", f, "rule", "show"}})
		if err != nil {
			return false, err
		}
		routes, err := h.Output(hev.Cmd{Args: []string{"ip", f, "route", "show", "table", hev.LinuxTable}})
		if err != nil && !strings.Contains(err.Error(), "No such") {
			return false, err
		}
		if !hev.LinuxGuarded(rules, routes) {
			return false, nil
		}
	}
	return true, nil
}

// Dynamic is a rule for each interface, see hev.LinuxBypass.
func (h *linuxHev) Dynamic() ([]hev.Step, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, i := range ifs {
		names = append(names, i.Name)
	}
	return hev.LinuxBypass(names, h.ipv6), nil
}

// systemdRun is systemd-run's full path when systemd runs the computer, or
// "". Without systemd nothing ends hev with the service.
func systemdRun() string {
	if fi, err := os.Stat("/run/systemd/system"); err != nil || !fi.IsDir() {
		return ""
	}
	path, err := exec.LookPath("systemd-run")
	if err != nil {
		return ""
	}
	return path
}

// runs reports whether the process runs program.
func runs(pid int, program string) (bool, error) {
	want, err := filepath.EvalSymlinks(program)
	if err != nil {
		return false, err
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return false, err
	}
	return strings.TrimSuffix(exe, " (deleted)") == want, nil
}

//go:build !windows

package tunmac

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// TUN via hev on macOS (docs/TUN.md, "TUN через hev"). The routes are in
// hev.DarwinPlan. The guard adds rules of pf in an anchor of their own, after
// the native one, so that neither mode's block can take the other's away:
//
//   - loopback and hev's tunnel are open,
//   - DNS (53, 853) is closed everywhere else, also for tailscaled, which
//     asks through mDNSResponder and so through the tunnel,
//   - a packet with the tunnel's address that leaves elsewhere is dropped,
//   - TCP and UDP sockets of the owner may leave elsewhere, also to the
//     private networks. Those are sockets bound to an interface, since all
//     other traffic is routed into the tunnel or rejected: tailscaled's own
//     (IP_BOUND_IF), whose control server, DERP or exit node may be in the
//     local network, and those of the owner's other programs that bind
//     themselves. pf cannot tell them apart (a known leak, docs/TUN.md).
//     The local network itself has a route of its own outside the tunnel,
//     so the owner's other programs reach it directly too,
//   - the owner's TCP keeps state from its first packet (SYN). A packet of
//     the owner's TCP without state belongs to a connection that was opened
//     before the guard, directly: it falls to the blocks below. mac-tun,
//     02.12: such a download went on directly until it ended; now it stops
//     at once. pf keeps no state for the other rules, so there was no state
//     to kill (pfctl -k). macOS pf sends no reset for an outgoing packet
//     (return-rst was measured: nothing left), so such a program waits for
//     its own timeout before it connects again, through the tunnel; so does
//     tailscaled for its control and DERP connections. The owner's UDP
//     keeps no state: a UDP flow opened before the guard goes on directly.
//     Connections to the owner's servers keep state from their first packet
//     in, except on loopback (hev's connections to the account's SOCKS5),
//     so that the answers pass as before,
//   - without "LAN" the private networks are closed to all others; with
//     "LAN" they are open to every program, as in the native mode,
//   - DHCP and IPv6 neighbour discovery,
//   - everything else is dropped: other users' bound sockets and what root's
//     daemons send past the routes.
//
// It ran in the VM mac-tun on 2026-12-02, docs/TUN-TESTS.md.

const (
	hevAnchorName = "001.TailSocksHev"
	hevTokenFile  = "pf-token-hev.json"
	// HevLastWay removes the guard's rules without this program.
	HevLastWay = "sudo pfctl -a '" + parent + "/" + hevAnchorName + "' -F all"
)

var privateV4 = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"}
var privateV6 = []string{"fc00::/7", "fe80::/10"}

// hevRuleLines are the guard's rules for the owner with this UID.
func hevRuleLines(tun string, uid int, lan bool) []string {
	rules := []string{
		"pass out quick on lo0 all",
		"pass out quick on " + tun + " all",
	}
	for _, port := range []int{53, 853} {
		for _, proto := range []string{"tcp", "udp"} {
			rules = append(rules, fmt.Sprintf("block drop out quick proto %s from any to any port %d", proto, port))
		}
	}
	for _, family := range []string{"inet", "inet6"} {
		rules = append(rules, fmt.Sprintf("block drop out quick %s from (%s) to any", family, tun))
	}
	rules = append(rules,
		"pass out quick inet proto udp from any port 68 to 255.255.255.255 port 67",
		"pass out quick inet6 proto udp from any port 546 to ff02::1:2 port 547",
	)
	for _, kind := range []int{133, 134, 135, 136, 130, 131, 132, 143} {
		rules = append(rules, fmt.Sprintf("pass out quick inet6 proto ipv6-icmp all icmp6-type %d", kind))
	}
	owner := []string{
		fmt.Sprintf("pass out quick proto tcp all user %d flags S/SA keep state", uid),
		fmt.Sprintf("pass out quick proto udp all user %d", uid),
	}
	// With "LAN" the local network is open to every program, as in the
	// native mode: also to root's daemons, and to the answers of servers
	// that are not the owner's (sshd, sharing, printing). Only owner's
	// sockets passed in mac-tun on 02.12, and SSH into the Mac broke. It
	// comes before the owner's TCP, so that connections in the local
	// network that were opened before the guard go on. Its DNS stays
	// closed above. Without "LAN" it is closed after the owner's sockets,
	// which may reach it: the account's control server, DERP or exit node
	// may be there (mac-tun, 02.12).
	var private []string
	verdict := "block drop"
	if lan {
		verdict = "pass"
	}
	for _, n := range privateV4 {
		private = append(private, verdict+" out quick inet from any to "+n)
	}
	for _, n := range privateV6 {
		private = append(private, verdict+" out quick inet6 from any to "+n)
	}
	if lan {
		rules = append(append(rules, private...), owner...)
	} else {
		rules = append(append(rules, owner...), private...)
	}
	// Not quick, so that a later anchor still decides about what comes in.
	return append(rules, "block drop out quick all",
		fmt.Sprintf("pass in on ! lo0 proto tcp all user %d flags S/SA keep state", uid))
}

// NewHevPF is the guard's pf. The owner is set by Guard.
func NewHevPF(run Runner, dir string, boot func() (string, error)) *PF {
	p := &PF{run: run, dir: dir, boot: boot, tun: hev.DarwinTun, name: hevAnchorName, token: hevTokenFile, own: []string{anchorName}}
	p.gid = -1 // the owner's UID until Guard sets it; -1 is nobody's
	p.lines = func(lan bool) []string { return hevRuleLines(p.tun, p.gid, lan) }
	return p
}

// macHev is tunservice.HevSystem for macOS.
type macHev struct {
	tunservice.HevBase
	pf *PF
	// route runs route(8) and returns what it printed; tests replace it.
	route func(args ...string) (string, error)
	mu    sync.Mutex
	mine  map[string]bool // scoped default routes that this service added
}

// Hev is tunservice.HevHost. hev is next to tailscaled.
func (s *System) Hev() tunservice.HevSystem {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hev == nil {
		s.hev = &macHev{
			HevBase: tunservice.HevBase{
				Program: filepath.Join(filepath.Dir(s.tailscaled), tunservice.HevProgram),
				Dir:     s.dir,
				Tun:     hev.DarwinTun,
				Steps:   hev.DarwinPlan(),
				Check: func(path string) error {
					real, err := s.host.Resolve(path)
					if err == nil {
						err = checkChain(real, s.host.Lstat)
					}
					if err != nil {
						return fmt.Errorf("hev must be a file that only root can replace, in folders that only root can change: %w", err)
					}
					return nil
				},
			},
			pf: NewHevPF(s.host, s.dir, s.host.Boot),
		}
		s.hev.route = func(args ...string) (string, error) {
			return s.hev.Output(hev.Cmd{Args: append([]string{"/sbin/route"}, args...)})
		}
	}
	return s.hev
}

// Dynamic returns a default route scoped to the interface of each family's
// default route. tailscaled binds its sockets to that interface
// (IP_BOUND_IF). For the primary interface macOS looks the route of such a
// socket up in the main table, where the tunnel's quarters and the guard's
// reject halves are more specific than the default route, and the socket gets
// "network is unreachable": tailscaled would reach no public control server,
// DERP or peer. With a default route scoped to the interface it does, as in
// the native mode's exit routes (D3); other sockets never use such a route.
// Measured in mac-tun, 02.12. A scoped default that macOS already has stays
// its own and is left alone.
func (h *macHev) Dynamic() ([]hev.Step, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var steps []hev.Step
	for _, family := range []string{"-inet", "-inet6"} {
		out, err := h.route("-n", "get", family, "default")
		if err != nil {
			if strings.Contains(err.Error(), "not in table") {
				continue // no default route in this family
			}
			return nil, err
		}
		gw, ifc := routeField(out, "gateway"), routeField(out, "interface")
		if gw == "" || ifc == "" || ifc == hev.DarwinTun || strings.HasPrefix(ifc, "lo") {
			continue
		}
		name := "scoped default " + family + " " + ifc + " " + gw
		// For the primary interface route(8) answers with the unscoped
		// default route; only IFSCOPE in its flags means a scoped one. Its
		// exit code is 0 also for "not in table".
		scoped, err := h.route("-n", "get", family, "-ifscope", ifc, "default")
		if err == nil && strings.Contains(routeField(scoped, "flags"), "IFSCOPE") && !h.mine[name] {
			continue // macOS's own
		}
		if h.mine == nil {
			h.mine = map[string]bool{}
		}
		h.mine[name] = true
		steps = append(steps, hev.Step{
			Name:   name,
			Do:     hev.Cmd{Args: []string{"/sbin/route", "-n", "add", family, "-ifscope", ifc, "default", gw}},
			Undo:   hev.Cmd{Args: []string{"/sbin/route", "-n", "delete", family, "-ifscope", ifc, "default", gw}},
			Gone:   []string{"not in table"},
			Exists: []string{"File exists"},
		})
	}
	return steps, nil
}

// Adopt is tunservice.HevAdopter: the steps that a service before this one
// recorded are this program's own routes.
func (h *macHev) Adopt(steps []hev.Step) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, st := range steps {
		if strings.HasPrefix(st.Name, "scoped default ") {
			if h.mine == nil {
				h.mine = map[string]bool{}
			}
			h.mine[st.Name] = true
		}
	}
}

// routeField reads one "name: value" line of "route -n get".
func routeField(out, name string) string {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), name+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (h *macHev) owner(g tunservice.HevGuard) error {
	uid, err := strconv.Atoi(g.Owner)
	if err != nil || uid < 0 {
		return fmt.Errorf("%q is not a UID", g.Owner)
	}
	h.pf.gid = uid
	return nil
}

// Guard loads the rules. The reject routes are the plan's steps, which the
// service does and puts back once each.
func (h *macHev) Guard(g tunservice.HevGuard) error {
	if err := h.owner(g); err != nil {
		return err
	}
	return h.pf.Install(g.LAN)
}

func (h *macHev) Unguard() error { return h.pf.Remove() }

// Guarding asks pf and looks for the reject routes, which another program
// may delete (mac-tun, 02.12: one deleted route was never noticed).
func (h *macHev) Guarding(g tunservice.HevGuard) (bool, error) {
	if err := h.owner(g); err != nil {
		return false, err
	}
	st, err := h.pf.State()
	if err != nil {
		return false, err
	}
	if !st.On() || st.LAN != g.LAN {
		return false, nil
	}
	for _, step := range h.Steps.Guard {
		on, err := h.rejects(step.Do)
		if err != nil || !on {
			return false, err
		}
	}
	return true, nil
}

// rejects reports whether the reject route that a guard step adds is there.
// The step is "route -n add FAMILY -net PREFIX GATEWAY -reject". route(8)
// answers with the route that covers the prefix, also another one.
func (h *macHev) rejects(do hev.Cmd) (bool, error) {
	a := do.Args
	if len(a) != 8 || a[2] != "add" || a[4] != "-net" || a[7] != "-reject" {
		return false, fmt.Errorf("not a reject route: %s", do)
	}
	out, err := h.route("-n", "get", a[3], "-net", a[5])
	if err != nil {
		return false, err
	}
	return strings.Contains(routeField(out, "flags"), "REJECT") && strings.HasPrefix(routeField(out, "interface"), "lo"), nil
}

package hev

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// Cmd is one program with its arguments and what it reads.
type Cmd struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin,omitempty"`
}

func (c Cmd) String() string { return strings.Join(c.Args, " ") }

// Step is one change of the system and how it is undone. Steps are recorded
// before they are done, so a later service can undo what a crash left: an
// undo of what is not there must then be harmless, see Gone.
type Step struct {
	// Name is unique in a plan; Diff compares by it.
	Name string `json:"name"`
	Do   Cmd    `json:"do"`
	Undo Cmd    `json:"undo"`
	// Gone are parts of the error text of Undo that mean that the change is
	// not there (any more). They are the system tools' English texts.
	Gone []string `json:"gone,omitempty"`
	// Exists are parts of the error text of Do that mean that the same
	// change is there already, such as ip's and route's "File exists". The
	// step then counts as done: a step must be safe to do again, after a
	// crash, a restart of the computer or a repair of the guard.
	Exists []string `json:"exists,omitempty"`
	// Link is the tunnel that the change belongs to. The system removes it
	// with the tunnel, so it is gone when the tunnel is.
	Link string `json:"link,omitempty"`
}

// IsGone reports whether an error of Undo means that there was nothing to
// undo.
func (s Step) IsGone(out string) bool {
	low := strings.ToLower(out)
	for _, g := range s.Gone {
		if strings.Contains(low, strings.ToLower(g)) {
			return true
		}
	}
	return false
}

// IsThere reports whether an error of Do means that the change was there
// already.
func (s Step) IsThere(out string) bool {
	low := strings.ToLower(out)
	for _, e := range s.Exists {
		if strings.Contains(low, strings.ToLower(e)) {
			return true
		}
	}
	return false
}

// Plan is what one system needs. Guard comes before hev starts and stays while
// TUN via hev is wanted, also when hev or the service has ended: it is what
// keeps traffic from going around the tunnel then. Attach needs the tunnel and
// is undone when hev ends.
type Plan struct {
	Guard  []Step
	Attach []Step
}

// Diff returns the steps of want that applied does not have, and those of
// applied that want does not have, both in order. It is for steps that follow
// the system, such as the interfaces of Linux.
func Diff(applied, want []Step) (add, remove []Step) {
	has := func(list []Step, name string) bool {
		return slices.ContainsFunc(list, func(s Step) bool { return s.Name == name })
	}
	for _, s := range want {
		if !has(applied, s.Name) {
			add = append(add, s)
		}
	}
	for _, s := range applied {
		if !has(want, s.Name) {
			remove = append(remove, s)
		}
	}
	return add, remove
}

// Darwin.
//
// tailscaled binds every socket that is not for loopback to the interface of
// the default route (IP_BOUND_IF, net/netns/netns_darwin.go upstream), also
// without rights, while the tunnel exists (patch 99p, see Tunnel). Such a
// socket uses the routes of that interface only. So the default route is
// never touched: the tunnel gets the four quarters of the address space,
// which are more specific, and below them the two halves reject. When hev ends, the system removes the tunnel and its quarters, and
// the halves are left: what is not bound to an interface gets "unreachable"
// instead of a way around the tunnel. The local network keeps its own, more
// specific route; the pf rules of tunmac decide what may use it.

const (
	route  = "/sbin/route"
	scutil = "/usr/sbin/scutil"
	// DarwinTun is the tunnel. macOS lets a tunnel choose only its number;
	// the native mode has 842.
	DarwinTun = "utun843"
	// darwinDNSKey is a resolver of our own in the system's store. Like
	// tailscaled's, an empty SupplementalMatchDomains makes it the one for
	// every name. The store forgets it when the computer starts.
	darwinDNSKey = "State:/Network/Service/5F4B53A9-2C0E-4B8E-9C61-7A1D3E6B0F42/DNS"
)

var (
	darwinGone = []string{"not in table"}
	// fileExists is what ip and route say for a route or rule that is
	// there: EEXIST. ip says it for a rule only when an identical one is
	// there, and for a route when one with the same prefix, table and metric
	// is, which in our own table is ours.
	fileExists = []string{"File exists"}
)

func family(p netip.Prefix) string {
	if p.Addr().Is4() {
		return "-inet"
	}
	return "-inet6"
}

func loopback(p netip.Prefix) string {
	if p.Addr().Is4() {
		return "127.0.0.1"
	}
	return "::1"
}

// DarwinPlan is the plan for macOS.
func DarwinPlan() Plan {
	var p Plan
	for _, h := range slices.Concat(halvesV4, halvesV6) {
		p.Guard = append(p.Guard, Step{
			Name:   "reject " + h.String(),
			Do:     Cmd{Args: []string{route, "-n", "add", family(h), "-net", h.String(), loopback(h), "-reject"}},
			Undo:   Cmd{Args: []string{route, "-n", "delete", family(h), "-net", h.String(), loopback(h)}},
			Gone:   darwinGone,
			Exists: fileExists,
		})
	}
	for _, q := range slices.Concat(quartersV4, quartersV6) {
		p.Attach = append(p.Attach, Step{
			Name:   "route " + q.String(),
			Do:     Cmd{Args: []string{route, "-n", "add", family(q), "-net", q.String(), "-interface", DarwinTun}},
			Undo:   Cmd{Args: []string{route, "-n", "delete", family(q), "-net", q.String(), "-interface", DarwinTun}},
			Gone:   darwinGone,
			Exists: fileExists,
			Link:   DarwinTun,
		})
	}
	// scutil says nothing when a key that it removes is not there.
	p.Attach = append(p.Attach, Step{
		Name: "dns",
		Do: Cmd{Args: []string{scutil}, Stdin: "d.init\n" +
			"d.add SearchOrder # 100000\n" +
			"d.add ServerAddresses * " + DNS + "\n" +
			"d.add SupplementalMatchDomains * \"\"\n" +
			"set " + darwinDNSKey + "\nquit\n"},
		Undo: Cmd{Args: []string{scutil}, Stdin: "remove " + darwinDNSKey + "\nquit\n"},
	})
	return p
}

// Linux.
//
// Policy routing: a rule before the main table sends everything into a table
// of our own, which has the tunnel as its default route and below it a
// blackhole. When hev ends, the kernel removes the tunnel's route and the
// blackhole is left. tailscaled without rights cannot mark its sockets, so,
// while the tunnel exists, it binds them to the interface of the main table's
// default route instead (SO_BINDTODEVICE, which needs no rights since Linux
// 5.7; patch 99p, see Tunnel and LinuxBindable). A rule for each such
// interface sends the sockets that are bound to it to the main table, see
// LinuxBypass. Everything else,
// the local network too, goes through hev and so through tailscaled, which
// decides like for any proxy client. The rules for bound sockets would also
// let out the DNS questions of systemd-resolved, which binds its socket for
// each link: the system's guard (tunservice, hev_dns_linux.go) drops DNS past
// the tunnel with nftables, as routing cannot hold a bound socket.

const (
	ip         = "ip"
	resolvectl = "resolvectl"
	// LinuxTun is the tunnel.
	LinuxTun = "tailsocks-hev"
	// LinuxTable is our routing table, and the rules have these priorities.
	// They come before the main table (32766) and after the local one (0),
	// and differ from tailscaled's (5210-5270 with its own table 52) only in
	// the table: the two modes never run together.
	LinuxTable      = "8420"
	linuxBypassPref = "5190"
	linuxTablePref  = "5195"
	blackholeMetric = "4096"
)

var linuxGone = []string{"No such process", "No such file or directory", "Cannot find device", "does not exist"}

func ipFamily(v6 bool) string {
	if v6 {
		return "-6"
	}
	return "-4"
}

// families are IPv4, and IPv6 if the kernel has it: with IPv6 off every
// command for it fails, and there is nothing of it to guard.
func families(ipv6 bool) []bool {
	if ipv6 {
		return []bool{false, true}
	}
	return []bool{false}
}

// LinuxPlan is the plan for Linux. resolvectl is systemd-resolved's: without
// it the system's DNS would stay where it is, and with the block of
// everything outside the tunnel names would not work at all, so Attach fails
// with its reason instead.
func LinuxPlan(ipv6 bool) Plan {
	var p Plan
	for _, v6 := range families(ipv6) {
		all := "0.0.0.0/0"
		if v6 {
			all = "::/0"
		}
		f := ipFamily(v6)
		p.Guard = append(p.Guard,
			Step{
				Name:   "blackhole " + f,
				Do:     Cmd{Args: []string{ip, f, "route", "add", "blackhole", all, "table", LinuxTable, "metric", blackholeMetric}},
				Undo:   Cmd{Args: []string{ip, f, "route", "del", "blackhole", all, "table", LinuxTable, "metric", blackholeMetric}},
				Gone:   linuxGone,
				Exists: fileExists,
			},
			Step{
				Name:   "rule " + f,
				Do:     Cmd{Args: []string{ip, f, "rule", "add", "pref", linuxTablePref, "lookup", LinuxTable}},
				Undo:   Cmd{Args: []string{ip, f, "rule", "del", "pref", linuxTablePref, "lookup", LinuxTable}},
				Gone:   linuxGone,
				Exists: fileExists,
			})
		p.Attach = append(p.Attach, Step{
			Name:   "route " + f,
			Do:     Cmd{Args: []string{ip, f, "route", "add", all, "dev", LinuxTun, "table", LinuxTable, "metric", "1"}},
			Undo:   Cmd{Args: []string{ip, f, "route", "del", all, "dev", LinuxTun, "table", LinuxTable, "metric", "1"}},
			Gone:   linuxGone,
			Exists: fileExists,
			Link:   LinuxTun,
		})
	}
	revert := Cmd{Args: []string{resolvectl, "revert", LinuxTun}}
	gone := append(slices.Clone(linuxGone), "Failed to resolve interface", "No such device")
	p.Attach = append(p.Attach,
		Step{Name: "dns servers", Do: Cmd{Args: []string{resolvectl, "dns", LinuxTun, DNS}}, Undo: revert, Gone: gone, Link: LinuxTun},
		Step{Name: "dns domain", Do: Cmd{Args: []string{resolvectl, "domain", LinuxTun, "~."}}, Undo: revert, Gone: gone, Link: LinuxTun},
		Step{Name: "dns default", Do: Cmd{Args: []string{resolvectl, "default-route", LinuxTun, "yes"}}, Undo: revert, Gone: gone, Link: LinuxTun},
	)
	return p
}

// LinuxGuarded reads "ip rule show" and "ip route show table 8420" of one
// family: whether the guard's rule and blackhole are there.
func LinuxGuarded(rules, routes string) bool {
	rule := false
	for _, line := range strings.Split(rules, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == linuxTablePref+":" && f[len(f)-1] == LinuxTable && f[len(f)-2] == "lookup" {
			rule = true
		}
	}
	hole := false
	for _, line := range strings.Split(routes, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "blackhole" && f[1] == "default" {
			hole = true
		}
	}
	return rule && hole
}

// LinuxBypass is a rule for each interface that sockets bound to it use the
// main table. ifaces are the system's interfaces; loopback and our tunnel are
// left out. A name that ip could misread is left out too: its sockets then
// end in the blackhole, which is the safe side.
func LinuxBypass(ifaces []string, ipv6 bool) []Step {
	var out []Step
	for _, name := range ifaces {
		if name == "lo" || name == LinuxTun || !linuxIfname(name) {
			continue
		}
		for _, v6 := range families(ipv6) {
			f := ipFamily(v6)
			out = append(out, Step{
				Name:   fmt.Sprintf("bypass %s %s", f, name),
				Do:     Cmd{Args: []string{ip, f, "rule", "add", "pref", linuxBypassPref, "oif", name, "lookup", "main"}},
				Undo:   Cmd{Args: []string{ip, f, "rule", "del", "pref", linuxBypassPref, "oif", name, "lookup", "main"}},
				Gone:   linuxGone,
				Exists: fileExists,
			})
		}
	}
	return out
}

// linuxIfname: the kernel allows up to 15 bytes without "/", NUL and blanks.
func linuxIfname(s string) bool {
	if s == "" || len(s) > 15 || s == "." || s == ".." || strings.HasPrefix(s, "-") {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == '/' || r == ':' || r > '~' })
}

// Tunnel is the tunnel's interface on goos, or "" where there is no TUN via
// hev. The layer gives it to every account's tailscaled (TS_TUNNEL_BYPASS,
// patch 99p): while that interface exists, tailscaled binds its sockets to the
// default route's interface, which it does not do by itself in
// userspace-networking mode. Without it, its control, DERP and WireGuard
// sockets followed the routes into the tunnel and so back into its own proxy
// (PC run, Linux, 03.12).
func Tunnel(goos string) string {
	switch goos {
	case "linux":
		return LinuxTun
	case "darwin":
		return DarwinTun
	case "windows":
		return WindowsTun
	}
	return ""
}

// LinuxBindable says why a kernel cannot have TUN via hev: before 5.7 a
// program without rights cannot bind a socket to an interface
// (SO_BINDTODEVICE), and tailscaled would refuse each of its connections.
// release is the kernel's, as uname gives it; one that does not read as a
// version is not refused, tailscaled then still says why it cannot connect.
func LinuxBindable(release string) error {
	var major, minor int
	if _, err := fmt.Sscanf(release, "%d.%d", &major, &minor); err != nil {
		return nil
	}
	if major < 5 || major == 5 && minor < 7 {
		return fmt.Errorf("TUN via hev needs Linux 5.7 or newer, this is %s: before 5.7 the account's tailscaled, which runs without rights, "+
			"cannot bind its own connections to the network interface, and they would enter the tunnel instead", release)
	}
	return nil
}

// Windows.
//
// tailscaled.exe binds its sockets to the interface of the default route that
// is not a Tailscale adapter (IP_UNICAST_IF, net/netns/netns_windows.go
// upstream), also without rights, while the tunnel exists (patch 99p). So, as
// on macOS, the default route stays, and the tunnel gets the halves with a lower metric. When hev ends, Windows
// removes its adapter with its routes, and the filters of the block (package
// wfpblock, with tailscaled.exe as the only program that may leave past the
// tunnel) are left. The block also closes DNS outside the tunnel, so the
// system asks the tunnel's DNS server.

const (
	netsh = "netsh"
	// WindowsTun names hev's Wintun adapter, and WindowsGUID keeps it the
	// same adapter from one start to the next.
	WindowsTun  = "TailSocksHev"
	WindowsGUID = "6d2a3f4e-8b1c-4e5a-9f07-2b8c1d4e6a53"
)

// WindowsPlan is the plan for Windows. The changes are on the adapter, which
// goes with hev, so their undo is only for a stop while it still exists.
// netsh's texts depend on the language of Windows, so none counts as gone;
// tunwin skips the undo of a step whose adapter is gone.
func WindowsPlan() Plan {
	var p Plan
	iface := "interface=" + WindowsTun
	// The interface metric adds to each route's, for each family on its own:
	// IPv6 stayed automatic (5) when only IPv4 was set (PC run, 03.12). The
	// halves win by their length anyway; metric 1 also puts the tunnel's DNS
	// server first for both. "metric" keeps its name for hevrun.json.
	for _, v := range []string{"ipv4", "ipv6"} {
		name := "metric"
		if v == "ipv6" {
			name = "metric v6"
		}
		p.Attach = append(p.Attach, Step{
			Name: name,
			Do:   Cmd{Args: []string{netsh, "interface", v, "set", "interface", iface, "metric=1"}},
			Undo: Cmd{Args: []string{netsh, "interface", v, "set", "interface", iface, "metric=automatic"}},
			Link: WindowsTun,
		})
	}
	for _, h := range slices.Concat(halvesV4, halvesV6) {
		v := "ipv4"
		if h.Addr().Is6() {
			v = "ipv6"
		}
		p.Attach = append(p.Attach, Step{
			Name: "route " + h.String(),
			Do:   Cmd{Args: []string{netsh, "interface", v, "add", "route", "prefix=" + h.String(), iface, "metric=1", "store=active"}},
			Undo: Cmd{Args: []string{netsh, "interface", v, "delete", "route", "prefix=" + h.String(), iface, "store=active"}},
			Link: WindowsTun,
		})
	}
	p.Attach = append(p.Attach, Step{
		Name: "dns",
		Do:   Cmd{Args: []string{netsh, "interface", "ipv4", "set", "dnsservers", "name=" + WindowsTun, "source=static", "address=" + DNS, "register=none", "validate=no"}},
		Undo: Cmd{Args: []string{netsh, "interface", "ipv4", "set", "dnsservers", "name=" + WindowsTun, "source=dhcp"}},
		Link: WindowsTun,
	})
	return p
}

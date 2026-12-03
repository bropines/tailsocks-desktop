package hev

import (
	"slices"
	"strings"
	"testing"
)

func TestYAML(t *testing.T) {
	c := Config{TunName: "utun843", Port: 1080, User: "me", Password: "it's", LogFile: "/var/log/hev.log"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	y := string(c.YAML())
	for _, want := range []string{
		"  name: 'utun843'\n", "  port: 1080\n", "  address: 127.0.0.1\n", "  udp: 'udp'\n",
		"  username: 'me'\n", "  password: 'it''s'\n", "  log-file: '/var/log/hev.log'\n",
		"  ipv4: 198.18.0.1\n", "  mtu: 1500\n",
	} {
		if !strings.Contains(y, want) {
			t.Errorf("no %q in\n%s", want, y)
		}
	}
	// mapdns would answer tailscaled's own lookups with made-up addresses.
	if strings.Contains(y, "mapdns") || strings.Contains(y, "guid") {
		t.Errorf("unexpected:\n%s", y)
	}
	c = Config{TunName: WindowsTun, GUID: WindowsGUID, Port: 1}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if y := string(c.YAML()); !strings.Contains(y, "guid: '"+WindowsGUID+"'") || strings.Contains(y, "username") {
		t.Errorf("windows:\n%s", y)
	}
}

func TestValidate(t *testing.T) {
	good := Config{TunName: "tun", Port: 1080}
	for name, c := range map[string]Config{
		"no port":       {TunName: "tun"},
		"big port":      {TunName: "tun", Port: 70000},
		"no name":       {Port: 1},
		"name quote":    {TunName: "a'b", Port: 1},
		"user only":     {TunName: "tun", Port: 1, User: "u"},
		"line break":    {TunName: "tun", Port: 1, User: "u", Password: "a\nb: c"},
		"long password": {TunName: "tun", Port: 1, User: "u", Password: strings.Repeat("x", 256)},
		"bad guid":      {TunName: "tun", Port: 1, GUID: "x"},
		"log newline":   {TunName: "tun", Port: 1, LogFile: "/a\nb"},
	} {
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := good.Validate(); err != nil {
		t.Error(err)
	}
}

func names(steps []Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Name)
	}
	return out
}

func unique(t *testing.T, p Plan) {
	t.Helper()
	all := names(slices.Concat(p.Guard, p.Attach))
	seen := map[string]bool{}
	for _, n := range all {
		if seen[n] {
			t.Errorf("step %q twice", n)
		}
		seen[n] = true
	}
	for _, s := range slices.Concat(p.Guard, p.Attach) {
		if len(s.Do.Args) == 0 || len(s.Undo.Args) == 0 {
			t.Errorf("%s: no command", s.Name)
		}
	}
}

func TestDarwinPlan(t *testing.T) {
	p := DarwinPlan()
	unique(t, p)
	// The halves reject below the tunnel's quarters, and the default route
	// is never touched: tailscaled's bound sockets need it.
	for _, s := range p.Guard {
		if !slices.Contains(s.Do.Args, "-reject") || s.Link != "" {
			t.Errorf("guard %s: %v", s.Name, s.Do)
		}
	}
	for _, s := range slices.Concat(p.Guard, p.Attach) {
		if slices.Contains(s.Do.Args, "default") || slices.Contains(s.Do.Args, "0.0.0.0/0") {
			t.Errorf("%s touches the default route", s.Name)
		}
	}
	got := strings.Join(names(p.Guard), ",")
	if got != "reject 0.0.0.0/1,reject 128.0.0.0/1,reject ::/1,reject 8000::/1" {
		t.Errorf("guard %s", got)
	}
	routes := 0
	for _, s := range p.Attach {
		if strings.HasPrefix(s.Name, "route ") {
			routes++
			if s.Link != DarwinTun || s.Do.Args[len(s.Do.Args)-1] != DarwinTun || !strings.HasSuffix(s.Name, "/2") {
				t.Errorf("%s: %v", s.Name, s.Do)
			}
		}
	}
	if routes != 8 {
		t.Errorf("%d routes", routes)
	}
	dns := p.Attach[len(p.Attach)-1]
	if !strings.Contains(dns.Do.Stdin, "ServerAddresses * 100.100.100.100") || !strings.Contains(dns.Undo.Stdin, "remove State:/Network/Service/") {
		t.Errorf("dns %+v", dns)
	}
	if !p.Guard[0].IsGone("route: writing to routing socket: not in table") {
		t.Error("a missing route is not gone")
	}
	for _, s := range p.Guard {
		if !s.IsThere("route: writing to routing socket: File exists") {
			t.Errorf("%s: an existing route is not done", s.Name)
		}
	}
}

func TestLinuxPlan(t *testing.T) {
	p := LinuxPlan(true)
	if n := len(LinuxPlan(false).Guard); n != 2 {
		t.Errorf("without IPv6: %d guard steps", n)
	}
	unique(t, p)
	want := "ip -4 route add blackhole 0.0.0.0/0 table 8420 metric 4096"
	if got := p.Guard[0].Do.String(); got != want {
		t.Errorf("%s, want %s", got, want)
	}
	// The table's rule comes after the bypass rules and before main.
	if !slices.Contains(p.Guard[1].Do.Args, linuxTablePref) || linuxBypassPref >= linuxTablePref {
		t.Errorf("%v", p.Guard[1].Do)
	}
	for _, s := range p.Attach {
		if s.Link != LinuxTun {
			t.Errorf("%s does not go with the tunnel", s.Name)
		}
	}
	if !p.Guard[0].IsGone("RTNETLINK answers: No such process") {
		t.Error("gone")
	}
	// Every ip step counts as done when the same route or rule is there
	// already (VM run 03.12: "File exists" kept the guard from completing).
	for _, s := range slices.Concat(p.Guard, p.Attach, LinuxBypass([]string{"eth0"}, true)) {
		if s.Do.Args[0] != ip {
			continue
		}
		if !s.IsThere("exit status 2: RTNETLINK answers: File exists") {
			t.Errorf("%s: an existing one is not done", s.Name)
		}
		if s.IsThere("exit status 2: RTNETLINK answers: Network is unreachable") || s.IsGone("RTNETLINK answers: File exists") {
			t.Errorf("%s: wrong texts", s.Name)
		}
	}
}

func TestLinuxBypass(t *testing.T) {
	got := LinuxBypass([]string{"lo", "eth0", LinuxTun, "wl p", "-x", "wlan0", strings.Repeat("a", 16)}, true)
	if n := strings.Join(names(got), ","); n != "bypass -4 eth0,bypass -6 eth0,bypass -4 wlan0,bypass -6 wlan0" {
		t.Errorf("%s", n)
	}
	if s := got[0].Do.String(); s != "ip -4 rule add pref 5190 oif eth0 lookup main" {
		t.Errorf("%s", s)
	}
}

func TestWindowsPlan(t *testing.T) {
	p := WindowsPlan()
	unique(t, p)
	if len(p.Guard) != 0 {
		t.Error("the guard of Windows is WFP, not commands")
	}
	// The tunnel's metric is 1 for both families (PC run: IPv6 stayed 5).
	for _, v := range []string{"ipv4", "ipv6"} {
		want := netsh + " interface " + v + " set interface interface=" + WindowsTun + " metric=1"
		if !slices.ContainsFunc(p.Attach, func(s Step) bool { return strings.Join(s.Do.Args, " ") == want }) {
			t.Errorf("no step %q", want)
		}
	}
	for _, s := range p.Attach {
		if s.Link != WindowsTun {
			t.Errorf("%s", s.Name)
		}
		for _, a := range s.Do.Args {
			if strings.Contains(a, " ") {
				t.Errorf("%s: %q has a blank, which netsh could split", s.Name, a)
			}
		}
	}
}

func TestDiff(t *testing.T) {
	st := func(n string) Step { return Step{Name: n} }
	add, remove := Diff([]Step{st("a"), st("b")}, []Step{st("b"), st("c")})
	if strings.Join(names(add), ",") != "c" || strings.Join(names(remove), ",") != "a" {
		t.Errorf("%v %v", add, remove)
	}
}

func TestLinuxGuarded(t *testing.T) {
	rules := "0:\tfrom all lookup local\n5190:\tfrom all oif eth0 lookup main\n5195:\tfrom all lookup 8420\n32766:\tfrom all lookup main\n"
	routes := "default dev tailsocks-hev metric 1\nblackhole default metric 4096\n"
	if !LinuxGuarded(rules, routes) {
		t.Error("not guarded")
	}
	if LinuxGuarded(rules, "default dev tailsocks-hev metric 1\n") || LinuxGuarded("0:\tfrom all lookup local\n", routes) {
		t.Error("guarded without the blackhole or the rule")
	}
}

func TestTunnel(t *testing.T) {
	for goos, want := range map[string]string{"linux": LinuxTun, "darwin": DarwinTun, "windows": WindowsTun, "freebsd": ""} {
		if got := Tunnel(goos); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestLinuxBindable(t *testing.T) {
	for release, ok := range map[string]bool{
		"7.0.0-15-generic": true, "5.7.0": true, "5.10.0-28-arm64": true, "6.12.48+deb13-arm64": true,
		"5.6.19": false, "4.19.0-27-amd64": false, "3.10.0-1160.el7.x86_64": false,
		"weird": true, // tailscaled still refuses each connection with the reason
	} {
		err := LinuxBindable(release)
		if (err == nil) != ok {
			t.Errorf("%s: %v", release, err)
		}
		if err != nil && !strings.Contains(err.Error(), "5.7") {
			t.Errorf("%s: the reason does not say what is needed: %v", release, err)
		}
	}
}

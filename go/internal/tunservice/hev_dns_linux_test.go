package tunservice

import (
	"bytes"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

// The chain lets out loopback, the tunnel and the owner, then drops DNS and
// DoT/DoQ of both protocols; nothing else is accepted or dropped.
func TestHevDNSRules(t *testing.T) {
	rules := hevDNSRules(1000)
	if len(rules) != 3+4 {
		t.Fatalf("%d rules", len(rules))
	}
	var oifs [][]byte
	owner := false
	for _, r := range rules[:3] {
		if v, _, _, _ := what(r); v != expr.VerdictAccept {
			t.Fatalf("rule %v does not accept", r)
		}
		for i, e := range r {
			m, isMeta := e.(*expr.Meta)
			if !isMeta {
				continue
			}
			data := r[i+1].(*expr.Cmp).Data
			switch m.Key {
			case expr.MetaKeyOIFNAME:
				oifs = append(oifs, bytes.TrimRight(data, "\x00"))
			case expr.MetaKeySKUID:
				owner = bytes.Equal(data, binaryutil.NativeEndian.PutUint32(1000))
			default:
				t.Errorf("an accept by %v", m.Key)
			}
		}
	}
	if len(oifs) != 2 || string(oifs[0]) != "lo" || string(oifs[1]) != hev.LinuxTun || !owner {
		t.Errorf("accepted: %q, owner %v", oifs, owner)
	}
	type key struct {
		proto byte
		port  uint16
	}
	dropped := map[key]bool{}
	for _, r := range rules[3:] {
		verdict, port, _, oif := what(r)
		if verdict != expr.VerdictDrop || oif || len(port) != 2 {
			t.Fatalf("rule %v", r)
		}
		var proto byte
		for i, e := range r {
			if m, isMeta := e.(*expr.Meta); isMeta && m.Key == expr.MetaKeyL4PROTO {
				proto = r[i+1].(*expr.Cmp).Data[0]
			}
		}
		dropped[key{proto, uint16(port[0])<<8 | uint16(port[1])}] = true
	}
	for _, proto := range []byte{unix.IPPROTO_UDP, unix.IPPROTO_TCP} {
		for _, port := range []uint16{53, 853} {
			if !dropped[key{proto, port}] {
				t.Errorf("not dropped: proto %d port %d", proto, port)
			}
		}
	}
	if hevDNSTag(1000, 1) == hevDNSTag(1001, 1) {
		t.Error("the tag does not name the owner: another owner's table would count")
	}
}

type fakeDNS struct {
	uid  uint32
	on   bool
	puts int
	err  error
}

func (f *fakeDNS) Put(uid uint32) error {
	f.puts++
	if f.err != nil {
		return f.err
	}
	f.uid, f.on = uid, true
	return nil
}
func (f *fakeDNS) Remove() error { f.on = false; return f.err }
func (f *fakeDNS) On(uid uint32) (bool, error) {
	return f.on && f.uid == uid, f.err
}

// The guard of Linux closes DNS for its owner, counts only while that is
// there, and refuses an owner that is not a UID before anything changes.
func TestLinuxHevDNSGuard(t *testing.T) {
	routed := func(c hev.Cmd) (string, error) {
		switch c.String() {
		case "ip -4 rule show":
			return "5195:\tfrom all lookup 8420\n", nil
		case "ip -4 route show table 8420":
			return "blackhole default metric 4096\n", nil
		}
		return "", errors.New("unexpected " + c.String())
	}
	dns := &fakeDNS{}
	h := &linuxHev{dns: dns, HevBase: HevBase{Steps: hev.LinuxPlan(false), Run: routed}}
	g := HevGuard{Owner: "1000"}
	if on, err := h.Guarding(g); err != nil || on {
		t.Fatalf("without the DNS guard: guarding %v %v", on, err)
	}
	ok(t, h.Guard(g))
	if dns.uid != 1000 || !dns.on {
		t.Fatalf("Guard put %+v", dns)
	}
	if on, err := h.Guarding(g); err != nil || !on {
		t.Errorf("guarding %v %v", on, err)
	}
	if on, _ := h.Guarding(HevGuard{Owner: "1001"}); on {
		t.Error("the table of another owner counts")
	}
	ok(t, h.Unguard())
	if dns.on {
		t.Error("Unguard left the DNS guard")
	}
	for _, bad := range []string{"", "root", "-1", "4294967296"} {
		dns.puts = 0
		if err := h.Guard(HevGuard{Owner: bad}); err == nil || dns.puts != 0 {
			t.Errorf("owner %q: %v, %d puts", bad, err, dns.puts)
		}
		if on, err := h.Guarding(HevGuard{Owner: bad}); err == nil || on {
			t.Errorf("owner %q: guarding %v %v", bad, on, err)
		}
	}
	dns.err = errors.New("nftables: protocol not supported")
	if err := h.Guard(g); err == nil {
		t.Error("a DNS guard that nftables refused counts as set up")
	}
	if on, err := h.Guarding(g); err == nil || on {
		t.Errorf("guarding with nftables broken: %v %v", on, err)
	}
}

// netnsRun runs a command in the test's network namespace: the thread of
// inNetNS is locked, and a child that it starts has its namespace.
func netnsRun(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%q: %v %s", args, err, out)
	}
}

// sendBound sends one UDP datagram from a socket bound to the interface, as
// systemd-resolved does for each link, and returns sendto's error.
func sendBound(t *testing.T, iface string, to netip.AddrPort) error {
	t.Helper()
	fam := unix.AF_INET
	if to.Addr().Is6() {
		fam = unix.AF_INET6
	}
	fd, err := unix.Socket(fam, unix.SOCK_DGRAM, 0)
	ok(t, err)
	defer unix.Close(fd)
	ok(t, unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, iface))
	var sa unix.Sockaddr = &unix.SockaddrInet6{Port: int(to.Port()), Addr: to.Addr().As16()}
	if to.Addr().Is4() {
		sa = &unix.SockaddrInet4{Port: int(to.Port()), Addr: to.Addr().As4()}
	}
	return unix.Sendto(fd, []byte("q"), 0, sa)
}

// The PC run's leak and its fix, in the kernel: a socket of root bound to the
// uplink, with the rules of TUN via hev in place, sends DNS out of the
// uplink (control); with the DNS guard it cannot, the owner still can, and
// other ports are not touched. Also the reason for nftables over routing: a
// rule that sends DNS into table 8420 does not stop the bound socket.
func TestHevDNSTraffic(t *testing.T) {
	inNetNS(t, func(ns int) {
		netnsRun(t, "ip", "link", "add", "wan0", "type", "dummy")
		netnsRun(t, "ip", "link", "set", "wan0", "up")
		netnsRun(t, "ip", "addr", "add", "10.9.0.1/24", "dev", "wan0")
		netnsRun(t, "ip", "-6", "addr", "add", "fd09::1/64", "dev", "wan0", "nodad")
		netnsRun(t, "ip", "route", "add", "default", "via", "10.9.0.254", "dev", "wan0")
		for _, f := range []string{"-4", "-6"} {
			all := "0.0.0.0/0"
			if f == "-6" {
				all = "::/0"
			}
			netnsRun(t, "ip", f, "route", "add", "blackhole", all, "table", hev.LinuxTable, "metric", "4096")
			netnsRun(t, "ip", f, "rule", "add", "pref", "5195", "lookup", hev.LinuxTable)
			netnsRun(t, "ip", f, "rule", "add", "pref", "5190", "oif", "wan0", "lookup", "main")
		}
		onLink := netip.MustParseAddrPort("10.9.0.53:53") // the router of the network
		far := netip.MustParseAddrPort("192.0.2.53:53")   // the ISP's resolver
		dot := netip.MustParseAddrPort("192.0.2.53:853")
		v6 := netip.MustParseAddrPort("[fd09::53]:53")
		other := netip.MustParseAddrPort("192.0.2.53:443")
		all := []netip.AddrPort{onLink, far, dot, v6}

		for _, to := range append(all, other) {
			if err := sendBound(t, "wan0", to); err != nil {
				t.Fatalf("control without the guard: %v: %v", to, err)
			}
		}

		// Routing DNS into table 8420 is not enough for a bound socket.
		for _, f := range []string{"-4", "-6"} {
			netnsRun(t, "ip", f, "rule", "add", "pref", "5185", "ipproto", "udp", "dport", "53", "lookup", hev.LinuxTable)
		}
		if err := sendBound(t, "wan0", onLink); err == nil {
			t.Logf("as expected, a DNS rule into table 8420 does not stop a bound socket to %v", onLink)
		} else {
			t.Logf("a DNS rule into table 8420 stopped %v: %v", onLink, err)
		}
		if err := sendBound(t, "wan0", v6); err == nil {
			t.Logf("as expected, a DNS rule into table 8420 does not stop a bound IPv6 socket")
		}
		for _, f := range []string{"-4", "-6"} {
			netnsRun(t, "ip", f, "rule", "del", "pref", "5185")
		}

		d := hevDNS{ns: ns}
		ok(t, d.Put(4242)) // the owner is another user than root
		for _, to := range all {
			if err := sendBound(t, "wan0", to); !errors.Is(err, unix.EPERM) {
				t.Errorf("with the guard, root's bound socket to %v: %v, want EPERM", to, err)
			}
		}
		if err := sendBound(t, "wan0", other); err != nil {
			t.Errorf("with the guard, port 443: %v", err)
		}
		// TCP to DoT: connect does not fail by itself, the counter shows the drop.
		fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_NONBLOCK, 0)
		ok(t, err)
		ok(t, unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, "wan0"))
		unix.Connect(fd, &unix.SockaddrInet4{Port: 853, Addr: dot.Addr().As4()})
		time.Sleep(200 * time.Millisecond)
		unix.Close(fd)
		if n := hevDNSDrops(t, d, unix.IPPROTO_TCP, 853); n == 0 {
			t.Error("the SYN to DoT was not dropped")
		}

		ok(t, d.Put(0)) // root is the owner now
		if on, err := d.On(0); err != nil || !on {
			t.Fatalf("On: %v %v", on, err)
		}
		if on, _ := d.On(4242); on {
			t.Error("the old owner's table counts")
		}
		if err := sendBound(t, "wan0", far); err != nil {
			t.Errorf("the owner's bound socket: %v", err)
		}

		// Another program changes it: not ours any more.
		c, err := d.conn()
		ok(t, err)
		chain := &nftables.Chain{Name: hevDNSChain, Table: d.table()}
		rules, err := c.GetRules(d.table(), chain)
		ok(t, err)
		ok(t, c.DelRule(rules[len(rules)-1]))
		ok(t, c.Flush())
		if on, _ := d.On(0); on {
			t.Error("a table without its last rule counts")
		}
		ok(t, d.Remove())
		ok(t, d.Remove()) // nothing is there
		if on, _ := d.On(0); on {
			t.Error("On after Remove")
		}
		if err := sendBound(t, "wan0", far); err != nil {
			t.Errorf("after Remove: %v", err)
		}
	})
}

// hevDNSDrops is the counter of the drop rule for proto and port.
func hevDNSDrops(t *testing.T, d hevDNS, proto byte, port uint16) uint64 {
	t.Helper()
	c, err := d.conn()
	ok(t, err)
	rules, err := c.GetRules(d.table(), &nftables.Chain{Name: hevDNSChain, Table: d.table()})
	ok(t, err)
	for _, r := range rules {
		var p byte
		var n uint64
		match := false
		for i, e := range r.Exprs {
			switch e := e.(type) {
			case *expr.Meta:
				if e.Key == expr.MetaKeyL4PROTO {
					p = r.Exprs[i+1].(*expr.Cmp).Data[0]
				}
			case *expr.Cmp:
				match = match || bytes.Equal(e.Data, binaryutil.BigEndian.PutUint16(port))
			case *expr.Counter:
				n = e.Packets
			}
		}
		if p == proto && match {
			return n
		}
	}
	t.Fatalf("no rule for %d/%d", proto, port)
	return 0
}

// TestHevDNSLab is not a test: the disposable VM has no nft program, so its
// DNS lab (spikes/vm-requests/hev-dns-lab.sh) runs this as root on the VM's
// own network. HEV_DNS_LAB=put:UID sets up the DNS guard for UID as Guard
// does, HEV_DNS_LAB=remove removes it.
func TestHevDNSLab(t *testing.T) {
	what := os.Getenv("HEV_DNS_LAB")
	if what == "" {
		t.Skip("only for hev-dns-lab.sh")
	}
	d := hevDNS{}
	if uid, ok := strings.CutPrefix(what, "put:"); ok {
		n, err := hevUID(HevGuard{Owner: uid})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Put(n); err != nil {
			t.Fatal(err)
		}
		return
	}
	if what != "remove" {
		t.Fatalf("HEV_DNS_LAB=%q", what)
	}
	if err := d.Remove(); err != nil {
		t.Fatal(err)
	}
}

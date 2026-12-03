//go:build !windows

package tunmac

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

func TestHevRules(t *testing.T) {
	closed, open := hevRuleLines("utun843", 501, false), hevRuleLines("utun843", 501, true)
	const (
		tcp = "pass out quick proto tcp all user 501 flags S/SA keep state"
		udp = "pass out quick proto udp all user 501"
		in  = "pass in on ! lo0 proto tcp all user 501 flags S/SA keep state"
	)
	for name, rules := range map[string][]string{"closed": closed, "lan": open} {
		n := len(rules)
		if rules[0] != "pass out quick on lo0 all" || rules[1] != "pass out quick on utun843 all" || rules[n-2] != "block drop out quick all" || rules[n-1] != in {
			t.Errorf("%s: %q", name, rules)
		}
		owner := slices.Index(rules, tcp)
		dns := slices.Index(rules, "block drop out quick proto udp from any to any port 53")
		if owner < 0 || dns < 0 || dns > owner {
			t.Errorf("%s: DNS must be closed before the owner's sockets pass: %q", name, rules)
		}
		if rules[owner+1] != udp {
			t.Errorf("%s: %q", name, rules)
		}
		for _, r := range rules {
			if strings.Contains(r, "group") || strings.Contains(r, "user 0") {
				t.Errorf("%s: %q lets root or a group out", name, r)
			}
			if strings.Contains(r, "keep state") && r != tcp && r != in {
				t.Errorf("%s: %q keeps state", name, r)
			}
		}
	}
	// Without LAN the owner's sockets reach the local network: the account's
	// control server, DERP or exit node may be there (mac-tun, 02.12).
	lan := slices.Index(closed, "block drop out quick inet from any to 192.168.0.0/16")
	if lan < 0 || lan < slices.Index(closed, udp) {
		t.Errorf("without LAN the local network must be closed after the owner passes: %q", closed)
	}
	if slices.Contains(open, "block drop out quick inet from any to 192.168.0.0/16") {
		t.Error("with LAN it is closed")
	}
	// With LAN every program reaches it, as in the native mode (SSH into the
	// Mac answers from root's socket), also connections opened before,
	// whose packets have no state.
	pass := slices.Index(open, "pass out quick inet6 from any to fc00::/7")
	if pass < 0 || pass > slices.Index(open, tcp) || pass < slices.Index(open, "block drop out quick proto tcp from any to any port 53") {
		t.Errorf("with LAN the local network must be open to all, after DNS is closed and before the owner's TCP: %q", open)
	}
	// Only the owner's TCP keeps state in the anchor's text: a packet of a
	// connection opened before the guard, directly, has none and is dropped
	// (mac-tun, 02.12: such a download went on directly).
	r := newRulesetOf(closed, "x")
	for _, line := range strings.Split(strings.TrimSpace(r.text), "\n")[1:] {
		keeps := strings.Contains(line, "user 501 flags S/SA keep state label")
		if strings.HasPrefix(line, "pass ") && keeps == strings.Contains(line, " no state label") {
			t.Errorf("state: %s", line)
		}
	}
}

func TestHevPF(t *testing.T) {
	sys, m, _ := newSystem(t)
	h := sys.Hev().(*macHev)
	routes := &fakeRoutes{rejects: map[string]bool{"0.0.0.0/1": true, "128.0.0.0/1": true, "::/1": true, "8000::/1": true}}
	h.route = routes.get
	g := tunservice.HevGuard{Owner: "501"}
	ok(t, h.pf.Install(false)) // the owner is not set yet: nobody passes
	if !strings.Contains(m.hevAnchor, "user -1") {
		t.Errorf("rules before the owner: %s", m.hevAnchor)
	}
	ok(t, h.owner(g))
	ok(t, h.pf.Install(false))
	if on, err := h.Guarding(g); err != nil || !on {
		t.Fatalf("guarding %v %v", on, err)
	}
	if on, _ := h.Guarding(tunservice.HevGuard{Owner: "501", LAN: true}); on {
		t.Error("guarding with another kind")
	}
	// Another program deletes a reject route (mac-tun, 02.12).
	routes.rejects["128.0.0.0/1"] = false
	if on, err := h.Guarding(g); err != nil || on {
		t.Errorf("a reject route is gone: guarding %v %v", on, err)
	}
	routes.rejects["128.0.0.0/1"] = true
	if m.anchor != "" {
		t.Error("the native anchor was touched")
	}
	ok(t, h.Unguard())
	if m.hevAnchor != "" {
		t.Errorf("left %q", m.hevAnchor)
	}
	// pf keeps listing the native anchor after native TUN is off. Empty, it
	// does not shadow the guard (mac-tun, 02.12: hev never started).
	m.others = []string{anchorName}
	ok(t, h.pf.Install(false))
	if on, err := h.Guarding(g); err != nil || !on {
		t.Fatalf("an empty native anchor: guarding %v %v", on, err)
	}
	// A native block that pf reads first shadows the guard.
	m.others = nil
	m.anchor = "x"
	if err := h.pf.Install(false); err == nil || !strings.Contains(err.Error(), "000.TailSocks") {
		t.Errorf("shadowed by the native block: %v", err)
	}
}

// fakeRoutes answers "route -n get" like macOS: for each family its default
// route, and the scoped default routes that exist.
type fakeRoutes struct {
	def     map[string]string // family -> "gateway interface"
	scoped  map[string]bool   // "family interface"
	rejects map[string]bool   // prefix
}

func (f *fakeRoutes) get(args ...string) (string, error) {
	family := args[2]
	if len(args) == 5 && args[3] == "-net" {
		if f.rejects[args[4]] {
			return "destination: 0.0.0.0\n       mask: 128.0.0.0\n    gateway: 127.0.0.1\n  interface: lo0\n      flags: <UP,GATEWAY,REJECT,DONE,STATIC,PRCLONING,GLOBAL>\n", nil
		}
		// route(8) answers with the default route that covers the prefix.
		return "destination: default\n       mask: default\n    gateway: 192.168.64.1\n  interface: en0\n      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING,GLOBAL>\n", nil
	}
	// As measured in mac-tun: exit code 0 also for "not in table", and for
	// the primary interface without a scoped default the unscoped one.
	scoped := len(args) == 6 && args[3] == "-ifscope"
	if scoped && f.scoped[family+" "+args[4]] {
		return "destination: default\n    gateway: 192.168.64.1\n  interface: " + args[4] + "\n      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING,IFSCOPE,GLOBAL>\n", nil
	}
	d, ok := f.def[family]
	if !ok || scoped && !strings.HasSuffix(d, " "+args[4]) {
		return "route: writing to routing socket: not in table\n", nil
	}
	gw, ifc, _ := strings.Cut(d, " ")
	out := "   route to: default\ndestination: default\n       mask: default\n"
	if gw != "-" {
		out += "    gateway: " + gw + "\n"
	}
	return out + "  interface: " + ifc + "\n      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING,GLOBAL>\n", nil
}

func names(steps []hev.Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Name)
	}
	return out
}

// Sockets bound to the primary interface need a default route scoped to it
// (mac-tun, 02.12: without it they get "network is unreachable").
func TestHevScopedDefault(t *testing.T) {
	sys, _, _ := newSystem(t)
	h := sys.Hev().(*macHev)
	f := &fakeRoutes{def: map[string]string{"-inet": "192.168.64.1 en0", "-inet6": "fe80::1%en0 en0"}, scoped: map[string]bool{}}
	h.route = f.get
	steps, err := h.Dynamic()
	ok(t, err)
	want := []string{"scoped default -inet en0 192.168.64.1", "scoped default -inet6 en0 fe80::1%en0"}
	if !slices.Equal(names(steps), want) {
		t.Fatalf("steps %q", names(steps))
	}
	if got := steps[0].Do.String(); got != "/sbin/route -n add -inet -ifscope en0 default 192.168.64.1" {
		t.Errorf("do %q", got)
	}
	if got := steps[1].Undo.String(); got != "/sbin/route -n delete -inet6 -ifscope en0 default fe80::1%en0" {
		t.Errorf("undo %q", got)
	}
	// Once added, ours stays ours.
	f.scoped["-inet en0"], f.scoped["-inet6 en0"] = true, true
	steps, err = h.Dynamic()
	ok(t, err)
	if !slices.Equal(names(steps), want) {
		t.Fatalf("after the add: %q", names(steps))
	}
	// A new service knows its own only from what was recorded; a scoped
	// default of macOS is not taken over and so never deleted.
	h2 := &macHev{route: f.get}
	h2.Adopt(steps[:1])
	steps, err = h2.Dynamic()
	ok(t, err)
	if !slices.Equal(names(steps), want[:1]) {
		t.Fatalf("a new service: %q", names(steps))
	}
	// No IPv6, a default route without a gateway, or our own tunnel: none.
	h3 := &macHev{route: (&fakeRoutes{def: map[string]string{"-inet": "- utun5"}}).get}
	if steps, err := h3.Dynamic(); err != nil || len(steps) != 0 {
		t.Errorf("no gateway: %q %v", names(steps), err)
	}
	h4 := &macHev{route: (&fakeRoutes{def: map[string]string{"-inet": "198.18.0.1 utun843"}}).get}
	if steps, err := h4.Dynamic(); err != nil || len(steps) != 0 {
		t.Errorf("our tunnel: %q %v", names(steps), err)
	}
	h5 := &macHev{route: func(...string) (string, error) { return "", errors.New("route: killed") }}
	if _, err := h5.Dynamic(); err == nil {
		t.Error("an error of route(8) is not reported")
	}
}

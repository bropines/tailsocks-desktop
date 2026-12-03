package wfpblock

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

const lookupExe = `C:\Program Files\TailSocks\tailsocks-lookup.exe`

func servers(s ...string) (out []netip.Addr) {
	for _, a := range s {
		out = append(out, netip.MustParseAddr(a))
	}
	return out
}

// Only this program, only as LocalService, only through this adapter and only
// to port 53 of these servers. All that differs in one thing stays blocked.
func TestOnlyTheLookupGetsOut(t *testing.T) {
	fs := slices.Concat(Base(ours), Tunnel(ours, tunLUID), Lookup(lookupExe, ethernet, servers("192.168.1.1", "10.0.0.53", "fe80::1")))
	good := packet{layer: ConnectV4, app: lookupExe, user: "LS", proto: protoUDP, lport: 40000, rport: 53,
		laddr: "192.168.1.5", raddr: "192.168.1.1", iface: ethernet}
	for what, change := range map[string]func(*packet){
		"UDP":            func(*packet) {},
		"TCP":            func(p *packet) { p.proto = protoTCP },
		"another server": func(p *packet) { p.raddr = "10.0.0.53" },
		"IPv6":           func(p *packet) { p.layer, p.laddr, p.raddr = ConnectV6, "fe80::5", "fe80::1" },
	} {
		p := good
		change(&p)
		if permit, by := decide(t, fs, false, p); !permit || !strings.HasSuffix(by, "/lookup") {
			t.Errorf("%s: %v by %s", what, permit, by)
		}
		// Without the lookup it is blocked, so the filter is what lets it out.
		if permit, by := decide(t, append(Base(ours), Tunnel(ours, tunLUID)...), false, p); permit {
			t.Errorf("%s, without the filter: let out by %s", what, by)
		}
	}
	for what, change := range map[string]func(*packet){
		"the same program of a user":   func(p *packet) { p.user = "BU" },
		"the same program as SYSTEM":   func(p *packet) { p.user = "SY" },
		"an unknown user":              func(p *packet) { p.user = "" },
		"another program of that user": func(p *packet) { p.app = svchost },
		"tailscaled":                   func(p *packet) { p.app, p.user = ours, "SY" },
		"tailscaled as that user":      func(p *packet) { p.app = ours },
		"a browser":                    func(p *packet) { p.app, p.user = browser, "BU" },
		"another server":               func(p *packet) { p.raddr = "8.8.8.8" },
		"another adapter":              func(p *packet) { p.iface = otherVPN },
		"DNS over TLS":                 func(p *packet) { p.proto, p.rport = protoTCP, 853 },
		"DNS over HTTPS":               func(p *packet) { p.proto, p.rport = protoTCP, 443 },
		"another protocol":             func(p *packet) { p.proto = 1 },
		"another IPv6 server":          func(p *packet) { p.layer, p.laddr, p.raddr = ConnectV6, "fe80::5", "fe80::2" },
		"what is received":             func(p *packet) { p.layer = AcceptV4 },
		"what is passed on":            func(p *packet) { p.layer, p.out = ForwardV4, ethernet },
	} {
		p := good
		change(&p)
		if permit, by := decide(t, fs, false, p); permit {
			t.Errorf("%s: let out by %s", what, by)
		}
	}
	if permit, _ := decide(t, fs, true, good); permit {
		t.Error("it is let out before the filtering service has started")
	}
	// Without servers of a kind there is no filter that would match all.
	for _, only := range []string{"192.168.1.1", "fe80::1"} {
		if got := Lookup(lookupExe, ethernet, servers(only)); len(got) != 1 {
			t.Errorf("%s: %d filters", only, len(got))
		}
	}
	if got := Lookup(lookupExe, ethernet, nil); len(got) != 0 {
		t.Errorf("without servers: %d filters", len(got))
	}
}

// session is a dynamic session of Windows.
type session struct {
	w                  *platform
	ids                []string
	failAdd, failClose bool
	onEnd              func()
}

func (s *session) AddFilter(f Filter) error {
	if s.failAdd {
		return errors.New("Windows says no")
	}
	if err := s.w.AddFilter(f); err != nil {
		return err
	}
	s.ids = append(s.ids, f.ID)
	return nil
}

func (s *session) Close() error {
	if s.failClose {
		return errors.New("Windows says no")
	}
	s.end()
	return nil
}

// end is what Windows does when the session is closed or its process ends.
func (s *session) end() {
	for _, id := range s.ids {
		delete(s.w.filters, id)
	}
	s.ids = nil
	if s.onEnd != nil {
		s.onEnd()
	}
}

func withSessions(w *platform, b *Block) *[]*session {
	var all []*session
	b.OpenSession = func() (Session, error) {
		s := &session{w: w}
		all = append(all, s)
		return s, nil
	}
	return &all
}

func TestLookupSession(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	all := withSessions(w, b)
	dns := servers("192.168.1.1", "fe80::1")
	gone := func(when string) {
		t.Helper()
		if s := state(t, b); !s.On() || s.Lookup {
			t.Errorf("%s: %+v", when, s)
		}
	}
	if err := b.CloseLookup(); err != nil { // nothing is there
		t.Fatal(err)
	}
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	gone("at first")
	base := len(w.filters)
	if err := b.OpenLookup(lookupExe, ethernet, dns); err != nil {
		t.Fatal(err)
	}
	if s := state(t, b); !s.On() || !s.Lookup || len(w.filters) != base+2 {
		t.Fatalf("open: %+v", s)
	}
	// Another one closes the first, so there are never two.
	if err := b.OpenLookup(lookupExe, ethernet, dns[:1]); err != nil || len(w.filters) != base+1 {
		t.Fatalf("again: %v, %d filters", err, len(w.filters)-base)
	}
	for range 2 {
		if err := b.CloseLookup(); err != nil {
			t.Fatal(err)
		}
		gone("closed")
	}

	// The service's process ends in the middle: Windows ends the session.
	if err := b.OpenLookup(lookupExe, ethernet, dns); err != nil {
		t.Fatal(err)
	}
	(*all)[len(*all)-1].end()
	gone("after a crash")

	// If Windows should keep them, the next service deletes them by ID,
	// whether it blocks, unblocks or only checks.
	for what, next := range map[string]func(*Block) error{
		"Install": (*Block).Install, "Remove": (*Block).Remove, "CloseLookup": (*Block).CloseLookup,
	} {
		b := w.block(ours)
		withSessions(w, b)
		if err := errors.Join(b.Install(), b.OpenLookup(lookupExe, ethernet, dns)); err != nil {
			t.Fatal(err)
		}
		later := w.block(ours)
		if s := state(t, later); !s.Lookup {
			t.Fatalf("%s: nothing was left, so this proves nothing", what)
		}
		if err := next(later); err != nil || state(t, later).Lookup {
			t.Errorf("%s: %v, %+v", what, err, state(t, later))
		}
	}
}

// It is not known whether Windows lets another session delete the filters of
// an open one. Here it does not, and Install and Remove still end a lookup.
func TestBlockEndsLookup(t *testing.T) {
	for what, f := range map[string]func(*Block) error{"Install": (*Block).Install, "Remove": (*Block).Remove} {
		w := newWindows()
		b := w.block(ours)
		all := withSessions(w, b)
		if err := errors.Join(b.Install(), b.OpenLookup(lookupExe, ethernet, servers("192.168.1.1"))); err != nil {
			t.Fatal(err)
		}
		s := (*all)[0]
		w.failDel = s.ids[0]
		s.onEnd = func() { w.failDel = "" }
		if err := w.block(ours).Install(); err == nil {
			t.Fatalf("%s: another session can delete it, so this proves nothing", what)
		}
		if err := f(b); err != nil || b.lookup != nil || state(t, b).Lookup || state(t, b).On() != (what == "Install") {
			t.Errorf("%s: %v, %+v", what, err, state(t, b))
		}

		// If it cannot be closed, that stays an error, and it is tried again.
		if err := errors.Join(b.Install(), b.OpenLookup(lookupExe, ethernet, servers("192.168.1.1"))); err != nil {
			t.Fatal(err)
		}
		s = (*all)[1]
		w.failDel, s.failClose = s.ids[0], true
		s.onEnd = func() { w.failDel = "" }
		if err := f(b); err == nil || !strings.Contains(err.Error(), w.failDel) || !strings.Contains(strings.Join(w.log, "\n"), "the session of the lookup") {
			t.Errorf("%s, it cannot be closed: %v", what, err)
		}
		s.failClose = false
		if err := f(b); err != nil || b.lookup != nil || state(t, b).Lookup {
			t.Errorf("%s, the next time: %v", what, err)
		}
	}
}

func TestLookupFails(t *testing.T) {
	w := newWindows()
	b := w.block(ours)
	dns := servers("192.168.1.1")
	if err := b.Install(); err != nil {
		t.Fatal(err)
	}
	for what, f := range map[string]func() error{
		"no session": func() error { return b.OpenLookup(lookupExe, ethernet, dns) },
		"no program": func() error { withSessions(w, b); return b.OpenLookup("", ethernet, dns) },
		"no adapter": func() error { withSessions(w, b); return b.OpenLookup(lookupExe, 0, dns) },
		"no servers": func() error { withSessions(w, b); return b.OpenLookup(lookupExe, ethernet, nil) },
		"no new session": func() error {
			b.OpenSession = func() (Session, error) { return nil, errors.New("Windows says no") }
			return b.OpenLookup(lookupExe, ethernet, dns)
		},
		"no filter": func() error {
			b.OpenSession = func() (Session, error) { return &session{w: w, failAdd: true}, nil }
			return b.OpenLookup(lookupExe, ethernet, dns)
		},
	} {
		if err := f(); err == nil || state(t, b).Lookup {
			t.Errorf("%s: %v, %+v", what, err, state(t, b))
		}
		b.OpenSession, b.lookup = nil, nil
	}

	// A session that cannot be closed is an error, though its filters are
	// gone by their IDs, and it is tried again.
	s := &session{w: w, failClose: true}
	b.OpenSession = func() (Session, error) { return s, nil }
	if err := b.OpenLookup(lookupExe, ethernet, dns); err != nil {
		t.Fatal(err)
	}
	if err := b.CloseLookup(); err == nil || state(t, b).Lookup {
		t.Errorf("a session that does not close: %v", err)
	}
	s.failClose = false
	if err := b.CloseLookup(); err != nil || b.lookup != nil {
		t.Errorf("the next time: %v", err)
	}

	// A filter that stays is an error each time, also of the whole block.
	if err := b.OpenLookup(lookupExe, ethernet, dns); err != nil {
		t.Fatal(err)
	}
	s.ids, w.failDel = nil, LookupIDs()[0]
	for what, f := range map[string]func() error{"CloseLookup": b.CloseLookup, "Install": b.Install} {
		if err := f(); err == nil || !strings.Contains(err.Error(), LookupIDs()[0]) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if !state(t, b).On() {
		t.Error("the block is gone")
	}
	check(t, w)
}

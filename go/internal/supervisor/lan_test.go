package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/net/lanaddr"
	"tailscale.com/types/key"
)

var (
	lanHome  = lanaddr.Address{Interface: "Wi-Fi 2", Addr: netip.MustParseAddr("192.168.1.5")}
	lanHome6 = lanaddr.Address{Interface: "Wi-Fi 2", Addr: netip.MustParseAddr("fd12::5")}
)

func lanOptions(t *testing.T) account.Options {
	t.Helper()
	text, err := account.LANText([]lanaddr.Address{lanHome6, lanHome})
	if err != nil {
		t.Fatal(err)
	}
	return account.Options{LAN: text, ProxyAuth: "REV"}
}

// A grant is for exactly its addresses. Without one, only LANReturn opens
// anything, and without a password nothing does.
func TestLANGrant(t *testing.T) {
	i := testInstance(t)
	o := lanOptions(t)
	told := func(what string, o account.Options, grant []lanaddr.Address, want ...lanaddr.Address) {
		t.Helper()
		clocks := lanaddr.Clocks{1, 2, 3}
		env, told, err := i.lanEnv(o, lanGrant{grant, clocks})
		if err != nil || !slices.Equal(told.addrs, want) || (len(env) == 1) != (len(want) > 0) {
			t.Errorf("%s: %q, %v, %v", what, env, told, err)
		}
		if len(env) == 0 {
			return
		}
		var cfg lanConfig
		if err := json.Unmarshal([]byte(strings.TrimPrefix(env[0], "TS_LAN_PROXY=")), &cfg); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(cfg.Addresses, want) || cfg.Nodes != i.cfg.ownNodesFile() ||
			cfg.Return != o.LANReturn || cfg.ThisComputer != o.LANThisComputer {
			t.Errorf("%s: %+v", what, cfg)
		}
		if o.LANReturn {
			clocks = nil
		}
		if !slices.Equal(cfg.Clocks, clocks) {
			t.Errorf("%s: the clocks are %v", what, cfg.Clocks)
		}
		if _, err := os.Stat(cfg.Nodes); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	both := []lanaddr.Address{lanHome, lanHome6}
	elsewhere := lanaddr.Address{Interface: "en7", Addr: lanHome6.Addr}
	told("a start by itself", o, nil)
	told("both", o, both, both...)
	told("only one of the saved ones", o, both[:1], lanHome)
	told("one that is not saved", o, []lanaddr.Address{elsewhere})
	if env, told, err := i.lanEnv(o, lanGrant{addrs: both}); env != nil || told.addrs != nil || err != nil {
		t.Errorf("without clocks: %q, %v, %v", env, told, err)
	}
	o.LANReturn, o.LANThisComputer = true, true
	told("with return", o, nil, both...)

	o.ProxyAuth = ""
	told("without a password", o, both)
	told("off", account.Options{ProxyAuth: "REV", LANReturn: true}, both)
	o.ProxyAuth, o.LAN = "REV", "0.0.0.0 en0"
	if env, told, err := i.lanEnv(o, lanGrant{}); err == nil || told.addrs != nil || env != nil {
		t.Errorf("an edited address: %q, %v, %v", env, told, err)
	}
}

// answersLAN makes a fake of tailscaled's answer, which says that only the
// addresses in open are open. Empty is an error.
func answersLAN(t *testing.T, i *Instance, all []lanaddr.Address, open ...lanaddr.Address) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != lanStatePath || len(open) == 0 {
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		var states []map[string]any
		for _, a := range all {
			states = append(states, map[string]any{
				"interface": a.Interface, "address": a.Addr, "open": slices.Contains(open, a), "closed": protocol.LANWhyNetwork,
			})
		}
		json.NewEncoder(w).Encode(map[string]any{"addresses": states, "sleep_checked": true})
	}))
	t.Cleanup(s.Close)
	localAPI(i, s)
}

func localAPI(i *Instance, s *httptest.Server) {
	i.lc = &local.Client{Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", s.Listener.Addr().String())
	}}
}

// What stays open over a restart is what tailscaled says right then, not what
// it said before.
func TestOpenLAN(t *testing.T) {
	both := []lanaddr.Address{lanHome, lanHome6}
	i := testInstance(t)
	i.lan = lan{lanTold: lanTold{addrs: both}}
	for _, a := range both {
		i.lan.states = append(i.lan.states, protocol.LANState{LANAddress: lanAddress(a), State: protocol.LANOpen})
	}
	answersLAN(t, i, both, lanHome6)
	if g := i.openLAN(); !slices.Equal(g.addrs, both[1:]) {
		t.Errorf("one has been closed: %v", g.addrs)
	}
	answersLAN(t, i, both, both...)
	if g := i.openLAN(); !slices.Equal(g.addrs, both) {
		t.Errorf("the control: %v", g.addrs)
	}
	i.lan.addrs = both[:1]
	if g := i.openLAN(); !slices.Equal(g.addrs, both[:1]) {
		t.Errorf("one that it was not told: %v", g.addrs)
	}
	answersLAN(t, i, both)
	if g := i.openLAN(); g.addrs != nil {
		t.Errorf("it does not say: %v", g.addrs)
	}
}

// The clocks are from before the question, so that sleep before, during and
// after the answer counts. An answer that is not checked for sleep, as from an
// older tailscaled or one that an older layer has started, keeps nothing open,
// and neither do clocks that cannot be read.
func TestOpenLANSleep(t *testing.T) {
	failed := errors.New("no such clock")
	for _, tt := range []struct {
		checked string
		err     error
		ok      bool
	}{{`,"sleep_checked":true`, nil, true}, {`,"sleep_checked":false`, nil, false}, {"", nil, false}, {`,"sleep_checked":true`, failed, false}} {
		i := testInstance(t)
		i.lan = lan{lanTold: lanTold{addrs: []lanaddr.Address{lanHome}}}
		var clock atomic.Int64
		clock.Store(1)
		i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{time.Duration(clock.Load()), 0}, tt.err }
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clock.Store(2)
			fmt.Fprintf(w, `{"addresses":[{"interface":"Wi-Fi 2","address":"192.168.1.5","open":true}]%s}`, tt.checked)
		}))
		t.Cleanup(s.Close)
		localAPI(i, s)
		g := i.openLAN()
		if (len(g.addrs) == 1) != tt.ok || tt.ok && !slices.Equal(g.clocks, lanaddr.Clocks{1, 0}) {
			t.Errorf("%+v: %+v", tt, g)
		}
	}
}

// What the user opens counts from before it was checked. Without the clocks it
// is refused with the reason, unless it opens by itself anyway.
func TestSetLANSleep(t *testing.T) {
	failed := errors.New("no such clock")
	yes, home := true, []lanaddr.Address{lanHome}
	for _, tt := range []struct {
		change LANChange
		err    error
		refuse bool
		want   lanaddr.Clocks
	}{
		{LANChange{Addresses: &home}, nil, false, lanaddr.Clocks{1, 0}},
		{LANChange{Addresses: &home}, failed, true, nil},
		{LANChange{Addresses: &home, Return: &yes}, failed, false, nil},
	} {
		l := newLANTest(t, lanOptions(t))
		answersLAN(t, l.i, nil)
		l.follow(l.id)
		l.i.setProcess(protocol.ProcessRunning, "")
		clock := time.Duration(1) // only SetLAN uses it here
		l.i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{clock, 0}, tt.err }
		saved := false
		err := l.i.SetLAN(tt.change, func([]lanaddr.Address) error { clock = 2; return nil },
			func(account.Options) error { saved = true; return nil })
		if tt.refuse {
			if !errors.Is(err, failed) || saved || !l.runs(l.id) {
				t.Errorf("%+v: %v, saved: %v, runs: %v", tt, err, saved, l.runs(l.id))
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		l.wantTold("the first start", lanHome.Addr.String())
		b, err := os.ReadFile(l.told)
		if err != nil {
			t.Fatal(err)
		}
		first, _, _ := strings.Cut(string(b), "\n")
		var cfg lanConfig
		if err := json.Unmarshal([]byte(first), &cfg); err != nil || !slices.Equal(cfg.Clocks, tt.want) {
			t.Errorf("%+v: the clocks are %v, %v", tt, cfg.Clocks, err)
		}
	}
}

// With this variable, which is a file, the test program itself is a tailscaled
// that adds what it was told to the file.
const fakeLAN = "SUPERVISOR_TEST_LAN"

func init() {
	file := os.Getenv(fakeLAN)
	if file == "" || len(os.Args) < 2 || !strings.HasPrefix(os.Args[1], "--tun=") {
		return
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(9)
	}
	fmt.Fprintln(f, cmp.Or(os.Getenv("TS_LAN_PROXY"), "nothing"))
	f.Close()
	os.Exit(0)
}

// lanTest is an account with lanOptions and a child as its tailscaled, which
// was told to open both addresses. What is started next only writes down what
// it was told, and ends.
type lanTest struct {
	*portsTest
	id   proc.ID
	told string // the file
}

func newLANTest(t *testing.T, o account.Options) *lanTest {
	t.Helper()
	l := &lanTest{portsTest: newPortsTest(t, account.Settings{})}
	l.i.acc.Options = o
	if err := l.i.writeProxyAuth(o.ProxyAuth, protocol.ProxyAuth{User: "user", Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	l.id = l.child()
	l.record(func(p *process) { p.LAN, p.LANAddresses = true, []lanaddr.Address{lanHome, lanHome6} })
	l.i.lan = l.i.lanBefore() // like a new layer

	l.told = filepath.Join(t.TempDir(), "told")
	var err error
	if l.i.cfg.Tailscaled, err = os.Executable(); err != nil {
		t.Fatal(err)
	}
	l.i.cfg.Environ = append(os.Environ(), fakeLAN+"="+l.told)
	core, err := l.i.cfg.core()
	if err != nil {
		t.Fatal(err)
	}
	l.record(func(p *process) { p.Core = core })
	return l
}

func (l *lanTest) record(change func(*process)) {
	l.t.Helper()
	p, err := l.i.recorded()
	if err != nil {
		l.t.Fatal(err)
	}
	change(&p)
	b, err := json.Marshal(p)
	if err == nil {
		err = account.WriteFile(l.i.pidFile(), b)
	}
	if err != nil {
		l.t.Fatal(err)
	}
}

// set is SetLAN. With addresses, all of them can be opened.
func (l *lanTest) set(c LANChange) error {
	return l.i.SetLAN(c, func([]lanaddr.Address) error { return nil }, func(account.Options) error { return nil })
}

// wantTold checks what each of the first starts was told to open.
func (l *lanTest) wantTold(what string, want ...string) {
	l.t.Helper()
	var got []string
	for end := time.Now().Add(20 * time.Second); len(got) < len(want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			l.t.Fatalf("%s: there were only these starts: %q", what, got)
		}
		b, err := os.ReadFile(l.told)
		if err != nil && !os.IsNotExist(err) {
			l.t.Fatal(err)
		}
		got = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		if len(b) == 0 || b[len(b)-1] != '\n' {
			got = nil
		}
	}
	for n, line := range got[:len(want)] {
		var cfg lanConfig
		if line != "nothing" {
			if err := json.Unmarshal([]byte(line), &cfg); err != nil {
				l.t.Fatal(err)
			}
		}
		var addrs []string
		for _, a := range cfg.Addresses {
			addrs = append(addrs, a.Addr.String())
		}
		if strings.Join(addrs, " ") != want[n] {
			l.t.Errorf("%s: start %d was told to open %q, not %q", what, n+1, addrs, want[n])
		}
	}
}

// Whatever restarts tailscaled, the next one gets only what was open right
// then, or what the user has just chosen. All of it is for one attempt.
func TestLANRestarts(t *testing.T) {
	home, home6 := lanHome.Addr.String(), lanHome6.Addr.String()
	both := []lanaddr.Address{lanHome, lanHome6}
	yes := true
	for name, tt := range map[string]struct {
		open   []lanaddr.Address // in the old one
		change func(l *lanTest) error
		want   []string
	}{
		"another option, one was closed": {both[1:], func(l *lanTest) error {
			return l.i.SetOptions(func(o *account.Options) { o.KillSwitchCGNAT = true }, func(account.Options) error { return nil })
		}, []string{home6, ""}},
		"other ports, one was closed": {both[:1], func(l *lanTest) error {
			return l.portsTest.set(l.fixed[0], l.fixed[1])
		}, []string{home}},
		"a switch, one was closed": {both[:1], func(l *lanTest) error { return l.set(LANChange{ThisComputer: &yes}) }, []string{home}},
		"an option, not known": {nil, func(l *lanTest) error {
			return l.i.SetOptions(func(o *account.Options) { o.KillSwitchCGNAT = true }, func(account.Options) error { return nil })
		}, []string{""}},
		"open one": {both[:1], func(l *lanTest) error {
			six := both[1:]
			return l.set(LANChange{Addresses: &six})
		}, []string{home6, ""}},
		// The app's snapshot says that both are open.
		"close one, and the other one has been closed": {both[:1], func(l *lanTest) error {
			return l.set(LANChange{Close: []netip.Addr{lanHome.Addr}})
		}, []string{""}},
		"close one": {both, func(l *lanTest) error { return l.set(LANChange{Close: []netip.Addr{lanHome.Addr}}) }, []string{home6}},
		"return":    {nil, func(l *lanTest) error { return l.set(LANChange{Return: &yes}) }, []string{home + " " + home6, home + " " + home6}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLANTest(t, lanOptions(t))
			answersLAN(t, l.i, both, tt.open...)
			l.follow(l.id)
			l.i.setProcess(protocol.ProcessRunning, "") // as if it answered
			if err := tt.change(l); err != nil {
				t.Fatal(err)
			}
			if l.runs(l.id) {
				t.Error("the old one still runs")
			}
			l.wantTold(name, tt.want...)
		})
	}
}

// What fails before tailscaled is even started also uses up the grant.
func TestLANFailedAttempt(t *testing.T) {
	for _, ret := range []bool{false, true} {
		o := lanOptions(t)
		o.LANReturn = ret
		l := newLANTest(t, o)
		answersLAN(t, l.i, nil)
		l.follow(l.id)
		l.i.setProcess(protocol.ProcessRunning, "")
		busy, err := net.Listen("tcp", addr(l.i.acc.SocksPort))
		if err != nil {
			t.Fatal(err)
		}
		defer busy.Close()
		both := []lanaddr.Address{lanHome, lanHome6}
		if err := l.set(LANChange{Addresses: &both}); err != nil {
			t.Fatal(err)
		}
		until(t, l.i, "the failed attempt", func(v protocol.Account) bool { return v.Process == protocol.ProcessWaiting })
		if _, err := os.Stat(l.told); !os.IsNotExist(err) {
			t.Fatalf("the port did not stop the start: %v", err)
		}
		busy.Close()
		want := ""
		if ret { // as the user chose
			want = lanHome.Addr.String() + " " + lanHome6.Addr.String()
		}
		l.wantTold("the next attempt", want)
	}
}

// If the old tailscaled cannot be ended, the addresses are shown as not known,
// also once they are not saved any more. Closing them again tries again, and
// only its success says that they are closed. Nothing else is ended.
func TestLANOldOneCannotBeEnded(t *testing.T) {
	for _, followed := range []bool{false, true} {
		l := newLANTest(t, lanOptions(t))
		l.i.acc.Options.LANThisComputer = true
		l.record(func(p *process) { p.Options = l.i.acc.Options })
		l.i.lan = l.i.lanBefore()
		answersLAN(t, l.i, nil)
		record, err := os.ReadFile(l.i.pidFile())
		if err != nil {
			t.Fatal(err)
		}
		damage := func() {
			t.Helper()
			if err := account.WriteFile(l.i.pidFile(), []byte("{")); err != nil {
				t.Fatal(err)
			}
		}
		if followed {
			l.follow(l.id)
		}
		damage()
		none := []lanaddr.Address{}
		for _, c := range []LANChange{
			{Close: []netip.Addr{lanHome.Addr}}, {Addresses: &none}, {Addresses: &none},
			{Close: []netip.Addr{lanHome.Addr}},
		} {
			if err := l.set(c); err == nil || !strings.Contains(err.Error(), "may still be open") {
				t.Errorf("followed %v, %+v: %v", followed, c, err)
			}
			v := l.i.View()
			if v.Process != protocol.ProcessFailed || v.LAN == nil || len(v.LAN.Addresses) != 2 ||
				v.LAN.Problem != lanMayBeOpen || !v.LAN.ThisComputer {
				t.Fatalf("followed %v, %+v: %+v", followed, c, v.LAN)
			}
			for _, s := range v.LAN.Addresses {
				if s.State != protocol.LANUnknown {
					t.Errorf("followed %v, %+v: %+v", followed, c, s)
				}
			}
		}
		if l.i.options().LAN != "" || !l.runs(l.id) {
			t.Errorf("followed %v: %+v, runs: %v", followed, l.i.options(), l.runs(l.id))
		}
		// The next layer does not know more. It does not say that all is off.
		next, err := New(l.config(l.i.cfg.Root), l.i.acc)
		if err != nil {
			t.Fatal(err)
		}
		if v := next.View(); v.LAN == nil || v.LAN.Problem != lanMayBeOpen {
			t.Errorf("the next layer: %+v", v.LAN)
		}
		next.Leave()

		if err := account.WriteFile(l.i.pidFile(), record); err != nil {
			t.Fatal(err)
		}
		if next, err = New(l.config(l.i.cfg.Root), l.i.acc); err != nil {
			t.Fatal(err)
		}
		if v := next.View(); v.LAN == nil || len(v.LAN.Addresses) != 2 || v.LAN.Addresses[0].State != protocol.LANUnknown || !v.LAN.ThisComputer {
			t.Errorf("the next layer with the record: %+v", v.LAN)
		}
		next.Leave()
		if err := l.set(LANChange{Close: []netip.Addr{lanHome.Addr}}); err != nil {
			t.Errorf("followed %v: at last: %v", followed, err)
		}
		if v := l.i.View(); l.runs(l.id) || v.LAN != nil || v.Process != protocol.ProcessStopped {
			t.Errorf("followed %v: at last: %+v, %s", followed, v.LAN, v.Process)
		}
	}
}

// Closing while nothing is followed does not end a tailscaled that was not
// told to open anything, nor one that only has open what stays.
func TestLANClosingEndsOnlyWhatIsOpen(t *testing.T) {
	none := []lanaddr.Address{}
	l := newLANTest(t, account.Options{ProxyAuth: "REV"})
	l.record(func(p *process) { p.LAN, p.LANAddresses = false, nil })
	if err := l.set(LANChange{Addresses: &none}); err != nil || !l.runs(l.id) {
		t.Errorf("it opened nothing: %v, runs: %v", err, l.runs(l.id))
	}
	l = newLANTest(t, lanOptions(t))
	l.record(func(p *process) { p.LANAddresses = []lanaddr.Address{lanHome6} })
	if err := l.set(LANChange{Close: []netip.Addr{lanHome.Addr}}); err != nil || !l.runs(l.id) {
		t.Errorf("only the other one is open: %v, runs: %v", err, l.runs(l.id))
	}
	// The record of the first version has no list: it is all that was saved.
	l.record(func(p *process) { p.LANAddresses, p.Options = nil, lanOptions(t) })
	if err := l.set(LANChange{Close: []netip.Addr{lanHome6.Addr}}); err != nil || l.runs(l.id) {
		t.Errorf("CONTROL: %v, runs: %v", err, l.runs(l.id))
	}
}

// Closing only ever takes addresses away, whatever the list is by then.
func TestWithoutLAN(t *testing.T) {
	all := lanOptions(t)
	all.LANReturn, all.LANThisComputer = true, true
	other := netip.MustParseAddr("10.0.0.2")
	for _, tt := range []struct {
		from  account.Options
		close []netip.Addr
		want  string
	}{
		{all, []netip.Addr{lanHome.Addr}, "fd12::5 Wi-Fi 2"},
		{all, []netip.Addr{other, lanHome6.Addr}, "192.168.1.5 Wi-Fi 2"},
		{all, []netip.Addr{other}, all.LAN},
		{all, []netip.Addr{lanHome6.Addr, lanHome.Addr}, ""},
		{account.Options{}, []netip.Addr{other}, ""},
	} {
		o := tt.from
		err := withoutLAN(&o, tt.close)
		on := tt.want != ""
		if err != nil || o.LAN != tt.want || o.LANReturn != on || o.LANThisComputer != on {
			t.Errorf("close %v: %+v, %v", tt.close, o, err)
		}
	}
	i := testInstance(t)
	yes := true
	err := i.SetLAN(LANChange{Close: []netip.Addr{lanHome.Addr}, ThisComputer: &yes}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "nothing else") {
		t.Errorf("with something else: %v", err)
	}
}

// What is shown as open is only what tailscaled says.
func TestLANView(t *testing.T) {
	o := lanOptions(t)
	open := []protocol.LANState{
		{LANAddress: lanAddress(lanHome), State: protocol.LANOpen},
		{LANAddress: lanAddress(lanHome6), State: protocol.LANClosed, Why: protocol.LANWhyPort, Reason: "the reason"},
	}
	told := lanTold{addrs: []lanaddr.Address{lanHome, lanHome6}}
	ended := lan{ended: true}
	for _, tt := range []struct {
		what      string
		o         account.Options
		lan       lan
		process   string
		want, why string // of the first address
	}{
		{"open", o, lan{lanTold: told, states: open}, protocol.ProcessRunning, protocol.LANOpen, ""},
		{"not asked yet", o, lan{lanTold: told}, protocol.ProcessRunning, protocol.LANUnknown, ""},
		{"another address", o, lan{lanTold: told, states: open[1:]}, protocol.ProcessRunning, protocol.LANUnknown, ""},
		{"not told to", o, lan{}, protocol.ProcessRunning, protocol.LANClosed, protocol.LANWhyRestarted},
		{"only the other one", o, lan{lanTold: lanTold{addrs: told.addrs[1:]}}, protocol.ProcessRunning, protocol.LANClosed, protocol.LANWhyRestarted},
		{"no password", account.Options{LAN: o.LAN}, lan{}, protocol.ProcessRunning, protocol.LANClosed, protocol.LANWhyPassword},
		{"stopped", o, ended, protocol.ProcessStopped, protocol.LANClosed, protocol.LANWhyStopped},
		{"waiting", o, ended, protocol.ProcessWaiting, protocol.LANClosed, protocol.LANWhyStopped},
		{"gave up", o, ended, protocol.ProcessFailed, protocol.LANClosed, protocol.LANWhyStopped},
		{"about to start", o, ended, protocol.ProcessStarting, protocol.LANUnknown, ""},
		{"not found yet", o, lan{lanTold: told}, protocol.ProcessStarting, protocol.LANUnknown, ""},
		// Nothing has ended for certain.
		{"a new layer", o, lan{lanTold: told}, protocol.ProcessStopped, protocol.LANUnknown, lanMayBeOpen},
		{"failed", o, lan{lanTold: told}, protocol.ProcessFailed, protocol.LANUnknown, lanMayBeOpen},
		{"failed, not saved", account.Options{}, lan{lanTold: told}, protocol.ProcessFailed, protocol.LANUnknown, lanMayBeOpen},
		{"failed without a record", o, lan{lanTold: lanTold{unknown: true}}, protocol.ProcessFailed, protocol.LANUnknown, lanMayBeOpen},
	} {
		v := viewLAN(tt.o, tt.lan, tt.process)
		problem := ""
		if tt.why == lanMayBeOpen {
			tt.why, problem = "", tt.why
		}
		if v == nil || len(v.Addresses) != 2 || v.Problem != problem {
			t.Errorf("%s: %+v", tt.what, v)
			continue
		}
		if a := v.Addresses[0]; a.State != tt.want || a.Why != tt.why || a.Interface != "Wi-Fi 2" || a.Address != "192.168.1.5" {
			t.Errorf("%s: %+v", tt.what, a)
		}
	}
	if v := viewLAN(account.Options{LAN: "x"}, lan{}, protocol.ProcessRunning); v.Problem == "" {
		t.Errorf("an edited file: %+v", v)
	}
	if v := viewLAN(account.Options{}, lan{lanTold: lanTold{unknown: true}}, protocol.ProcessFailed); v == nil || v.Problem == "" {
		t.Errorf("off, but an old one may run: %+v", v)
	}
	for _, l := range []lan{ended, {}} {
		if v := viewLAN(account.Options{}, l, protocol.ProcessFailed); v != nil {
			t.Errorf("off: %+v", v)
		}
	}

	i := testInstance(t)
	i.acc.Options = o
	v := i.blank(protocol.ProcessRunning, "")
	why := "the list could not be written"
	i.cfg.ownNodesProblem.Store(&why)
	i.addLAN(&v)
	if v.LAN == nil || v.LAN.Problem != why {
		t.Errorf("a problem with the list: %+v", v.LAN)
	}
}

func TestParseLANState(t *testing.T) {
	const at = `"interface":"en0","address":"192.168.1.5"`
	for answer, want := range map[string]protocol.LANState{
		`{"addresses":[{` + at + `,"open":true}]}`:                                            {State: protocol.LANOpen},
		`{"addresses":[{` + at + `,"open":false,"closed":"sleep","reason":"it was asleep"}]}`: {State: protocol.LANClosed, Why: "sleep", Reason: "it was asleep"},
		`{"addresses":[{` + at + `}]}`:                                                        {State: protocol.LANUnknown}, // missing is not closed
	} {
		want.LANAddress = protocol.LANAddress{Interface: "en0", Address: "192.168.1.5"}
		got, checked, err := parseLANState(strings.NewReader(answer))
		if err != nil || len(got) != 1 || got[0] != want || checked {
			t.Errorf("%s: %+v, %v, %v", answer, got, checked, err)
		}
	}
	if _, _, err := parseLANState(strings.NewReader("404 page not found")); err == nil {
		t.Error("an answer that is no JSON is taken")
	}
}

func TestOwnNodes(t *testing.T) {
	i := testInstance(t)
	accounts := []account.Account{{ID: "0123456789ab"}, {ID: "0123456789ac"}}
	i.cfg.Accounts = func() []account.Account { return accounts }
	read := func() string {
		t.Helper()
		b, err := os.ReadFile(i.cfg.ownNodesFile())
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	note := func(id string) string {
		t.Helper()
		k := key.NewNode().Public()
		if err := i.cfg.noteNode(id, k); err != nil {
			t.Fatal(err)
		}
		return k.String() + " " + id + "\n"
	}
	one, two := note("0123456789ab"), note("0123456789ac")
	if got := read(); got != one+two {
		t.Errorf("two accounts: %q", got)
	}
	if err := i.cfg.ensureOwnNodes(); err != nil || read() != one+two {
		t.Errorf("the list was replaced: %q, %v", read(), err)
	}
	// It is gone while they run. An empty one would hide them.
	if err := os.Remove(i.cfg.ownNodesFile()); err != nil {
		t.Fatal(err)
	}
	if err := i.cfg.ensureOwnNodes(); err != nil || read() != one+two {
		t.Errorf("after it was gone: %q, %v", read(), err)
	}
	// The next layer knows none yet, and keeps what is in the file.
	i.cfg.ownNodes = nil
	if err := i.cfg.ensureOwnNodes(); err != nil || read() != one+two {
		t.Errorf("the next layer: %q, %v", read(), err)
	}
	one = note("0123456789ab") // after a new login
	if got := read(); got != one+two {
		t.Errorf("a new key: %q", got)
	}
	accounts = accounts[:1]
	one = note("0123456789ab")
	if got := read(); got != one {
		t.Errorf("without the removed account: %q", got)
	}
}

func TestLANText(t *testing.T) {
	text, err := account.LANText([]lanaddr.Address{lanHome6, lanHome})
	if err != nil {
		t.Fatal(err)
	}
	got, err := account.ParseLAN(text)
	if err != nil || !slices.Equal(got, []lanaddr.Address{lanHome, lanHome6}) {
		t.Errorf("%q: %v, %v", text, got, err)
	}
	if got, err := account.ParseLAN(""); got != nil || err != nil {
		t.Errorf("none: %v, %v", got, err)
	}
	for _, bad := range []string{"x", "192.168.1.5", "192.168.1.5 ", "0.0.0.0 en0", "127.0.0.1 en0", "100.64.0.1 en0",
		"8.8.8.8 en0", "192.168.1.5 en0\n192.168.1.5 en1", "192.168.1.5 en0\n", strings.Repeat("\n", 20)} {
		if got, err := account.ParseLAN(bad); err == nil {
			t.Errorf("%q is read as %v", bad, got)
		}
	}
	if _, err := account.LANText([]lanaddr.Address{{Interface: "a\nb", Addr: lanHome.Addr}}); err == nil {
		t.Error("a name with a line break is taken")
	}
}

// Opening needs a tailscaled that runs and a password, and the check and the
// record must not fail. Nothing is changed otherwise.
func TestSetLANRefuses(t *testing.T) {
	i, err := New(&Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}}, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	defer i.drop.Close()
	addrs := []lanaddr.Address{lanHome}
	fine := func([]lanaddr.Address) error { return nil }
	var saved []account.Options
	record := func(o account.Options) error { saved = append(saved, o); return nil }
	yes := true
	set := func(c LANChange, check func([]lanaddr.Address) error) error { return i.SetLAN(c, check, record) }
	opens := LANChange{Addresses: &addrs, Return: &yes}
	i.setProcess(protocol.ProcessRunning, "")
	if err := set(opens, fine); !errors.Is(err, ErrState) {
		t.Errorf("without a password: %v", err)
	}
	if err := set(LANChange{Return: &yes}, fine); !errors.Is(err, ErrState) {
		t.Errorf("without an address: %v", err)
	}
	i.acc.Options.ProxyAuth = "REV"
	i.setProcess(protocol.ProcessStopped, "")
	if err := set(opens, fine); !errors.Is(err, ErrState) {
		t.Errorf("stopped: %v", err)
	}
	i.setProcess(protocol.ProcessRunning, "")
	refused := errors.New("it is not offered")
	if err := set(opens, func([]lanaddr.Address) error { return refused }); !errors.Is(err, refused) {
		t.Errorf("not offered: %v", err)
	}
	if len(saved) > 0 || i.options() != (account.Options{ProxyAuth: "REV"}) {
		t.Errorf("after the errors: %+v, %+v", saved, i.options())
	}
	// The control. There is no daemon to restart here.
	if err := set(opens, fine); err != nil || len(saved) != 1 || saved[0].LAN != "192.168.1.5 Wi-Fi 2" || !saved[0].LANReturn {
		t.Errorf("the control: %v, %+v", err, saved)
	}
	none := []lanaddr.Address{}
	if err := set(LANChange{Addresses: &none}, fine); err != nil || i.options() != (account.Options{ProxyAuth: "REV"}) {
		t.Errorf("off: %v, %+v", err, i.options())
	}
}

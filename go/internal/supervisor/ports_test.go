package supervisor

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// portsTest is an account, as the server keeps it, and another one. No
// tailscaled can be started.
type portsTest struct {
	t      *testing.T
	i      *Instance
	mu     sync.Mutex // for store: retries of the policies read it
	store  *account.Store
	other  account.Account
	fixed  []int // ports that are free
	failed error // of record
	saves  int
}

func newPortsTest(t *testing.T, s account.Settings) *portsTest {
	integ.Need(t)
	t.Helper()
	root := t.TempDir()
	store, err := account.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Add("one", "", func(int) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	p := &portsTest{t: t, store: store}
	if p.other, err = store.Add("two", "", func(int) error { return nil }); err == nil {
		// New accounts have no HTTP proxy. These tests are about both proxies.
		err = errors.Join(store.SetSettings(a.ID, s), store.SetEnabled(a.ID, true),
			store.SetOptions(a.ID, account.Options{}), store.SetOptions(p.other.ID, account.Options{}))
	}
	for len(p.fixed) < 4 {
		ln, lerr := net.Listen("tcp", "127.0.0.1:0")
		if lerr != nil {
			t.Fatal(lerr)
		}
		defer ln.Close() // all of them at once, so each one is another port
		if port := ln.Addr().(*net.TCPAddr).Port; !slices.Contains(portsOf(store.List()), port) {
			p.fixed = append(p.fixed, port)
		}
	}
	cfg := p.config(root)
	cfg.Tailscaled = filepath.Join(root, "missing")
	t.Cleanup(cfg.Close)
	for _, id := range []string{a.ID, p.other.ID} {
		err = errors.Join(err, os.MkdirAll(cfg.Dir(id), 0o700))
	}
	if err == nil {
		p.i, err = New(cfg, store.List()[0])
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.i.Leave)
	return p
}

func (p *portsTest) config(root string) *Config {
	return &Config{
		Root: root, Logf: p.t.Logf, OnChange: func() {}, Accounts: p.list, Closed: p.closed,
		Downloads: func() (string, error) { return filepath.Join(root, "downloads"), nil },
	}
}

func (p *portsTest) list() []account.Account {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.store.List()
}

func (p *portsTest) closed() []account.ClosedPort {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.store.Closed()
}

// set changes the ports with the locks that the server has.
func (p *portsTest) set(socks, http int) error {
	free := func(int) error { return nil }
	return p.i.SetPorts(func() (account.Ports, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.store.ChoosePorts(p.i.acc.ID, &socks, &http, free)
	}, func(ports account.Ports) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.saves++
		if p.failed != nil {
			return p.failed
		}
		return p.store.SetPorts(p.i.acc.ID, ports, free)
	})
}

func (p *portsTest) policy(id string) string {
	p.t.Helper()
	b, err := os.ReadFile(p.i.cfg.reachFile(id))
	if err != nil {
		p.t.Error(err)
	}
	return string(b)
}

// wantClosed wants all of these ports closed, or open, in an account's policy.
func (p *portsTest) wantClosed(when, id string, want bool, ports ...int) {
	p.t.Helper()
	policy := p.policy(id)
	for _, port := range ports {
		if got := strings.Contains(policy, "close tcp "+strconv.Itoa(port)+"\n"); got != want {
			p.t.Errorf("%s: port %d is closed for %s: %v, want %v:\n%s", when, port, id, got, want, policy)
		}
	}
}

func (p *portsTest) wantPorts(when string, want account.Ports) {
	p.t.Helper()
	v, saved := p.i.View(), p.list()[0].Ports()
	if p.i.acc.Ports() != want || saved != want || v.SocksAddr != addr(want.Socks) || v.HTTPAddr != addr(want.HTTP) {
		p.t.Errorf("%s: the ports are %+v, saved %+v, shown %s and %s, want %+v", when, p.i.acc.Ports(), saved, v.SocksAddr, v.HTTPAddr, want)
	}
}

// TestPortsChild is not a test: it is the process of child.
func TestPortsChild(t *testing.T) {
	if os.Getenv("SUPERVISOR_TEST_CHILD") != "" {
		time.Sleep(time.Minute)
	}
}

// child is a harmless process that is recorded as the account's daemon. It
// has the ports that the account has now.
func (p *portsTest) child() proc.ID {
	p.t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^TestPortsChild$")
	c.Env = append(os.Environ(), "SUPERVISOR_TEST_CHILD=1")
	proc.Detach(c)
	if err := c.Start(); err != nil {
		p.t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		c.Wait()
		close(ended)
	}()
	p.t.Cleanup(func() {
		c.Process.Kill()
		<-ended // before the folder is deleted
	})
	id, err := proc.Identify(c.Process.Pid)
	if err != nil {
		p.t.Fatal(err)
	}
	a := p.i.acc
	b, err := json.Marshal(process{ID: id, Options: a.Options, Reach: p.i.reach(), Port443: port443First(a.ControlURL, a.Options)})
	if err == nil {
		err = account.WriteFile(p.i.pidFile(), b)
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return id
}

func (p *portsTest) runs(id proc.ID) bool {
	p.t.Helper()
	alive, err := id.Alive()
	if err != nil {
		p.t.Fatal(err)
	}
	return alive
}

// follow starts the instance, which finds the child.
func (p *portsTest) follow(id proc.ID) {
	p.t.Helper()
	if err := p.i.Start(func() error { return nil }); err != nil {
		p.t.Fatal(err)
	}
	until(p.t, p.i, "the child", func(v protocol.Account) bool { return v.PID == id.PID })
}

// A stopped account gets its ports without a start, and refused ones change
// nothing.
func TestSetPortsOfStopped(t *testing.T) {
	p := newPortsTest(t, account.Settings{})
	old, want := p.i.acc.Ports(), account.Ports{Socks: p.fixed[0], HTTP: p.fixed[1]}

	if err := p.set(p.other.SocksPort, want.HTTP); err == nil || !strings.Contains(err.Error(), `"two"`) || p.saves != 0 {
		t.Errorf("another account's port: %v, saved %d times", err, p.saves)
	}
	if err := p.set(old.Socks, old.HTTP); err != nil || p.saves != 0 {
		t.Errorf("the same ports: %v, saved %d times", err, p.saves)
	}
	p.failed = errors.New("no space left on device")
	if err := p.set(want.Socks, want.HTTP); !errors.Is(err, p.failed) || p.saves != 1 {
		t.Errorf("a full disk: %v, saved %d times", err, p.saves)
	}
	p.wantPorts("after three that did nothing", old)
	if _, other := p.i.cfg.otherPorts.Load(p.i.acc.ID); other {
		t.Error("the account's proxies can never be opened again")
	}

	p.failed = nil
	if err := p.set(want.Socks, want.HTTP); err != nil {
		t.Fatal(err)
	}
	p.wantPorts("after the change", want)
	if v := p.i.View(); v.Process != protocol.ProcessStopped || p.i.done != nil {
		t.Errorf("a stopped account was started: %+v", v)
	}
	for _, id := range []string{p.i.acc.ID, p.other.ID} {
		p.wantClosed("after the change", id, true, old.Socks, old.HTTP, want.Socks, want.HTTP)
	}

	p.i.Leave()
	if err := p.set(old.Socks, old.HTTP); !errors.Is(err, ErrState) {
		t.Errorf("while the layer ends: %v", err)
	}
}

// If it is not certain which tailscaled runs, nothing is recorded or ended.
func TestSetPortsWithoutARecord(t *testing.T) {
	_, i := fake(t) // its LocalAPI answers, and there is no record
	i.acc.SocksPort, i.acc.HTTPPort = 41005, 41006
	chosen, recorded := 0, false
	err := i.SetPorts(func() (account.Ports, error) {
		chosen++
		return account.Ports{Socks: 41007, HTTP: 41008}, nil
	}, func(account.Ports) error {
		recorded = true
		return nil
	})
	if !errors.Is(err, ErrState) || !strings.Contains(err.Error(), "--socket=") || chosen != 1 || recorded {
		t.Errorf("%v, chosen %d times, recorded: %v", err, chosen, recorded)
	}
	if (i.acc.Ports() != account.Ports{Socks: 41005, HTTP: 41006}) {
		t.Errorf("the ports are %+v", i.acc.Ports())
	}
	if _, other := i.cfg.otherPorts.Load(i.acc.ID); other {
		t.Error("an account that did not change is taken for one that did")
	}
}

// The old daemon ends only after every policy has been in force for a while,
// and it was recorded before that. Its own policy never opens a port while it
// may have another proxy there.
func TestSetPortsOrder(t *testing.T) {
	p := newPortsTest(t, account.Settings{OpenSocks: true}) // HTTP stays closed
	id := p.child()
	if err := p.i.cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	old := p.i.acc.Ports()
	p.wantClosed("CONTROL, at first", p.i.acc.ID, false, old.Socks)
	p.follow(id)

	// They change places. The old daemon's HTTP proxy is at the new SOCKS5
	// port, which its tailnet may reach by the settings.
	want := account.Ports{Socks: old.HTTP, HTTP: old.Socks}
	type ended struct {
		at     time.Time
		policy string
	}
	end := make(chan ended, 1)
	go func() {
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
			alive, err := id.Alive()
			b, _ := os.ReadFile(p.i.cfg.reachFile(p.i.acc.ID)) // after Alive
			if err == nil && !alive {
				end <- ended{time.Now(), ""}
				return
			}
			if err == nil && !strings.Contains(string(b), "close tcp "+strconv.Itoa(old.HTTP)+"\n") && len(b) > 0 {
				if alive, err := id.Alive(); err == nil && alive {
					end <- ended{time.Now(), string(b)}
					return
				}
			}
		}
		end <- ended{policy: "the old daemon never ended"}
	}()
	began := time.Now()
	if err := p.set(want.Socks, want.HTTP); err != nil {
		t.Fatal(err)
	}
	e := <-end
	if e.policy != "" {
		t.Errorf("the tailnet could reach the old daemon's closed proxy:\n%s", e.policy)
	}
	if took := e.at.Sub(began); took < time.Second {
		t.Errorf("the old daemon was ended after %v, before the others followed their policies", took)
	}
	p.wantPorts("after the change", want)
	if p.saves != 1 {
		t.Errorf("recorded %d times", p.saves)
	}
	// The start is tried as always. There is no program, so it cannot work,
	// but its policy is ready: SOCKS5 is open at its new port.
	until(t, p.i, "the start", func(v protocol.Account) bool { return v.Process == protocol.ProcessWaiting })
	p.wantClosed("with the new daemon", p.i.acc.ID, false, want.Socks)
	p.wantClosed("with the new daemon", p.i.acc.ID, true, want.HTTP)
	p.wantClosed("with the new daemon", p.other.ID, true, want.Socks, want.HTTP)
}

// A record that fails lets the daemon go on as before.
func TestSetPortsNotRecorded(t *testing.T) {
	p := newPortsTest(t, account.Settings{OpenSocks: true})
	id, old := p.child(), p.i.acc.Ports()
	p.follow(id)
	p.failed = errors.New("no space left on device")
	if err := p.set(p.fixed[0], p.fixed[1]); !errors.Is(err, p.failed) {
		t.Errorf("got %v", err)
	}
	until(t, p.i, "found again", func(v protocol.Account) bool { return v.PID == id.PID })
	p.wantPorts("after the error", old)
	if !p.runs(id) {
		t.Error("the daemon was ended")
	}
	p.wantClosed("after the error", p.i.acc.ID, false, old.Socks)
	p.wantClosed("after the error", p.i.acc.ID, true, old.HTTP)
}

// If it cannot start with the new ports, it says why, has no daemon, keeps
// the new ports and tries nothing by itself. Then the user can change them.
func TestSetPortsDoesNotStart(t *testing.T) {
	p := newPortsTest(t, account.Settings{})
	id := p.child()
	p.follow(id)
	failed := func(when string, err error, want account.Ports, texts ...string) {
		t.Helper()
		for _, text := range append(texts, "the new ports are saved") {
			if err == nil || !strings.Contains(err.Error(), text) || !strings.Contains(p.i.View().Problem, text) {
				t.Errorf("%s: no %q in %v or in %q", when, text, err, p.i.View().Problem)
			}
		}
		p.wantPorts(when, want)
		time.Sleep(1500 * time.Millisecond) // longer than run's first pause
		if v := p.i.View(); v.Process != protocol.ProcessFailed || v.PID != 0 || p.runs(id) {
			t.Errorf("%s: the account is %+v, the old daemon runs: %v", when, v, p.runs(id))
		}
	}

	// A policy of another account cannot be confirmed.
	block := filepath.Join(p.i.cfg.reachFile(p.other.ID), "x")
	if err := errors.Join(os.RemoveAll(filepath.Dir(block)), os.MkdirAll(block, 0o700)); err != nil {
		t.Fatal(err)
	}
	first := account.Ports{Socks: p.fixed[0], HTTP: p.fixed[1]}
	failed("a policy", p.set(first.Socks, first.HTTP), first, "closed to the tailnet", reachName)
	if err := os.RemoveAll(filepath.Dir(block)); err != nil {
		t.Fatal(err)
	}

	// Somebody takes the port after the check.
	ln, err := net.Listen("tcp", addr(p.fixed[2]))
	if err != nil {
		t.Skipf("NOT CHECKED: port %d is not free any more: %v", p.fixed[2], err)
	}
	second := account.Ports{Socks: first.Socks, HTTP: p.fixed[2]}
	failed("a busy port", p.set(second.Socks, second.HTTP), second, strconv.Itoa(second.HTTP), "in use")
	if saved := p.closed(); !slices.ContainsFunc(saved, func(c account.ClosedPort) bool { return c.Port == first.HTTP }) {
		t.Errorf("the ports of the change that failed are not closed: %+v", saved)
	}
	ln.Close()

	// Back again, by the user, is also a start.
	if err := p.set(first.Socks, first.HTTP); err != nil {
		t.Fatal(err)
	}
	p.wantPorts("back again", first)
	until(t, p.i, "the start", func(v protocol.Account) bool { return v.Process == protocol.ProcessWaiting })
}

// A refused change never starts an account that has given up.
func TestSetPortsRefusedAfterGivingUp(t *testing.T) {
	p := newPortsTest(t, account.Settings{})
	p.i.op.Lock()
	p.i.giveUpLocked(errors.New("the reason"))
	p.i.op.Unlock()
	p.failed = errors.New("no space left on device")
	if err := p.set(p.fixed[0], p.fixed[1]); !errors.Is(err, p.failed) {
		t.Errorf("got %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if v := p.i.View(); v.Process != protocol.ProcessFailed || v.Problem != "the reason" {
		t.Errorf("the account is %+v", v)
	}
}

// The layer crashed after it had recorded the ports. The next one knows from
// process.json that the daemon may have another proxy at a port that is open,
// also if that file cannot be read.
func TestOtherPortsOfTheNextLayer(t *testing.T) {
	p := newPortsTest(t, account.Settings{OpenSocks: true, OpenHTTP: true})
	p.child()
	old := p.i.acc.Ports()
	next := func() *Instance {
		t.Helper()
		cfg := p.config(p.i.cfg.Root)
		t.Cleanup(cfg.Close)
		i, err := New(cfg, p.list()[0])
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(i.Leave)
		if err := cfg.UpdateReach(); err != nil {
			t.Fatal(err)
		}
		return i
	}
	next()
	p.wantClosed("CONTROL, the same ports", p.i.acc.ID, false, old.Socks, old.HTTP)

	if err := p.store.SetPorts(p.i.acc.ID, account.Ports{Socks: old.HTTP, HTTP: old.Socks}, nil); err != nil {
		t.Fatal(err)
	}
	i := next()
	p.wantClosed("other ports", p.i.acc.ID, true, old.Socks, old.HTTP)
	// While something has one of the ports, it may be that daemon.
	ln, err := net.Listen("tcp", addr(old.HTTP))
	if err != nil {
		t.Skipf("NOT CHECKED: port %d is not free any more: %v", old.HTTP, err)
	}
	if err := i.noOtherPorts(); err == nil || !strings.Contains(err.Error(), strconv.Itoa(old.HTTP)) {
		t.Errorf("with a port in use: %v", err)
	}
	ln.Close()
	if err := i.cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	p.wantClosed("a port was in use", p.i.acc.ID, true, old.Socks, old.HTTP)
	if err := errors.Join(i.noOtherPorts(), i.cfg.UpdateReach()); err != nil {
		t.Fatal(err)
	}
	p.wantClosed("before the new daemon", p.i.acc.ID, false, old.Socks, old.HTTP)

	if err := account.WriteFile(i.pidFile(), []byte("{")); err != nil {
		t.Fatal(err)
	}
	i = next()
	p.wantClosed("a broken record", p.i.acc.ID, true, old.Socks, old.HTTP)
	i.samePorts() // it was repaired, and the daemon was found
	p.wantClosed("a found daemon", p.i.acc.ID, false, old.Socks, old.HTTP)
}

// What was left by a daemon that nobody knows may be in use as long as
// something listens on one of the account's old ports.
func TestRelaysWithOldPorts(t *testing.T) {
	p := newPortsTest(t, account.Settings{})
	if err := p.i.cleanRelays(); err != nil { // makes the folder
		t.Fatal(err)
	}
	relay, old := p.i.cfg.relaysPrefix(p.i.acc.ID)+"5000", p.i.acc.Ports()
	if err := errors.Join(os.WriteFile(relay, nil, 0o600), p.set(p.fixed[0], p.fixed[1])); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", addr(old.Socks))
	if err != nil {
		t.Skipf("NOT CHECKED: port %d is not free any more: %v", old.Socks, err)
	}
	err = p.i.cleanRelays()
	ln.Close()
	if _, serr := os.Stat(relay); err != nil || serr != nil {
		t.Errorf("an old port is in use: %v, the relay: %v", err, serr)
	}
	if err := p.i.cleanRelays(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(relay); !os.IsNotExist(err) {
		t.Errorf("CONTROL, nothing is in use: the relay is still there: %v", err)
	}
}

// The environment of the layer may still name a port that was ours when the
// layer began. No daemon may use whatever is there now as its proxy.
func TestOldPortsInTheEnvironment(t *testing.T) {
	p := newPortsTest(t, account.Settings{})
	old := p.i.acc.Ports()
	if err := errors.Join(p.set(p.fixed[0], p.fixed[1]), p.set(p.fixed[2], p.fixed[1])); err != nil {
		t.Fatal(err)
	}
	// Also after the port was given up.
	if err := errors.Join(p.store.GiveUp([]int{old.Socks, old.HTTP, p.fixed[0]}), p.i.cfg.UpdateReach()); err != nil {
		t.Fatal(err)
	}
	foreign := "HTTP_PROXY=http://127.0.0.1:" + strconv.Itoa(p.fixed[3])
	env := []string{foreign, "http_proxy=" + addr(old.HTTP), "ALL_PROXY=socks5://" + addr(p.fixed[0]), "all_proxy=socks5://" + addr(p.fixed[2])}
	rest, ignored := withoutOwn(slices.Clone(env), p.i.cfg.proxyPorts())
	if !slices.Equal(rest, []string{foreign}) || len(ignored) != 3 {
		t.Errorf("left %q, ignored %q", rest, ignored)
	}
}

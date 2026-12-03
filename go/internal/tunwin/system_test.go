package tunwin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/bropines/tailsocks-desktop/go/internal/wfpblock"
)

// computer is a Windows with a firewall. calls has what was done to it.
type computer struct {
	mu    sync.Mutex
	calls []string
	read  func(string) (Security, error)

	pid      int
	alive    map[int]bool
	deaf     bool          // tailscaled does not end when it is asked to
	endsIn   time.Duration // how long it takes to end
	launched []Command

	daemons  []Daemon
	adapters []Adapter
	official bool
	luid     uint64
	env      []string

	launchErr, identifyErr, aliveErr, killErr, luidErr, listErr error
	cleanupOut                                                  string
	cleanupErr                                                  error

	// the firewall
	blocked    bool
	damaged    bool // another program removed a part of the block
	tunnel     uint64
	installErr error
	removeErr  error
	tunnelErr  error
	stateErr   error
	warning    string
	// the tunnel's filters that another program removed
	tunnelGone, forwardGone []string
}

func newComputer() *computer {
	return &computer{read: disk(nil), alive: map[int]bool{}, endsIn: 2 * time.Second,
		env: []string{`ProgramData=C:\ProgramData`, "TS_DEBUG_FAKE=1", "ts_exit_guard=0", "Port=1", `SystemRoot=C:\Windows`}}
}

func (c *computer) did(format string, a ...any) { c.calls = append(c.calls, fmt.Sprintf(format, a...)) }

func (c *computer) took() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := strings.Join(c.calls, ", ")
	c.calls = nil
	return s
}

func (c *computer) change(f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f()
}

func (c *computer) Security(path string) (Security, error) { return c.read(path) }
func (c *computer) Environ() []string                      { return c.env }

type stdin struct {
	c   *computer
	pid int
}

func (s stdin) Close() error {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	if !s.c.alive[s.pid] {
		return nil
	}
	s.c.did("ask %d", s.pid)
	if !s.c.deaf {
		go func() {
			time.Sleep(s.c.endsIn)
			s.c.change(func() { delete(s.c.alive, s.pid) })
		}()
	}
	return nil
}

func (c *computer) Launch(cmd Command) (int, io.Closer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.launchErr != nil {
		return 0, nil, c.launchErr
	}
	c.pid++
	c.alive[c.pid] = true
	c.launched = append(c.launched, cmd)
	c.did("launch %d", c.pid)
	return c.pid, stdin{c, c.pid}, nil
}

func (c *computer) Run(_ context.Context, cmd Command) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.did("run %s", strings.Join(cmd.Args, " "))
	c.launched = append(c.launched, cmd)
	return []byte(c.cleanupOut), c.cleanupErr
}

func (c *computer) Identify(pid int) (proc.ID, error) {
	return proc.ID{PID: pid, Started: "t"}, c.identifyErr
}

func (c *computer) Alive(id proc.ID) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.alive[id.PID], c.aliveErr
}

func (c *computer) Kill(id proc.ID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.did("kill %d", id.PID)
	if c.killErr == nil {
		delete(c.alive, id.PID)
	}
	return c.killErr
}

func (c *computer) Daemons() ([]Daemon, error)   { return c.daemons, c.listErr }
func (c *computer) Adapters() ([]Adapter, error) { return c.adapters, c.listErr }
func (c *computer) ServiceRuns(name string) (bool, error) {
	return c.official && name == "Tailscale", c.listErr
}

func (c *computer) TunnelLUID() (uint64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.luid, c.luid != 0, c.luidErr
}

func (c *computer) Install() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.installErr != nil {
		return c.installErr
	}
	c.did("install")
	c.blocked, c.damaged = true, false
	return nil
}

func (c *computer) Remove() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.did("remove")
	if c.removeErr != nil {
		return c.removeErr
	}
	c.blocked, c.tunnel = false, 0
	return nil
}

func (c *computer) SetTunnel(luid uint64) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.blocked {
		panic("the tunnel was set without the block")
	}
	if c.tunnelErr != nil {
		return "", c.tunnelErr
	}
	c.did("tunnel %d", luid)
	c.tunnel, c.tunnelGone, c.forwardGone = luid, nil, nil
	return c.warning, nil
}

func (c *computer) State() (s wfpblock.State, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.blocked && !c.damaged {
		s.Present = 1
	} else if c.blocked {
		s.Present, s.Missing = 1, []string{"a filter"}
	} else {
		s.Missing = []string{"everything"}
	}
	s.TunnelMissing, s.ForwardMissing = c.tunnelGone, c.forwardGone
	s.Tunnel = c.tunnel != 0 && len(c.tunnelGone) == 0
	return s, c.stateErr
}

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) logf(format string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, a...))
}

func (l *logs) took() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := strings.Join(l.lines, "\n")
	l.lines = nil
	return s
}

func newSystem(t *testing.T) (*System, *computer, *logs) {
	c, l := newComputer(), &logs{}
	return NewSystem(exe, t.TempDir(), c, c, l.logf), c, l
}

func want(t *testing.T, c *computer, calls string) {
	t.Helper()
	synctest.Wait()
	if got := c.took(); got != calls {
		t.Fatalf("calls: %s\nwant:  %s", got, calls)
	}
}

func TestStart(t *testing.T) {
	s, c, _ := newSystem(t)
	p, err := s.Start(sidAnn, true, false)
	if err != nil || p.PID != 1 || p.Started != "t" {
		t.Fatalf("%+v, %v", p, err)
	}
	cmd := c.launched[0]
	if cmd.Path != exe || !slices.Equal(cmd.Args, []string{"/subproc", "none"}) || !strings.HasSuffix(cmd.Log, "tailscaled.log") {
		t.Errorf("command %+v", cmd)
	}
	// The service's own TS_ settings and port do not reach tailscaled, and
	// only the owner may use its LocalAPI.
	wantEnv := []string{`ProgramData=C:\ProgramData`, `SystemRoot=C:\Windows`, "TS_NO_LOGS_NO_SUPPORT=true", "PORT=41642", "TS_LOCALAPI_OWNER=" + sidAnn,
		"TS_DISABLE_SSH_SERVER=1", "TS_EXIT_GUARD=1", "TS_EXIT_GATE=" + AdminPipe}
	if !slices.Equal(cmd.Env, wantEnv) {
		t.Errorf("env %q\nwant %q", cmd.Env, wantEnv)
	}
	if _, err := s.Start(sidBen, false, false); err != nil || slices.Contains(c.launched[1].Env, "TS_EXIT_GUARD=1") {
		t.Errorf("without the kill switch: %v, env %q", err, c.launched[1].Env)
	}
	c.took()

	for name, breakIt := range map[string]func(){
		"a SID that is no user's":         func() {},
		"a program that users can change": func() { c.read = disk(map[string]Security{`C:\Program Files\TailSocks`: userMade}) },
		"a program that is gone":          func() { c.read = disk(map[string]Security{exe: {}}) },
		"Windows cannot start it":         func() { c.launchErr = errors.New("no") },
	} {
		owner := sidAnn
		if name == "a SID that is no user's" {
			owner = sidSystem
		}
		breakIt()
		if _, err := s.Start(owner, true, false); err == nil || !tunservice.IsNotStarted(err) {
			t.Errorf("%s: %v, which does not say that it was not started", name, err)
		}
		if calls := c.took(); calls != "" {
			t.Errorf("%s: %s", name, calls)
		}
		c.read, c.launchErr = disk(nil), nil
	}
	// It ended before its start time could be read: nothing must stay.
	c.identifyErr = proc.ErrGone
	if _, err := s.Start(sidAnn, true, false); err == nil || tunservice.IsNotStarted(err) {
		t.Errorf("err = %v, but it may have run", err)
	}
	if calls := c.took(); calls != "launch 3, ask 3" {
		t.Errorf("calls: %s", calls)
	}
}

// Step 3 of the VM test kit (not published) in a folder that users can change: the reason
// is the first thing that is said until the end, and traces of a tailscaled
// that never ran are not mentioned. Nothing is ever started.
func TestUnsafeProgramWithTheService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, l := newSystem(t)
		c.read = disk(map[string]Security{`C:\Program Files\TailSocks`: userMade})
		const why = `tailscaled.exe must be in a folder that only administrators can change: C:\Program Files\TailSocks: its owner is ` + sidAnn
		svc, err := tunservice.Open(t.TempDir(), s, l.logf)
		if err != nil {
			t.Fatal(err)
		}
		ann := tunservice.Peer{ID: sidAnn}
		for _, err := range []error{svc.Take(tunservice.Peer{ID: sidBen, Admin: true}, sidAnn), svc.On(ann)} {
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, wait := range []time.Duration{0, time.Second, time.Hour} {
			time.Sleep(wait)
			synctest.Wait()
			st := svc.Status()
			if problem, failed := strings.CutPrefix(st.Problem, "gave up after 6 attempts: "); !strings.HasPrefix(problem, why) || failed != (wait == time.Hour) {
				t.Errorf("after %v: %s %q", wait, st.State, st.Problem)
			}
		}
		if err := svc.Close(); err == nil || !strings.Contains(err.Error(), "tailscaled was not started, so it left nothing in the system to clean up: "+why) {
			t.Errorf("Close: %v", err)
		}
		// The states name the reason three times; the cleanup's own lines are
		// left out of that count.
		log := l.took()
		states := strings.Join(slices.DeleteFunc(strings.Split(log, "\n"), func(line string) bool {
			return strings.HasPrefix(line, "cleanup: ")
		}), "\n")
		if strings.Contains(log, "the cleanup failed") || strings.Contains(log, "may remain") || strings.Count(states, why) != 3 {
			t.Errorf("the log:\n%s", log)
		}
		if c.launched != nil {
			t.Errorf("started %+v", c.launched)
		}
	})
}

func TestStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, l := newSystem(t)
		p, err := s.Start(sidAnn, false, false)
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		if err := s.Stop(p); err != nil {
			t.Fatal(err)
		}
		// It was asked, it ended by itself, and nothing ended it by force.
		want(t, c, "launch 1, ask 1")
		if took := time.Since(began); took < c.endsIn || took > c.endsIn+time.Second {
			t.Errorf("Stop took %v", took)
		}
		if err := s.Stop(p); err != nil { // it has ended already
			t.Fatal(err)
		}
		want(t, c, "")

		// It does not listen: force comes only after the whole wait.
		c.deaf = true
		p, _ = s.Start(sidAnn, false, false)
		began = time.Now()
		if err := s.Stop(p); err != nil {
			t.Fatal(err)
		}
		want(t, c, "launch 2, ask 2, kill 2")
		if took := time.Since(began); took < stopGrace {
			t.Errorf("it was ended by force after %v", took)
		}
		if log := l.took(); !strings.Contains(log, "Ending it by force") || !strings.Contains(log, "DNS rules") {
			t.Errorf("log: %s", log)
		}

		// Even force does not end it.
		c.killErr = errors.New("access is denied")
		p, _ = s.Start(sidAnn, false, false)
		if err := s.Stop(p); err == nil || !strings.Contains(err.Error(), "access is denied") {
			t.Fatalf("err = %v", err)
		}
		c.killErr = nil
		c.took()

		// It is not known whether it runs: nothing is done to it.
		c.aliveErr = errors.New("unknown")
		if err := s.Stop(p); err == nil {
			t.Fatal("no error")
		}
		want(t, c, "")
		c.aliveErr = nil

		// One that an earlier service started: its input closed with that
		// service, so it is ending. It is waited for, not asked again.
		c.change(func() { c.alive[40] = true })
		go func() {
			time.Sleep(3 * time.Second)
			c.change(func() { delete(c.alive, 40) })
		}()
		if err := s.Stop(tunservice.Process{ID: proc.ID{PID: 40, Started: "t"}}); err != nil {
			t.Fatal(err)
		}
		want(t, c, "")
	})
}

func TestUnsafeProgram(t *testing.T) {
	s, c, _ := newSystem(t)
	c.read = disk(map[string]Security{exe: userMade})
	for name, f := range map[string]func() error{"Block": func() error { return s.Block(false) }, "Cleanup": s.Cleanup} {
		if err := f(); err == nil || !strings.Contains(err.Error(), "only administrators can change") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// Getting out of the block never depends on the program.
	if err := s.Unblock(); err != nil {
		t.Fatal(err)
	}
	if calls := c.took(); calls != "remove" {
		t.Errorf("calls: %s", calls)
	}
}

func TestCleanup(t *testing.T) {
	s, c, _ := newSystem(t)
	if err := s.Cleanup(); err != nil {
		t.Fatal(err)
	}
	cmd := c.launched[0]
	if cmd.Path != exe || !slices.Equal(cmd.Args, []string{"--cleanup"}) || slices.Contains(cmd.Env, "TS_DEBUG_FAKE=1") {
		t.Errorf("command %+v", cmd)
	}
	c.cleanupOut, c.cleanupErr = "starting\r\ncleanup: the rule is locked\r\n", errors.New("exit status 1")
	if err := s.Cleanup(); err == nil || !strings.Contains(err.Error(), "the rule is locked") || strings.Contains(err.Error(), "starting") {
		t.Errorf("err = %v", err)
	}
}

func TestOthers(t *testing.T) {
	const official = `C:\Program Files\Tailscale\tailscaled.exe`
	leftover := []string{"tunservice.ErrLeftover"}
	for _, c := range []struct {
		name string
		set  func(*computer)
		want []string
	}{
		{"nothing", func(*computer) {}, nil},
		{"our own tailscaled", func(c *computer) { c.daemons = []Daemon{{7, exe, `"` + exe + `" /subproc none`}} }, nil},
		{"our tunnel", func(c *computer) { c.adapters = []Adapter{{"TailSocks", "TailSocks Tunnel"}, {"Ethernet", "Intel"}} }, nil},
		// Certainly our own program: not another client, the service waits.
		{"a tailscaled of ours that nobody knows", func(c *computer) { c.daemons = []Daemon{{8, exe, `"` + exe + `" /subproc none`}} }, leftover},
		{"the same, written differently", func(c *computer) {
			c.daemons = []Daemon{{8, strings.ToUpper(exe), `/subproc none`}}
		}, leftover},
		{"ours and the official client's service", func(c *computer) {
			c.daemons = []Daemon{{8, exe, `/subproc none`}}
			c.official = true
		}, []string{exe + " (PID 8)", "the service Tailscale"}},
		{"a copy of our program in another folder", func(c *computer) {
			c.daemons = []Daemon{{8, `C:\Users\ann\tailscaled.exe`, `/subproc none`}}
		}, []string{`C:\Users\ann\tailscaled.exe (PID 8)`}},
		{"the official client", func(c *computer) {
			c.daemons = []Daemon{{9, official, ""}}
			c.adapters = []Adapter{{"Tailscale", "Tailscale Tunnel"}}
			c.official = true
		}, []string{official + " (PID 9)", `the network adapter "Tailscale"`, "the service Tailscale"}},
		{"its adapter under another name", func(c *computer) { c.adapters = []Adapter{{"VPN 2", "Tailscale Tunnel #2"}} }, []string{`the network adapter "VPN 2"`}},
		// What our own tailscaled starts while an exit node is used.
		{"our tailscaled and its firewall helper", func(c *computer) {
			c.daemons = []Daemon{{7, exe, `"` + exe + `" /subproc none`}, {8, exe, `"` + exe + `" /firewall {41D98D7B-C65F-455C-A362-07D09FCE08FC}`}}
		}, nil},
		{"not the helper", func(c *computer) { c.daemons = []Daemon{{8, exe, `"` + exe + `" /firewall`}} }, leftover},
		// A proxy account that an administrator started with the rights on.
		{"userspace", func(c *computer) {
			c.daemons = []Daemon{{9, exe, `"C:\x y\tailscaled.exe" --tun=userspace-networking --socket=x`}, {10, exe, `tailscaled.exe -tun userspace-networking`}}
		}, nil},
		{"a command line that could not be read", func(c *computer) { c.daemons = []Daemon{{9, exe, ""}} }, leftover},
		{"a program whose path could not be read", func(c *computer) { c.daemons = []Daemon{{9, "", ""}} }, []string{" (PID 9)"}},
	} {
		s, pc, _ := newSystem(t)
		c.set(pc)
		got, err := s.Others(7)
		if len(c.want) == 1 && c.want[0] == leftover[0] {
			if !errors.Is(err, tunservice.ErrLeftover) || got != nil {
				t.Errorf("%s: %q, %v; want ErrLeftover", c.name, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	s, c, _ := newSystem(t)
	c.listErr = errors.New("access is denied")
	if _, err := s.Others(0); err == nil {
		t.Error("an unknown answer was taken for none")
	}
}

// What Reset may end: only the very program that Start runs, with TUN.
func TestLeftovers(t *testing.T) {
	s, c, _ := newSystem(t)
	c.daemons = []Daemon{
		{8, exe, `"` + exe + `" /subproc none`},
		{9, strings.ToUpper(exe), ""}, // its command line could not be read
		{10, `C:\Users\ann\tailscaled.exe`, `/subproc none`},
		{11, exe, `tailscaled.exe --tun=userspace-networking`}, // a proxy account
		{12, "", `/subproc none`},
		{13, `C:\Program Files\Tailscale\tailscaled.exe`, ""},
	}
	left, err := s.Leftovers()
	if err != nil || len(left) != 2 || left[0].PID != 8 || left[1].PID != 9 || left[0].Started == "" {
		t.Errorf("leftovers: %+v, %v; want processes 8 and 9", left, err)
	}
	c.listErr = errors.New("access is denied")
	if left, err := s.Leftovers(); err == nil {
		t.Errorf("an unknown answer was taken for %+v", left)
	}
	c.listErr, c.identifyErr = nil, errors.New("access is denied")
	if left, err := s.Leftovers(); err == nil {
		t.Errorf("a process without a start time was named: %+v", left)
	}
	// A folder that a user can change proves nothing about the program in it.
	s, c, _ = newSystem(t)
	c.daemons = []Daemon{{8, exe, `/subproc none`}}
	c.read = disk(map[string]Security{exe: userMade})
	if left, err := s.Leftovers(); err == nil {
		t.Errorf("a program that a user can replace counts as ours: %+v", left)
	}
}

func TestBlockFollowsTheTunnel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, l := newSystem(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.Watch(ctx)

		// Nothing is watched or repaired before the first Block.
		time.Sleep(time.Minute)
		want(t, c, "")
		if err := s.Block(false); err != nil {
			t.Fatal(err)
		}
		// A tunnel that an earlier service left open is closed at once.
		want(t, c, "install, tunnel 0")

		p, err := s.Start(sidAnn, true, false)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Second) // the adapter is not there yet
		want(t, c, "launch 1")
		c.change(func() { c.luid = 7 })
		time.Sleep(watchEvery)
		want(t, c, "tunnel 7")
		time.Sleep(time.Minute)
		want(t, c, "")

		// It crashes: the number must not stay open for another adapter.
		c.change(func() { delete(c.alive, p.PID) })
		time.Sleep(watchEvery)
		want(t, c, "tunnel 0")

		// The next one gets another number.
		p, _ = s.Start(sidAnn, true, false)
		c.change(func() { c.luid = 9 })
		time.Sleep(watchEvery)
		want(t, c, "launch 2, tunnel 9")

		// The number cannot be read, or Windows refuses: nothing changes,
		// it is said once and tried again.
		c.change(func() { c.luid, c.luidErr = 11, errors.New("no answer") })
		time.Sleep(5 * time.Second)
		want(t, c, "")
		if log := l.took(); strings.Count(log, "the tunnel's adapter: no answer") != 1 {
			t.Errorf("log: %s", log)
		}
		c.change(func() { c.luidErr, c.tunnelErr = nil, errors.New("refused") })
		time.Sleep(5 * time.Second)
		c.change(func() { c.tunnelErr = nil })
		time.Sleep(watchEvery)
		want(t, c, "tunnel 11")
		if log := l.took(); !strings.Contains(log, "refused") || !strings.Contains(log, "the kill switch: works again") {
			t.Errorf("log: %s", log)
		}

		// A clean stop closes it at once, not a second later.
		if err := s.Stop(p); err != nil {
			t.Fatal(err)
		}
		if got := c.took(); got != "ask 2, tunnel 0" {
			t.Fatalf("calls: %s", got)
		}

		// Unblock ends all of it.
		p, _ = s.Start(sidAnn, true, false)
		time.Sleep(watchEvery)
		want(t, c, "launch 3, tunnel 11")
		if err := s.Unblock(); err != nil {
			t.Fatal(err)
		}
		c.change(func() { c.luid = 12 })
		time.Sleep(time.Minute)
		want(t, c, "remove")
		_ = p
	})
}

// Blocking says what is in Windows, not what was done last. tunservice asks
// it, repairs with Block and tells the user: TestWithTheService.
func TestBlocking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, _ := newSystem(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.Watch(ctx)
		is := func(want bool) {
			t.Helper()
			if on, lan, err := s.Blocking(); err != nil || on != want || lan {
				t.Fatalf("Blocking: %v, %v, %v; want %v", on, lan, err, want)
			}
		}
		is(false)
		// The local network is never open here, whatever is asked for.
		if err := s.Block(true); err != nil {
			t.Fatal(err)
		}
		want(t, c, "install, tunnel 0")
		is(true)

		// Another program deletes filters of ours, while TUN is down. Watch
		// alone does not hide that by repairing it.
		c.change(func() { c.damaged = true })
		time.Sleep(time.Minute)
		want(t, c, "")
		is(false)
		if err := s.Block(false); err != nil {
			t.Fatal(err)
		}
		want(t, c, "install, tunnel 0")
		is(true)

		// It cannot be checked: that is not "off".
		c.change(func() { c.stateErr = errors.New("no answer") })
		if _, _, err := s.Blocking(); err == nil {
			t.Error("an unknown state was taken for a known one")
		}
		c.change(func() { c.stateErr = nil })

		// After Unblock nothing brings it back, also if that failed.
		c.change(func() { c.removeErr = errors.New("half") })
		if err := s.Unblock(); err == nil {
			t.Fatal("no error")
		}
		c.change(func() { c.damaged = true })
		time.Sleep(time.Minute)
		want(t, c, "remove")

		// The block cannot be set up at all.
		c.change(func() { c.installErr = errors.New("no") })
		if err := s.Block(false); err == nil {
			t.Fatal("no error")
		}
		time.Sleep(time.Minute)
		want(t, c, "")
	})
}

// A client shows these before TUN is turned on.
func TestBlockLimits(t *testing.T) {
	s, _, _ := newSystem(t)
	var limited tunservice.Limited = s
	limits := limited.BlockLimits()
	for _, code := range []string{"lan_closed", "noticed_late", "tailscaled_without_route", "control_by_name", "dns_ports_closed"} {
		if !slices.Contains(limits, code) {
			t.Errorf("%s is missing: %q", code, limits)
		}
	}
	if sorted := slices.Sorted(slices.Values(limits)); len(slices.Compact(sorted)) != len(limits) {
		t.Errorf("a limit is there twice: %q", limits)
	}
}

// The shared service on this system: the block is there before tailscaled
// starts, a stop of the service keeps it, and "off" takes it away.
func TestWithTheService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, _ := newSystem(t)
		c.luid = 7
		// tailscaled as the service's pipe sees it: the system, and the
		// process that the service started.
		tailscaled := func() tunservice.Peer {
			c.mu.Lock()
			defer c.mu.Unlock()
			return tunservice.Peer{ID: "S-1-5-18", Admin: true, PID: c.pid}
		}
		dir := t.TempDir()
		ann, admin := tunservice.Peer{ID: sidAnn}, tunservice.Peer{ID: sidBen, Admin: true}
		svc, err := tunservice.Open(dir, s, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		want(t, c, "remove")
		if err := svc.Take(admin, "S-1-5-18"); err == nil {
			t.Fatal("the system became the owner")
		}
		for _, err := range []error{svc.Take(admin, sidAnn), svc.Settings(ann, ptr(true), nil), svc.On(ann)} {
			if err != nil {
				t.Fatal(err)
			}
		}
		want(t, c, "install, tunnel 0, launch 1, tunnel 7")
		if st := svc.Status(); st.State != tunservice.StateRunning || st.Block != tunservice.BlockOn {
			t.Fatalf("status %+v", st)
		}
		if env := c.launched[0].Env; !slices.Contains(env, "TS_LOCALAPI_OWNER="+sidAnn) || !slices.Contains(env, "TS_EXIT_GUARD=1") {
			t.Errorf("env %q", env)
		}
		if env := c.launched[0].Env; !slices.Contains(env, "TS_EXIT_GATE="+AdminPipe) {
			t.Errorf("tailscaled cannot ask before it uses an exit node: env %q", env)
		}
		// Without an exit node there is nothing to protect: tailscaled's
		// own word takes the block away. Before it may use one, all of the
		// block is back.
		if err := svc.ExitNode(tunservice.Peer{ID: sidBen, Admin: true, PID: tailscaled().PID + 1}, false, false); err == nil {
			t.Fatal("an administrator's program spoke for tailscaled")
		}
		if err := svc.ExitNode(tailscaled(), false, false); err != nil {
			t.Fatal(err)
		}
		want(t, c, "remove")
		if err := svc.ExitNode(tailscaled(), true, false); err != nil {
			t.Fatal(err)
		}
		want(t, c, "install, tunnel 7")
		// Another program deletes a filter: the service puts it back and the
		// status says that the block was gone.
		c.change(func() { c.damaged = true })
		time.Sleep(6 * time.Second)
		want(t, c, "install, tunnel 7")
		if note := svc.Status().BlockNote; !strings.Contains(note, "put back") {
			t.Errorf("the status does not say that the block was gone: %q", note)
		}
		// The block cannot be set up: tailscaled gets an error and must not
		// use the exit node.
		if err := svc.ExitNode(tailscaled(), false, false); err != nil {
			t.Fatal(err)
		}
		c.change(func() { c.installErr = errors.New("access is denied") })
		if err := svc.ExitNode(tailscaled(), true, false); err == nil {
			t.Fatal("an exit node may be used without the block")
		}
		if st := svc.Status(); st.Block != tunservice.BlockUnknown || !strings.Contains(st.BlockNote, "may not use the exit node") {
			t.Errorf("status %+v", st)
		}
		c.change(func() { c.installErr = nil })
		time.Sleep(2 * time.Second) // the service tries again by itself
		c.took()
		if st := svc.Status(); st.Block != tunservice.BlockOn || !c.blocked {
			t.Fatalf("the block did not come back: %+v", st)
		}
		// The service is stopped, as for an update: tailscaled is asked to
		// end, the block stays, and nothing is cleaned up.
		if err := svc.Close(); err != nil {
			t.Fatal(err)
		}
		want(t, c, "ask 1, tunnel 0")
		if !c.blocked {
			t.Fatal("the block is gone")
		}
		// The next service starts it again. "off" is the way out.
		svc, err = tunservice.Open(dir, s, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		want(t, c, "install, tunnel 0, launch 2, tunnel 7")
		if err := svc.Off(ann); err != nil {
			t.Fatal(err)
		}
		want(t, c, "ask 2, tunnel 0, run --cleanup, remove")
		if st := svc.Status(); st.State != tunservice.StateStopped || st.Block != tunservice.BlockOff || c.blocked {
			t.Fatalf("status %+v", st)
		}
	})
}

func ptr[T any](v T) *T { return &v }

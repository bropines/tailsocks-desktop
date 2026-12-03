package tunservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// hevFake is a computer that can run hev. Commands change "state": a step's
// Do adds its name, its Undo removes it. The tunnel is there while hev runs.
type hevFake struct {
	fake      *fake
	hmu       sync.Mutex
	state     map[string]bool
	guarded   bool
	guardOf   HevGuard
	hevPID    int
	hevAlive  bool
	started   []hev.Config
	startErr  error
	execErr   map[string]error // by the step's name, for Do
	undoErr   map[string]error
	ifaces    []string
	hcalls    []string
	guardLies bool
	adopted   []string
	checkErr  error // of CheckGuard
	guardErr  error // of Guard, which then guards nothing
	damaged   bool  // another program took a part of the guard; Guard restores it
	// strict answers a Do of what is there like ip does: "File exists".
	strict bool
	noLink bool // hev runs, its tunnel is gone
}

// CheckGuard makes hevFake a HevChecker.
func (h *hevFake) CheckGuard(HevGuard) error {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, "check")
	return h.checkErr
}

// Adopt makes hevFake a HevAdopter.
func (h *hevFake) Adopt(steps []hev.Step) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	for _, st := range steps {
		h.adopted = append(h.adopted, st.Name)
	}
}

func newHevFake() *hevFake {
	return &hevFake{fake: newFake(), state: map[string]bool{}, execErr: map[string]error{}, undoErr: map[string]error{}, ifaces: []string{"eth0"}}
}

// withHev is the System that the service gets.
type withHev struct {
	*fake
	h *hevFake
}

func (w withHev) Hev() HevSystem { return w.h }

func (h *hevFake) sys() System { return withHev{h.fake, h} }

func (h *hevFake) Plan() hev.Plan {
	step := func(name string, link string) hev.Step {
		return hev.Step{Name: name, Do: hev.Cmd{Args: []string{"do", name}}, Undo: hev.Cmd{Args: []string{"undo", name}}, Gone: []string{"not there"}, Exists: []string{"File exists"}, Link: link}
	}
	return hev.Plan{
		Guard:  []hev.Step{step("blackhole", "")},
		Attach: []hev.Step{step("route", "tun"), step("dns", "")},
	}
}

func (h *hevFake) Exec(c hev.Cmd) error {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, c.String())
	name := c.Args[1]
	switch c.Args[0] {
	case "do":
		if err := h.execErr[name]; err != nil {
			return err
		}
		if h.strict && h.state[name] {
			return errors.New("exit status 2: RTNETLINK answers: File exists")
		}
		h.state[name] = true
	case "undo":
		if err := h.undoErr[name]; err != nil {
			return err
		}
		if !h.state[name] {
			return errors.New(name + " is not there")
		}
		delete(h.state, name)
	}
	return nil
}

func (h *hevFake) Guard(g HevGuard) error {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, "guard "+g.Owner)
	if h.guardErr != nil {
		return h.guardErr
	}
	h.guarded, h.guardOf, h.damaged = true, g, false
	return nil
}

func (h *hevFake) Unguard() error {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, "unguard")
	h.guarded = false
	return nil
}

func (h *hevFake) Guarding(HevGuard) (bool, error) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return h.guarded && !h.guardLies && !h.damaged, nil
}

func (h *hevFake) Dynamic() ([]hev.Step, error) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	var out []hev.Step
	for _, i := range h.ifaces {
		out = append(out, hev.Step{Name: "bypass " + i, Do: hev.Cmd{Args: []string{"do", "bypass " + i}}, Undo: hev.Cmd{Args: []string{"undo", "bypass " + i}}, Gone: []string{"not there"}})
	}
	return out, nil
}

func (h *hevFake) Start(c hev.Config) (Process, error) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, "start hev")
	if h.startErr != nil {
		return Process{}, h.startErr
	}
	h.started = append(h.started, c)
	h.hevPID++
	h.hevAlive = true
	return Process{proc.ID{PID: 100 + h.hevPID, Started: "t"}}, nil
}

func (h *hevFake) Alive(p Process) (bool, error) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return h.hevAlive && p.PID == 100+h.hevPID, nil
}

func (h *hevFake) Stop(Process) error {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	h.hcalls = append(h.hcalls, "stop hev")
	h.die()
	return nil
}

// die is hev's end: the system takes the tunnel's steps away.
func (h *hevFake) die() {
	h.hevAlive = false
	delete(h.state, "route")
}

func (h *hevFake) Link() (bool, error) {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	return h.hevAlive && !h.noLink, nil
}

func (h *hevFake) Config(c hev.Config) hev.Config {
	c.TunName = "tun"
	return c
}

func (h *hevFake) took() string {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	out := strings.Join(h.hcalls, ", ")
	h.hcalls = nil
	return out
}

func (h *hevFake) has() string {
	h.hmu.Lock()
	defer h.hmu.Unlock()
	var keys []string
	for k := range h.state {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if h.guarded {
		keys = append(keys, "guard")
	}
	return strings.Join(keys, " ")
}

func openHev(t *testing.T, dir string, h *hevFake) *Service {
	t.Helper()
	s, err := Open(dir, h.sys(), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func wantHev(t *testing.T, s *Service, state, problem string) {
	t.Helper()
	synctest.Wait()
	h := s.Status().Hev
	if h == nil || h.State != state || !strings.Contains(h.Problem, problem) || problem == "" && h.Problem != "" {
		t.Fatalf("hev %+v; want %q, %q", h, state, problem)
	}
}

func wantHas(t *testing.T, h *hevFake, want string) {
	t.Helper()
	synctest.Wait()
	if got := h.has(); got != want {
		t.Fatalf("system has %q, want %q", got, want)
	}
}

var acc = HevRequest{Account: "a1", Name: "Home", Port: 1080, User: "u", Password: "p'w"}

func hevRunning(t *testing.T, dir string, h *hevFake) *Service {
	t.Helper()
	s := openHev(t, dir, h)
	ok(t, s.Take(root, "1000"))
	ok(t, s.HevOn(ann, acc))
	wantHev(t, s, StateRunning, "")
	wantHas(t, h, "blackhole bypass eth0 dns route guard")
	return s
}

func TestHevOnAndOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		if st := s.Status().Hev; !st.Enabled || st.Account != "a1" || st.Guard != BlockOn {
			t.Errorf("status %+v", st)
		}
		if c := h.started[0]; c.Port != 1080 || c.Password != "p'w" || c.TunName != "tun" {
			t.Errorf("config %+v", c)
		}
		ok(t, s.HevOff(ann))
		wantHev(t, s, StateStopped, "")
		wantHas(t, h, "")
		if _, err := os.Stat(filepath.Join(dir, "hevrun.json")); !os.IsNotExist(err) {
			t.Errorf("hevrun.json: %v", err)
		}
		if b := s.Status().Block; b != BlockOff {
			t.Errorf("native block %q after hev-off", b)
		}
		// After a new service found hev wanted, hev-off gives the native
		// block a known state again.
		ok(t, s.HevOn(ann, acc))
		wantHev(t, s, StateRunning, "")
		abandonHev(s)
		s = openHev(t, dir, h)
		wantHev(t, s, StateRunning, "")
		ok(t, s.HevOff(ann))
		if b := s.Status().Block; b != BlockOff {
			t.Errorf("native block %q after hev-off in a new service", b)
		}
		// Final, also for the next service.
		ok(t, s.Close())
		s = openHev(t, dir, h)
		wantHev(t, s, StateStopped, "")
		wantHas(t, h, "")
	})
}

func TestHevOnlyOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := openHev(t, dir, h)
		ok(t, s.Take(root, "1000"))
		if err := s.HevOn(ben, acc); !errors.Is(err, ErrDenied) {
			t.Fatalf("ben: %v", err)
		}
		if err := s.HevOn(ann, HevRequest{Account: "a1", Port: 0}); err == nil {
			t.Fatal("port 0 accepted")
		}
		if err := s.HevOn(ann, HevRequest{Account: "a1", Port: 1, User: "u\nx", Password: "p"}); err == nil {
			t.Fatal("a line break accepted")
		}
		wantHas(t, h, "")
	})
}

func TestHevAndNativeExclusive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		if err := s.On(ann); err == nil {
			t.Fatal("native TUN beside hev")
		}
		ok(t, s.HevOff(ann))
		ok(t, s.On(ann))
		wantState(t, s, StateRunning, "")
		if err := s.HevOn(ann, acc); !errors.Is(err, errHevNative) {
			t.Fatalf("hev beside native TUN: %v", err)
		}
	})
}

// hev dies, or the SOCKS5 port fails so that hev cannot run: the guard stays,
// traffic is blocked, never direct, and the service gives up in the end.
func TestHevDiesGuardStays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		h.took()
		h.hmu.Lock()
		h.die()
		h.startErr = errors.New("no tunnel")
		h.hmu.Unlock()
		for s.Status().Hev.State == StateRunning {
			waitALittle()
		}
		wantHev(t, s, StateWaiting, "no tunnel")
		wantHas(t, h, "blackhole guard") // what belonged to the tunnel is undone; the guard stays
		for s.Status().Hev.State != StateFailed {
			waitALittle()
		}
		wantHas(t, h, "blackhole guard")
		// Not even for a moment: no undo of the guard, no Unguard.
		if got := h.took(); strings.Contains(got, "undo blackhole") || strings.Contains(got, "unguard") {
			t.Fatalf("the guard was taken away: %s", got)
		}
	})
}

func TestHevGivesUpKeepsGuard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		h.startErr = errors.New("no tunnel")
		s := openHev(t, dir, h)
		ok(t, s.Take(root, "1000"))
		ok(t, s.HevOn(ann, acc))
		for s.Status().Hev.State != StateFailed {
			waitALittle()
		}
		wantHas(t, h, "blackhole guard")
		if !strings.Contains(s.Status().Hev.Problem, "stays blocked") {
			t.Errorf("problem %q", s.Status().Hev.Problem)
		}
		ok(t, s.Off(ann)) // the general "off" ends it too
		wantHas(t, h, "")
	})
}

// A crash of the service: hev runs on, the next service finds it and changes
// nothing. One that finds hev ended starts it again with the guard first.
func TestHevServiceCrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		abandonHev(s)
		h.took()
		h.hmu.Lock()
		h.adopted = nil
		h.hmu.Unlock()
		s = openHev(t, dir, h)
		wantHev(t, s, StateRunning, "")
		if got := h.took(); strings.Contains(got, "start hev") || strings.Contains(got, "stop hev") {
			t.Fatalf("calls %s", got)
		}
		// The new service tells the system which dynamic steps are its own
		// (macOS: its scoped default routes, not the system's).
		h.hmu.Lock()
		adopted := slices.Clone(h.adopted)
		h.hmu.Unlock()
		if !slices.Equal(adopted, []string{"bypass eth0"}) {
			t.Fatalf("adopted %q", adopted)
		}
		abandonHev(s)
		h.hmu.Lock()
		h.die()
		h.hmu.Unlock()
		s = openHev(t, dir, h)
		wantHev(t, s, StateRunning, "")
		if got := h.took(); !strings.HasPrefix(got, "guard 1000") || !strings.Contains(got, "start hev") {
			t.Fatalf("calls %s", got)
		}
	})
}

// A crash, and then the owner no longer wants hev: the next service undoes
// what hevrun.json recorded, also steps that were recorded but never done.
func TestHevCrashCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		abandonHev(s)
		w := s.hevWant
		w.Enabled = false
		put(t, dir, "hev.json", w)
		h.hmu.Lock()
		delete(h.state, "dns") // recorded, but not done: its undo finds nothing
		h.hmu.Unlock()
		s = openHev(t, dir, h)
		wantHev(t, s, StateStopped, "")
		wantHas(t, h, "")
	})
}

// Unknown is not off: a hev.json that cannot be read keeps the guard and
// starts nothing.
func TestHevBrokenWish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		abandonHev(s)
		h.hmu.Lock()
		h.die()
		h.guarded = false
		h.hmu.Unlock()
		ok(t, os.WriteFile(filepath.Join(dir, "hev.json"), []byte("{"), 0o600))
		h.took()
		s = openHev(t, dir, h)
		wantHev(t, s, StateFailed, "hev.json")
		// The guard's steps too: the computer may have restarted.
		if got := h.took(); got != "guard 1000, do blackhole" {
			t.Fatalf("calls %s", got)
		}
		ok(t, s.HevOff(ann))
		wantHas(t, h, "")
	})
}

// A failed undo keeps the step recorded and shows the reason; "off" again
// finishes it.
func TestHevUndoFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		h.undoErr["dns"] = errors.New("busy")
		if err := s.HevOff(ann); err == nil || !strings.Contains(err.Error(), "busy") {
			t.Fatalf("off: %v", err)
		}
		wantHas(t, h, "blackhole dns guard") // the guard stays while something is left
		delete(h.undoErr, "dns")
		ok(t, s.HevOff(ann))
		wantHas(t, h, "")
	})
}

func TestHevFollowsInterfaces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		h.hmu.Lock()
		h.ifaces = []string{"wlan0"}
		h.hmu.Unlock()
		for h.has() != "blackhole bypass wlan0 dns route guard" {
			waitALittle()
		}
		h.hmu.Lock()
		h.guardLies = true
		h.hmu.Unlock()
		waitALittle()
		for !strings.Contains(s.Status().Hev.Warning, "another program") {
			waitALittle()
		}
	})
}

func TestHevTakeEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		ok(t, s.Take(root, "1001"))
		wantHas(t, h, "")
		if s.Status().Hev.Enabled {
			t.Error("still wanted")
		}
	})
}

// "take" for the same owner ends TUN via hev too (PC run 8b), and the native
// side is left as it was; a second "take" changes nothing.
func TestHevTakeSameOwnerEndsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		ok(t, s.Take(root, "1000"))
		wantHev(t, s, StateStopped, "")
		wantHas(t, h, "")
		if st := s.Status(); st.Hev.Enabled || st.Hev.Guard != BlockOff || st.Owner != "1000" || st.Block != BlockOff {
			t.Errorf("status %+v, hev %+v", st, st.Hev)
		}
		h.took()
		ok(t, s.Take(root, "1000"))
		if got := h.took(); got != "" {
			t.Errorf("a second take did %s", got)
		}
		// The owner can turn it on again.
		ok(t, s.HevOn(ann, acc))
		wantHev(t, s, StateRunning, "")
	})
}

// A request whose guard cannot be set up is refused before anything changes
// (PC run, case 11: a tailscaled.exe in the profile; traffic went direct).
func TestHevOnRefusedWithoutGuard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := openHev(t, dir, h)
		ok(t, s.Take(root, "1000"))
		h.took()
		h.checkErr = errors.New("tailscaled.exe must be in a folder that only administrators can change")
		err := s.HevOn(ann, acc)
		if err == nil || !strings.Contains(err.Error(), "only administrators") || !strings.Contains(err.Error(), "nothing changed") {
			t.Fatalf("hev-on: %v", err)
		}
		if got := h.took(); got != "check" {
			t.Fatalf("calls %s", got)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "hev.json")); strings.Contains(string(b), `"enabled":true`) || strings.Contains(string(b), "a1") {
			t.Errorf("hev.json: %s", b)
		}
		if st := s.Status().Hev; st.Enabled || st.State != StateStopped {
			t.Errorf("status %+v", st)
		}
		// While hev runs for a good request, a bad one changes nothing either.
		h.checkErr = nil
		ok(t, s.HevOn(ann, acc))
		wantHev(t, s, StateRunning, "")
		h.checkErr = errors.New("no")
		other := acc
		other.Port = 1081
		if err := s.HevOn(ann, other); err == nil {
			t.Fatal("accepted")
		}
		wantHev(t, s, StateRunning, "")
		if st := s.Status().Hev; st.Port != 1080 {
			t.Errorf("status %+v", st)
		}
	})
}

// A recorded wish whose guard cannot be set up (the program was moved after
// "hev-on"): hev never starts, the status says why, and the guard counts as
// unknown, never "on".
func TestHevNoStartWithoutGuard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		abandonHev(s)
		h.hmu.Lock()
		h.die()
		h.guarded = false
		h.guardErr = errors.New("moved to the profile")
		h.hmu.Unlock()
		h.took()
		s = openHev(t, dir, h)
		for s.Status().Hev.State != StateFailed {
			waitALittle()
		}
		if st := s.Status().Hev; !strings.Contains(st.Problem, "moved to the profile") || st.Guard != BlockUnknown {
			t.Errorf("status %+v", st)
		}
		if got := h.took(); strings.Contains(got, "start hev") || strings.Contains(got, "do route") {
			t.Fatalf("hev started without its guard: %s", got)
		}
	})
}

// Another program takes a part of the guard while hev runs (PC run 3c): the
// check restores it within its period, and the status says so for a while.
// If it cannot be restored, the guard is not "on".
func TestHevGuardRestored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		h.took()
		h.hmu.Lock()
		h.damaged = true
		h.hmu.Unlock()
		began := time.Now()
		for !strings.Contains(s.Status().Hev.Warning, "another program") {
			waitALittle()
		}
		if took := time.Since(began); took > 2*hevCheckEvery {
			t.Errorf("restored after %v", took)
		}
		if on, _ := h.Guarding(HevGuard{}); !on || s.Status().Hev.Guard != BlockOn {
			t.Fatalf("not restored: %+v", s.Status().Hev)
		}
		if got := h.took(); !strings.Contains(got, "guard 1000") {
			t.Errorf("calls %s", got)
		}
		// The warning stays for a while, then goes.
		for range 3 * int(hevCheckEvery/time.Second) {
			waitALittle()
		}
		if !strings.Contains(s.Status().Hev.Warning, "another program") {
			t.Error("the warning went at once")
		}
		for s.Status().Hev.Warning != "" {
			waitALittle()
		}
		if took := time.Since(began); took > hevWarnKeep+3*hevCheckEvery {
			t.Errorf("the warning stayed %v", took)
		}
		// Now it cannot be restored.
		h.hmu.Lock()
		h.guardLies = true
		h.hmu.Unlock()
		for !strings.Contains(s.Status().Hev.Warning, "could not be restored") {
			waitALittle()
		}
		if g := s.Status().Hev.Guard; g != BlockUnknown {
			t.Errorf("guard %q while it is not complete", g)
		}
	})
}

// Each guard step runs once per setup, and a change that is there already
// counts as done (VM run 03.12, Linux: Guard did the steps and the service
// again; ip's "File exists" failed the guard, the status went from "waiting"
// to "running" and back, and traffic never passed hev).
func TestHevGuardOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		h.strict = true
		var logged []string
		var lmu sync.Mutex
		s, err := Open(dir, h.sys(), func(f string, a ...any) {
			lmu.Lock()
			logged = append(logged, fmt.Sprintf(f, a...))
			lmu.Unlock()
		})
		ok(t, err)
		t.Cleanup(func() { s.Close() })
		ok(t, s.Take(root, "1000"))
		h.took()
		ok(t, s.HevOn(ann, acc))
		wantHev(t, s, StateRunning, "")
		calls := h.took()
		if n := strings.Count(calls, "do blackhole"); n != 1 {
			t.Errorf("the guard's step ran %d times: %s", n, calls)
		}
		if i, j := strings.Index(calls, "do blackhole"), strings.Index(calls, "start hev"); i < 0 || j < i {
			t.Errorf("hev before its guard: %s", calls)
		}
		lmu.Lock()
		for _, l := range logged {
			if strings.Contains(l, "waiting") || strings.Contains(l, "File exists") {
				t.Errorf("logged %q", l)
			}
		}
		lmu.Unlock()
		ok(t, s.HevOff(ann))
		wantHas(t, h, "")

		// The rule is there already, left by something before (hevrun.json
		// gone): it counts as done, is recorded, and goes at "off".
		h.hmu.Lock()
		h.state["blackhole"] = true
		h.hmu.Unlock()
		ok(t, s.HevOn(ann, acc))
		wantHev(t, s, StateRunning, "")
		wantHas(t, h, "blackhole bypass eth0 dns route guard")
		ok(t, s.HevOff(ann))
		wantHas(t, h, "")
	})
}

// After a restart of the computer the routes are gone but hevrun.json has
// them: the new service sets the guard up again before hev, once.
func TestHevGuardAfterRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		h.strict = true
		s := hevRunning(t, dir, h)
		abandonHev(s)
		h.hmu.Lock()
		h.die()
		h.state, h.guarded = map[string]bool{}, false
		h.hmu.Unlock()
		h.took()
		s = openHev(t, dir, h)
		wantHev(t, s, StateRunning, "")
		calls := h.took()
		if strings.Count(calls, "do blackhole") != 1 || strings.Index(calls, "do blackhole") > strings.Index(calls, "start hev") {
			t.Fatalf("calls %s", calls)
		}
		wantHas(t, h, "blackhole bypass eth0 dns route guard")
	})
}

// "running" is said only while hev runs with its tunnel: hev without it is
// started again.
func TestHevRunningOnlyWithTunnel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		h.took()
		h.hmu.Lock()
		h.noLink = true
		h.hmu.Unlock()
		for i := 0; i < 4*int(hevCheckEvery/time.Second) && s.Status().Hev.State == StateRunning; i++ {
			waitALittle()
		}
		if st := s.Status().Hev; st.State != StateWaiting || !strings.Contains(st.Problem, "without its tunnel") {
			t.Fatalf("status %+v", st)
		}
		wantHas(t, h, "blackhole guard")
		h.hmu.Lock()
		h.noLink = false
		h.hmu.Unlock()
		for s.Status().Hev.State != StateRunning {
			waitALittle()
		}
		if got := h.took(); !strings.Contains(got, "stop hev") || !strings.Contains(got, "start hev") {
			t.Errorf("calls %s", got)
		}
	})
}

func TestHevReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, h := t.TempDir(), newHevFake()
		s := hevRunning(t, dir, h)
		ok(t, s.Close())
		wantHas(t, h, "blackhole bypass eth0 dns route guard") // an update keeps it
		ok(t, Reset(dir, h.sys(), t.Logf))
		wantHas(t, h, "")
	})
}

func TestHevRequestParse(t *testing.T) {
	for _, line := range []string{
		`{"version":1,"method":"hev-on"}`,
		`{"version":1,"method":"on","hev":{"account":"a","port":1}}`,
	} {
		if _, bad := parse([]byte(line)); bad == nil {
			t.Errorf("%s accepted", line)
		}
	}
	r, bad := parse([]byte(`{"version":1,"method":"hev-on","hev":{"account":"a","port":1080,"lan":true}}`))
	if bad != nil || r.Hev == nil || r.Hev.Port != 1080 || !r.Hev.LAN {
		t.Errorf("%+v %v", r, bad)
	}
}

func abandonHev(s *Service) {
	s.leaveHevLocked()
	abandon(s)
}

// waitALittle lets the fake clock of synctest go on by a second.
func waitALittle() {
	synctest.Wait()
	select {
	case <-make(chan struct{}):
	case <-time.After(time.Second):
	}
}

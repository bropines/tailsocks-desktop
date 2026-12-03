package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
	"tailscale.com/ipn"
)

// With this variable, which is a folder, the test program itself is ByeDPI or
// tailscaled, depending on its arguments. It is in an init, before the flags
// of the tests are read.
const fakeFolder = "SUPERVISOR_TEST_BYEDPI"

func init() {
	dir := os.Getenv(fakeFolder)
	switch {
	case dir == "" || len(os.Args) < 2:
		return
	case os.Args[1] == "-i":
		time.AfterFunc(time.Minute, func() { os.Exit(9) }) // if the test crashes
		os.Exit(fakeByeDPI(dir, os.Args[1:]))
	case strings.HasPrefix(os.Args[1], "--tun="):
		fakeTailscaled(dir)
		time.Sleep(time.Minute)
		os.Exit(9)
	}
}

// fakeByeDPI refuses "split" as ByeDPI does, and fails with "-s99", or with
// "-s98" at its second connection. Otherwise it answers the first message of
// SOCKS5 and connects nowhere.
func fakeByeDPI(dir string, args []string) int {
	f, err := os.OpenFile(filepath.Join(dir, "byedpi.args"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return 1
	}
	fmt.Fprintln(f, strings.Join(args, " "))
	f.Close()
	switch {
	case os.Getenv("SS_PLUGIN_OPTIONS") != "" || os.Getenv("SS_LOCAL_PORT") != "":
		fmt.Fprintln(os.Stderr, "other arguments")
		return 4
	case slices.Contains(args, "split"):
		fmt.Fprintln(os.Stderr, "invalid value: -d split")
		return byeDPIRefused
	case slices.Contains(args, "-s99"):
		fmt.Fprintln(os.Stderr, "the fake's reason")
		return 3
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+args[3])
	if err != nil {
		return 255
	}
	for n := 0; ; n++ {
		c, err := ln.Accept()
		if err != nil {
			return 255
		}
		if n == 1 && slices.Contains(args, "-s98") {
			fmt.Fprintln(os.Stderr, "the fake's later reason")
			return 4
		}
		go func() {
			defer c.Close()
			if _, err := io.ReadFull(c, make([]byte, 3)); err == nil {
				c.Write([]byte{5, 0})
			}
		}()
	}
}

// fakeTailscaled writes its environment, and whether its proxy answers.
func fakeTailscaled(dir string) {
	env := os.Environ()
	proxy, _ := last(env, "ALL_PROXY")
	if c, err := net.Dial("tcp", strings.TrimPrefix(proxy, "socks5://")); err == nil {
		c.Close()
		env = append(env, "TEST_PROXY_ANSWERS=yes")
	}
	// As tailscaled reads it: Windows has only one of NO_PROXY and no_proxy.
	env = append(env, "TEST_NO_PROXY="+os.Getenv("NO_PROXY"))
	b, err := json.Marshal(env)
	path := filepath.Join(dir, "tailscaled.env")
	if err == nil {
		err = os.WriteFile(path+".new", b, 0o600)
	}
	if err == nil {
		os.Rename(path+".new", path)
	}
}

type byeDPITest struct {
	*portsTest
	dir string
	o   account.Options
}

// newByeDPITest is an account with ByeDPI, which is not started yet.
func newByeDPITest(t *testing.T, flags string) *byeDPITest {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b := &byeDPITest{portsTest: newPortsTest(t, account.Settings{}), dir: t.TempDir()}
	b.i.cfg.Environ = append(os.Environ(), fakeFolder+"="+b.dir,
		"SS_PLUGIN_OPTIONS=-i 0.0.0.0", "SS_LOCAL_PORT=1", "HTTPS_PROXY=http://proxy.invalid:1")
	b.o = account.Options{ByeDPIPort: b.fixed[0], ByeDPIFlags: flags, ByeDPIProgram: exe}
	b.i.acc.Options = b.o
	if err := b.store.SetByeDPI(b.i.acc.ID, b.o); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.i.stopByeDPI(); err != nil {
			t.Error(err)
		}
		// It ends nothing: without a record it does not know the process.
		for _, port := range b.fixed {
			if greetSOCKS5(port) == nil {
				t.Errorf("a ByeDPI is left on port %d", port)
			}
		}
	})
	return b
}

// started are the arguments of each start.
func (b *byeDPITest) started() []string {
	b.t.Helper()
	text, err := os.ReadFile(filepath.Join(b.dir, "byedpi.args"))
	if err != nil && !os.IsNotExist(err) {
		b.t.Fatal(err)
	}
	return slices.Collect(strings.Lines(string(text)))
}

func (b *byeDPITest) args(flags string) string {
	return strings.Join(append(account.ByeDPIArgs(b.o.ByeDPIPort, false, nil), flags), " ") + "\n"
}

func (b *byeDPITest) ensure(i *Instance) byeDPIRun {
	b.t.Helper()
	p, err := i.ensureByeDPI(b.o)
	if err != nil {
		b.t.Fatal(err)
	}
	if !b.runs(p.ID) || greetSOCKS5(b.o.ByeDPIPort) != nil {
		b.t.Fatal("it does not run")
	}
	return p
}

func (b *byeDPITest) wantState(when, state, problem string) protocol.ByeDPI {
	b.t.Helper()
	v := b.i.View().ByeDPI
	if v.State != state || !strings.Contains(v.Problem, problem) || v.Addr != addr(b.o.ByeDPIPort) {
		b.t.Errorf("%s: %+v, want %s: %s", when, *v, state, problem)
	}
	return *v
}

// The variables of a Shadowsocks plugin would replace all arguments. The fake
// fails if it gets them.
func TestByeDPILife(t *testing.T) {
	b := newByeDPITest(t, "-s1 -i 0.0.0.0")
	b.wantState("before", protocol.ByeDPIStopped, "")
	first := b.ensure(b.i)
	if got := b.started(); !slices.Equal(got, []string{b.args("-s1")}) {
		t.Errorf("it was started with %q", got)
	}
	ignored := []string{"-i", "0.0.0.0"}
	if v := b.wantState("running", protocol.ByeDPIRunning, ""); v.BuiltIn || !slices.Equal(v.Ignored, ignored) {
		t.Errorf("%+v", v)
	}
	if again := b.ensure(b.i); again.ID != first.ID {
		t.Error("it was started again")
	}

	// The next layer finds it, and knows what it runs with.
	next := &Instance{cfg: b.i.cfg, acc: b.i.acc}
	if found := b.ensure(next); found.ID != first.ID || !slices.Equal(next.byeDPI.Ignored, ignored) {
		t.Errorf("the next layer has %+v, %+v", found, next.byeDPI)
	}

	// Other flags are another process.
	b.o.ByeDPIFlags = ""
	second := b.ensure(b.i)
	if second.ID == first.ID || b.runs(first.ID) {
		t.Error("the old one was kept")
	}
	if v := b.wantState("built in", protocol.ByeDPIRunning, ""); !v.BuiltIn || len(v.Ignored) != 0 {
		t.Errorf("%+v", v)
	}
	if got := b.started(); len(got) != 2 || got[1] != b.args(account.DefaultByeDPI) {
		t.Errorf("it was started with %q", got)
	}

	if err := b.i.stopByeDPI(); err != nil || b.runs(second.ID) {
		t.Errorf("it was not ended: %v", err)
	}
	if _, err := os.Stat(b.i.byeDPIFile()); !os.IsNotExist(err) {
		t.Errorf("its record is still there: %v", err)
	}
	b.wantState("after", protocol.ByeDPIStopped, "")
}

// As in Android's ByeDpiRunTest.kt (c2224f4b).
func TestByeDPIRefusesFlags(t *testing.T) {
	b := newByeDPITest(t, "-i 0.0.0.0 -d split")
	b.ensure(b.i)
	if got, want := b.started(), []string{b.args("-d split"), b.args(account.DefaultByeDPI)}; !slices.Equal(got, want) {
		t.Errorf("it was started with %q, want %q", got, want)
	}
	v := b.wantState("running", protocol.ByeDPIRunning, "")
	if !v.BuiltIn || !slices.Equal(v.Ignored, []string{"-i", "0.0.0.0", "-d", "split"}) {
		t.Errorf("%+v", v)
	}
}

// Flags may have been saved when -W, and -T with a colon, had another meaning
// in ByeDPI. They are never passed on, and are named like all others that are
// not used. If nothing else is left, the built-in profile runs.
func TestByeDPIChangedFlags(t *testing.T) {
	b := newByeDPITest(t, "-s1 -W 5 -T5:1:3 --timeout 7 -T 5")
	b.ensure(b.i)
	v := b.wantState("running", protocol.ByeDPIRunning, "")
	if want := strings.Fields("-W 5 -T5:1:3 --timeout 7"); v.BuiltIn || !slices.Equal(v.Ignored, want) {
		t.Errorf("%+v, want ignored %q", v, want)
	}
	b.o.ByeDPIFlags = "-W 5"
	b.ensure(b.i)
	v = b.wantState("nothing is left", protocol.ByeDPIRunning, "")
	if !v.BuiltIn || !slices.Equal(v.Ignored, []string{"-W", "5"}) {
		t.Errorf("%+v", v)
	}
	b.o.ByeDPIFlags = "-s1 --tls-timeout=5 --await-int 5"
	b.ensure(b.i)
	if v = b.wantState("the long names", protocol.ByeDPIRunning, ""); v.BuiltIn || len(v.Ignored) != 0 {
		t.Errorf("%+v", v)
	}
	want := []string{b.args("-s1 -T 5"), b.args(account.DefaultByeDPI), b.args("-s1 --tls-timeout=5 --await-int 5")}
	if got := b.started(); !slices.Equal(got, want) {
		t.Errorf("it was started with %q, want %q", got, want)
	}
}

// Other flags would change nothing about another error.
func TestByeDPIFails(t *testing.T) {
	b := newByeDPITest(t, "-s99")
	_, err := b.i.ensureByeDPI(b.o)
	if err == nil || !strings.Contains(err.Error(), "code 3") || !strings.Contains(err.Error(), "the fake's reason") {
		t.Errorf("%v", err)
	}
	if got := b.started(); len(got) != 1 {
		t.Errorf("it was started with %q", got)
	}
	if _, err := os.Stat(b.i.byeDPIFile()); !os.IsNotExist(err) {
		t.Errorf("there is a record: %v", err)
	}
	if v := b.wantState("failed", protocol.ByeDPIWaiting, "the fake's reason"); v.ProblemCode != protocol.ReasonByeDPIStart {
		t.Errorf("problem code: %+v", v)
	}
	b.i.giveUpByeDPI()
	if v := b.wantState("given up", protocol.ByeDPIFailed, "the fake's reason"); v.ProblemCode != protocol.ReasonByeDPIStart {
		t.Errorf("problem code: %+v", v)
	}
}

func TestByeDPIPortInUse(t *testing.T) {
	b := newByeDPITest(t, "")
	ln, err := net.Listen("tcp", addr(b.o.ByeDPIPort))
	if err != nil {
		t.Skipf("NOT CHECKED: %v", err)
	}
	defer ln.Close()
	if _, err := b.i.ensureByeDPI(b.o); err == nil || !strings.Contains(err.Error(), fmt.Sprint(b.o.ByeDPIPort)) {
		t.Errorf("%v", err)
	}
	if v := b.wantState("port in use", protocol.ByeDPIWaiting, fmt.Sprint(b.o.ByeDPIPort)); v.ProblemCode != protocol.ReasonPort {
		t.Errorf("problem code: %+v", v)
	}
	if got := b.started(); len(got) != 0 {
		t.Errorf("it was started: %q", got)
	}
}

// If it is not certain which process it is, nothing is started or ended.
func TestByeDPIUnknown(t *testing.T) {
	b := newByeDPITest(t, "")
	p := b.ensure(b.i)
	record, err := os.ReadFile(b.i.byeDPIFile())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // before the one that ends the process, also if this test fails
		if err := os.WriteFile(b.i.byeDPIFile(), record, 0o600); err != nil {
			t.Error(err)
		}
	})
	for _, bad := range []string{"{", "{}", `{"pid": 1}`} {
		if err := os.WriteFile(b.i.byeDPIFile(), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		_, ensured := b.i.ensureByeDPI(b.o)
		if stopped := b.i.stopByeDPI(); !errors.Is(ensured, errByeDPIUnknown) || !errors.Is(stopped, errByeDPIUnknown) {
			t.Errorf("%s: %v, %v", bad, ensured, stopped)
		}
		if v := b.wantState(bad, protocol.ByeDPIUnknown, b.i.byeDPIFile()); v.ProblemCode != protocol.ReasonByeDPIProcess {
			t.Errorf("problem code: %+v", v)
		}
	}
	if !b.runs(p.ID) || len(b.started()) != 1 {
		t.Errorf("it was ended or started again: %q", b.started())
	}
}

// tailscaled must never start without it: it would connect around it, or to
// whatever listens on its port.
func TestNoLaunchWithoutByeDPI(t *testing.T) {
	b := newByeDPITest(t, "")
	b.i.cfg.Tailscaled = b.o.ByeDPIProgram // the fake
	b.i.acc.Options.ByeDPIProgram = filepath.Join(b.dir, "missing.exe")
	_, err := b.i.launch(b.i.options(), lanGrant{})
	if err == nil || !strings.Contains(err.Error(), "ByeDPI") {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat(b.i.pidFile()); !os.IsNotExist(err) {
		t.Errorf("tailscaled was started: %v", err)
	}
}

// The kill switch has the same rules as with any other SOCKS5 proxy.
func TestLaunchWithByeDPIAndKillSwitch(t *testing.T) {
	b := newByeDPITest(t, "")
	b.i.cfg.Tailscaled = b.o.ByeDPIProgram // the fake
	b.o.KillSwitch, b.o.KillSwitchDNS = true, true
	b.o.ControlProxy, b.o.ControlProxySecret = "http://me@other.invalid:3128", "missing"
	b.i.acc.Options = b.o
	id, err := b.i.launch(b.i.options(), lanGrant{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := id.Stop(time.Second); err != nil {
			t.Error(err)
		}
	})
	b.wantClosed("the account's own", b.i.acc.ID, true, b.o.ByeDPIPort)
	b.wantClosed("the other one's", b.other.ID, true, b.o.ByeDPIPort)

	var env []string
	for end := time.Now().Add(10 * time.Second); env == nil && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if text, err := os.ReadFile(filepath.Join(b.dir, "tailscaled.env")); err == nil {
			if err := json.Unmarshal(text, &env); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, want := range map[string]string{
		"ALL_PROXY":          "socks5://" + addr(b.o.ByeDPIPort),
		"TEST_PROXY_ANSWERS": "yes", // it was there first
		"TS_EXIT_GUARD":      "1",
		// Otherwise tsdial takes its SystemDial for what the guard allows, and
		// that goes through ALL_PROXY.
		"TS_DEBUG_DNS_FORWARD_USE_ROUTES": "false",
	} {
		if got, _ := last(env, name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
	// Names that are asked directly would go through it too.
	for _, name := range []string{"TS_EXIT_GUARD_DNS", "HTTP_PROXY", "HTTPS_PROXY"} {
		if got, ok := last(env, name); ok {
			t.Errorf("there is %s=%s", name, got)
		}
	}
	if noProxy, _ := last(env, "TEST_NO_PROXY"); !bypassed(noProxy, "192.168.1.1") || bypassed(noProxy, "192.0.2.1") {
		t.Errorf("NO_PROXY is %q", noProxy)
	}
}

func TestByeDPIPath(t *testing.T) {
	environ := []string{"PATH=x", "https_proxy=http://a:1", "ALL_PROXY=socks5://b:1", "no_proxy=*"}
	o := account.Options{ByeDPIPort: 20001, ControlProxy: account.NoControlProxy}
	cfg := new(Config)
	ports := portsOf([]account.Account{{SocksPort: 1, HTTPPort: 2, Options: o}})
	cfg.ports.Store(&ports)
	for controlURL, inUse := range map[string]string{
		"": "socks5://127.0.0.1:20001", "https://control.example": "socks5://127.0.0.1:20001",
		"http://headscale:8080": "", "http://192.168.1.5:8080": "", "https://hs.example.ts.net": "", "http://100.64.0.5": "",
	} {
		c, err := cfg.controlPath(environ, controlURL, o, "")
		if err != nil || c.inUse != inUse || !c.socks || c.auth || c.ignored != nil {
			t.Errorf("%q: %+v, %v", controlURL, c, err)
		}
		if v, ok := last(c.env, "https_proxy"); ok {
			t.Errorf("%q: https_proxy=%s", controlURL, v)
		}
		noProxy, _ := last(c.env, "NO_PROXY")
		if lower, _ := last(c.env, "no_proxy"); lower != noProxy {
			t.Errorf("no_proxy is %q, NO_PROXY is %q", lower, noProxy)
		}
		for _, host := range []string{
			"127.0.0.1", "127.9.8.7", "::1", "localhost", "a.localhost", "10.1.2.3", "172.16.0.1", "192.168.1.5", "169.254.1.1",
			"100.64.0.5", "fd7a:115c:a1e0::1", "fe80::1", "nas.local", "a.example.ts.net", "router.lan", "a.home.arpa",
		} {
			if !bypassed(noProxy, host) {
				t.Errorf("%s goes through ByeDPI", host)
			}
		}
		for _, host := range []string{"192.0.2.1", "2001:db8::1", "controlplane.tailscale.com", "derp1.tailscale.com"} {
			if bypassed(noProxy, host) {
				t.Errorf("%s does not go through ByeDPI", host)
			}
		}
		if bypassed(noProxy, "headscale") != (controlURL == "http://headscale:8080") {
			t.Errorf("%q: the name of the server: %q", controlURL, noProxy)
		}
	}

	// It is our own port. But if that ended the daemon, the next one would be
	// the same.
	proxy := "socks5://127.0.0.1:20001"
	if (&Instance{cfg: cfg}).usesOwn(process{Proxy: &proxy, Options: account.Options{ByeDPIPort: 20001}}) {
		t.Error("a daemon with ByeDPI is started again")
	}
	// A variable never leads another account into it.
	if c, _ := cfg.controlPath([]string{"ALL_PROXY=" + proxy}, "", account.Options{}, ""); c.inUse != "" || len(c.ignored) != 1 {
		t.Errorf("another account: %+v", c)
	}
}

// No setting of any account opens its port to a tailnet.
func TestByeDPIIsClosedToTailnets(t *testing.T) {
	one := account.Account{ID: "a", SocksPort: 1001, HTTPPort: 1002, Options: account.Options{ByeDPIPort: 20001}}
	two := account.Account{ID: "b", SocksPort: 1003, HTTPPort: 1004}
	one.Settings = account.Settings{OpenSocks: true, OpenHTTP: true}
	two.Settings = account.Settings{OpenSocks: true, OpenHTTP: true, Strict: true, OpenPorts: "20001,5555"}
	all := []account.Account{one, two}
	for _, own := range all {
		b, err := reachPolicy(all, own, nil)
		policy := string(b)
		if err != nil || !strings.Contains(policy, "close tcp 20001\n") || strings.Contains(policy, "open tcp 20001") {
			t.Errorf("%s: %v\n%s", own.ID, err, policy)
		}
	}
}

func TestByeDPIIsStartedAgain(t *testing.T) {
	old := byeDPIEvery
	byeDPIEvery = 10 * time.Millisecond
	b := newByeDPITest(t, "")
	if err := b.i.acc.Settings.SetRestartLimit(1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.i.byeDPILoop(ctx, b.o)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		byeDPIEvery = old
	})
	b.kill(b.kill(proc.ID{})) // the second one is another process
	until(t, b.i, "the end", func(v protocol.Account) bool { return v.ByeDPI.State == protocol.ByeDPIFailed })
	<-done
	if v := b.wantState("the end", protocol.ByeDPIFailed, "gave up after 2 attempts"); len(b.started()) != 2 {
		t.Errorf("%+v, started %q", v, b.started())
	}
}

// What it wrote before it ended by itself is the reason, at each end.
func TestByeDPIEndsWithReason(t *testing.T) {
	b := newByeDPITest(t, "-s98")
	done := b.loop(1)
	id := proc.ID{}
	for range 2 {
		id = b.next(id)
		c, err := net.Dial("tcp", addr(b.o.ByeDPIPort))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		until(t, b.i, "its end, with the reason", func(v protocol.Account) bool {
			return v.ByeDPI.State != protocol.ByeDPIRunning && strings.Contains(v.ByeDPI.Problem, "ended by itself") &&
				strings.Contains(v.ByeDPI.Problem, "the fake's later reason")
		})
	}
	<-done
	if v := b.wantState("the end", protocol.ByeDPIFailed, "gave up after 2 attempts"); !strings.Contains(v.Problem, "later reason") || v.ProblemCode != protocol.ReasonByeDPIEnded {
		t.Errorf("the reason: %+v", v)
	}
}

// next waits for a running ByeDPI that is not this one.
func (b *byeDPITest) next(not proc.ID) (id proc.ID) {
	b.t.Helper()
	until(b.t, b.i, "ByeDPI", func(v protocol.Account) bool {
		if v.ByeDPI.State != protocol.ByeDPIRunning {
			return false // on Windows reading would be in the way of writing
		}
		p, err := b.i.recordedForTest()
		id = p.ID
		return err == nil && id != not
	})
	return id
}

// kill ends what next has waited for.
func (b *byeDPITest) kill(not proc.ID) proc.ID {
	b.t.Helper()
	id := b.next(not)
	p, err := os.FindProcess(id.PID)
	if err == nil {
		err = p.Kill()
	}
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		b.t.Fatal(err)
	}
	return id
}

// The options change while the other accounts are being told to close the
// port. Nobody has closed the new port yet, so ByeDPI must not get it, also
// when it is started again: only a new start of the account may use it.
func TestOptionsChangeDuringStart(t *testing.T) {
	integ.Need(t)
	old := byeDPIEvery
	byeDPIEvery = 10 * time.Millisecond
	b := newByeDPITest(t, "")
	b.i.cfg.Tailscaled = b.o.ByeDPIProgram // the fake
	next := b.o
	next.ByeDPIPort, next.KillSwitch = b.fixed[1], true
	var once sync.Once
	b.i.cfg.Accounts = func() []account.Account {
		all := b.list()
		once.Do(func() { // as SetOptions does, before it stops the account
			b.mu.Lock()
			err := b.store.SetByeDPI(b.i.acc.ID, next)
			b.mu.Unlock()
			if err != nil {
				t.Error(err)
			}
			b.i.mu.Lock()
			b.i.acc.Options = next
			b.i.mu.Unlock()
		})
		return all
	}
	nothing := func() error { return nil }
	t.Cleanup(func() {
		if err := b.i.Stop(nothing); err != nil {
			t.Error(err)
		}
		b.i.Leave()
		byeDPIEvery = old
	})
	if err := b.i.Start(nothing); err != nil {
		t.Fatal(err)
	}
	first := b.next(proc.ID{})
	b.wantClosed("at its start", b.other.ID, true, b.o.ByeDPIPort)
	b.wantClosed("CONTROL: not yet", b.other.ID, false, next.ByeDPIPort)
	until(t, b.i, "tailscaled", func(v protocol.Account) bool { return v.PID != 0 })
	if p, err := b.i.recorded(); err != nil || p.Options != b.o {
		t.Errorf("tailscaled was started with %+v, %v", p.Options, err)
	}
	b.kill(proc.ID{})
	second := b.next(first)
	if got, want := b.started(), b.args(account.DefaultByeDPI); !slices.Equal(got, []string{want, want}) {
		t.Errorf("ByeDPI was started with %q, want twice %q", got, want)
	}

	// This tailscaled has no kill switch, whatever is saved now.
	b.i.notify(ipn.Notify{Health: &health.State{}}, b.o)
	if v := b.i.View(); v.KillSwitch != nil {
		t.Errorf("the kill switch is shown as %+v", v.KillSwitch)
	}

	// The next layer finds a tailscaled with other options than the saved
	// ones, and starts it again. That also closes the new port.
	was := b.i.View().PID
	b.i.Leave()
	layer, err := New(b.i.cfg, b.list()[0])
	if err != nil {
		t.Fatal(err)
	}
	b.i = layer
	if err := b.i.Start(nothing); err != nil {
		t.Fatal(err)
	}
	b.next(second)
	until(t, b.i, "the new tailscaled", func(v protocol.Account) bool { return v.PID != 0 && v.PID != was })
	b.wantClosed("the next layer", b.other.ID, true, b.o.ByeDPIPort, next.ByeDPIPort)
	if p, err := b.i.recorded(); err != nil || p.Options != next {
		t.Errorf("the next tailscaled was started with %+v, %v", p.Options, err)
	}
	if got := b.started(); len(got) != 3 || !strings.Contains(got[2], fmt.Sprint(next.ByeDPIPort)) {
		t.Errorf("the next ByeDPI was started with %q", got)
	}
}

// recordedForTest reads the record only: findByeDPI changes the state.
func (i *Instance) recordedForTest() (p byeDPIRun, err error) {
	b, err := os.ReadFile(i.byeDPIFile())
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	return p, err
}

func TestSetByeDPI(t *testing.T) {
	b := newByeDPITest(t, "")
	program := b.o.ByeDPIProgram
	if err := b.store.SetByeDPI(b.i.acc.ID, account.Options{}); err != nil {
		t.Fatal(err)
	}
	b.i.acc.Options = account.Options{}
	asked, yes, no, missing := 0, true, false, filepath.Join(b.dir, "missing.exe")
	set := func(c ByeDPIChange) error {
		return b.i.SetByeDPI(c, func() (int, error) {
			asked++
			return b.fixed[asked], nil
		}, func(o account.Options) error { return b.store.SetByeDPI(b.i.acc.ID, o) })
	}
	for _, c := range []ByeDPIChange{{On: &yes}, {On: &yes, Program: &missing}} {
		if err := set(c); !errors.Is(err, ErrState) || asked != 0 || b.list()[0].Options != (account.Options{}) {
			t.Errorf("without a program: %v, %+v", err, b.list()[0].Options)
		}
	}
	flags := "-s1"
	want := func(when string, o account.Options, err error) {
		t.Helper()
		v := b.i.View().Options
		if got := b.list()[0].Options; err != nil || got != o || b.i.acc.Options != o || v.ByeDPI != (o.ByeDPIPort != 0) {
			t.Errorf("%s: %v, %+v, want %+v, shown %+v", when, err, got, o, v)
		}
	}
	o := account.Options{ByeDPIPort: b.fixed[1], ByeDPIProgram: program}
	want("on", o, set(ByeDPIChange{On: &yes, Program: &program}))
	o.ByeDPIFlags, o.ByeDPINoIPv6 = flags, true
	want("the port stays", o, set(ByeDPIChange{On: &yes, Flags: &flags, NoIPv6: &yes}))
	if err := set(ByeDPIChange{Program: &missing}); err == nil {
		t.Error("a missing program is accepted while it is on")
	}
	o.ByeDPIPort = 0
	want("off", o, set(ByeDPIChange{On: &no}))
	o.ByeDPIPort = b.fixed[2]
	want("on again, with another port", o, set(ByeDPIChange{On: &yes}))
	if asked != 2 {
		t.Errorf("a port was chosen %d times", asked)
	}
	if !slices.Contains(b.closed(), account.ClosedPort{Port: b.fixed[1], Account: b.i.acc.ID}) {
		t.Errorf("the old port is not kept closed: %v", b.closed())
	}
}

// The program must be the one of this package or have a full path.
func TestByeDPIProgram(t *testing.T) {
	dir := t.TempDir()
	name := byeDPIName
	if windows {
		name += ".exe"
	}
	cfg := &Config{Tailscaled: filepath.Join(dir, "tailscaled")}
	if _, err := cfg.byeDPIProgram(""); err == nil || cfg.bundledByeDPI() != "" {
		t.Errorf("there is none: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := cfg.bundledByeDPI(); !windows && got != "" {
		t.Errorf("%s cannot be run", got)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{"", path} {
		if got, err := cfg.byeDPIProgram(own); got != path || err != nil {
			t.Errorf("%q: %s, %v", own, got, err)
		}
	}
	// The current folder and PATH are never searched.
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	if got, err := cfg.byeDPIProgram(name); err == nil {
		t.Errorf("found %s", got)
	}
	if got := (&Config{Tailscaled: "tailscaled"}).bundledByeDPI(); got != "" {
		t.Errorf("found %s", got)
	}
	if _, err := cfg.byeDPIProgram(dir); err == nil {
		t.Error("a folder is no program")
	}
}

func TestGreetSOCKS5(t *testing.T) {
	for answer, good := range map[string]bool{"\x05\x00": true, "\x05\xff": false, "HT": false, "": false} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			if c, err := ln.Accept(); err == nil {
				io.ReadFull(c, make([]byte, 3))
				io.WriteString(c, answer)
				c.Close()
			}
		}()
		if err := greetSOCKS5(ln.Addr().(*net.TCPAddr).Port); (err == nil) != good {
			t.Errorf("%q: %v", answer, err)
		}
		ln.Close()
	}
}

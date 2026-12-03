package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// startPackage is startEnv for a package that has the test program as its
// ByeDPI, see fakeByeDPI.
func startPackage(t *testing.T, root, program, byeDPI string, environ ...string) *layer {
	t.Helper()
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	var err error
	l.s, err = New(Options{
		Root: root, Tailscaled: program, Version: "test", Logf: l.log.logf,
		Env: []string{"TS_DISABLE_PORTMAPPER=1"}, Environ: plainEnviron(append(environ, fakeByeDPI+"="+byeDPI)...),
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("layer log:\n%s", l.log)
		}
		l.close(t)
	})
	return l
}

// packageWithByeDPI returns the path of its tailscaled.
func packageWithByeDPI(t *testing.T) string {
	integ.Need(t)
	t.Helper()
	program := copyProgram(t, "tailscaled")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(filepath.Dir(program), "ciadpi"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return program
}

// A new account with ByeDPI never reaches for its control server in another
// way: not while ByeDPI does not start, and not after the layer ended between
// its first steps. The server has a public address, as text, so nothing is
// looked up. An account without ByeDPI would use the system's proxy, which
// notices that and connects to this computer instead. So nothing leaves it.
func TestFirstStartThroughByeDPI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("NOT CHECKED: the copies would need their names for Windows")
	}
	control := httptest.NewServer(http.NotFoundHandler())
	defer control.Close()
	server := "192.0.2.1:" + port(strings.TrimPrefix(control.URL, "http://"))
	system := newHTTPProxy(t, "", "")
	never := func(when string) {
		t.Helper()
		if n := system.asked(server); n != 0 {
			t.Fatalf("%s: %d connections to the control server went around ByeDPI", when, n)
		}
	}

	root, program := tempRoot(t), packageWithByeDPI(t)
	asked := root + "-byedpi"
	t.Cleanup(func() { os.Remove(asked) })
	startPackage := func(t *testing.T, root, program, byeDPI string) *layer {
		t.Helper()
		return startPackage(t, root, program, byeDPI, "HTTP_PROXY=http://"+system.addr, "HTTPS_PROXY=http://"+system.addr)
	}
	l := startPackage(t, root, program, failingByeDPI)
	c := connect(t, root)
	var can protocol.ByeDPIAvailable
	c.must(protocol.MethodByeDPIAvailable, struct{}{}, &can)
	if !can.Bundled {
		t.Fatal("the program of the package is not found")
	}
	var a protocol.Account
	c.must(protocol.MethodAccountAdd, protocol.AddParams{
		Name: "first", ControlURL: "http://" + server, Way: &protocol.FirstWay{ByeDPI: true},
	}, &a)
	if !a.Options.ByeDPI || a.Process != protocol.ProcessStopped || a.ByeDPI.Addr == a.SocksAddr || a.ByeDPI.Addr == a.HTTPAddr {
		t.Fatalf("it has %+v, %+v, and is %s", a.Options, a.ByeDPI, a.Process)
	}

	// Everything ends before the first start.
	l.close(t)
	l = startPackage(t, root, program, failingByeDPI)
	c = connect(t, root)
	if now := c.account(a.ID); !now.Options.ByeDPI || now.Process != protocol.ProcessStopped || now.ByeDPI.Addr != a.ByeDPI.Addr {
		t.Fatalf("after the first end: %+v, %+v, %s", now.Options, now.ByeDPI, now.Process)
	}

	// ByeDPI does not start, so nothing does, and it says why.
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	ended := c.until("the first try", a.ID, func(a protocol.Account) bool {
		return a.PID != 0 || a.Process == protocol.ProcessWaiting
	})
	if ended.PID != 0 || !strings.Contains(ended.Problem, "does not start without its ByeDPI") {
		t.Fatalf("without ByeDPI there is the process %d, %s: %q", ended.PID, ended.Process, ended.Problem)
	}
	c.wantCode(protocol.CodeState, protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID})
	if _, err := os.Stat(filepath.Join(l.s.cfg.Dir(a.ID), "process.json")); err == nil {
		t.Error("there is a tailscaled without ByeDPI")
	}
	never("without ByeDPI")

	// Everything ends again, and then ByeDPI works.
	l.close(t)
	startPackage(t, root, program, asked)
	c = connect(t, root)
	c.until("ByeDPI", a.ID, func(a protocol.Account) bool {
		return a.State == "NeedsLogin" && a.ByeDPI.State == protocol.ByeDPIRunning
	})
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
	for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(asked); strings.Contains(string(b), server) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("ByeDPI was never asked for the control server")
		}
	}
	never("with ByeDPI")

	// CONTROL: without ByeDPI, the system's proxy notices it.
	b := c.add("another way", "http://"+server)
	c.start(b.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: b.ID}, nil)
	for end := time.Now().Add(time.Minute); system.asked(server) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("another way was not noticed, so this proves nothing")
		}
	}
}

// Whatever is wrong with the way, there is no account that could be started
// without it.
func TestFirstWayOrNothing(t *testing.T) {
	const secret, proxy = "a:secret/of@this test", "http://me@proxy.lan:3128"
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	add := func(way protocol.FirstWay) protocol.AddParams {
		return protocol.AddParams{Name: "one", ControlURL: "http://127.0.0.1:1", Way: &way}
	}
	for _, way := range []protocol.FirstWay{
		{},
		{ByeDPI: true, Proxy: proxy},
		{Proxy: proxy, Preset: "p1"},
		{ByeDPI: true, Password: secret},
		{Preset: "p1", Password: secret},
		{Password: secret},
		{Proxy: "ftp://proxy.lan"},
		{Proxy: "http://proxy.lan:3128", Password: secret}, // without a name
	} {
		if m := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountAdd, add(way)); strings.Contains(m, secret) {
			t.Errorf("the password is in %q", m)
		}
	}
	if err := c.call(protocol.MethodAccountAdd, add(protocol.FirstWay{Preset: "000000000000"}), nil); err == nil {
		t.Error("a preset that does not exist was used")
	}
	var can protocol.ByeDPIAvailable
	c.must(protocol.MethodByeDPIAvailable, struct{}{}, &can)
	if can.Bundled {
		t.Skip("NOT CHECKED: this package has ByeDPI")
	}
	m := c.wantCode(protocol.CodeState, protocol.MethodAccountAdd, add(protocol.FirstWay{ByeDPI: true}))
	if !strings.Contains(m, "this package has no ByeDPI") {
		t.Errorf("the reason: %s", m)
	}
	if list := l.s.accounts(); len(list) != 0 {
		t.Fatalf("there are accounts: %+v", list)
	}
	if folders, _ := os.ReadDir(filepath.Join(root, "accounts")); len(folders) != 0 {
		t.Errorf("there are folders: %v", folders)
	}

	// The very first account of this layer.
	stored := func(id string) string {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(l.s.cfg.Dir(id), "control-proxy-*"))
		if len(files) != 1 {
			t.Fatalf("the files are %v", files)
		}
		b, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Stat(files[0]); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			t.Errorf("%v, %v", fi.Mode(), err)
		}
		return string(b)
	}
	var one, two, three protocol.Account
	c.must(protocol.MethodAccountAdd, add(protocol.FirstWay{Proxy: proxy, Password: secret}), &one)
	if one.Options.ControlProxy != proxy || !one.Options.ControlProxyPassword || stored(one.ID) != secret {
		t.Errorf("the account: %+v", one.Options)
	}
	c.must(protocol.MethodProxyPresetSave, protocol.ProxyPresetSaveParams{ID: one.ID, Name: "saved"}, nil)
	var saved protocol.ProxyPresets
	c.must(protocol.MethodProxyPresets, struct{}{}, &saved)
	if len(saved.Presets) != 1 {
		t.Fatalf("the presets: %+v", saved)
	}
	c.must(protocol.MethodAccountAdd, add(protocol.FirstWay{Preset: saved.Presets[0].ID}), &two)
	if two.Options.ControlProxy != proxy || !two.Options.ControlProxyPassword || stored(two.ID) != secret {
		t.Errorf("from the preset: %+v", two.Options)
	}
	c.must(protocol.MethodAccountAdd, add(protocol.FirstWay{Proxy: "none"}), &three)
	if three.Options.ControlProxy != "none" || three.Options.ControlProxyPassword || three.Process != protocol.ProcessStopped {
		t.Errorf("without a proxy: %+v", three.Options)
	}
	if strings.Contains(c.raw.String(), "secret/of") {
		t.Error("the password is in an answer")
	}
}

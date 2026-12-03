package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/socks5"
	"tailscale.com/types/logger"
)

// With this variable, which is a file, and ByeDPI's arguments, the test
// program itself is ByeDPI. It connects nowhere, and only notes where it
// should have. This is in an init, before the flags of the tests are read.
// With failingByeDPI instead of the file it ends at once.
const (
	fakeByeDPI    = "SERVER_TEST_BYEDPI"
	failingByeDPI = "fail"
)

func init() {
	path := os.Getenv(fakeByeDPI)
	if path == "" || len(os.Args) < 5 || os.Args[1] != "-i" {
		return
	}
	if path == failingByeDPI {
		os.Exit(4)
	}
	time.AfterFunc(2*time.Minute, func() { os.Exit(9) }) // if the test crashes
	ln, err := net.Listen("tcp", "127.0.0.1:"+os.Args[4])
	if err != nil {
		os.Exit(1)
	}
	s := &socks5.Server{Logf: logger.Discard, Dialer: func(_ context.Context, _, addr string) (net.Conn, error) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			os.Exit(2)
		}
		defer f.Close()
		fmt.Fprintln(f, addr)
		return nil, errors.New("not in this test")
	}}
	s.Serve(ln)
	os.Exit(3)
}

// The real tailscaled with the kill switch and ByeDPI. What programs send
// through the account's proxies and a private control server never reach
// ByeDPI, and it lives as long as the account, also without a layer.
func TestByeDPI(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	_, controlURL := localControl(t)
	root := tempRoot(t)
	asked := root + "-byedpi"
	t.Cleanup(func() { os.Remove(asked) })
	environ := plainEnviron(fakeByeDPI + "=" + asked)
	l := startEnv(t, root, environ)
	c := connect(t, root)
	a := c.add("a", controlURL)
	yes := true
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &yes, KillSwitchDNS: &yes}, nil)
	c.must(protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: a.ID, On: &yes, Program: &exe}, nil)
	c.start(a.ID)
	a = c.login(a.ID)
	if a.ByeDPI == nil || a.ByeDPI.State != protocol.ByeDPIRunning || !a.Options.ByeDPI {
		t.Fatalf("%+v", a.ByeDPI)
	}
	if a.ControlProxyInUse == nil || *a.ControlProxyInUse != "" {
		t.Errorf("a private server: %v", a.ControlProxyInUse)
	}
	port := a.ByeDPI.Addr
	listens := func() bool {
		conn, err := net.Dial("tcp", port)
		if err == nil {
			conn.Close()
		}
		return err == nil
	}
	nothing := func(when string) {
		t.Helper()
		newSOCKS5(t, "", "").noUserTraffic(t, a) // both proxies tried it
		if b, err := os.ReadFile(asked); err == nil || !os.IsNotExist(err) {
			t.Errorf("%s: ByeDPI was asked for %q, %v", when, strings.Fields(string(b)), err)
		}
	}
	nothing("at first")

	l.close(t)
	if !listens() {
		t.Error("ByeDPI has ended with the layer")
	}
	startEnv(t, root, environ)
	c = connect(t, root)
	found := c.until("found again", a.ID, func(a protocol.Account) bool {
		return up(a) && a.ByeDPI.State == protocol.ByeDPIRunning
	})
	if found.PID != a.PID || found.ByeDPI.Addr != port {
		t.Errorf("%+v, %+v", found, found.ByeDPI)
	}
	nothing("with the next layer")

	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
	if listens() {
		t.Error("ByeDPI still runs after its account was stopped")
	}
	a = c.until("both are stopped", a.ID, func(a protocol.Account) bool {
		return a.Process == protocol.ProcessStopped && a.ByeDPI.State == protocol.ByeDPIStopped
	})
	if !a.Options.ByeDPI || a.ByeDPI.Addr != port {
		t.Errorf("stopped: %+v", a.ByeDPI)
	}
}

func TestByeDPIParams(t *testing.T) {
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("a", "")
	yes, name, program := true, "ciadpi", root+"-missing.exe"
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: a.ID})
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: "none", On: &yes})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: a.ID, Program: &name})
	m := c.wantCode(protocol.CodeState, protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: a.ID, On: &yes, Program: &program})
	if !strings.Contains(m, program) {
		t.Errorf("the reason: %s", m)
	}
	if a = c.account(a.ID); a.Options != (protocol.Options{}) || a.ByeDPI.Addr != "" {
		t.Errorf("a refused change was made: %+v", a.Options)
	}
}

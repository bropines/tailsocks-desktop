package supervisor

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
	"tailscale.com/ipn"
)

// The code is only there with the words that it is for.
func TestProblemCode(t *testing.T) {
	i, err := New(&Config{Root: t.TempDir(), Logf: t.Logf, OnChange: func() {}}, account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	want := func(text, code string) {
		t.Helper()
		if v := i.View(); v.Problem != text || v.ProblemCode != code {
			t.Errorf("%q with %q, want %q with %q", v.Problem, v.ProblemCode, text, code)
		}
	}
	want("", "")
	port := reason.Because(protocol.ReasonPort, errors.New("the port 1055 is in use by /a b/program (PID 7)"))
	i.setProcess(protocol.ProcessWaiting, i.because(port))
	want(port.Error(), protocol.ReasonPort)
	again := fmt.Errorf("gave up after 3 attempts: %w", port)
	i.setProcess(protocol.ProcessFailed, i.because(again))
	want(again.Error(), protocol.ReasonPort)
	i.setProcess(protocol.ProcessFailed, "another problem")
	want("another problem", "")
	i.setProcess(protocol.ProcessFailed, i.because(errors.New("one without a code")))
	want("one without a code", "")

	for text, code := range map[string]string{
		restartedForCore:         protocol.ReasonRestartCore,
		restartedForPorts:        protocol.ReasonRestartPorts,
		statusProblem + "EOF":    protocol.ReasonCoreStatus,
		silentProblem + "EOF":    protocol.ReasonCoreSilent,
		logsProblem(needsLogs):   protocol.ReasonLogs,
		"it says: " + needsLogs:  "",
		"the server is too old.": "",
	} {
		i.setProcess(protocol.ProcessStarting, text)
		want(text, code)
	}

	// What tailscaled says belongs to a login only while there is none.
	says := func(text string, state ipn.State) {
		i.notify(ipn.Notify{State: &state}, account.Options{})
		i.notify(ipn.Notify{ErrMessage: &text}, account.Options{})
	}
	says("invalid key", ipn.NeedsLogin)
	want("invalid key", protocol.ReasonLogin)
	says("something else", ipn.Stopped)
	want("something else", "")
	says(needsLogs, ipn.NeedsLogin)
	want(logsProblem(needsLogs), protocol.ReasonLogs)
	i.update(func(v *protocol.Account) { v.Problem = "" })
	i.coreNote, i.id.PID = coreUnknown(errors.New("no file")), 1
	want(i.coreNote, protocol.ReasonCoreUnknown)
}

// Each of these keeps an account from starting. The words stay as they were.
func TestStartProblems(t *testing.T) {
	integ.Need(t)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	for _, c := range []struct {
		name, code string
		change     func(b *byeDPITest)
	}{
		{"port", protocol.ReasonPort, func(b *byeDPITest) { b.i.acc.SocksPort = busy.Addr().(*net.TCPAddr).Port }},
		{"ByeDPI's port", protocol.ReasonPort, func(b *byeDPITest) { b.i.acc.Options.ByeDPIPort = busy.Addr().(*net.TCPAddr).Port }},
		{"program", protocol.ReasonByeDPIProgram, func(b *byeDPITest) { b.i.acc.Options.ByeDPIProgram = filepath.Join(b.dir, "missing.exe") }},
		{"ByeDPI", protocol.ReasonByeDPI, func(b *byeDPITest) { b.i.acc.Options.ByeDPIFlags = "-s99" }},
		{"control password", protocol.ReasonControlPassword, func(b *byeDPITest) {
			b.i.acc.Options = account.Options{ControlProxy: "http://me@h:1", ControlProxySecret: "missing"}
		}},
		{"proxy password", protocol.ReasonProxyPassword, func(b *byeDPITest) { b.i.acc.Options = account.Options{ProxyAuth: "missing"} }},
		{"kill switch", protocol.ReasonKillSwitch, func(b *byeDPITest) {
			b.i.acc.Options = account.Options{KillSwitch: true, KillSwitchAllow: "nonsense"}
		}},
		{"tailscaled", protocol.ReasonCoreStart, func(b *byeDPITest) {
			b.i.acc.Options = account.Options{}
			b.i.cfg.Tailscaled = filepath.Join(b.dir, "no tailscaled")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newByeDPITest(t, "")
			b.i.cfg.Tailscaled = b.o.ByeDPIProgram // the fake
			c.change(b)
			id, err := b.i.launch(b.i.options(), lanGrant{})
			if err == nil {
				id.Stop(0)
				t.Fatal("it has started")
			}
			if got := reason.Of(err); got != c.code {
				t.Errorf("%q, want %q: %v", got, c.code, err)
			}
			if _, err := os.Stat(b.i.pidFile()); err == nil {
				t.Error("there is a process")
			}
		})
	}
}

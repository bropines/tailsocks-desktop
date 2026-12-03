package supervisor

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/byedpitest"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/proxy"
)

// The tests with the real ByeDPI. All connections are on this computer. It
// also gets the variables of a Shadowsocks plugin, which would replace its
// arguments if the layer passed them on.
func newRealByeDPI(t *testing.T, flags string) *byeDPITest {
	integ.Need(t)
	t.Helper()
	program := byedpitest.Program(t)
	b := newByeDPITest(t, flags)
	b.useProgram(program)
	return b
}

func (b *byeDPITest) useProgram(program string) {
	b.t.Helper()
	b.o.ByeDPIProgram = program
	b.i.acc.Options = b.o
	if err := b.store.SetByeDPI(b.i.acc.ID, b.o); err != nil {
		b.t.Fatal(err)
	}
}

// listening are all sockets of the process that others can connect or send to.
func listening(t *testing.T, id proc.ID) (all []string) {
	t.Helper()
	out, err := exec.Command("lsof", "-nP", "-a", "-p", strconv.Itoa(id.PID), "-i", "-Fn").Output()
	if err != nil {
		t.Skipf("NOT CHECKED where ByeDPI listens: lsof: %v", err)
	}
	for line := range strings.Lines(string(out)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "n"); ok && !strings.Contains(name, "->") {
			all = append(all, name)
		}
	}
	return all
}

// through makes an HTTPS request through ByeDPI.
func through(t *testing.T, port int, site *httptest.Server, host string) error {
	t.Helper()
	d, err := proxy.SOCKS5("tcp", addr(port), nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	c := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.(proxy.ContextDialer).DialContext(ctx, network, addr)
		},
	}}
	r, err := c.Get("https://" + net.JoinHostPort(host, sitePort))
	if err != nil {
		return err
	}
	defer r.Body.Close()
	text, err := io.ReadAll(r.Body)
	if err == nil && string(text) != "the site" {
		err = fmt.Errorf("the answer is %q", text)
	}
	return err
}

func newSite(t *testing.T) *httptest.Server {
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "the site")
	}))
	t.Cleanup(site.Close)
	return site
}

func TestRealByeDPILife(t *testing.T) {
	b := newRealByeDPI(t, "")
	p := b.ensure(b.i)
	if v := b.wantState("running", protocol.ByeDPIRunning, ""); !v.BuiltIn || len(v.Ignored) != 0 {
		t.Errorf("%+v", v)
	}
	// The built-in profile cuts the beginning of TLS.
	site := newSite(t)
	if err := through(t, b.o.ByeDPIPort, site, "127.0.0.1"); err != nil {
		t.Error(err)
	}
	// On macOS it says that it is connected, and then ends the connection.
	closed := newSite(t)
	closed.Close()
	if err := through(t, b.o.ByeDPIPort, closed, "127.0.0.1"); err == nil {
		t.Error("a site that does not run answers")
	}
	if code := askUDP(t, b.o.ByeDPIPort); code != 7 {
		t.Errorf("UDP ASSOCIATE: %d, want 7 (not supported)", code)
	}
	if windows {
		t.Log("NOT CHECKED where ByeDPI listens: there is no lsof")
	} else if got, want := listening(t, p.ID), []string{addr(b.o.ByeDPIPort)}; !slices.Equal(got, want) {
		t.Errorf("it listens on %q, want only %q", got, want)
	}

	// What reads a file is left out. ByeDPI itself looks up names and takes
	// only the first address. The site has no IPv6, so localhost needs -X.
	b.o.ByeDPIFlags, b.o.ByeDPINoIPv6 = "-s1 -d1 -H /etc/hosts", true
	last := b.ensure(b.i)
	if last.ID == p.ID || b.runs(p.ID) {
		t.Error("the one with other flags was kept")
	}
	if v := b.wantState("own flags", protocol.ByeDPIRunning, ""); v.BuiltIn || !slices.Equal(v.Ignored, []string{"-H", "/etc/hosts"}) {
		t.Errorf("%+v", v)
	}
	if err := through(t, b.o.ByeDPIPort, site, "localhost"); err != nil {
		t.Errorf("with own flags: %v", err)
	}
	if err := b.i.stopByeDPI(); err != nil || b.runs(last.ID) {
		t.Errorf("it was not ended: %v", err)
	}
	b.wantState("after", protocol.ByeDPIStopped, "")
}

// askUDP returns ByeDPI's answer to UDP ASSOCIATE.
func askUDP(t *testing.T, port int) byte {
	t.Helper()
	c, err := net.Dial("tcp", addr(port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	answer := make([]byte, 4)
	c.Write([]byte{5, 1, 0})
	if _, err := io.ReadFull(c, answer[:2]); err != nil {
		t.Fatal(err)
	}
	c.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0})
	if _, err := io.ReadFull(c, answer); err != nil {
		t.Fatal(err)
	}
	return answer[1]
}

// One from before -U has the same options otherwise.
func TestByeDPIWithUDPIsReplaced(t *testing.T) {
	b := newByeDPITest(t, "")
	first := b.ensure(b.i)
	record, err := os.ReadFile(b.i.byeDPIFile())
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(record), `,"no_udp":true`, "", 1)
	if old == string(record) {
		t.Fatalf("the record: %s", record)
	}
	if err := account.WriteFile(b.i.byeDPIFile(), []byte(old)); err != nil {
		t.Fatal(err)
	}
	if second := b.ensure(b.i); second.ID == first.ID || b.runs(first.ID) {
		t.Error("the old one was kept")
	}
}

func TestRealByeDPIRefusesFlags(t *testing.T) {
	b := newRealByeDPI(t, "-d split")
	b.ensure(b.i)
	if v := b.wantState("running", protocol.ByeDPIRunning, ""); !v.BuiltIn || !slices.Equal(v.Ignored, []string{"-d", "split"}) {
		t.Errorf("%+v", v)
	}
}

// Saved flags of which the layer knows that ByeDPI would never start are not
// tried. If it does not know that, the process is ended, the reason is shown,
// and the number of tries has a limit.
func TestRealByeDPILoops(t *testing.T) {
	oldStart := byeDPIStart
	byeDPIStart = time.Second
	t.Cleanup(func() { byeDPIStart = oldStart })
	b := newRealByeDPI(t, "-o1 -B1")
	b.ensure(b.i)
	if v := b.wantState("saved", protocol.ByeDPIRunning, ""); !v.BuiltIn || !slices.Equal(v.Ignored, []string{"-o1", "-B1"}) {
		t.Errorf("%+v", v)
	}
	if err := b.i.stopByeDPI(); err != nil {
		t.Fatal(err)
	}

	p := byeDPIRun{Want: wantByeDPI(b.o)}
	refused, err := b.i.startByeDPI(b.o.ByeDPIProgram, []string{"-o1", "-B1"}, &p)
	if refused || err == nil || !strings.Contains(err.Error(), "did not answer") || !strings.Contains(err.Error(), "its flags") {
		t.Errorf("the loop: refused %v, %v", refused, err)
	}
	if _, err := os.Stat(b.i.byeDPIFile()); !os.IsNotExist(err) || p.PID != 0 {
		t.Errorf("there is a record: %v, %+v", err, p)
	}
	// Its memory would grow without an end. The port is in its arguments.
	if !windows {
		if out, err := exec.Command("pgrep", "-f", "--", "-p "+strconv.Itoa(b.o.ByeDPIPort)+" ").Output(); err == nil {
			t.Errorf("it still runs: %s", out)
		}
	}
}

// Why byeDPIGrace does not wait for the program of the package on macOS: after
// SIGTERM it is the same process, still listens, and answers. If this fails
// there, byeDPIGrace can be a second again.
func TestRealByeDPISignal(t *testing.T) {
	program := byedpitest.Program(t)
	if windows {
		t.Skip("NOT CHECKED: Windows has no SIGTERM")
	}
	if got := byeDPIGrace(program); got != time.Second {
		t.Errorf("the user's own program gets %v", got)
	}
	b := newByeDPITest(t, "")
	b.i.cfg.Tailscaled = filepath.Join(filepath.Dir(program), "tailscaled") // only for its folder
	if b.i.cfg.bundledByeDPI() != program {
		t.Skipf("NOT CHECKED: %s cannot be the one of a package", program)
	}
	b.useProgram("")
	p := b.ensure(b.i)
	process, err := os.FindProcess(p.PID)
	if err == nil {
		err = process.Signal(syscall.SIGTERM)
	}
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" {
		for end := time.Now().Add(5 * time.Second); b.runs(p.ID); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("it does not end after SIGTERM")
			}
		}
		return
	}
	for range 3 { // each one goes through its loop once more
		if err := greetSOCKS5(b.o.ByeDPIPort); err != nil || !b.runs(p.ID) {
			t.Fatalf("after SIGTERM: %v, runs: %v", err, b.runs(p.ID))
		}
	}
	began := time.Now()
	if err := b.i.stopByeDPI(); err != nil || b.runs(p.ID) {
		t.Errorf("it was not ended: %v", err)
	}
	if took := time.Since(began); took >= time.Second {
		t.Errorf("ending it took %v, so the layer waited for it", took)
	}
}

// loop runs byeDPILoop, which ends with the test.
func (b *byeDPITest) loop(restarts int) (done chan struct{}) {
	b.t.Helper()
	old := byeDPIEvery
	byeDPIEvery = 10 * time.Millisecond
	if err := b.i.acc.Settings.SetRestartLimit(restarts); err != nil {
		b.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(b.t.Context())
	done = make(chan struct{})
	go func() {
		defer close(done)
		b.i.byeDPILoop(ctx, b.o)
	}()
	b.t.Cleanup(func() {
		cancel()
		<-done
		byeDPIEvery = old
	})
	return done
}

func TestRealByeDPICrash(t *testing.T) {
	b := newRealByeDPI(t, "")
	b.loop(5)
	first := b.kill(proc.ID{})
	b.next(first)
	if err := through(t, b.o.ByeDPIPort, newSite(t), "127.0.0.1"); err != nil {
		t.Errorf("after the crash: %v", err)
	}
}

// limited runs the real one with this limit of file descriptors (see ulimit).
func (b *byeDPITest) limited(program, limit string) {
	b.t.Helper()
	path := filepath.Join(b.dir, "limited")
	script := fmt.Sprintf("#!/bin/sh\nulimit %s && exec '%s' \"$@\"\n", limit, program)
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		b.t.Fatal(err)
	}
	b.useProgram(path)
}

// fill opens connections that wait for the first message of SOCKS5. It returns
// those that ByeDPI keeps: an answer shows that it has accepted one, and the
// end that it had no descriptor for it.
func (b *byeDPITest) fill(number int) (kept []net.Conn) {
	b.t.Helper()
	for range number {
		c, err := net.DialTimeout("tcp", addr(b.o.ByeDPIPort), 5*time.Second)
		if err != nil {
			b.t.Fatalf("with %d connections: %v", len(kept), err)
		}
		b.t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(10 * time.Second))
		c.Write([]byte{5, 1, 0}) // the end may come first
		_, err = io.ReadFull(c, make([]byte, 2))
		if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
			b.t.Fatalf("with %d connections: neither an answer nor the end", len(kept))
		}
		if err == nil {
			kept = append(kept, c)
		} else {
			c.Close()
		}
	}
	return kept
}

func (b *byeDPITest) log() string {
	b.t.Helper()
	text, err := os.ReadFile(b.i.ByeDPILog())
	if err != nil {
		b.t.Fatal(err)
	}
	return string(text)
}

// Each connection needs one or two file descriptors, and any program of this
// computer can use them up. This version then only closes the new connections.
// It must stay the same process, and work again as soon as some are free. One
// older than its commit eac5001 ends here.
func TestRealByeDPINoDescriptors(t *testing.T) {
	program := byedpitest.Program(t)
	if windows {
		t.Skip("NOT CHECKED: Windows has no such limit")
	}
	b := newByeDPITest(t, "")
	b.limited(program, "-n 16") // also the hard one, so it cannot raise it
	first := b.ensure(b.i)
	for round := range 2 { // the second one needs its reserve again
		kept := b.fill(20)
		if len(kept) == 0 || len(kept) == 20 {
			t.Fatalf("round %d: it keeps %d of 20 connections, so the limit was not reached", round, len(kept))
		}
		if n := strings.Count(b.log(), "accept: Too many open files"); n < round+1 {
			t.Errorf("round %d: the reason is in the log %d times", round, n)
		}
		if err := through(t, b.o.ByeDPIPort, newSite(t), "127.0.0.1"); err == nil {
			t.Errorf("round %d: CONTROL: there is still a descriptor", round)
		}
		if !b.runs(first.ID) {
			t.Fatalf("round %d: it has ended", round)
		}
		for _, c := range kept {
			c.Close()
		}
		site, err := newSite(t), error(nil)
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if err = through(t, b.o.ByeDPIPort, site, "127.0.0.1"); err == nil {
				break // it has seen that they are closed
			}
		}
		if err != nil {
			t.Fatalf("round %d: it does not work again: %v", round, err)
		}
	}
	if again := b.ensure(b.i); again.ID != first.ID {
		t.Error("it was started again")
	}
}

// Within the hard limit it raises its own one, which is only 256 on macOS.
func TestRealByeDPIRaisesLimit(t *testing.T) {
	program := byedpitest.Program(t)
	if windows {
		t.Skip("NOT CHECKED: Windows has no such limit")
	}
	b := newByeDPITest(t, "")
	b.limited(program, "-S -n 16")
	b.ensure(b.i)
	if kept := b.fill(40); len(kept) != 40 || strings.Contains(b.log(), "Too many open files") {
		t.Errorf("it keeps %d of 40 connections:\n%s", len(kept), b.log())
	}
}

// The new meaning of -W, under its long name: ByeDPI ends a connection whose
// server does not answer the ClientHello.
func TestRealByeDPITLSTimeout(t *testing.T) {
	b := newRealByeDPI(t, "-s1 --tls-timeout=0.2")
	b.ensure(b.i)
	if v := b.wantState("running", protocol.ByeDPIRunning, ""); v.BuiltIn || len(v.Ignored) != 0 {
		t.Errorf("%+v", v)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan int64, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			defer c.Close()
			n, _ := io.Copy(io.Discard, c) // never an answer
			got <- n
		}
	}()
	d, err := proxy.SOCKS5("tcp", addr(b.o.ByeDPIPort), nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	err = tls.Client(c, &tls.Config{ServerName: "example.com"}).Handshake()
	if timeout, ok := err.(net.Error); err == nil || ok && timeout.Timeout() {
		t.Fatalf("ByeDPI did not end the connection: %v", err)
	}
	select {
	case n := <-got:
		if n == 0 {
			t.Error("the server did not get the ClientHello, so something else has ended the connection")
		}
	case <-time.After(10 * time.Second):
		t.Error("the connection to the server is still open")
	}
}

// An older message is not the reason if another process ends without one.
func TestByeDPIOldReason(t *testing.T) {
	b := newByeDPITest(t, "")
	if err := os.MkdirAll(filepath.Dir(b.i.ByeDPILog()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.i.ByeDPILog(), []byte("an older reason\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := b.loop(1)
	b.kill(b.kill(proc.ID{}))
	<-done
	if v := b.wantState("the end", protocol.ByeDPIFailed, "ended by itself"); strings.Contains(v.Problem, "older") {
		t.Errorf("%s", v.Problem)
	}
}

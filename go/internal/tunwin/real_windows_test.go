package tunwin

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/bropines/tailsocks-desktop/go/internal/vmonly"
	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

// These tests are for the kit of the VM test kit (not published) TestReal* only read the
// system, or use a pipe and a child process of their own. TestVM* need the
// flag, the test VM's marker and an administrator.

var vmChanges = flag.Bool(vmonly.Flag, false, "also run the tests that change Windows; only in the disposable test VM")

const childEnv = "TAILSOCKS_TEST_CHILD"

// TestMain lets this program stand in for tailscaled: it ends when its
// standard input closes, or, as "deaf", it does not.
func TestMain(m *testing.M) {
	switch os.Getenv(childEnv) {
	case "wait":
		io.Copy(io.Discard, os.Stdin)
		fmt.Println("the input closed: ending cleanly")
		os.Exit(0)
	case "deaf":
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func me(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid.String()
}

func TestRealSecurity(t *testing.T) {
	read := Windows{}.Security
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	if err := checkChain(cmd, 2, read); err != nil {
		t.Errorf("a program of Windows itself is refused: %v", err)
	}
	mine := filepath.Join(t.TempDir(), "tailscaled.exe")
	if err := os.WriteFile(mine, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := checkChain(mine, 2, read)
	if err == nil && !Elevated() && me(t) != sidSystem {
		t.Error("a file in this user's own folder is accepted as one that only administrators can change")
	}
	t.Logf("%s: %v", mine, err)
	if _, err := read(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("a missing file has security")
	}
	if dir, err := Dir(); err != nil {
		t.Error(err)
	} else {
		t.Logf("the service's folder %s: %v", dir, CheckDir(dir))
	}
}

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

// asOtherUser runs f on a thread that has this user's rights only where they
// are denied. So the access that a pipe gives this user by name does not
// count, and only what it gives to every user does, as for another user. f
// must do its work on this thread.
func asOtherUser(t *testing.T, f func()) {
	t.Helper()
	const maximum = 1 // DISABLE_MAX_PRIVILEGE
	var own, less, thread windows.Token
	check := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("NOT CHECKED: %s: %v", what, err)
		}
	}
	check("OpenProcessToken", windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE, &own))
	defer own.Close()
	user, err := own.GetTokenUser()
	check("GetTokenUser", err)
	disable := windows.SIDAndAttributes{Sid: user.User.Sid}
	if r, _, err := procCreateRestrictedToken.Call(uintptr(own), maximum, 1, uintptr(unsafe.Pointer(&disable)),
		0, 0, 0, 0, uintptr(unsafe.Pointer(&less))); r == 0 {
		check("CreateRestrictedToken", err)
	}
	runtime.KeepAlive(user)
	defer less.Close()
	check("DuplicateTokenEx", windows.DuplicateTokenEx(less, windows.TOKEN_IMPERSONATE|windows.TOKEN_QUERY, nil,
		windows.SecurityImpersonation, windows.TokenImpersonation, &thread))
	defer thread.Close()

	runtime.LockOSThread()
	check("SetThreadToken", windows.SetThreadToken(nil, thread))
	defer func() {
		if err := windows.RevertToSelf(); err != nil {
			panic(err) // nothing else may run on this thread
		}
		runtime.UnlockOSThread()
	}()
	// Windows may silently use less of the token than was asked for. Then
	// the pipe would refuse everything, and that would prove nothing.
	var now windows.Token
	check("OpenThreadToken", windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &now))
	defer now.Close()
	var level, n uint32
	check("the level", windows.GetTokenInformation(now, windows.TokenImpersonationLevel,
		(*byte)(unsafe.Pointer(&level)), uint32(unsafe.Sizeof(level)), &n))
	if level < windows.SecurityImpersonation {
		t.Fatalf("NOT CHECKED: Windows gives the thread only the level %d", level)
	}
	f()
}

// The rights that PipeSDDL gives a user: enough to call, not enough to ask
// for all of "write", which would let them serve the pipe.
//
// Each Accept makes a new instance of the pipe, so whoever serves it needs
// that right. The service has it as the system. Here this user has it by name,
// and the clients are asOtherUser, so for them only the rights of every user
// count.
func TestRealPipeAccess(t *testing.T) {
	sid := me(t)
	if sid == sidSystem {
		t.Skip("NOT CHECKED: the system has all rights on every pipe")
	}
	path := fmt.Sprintf(`\\.\pipe\tailsocks-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	// As PipeSDDL, but without an owner or rights that only an administrator
	// can give. Instead of the administrators, this user may serve it.
	ln, err := listen(path, "D:P(A;;GA;;;SY)(A;;GA;;;"+sid+")(A;;0x12008b;;;AU)")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type result struct {
		p   tunservice.Peer
		err error
		got chan string   // what the client has written, or why that is not known
		end chan struct{} // the client closes it once it has read the answer
	}
	seen := make(chan result, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				if !errors.Is(err, winio.ErrPipeListenerClosed) {
					seen <- result{err: fmt.Errorf("Accept: %w", err)}
				}
				return
			}
			r := result{got: make(chan string, 1), end: make(chan struct{})}
			r.p, r.err = Identify(c)
			seen <- r
			// Like the service, it reads the request first. It also waits
			// until the answer was read: this test is not about a pipe that
			// is closed early, TestRealPipeRefusal is.
			if r.err == nil {
				c.SetDeadline(time.Now().Add(5 * time.Second))
				if line, err := bufio.NewReader(c).ReadString('\n'); err != nil {
					r.got <- fmt.Sprintf("nothing: %v", err)
				} else {
					r.got <- strings.TrimSpace(line)
					fmt.Fprintln(c, "hello")
					select {
					case <-r.end:
					case <-time.After(5 * time.Second):
					}
				}
			}
			c.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// dial also ends when the server has failed, and says why.
	dial := func(what string, connect func(context.Context) (net.Conn, error)) (net.Conn, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		c, err := connect(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			select {
			case r := <-seen:
				t.Fatalf("%s: the server failed: %v", what, r.err)
			default:
			}
		}
		return c, err
	}
	next := func(what string) result {
		t.Helper()
		select {
		case r := <-seen:
			return r
		case <-ctx.Done():
			t.Fatalf("%s: the server saw nobody", what)
			panic("not reached")
		}
	}

	// CONTROL: the server works, and this user's own rights are enough to
	// ask for all of "read and write".
	// The same level for both, so that only the rights differ: with the
	// library's usual level the service cannot see who calls.
	everything := func(ctx context.Context) (net.Conn, error) {
		return winio.DialPipeAccessImpLevel(ctx, path, windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelIdentification)
	}
	c, err := dial("all rights", everything)
	if err != nil {
		t.Fatalf("CONTROL: whoever may serve the pipe does not get all of read and write: %v", err)
	}
	if r := next("all rights"); r.err != nil || r.p.ID != sid || r.p.Admin != Elevated() {
		t.Errorf("CONTROL: the service saw %+v, %v; want %s, administrator %v", r.p, r.err, sid, Elevated())
	} else {
		t.Logf("with this user's own rights the service saw %+v", r.p)
	}
	c.Close()
	// Every other user is refused that, and for no other reason.
	asOtherUser(t, func() {
		c, err = dial("all of read and write", everything)
	})
	if err == nil {
		c.Close()
		next("all of read and write")
		t.Error("a client that asks for all of read and write gets it: users could serve the service's pipe")
	} else if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("all of read and write was not refused, it failed: %v", err)
	}
	t.Logf("all of read and write: %v", err)
	// What our client asks for works, and the service sees who it is.
	asOtherUser(t, func() {
		c, err = dial("ClientAccess", func(ctx context.Context) (net.Conn, error) {
			return winio.DialPipeAccessImpLevel(ctx, path, ClientAccess, winio.PipeImpLevelIdentification)
		})
	})
	if err != nil {
		t.Fatalf("a client with ClientAccess cannot connect: %v", err)
	}
	defer c.Close()
	r := next("ClientAccess")
	if r.err != nil || r.p.ID != sid || r.p.Admin != Elevated() {
		t.Fatalf("the service saw %+v, %v; want %s, administrator %v", r.p, r.err, sid, Elevated())
	}
	t.Logf("with only the rights of every user the service saw %+v", r.p)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintln(c, "status"); err != nil {
		t.Errorf("writing: %v", err)
	}
	if line, err := bufio.NewReader(c).ReadString('\n'); err != nil || strings.TrimSpace(line) != "hello" {
		t.Errorf("reading: %q, %v", line, err)
	}
	select {
	case got := <-r.got:
		if got != "status" {
			t.Errorf("the server read %q, the client wrote \"status\"", got)
		}
	case <-ctx.Done():
		t.Error("the server read nothing")
	}
	// The client can read who made the pipe. Here that is this user, so it
	// is not the service's.
	s, err := pipeSecurityOf(c)
	if err != nil {
		t.Fatalf("the pipe's security cannot be read with ClientAccess: %v", err)
	}
	if err := checkPipe(s); err == nil {
		t.Errorf("a pipe that %s made passes for the service's: %+v", sid, s)
	}
	close(r.end)
	// A client that hides who it is gets nothing.
	var anon net.Conn
	asOtherUser(t, func() {
		anon, err = dial("anonymous", func(ctx context.Context) (net.Conn, error) {
			return winio.DialPipeAccess(ctx, path, ClientAccess)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer anon.Close()
	if r := next("anonymous"); r.err == nil {
		t.Errorf("an anonymous client was taken for %+v", r.p)
	} else if strings.HasPrefix(r.err.Error(), "Accept:") {
		t.Errorf("the server failed: %v", r.err)
	} else {
		t.Logf("an anonymous client: %v", r.err)
	}
}

// closing closes listeners while a client connects and leaves, which is when
// go-winio's Close can wait forever. closeIt returns false if it did.
func closing(t *testing.T, runs int, open func(string) (net.Listener, error), closeIt func(net.Listener) bool) (hung int) {
	t.Helper()
	for run := range runs {
		path := fmt.Sprintf(`\\.\pipe\tailsocks-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
		ln, err := open(path)
		if err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			for {
				c, err := ln.Accept()
				if errors.Is(err, net.ErrClosed) {
					return
				}
				if err == nil {
					c.Close()
				}
			}
		}()
		client := make(chan struct{})
		go func() {
			defer close(client)
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			for range 3 {
				if c, err := winio.DialPipeAccessImpLevel(ctx, path, ClientAccess, winio.PipeImpLevelIdentification); err == nil {
					c.Close()
				}
			}
		}()
		// Another moment in each run.
		time.Sleep(time.Duration(run%20) * 100 * time.Microsecond)
		if !closeIt(ln) {
			hung++
		}
		for what, end := range map[string]chan struct{}{"Accept": ended, "the client": client} {
			select {
			case <-end:
			case <-time.After(10 * time.Second):
				t.Fatalf("run %d: %s goes on after the listener was closed", run+1, what)
			}
		}
	}
	return hung
}

func TestRealPipeClose(t *testing.T) {
	const runs = 400
	access := "D:P(A;;GA;;;SY)(A;;GA;;;" + me(t) + ")"
	closing(t, runs, func(path string) (net.Listener, error) { return listen(path, access) }, func(ln net.Listener) bool {
		done := make(chan struct{})
		var err error
		go func() { err = ln.Close(); close(done) }()
		select {
		case <-done:
			if err != nil {
				t.Errorf("Close: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Close waits for longer than 10 s")
		}
		return true
	})
	// CONTROL: the library's own Close. Whether it hangs depends on the
	// moment. If it does, another Close must end it: the fix relies on that.
	hung := closing(t, runs, func(path string) (net.Listener, error) { return listenRaw(path, access) }, func(ln net.Listener) bool {
		done := make(chan struct{})
		go func() { ln.Close(); close(done) }()
		select {
		case <-done:
			return true
		case <-time.After(time.Second):
		}
		again := make(chan struct{})
		go func() { ln.Close(); close(again) }()
		for _, end := range []chan struct{}{again, done} {
			select {
			case <-end:
			case <-time.After(10 * time.Second):
				t.Fatal("CONTROL: another Close does not end the one that hangs")
			}
		}
		return false
	})
	if hung == 0 {
		t.Logf("NOT CHECKED: the library's own Close did not hang in %d runs, so this does not show that the fix is needed", runs)
	} else {
		t.Logf("the library's own Close hung in %d of %d runs, and another Close ended it each time", hung, runs)
	}
}

// The service may refuse a caller and close the pipe before it has read the
// request. Then writing fails, and the reason must still arrive.
func TestRealPipeRefusal(t *testing.T) {
	sid := me(t)
	path := fmt.Sprintf(`\\.\pipe\tailsocks-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	ln, err := listen(path, "D:P(A;;GA;;;SY)(A;;GA;;;"+sid+")")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	const reason = "too many open requests"
	closed := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			_, err = fmt.Fprintf(c, `{"version":%d,"error":{"code":"busy","message":%q}}`+"\n", tunservice.Version, reason)
			err = errors.Join(err, c.Close())
		}
		closed <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccessImpLevel(ctx, path, ClientAccess, winio.PipeImpLevelIdentification)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("the server: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("the server did not close the pipe")
	}
	// CONTROL: it is closed, so this can't be the usual order.
	if _, err := c.Write([]byte("x")); err == nil {
		t.Error("CONTROL: writing works after the server has closed the pipe, so this shows nothing")
	} else {
		t.Logf("writing after the server has closed the pipe: %v", err)
	}
	resp, err := tunservice.Call(c, tunservice.Request{Method: tunservice.MethodStatus})
	if err != nil || resp.Error == nil || resp.Error.Message != reason {
		t.Errorf("the reason did not arrive: %+v, %v", resp, err)
	}
}

// standIn starts this test program in place of tailscaled.exe.
type standIn struct {
	Windows
	mode  string
	kills atomic.Int32
}

func (h *standIn) Security(string) (Security, error) { return adminsOnly, nil }
func (h *standIn) Environ() []string                 { return append(os.Environ(), childEnv+"="+h.mode) }
func (h *standIn) Kill(id proc.ID) error             { h.kills.Add(1); return h.Windows.Kill(id) }

type noFirewall struct{ Firewall }

// The clean stop: tailscaled's standard input is closed, it ends by itself,
// and nothing ends it by force. Then one that does not listen.
func TestRealLaunchAndStop(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	h := &standIn{mode: "wait"}
	s := NewSystem(self, dir, h, noFirewall{}, t.Logf)
	p, err := s.Start(sidAnn, false, false)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if alive, err := s.Alive(p); err != nil || !alive {
		t.Fatalf("CONTROL: the child does not run: %v, %v", alive, err)
	}
	began := time.Now()
	if err := s.Stop(p); err != nil {
		t.Fatal(err)
	}
	if alive, err := s.Alive(p); err != nil || alive {
		t.Errorf("after Stop: alive %v, %v", alive, err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "tailscaled.log"))
	if h.kills.Load() != 0 || !strings.Contains(string(log), "ending cleanly") {
		t.Errorf("it was ended by force %d times; its output: %q", h.kills.Load(), log)
	}
	t.Logf("the clean stop took %v", time.Since(began))

	h.mode = "deaf"
	if p, err = s.Start(sidAnn, false, false); err != nil {
		t.Fatal(err)
	}
	began = time.Now()
	if err := s.Stop(p); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took < stopGrace || h.kills.Load() != 1 {
		t.Errorf("one that does not listen: stopped after %v, by force %d times", took, h.kills.Load())
	}
	if alive, err := s.Alive(p); err != nil || alive {
		t.Errorf("after the forced stop: alive %v, %v", alive, err)
	}
}

func TestRealOthers(t *testing.T) {
	h := Windows{}
	adapters, err := h.Adapters()
	if err != nil || len(adapters) == 0 {
		t.Errorf("adapters: %v, %v", adapters, err)
	}
	t.Logf("adapters: %q", adapters)
	if runs, err := h.ServiceRuns("Tailscale"); err != nil {
		t.Errorf("the official service: %v", err)
	} else {
		t.Logf("the official service runs: %v", runs)
	}
	if runs, err := h.ServiceRuns("TailSocks-no-such-service"); err != nil || runs {
		t.Errorf("a service that does not exist: %v, %v", runs, err)
	}
	if runs, err := h.ServiceRuns("BFE"); err != nil || !runs {
		t.Errorf("CONTROL: the filtering service of Windows: %v, %v", runs, err)
	}
	daemons, err := h.Daemons()
	if err != nil {
		t.Logf("NOT CHECKED: this user cannot tell which tailscaled.exe has rights: %v", err)
	}
	t.Logf("tailscaled.exe with rights: %+v", daemons)
	others, err := NewSystem("", "", h, noFirewall{}, t.Logf).Others(0)
	t.Logf("other clients: %q, %v", others, err)
}

// The real pipe's access needs an administrator: its owner is the
// administrators' group and its name is below the protected prefix.
func TestVMServicePipe(t *testing.T) {
	if r := vmonly.Refusal(*vmChanges, Elevated()); r != "" {
		t.Skip("NOT CHECKED: " + r)
	}
	path := PipePath + "-test"
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type result struct {
		p   tunservice.Peer
		err error
	}
	seen := make(chan result, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			seen <- result{err: fmt.Errorf("Accept: %w", err)}
			return
		}
		defer c.Close()
		p, err := Identify(c)
		seen <- result{p, err}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := Dial(ctx, path)
	if err != nil {
		select {
		case r := <-seen:
			t.Fatalf("the client refuses the real pipe: %v; the server: %+v, %v", err, r.p, r.err)
		default:
			t.Fatalf("the client refuses the real pipe: %v", err)
		}
	}
	defer c.Close()
	select {
	case r := <-seen:
		if r.err != nil || r.p.ID != me(t) || !r.p.Admin {
			t.Errorf("the service saw %+v, %v; want %s as an administrator", r.p, r.err, me(t))
		}
	case <-ctx.Done():
		t.Fatal("the client connected, but the server saw nobody")
	}
}

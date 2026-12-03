package tunservice

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
	"github.com/google/nftables"
	"github.com/google/nftables/expr"
	"golang.org/x/sys/unix"
)

func TestIdentify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	for range 2 { // the second time there is an old socket
		ln, err := Listen(path)
		ok(t, err)
		ln.(*net.UnixListener).SetUnlinkOnClose(false)
		client, err := net.Dial("unix", path)
		ok(t, err)
		c, err := ln.Accept()
		ok(t, err)
		p, err := Identify(c)
		if want := (Peer{strconv.Itoa(os.Getuid()), os.Getuid() == 0, os.Getpid()}); err != nil || p != want {
			t.Errorf("%+v, %v; want %+v", p, err, want)
		}
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o666 {
			t.Errorf("the socket: %v, %v", fi, err)
		}
		client.Close()
		c.Close()
		ln.Close()
	}
	// The administrators' socket: nobody but its owner, root, can connect.
	ln, err := ListenAdmin(path)
	ok(t, err)
	defer ln.Close()
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the administrators' socket: %v, %v", fi, err)
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	if p, err := Identify(a); err == nil {
		t.Errorf("a connection without a user: %+v", p)
	}
}

func TestCheckUser(t *testing.T) {
	l := &linux{}
	for _, id := range []string{"0", "1000", "4294967294"} {
		ok(t, l.CheckUser(id))
	}
	for _, id := range []string{"", "-1", "01000", "+5", "ann", "../x", "4294967295", "4294967296"} {
		if l.CheckUser(id) == nil {
			t.Errorf("%q was accepted", id)
		}
	}
}

// The program is a script, so nothing here touches the network.
func TestLinuxSystem(t *testing.T) {
	dir := t.TempDir()
	program, out := filepath.Join(dir, "tailscaled"), filepath.Join(dir, "out")
	script := "#!/bin/sh\n{ echo \"$@\"; env; } > '" + out + ".new' && mv '" + out + ".new' '" + out + "'\n" +
		"[ \"$1\" != --cleanup ] || { echo first; echo it broke; exit 3; }\nexec sleep 60\n"
	ok(t, os.WriteFile(program, []byte(script), 0o700))
	t.Setenv("TS_DEBUG_SOMETHING", "1")
	t.Setenv("NOTIFY_SOCKET", "/x")
	sys := NewSystem(program, dir)
	output := func() string {
		t.Helper()
		for range 100 {
			if b, err := os.ReadFile(out); err == nil {
				ok(t, os.Remove(out))
				return string(b)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the program did not run")
		return ""
	}

	if _, err := sys.Start("../x", false, false); err == nil || !IsNotStarted(err) {
		t.Errorf("a bad owner: %v", err)
	}
	if _, err := NewSystem(filepath.Join(dir, "missing"), dir).Start("1000", false, false); err == nil || !IsNotStarted(err) {
		t.Errorf("a missing program: %v", err)
	}
	for _, guard := range []bool{true, false} {
		sys.(RouteChoice).BeforeRoutes(true)       // only for the kill switch
		p, err := sys.Start("1000", guard, !guard) // SSH only in the second round
		ok(t, err)
		t.Cleanup(func() { sys.Stop(p) })
		text := output()
		if strings.Contains(text, "TS_EXIT_GUARD_BEFORE_ROUTES=1\n") != guard {
			t.Errorf("direct dials before the routes: %s", text)
		}
		if !strings.HasPrefix(text, "--tun=tailsocks0 --port=41642 --statedir="+dir+"/users/1000/state --socket=") ||
			strings.Contains(text, "TS_DEBUG_SOMETHING") || strings.Contains(text, "NOTIFY_SOCKET") ||
			strings.Contains(text, "TS_EXIT_GUARD=1\n") != guard || strings.Contains(text, "TS_EXIT_GATE="+AdminSocket+"\n") != guard ||
			!strings.Contains(text, "TS_LOCALAPI_OWNER=1000\n") || strings.Contains(text, "TS_DISABLE_SSH_SERVER=1\n") != guard {
			t.Errorf("started with %s", text)
		}
		old := p
		old.Boot = "another boot"
		if alive, err := sys.Alive(old); alive || err != nil {
			t.Errorf("after a restart of the computer: %v, %v", alive, err)
		}
		ok(t, sys.Stop(old)) // another process must be left alone
		if alive, err := sys.Alive(p); !alive || err != nil {
			t.Errorf("it does not run: %v, %v", alive, err)
		}
		ok(t, sys.Stop(p))
		if alive, err := sys.Alive(p); alive || err != nil {
			t.Errorf("after the stop: %v, %v", alive, err)
		}
	}
	if err := sys.Cleanup(); err == nil || !strings.Contains(err.Error(), "it broke") {
		t.Errorf("Cleanup: %v", err)
	}
	if text := output(); !strings.HasPrefix(text, "--cleanup --tun=tailsocks0 ") {
		t.Errorf("cleaned up with %s", text)
	}
}

// Only root's processes count as a tailscaled with TUN, so this needs root. It
// starts and ends only its own copies of sleep, which change nothing.
func TestLeftovers(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root, such as in the test VM")
	}
	sleep, err := exec.LookPath("sleep")
	ok(t, err)
	b, err := os.ReadFile(sleep)
	ok(t, err)
	dir := t.TempDir()
	ours, other := filepath.Join(dir, "tailscaled"), filepath.Join(dir, "other", "tailscaled")
	ok(t, os.Mkdir(filepath.Dir(other), 0o700))
	ok(t, os.WriteFile(ours, b, 0o700))
	ok(t, os.WriteFile(other, b, 0o700))
	start := func(path string) *exec.Cmd {
		c := exec.Command(path, "600")
		ok(t, c.Start())
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
		return c
	}
	mine, theirs := start(ours), start(other)
	sys := NewSystem(ours, dir)
	var left []Process
	for range 100 { // until both have become the copies
		left, err = sys.Leftovers()
		ok(t, err)
		if len(left) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(left) != 1 || left[0].PID != mine.Process.Pid || left[0].Started == "" || left[0].Boot == "" {
		t.Fatalf("leftovers: %+v, want only process %d", left, mine.Process.Pid)
	}
	go mine.Wait() // or it stays as a zombie, which the next look still lists
	ok(t, sys.Stop(left[0]))
	if left, err := sys.Leftovers(); err != nil || len(left) != 0 {
		t.Errorf("after the stop: %+v, %v", left, err)
	}
	// CONTROL: the same program in another folder is not ours and still runs.
	if err := theirs.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the other program was ended: %v", err)
	}
}

func TestAccount(t *testing.T) {
	l := &linux{}
	if name, err := l.Account("0"); err != nil || name != "root" {
		t.Errorf("root: %q, %v", name, err)
	}
	if name, err := l.Account("4294967000"); err != nil || name != "" {
		t.Errorf("a user that does not exist: %q, %v", name, err)
	}
	if _, err := l.Account("root"); err == nil {
		t.Error("a name was taken for a number")
	}
}

// inNetNS runs f in a new network namespace. Nothing of the computer's own
// network is seen or changed.
func inNetNS(t *testing.T, f func(ns int)) {
	if os.Getuid() != 0 {
		t.Skip("NOT CHECKED: nftables needs root; run this test in the disposable VM")
	}
	done := make(chan error, 1)
	var run func()
	run = func() {
		// The thread stays locked, so Go ends it with the goroutine. It cannot
		// end the main thread, which would stay in the other network, and
		// /proc/self is that one for every later test. So keep it busy here
		// while another thread does it.
		runtime.LockOSThread()
		if unix.Gettid() == os.Getpid() {
			other := make(chan struct{})
			go func() { defer close(other); run() }()
			<-other
			runtime.UnlockOSThread()
			return
		}
		if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
			done <- err
			return
		}
		ns, err := os.Open("/proc/thread-self/ns/net")
		if err != nil {
			done <- err
			return
		}
		defer ns.Close()
		f(int(ns.Fd()))
		done <- nil
	}
	go run()
	ok(t, <-done)
}

// The traffic itself is tested in the VM, see the VM test kit (not published) This is what
// the kernel takes and gives back.
func TestNFT(t *testing.T) {
	inNetNS(t, func(ns int) {
		n := nft{ns: ns}
		want := func(on, lan bool) {
			t.Helper()
			if gotOn, gotLAN, err := n.Blocking(); err != nil || gotOn != on || gotLAN != lan {
				t.Fatalf("Blocking: %v, %v, %v; want %v, %v", gotOn, gotLAN, err, on, lan)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := n.BlockEvents(ctx)
		event := func() {
			t.Helper()
			select {
			case <-events:
			case <-time.After(5 * time.Second):
				t.Fatal("a change was not reported")
			}
		}
		want(false, false)
		ok(t, n.Unblock()) // nothing is there
		for _, lan := range []bool{false, true, true, false} {
			ok(t, n.Block(lan))
			want(true, lan)
			event()
		}

		// What another program can do to it.
		c, err := n.conn()
		ok(t, err)
		chain := &nftables.Chain{Name: blockChain, Table: n.table()}
		rules, err := c.GetRules(n.table(), chain)
		ok(t, err)
		if len(rules) != len(blockRules(false)) {
			t.Fatalf("%d rules, want %d", len(rules), len(blockRules(false)))
		}
		ok(t, c.DelRule(rules[len(rules)-1]))
		ok(t, c.Flush())
		want(false, false)
		event()
		ok(t, n.Block(false))
		c.AddRule(&nftables.Rule{Table: n.table(), Chain: chain, Exprs: []expr.Any{&expr.Verdict{Kind: expr.VerdictAccept}}})
		ok(t, c.Flush())
		want(false, false)
		ok(t, n.Block(false))
		c.FlushChain(chain)
		ok(t, c.Flush())
		want(false, false)
		ok(t, n.Block(true))
		c.FlushRuleset()
		ok(t, c.Flush())
		want(false, false)

		// Another program's table stays as it is.
		other := c.AddTable(&nftables.Table{Name: "other", Family: nftables.TableFamilyINet})
		ok(t, c.Flush())
		ok(t, n.Block(false))
		ok(t, n.Unblock())
		want(false, false)
		tables, err := c.ListTables()
		if err != nil || len(tables) != 1 || tables[0].Name != other.Name {
			t.Errorf("tables after Unblock: %v, %v", tables, err)
		}
	})
}

// TestLab is not a test. The disposable VM has no nft program, so
// the VM test kit (not published) runs this instead, as root and on the VM's real
// network: TUN_LAB=flush-ruleset is what "nft flush ruleset" does to us,
// TUN_LAB=delete-table is the command of LastWay, TUN_LAB=show prints the block.
// TUN_LAB=open-lookup opens the way out of a lookup to the lab's DNS server as
// the service does, and then ends, like a service that has crashed.
func TestLab(t *testing.T) {
	what := os.Getenv("TUN_LAB")
	if what == "" {
		t.Skip("only for prove.sh")
	}
	n := nft{}
	c, err := n.conn()
	ok(t, err)
	switch what {
	case "flush-ruleset":
		c.FlushRuleset()
		ok(t, c.Flush())
	case "delete-table":
		c.DelTable(n.table())
		ok(t, c.Flush())
	case "open-lookup":
		if on, _, err := n.Blocking(); err != nil || !on {
			t.Fatalf("there is no block: %v", err)
		}
		n.lookup = new(atomic.Bool)
		ok(t, n.OpenLookup(false, netask.Network{Servers: []netip.Addr{netip.MustParseAddr("198.51.100.53")}}))
	case "show":
		on, lan, err := n.Blocking()
		t.Logf("the block is complete: %v, with the local network open: %v, error: %v", on, lan, err)
		rules, _ := c.GetRules(n.table(), &nftables.Chain{Name: blockChain, Table: n.table()})
		for _, r := range rules {
			for _, e := range r.Exprs {
				if counter, is := e.(*expr.Counter); is {
					t.Logf("rule %d has dropped %d packets", r.Handle, counter.Packets)
				}
			}
		}
	default:
		t.Fatalf("TUN_LAB=%s?", what)
	}
}

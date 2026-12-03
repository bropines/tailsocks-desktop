package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
)

// These tests run the real tailsocksd and tailscaled, see layertest.

func TestMain(m *testing.M) { layertest.Main(m) }

// cli runs commands in one data folder and keeps all that they print.
type cli struct {
	t   *testing.T
	o   client.Options
	mu  sync.Mutex
	all strings.Builder
}

func newCLI(t *testing.T) *cli { return &cli{t: t, o: layertest.Options(t)} }

func (c *cli) run(in string, args ...string) (code int, out, errOut string) {
	c.t.Helper()
	var o, e bytes.Buffer
	args = append([]string{"--root", c.o.Root, "--tailsocksd", c.o.Program}, args...)
	code = run(c.t.Context(), args, strings.NewReader(in), &o, &e)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.all.WriteString(o.String() + e.String())
	if (code == 0) != (e.Len() == 0) {
		c.t.Errorf("%q ended with %d, but the error output is %q", args, code, &e)
	}
	return code, o.String(), e.String()
}

// ok wants success and the given parts in the output, which it returns.
func (c *cli) ok(args []string, parts ...string) string {
	c.t.Helper()
	code, out, errOut := c.run("", args...)
	if code != 0 {
		c.t.Fatalf("%q ended with %d: %s%s", args, code, out, errOut)
	}
	for _, p := range parts {
		if !strings.Contains(out, p) {
			c.t.Errorf("%q: %q is not in the output:\n%s", args, p, out)
		}
	}
	return out
}

// fails wants an exit code and the given parts in the error output.
func (c *cli) fails(code int, args []string, parts ...string) {
	c.t.Helper()
	got, out, errOut := c.run("", args...)
	if got != code {
		c.t.Errorf("%q ended with %d, want %d: %s%s", args, got, code, out, errOut)
	}
	for _, p := range parts {
		if !strings.Contains(errOut, p) {
			c.t.Errorf("%q: %q is not in the error output:\n%s", args, p, errOut)
		}
	}
}

func (c *cli) add(name, url string) string {
	c.t.Helper()
	c.ok([]string{"accounts", "add", name, "--control-url", url}, "Added:", name)
	var id string
	for _, a := range c.snapshot().Accounts {
		if a.Name == name {
			id = a.ID
		}
	}
	return id
}

func (c *cli) snapshot() (s protocol.Snapshot) {
	c.t.Helper()
	if err := json.Unmarshal([]byte(c.ok([]string{"status", "--json"})), &s); err != nil {
		c.t.Fatal(err)
	}
	return s
}

func (c *cli) account(id string) protocol.Account {
	c.t.Helper()
	a, err := findAccount(c.snapshot().Accounts, id)
	if err != nil {
		c.t.Fatal(err)
	}
	return a
}

// background runs a command until its stop is called, which returns the exit
// code. Its output comes line by line.
func (c *cli) background(args ...string) (lines <-chan string, stop func() int) {
	ctx, cancel := context.WithCancel(c.t.Context())
	r, w := io.Pipe()
	ch, code := make(chan string, 1000), make(chan int, 1)
	go func() {
		defer close(ch)
		for s := bufio.NewScanner(r); s.Scan(); {
			c.mu.Lock()
			c.all.WriteString(s.Text() + "\n")
			c.mu.Unlock()
			ch <- s.Text()
		}
	}()
	go func() {
		n := run(ctx, append([]string{"--root", c.o.Root, "--tailsocksd", c.o.Program}, args...), strings.NewReader(""), w, w)
		w.Close()
		code <- n
	}()
	c.t.Cleanup(cancel)
	return ch, func() int {
		cancel()
		return <-code
	}
}

func (c *cli) line(lines <-chan string, part string) string {
	c.t.Helper()
	limit := time.After(40 * time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				c.t.Fatalf("the output ended without %q", part)
			}
			if strings.Contains(l, part) {
				return l
			}
		case <-limit:
			c.t.Fatalf("a line with %q never came", part)
		}
	}
}

func TestUsage(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{
		{}, {"nonsense"}, {"accounts"}, {"accounts", "list"}, {"accounts", "add"}, {"accounts", "remove"},
		{"status", "x"}, {"status", "--no-such"}, {"exit-node", "a", "b", "c"}, {"login", "--timeout", "0s"},
		{"login", "--auth-key", "tskey-x"}, {"login", "a", "tskey-x"},
	} {
		c.fails(exitUsage, args, "tailsocks help")
	}
	for _, args := range [][]string{{"help"}, {"--help"}, {"login", "-h"}} {
		c.ok(args, "--auth-key-file", "Exit codes:", "  3  ")
	}
	if strings.Contains(c.all.String(), "tskey-x") {
		t.Error("a key that was given as an argument is printed")
	}
}

// quoted is a path as Go's exec errors write it, inside quotes: on Windows its
// backslashes are doubled.
func quoted(path string) string { return strings.Trim(strconv.Quote(path), `"`) }

func TestOff(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{
		{"status"}, {"status", "--json"}, {"status", "--watch"}, {"peers"}, {"exit-node"}, {"accounts", "remove", "x"},
		{"shutdown", "--stop-accounts"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off")
	}
	c.ok([]string{"shutdown"}, "already off")
	if files, err := os.ReadDir(c.o.Root); err != nil || len(files) != 0 {
		t.Errorf("a command that must not start TailSocks made %v, %v", files, err)
	}

	// The program itself: a link to it finds tailsocksd, which outlives it.
	link := filepath.Join(t.TempDir(), "tailsocks")
	if runtime.GOOS == "windows" {
		link += ".exe" // a program without it is not found
	}
	if err := os.Symlink(layertest.CLI, link); err != nil {
		// Windows allows it only in Developer Mode or as admin.
		t.Logf("NOT CHECKED: a link to the program (%v); the program itself instead", err)
		link = layertest.CLI
	}
	out, err := exec.Command(link, "accounts", "add", "one", "--root", c.o.Root).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	c.ok([]string{"status"}, "one", "stopped")

	// Two at the same time, and neither needs to know of the other.
	c.ok([]string{"shutdown"}, "TailSocks is off")
	c.fails(exitNotRunning, []string{"status"}, "TailSocks is off")
	var wg sync.WaitGroup
	for _, name := range []string{"two", "three"} {
		wg.Go(func() {
			if code, out, errOut := c.run("", "accounts", "add", name); code != 0 {
				t.Errorf("adding %s: %s%s", name, out, errOut)
			}
		})
	}
	wg.Wait()
	c.ok([]string{"status"}, "one", "two", "three")

	c.o.Program = filepath.Join(c.o.Root, "none")
	c.ok([]string{"status"}) // needs only the running layer
	c.ok([]string{"shutdown"})
	c.fails(exitFailed, []string{"start", "one"}, "cannot start", quoted(c.o.Program))
	// A layer of the two concurrent adds may still wait for the lock; it must
	// see the user's stop and end before the temporary folder goes, or it
	// would find no mark in an emptied folder.
	waitLayersEnd(t, c.o.Root)
}

// waitLayersEnd waits until the lock of root has stayed free for longer than
// a waiting layer polls for it: such a layer does not hold the lock while it
// polls, so it either takes it, sees the user's stop and ends, or gives up.
func waitLayersEnd(t *testing.T, root string) {
	t.Helper()
	free := time.Now()
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		f, err := lock.Take(filepath.Join(root, "lock"))
		if err == nil {
			f.Close()
			if time.Since(free) > 4*time.Second {
				return
			}
			continue
		}
		free = time.Now()
		if time.Now().After(end) {
			t.Fatalf("a layer still holds the lock of %s: %v", root, err)
		}
	}
}

func TestVersion(t *testing.T) {
	c := newCLI(t)
	path, err := ipc.Path(must(filepath.EvalSymlinks(c.o.Root)), "layer")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	methods := make(chan string, 10)
	go func() { // a layer of another version
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var r protocol.Request
			json.NewDecoder(conn).Decode(&r)
			methods <- r.Method
			answer := `{"id":1,"error":{"code":"protocol_mismatch","message":"I speak 99"}}`
			if r.Method == protocol.MethodShutdown {
				ln.Close()
				answer = `{"id":1,"result":{}}`
			}
			fmt.Fprintln(conn, answer)
			conn.Close()
		}
	}()
	c.fails(exitFailed, []string{"status"}, "I speak 99", "tailsocks shutdown")
	c.fails(exitFailed, []string{"start"}, "I speak 99", "tailsocks shutdown")
	c.ok([]string{"shutdown"}, "TailSocks is off")
	for _, want := range []string{protocol.MethodHello, protocol.MethodHello, protocol.MethodShutdown} {
		if got := <-methods; got != want {
			t.Errorf("the layer got %q, want %q", got, want)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestAccounts(t *testing.T) {
	const key = "tskey-auth-secret-of-this-test"
	ctl1, url1 := layertest.Control(t)
	ctl1.RequireAuth = true
	ctl2, url2 := layertest.Control(t)
	ctl2.RequireAuthKey = key
	// Three exit nodes, two of them with the same first part, and a device
	// with an evil name.
	for _, name := range []string{"berlin.a.example.", "paris.a.example.", "paris.b.example.", "evil\x1b[31m‮.a.example."} {
		old := ctl2.NumNodes()
		ctl2.AddFakeNode()
		for _, n := range ctl2.AllNodes() {
			if n.Name == "" {
				n = n.Clone()
				n.Name = name
				n.Hostinfo = (&tailcfg.Hostinfo{OS: "linux"}).View() // without it tailscaled panics
				if !strings.HasPrefix(name, "evil") {
					n.AllowedIPs = append(n.AllowedIPs, tsaddr.AllIPv4(), tsaddr.AllIPv6())
				}
				ctl2.UpdateNode(n)
			}
		}
		if ctl2.NumNodes() != old+1 {
			t.Fatal("no node was added")
		}
	}

	c := newCLI(t)
	one := c.add("one", url1)
	c.fails(exitFailed, []string{"login"}, "stopped", "tailsocks start "+one)
	c.fails(exitFailed, []string{"up"}, "stopped", "tailsocks start "+one)
	c.fails(exitFailed, []string{"peers"}, "stopped")
	c.ok([]string{"start"}, "one: needs login", "tailsocks login "+one) // the only one
	c.fails(exitFailed, []string{"up"}, "log in to this account first", "needs a login: tailsocks login "+one)
	c.fails(exitFailed, []string{"peers", "--json"}, "needs login")

	// A login with the link.
	watch, stopWatch := c.background("status", "--watch")
	c.line(watch, "needs login")
	login, loginEnd := c.background("login", "one")
	link := c.line(login, url1)
	if !ctl1.CompleteAuth(link) {
		t.Fatalf("the control server does not know the link %q", link)
	}
	c.line(login, "one: connected")
	if code := loginEnd(); code != 0 {
		t.Errorf("the login ended with %d", code)
	}
	c.line(watch, "connected")
	if code := stopWatch(); code != 0 {
		t.Errorf("Ctrl+C ended --watch with %d", code)
	}
	c.fails(exitFailed, []string{"login", "one"}, "needs no login")
	c.ok([]string{"peers", "one"}, "no other devices")
	c.ok([]string{"exit-node", "one"}, "no exit nodes")
	if text := c.ok([]string{"peers", "--json"}); text != "[]\n" {
		t.Errorf("no devices are shown as %q", text)
	}

	// The key: wrong, missing, not only a key, and then right.
	two := c.add("two", url2)
	c.fails(exitUsage, []string{"start"}, one, two) // which one?
	c.ok([]string{"start", "two"}, "two: needs login")
	for in, want := range map[string]string{"": "empty", " \n": "empty", key + "\n" + key: "only", strings.Repeat("k", maxKey+1): "only"} {
		code, _, errOut := c.run(in, "login", "two", "--auth-key-file", "-")
		if code != exitFailed || !strings.Contains(errOut, want) {
			t.Errorf("a wrong key ended with %d: %s, want %q", code, errOut, want)
		}
	}
	c.fails(exitFailed, []string{"login", "two", "--auth-key-file", key}, "cannot read") // it is no file
	c.fails(exitFailed, []string{"login", "two", "--auth-key-file", ""}, "cannot read")  // not the link
	code, out, errOut := c.run("another-key", "login", "two", "--auth-key-file", "-")
	if code != exitFailed || !strings.Contains(errOut, "invalid authkey") {
		t.Errorf("a refused key ended with %d: %s%s", code, out, errOut)
	}
	code, out, errOut = c.run(key+"\n", "login", two, "--auth-key-file=-")
	if code != 0 || out != "two: connected\n" {
		t.Fatalf("the login with a key ended with %d: %s%s", code, out, errOut)
	}

	// Devices and exit nodes.
	waitPeers(t, c, two, 4)
	text := c.ok([]string{"peers", "two"}, "berlin.a.example", "paris.b.example", "evil?[31m?.a.example")
	printable(t, text)
	text = c.ok([]string{"peers", "--json", "two"})
	printable(t, text)
	var nodes []protocol.Node
	if err := json.Unmarshal([]byte(text), &nodes); err != nil || len(nodes) != 4 {
		t.Errorf("the devices as JSON: %v\n%s", err, text)
	}
	text = c.ok([]string{"exit-node", "two"}, "berlin.a.example", "paris.a.example")
	if strings.Contains(text, "evil") || strings.Contains(text, "yes") {
		t.Errorf("wrong exit nodes:\n%s", text)
	}
	c.fails(exitFailed, []string{"exit-node", "two", "paris"}, "more than one", "paris.a.example", "paris.b.example")
	c.fails(exitFailed, []string{"exit-node", "two", "nowhere"}, "no exit node")
	if got := c.account(two).ExitNode; got != "" {
		t.Errorf("a command that failed selected %q", got)
	}
	c.ok([]string{"exit-node", "two", "paris.b.example"}, "two: the exit node is paris.b.example")
	want, err := findExitNode(nodes, "paris.b.example")
	if got := c.account(two).ExitNode; err != nil || got != want.ID {
		t.Errorf("the exit node is %q, want %q, %v", got, want.ID, err)
	}
	c.ok([]string{"exit-node", "two"}, "yes")
	c.ok([]string{"exit-node", "two", "none"}, "no exit node")
	if two := c.account(two); two.ExitNode != "" {
		t.Errorf("the exit node is still %q", two.ExitNode)
	}

	c.ok([]string{"down", "two"}, "two: disconnected")
	c.ok([]string{"down", "two"}, "two: disconnected")
	if a, b := c.account(one), c.account(two); a.State != "Running" || b.State != "Stopped" {
		t.Errorf("after down the accounts are %q and %q", a.State, b.State)
	}
	c.ok([]string{"up", "two"}, "two: connected")

	// The layer ends and the accounts go on. Then a command starts it again.
	pid, addr := c.account(two).PID, c.account(one).SocksAddr
	watch, stopWatch = c.background("status", "--watch", "--json")
	var s protocol.Snapshot
	if err := json.Unmarshal([]byte(c.line(watch, "")), &s); err != nil || len(s.Accounts) != 2 {
		t.Errorf("a line of --watch --json: %v, %+v", err, s)
	}
	c.ok([]string{"shutdown"}, "go on running")
	c.line(watch, "turned off")
	if code := stopWatch(); code != exitNotRunning {
		t.Errorf("--watch ended with %d after the shutdown", code)
	}
	c.ok([]string{"up", "two"}, "two: connected")
	if got := c.account(two).PID; got != pid {
		t.Errorf("the account has process %d, want the old one %d", got, pid)
	}
	c.ok([]string{"stop", "one"}, "one: stopped")
	if conn, err := net.Dial("tcp", addr); err == nil {
		conn.Close()
		t.Error("the proxy of the stopped account answers")
	}

	// Only --yes removes, and only a stopped account.
	c.fails(exitFailed, []string{"accounts", "remove", "two", "--yes"}, "stop the account first")
	code, out, errOut = c.run("", "accounts", "remove", "two")
	if code != exitUsage || !strings.Contains(out, "keys") || !strings.Contains(out, "tailsocks stop "+two) || !strings.Contains(errOut, "--yes") {
		t.Errorf("remove without --yes ended with %d: %s%s", code, out, errOut)
	}
	c.ok([]string{"accounts", "remove", "one", "--yes"}, "one: removed")
	if s := c.snapshot(); len(s.Accounts) != 1 || s.Accounts[0].ID != two {
		t.Errorf("the accounts after the removal: %+v", s.Accounts)
	}

	addr = c.account(two).SocksAddr
	c.ok([]string{"shutdown", "--stop-accounts"}, "so are its accounts")
	if conn, err := net.Dial("tcp", addr); err == nil {
		conn.Close()
		t.Error("an account still runs after the full shutdown")
	}

	// The key is nowhere.
	if strings.Contains(c.all.String(), key) {
		t.Error("the auth key is in the output")
	}
	files := 0
	err = filepath.WalkDir(c.o.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || d.Name() == "lock" {
			return err
		}
		b, err := os.ReadFile(path)
		if bytes.Contains(b, []byte(key)) {
			t.Errorf("the auth key is in %s", path)
		}
		files++
		return err
	})
	if err != nil || files < 4 {
		t.Errorf("read only %d files: %v", files, err)
	}
}

func waitPeers(t *testing.T, c *cli, id string, n int) {
	t.Helper()
	for limit := time.Now().Add(30 * time.Second); len(c.account(id).Peers) != n; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("there are still %d devices, want %d", len(c.account(id).Peers), n)
		}
	}
}

// Nobody opens the link, or the command is interrupted.
func TestLoginEnds(t *testing.T) {
	ctl, url := layertest.Control(t)
	ctl.RequireAuth = true
	c := newCLI(t)
	c.add("one", url)
	c.ok([]string{"start"})
	code, out, errOut := c.run("", "login", "one", "--timeout", "3s")
	if code != exitFailed || !strings.Contains(out, url) || !strings.Contains(errOut, "timeout") || !strings.Contains(errOut, "still works") {
		t.Errorf("a login without the user ended with %d: %s%s", code, out, errOut)
	}
	link := c.account("one").LoginURL
	c.ok([]string{"status"}, link)
	lines, stop := c.background("login")
	c.line(lines, url)
	if code := stop(); code != exitFailed {
		t.Errorf("Ctrl+C ended the login with %d", code)
	}
	c.line(lines, "interrupted")
}

// A tailscaled that cannot start is an error with its reason.
func TestStartFails(t *testing.T) {
	c := newCLI(t)
	id := c.add("one", "http://127.0.0.1:1")
	addr := c.account(id).SocksAddr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c.fails(exitFailed, []string{"start"}, fmt.Sprint(netip.MustParseAddrPort(addr).Port()), "in use")
	c.ok([]string{"status"}, "restarting", "problem:")
	c.ok([]string{"stop"}, "stopped")
}

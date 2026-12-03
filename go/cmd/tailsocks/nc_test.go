package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestSocksTarget(t *testing.T) {
	long := strings.Repeat("a", 255)
	for _, c := range []struct{ host, port, want string }{
		{"pc.example.ts.net", "22", "\x03\x11pc.example.ts.net\x00\x16"},
		{long, "65535", "\x03\xff" + long + "\xff\xff"},
		{"пк", "1", "\x03\x04пк\x00\x01"},
		{"100.64.0.1", "258", "\x01\x64\x40\x00\x01\x01\x02"},
		{"::ffff:1.2.3.4", "1", "\x01\x01\x02\x03\x04\x00\x01"},
		{"fd7a::1", "1", "\x04\xfd\x7a" + strings.Repeat("\x00", 13) + "\x01\x00\x01"},
		{"[fd7a::1]", "1", "\x04\xfd\x7a" + strings.Repeat("\x00", 13) + "\x01\x00\x01"},
		{"pc", "0", ""}, {"pc", "65536", ""}, {"pc", "ssh", ""}, {"pc", "-1", ""},
		{long + "a", "1", ""}, {"a b", "1", ""}, {"a\n", "1", ""}, {"fe80::1%en0", "1", ""},
	} {
		got, err := socksTarget(c.host, c.port)
		if string(got) != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%.30q %q: %q, %v, want %q", c.host, c.port, got, err, c.want)
		}
	}
}

// listen calls serve for each connection, and says how many there were.
func listen(t *testing.T, serve func(net.Conn)) (addr string, count func() int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	conns := make(chan struct{}, 1000)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns <- struct{}{}
			go func() {
				defer c.Close()
				serve(c)
			}()
		}
	}()
	return ln.Addr().String(), func() int { return len(conns) }
}

// expect reads exactly this.
func expect(c net.Conn, want string) error {
	b := make([]byte, len(want))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != want {
		return fmt.Errorf("got %q, %v, want %q", b, err, want)
	}
	return nil
}

func TestSocksErrors(t *testing.T) {
	target, err := socksTarget("pc.example", "22")
	if err != nil {
		t.Fatal(err)
	}
	request := "\x05\x01\x00" + string(target)
	ok := "\x05\x00\x00\x01\x7f\x00\x00\x01\x00\x01"
	secret := credentials{"me", "s3cret"}
	login := "\x01\x02me\x06s3cret"
	for _, c := range []struct {
		name  string
		cred  credentials
		steps []string // what the proxy expects and answers, in turns
		code  int      // 0 is success
		part  string
	}{
		{"works", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, ok + "hello"}, 0, ""},
		{"IPv6 answer", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request,
			"\x05\x00\x00\x04" + strings.Repeat("\x00", 18) + "hello"}, 0, ""},
		{"name in the answer", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x00\x00\x03\x02pc\x00\x01hello"}, 0, ""},
		{"password", secret, []string{"\x05\x01\x02", "\x05\x02", login, "\x01\x00", request, ok + "hello"}, 0, ""},
		{"wrong password", secret, []string{"\x05\x01\x02", "\x05\x02", login, "\x01\x01"}, exitProxy, "refused the password"},
		{"no password", credentials{}, []string{"\x05\x01\x00", "\x05\xff"}, exitProxy, "wants a password"},
		{"password not taken", secret, []string{"\x05\x01\x02", "\x05\x00"}, exitProxy, "does not take a password"},
		{"HTTP", credentials{}, []string{"\x05\x01\x00", "HTTP/1.1 400 Bad Request"}, exitProxy, "no SOCKS5 proxy"},
		{"ends", credentials{}, []string{"\x05\x01\x00", ""}, exitProxy, "no SOCKS5 proxy"},
		{"half an answer", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x00\x00"}, exitProxy, "did not finish"},
		{"half an address", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x00\x00\x01\x7f"}, exitProxy, "did not finish"},
		{"failure", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x01\x00\x01" + strings.Repeat("\x00", 6)}, exitTarget, "offline"},
		{"refused", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x05\x00\x01"}, exitTarget, "refused"},
		{"new error", credentials{}, []string{"\x05\x01\x00", "\x05\x00", request, "\x05\x63\x00\x01"}, exitTarget, "99"},
	} {
		addr, _ := listen(t, func(conn net.Conn) {
			for i := 0; i < len(c.steps); i += 2 {
				if err := expect(conn, c.steps[i]); err != nil {
					t.Errorf("%s: %v", c.name, err)
					return
				}
				io.WriteString(conn, c.steps[i+1])
			}
		})
		conn, err := socksConnect(t.Context(), addr, target, c.cred)
		var nc ncError
		switch {
		case c.code == 0 && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.code == 0:
			if b, err := io.ReadAll(conn); err != nil || string(b) != "hello" {
				t.Errorf("%s: what follows the answer is %q, %v", c.name, b, err)
			}
			conn.Close()
		case !errors.As(err, &nc) || nc.code != c.code || !strings.Contains(err.Error(), c.part) || conn != nil:
			t.Errorf("%s: %v, %v", c.name, conn, err)
		case strings.Contains(err.Error(), "s3cret"):
			t.Errorf("%s: the password is in the error %q", c.name, err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := ln.Addr().String()
	ln.Close()
	var nc ncError
	if _, err := socksConnect(t.Context(), gone, target, credentials{}); !errors.As(err, &nc) || nc.code != exitProxy {
		t.Errorf("without a proxy: %v", err)
	}

	// Ctrl+C while the proxy says nothing.
	silent, _ := listen(t, func(c net.Conn) { io.Copy(io.Discard, c) })
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := socksConnect(ctx, silent, target, credentials{}); err == nil || time.Since(began) > 5*time.Second {
		t.Errorf("interrupted after %v: %v", time.Since(began), err)
	}
}

type closer struct {
	io.Writer
	closed chan struct{}
}

func (c closer) Close() error { close(c.closed); return nil }

func tcp(t *testing.T, addr string) *net.TCPConn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn.(*net.TCPConn)
}

func TestPipeClosesEachSideAlone(t *testing.T) {
	// Our side ends first, and the answer only comes after that.
	addr, _ := listen(t, func(c net.Conn) {
		b, _ := io.ReadAll(c)
		time.Sleep(200 * time.Millisecond)
		fmt.Fprintf(c, "got %s", b)
	})
	var out bytes.Buffer
	if err := pipe(t.Context(), tcp(t, addr), strings.NewReader("all"), &out); err != nil || out.String() != "got all" {
		t.Errorf("%q, %v", &out, err)
	}

	// The other side ends first, and still gets what we send then.
	got := make(chan string, 1)
	addr, _ = listen(t, func(c net.Conn) {
		io.WriteString(c, "bye")
		c.(*net.TCPConn).CloseWrite()
		b, _ := io.ReadAll(c)
		got <- string(b)
	})
	in, inWriter := io.Pipe()
	out.Reset()
	end, ended := make(chan struct{}), make(chan error, 1)
	go func() { ended <- pipe(t.Context(), tcp(t, addr), in, closer{&out, end}) }()
	select {
	case <-end: // the program that reads our output sees the end at once
	case <-time.After(10 * time.Second):
		t.Fatal("the output was not closed")
	}
	if out.String() != "bye" {
		t.Errorf("the output is %q", &out)
	}
	io.WriteString(inWriter, "more")
	select {
	case err := <-ended:
		t.Fatalf("it ended before the input: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	inWriter.Close()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if s := <-got; s != "more" {
		t.Errorf("the other side got %q", s)
	}

	// Ctrl+C ends it although the input does not end.
	ctx, cancel := context.WithCancel(t.Context())
	addr, _ = listen(t, func(c net.Conn) { io.Copy(io.Discard, c) })
	in, _ = io.Pipe()
	go func() { ended <- pipe(ctx, tcp(t, addr), in, io.Discard) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-ended:
		if err == nil {
			t.Error("the interrupted connection ended without an error")
		}
	case <-time.After(5 * time.Second):
		t.Error("it does not end")
	}
}

// ncNetwork is two connected accounts, and the name of the second one's
// device. Only the proxy of the first one can find that name.
func ncNetwork(t *testing.T) (c *cli, one, host string) {
	t.Helper()
	ctl, url := layertest.Control(t)
	c = newCLI(t)
	one = c.add("one", url)
	two := c.add("my two", url)
	for _, id := range []string{one, two} {
		c.ok([]string{"start", id})
		c.ok([]string{"login", id}, "connected")
	}
	const name = "two.nc-test.example"
	node := c.account(two).Self.ID
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == node {
			n.Name = name + "."
			n.Online = new(true)
			ctl.UpdateNode(n)
		}
	}
	for limit := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if peers := c.account(one).Peers; len(peers) == 1 && peers[0].Name == name {
			return c, one, name
		}
		if time.Now().After(limit) {
			t.Fatalf("the name never came: %+v", c.account(one).Peers)
		}
	}
}

func TestNC(t *testing.T) {
	// The server answers only after the end of the data.
	addr, _ := listen(t, func(conn net.Conn) {
		h := sha256.New()
		n, err := io.Copy(h, conn)
		fmt.Fprintf(conn, "%d %x %v", n, h.Sum(nil), err)
	})
	_, port, _ := net.SplitHostPort(addr)
	c, one, host := ncNetwork(t)

	data := make([]byte, 20<<20) // more than all buffers together
	rand.Read(data)
	want := fmt.Sprintf("%d %x <nil>", len(data), sha256.Sum256(data))
	nc := exec.Command(layertest.CLI, "--root", c.o.Root, "nc", one, host, port)
	nc.Stdin = bytes.NewReader(data)
	var errOut bytes.Buffer
	nc.Stderr = &errOut
	out, err := nc.Output()
	if err != nil || string(out) != want || errOut.Len() != 0 {
		t.Errorf("%q, %v, %s, want %q", out, err, &errOut, want)
	}

	for _, args := range [][]string{
		{"nc"}, {"nc", one, host}, {"nc", one, host, "ssh"}, {"nc", one, host, "0"}, {"nc", one, host, port, "x"},
		{"nc", one, host, port, "--password", "s3cret"},
	} {
		c.fails(exitUsage, args, "tailsocks help")
	}
	if strings.Contains(c.all.String(), "s3cret") {
		t.Error("an argument is printed")
	}
	c.fails(exitAccount, []string{"nc", "none", host, port}, "no account")
	c.fails(exitTarget, []string{"nc", one, "no-such-name.invalid", port}, "cannot connect")

	// Nothing may connect directly, whatever state the account is in. This
	// server could be reached without the proxy.
	direct, count := listen(t, func(net.Conn) {})
	directHost, directPort, _ := net.SplitHostPort(direct)
	c.ok([]string{"down", one})
	c.fails(exitAccount, []string{"nc", one, directHost, directPort}, "not connected", "disconnected")
	c.ok([]string{"stop", one})
	c.fails(exitAccount, []string{"nc", one, directHost, directPort}, "not connected", "stopped")
	c.ok([]string{"shutdown"})
	c.fails(exitNotRunning, []string{"nc", one, directHost, directPort}, "TailSocks is off")
	if n := count(); n != 0 {
		t.Errorf("there were %d connections without the proxy", n)
	}
}

// nc gets the proxy password from the layer. Here the proxy of the real
// tailscaled wants it.
func TestNCWithPassword(t *testing.T) {
	const password = "a:secret-of-this-test"
	addr, _ := listen(t, func(conn net.Conn) { io.WriteString(conn, "hello") })
	_, port, _ := net.SplitHostPort(addr)
	c, one, host := ncNetwork(t)

	l, err := client.Connect(t.Context(), c.o)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := protocol.ProxyAuthParams{ID: one, Action: protocol.ProxyAuthSet, User: "user", Password: password}
	if err := l.Call(t.Context(), protocol.MethodAccountProxyAuth, p, nil); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		a := c.account(one)
		if a.Options.ProxyAuth && a.State == "Running" && len(a.Peers) == 1 {
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("the account did not come back: %+v", a)
		}
	}
	target, err := socksTarget(host, port)
	if err != nil {
		t.Fatal(err)
	}
	// The control: without the password the same proxy refuses.
	var e ncError
	if conn, err := socksConnect(t.Context(), c.account(one).SocksAddr, target, credentials{}); !errors.As(err, &e) || e.code != exitProxy {
		if err == nil {
			conn.Close()
		}
		t.Fatalf("without the password: %v, want the proxy's refusal", err)
	}

	nc := exec.Command(layertest.CLI, "--root", c.o.Root, "nc", one, host, port)
	nc.Stdin = strings.NewReader("")
	var errOut bytes.Buffer
	nc.Stderr = &errOut
	if out, err := nc.Output(); err != nil || string(out) != "hello" || errOut.Len() != 0 {
		t.Errorf("%q, %v, %s, want hello", out, err, &errOut)
	}
	if strings.Contains(c.all.String()+strings.Join(nc.Args, " "), password) {
		t.Error("the password is in the output or in the arguments")
	}
}

// TestSSH proves the whole way of the command that the app copies, with the
// real ssh. The server speaks just enough for that.
func TestSSH(t *testing.T) {
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("NOT CHECKED: there is no ssh")
	}
	banner := make(chan string, 1)
	addr, _ := listen(t, func(conn net.Conn) {
		io.WriteString(conn, "SSH-2.0-TailSocksTest\r\n")
		line, _ := bufio.NewReader(conn).ReadString('\n')
		banner <- line
	})
	_, port, _ := net.SplitHostPort(addr)
	c, one, host := ncNetwork(t)

	dir := t.TempDir()
	config := filepath.Join(dir, "config")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(account string) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		// The folders of the test need no quotes; the app's tests have others.
		// ssh runs it with a shell (on Windows the one of Git), which takes a
		// backslash for an escape: so with slashes.
		proxy := fmt.Sprintf("ProxyCommand=%s --root %s nc %s %%h %%p", filepath.ToSlash(layertest.CLI), filepath.ToSlash(c.o.Root), account)
		cmd := exec.CommandContext(ctx, ssh, "-v", "-F", config, "-p", port, "-o", proxy,
			"-o", "UserKnownHostsFile="+filepath.Join(dir, "known_hosts"), "-o", "GlobalKnownHostsFile=/dev/null",
			"-o", "IdentityFile=none", "-o", "IdentityAgent=none", "-o", "BatchMode=yes", host)
		cmd.Env = append(os.Environ(), "SHELL=/bin/sh")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(one)
	if err == nil || !strings.Contains(out, "remote software version TailSocksTest") {
		t.Errorf("ssh did not get to the server: %v\n%s", err, out)
	}
	select {
	case line := <-banner:
		if !strings.HasPrefix(line, "SSH-2.0-OpenSSH") {
			t.Errorf("the server got %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Error("the server got nothing")
	}

	// ssh shows the reason of an error.
	c.ok([]string{"down", one})
	if out, err := run(one); err == nil || !strings.Contains(out, "one is not connected") {
		t.Errorf("without a connection: %v\n%s", err, out)
	}
}

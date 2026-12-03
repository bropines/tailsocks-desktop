package server

import (
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
	"golang.org/x/net/proxy"
	"tailscale.com/ipn"
)

// Without the option nobody can turn it on, and turning it off always works.
func TestManagedNeedsItsOption(t *testing.T) {
	root := t.TempDir()
	s, err := New(Options{Root: root, Tailscaled: tailscaled(t), Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		s.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	c := connect(t, root)
	a := c.add("one", "")
	for _, on := range []bool{true, false} {
		err := c.call(protocol.MethodManagedSet, protocol.ManagedSetParams{ID: a.ID, On: on}, nil)
		if on && (err == nil || !strings.Contains(err.Error(), "cannot be managed yet")) || !on && err != nil {
			t.Errorf("on %v: %v", on, err)
		}
	}
	if s.accounts()[0].Managed {
		t.Error("it is recorded as on")
	}
	c.must(protocol.MethodManagedEnd, struct{}{}, nil)
}

// One account is managed from another, by our own managing side. It needs a
// tailscaled with patches/desktop/99f. All the time a program listens where
// the connections would go without the layer. Once the layer takes them, it
// never gets a byte, also without the layer and while the daemon or the layer
// starts again.
func TestManaged(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, peer := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL)
	device := protocol.DeviceParams{ID: peer.ID, Node: one.Self.ID}

	ln, err := net.Listen("tcp4", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), remote.Port).String())
	if err != nil {
		t.Skipf("NOT CHECKED, another program has the port: %v", err)
	}
	defer ln.Close()
	local := ln.Addr().String()
	var got atomic.Int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				b := make([]byte, 4096)
				n, _ := conn.Read(b)
				got.Add(int64(n))
				io.WriteString(conn, "the program")
			}()
		}
	}()
	asks := func() bool {
		t.Helper()
		return answersPeer(t, peer, atPort(t, one.Self.IPs[0], local), helloHTTP)
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not %s", what)
			}
		}
	}
	program := func(what string) {
		t.Helper()
		until(what+": the control: the program gets something", func() bool {
			got.Store(0)
			return asks() && got.Load() > 0
		})
		got.Store(0)
	}
	nothing := func(what string) {
		t.Helper()
		if n := got.Load(); n != 0 {
			t.Fatalf("%s: the program has got %d bytes", what, n)
		}
	}
	state := func(want string) {
		t.Helper()
		c.until("it is "+want, one.ID, func(a protocol.Account) bool { return a.Managed != nil && a.Managed.State == want })
	}
	set := func(on bool) error {
		return c.call(protocol.MethodManagedSet, protocol.ManagedSetParams{ID: one.ID, On: on}, nil)
	}
	status := func(code string) {
		t.Helper()
		var s protocol.RemoteState
		c.must(protocol.MethodRemoteStatus, device, &s)
		switch {
		case code == "" && (s.Status == nil || s.Refused != nil):
			t.Fatalf("the status: %+v", s.Refused)
		case code != "" && (s.Refused == nil || s.Refused.Code != code):
			t.Fatalf("the status: %+v, want %s", s.Refused, code)
		}
	}
	page := func(code string) (p protocol.ManagedPage) {
		t.Helper()
		c.must(protocol.MethodManagedPage, protocol.ManagedPageParams{ID: one.ID, Code: code}, &p)
		return p
	}
	program("before")

	// Serve comes before us, so it must not have the port.
	lc := localClient(t, l, one.ID)
	serve := func(sc *ipn.ServeConfig) {
		t.Helper()
		if err := lc.SetServeConfig(t.Context(), sc); err != nil {
			t.Fatal(err)
		}
	}
	taken := &ipn.ServeConfig{TCP: map[uint16]*ipn.TCPPortHandler{remote.Port: {TCPForward: "127.0.0.1:1"}}}
	serve(taken)
	if err := set(true); err == nil || !strings.Contains(err.Error(), "Serve") {
		t.Errorf("on with Serve on its port: %v", err)
	}
	state(protocol.ManagedOff)
	serve(new(ipn.ServeConfig))

	if err := set(true); err != nil {
		t.Fatal(err)
	}
	state(protocol.ManagedOpen)
	got.Store(0)
	var probe protocol.RemoteProbe
	c.must(protocol.MethodRemoteProbe, device, &probe)
	if probe.Refused != nil || probe.Pairing {
		t.Fatalf("the probe: %+v", probe)
	}
	var code protocol.ManagedCode
	c.must(protocol.MethodManagedCode, protocol.AccountParams{ID: one.ID}, &code)
	if p := page(code.ID); p.Window == nil || p.Unreachable != "" {
		t.Errorf("the page with a code: %+v", p)
	}
	wrong := "000000"
	if code.Code == wrong {
		wrong = "000001"
	}
	var pair protocol.RemotePair
	c.must(protocol.MethodRemotePair, protocol.RemotePairParams{ID: peer.ID, Node: one.Self.ID, Code: wrong}, &pair)
	if pair.Refused == nil || pair.Refused.Code != protocol.RemoteWrong || pair.AttemptsLeft == nil || *pair.AttemptsLeft != 4 {
		t.Fatalf("a wrong code: %+v", pair)
	}
	c.raw.Reset() // the code was in its answer
	c.must(protocol.MethodRemotePair, protocol.RemotePairParams{ID: peer.ID, Node: one.Self.ID, Code: code.Code}, &pair)
	if pair.Device == nil {
		t.Fatalf("the pairing: %+v", pair.Refused)
	}
	p := page(code.ID)
	if len(p.Devices) != 1 || p.Devices[0].Node != peer.Self.ID || p.Devices[0].Class != pair.Device.Class || p.Window != nil {
		t.Errorf("the page after the pairing: %+v", p)
	}
	c.until("the notice", one.ID, func(a protocol.Account) bool {
		return a.Managed.Paired == 1 && len(a.Managed.Notices) > 0 && a.Managed.Notices[0].Op == protocol.ManagedPaired
	})
	status("")
	nothing("paired")

	// The daemon starts again.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: one.ID}, nil)
	state(protocol.ManagedWaiting)
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID}, nil) // it is still logged in
	c.until("one is up again", one.ID, up)
	state(protocol.ManagedOpen)
	until("reached again", func() bool {
		var s protocol.RemoteState
		c.must(protocol.MethodRemoteStatus, device, &s)
		return s.Status != nil
	})
	nothing("after the daemon was started again")

	// Without a layer nobody answers, and a new one knows the pairing.
	log := l.log.String()
	l.close(t)
	if asks() {
		t.Error("something answers without the layer")
	}
	nothing("without the layer")
	raw := c.raw.String()
	l = start(t, root)
	c = connect(t, root)
	state(protocol.ManagedOpen)
	c.until("peer is up", peer.ID, up)
	status("")
	nothing("after the layer was started again")

	// Nothing that the layer says or stores as the managed side has the token.
	tokens, err := filepath.Glob(filepath.Join(root, "accounts", peer.ID, "remote", "*.json"))
	if err != nil || len(tokens) != 1 {
		t.Fatalf("the managing side has %q, %v", tokens, err)
	}
	b, err := os.ReadFile(tokens[0])
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(b), `"token"`)
	fields := strings.Split(after, `"`)
	if len(fields) < 2 || len(fields[1]) != 43 {
		t.Fatal("the managing side's token is not found, so nothing is checked")
	}
	own, err := os.ReadFile(filepath.Join(root, "accounts", one.ID, "managed.json"))
	if err != nil {
		t.Fatal(err)
	}
	for where, text := range map[string]string{"the log": log + l.log.String(), "the answers": raw + c.raw.String(), "the file": string(own)} {
		if strings.Contains(text, fields[1]) || where != "the file" && strings.Contains(text, code.Code) {
			t.Errorf("%s has the token or the code", where)
		}
	}

	// Serve takes the port without TailSocks.
	lc = localClient(t, l, one.ID)
	serve(taken)
	if p := page(""); !strings.Contains(p.Unreachable, "Serve") {
		t.Errorf("the page does not say it: %+v", p)
	}
	if err := c.call(protocol.MethodManagedCode, protocol.AccountParams{ID: one.ID}, nil); err == nil {
		t.Error("a code that nobody can use")
	}
	serve(new(ipn.ServeConfig))

	// Off ends what is open. Then the port is the program's again.
	socks, err := proxy.SOCKS5("tcp", peer.SocksAddr, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := socks.Dial("tcp", atPort(t, one.Self.IPs[0], local))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	io.WriteString(conn, "GET /v1/hello HTTP/1.1\r\nHost: 100.64.0.1\r\n\r\n")
	if n, err := conn.Read(make([]byte, 4096)); n == 0 || err != nil {
		t.Fatalf("the control: an open connection: %d, %v", n, err)
	}
	nothing("before it is off")
	if err := set(false); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("an open connection goes on: %d, %v", n, err)
	}
	state(protocol.ManagedOff)
	program("off")

	// The pairing is still there, until all of them end.
	if err := set(true); err != nil {
		t.Fatal(err)
	}
	state(protocol.ManagedOpen)
	got.Store(0)
	status("")
	c.must(protocol.MethodManagedEnd, struct{}{}, nil)
	state(protocol.ManagedOff)
	if err := set(true); err != nil {
		t.Fatal(err)
	}
	state(protocol.ManagedOpen)
	status(protocol.RemoteUnauthorized)
	nothing("at the end")
}

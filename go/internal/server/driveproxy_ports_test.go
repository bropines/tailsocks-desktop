package server

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// withoutDaemons is a layer that starts no tailscaled and no tunnel.
func withoutDaemons(t *testing.T) (*layer, *conn) {
	integ.Need(t)
	t.Helper()
	root := t.TempDir()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	if l.s, err = New(Options{Root: root, Tailscaled: program, Logf: l.log.logf, TUN: noTUN()}); err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() { l.close(t) })
	return l, connect(t, root)
}

// The WebDAV proxy and TailCat never get each other's ports, whoever was
// first, and every account's policy closes those of both.
func TestDriveProxyAndTailcatPorts(t *testing.T) {
	l, c := withoutDaemons(t)
	a, b := c.add("Home", ""), c.add("Other", "")
	yes, no := true, false
	tunnelPort, target := localPort(t), localPort(t)
	client := account.Tailcat{ID: account.NewID(), Name: "In", Kind: cat.Client, Forwards: strconv.Itoa(tunnelPort)}
	server := account.Tailcat{ID: account.NewID(), Name: "Out", Kind: cat.Server, Ports: strconv.Itoa(target)}
	for _, n := range []account.Tailcat{client, server} {
		tunnel, err := supervisor.NewTailcat(l.s.tailcat.cfg, n.ID)
		if err != nil {
			t.Fatal(err)
		}
		l.s.mu.Lock()
		err = l.s.putTailcat(n)
		l.s.tailcat.tunnels[n.ID] = tunnel // for the view; nothing starts it
		l.s.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}

	// TailCat was first. A tunnel may also get the port after it was chosen.
	for port, name := range map[int]string{tunnelPort: "In", target: "Out"} {
		for _, n := range []account.Settings{{DrivePort: port}, {DrivePort: port, DriveOn: true}} {
			if err := l.s.recordDriveProxy(a.ID, n); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("port %d of %q: %v", port, name, err)
			}
		}
	}
	real, all, names := l.s.tailcat.ports.Load(), []int{}, map[int]string{}
	for port := range 1 << 16 {
		all = append(all, port)
		names[port] = "Every"
	}
	turnOn := protocol.DriveProxyParams{ID: a.ID, On: &yes}
	for _, p := range []*tailcatPorts{{listens: all, names: names}, {targets: all, names: names}} {
		l.s.tailcat.ports.Store(p)
		if err := l.s.setDriveProxy(t.Context(), turnOn); err == nil || !strings.Contains(err.Error(), "no free port") {
			t.Errorf("it was given a port of a tunnel: %v", err)
		}
	}
	l.s.tailcat.ports.Store(real)
	c.must(protocol.MethodDriveProxy, turnOn, nil) // CONTROL
	c.must(protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: b.ID, On: &yes}, nil)

	// Now the proxy was first. It keeps its port while it is off.
	port := func(id string) int {
		t.Helper()
		for _, a := range l.s.accounts() {
			if a.ID == id && a.Settings.DrivePort != 0 {
				return a.Settings.DrivePort
			}
		}
		t.Fatal("it has no port")
		return 0
	}
	refused := func(port int, why string) {
		t.Helper()
		for _, n := range []account.Tailcat{
			{Kind: cat.Client, Forwards: strconv.Itoa(port) + ":1"}, {Kind: cat.Client, Socks: port},
			{Kind: cat.Server, Ports: strconv.Itoa(port)},
		} {
			n.ID = account.NewID()
			if err := l.s.checkTailcat(n); err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("a tunnel at port %d: %v, want %q", port, err, why)
			}
		}
	}
	first := port(a.ID)
	refused(first, `the WebDAV proxy of the account "Home"`)
	c.must(protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: a.ID, On: &no}, nil)
	refused(first, `the WebDAV proxy of the account "Home"`)

	// No account was ever started here, so the folders may be missing.
	accounts := l.s.accounts()
	strict := protocol.SettingsParams{ID: b.ID, Strict: &yes}
	for _, a := range accounts {
		if err := os.MkdirAll(l.s.cfg.Dir(a.ID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	c.must(protocol.MethodAccountSettings, strict, nil)
	if err := l.s.cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	for _, of := range accounts {
		policy, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(of.ID), "tailnet-reach"))
		if err != nil {
			t.Fatal(err)
		}
		closes := func(port int) bool { return strings.Contains(string(policy), fmt.Sprintf("close tcp %d\n", port)) }
		if !closes(first) || !closes(port(b.ID)) || !closes(tunnelPort) || closes(target) {
			t.Errorf("the policy of %s must close %d, %d and %d, but not the other program's %d:\n%s",
				of.Name, first, port(b.ID), tunnelPort, target, policy)
		}
	}

	// Somebody edited the files, so both have this port. The proxy cannot be
	// turned on, but everything that makes something safer works.
	l.s.tailcat.ports.Store(&tailcatPorts{listens: []int{first, port(b.ID)}, names: map[int]string{first: "Edited", port(b.ID): "Edited"}})
	if err := l.s.setDriveProxy(t.Context(), turnOn); err == nil || !strings.Contains(err.Error(), "Edited") {
		t.Errorf("turned on at a port of a tunnel: %v", err)
	}
	for _, p := range []protocol.DriveProxyParams{{ReadOnly: &yes}, {AllowRedirects: &no, AllowAnyPages: &no}, {On: &no}} {
		p.ID = b.ID
		if err := l.s.setDriveProxy(t.Context(), p); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	l.s.tailcat.ports.Store(real)

	// A port that it had a moment ago may still be in use.
	c.must(protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: a.ID, NewPort: true}, nil)
	if port(a.ID) == first {
		t.Fatal("it has the same port")
	}
	refused(first, "an old proxy")
}

// If it is not known which daemon an account has, also another one, that
// daemon may not follow the policies. So the port stays closed.
func TestDriveProxyNeedsEveryDaemonToFollow(t *testing.T) {
	l, c := withoutDaemons(t)
	a, b := c.add("Home", ""), c.add("Other", "")
	dir := l.s.cfg.Dir(b.ID)
	record := filepath.Join(dir, "process.json")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	yes := true
	err := l.s.setDriveProxy(t.Context(), protocol.DriveProxyParams{ID: a.ID, On: &yes})
	if err == nil {
		t.Fatal("it was opened, although a daemon may not follow the policies")
	}
	p := c.until("failed", a.ID, func(a protocol.Account) bool { return a.DriveProxy.State == protocol.DriveProxyFailed }).DriveProxy
	if !strings.Contains(p.Problem, `"Other"`) || !p.On || p.Addr == "" {
		t.Errorf("%v, %+v", err, p)
	}
	if conn, err := net.Dial("tcp", p.Addr); err == nil {
		conn.Close()
		t.Error("it is open")
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := l.s.setDriveProxy(t.Context(), protocol.DriveProxyParams{ID: a.ID, On: &yes}); err != nil { // CONTROL
		t.Error(err)
	}
}

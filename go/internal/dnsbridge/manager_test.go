package dnsbridge

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// freePort is a port that is free for both UDP and TCP now.
func freePort(t *testing.T) int {
	integ.Need(t)
	t.Helper()
	for range 20 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		ln.Close()
		if udp, err := net.ListenPacket("udp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			udp.Close()
			return port
		}
	}
	t.Fatal("no free port")
	return 0
}

type world struct {
	socks    *fakeSocks
	mu       sync.Mutex
	accounts map[string]bool
	changed  int
}

func (w *world) count() int { w.mu.Lock(); defer w.mu.Unlock(); return w.changed }

func (w *world) remove(id string) {
	w.mu.Lock()
	delete(w.accounts, id)
	w.mu.Unlock()
}

func newManager(t *testing.T, root string) (*Manager, *world) {
	t.Helper()
	w := &world{socks: newFakeSocks(t, tailnetResolver), accounts: map[string]bool{"a1": true, "a2": true}}
	m := Open(root, Host{
		Exists:  func(id string) bool { w.mu.Lock(); defer w.mu.Unlock(); return w.accounts[id] },
		Route:   func(id string) (Route, error) { return Route{Proxy: w.socks.addr(), Key: id}, nil },
		Changed: func() { w.mu.Lock(); w.changed++; w.mu.Unlock() },
	})
	t.Cleanup(m.Close)
	return m, w
}

func set(m *Manager, f func(*protocol.DNSBridgeParams)) error {
	var p protocol.DNSBridgeParams
	f(&p)
	return m.Set(p)
}

func yes() *bool           { v := true; return &v }
func no() *bool            { v := false; return &v }
func str(s string) *string { return &s }
func num(n int) *int       { return &n }

func TestDefaults(t *testing.T) {
	m, _ := newManager(t, t.TempDir())
	v := m.View()
	if v.On || v.State != protocol.DNSBridgeOff || v.Address != "127.0.0.1" || v.Port != 1053 || v.Outside || v.Account != "" {
		t.Errorf("%+v", v)
	}
	if err := m.Start(); err != nil {
		t.Error(err)
	}
	if m.View().State != protocol.DNSBridgeOff {
		t.Error("it listens without being asked to")
	}
}

func TestTurnOnAndOff(t *testing.T) {
	root := t.TempDir()
	m, w := newManager(t, root)
	port := freePort(t)
	if err := m.Set(protocol.DNSBridgeParams{Port: num(port)}); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(protocol.DNSBridgeParams{On: yes()}); err == nil || !strings.Contains(err.Error(), "account") {
		t.Errorf("without an account: %v", err)
	}
	if err := m.Set(protocol.DNSBridgeParams{On: yes(), Account: str("a1")}); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	listen := "127.0.0.1:" + strconv.Itoa(port)
	if v.State != protocol.DNSBridgeOn || v.Listen != listen || v.Account != "a1" || w.count() == 0 {
		t.Fatalf("%+v", v)
	}
	if got := askUDP(t, listen, query(1, "host.ts.net", 0)); rcode(got) != 0 || answers(got) != 1 {
		t.Errorf("%x", got)
	}
	if got := m.View(); got.Queries != 1 || got.Failures != 0 {
		t.Errorf("%+v", got)
	}

	// It is saved: a new manager, as after a restart of the layer, listens again.
	m.Close()
	m2, _ := newManager(t, root)
	if err := m2.Start(); err != nil {
		t.Fatal(err)
	}
	if v := m2.View(); v.State != protocol.DNSBridgeOn || v.Listen != listen {
		t.Errorf("after a restart: %+v", v)
	}
	if err := m2.Set(protocol.DNSBridgeParams{On: no()}); err != nil {
		t.Fatal(err)
	}
	if v := m2.View(); v.State != protocol.DNSBridgeOff || v.Port != port || v.Account != "a1" {
		t.Errorf("off: %+v", v)
	}
	if c, err := net.Dial("tcp", listen); err == nil {
		c.Close()
		t.Error("it still listens")
	}
}

// The port is the user's once the bridge was turned on, and never changes by
// itself. A busy port is an error with its reason, and the settings stay.
func TestBusyPortIsAnError(t *testing.T) {
	root := t.TempDir()
	m, _ := newManager(t, root)
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := blocker.Addr().(*net.TCPAddr).Port
	err = m.Set(protocol.DNSBridgeParams{On: yes(), Account: str("a1"), Port: num(port)})
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("%v", err)
	}
	v := m.View()
	if v.State != protocol.DNSBridgeError || v.Port != port || !v.On || !strings.Contains(v.Problem, strconv.Itoa(port)) {
		t.Errorf("%+v", v)
	}
	saved, err := OpenStore(root).Load()
	if err != nil || saved.Port != port || !saved.On {
		t.Errorf("not saved: %+v, %v", saved, err)
	}
	blocker.Close()
	// Asking again, with nothing changed, tries again on the same port.
	if err := m.Set(protocol.DNSBridgeParams{On: yes()}); err != nil {
		t.Fatalf("%v", err)
	}
	if v := m.View(); v.State != protocol.DNSBridgeOn || v.Port != port || v.Problem != "" {
		t.Errorf("%+v", v)
	}
}

func TestPortStaysTheDefaultUntilChosen(t *testing.T) {
	m, _ := newManager(t, t.TempDir())
	_ = m.Set(protocol.DNSBridgeParams{On: yes(), Account: str("a1")}) // 1053 may be busy here
	saved, err := m.store.Load()
	if err != nil || saved.Port != DefaultPort {
		t.Errorf("%+v, %v", saved, err)
	}
}

func TestWrongSettings(t *testing.T) {
	m, _ := newManager(t, t.TempDir())
	for what, p := range map[string]protocol.DNSBridgeParams{
		"unknown account": {Account: str("nobody")},
		"hostname":        {Address: str("example.com")},
		"zone":            {Address: str("fe80::1%en0")},
		"port 0":          {Port: num(0)},
		"port 70000":      {Port: num(70000)},
	} {
		err := m.Set(p)
		var bad *BadError
		if err == nil || !asBad(err, &bad) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if got := m.View(); got.Account != "" || got.Address != "127.0.0.1" || got.Port != 1053 {
		t.Errorf("something changed: %+v", got)
	}
	if err := m.Set(protocol.DNSBridgeParams{Address: str("localhost")}); err != nil || m.View().Address != "127.0.0.1" {
		t.Errorf("localhost: %v %+v", err, m.View())
	}
}

func asBad(err error, target **BadError) bool {
	b, ok := err.(*BadError)
	*target = b
	return ok
}

// Another address than this computer's is the user's choice, and is said so.
// Nothing opens: this only looks at the settings.
func TestOutside(t *testing.T) {
	for address, want := range map[string]bool{
		"": false, "127.0.0.1": false, "127.5.5.5": false, "::1": false,
		"0.0.0.0": true, "192.168.1.5": true, "100.64.0.1": true, "::": true, "fd00::1": true,
	} {
		if got := (Settings{Address: address}).Outside(); got != want {
			t.Errorf("%q: %v", address, got)
		}
	}
	m, _ := newManager(t, t.TempDir())
	if err := m.Set(protocol.DNSBridgeParams{Address: str("192.168.1.5")}); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); !v.Outside || v.State != protocol.DNSBridgeOff {
		t.Errorf("%+v", v)
	}
}

// A file that cannot be read is not "off": it is said, and nothing listens.
func TestDamagedFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "dns-bridge.json"), []byte("{nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ := newManager(t, root)
	if err := m.Start(); err == nil {
		t.Error("no error")
	}
	if v := m.View(); v.State != protocol.DNSBridgeError || v.Problem == "" {
		t.Errorf("%+v", v)
	}
	if err := m.Set(protocol.DNSBridgeParams{Port: num(freePort(t))}); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); v.State != protocol.DNSBridgeOff || v.Problem != "" {
		t.Errorf("after writing it anew: %+v", v)
	}
}

// An account that is removed makes the answers SERVFAIL, and the problem shows.
func TestAccountGone(t *testing.T) {
	m, w := newManager(t, t.TempDir())
	port := freePort(t)
	if err := m.Set(protocol.DNSBridgeParams{On: yes(), Account: str("a1"), Port: num(port)}); err != nil {
		t.Fatal(err)
	}
	listen := "127.0.0.1:" + strconv.Itoa(port)
	w.remove("a1")
	if got := askUDP(t, listen, query(1, "host.ts.net", 0)); rcode(got) != rcodeServFail {
		t.Errorf("%x", got)
	}
	if v := m.View(); v.State != protocol.DNSBridgeOn || !strings.Contains(v.Problem, "gone") || v.Failures != 1 {
		t.Errorf("%+v", v)
	}
	_, conns, stray := w.socks.seen()
	if conns != 0 || len(stray) != 0 {
		t.Error("the proxy was used for an account that is gone")
	}
}

// Another account is used for the next query: the listener is opened again.
func TestChangeAccount(t *testing.T) {
	m, _ := newManager(t, t.TempDir())
	port := freePort(t)
	if err := m.Set(protocol.DNSBridgeParams{On: yes(), Account: str("a1"), Port: num(port)}); err != nil {
		t.Fatal(err)
	}
	if err := m.Set(protocol.DNSBridgeParams{Account: str("a2")}); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); v.State != protocol.DNSBridgeOn || v.Account != "a2" {
		t.Errorf("%+v", v)
	}
	if got := askUDP(t, "127.0.0.1:"+strconv.Itoa(port), query(1, "a.ts.net", 0)); answers(got) != 1 {
		t.Errorf("%x", got)
	}
}

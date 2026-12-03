package server

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// through asks the SOCKS5 proxy at target, from the node of a peer, to connect
// to dest. It returns the proxy's answer, or -1 if there is none.
func through(t *testing.T, peer protocol.Account, target, dest string) int {
	t.Helper()
	conn, err := net.DialTimeout("tcp", peer.HTTPAddr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	b := make([]byte, 4096)
	ask := func(text string) string {
		conn.Write([]byte(text))
		n, _ := conn.Read(b)
		return string(b[:n])
	}
	if got := ask("CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n"); !strings.Contains(got, " 200") {
		return -1
	}
	if ask(helloSOCKS) != "\x05\x00" {
		return -1
	}
	host, port, _ := net.SplitHostPort(dest)
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	got := ask("\x05\x01\x00\x03" + string(rune(len(host))) + host + string([]byte{byte(n >> 8), byte(n)}))
	if len(got) < 2 {
		return -1
	}
	return int(got[1])
}

// The settings for the tailnet work without a restart. An open proxy leads
// neither to this computer itself nor to the proxies of another account.
func TestOpenToTailnet(t *testing.T) {
	_, controlURL := control(t)
	_, otherURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, peer, other := loggedIn(c, "one", controlURL), loggedIn(c, "peer", controlURL), loggedIn(c, "other", otherURL)
	web := service(t)
	_, webPort, _ := net.SplitHostPort(web)
	ip := one.Self.IPs[0]
	socks, proxy := atPort(t, ip, one.SocksAddr), atPort(t, ip, one.HTTPAddr)
	set := func(p protocol.SettingsParams) {
		t.Helper()
		p.ID = one.ID
		c.must(protocol.MethodAccountSettings, p, nil)
		time.Sleep(1500 * time.Millisecond) // tailscaled trusts the old ones for a second
	}
	on, off, ports, none := true, false, webPort, ""

	wantClosed(t, "by default", peer, one, web, one, peer, other)
	if s := one.Settings; s == nil || s.ManagedPortOpen == nil || *s.ManagedPortOpen || *s != (protocol.Settings{RestartLimit: 5, ManagedPortOpen: s.ManagedPortOpen}) {
		t.Fatalf("not the defaults: %+v", s)
	}

	set(protocol.SettingsParams{OpenSocks: &on})
	if !answersPeer(t, peer, socks, helloSOCKS) || answersPeer(t, peer, proxy, helloHTTP) {
		t.Error("only SOCKS5 must be open")
	}
	// The control: the same proxy does connect to a device of its tailnet.
	if got := through(t, peer, socks, atPort(t, peer.Self.IPs[0], web)); got != 0 {
		t.Fatalf("the open proxy does not work: %d", got)
	}
	for _, dest := range []string{
		web, other.SocksAddr, other.HTTPAddr,
		net.JoinHostPort("localhost", webPort), atPort(t, "localhost", other.SocksAddr),
		atPort(t, ip, other.SocksAddr), atPort(t, ip, other.HTTPAddr),
	} {
		if got := through(t, peer, socks, dest); got == 0 {
			t.Errorf("the open proxy leads to %s", dest)
		}
	}
	for _, addr := range []string{other.SocksAddr, other.HTTPAddr} {
		if answersPeer(t, peer, atPort(t, ip, addr), helloHTTP) {
			t.Errorf("a proxy of another account is open: %s", addr)
		}
	}

	set(protocol.SettingsParams{OpenSocks: &off, Strict: &on})
	if answersPeer(t, peer, atPort(t, ip, web), helloHTTP) || answersPeer(t, peer, socks, helloSOCKS) {
		t.Error("something is open in strict mode")
	}
	set(protocol.SettingsParams{OpenPorts: &ports})
	if !answersPeer(t, peer, atPort(t, ip, web), helloHTTP) {
		t.Error("the port in the list is closed")
	}

	// Nothing wrong gets through, and then nothing changes.
	_, otherPort, _ := net.SplitHostPort(other.SocksAddr)
	tooMany := 100
	for _, wrong := range []protocol.SettingsParams{
		{}, {OpenPorts: new("web")}, {OpenPorts: &otherPort}, {Strict: &off, RestartLimit: &tooMany},
	} {
		wrong.ID = one.ID
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountSettings, wrong)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountSettings, protocol.SettingsParams{ID: "none", Strict: &on})
	want := protocol.Settings{RestartLimit: 5, Strict: true, OpenPorts: webPort}
	if a := c.account(one.ID); a.Settings.ManagedPortOpen == nil || *a.Settings.ManagedPortOpen || func() bool { want.ManagedPortOpen = a.Settings.ManagedPortOpen; return *a.Settings != want }() || a.PID != one.PID {
		t.Errorf("%+v, process %d, was %d", a.Settings, a.PID, one.PID)
	}

	set(protocol.SettingsParams{Strict: &off, OpenPorts: &none})
	wantClosed(t, "taken back", peer, one, web, one, peer, other)
}

func TestRestartLimitAndPort(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	// Nothing listens there, and the daemon asks nobody else.
	a := c.add("a", "https://127.0.0.1:1")
	a = c.start(a.ID)
	log := filepath.Join(l.s.cfg.Dir(a.ID), "logs", "tailscaled.log")
	const knob = "TS_FORCE_NOISE_443"
	lines := func() int {
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(b), knob)
	}
	first := lines()
	if first == 0 {
		t.Error("by default tailscaled did not get " + knob)
	}
	on, one := true, 1
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, ControlPort80: &on}, nil)
	b := c.until("port 80", a.ID, func(b protocol.Account) bool {
		return b.Process == protocol.ProcessRunning && b.PID != a.PID && b.Options.ControlPort80
	})
	if got := lines(); got != first {
		t.Errorf("with port 80 tailscaled got %s", knob)
	}

	// One restart, then the user decides.
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, RestartLimit: &one}, nil)
	if d := c.until("the limit", a.ID, func(d protocol.Account) bool { return d.Settings.RestartLimit == 1 }); d.PID != b.PID {
		t.Errorf("the limit restarted tailscaled: %d, was %d", d.PID, b.PID)
	}
	kill(t, b.PID)
	d := c.until("the first restart", a.ID, func(d protocol.Account) bool {
		return d.Process == protocol.ProcessRunning && d.PID != b.PID
	})
	kill(t, d.PID)
	c.until("the end", a.ID, func(d protocol.Account) bool {
		return d.Process == protocol.ProcessFailed && strings.Contains(d.Problem, "gave up after 2 attempts")
	})

	// They are kept, and a daemon from before the port setting starts again.
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, ControlPort80: new(bool)}, nil)
	e := running(c, a.ID)
	l.close(t)
	pid := filepath.Join(l.s.cfg.Dir(a.ID), "process.json")
	text, err := os.ReadFile(pid)
	old := strings.Replace(string(text), `,"port_443":true`, "", 1)
	if err != nil || old == string(text) {
		t.Fatalf("%s: %s, %v", pid, text, err)
	}
	if err := account.WriteFile(pid, []byte(old)); err != nil {
		t.Fatal(err)
	}
	start(t, root)
	f := connect(t, root).until("a new daemon", a.ID, func(f protocol.Account) bool {
		return f.Process == protocol.ProcessRunning
	})
	if f.PID == e.PID || f.Settings.RestartLimit != 1 {
		t.Errorf("process %d, was %d, with %+v", f.PID, e.PID, f.Settings)
	}
}

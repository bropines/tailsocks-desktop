package server

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"tailscale.com/net/lanaddr"
)

// notHere is an address that this computer does not have, on an interface that
// does not exist. So the real tailscaled never opens anything in a network.
var notHere = lanaddr.Address{Interface: "nosuch0", Addr: netip.MustParseAddr("192.168.213.77")}

// runDaemon runs tailscaled until it ends or its SOCKS5 proxy listens at addr.
func runDaemon(t *testing.T, socks, addr string, env ...string) (listens bool, log string) {
	t.Helper()
	dir := tempRoot(t)
	socket, err := ipc.Path(dir, "0123456789ab")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	args := []string{"--tun=userspace-networking", "--port=0", "--statedir=" + dir, "--socket=" + socket, "--socks5-server=" + socks}
	if runtime.GOOS == "windows" {
		args = append(args, "--windows-mode=dev") // as the supervisor does, or it only takes a pipe of administrators
	}
	c := exec.CommandContext(ctx, tailscaled(t), args...)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	c.Env = append(os.Environ(), "TS_LOGS_DIR="+dir, "TS_NO_LOGS_NO_SUPPORT=true", "TS_DISABLE_PORTMAPPER=1",
		"TS_TAILNET_REACH_FILE="+filepath.Join(dir, "none"), "TS_UDP_RELAYS="+filepath.Join(dir, "relays."))
	c.Env = append(c.Env, env...)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	defer func() { c.Process.Kill(); <-ended }()
	for {
		select {
		case <-ended:
			return false, out.String()
		case <-ctx.Done():
			return false, "it neither ended nor listened"
		case <-time.After(20 * time.Millisecond):
			if dials(addr) {
				return true, ""
			}
		}
	}
}

// The real tailscaled does not start with a proxy at an address that is not
// loopback, nor for the local network without a password. The controls are
// the same starts, at 127.0.0.1 and with the password.
func TestLANDaemonRefuses(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := ln.Addr().String()
	ln.Close()
	_, port, _ := net.SplitHostPort(free)
	lan := `TS_LAN_PROXY={"addresses":[{"interface":"nosuch0","address":"192.168.213.77"}],"nodes":"/none"}`
	for _, tt := range []struct {
		name, socks string
		env         []string
		why         string
	}{
		// The controls come first: they end the test if they do not listen.
		{"control", free, nil, ""},
		{"control with LAN", free, []string{lan, "TS_SOCKS5_USER=a", "TS_SOCKS5_PASS=secret"}, ""},
		{"all addresses", "0.0.0.0:" + port, nil, "it takes only a loopback address"},
		{"all addresses, IPv6", "[::]:" + port, nil, "it takes only a loopback address"},
		{"no address", ":" + port, nil, "it takes only a loopback address"},
		{"all addresses with a password", "0.0.0.0:" + port, []string{"TS_SOCKS5_USER=a", "TS_SOCKS5_PASS=secret"}, "it takes only a loopback address"},
		{"LAN without a password", free, []string{lan}, "only with a password"},
		{"LAN with only a name", free, []string{lan, "TS_SOCKS5_USER=a"}, "only with a password"},
		{"LAN at all addresses", free, []string{strings.Replace(lan, "192.168.213.77", "0.0.0.0", 1), "TS_SOCKS5_PASS=secret"}, "also those of VPNs"},
	} {
		listens, log := runDaemon(t, tt.socks, free, tt.env...)
		if tt.why == "" && !listens {
			t.Fatalf("CONTROL: %s: tailscaled does not even listen here, so this shows nothing:\n%s", tt.name, log)
		}
		if listens != (tt.why == "") || !strings.Contains(log, tt.why) {
			t.Errorf("%s: listens: %v, log:\n%s", tt.name, listens, log)
		}
		if strings.Contains(log, "secret") {
			t.Errorf("%s: the password is in the log", tt.name)
		}
	}
}

func closedBecause(why string) func(protocol.Account) bool {
	return func(a protocol.Account) bool {
		return up(a) && a.LAN != nil && len(a.LAN.Addresses) == 1 &&
			a.LAN.Addresses[0].State == protocol.LANClosed && a.LAN.Addresses[0].Why == why
	}
}

// The layer with the real tailscaled: nothing without a password, the state
// is what tailscaled says, and a new tailscaled opens nothing by itself.
func TestLANWithDaemon(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := loggedIn(c, "one", controlURL)
	if a.LAN != nil {
		t.Errorf("at first: %+v", a.LAN)
	}
	var got protocol.LANAddresses
	c.must(protocol.MethodLANAddresses, protocol.AccountParams{ID: a.ID}, &got)
	if got.Offers == nil {
		t.Error("the list is null")
	}

	here := []protocol.LANAddress{{Interface: notHere.Interface, Address: notHere.Addr.String()}}
	open := protocol.LANParams{ID: a.ID, Addresses: &here}
	if why := c.wantCode(protocol.CodeState, protocol.MethodAccountLAN, open); !strings.Contains(why, "only with a password") {
		t.Errorf("without a password: %s", why)
	}
	yes := true
	c.wantCode(protocol.CodeState, protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID, Return: &yes})
	auth := protocol.ProxyAuth{User: "someone", Password: "a:secret"}
	set := protocol.ProxyAuthParams{ID: a.ID, Action: protocol.ProxyAuthSet, User: auth.User, Password: auth.Password}
	c.must(protocol.MethodAccountProxyAuth, set, nil)
	a = restarted(c, a)
	for _, bad := range []protocol.LANAddress{
		here[0], // it is not offered
		{Interface: "en0", Address: "0.0.0.0"}, {Interface: "en0", Address: "127.0.0.1"},
		{Interface: "en0", Address: "100.64.0.1"}, {Interface: "en0", Address: "x"}, {Interface: "", Address: "192.168.1.1"},
	} {
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID, Addresses: &[]protocol.LANAddress{bad}})
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID})
	for _, bad := range []protocol.LANParams{
		{Close: []string{here[0].Address}, Addresses: &here},
		{Close: []string{here[0].Address}, Return: &yes},
		{Close: []string{here[0].Address}, ThisComputer: &yes},
		{Close: []string{"x"}}, {Close: []string{}},
	} {
		bad.ID = a.ID
		c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLAN, bad)
	}
	// This is how a layer that does not know a field refuses it.
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountLAN, map[string]any{"id": a.ID, "only_newer": []string{here[0].Address}})

	// Past the list of offers, as if the network had changed just then.
	i, err := l.s.instance(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	addrs := []lanaddr.Address{notHere}
	change := func(c supervisor.LANChange) {
		t.Helper()
		err := i.SetLAN(c, func([]lanaddr.Address) error { return nil }, func(o account.Options) error {
			return l.s.record(a.ID, func() error { return l.s.store.SetOptions(a.ID, o) })()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	change(supervisor.LANChange{Addresses: &addrs})
	a = c.until("tailscaled says that the address is not there", a.ID, closedBecause(protocol.LANWhyAddress))
	if s := a.LAN.Addresses[0]; s.LANAddress != here[0] || !strings.Contains(s.Reason, "does not have the address") {
		t.Errorf("the state: %+v", s)
	}
	c.until("the warning of tailscaled", a.ID, func(a protocol.Account) bool {
		for _, h := range a.Health {
			if strings.Contains(h.Text, "closed there") {
				return true
			}
		}
		return false
	})
	if status := askHTTP(t, a.HTTPAddr, http.MethodGet, "http://127.0.0.1:1/", nil); status != http.StatusProxyAuthRequired {
		t.Errorf("the proxy at 127.0.0.1 without the password: %d", status)
	}
	if status := askHTTP(t, a.HTTPAddr, http.MethodGet, "http://127.0.0.1:1/", &auth); status == http.StatusProxyAuthRequired {
		t.Error("the proxy at 127.0.0.1 does not take the password")
	}
	nodes, err := os.ReadFile(filepath.Join(root, "own-nodes"))
	if err != nil || !strings.Contains(string(nodes), "nodekey:") || !strings.Contains(string(nodes), " "+a.ID+"\n") {
		t.Errorf("the list of this computer's nodes: %q, %v", nodes, err)
	}

	// After a stop by the user, the next tailscaled is not told to open it.
	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
	c.until("stopped", a.ID, func(a protocol.Account) bool {
		return a.LAN != nil && a.LAN.Addresses[0].Why == protocol.LANWhyStopped
	})
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	a = c.until("a new start", a.ID, closedBecause(protocol.LANWhyRestarted))

	// The control: with "return" it is, as tailscaled's own answer shows.
	change(supervisor.LANChange{Return: &yes})
	a = c.until("with return", a.ID, closedBecause(protocol.LANWhyAddress))
	if !a.LAN.Return {
		t.Error("return is not shown")
	}

	// The next layer finds the same daemon and asks it again.
	l.close(t)
	l = start(t, root)
	c = connect(t, root)
	if b := c.until("the next layer", a.ID, closedBecause(protocol.LANWhyAddress)); b.PID != a.PID {
		t.Errorf("tailscaled was restarted: %d, was %d", b.PID, a.PID)
	}

	// Closing another one leaves the process alone. Closing this one turns all
	// of it off, with a new process that was told to open nothing.
	c.must(protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID, Close: []string{"192.168.213.78"}}, nil)
	if b := c.account(a.ID); b.PID != a.PID || b.LAN == nil {
		t.Errorf("another address was closed: %+v", b)
	}
	c.must(protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID, Close: []string{here[0].Address}}, nil)
	a = c.until("closed", a.ID, func(b protocol.Account) bool { return up(b) && b.PID != a.PID && b.LAN == nil })
	if i, err = l.s.instance(a.ID); err != nil {
		t.Fatal(err)
	}
	change(supervisor.LANChange{Addresses: &addrs, Return: &yes})
	a = c.until("open again", a.ID, closedBecause(protocol.LANWhyAddress))

	// Without the password it is off, in the same step.
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: a.ID, Action: protocol.ProxyAuthClear}, nil)
	for _, saved := range l.s.store.List() {
		if saved.Options.LAN != "" || saved.Options.LANReturn || saved.Options.ProxyAuth != "" {
			t.Errorf("saved: %+v", saved.Options)
		}
	}
	a = c.until("a new process without it", a.ID, func(b protocol.Account) bool { return up(b) && b.PID != a.PID && b.LAN == nil })
	for _, h := range a.Health {
		if strings.Contains(h.Text, "closed there") {
			t.Errorf("there is still a warning: %s", h.Text)
		}
	}
	c.must(protocol.MethodAccountLAN, protocol.LANParams{ID: a.ID, Addresses: &[]protocol.LANAddress{}}, nil) // already off
}

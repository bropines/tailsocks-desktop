package server

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Something may still listen on the port of an account that is removed. That
// never blocks the removal, and the port stays closed to the tailnets of the
// other accounts, also after a crash of the layer. No daemon runs here.
func TestRemovedPortsStayClosed(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	one, two := c.add("one", "http://127.0.0.1:1"), c.add("two", "http://127.0.0.1:1")
	// An account without a folder has no daemon, and gets no policy.
	if err := os.MkdirAll(l.s.cfg.Dir(two.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	_, socks, _ := net.SplitHostPort(one.SocksAddr)
	_, http, _ := net.SplitHostPort(one.HTTPAddr)
	closed := func(when string, want bool) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(l.s.cfg.Dir(two.ID), "tailnet-reach"))
		if err != nil {
			t.Fatal(err)
		}
		for _, port := range []string{socks, http} {
			if got := strings.Contains(string(b), "close tcp "+port+"\n"); got != want {
				t.Errorf("%s: port %s is closed: %v, want %v", when, port, got, want)
			}
		}
	}

	other, err := net.Listen("tcp", one.HTTPAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	why := c.wantCode(protocol.CodeFailed, protocol.MethodAccountRemove, protocol.AccountParams{ID: one.ID})
	if !strings.Contains(why, "the account is removed") || !strings.Contains(why, http) || strings.Contains(why, socks) {
		t.Errorf("the answer: %s", why)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountStart, protocol.AccountParams{ID: one.ID})
	closed("after the removal", true)
	c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountSettings, protocol.SettingsParams{ID: two.ID, OpenPorts: &http})
	// CONTROL: with free ports a removal has nothing to say.
	three := c.add("three", "http://127.0.0.1:1")
	c.must(protocol.MethodAccountRemove, protocol.AccountParams{ID: three.ID}, nil)

	// The last layer crashed before it had deleted the folder with the keys.
	l.close(t)
	keys := filepath.Join(l.s.cfg.Dir(one.ID), "state")
	if err := os.MkdirAll(keys, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(l.s.cfg.Dir(two.ID), "tailnet-reach")); err != nil {
		t.Fatal(err)
	}
	l = start(t, root)
	closed("with the next layer", true)
	if _, err := os.Stat(filepath.Dir(keys)); !os.IsNotExist(err) {
		t.Errorf("the folder of the removed account is still there: %v", err)
	}
	if _, err := os.Stat(l.s.cfg.Dir(two.ID)); err != nil {
		t.Errorf("CONTROL: the folder of the other account: %v", err)
	}

	// One port is free: the rest stays. Then the other one is free too.
	kept := func(port string) bool {
		return slices.ContainsFunc(l.s.closedPorts(), func(p account.ClosedPort) bool {
			return p.Account == one.ID && strconv.Itoa(p.Port) == port
		})
	}
	number := func(port string) int {
		n, err := strconv.Atoi(port)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if !kept(socks) || !kept(http) {
		t.Fatalf("kept closed: %+v", l.s.closedPorts())
	}
	l.s.giveUp([]int{number(socks)})
	if kept(socks) || !kept(http) {
		t.Errorf("after one is free: %+v", l.s.closedPorts())
	}
	l.s.giveUp([]int{number(http)})
	if kept(http) {
		t.Errorf("after both are free: %+v", l.s.closedPorts())
	}
	closed("after both are free", false)
}

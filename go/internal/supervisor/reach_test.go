package supervisor

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
)

func TestUpdateReach(t *testing.T) {
	integ.Need(t)
	one := account.Account{ID: "aaaaaaaaaaaa", SocksPort: 41001, HTTPPort: 41002, Enabled: true}
	two := account.Account{ID: "bbbbbbbbbbbb", SocksPort: 41003, HTTPPort: 41004} // not enabled
	accounts := []account.Account{one, two}
	var closed []account.ClosedPort
	c := &Config{Root: t.TempDir(), Accounts: func() []account.Account { return accounts }, Closed: func() []account.ClosedPort { return closed }}
	if err := os.MkdirAll(c.Dir(one.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	want := func(lines string) {
		t.Helper()
		b, err := os.ReadFile(c.reachFile(one.ID))
		_, got, _ := strings.Cut(string(b), "\n") // without the comment
		if err != nil || got != lines {
			t.Errorf("the policy is %q, %v, want %q", got, err, lines)
		}
	}
	update := func() {
		t.Helper()
		if err := c.UpdateReach(); err != nil {
			t.Fatal(err)
		}
	}
	update()
	want("mode default\nclose tcp 41001\nclose tcp 41002\nclose tcp 41003\nclose tcp 41004\n")
	if _, err := os.Stat(c.Dir(two.ID)); !os.IsNotExist(err) {
		t.Errorf("a folder was made for an account that never ran: %v", err)
	}

	// An account starts only after the others have certainly read the change.
	if err := os.MkdirAll(c.Dir(two.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	i := &Instance{cfg: c, acc: two}
	began := time.Now()
	if err := i.closeToTailnet(two.Options); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took < time.Second {
		t.Errorf("a changed policy was waited for only %v", took)
	}
	began = time.Now()
	if err := i.closeToTailnet(two.Options); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(began); took > reachDelay/2 {
		t.Errorf("nothing changed, but the start took %v", took)
	}

	// The next layer has nothing to write, but the last one may have crashed
	// right after it wrote: the first start waits, the next one does not.
	next := &Config{Root: c.Root, Accounts: c.Accounts}
	if err := next.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	for _, waits := range []bool{true, false} {
		began = time.Now()
		if err := (&Instance{cfg: next, acc: two}).closeToTailnet(two.Options); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(began); waits != (took > reachDelay/2) {
			t.Errorf("after a new layer began, a start took %v, want it to wait: %v", took, waits)
		}
	}

	// What a crashed daemon left goes, but nothing of the other accounts.
	stale, used := c.relaysPrefix(two.ID)+"5000", c.relaysPrefix(one.ID)+"5001"
	for _, f := range []string{stale, used} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Not while something has one of the account's ports: it may be a daemon
	// without a record, and its UDP ports must stay closed.
	ln, err := net.Listen("tcp", addr(two.HTTPPort))
	if err != nil {
		t.Skipf("NOT CHECKED: port %d is not free here: %v", two.HTTPPort, err)
	}
	err = i.closeToTailnet(two.Options)
	ln.Close()
	if _, serr := os.Stat(stale); err != nil || serr != nil {
		t.Errorf("with a port in use: %v, the relay: %v", err, serr)
	}
	if err := i.closeToTailnet(two.Options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the relay of a crashed daemon is still there: %v", err)
	}
	if _, err := os.Stat(used); err != nil {
		t.Errorf("the relay of another account: %v", err)
	}

	// The account is removed. Its ports stay closed until they are given up,
	// but a proxy of another program there is not ours.
	accounts = accounts[:1]
	closed = []account.ClosedPort{{Port: two.SocksPort, Account: two.ID}, {Port: two.HTTPPort, Account: two.ID}}
	update()
	want("mode default\nclose tcp 41001\nclose tcp 41002\nclose tcp 41003\nclose tcp 41004\n")
	if ports := c.proxyPorts(); len(ports) != 2 {
		t.Errorf("our own proxies: %v", ports)
	}
	closed = nil
	update()
	want("mode default\nclose tcp 41001\nclose tcp 41002\n")
}

package server

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TestTaildropWatch checks patch 94 with the real daemons: the sender ends
// without a word while it sends, and with the option on the receiver the file
// can be sent again. Without the option the name stays busy for hours, so the
// layer gives up after three minutes; see the VM test kit (not published) That takes too
// long for a control here. A sender that comes back answers the first probe
// with a reset. One that never answers, and one that is only slow, are in the
// core's tests (feature/taildrop/tailsocks_watch_sender_test.go): stopping a
// whole tailscaled would stop its TCP too.
func TestTaildropWatch(t *testing.T) {
	root, l, c, all := nodes(t, "one", "two")
	one, two := all[0], all[1]
	on := true
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: two.ID, TaildropWatch: &on}, nil)
	c.until("two runs with the option", two.ID, func(a protocol.Account) bool {
		return a.PID != two.PID && a.Options.TaildropWatch && up(a)
	})
	ready := func(pid int) {
		t.Helper()
		c.until("one can send", one.ID, func(a protocol.Account) bool {
			return a.PID != pid && up(a) && len(a.Peers) == 1 && a.Peers[0].Taildrop == protocol.TaildropAvailable
		})
	}
	ready(0)

	big := bigFile(t, filepath.Join(t.TempDir(), "big.bin"), scaled(512<<20))
	want := sum(t, big)
	id := c.send(one, two, big)[0]
	c.underway(one, id)
	pid := c.account(one.ID).PID
	kill(t, pid)
	c.untilSend(one, id, protocol.SendFailed)
	ready(pid)

	began, busy := time.Now(), false
	c.must(protocol.MethodTaildropRetry, protocol.TaildropSendID{ID: one.ID, Send: id}, nil)
	for {
		// Not the snapshot's first state, which may be from before the retry.
		s := sendOf(l.s.instances[one.ID].View(), id)
		busy = busy || s.Busy
		if s.State == protocol.SendDone {
			break
		}
		if s.State == protocol.SendFailed || time.Since(began) > 4*time.Minute {
			t.Fatalf("after %v it is %+v", time.Since(began), s)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !busy {
		t.Error("the name was never busy, so this did not need the option")
	}
	t.Logf("sent after %v", time.Since(began))
	// A new client, because c has all the events of the transfer to read.
	if f := connect(t, root).untilReceived(two, 1); sum(t, f[0].Path) != want {
		t.Error("the file is damaged")
	}
}

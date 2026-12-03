package server

import (
	"slices"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (c *conn) speed(id string) protocol.SpeedReading {
	c.t.Helper()
	var r protocol.SpeedReading
	c.must(protocol.MethodAccountSpeed, protocol.AccountParams{ID: id}, &r)
	if r.Problem != "" {
		c.t.Fatalf("no reading: %s", r.Problem)
	}
	return r
}

func allWays(b protocol.SpeedBytes) int64 { return b.Direct + b.Relay + b.PeerRelay + b.Other }

func (c *conn) history(id string) (kinds []string, all []protocol.HistoryEvent) {
	c.t.Helper()
	var h protocol.History
	c.must(protocol.MethodAccountHistory, protocol.AccountParams{ID: id}, &h)
	for _, e := range h.Events {
		kinds = append(kinds, e.Kind)
	}
	return kinds, h.Events
}

// What the real tailscaled counts, with traffic of a known size.
//
// A full packet of WireGuard has 1280 bytes of IP and 32 of its own. Without
// the headers of IP and TCP (with its timestamps), 1228 bytes of that are from
// the page, so there are 6.8% more. The rest up to 10% is for packets that are
// not full, the answers of TCP, the headers of HTTP, packets that are sent
// again, and keepalives. A packet that is also sent through the relay would
// count twice, so the way must be direct before.
func TestSpeed(t *testing.T) {
	n := newNetwork(t)
	one, two := n.one.ID, n.two.ID
	n.c.untilTraffic("a direct way", one, n.two.Self.ID, 30*time.Second, func(d protocol.DeviceTraffic) bool {
		n.get()
		return d.Path == protocol.PathDirect
	})

	const pages = 10
	sent, received := n.c.speed(two), n.c.speed(one)
	for range pages {
		if err := n.get(); err != nil {
			t.Fatal(err)
		}
	}
	receivedLater, sentLater := n.c.speed(one), n.c.speed(two)
	const least, most = pages * pageSize, pages * pageSize * 110 / 100
	for what, got := range map[string]int64{
		"received": allWays(receivedLater.Rx) - allWays(received.Rx),
		"sent":     allWays(sentLater.Tx) - allWays(sent.Tx),
	} {
		t.Logf("%s %d bytes for %d, %.2f%% more", what, got, least, float64(got-least)*100/least)
		if got < least || got > most {
			t.Errorf("%s %d bytes, not %d to %d", what, got, least, most)
		}
	}
	if got := receivedLater.Rx.Direct - received.Rx.Direct; got < least {
		t.Errorf("%d bytes came directly: %+v, %+v", got, received.Rx, receivedLater.Rx)
	}
	for _, r := range []protocol.SpeedReading{received, receivedLater} {
		t.Logf("read within %d µs", r.Within)
		if r.Within <= 0 || r.Within > 100_000 {
			t.Errorf("it took too long to say anything exact: %+v", r)
		}
	}
	if received.Clock != receivedLater.Clock || received.Run != receivedLater.Run || received.Sleeps != receivedLater.Sleeps ||
		received.At >= receivedLater.At || sent.Run == received.Run {
		t.Errorf("the readings are %+v and %+v, of the other account %+v", received, receivedLater, sent)
	}

	// Without traffic there are only small messages, such as the last
	// handshake and keepalives. The first seconds still have the end of TCP.
	quiet := func() (bytes, micros int64) {
		first := n.c.speed(one)
		last := first
		for last.At-first.At < 3_000_000 {
			time.Sleep(50 * time.Millisecond)
			last = n.c.speed(one)
		}
		return allWays(last.Rx) - allWays(first.Rx) + allWays(last.Tx) - allWays(first.Tx), last.At - first.At
	}
	var bytes, micros int64
	for range 10 {
		if bytes, micros = quiet(); bytes <= 1000 {
			break
		}
	}
	t.Logf("idle: %d bytes in %d ms", bytes, micros/1000)
	if bytes > 1000 {
		t.Errorf("%d bytes in %d ms without traffic", bytes, micros/1000)
	}

	n.c.must(protocol.MethodAccountSet, protocol.SetParams{ID: one, Connected: new(false)}, nil)
	n.c.until("disconnected", one, func(a protocol.Account) bool { return a.State == "Stopped" })
	var r protocol.SpeedReading
	n.c.must(protocol.MethodAccountSpeed, protocol.AccountParams{ID: one}, &r)
	if r != (protocol.SpeedReading{Problem: protocol.SpeedNotConnected}) {
		t.Errorf("while it is disconnected: %+v", r)
	}
	if again := n.c.speed(two); again.Run != sent.Run {
		t.Errorf("the other account: %+v, %+v", sent, again)
	}
	n.c.wantCode(protocol.CodeNotFound, protocol.MethodAccountSpeed, protocol.AccountParams{ID: "none"})
	n.c.wantCode(protocol.CodeNotFound, protocol.MethodAccountHistory, protocol.AccountParams{ID: "none"})
}

func TestSpeedThroughRelay(t *testing.T) {
	n := newNetwork(t, "TS_DEBUG_ALWAYS_USE_DERP=1")
	if err := n.get(); err != nil {
		t.Fatal(err)
	}
	const pages = 10
	before := n.c.speed(n.one.ID)
	for range pages {
		if err := n.get(); err != nil {
			t.Fatal(err)
		}
	}
	after := n.c.speed(n.one.ID)
	const least, most = pages * pageSize, pages * pageSize * 110 / 100
	got := after.Rx.Relay - before.Rx.Relay
	t.Logf("through the relay: %d bytes for %d, %.2f%% more", got, least, float64(got-least)*100/least)
	if got < least || got > most || after.Rx.Direct != before.Rx.Direct {
		t.Errorf("through the relay: %+v, %+v", before.Rx, after.Rx)
	}
}

// The daemon outlives the layer, and nothing else of both does.
func TestSpeedAndHistoryOfAnotherLayer(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a, never := c.add("one", controlURL), c.add("two", controlURL)
	if kinds, _ := c.history(a.ID); len(kinds) != 0 {
		t.Errorf("before the start: %q", kinds)
	}
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID}, nil)
	c.until("up", a.ID, up)
	first := c.speed(a.ID)
	kinds, all := c.history(a.ID)
	if len(kinds) < 3 || kinds[0] != protocol.HistoryConnecting || all[0].Seen ||
		!slices.Contains(kinds, protocol.HistoryNeedsYou) || slices.Contains(kinds, protocol.HistoryUnknown) {
		t.Errorf("its start: %+v", all)
	}

	l.close(t)
	start(t, root)
	c = connect(t, root)
	c.until("found", a.ID, up)
	again := c.speed(a.ID)
	// Both layers are in this process here, so they have the same clock.
	if again.Run != first.Run || allWays(again.Rx) < allWays(first.Rx) {
		t.Errorf("the same tailscaled with another layer: %+v, %+v", first, again)
	}
	if kinds, all = c.history(a.ID); len(all) == 0 || !all[0].Seen || slices.Contains(kinds, protocol.HistoryConnecting) {
		t.Errorf("this layer only saw that it was connected: %+v", all)
	}

	c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: a.ID}, nil)
	if kinds, all = c.history(a.ID); kinds[len(kinds)-1] != protocol.HistoryStopped || slices.Contains(kinds, protocol.HistoryUnknown) {
		t.Errorf("a stop is not unknown: %+v", all)
	}
	c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: a.ID}, nil)
	c.until("up again", a.ID, up)
	if last := c.speed(a.ID); last.Run == again.Run || last.Clock != again.Clock {
		t.Errorf("another tailscaled with the same layer: %+v, %+v", again, last)
	}
	// The layer looks at its start whether something runs that should not.
	if _, all := c.history(never.ID); len(all) != 1 || all[0].Kind != protocol.HistoryStopped || !all[0].Seen {
		t.Errorf("the account that never ran: %+v", all)
	}
}

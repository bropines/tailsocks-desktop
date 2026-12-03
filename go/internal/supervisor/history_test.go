package supervisor

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/health"
	"tailscale.com/ipn"
)

const (
	online     = protocol.HistoryConnected
	trouble    = protocol.HistoryTrouble
	connecting = protocol.HistoryConnecting
	stopped    = protocol.HistoryStopped
	failed     = protocol.HistoryFailed
	unknown    = protocol.HistoryUnknown
)

// at is so many seconds after the start, on both clocks.
func at(seconds float64) moment {
	us := int64(seconds * 1e6)
	return moment{mono: us, unix: 1_790_000_000_000_000 + us}
}

// jump moves only the computer's clock.
func (m moment) jump(d time.Duration) moment {
	m.unix += d.Microseconds()
	return m
}

func event(kind string) protocol.HistoryEvent { return protocol.HistoryEvent{Kind: kind} }

// line is the history as kinds with their seconds after the start. An event
// that was only seen has a question mark.
func (h *history) line() string {
	var all []string
	for _, e := range h.events {
		seen := ""
		if e.Seen {
			seen = "?"
		}
		all = append(all, strings.TrimSpace(fmt.Sprintf("%d %s%s %s", e.At/1000-1_790_000_000, e.Kind, seen, e.ExitNode)))
	}
	return strings.Join(all, ", ")
}

func (h *history) want(t *testing.T, what, want string) {
	t.Helper()
	if got := h.line(); got != want {
		t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

func TestHistoryHasOnlyChanges(t *testing.T) {
	h := history{fresh: true}
	for n, kind := range []string{connecting, connecting, online, online, trouble} {
		h.add(at(float64(n)), event(kind))
	}
	h.want(t, "changes", "0 connecting, 2 connected, 4 trouble")

	h = history{}
	h.add(at(1), event(unknown))
	h.want(t, "nothing is known yet", "")
	for _, kind := range []string{stopped, failed} {
		first := history{fresh: true}
		first.add(at(1), event(kind))
		first.want(t, "it may have been so for long", "1 "+kind+"?")
	}
	h.add(at(2), event(online))
	h.add(at(3), protocol.HistoryEvent{Kind: online, ExitNode: "n1"})
	h.add(at(4), protocol.HistoryEvent{Kind: trouble, ExitNode: "n1"})
	h.add(at(5), protocol.HistoryEvent{Kind: trouble})
	h.want(t, "found, with exit nodes", "2 connected?, 3 connected n1, 4 trouble n1, 5 trouble")
}

// Android's tests of the same: a process that died, a steady connection and a
// stop. Here these are a sleep of the computer, a layer that was paused, and
// looks that came.
func TestHistoryWithNobodyWatching(t *testing.T) {
	watched := func(until int) *history {
		h := &history{fresh: true}
		h.add(at(0), event(online))
		for second := 10; second <= until; second += 10 {
			h.look(at(float64(second)), event(online))
		}
		return h
	}
	h := watched(6 * 3600)
	h.add(at(6*3600+5), event(trouble))
	h.want(t, "steady", "0 connected, 21605 trouble")

	// On macOS and Linux only the computer's clock goes on in a sleep. The
	// first one to notice can be a look, or an event.
	asleep := at(105).jump(time.Hour)
	h = watched(100)
	h.look(asleep, event(online))
	h.want(t, "a look after a sleep", "0 connected, 100 unknown, 3705 connected?")
	h = watched(100)
	h.add(asleep, event(trouble))
	h.want(t, "an event after a sleep", "0 connected, 100 unknown, 3705 trouble?")

	// If both go on, it was too long, or the clocks of lanaddr noticed it.
	h = watched(100)
	h.look(at(3700), event(online))
	h.want(t, "nobody looked for an hour", "0 connected, 100 unknown, 3700 connected?")
	h = watched(100)
	short := at(105)
	short.sleeps = 1
	h.look(short, event(online))
	h.want(t, "a short sleep", "0 connected, 100 unknown, 105 connected?")

	h = watched(100)
	h.look(at(144), event(online))
	h.look(at(154).jump(4*time.Second), event(online))
	h.look(at(164).jump(time.Second), event(online))
	h.want(t, "small differences", "0 connected")

	// A clock that was set back: nothing old has a right time any more.
	h = watched(100)
	h.add(at(105), event(trouble))
	h.look(at(110).jump(-time.Hour), event(trouble))
	h.want(t, "a clock set back", "-3490 trouble?")
	h.look(at(120).jump(-2*time.Hour), event(trouble))
	h.want(t, "again, long after the start", "-7080 trouble?")
	h.add(at(121).jump(-2*time.Hour-2*time.Second), event(online))
	h.want(t, "a little back", "-7080 trouble?, -7080 connected")

	// A stop lasts whoever watches.
	h = watched(100)
	h.add(at(105), event(stopped))
	h.add(at(9000), event(connecting))
	h.want(t, "after a stop", "0 connected, 105 stopped, 9000 connecting")
}

// The bus ends with its process, which is not the same as not knowing.
func TestHistoryOfTheEndOfTheBus(t *testing.T) {
	for _, c := range []struct {
		next  string
		after float64
		want  string
	}{
		{failed, 0.1, "0 connected, 5 failed"},
		{stopped, 5, "0 connected, 5 stopped"},
		{stopped, 11, "0 connected, 5 unknown, 16 stopped?"}, // it may have ended long before
		{online, 0.1, "0 connected, 5 unknown, 5 connected?"},
	} {
		h := history{fresh: true}
		h.add(at(0), event(online))
		h.add(at(5), event(unknown))
		h.add(at(5+c.after/2), event(unknown))
		h.add(at(5+c.after), event(c.next))
		h.want(t, c.next, c.want)
	}
	// The end of a sleep is not the end of the bus.
	h := history{fresh: true}
	h.add(at(0), event(online))
	h.add(at(1).jump(time.Hour), event(unknown))
	h.add(at(2).jump(time.Hour), event(failed))
	h.want(t, "failed after a sleep", "0 connected, 0 unknown, 3602 failed?")
}

func TestHistoryHasALimit(t *testing.T) {
	h := history{}
	for n := range 4 * protocol.HistoryEvents {
		h.add(at(float64(n)), event([]string{online, trouble}[n%2]))
		if len(h.events) > protocol.HistoryEvents || cap(h.events) > 3*protocol.HistoryEvents {
			t.Fatalf("event %d: %d events with room for %d", n, len(h.events), cap(h.events))
		}
	}
	if len(h.events) != protocol.HistoryEvents || h.last != at(4*protocol.HistoryEvents-1) {
		t.Errorf("%d events are left", len(h.events))
	}

	// The newest one that is too old says what was so when the rest begins.
	h = history{fresh: true}
	hour := func(n int) moment { return at(float64(n * 3600)) }
	h.add(hour(0), event(connecting))
	h.events = append(h.events, protocol.HistoryEvent{At: hour(1).unix / 1000, Kind: online})
	h.events = append(h.events, protocol.HistoryEvent{At: hour(10).unix / 1000, Kind: stopped})
	h.last = hour(30)
	h.look(hour(30), event(stopped))
	h.want(t, "after 30 hours", "3600 connected, 36000 stopped")
	h.look(hour(90), event(stopped))
	h.want(t, "after 90 hours", "36000 stopped")

	// Not even an ID can be long, and it does not keep the rest of a long one.
	f := newFakeAPI(t)
	f.i.setProcess(protocol.ProcessRunning, "")
	running := ipn.Running
	f.i.update(func(v *protocol.Account) { v.ExitNode = strings.Repeat("x", 10_000) })
	f.i.notify(ipn.Notify{State: &running}, account.Options{})
	if e := f.i.History().Events; len(e) != 1 || len(e[0].ExitNode) != maxHistoryID {
		t.Errorf("a long ID: %d events", len(e))
	}
	full := slices.Repeat([]protocol.HistoryEvent{{At: 1_790_000_000_000, Kind: protocol.HistoryDisconnected, ExitNode: strings.Repeat("x", maxHistoryID)}}, protocol.HistoryEvents)
	if b, err := json.Marshal(full); err != nil || len(b) > 80_000 {
		t.Errorf("the longest answer has %d bytes, %v", len(b), err)
	}
}

// What the layer does with its process and the bus, up to the history.
func TestHistoryOfAnAccount(t *testing.T) {
	f := newFakeAPI(t)
	i := f.i
	i.view = i.blank(protocol.ProcessStopped, "")
	kinds := func() (all []string) {
		for _, e := range i.History().Events {
			kind := e.Kind
			if e.Seen {
				kind += "?"
			}
			all = append(all, strings.TrimSpace(kind+" "+e.ExitNode))
		}
		return all
	}
	want := func(what string, want ...string) {
		t.Helper()
		if got := kinds(); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
		i.history.events = i.history.events[max(0, len(i.history.events)-1):] // only what is new
	}
	set := func(f func()) {
		i.mu.Lock()
		defer i.mu.Unlock()
		f()
	}
	says := func(state ipn.State, codes ...health.WarnableCode) {
		h := &health.State{Warnings: map[health.WarnableCode]health.UnhealthyState{}}
		for _, code := range codes {
			h.Warnings[code] = health.UnhealthyState{WarnableCode: code, ImpactsConnectivity: code != "low"}
		}
		i.notify(ipn.Notify{State: &state, Health: h}, account.Options{KillSwitch: true})
	}

	// Nobody has looked for the process yet, so "stopped" is only a word.
	i.Rename("new", func() error { return nil })
	want("before the start")
	// This one is found. Until its bus says so, it is not known what it did.
	i.setProcess(protocol.ProcessStarting, "")
	set(func() { i.id = proc.ID{PID: 1} })
	i.setProcess(protocol.ProcessStarting, "")
	i.update(func(v *protocol.Account) { v.Process = protocol.ProcessRunning })
	want("found")
	says(ipn.Running)
	want("its state", "connected?")

	exit := ipn.NewPrefs()
	exit.ExitNodeID = "nExit"
	prefs := exit.View()
	i.notify(ipn.Notify{Prefs: &prefs}, account.Options{})
	want("an exit node", "connected?", "connected nExit")
	says(ipn.Running, "low")
	says(ipn.Running, "no-derp-home")
	says(ipn.Running, "no-derp-home", "network-status")
	says(ipn.Running, "network-status", warnBlocking)
	want("warnings", "connected nExit", "trouble nExit", "no_network nExit", "blocked nExit")
	// The kill switch is not known without the bus. That is no connection.
	set(func() { i.history.watched = false })
	i.update(func(v *protocol.Account) { v.KillSwitch = nil })
	want("no bus", "blocked nExit", "unknown")
	says(ipn.Running, warnBlocking)
	want("the bus again", "unknown", "blocked? nExit")
	says(ipn.NeedsLogin)
	says(ipn.NeedsMachineAuth)
	says(ipn.Stopped)
	says(ipn.NoState)
	says(ipn.Starting)
	says(ipn.Running)
	want("states", "blocked? nExit", "needs_you", "disconnected", "connecting", "connected nExit")
	says(ipn.InUseOtherUser)
	want("a state that says nothing of it", "connected nExit", "unknown")

	// This layer ends it and starts the next one, so it knows all of it.
	says(ipn.Running)
	i.forget(protocol.ProcessWaiting, "it ended")
	i.setProcess(protocol.ProcessStarting, "")
	i.update(func(v *protocol.Account) { v.Process = protocol.ProcessRunning })
	says(ipn.Starting)
	says(ipn.Running)
	i.forget(protocol.ProcessStopped, "")
	want("a crash and a stop", "unknown", "connected? nExit", "failed", "connecting", "connected", "stopped")

	// The answer is a copy.
	i.History().Events[0].Kind = "changed"
	if kinds()[0] == "changed" {
		t.Error("the answer is the history itself")
	}
}

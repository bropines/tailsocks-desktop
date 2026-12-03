package supervisor

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

const (
	// speedTimeout is short: a reading that takes long says nothing exact.
	speedTimeout = 2 * time.Second
	// speedSlip is how far the two clocks of a moment may differ within one
	// reading. NTP's corrections of a running clock are much smaller.
	speedSlip = 250 * time.Millisecond
)

var (
	clockBase = time.Now()
	clockName = rand.Text()
)

// moment has its times in microseconds. mono goes on evenly and never back
// while the computer is awake. What it does in sleep is not said for each
// system, so sleeps counts what lanaddr.Clocks has noticed: sleep of a second
// or more, or a change of the computer's clock. unix is a Unix time, which can
// jump.
type moment struct{ mono, unix, sleeps int64 }

// momentNow needs mu. If the clocks of lanaddr cannot be read, the rest is
// still right, but sleep may be missed.
func (i *Instance) momentNow() (moment, error) {
	clocks, err := i.cfg.clocks()
	if err == nil {
		if i.clocks != nil && i.clocks.Agree(clocks) != nil {
			i.sleeps++
		}
		i.clocks = clocks
	}
	now := time.Now()
	return moment{now.Sub(clockBase).Microseconds(), now.UnixMicro(), i.sleeps}, err
}

// slip is how much more time has passed since m on the computer's clock than
// on the other one.
func (m moment) slip(later moment) time.Duration {
	return time.Duration(later.unix-m.unix-(later.mono-m.mono)) * time.Microsecond
}

// follows returns the process that this layer follows, if its account is
// connected, and otherwise none.
func (i *Instance) follows() (id proc.ID, now moment, err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.view.Process == protocol.ProcessRunning && i.view.State == ipn.Running.String() {
		id = i.id
	}
	now, err = i.momentNow()
	return id, now, err
}

// Speed reads the counters once and keeps nothing: no goroutine, timer or
// watch is left. It does not wait for other operations.
//
// Of what tailscaled offers, only its user metrics are right for this:
//   - They are atomic counters that the code that sends and receives changes
//     directly, so they are current when they are read. They belong to the
//     whole process and never go back. Reading them takes no lock of the
//     engine, sends nothing, wakes no peer and does not depend on the number
//     of devices.
//   - The counters in Status and in the Engine of the bus belong to peers of
//     WireGuard. tailscaled removes idle and changed peers at any moment, with
//     all that they have counted, so a sum can miss any amount. Status also
//     lists all devices each time. Engine goes to all watchers of the bus
//     every 2 seconds, and has no time.
//
// The metrics have no time either. But they were read between the question and
// the answer, and both of these are measured here, by one clock.
func (i *Instance) Speed(ctx context.Context) (r protocol.SpeedReading, err error) {
	id, before, clockErr := i.follows()
	if id.PID == 0 {
		return protocol.SpeedReading{Problem: protocol.SpeedNotConnected}, nil
	}
	if clockErr != nil {
		return r, fmt.Errorf("sleep of the computer could not be noticed: %w", clockErr)
	}
	ctx, cancel := context.WithTimeout(ctx, speedTimeout)
	defer cancel()
	metrics, err := i.lc.UserMetrics(ctx)
	now, after, clockErr := i.follows()
	// Two processes of one account never run at the same time. Between them
	// the ID here is empty, so this is the one that has answered.
	if now != id {
		return protocol.SpeedReading{Problem: protocol.SpeedChanged}, nil
	}
	if err != nil {
		if strings.HasPrefix(err.Error(), "404 ") {
			return protocol.SpeedReading{Problem: protocol.SpeedUnavailable}, nil
		}
		return r, err
	}
	if clockErr != nil {
		return r, fmt.Errorf("sleep of the computer could not be noticed: %w", clockErr)
	}
	if !before.steady(after) {
		return protocol.SpeedReading{Problem: protocol.SpeedClock}, nil
	}
	rx, tx, err := speedBytes(metrics)
	if errors.Is(err, errNoCounters) {
		return protocol.SpeedReading{Problem: protocol.SpeedUnavailable}, nil
	}
	if err != nil {
		return r, err
	}
	r = readAt(id, before, after)
	r.Rx, r.Tx = rx, tx
	return r, nil
}

// steady says that the computer did not sleep since m, and that its clock was
// not changed, as far as that can be noticed.
func (m moment) steady(later moment) bool {
	return m.sleeps == later.sleeps && m.slip(later).Abs() <= speedSlip
}

// readAt is for something that this process said between two moments.
func readAt(id proc.ID, before, after moment) protocol.SpeedReading {
	return protocol.SpeedReading{
		Clock: clockName, Run: fmt.Sprintf("%d %s %s", id.PID, id.Started, id.Boot),
		At: (before.mono + after.mono) / 2, Unix: (before.unix + after.unix) / 2,
		Within: (after.mono-before.mono+1)/2 + 1, // all of them are rounded
		Sleeps: after.sleeps,
	}
}

var errNoCounters = errors.New("tailscaled does not say how much it has sent and received")

// speedBytes reads the Prometheus format. What it does not understand about
// these counters is an error, and never 0.
func speedBytes(metrics []byte) (rx, tx protocol.SpeedBytes, err error) {
	all := []struct {
		name string
		sum  *protocol.SpeedBytes
		seen map[string]bool
	}{
		{"tailscaled_inbound_bytes_total{", &rx, map[string]bool{}},
		{"tailscaled_outbound_bytes_total{", &tx, map[string]bool{}},
	}
	for line := range bytes.Lines(metrics) {
		for _, c := range all {
			rest, ok := strings.CutPrefix(string(bytes.TrimSpace(line)), c.name)
			if !ok {
				continue
			}
			labels, value, _ := strings.Cut(rest, "} ")
			path, ok := strings.CutPrefix(labels, `path="`)
			path, closed := strings.CutSuffix(path, `"`)
			n, err := strconv.ParseInt(value, 10, 64)
			if !ok || !closed || strings.Contains(path, `"`) || err != nil || n < 0 || c.seen[path] {
				return rx, tx, fmt.Errorf("a counter of tailscaled cannot be read: %.100q", line)
			}
			c.seen[path] = true
			switch path {
			case "direct_ipv4", "direct_ipv6":
				c.sum.Direct += n
			case "derp":
				c.sum.Relay += n
			case "peer_relay_ipv4", "peer_relay_ipv6":
				c.sum.PeerRelay += n
			default:
				c.sum.Other += n
			}
		}
	}
	// Every tailscaled with these counters has these three ways.
	for _, c := range all {
		if !c.seen["direct_ipv4"] || !c.seen["direct_ipv6"] || !c.seen["derp"] {
			return rx, tx, errNoCounters
		}
	}
	return rx, tx, nil
}

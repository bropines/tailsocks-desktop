package supervisor

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/lanaddr"
)

// metrics is a part of what tailscaled 1.101 says.
const metrics = `# TYPE tailscaled_advertised_routes gauge
tailscaled_advertised_routes 0
# TYPE tailscaled_inbound_bytes_total counter
# HELP tailscaled_inbound_bytes_total Counts the number of bytes received from other peers
tailscaled_inbound_bytes_total{path="derp"} 100
tailscaled_inbound_bytes_total{path="direct_ipv4"} 20
tailscaled_inbound_bytes_total{path="direct_ipv6"} 3
tailscaled_inbound_bytes_total{path="peer_relay_ipv4"} 4000
tailscaled_inbound_bytes_total{path="peer_relay_ipv6"} 500
tailscaled_inbound_dropped_packets_total{reason="acl"} 7
tailscaled_inbound_packets_total{path="derp"} 9
tailscaled_outbound_bytes_total{path="derp"} 1
tailscaled_outbound_bytes_total{path="direct_ipv4"} 0
tailscaled_outbound_bytes_total{path="direct_ipv6"} 0
`

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// answers makes the LocalAPI answer without a network. ask can wait or change
// something first.
func (f *fakeAPI) answers(status int, text string, ask func(*http.Request) error) *atomic.Int32 {
	asked := new(atomic.Int32)
	f.i.id = proc.ID{PID: 1, Started: "one"}
	f.i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{0, 0}, nil }
	f.i.lc.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		asked.Add(1)
		if err := ask(r); err != nil {
			return nil, err
		}
		return &http.Response{
			StatusCode: status, Status: http.StatusText(status), Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(text)), Request: r,
		}, nil
	})
	return asked
}

func after(d time.Duration) func(*http.Request) error {
	return func(r *http.Request) error {
		select {
		case <-time.After(d):
			return nil
		case <-r.Context().Done():
			return r.Context().Err()
		}
	}
}

func TestSpeedBytes(t *testing.T) {
	rx, tx, err := speedBytes([]byte(metrics))
	if rx != (protocol.SpeedBytes{Direct: 23, Relay: 100, PeerRelay: 4500}) || tx != (protocol.SpeedBytes{Relay: 1}) || err != nil {
		t.Errorf("got %+v, %+v, %v", rx, tx, err)
	}
	// A new way is a part of the sum.
	rx, _, err = speedBytes([]byte(metrics + `tailscaled_inbound_bytes_total{path="pigeon"} 8`))
	if rx.Other != 8 || err != nil {
		t.Errorf("a new way: %+v, %v", rx, err)
	}
	for what, text := range map[string]string{
		"nothing":       "",
		"no bytes":      "tailscaled_inbound_packets_total{path=\"derp\"} 9\n",
		"only received": metrics[:strings.Index(metrics, "tailscaled_outbound")],
		"a way missing": strings.Replace(metrics, `outbound_bytes_total{path="derp"}`, `outbound_bytes{path="derp"}`, 1),
	} {
		if _, _, err := speedBytes([]byte(text)); !errors.Is(err, errNoCounters) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for what, with := range map[string]string{
		"a word":         `tailscaled_inbound_bytes_total{path="derp"} many`,
		"less than none": `tailscaled_inbound_bytes_total{path="new"} -5`,
		"a fraction":     `tailscaled_inbound_bytes_total{path="new"} 1e+06`,
		"no number":      `tailscaled_inbound_bytes_total{path="new"}`,
		"another label":  `tailscaled_inbound_bytes_total{way="new"} 5`,
		"more labels":    `tailscaled_inbound_bytes_total{path="new",peer="n"} 5`,
		"the same twice": `tailscaled_inbound_bytes_total{path="derp"} 100`,
	} {
		if _, _, err := speedBytes([]byte(metrics + with)); err == nil || errors.Is(err, errNoCounters) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// What is measured is the time around the counters, not around anything else.
func TestSpeedSaysWhenItRead(t *testing.T) {
	f := newFakeAPI(t)
	asked := f.answers(200, metrics, after(30*time.Millisecond))
	if !f.i.lc.OmitAuth {
		t.Error("on macOS each reading would run lsof")
	}
	synctest.Test(t, func(t *testing.T) {
		f.i.op.Lock() // a login or a restart does not stop it
		defer f.i.op.Unlock()
		first, err := f.i.Speed(t.Context())
		if err != nil || first.Problem != "" || first.Rx.Relay != 100 || first.Tx.Relay != 1 {
			t.Fatalf("got %+v, %v", first, err)
		}
		if first.Within < 15_000 || first.Within > 15_002 {
			t.Errorf("the counters were read in 30 ms, and not within %d µs", first.Within)
		}
		time.Sleep(970 * time.Millisecond)
		second, err := f.i.Speed(t.Context())
		if d := second.At - first.At; d != 1_000_000 || err != nil || second.Unix-first.Unix != d {
			t.Errorf("a second later: %d µs, %d µs, %v", d, second.Unix-first.Unix, err)
		}
		if second.Clock != first.Clock || second.Run != first.Run || first.Clock == "" || first.Run == "" {
			t.Errorf("the same clock and process: %+v, %+v", first, second)
		}
		// The same PID again is still another process.
		f.i.mu.Lock()
		f.i.id.Started = "two"
		f.i.mu.Unlock()
		if third, _ := f.i.Speed(t.Context()); third.Run == first.Run || third.Run == "" || third.Clock != first.Clock {
			t.Errorf("another process: %+v, %+v", first, third)
		}

		// Nothing goes on when nobody asks, whether or not the app said so. At
		// the end of synctest.Test no goroutine may be left either.
		before := asked.Load()
		time.Sleep(time.Hour)
		if synctest.Wait(); asked.Load() != before || before != 3 {
			t.Errorf("3 questions asked tailscaled %d times, and %d times an hour later", before, asked.Load())
		}
	})
}

func TestSpeedOfSomethingThatChanged(t *testing.T) {
	for what, change := range map[string]func(i *Instance){
		"another process": func(i *Instance) { i.id.PID++ },
		"another start":   func(i *Instance) { i.id.Started = "two" },
		"no process":      func(i *Instance) { i.id = proc.ID{} },
		"another boot":    func(i *Instance) { i.id.Boot = "two" },
		"disconnected":    func(i *Instance) { i.view.State = "Stopped" },
		"process state":   func(i *Instance) { i.view.Process = protocol.ProcessStarting },
	} {
		f := newFakeAPI(t)
		asked := f.answers(200, metrics, func(*http.Request) error {
			f.i.mu.Lock() // a reading never holds it
			defer f.i.mu.Unlock()
			change(f.i)
			return nil
		})
		r, err := f.i.Speed(t.Context())
		if r != (protocol.SpeedReading{Problem: protocol.SpeedChanged}) || err != nil || asked.Load() != 1 {
			t.Errorf("%s during the reading: %+v, %v", what, r, err)
		}
	}
	for what, change := range map[string]func(i *Instance){
		"no process":    func(i *Instance) { i.id = proc.ID{} },
		"not connected": func(i *Instance) { i.view.State = "NeedsLogin" },
		"not there yet": func(i *Instance) { i.view.Process = protocol.ProcessStarting },
	} {
		f := newFakeAPI(t)
		asked := f.answers(200, metrics, after(0))
		change(f.i)
		r, err := f.i.Speed(t.Context())
		if r != (protocol.SpeedReading{Problem: protocol.SpeedNotConnected}) || err != nil || asked.Load() != 0 {
			t.Errorf("%s before the reading: %+v, %v, %d questions", what, r, err, asked.Load())
		}
	}
}

func TestSpeedWithoutCounters(t *testing.T) {
	for _, status := range []int{200, 404} {
		f := newFakeAPI(t)
		f.answers(status, "", after(0))
		if status == 404 {
			f.i.lc.Transport = nil // the fake's own answer to what it does not know
		}
		r, err := f.i.Speed(t.Context())
		if r != (protocol.SpeedReading{Problem: protocol.SpeedUnavailable}) || err != nil {
			t.Errorf("%d: %+v, %v", status, r, err)
		}
	}
	for what, f := range map[string]struct {
		status int
		text   string
	}{
		"an error":   {500, "the reason"},
		"half of it": {200, metrics + `tailscaled_outbound_bytes_total{path="peer_rel`},
	} {
		api := newFakeAPI(t)
		api.answers(f.status, f.text, after(0))
		if r, err := api.i.Speed(t.Context()); err == nil || r != (protocol.SpeedReading{}) {
			t.Errorf("%s: %+v, %v", what, r, err)
		}
	}
}

// A tailscaled that does not answer stops neither this account nor another.
func TestSpeedOfASilentTailscaled(t *testing.T) {
	silent, other := newFakeAPI(t), newFakeAPI(t)
	silent.answers(200, metrics, after(time.Hour))
	other.answers(200, metrics, after(0))
	synctest.Test(t, func(t *testing.T) {
		began, done := time.Now(), make(chan error)
		go func() {
			_, err := silent.i.Speed(t.Context())
			done <- err
		}()
		synctest.Wait()
		if r, err := other.i.Speed(t.Context()); r.Rx.Relay != 100 || err != nil || time.Since(began) != 0 {
			t.Errorf("the other account: %+v, %v after %v", r, err, time.Since(began))
		}
		silent.i.View()
		if err := <-done; !errors.Is(err, context.DeadlineExceeded) || time.Since(began) != speedTimeout {
			t.Errorf("%v after %v", err, time.Since(began))
		}
	})
}

// A sleep in a reading spoils it. One between two readings is in the next one.
func TestSpeedNoticesSleep(t *testing.T) {
	f := newFakeAPI(t)
	var asleep time.Duration // what only the second clock counts
	var sleep time.Duration  // in the next reading
	var failure error        // of the clocks, in the next reading
	f.answers(200, metrics, func(*http.Request) error {
		asleep += sleep
		return nil
	})
	f.i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{0, asleep}, failure }
	read := func() protocol.SpeedReading {
		t.Helper()
		r, err := f.i.Speed(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := read()
	if second := read(); first.Problem != "" || second.Problem != "" || second.Sleeps != first.Sleeps {
		t.Errorf("without sleep: %+v, %+v", first, second)
	}
	asleep += 2 * time.Second
	later := read()
	if later.Problem != "" || later.Sleeps == first.Sleeps {
		t.Errorf("after a sleep of 2 seconds: %+v, %+v", first, later)
	}
	sleep = 2 * time.Second
	if r := read(); r != (protocol.SpeedReading{Problem: protocol.SpeedClock}) {
		t.Errorf("a sleep in the reading: %+v", r)
	}
	sleep, failure = 0, errors.New("the reason")
	if r, err := f.i.Speed(t.Context()); !errors.Is(err, failure) || r != (protocol.SpeedReading{}) {
		t.Errorf("without clocks: %+v, %v", r, err)
	}
}

// The test cannot change the computer's clock, so it tests what decides.
func TestSlip(t *testing.T) {
	start := moment{mono: 5_000_000, unix: 1_790_000_000_000_000}
	for _, c := range []struct {
		mono, unix int64
		want       time.Duration
	}{
		{2_000_000, 2_000_000, 0},
		{2_000_000, 12_000_000, 10 * time.Second},           // a sleep on macOS, or a clock set forward
		{2_000_000, -3_598_000_000, -3600 * time.Second},    // a clock set back
		{30_000_000, 30_000_000, 0},                         // a sleep that mono counts
		{2_000_000, 2_000_001, time.Microsecond},            // rounding
		{1, 1_000_000, time.Second - 1*time.Microsecond},    // nearly nothing else
		{2_000_000, 2_250_001, 250*time.Millisecond + 1000}, // just too much
	} {
		if got := start.slip(moment{mono: start.mono + c.mono, unix: start.unix + c.unix}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

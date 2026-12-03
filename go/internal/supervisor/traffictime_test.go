package supervisor

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/lanaddr"
	"tailscale.com/types/key"
)

func trafficStatus(t *testing.T, handshake time.Time) string {
	t.Helper()
	status, err := json.Marshal(&ipnstate.Status{
		BackendState: "Running", Self: &ipnstate.PeerStatus{},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): {
				ID: "busy", Active: true, CurAddr: "192.0.2.1:1", RxBytes: 5, TxBytes: 7, LastHandshake: handshake,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(status)
}

func TestTrafficSaysWhenItWasRead(t *testing.T) {
	handshake := time.Unix(1790000000, 123456789)
	f := newFakeAPI(t)
	f.answers(200, trafficStatus(t, handshake), after(30*time.Millisecond))
	synctest.Test(t, func(t *testing.T) {
		first, err := f.i.Traffic(t.Context())
		if err != nil || len(first.Devices) != 1 || first.Devices[0].Session != handshake.UnixNano() {
			t.Fatalf("got %+v, %v", first, err)
		}
		r := first.Read
		if r.Clock == "" || r.Run == "" || r.Within < 15_000 || r.Within > 15_002 {
			t.Errorf("it was read in 30 ms: %+v", r)
		}
		if r.Rx != (protocol.SpeedBytes{}) || r.Tx != (protocol.SpeedBytes{}) {
			t.Errorf("it has counters: %+v", r)
		}
		// An answer that is used again keeps its own time.
		time.Sleep(time.Second)
		if again, err := f.i.Traffic(t.Context()); err != nil || again.Read != r {
			t.Errorf("a second later: %+v, %v", again.Read, err)
		}
		time.Sleep(trafficEvery)
		if later, err := f.i.Traffic(t.Context()); err != nil || later.Read.At-r.At != 3_030_000 {
			t.Errorf("the next one is %d µs later, %v", later.Read.At-r.At, err)
		}
	})
}

// The ways are right in any case. Only the time is left out.
func TestTrafficWithoutACertainTime(t *testing.T) {
	for what, change := range map[string]struct {
		before, during func(f *fakeAPI)
	}{
		"another process": {during: func(f *fakeAPI) {
			f.i.mu.Lock()
			f.i.id.Started = "two"
			f.i.mu.Unlock()
		}},
		"a disconnection":  {during: func(f *fakeAPI) { f.i.update(func(v *protocol.Account) { v.State = "Stopped" }) }},
		"no known process": {before: func(f *fakeAPI) { f.i.id.PID = 0 }},
		"a sleep": {during: func(f *fakeAPI) {
			f.i.mu.Lock()
			defer f.i.mu.Unlock()
			f.i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{0, 5 * time.Second}, nil }
		}},
		"no clocks": {before: func(f *fakeAPI) {
			f.i.cfg.Clocks = func() (lanaddr.Clocks, error) { return lanaddr.Clocks{}, errors.New("the reason") }
		}},
	} {
		t.Run(what, func(t *testing.T) {
			f := newFakeAPI(t)
			f.answers(200, trafficStatus(t, time.Time{}), func(*http.Request) error {
				if change.during != nil {
					change.during(f)
				}
				return nil
			})
			if change.before != nil {
				change.before(f)
			}
			got, err := f.i.Traffic(t.Context())
			if err != nil || len(got.Devices) != 1 || got.Devices[0].Path != protocol.PathDirect {
				t.Fatalf("got %+v, %v", got, err)
			}
			if got.Read != (protocol.SpeedReading{}) || got.Devices[0].Session != 0 {
				t.Errorf("got %+v", got)
			}
		})
	}
}

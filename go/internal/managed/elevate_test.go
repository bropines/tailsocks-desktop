package managed

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The rights of an owner for a while, F115. The system's confirmation is the
// app's part (crates/tailsocks-app/src/confirm); here nothing is given without
// a request of that very device, and every end is tested.

// asking has a guest that is paired and has asked for an hour.
func asking(t testing.TB) (r *rig, guest string) {
	r = newRig(t)
	r.agree()
	guest = r.pair(friend)
	r.want("the request", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":3600}`), 200, "")
	return r, guest
}

func (r *rig) relays(from, token string) reply {
	return r.call(from, "POST", "/v1/actions", token, `{"action":"reconnect_relays"}`)
}

func (r *rig) elevated(token string) *elevatedAnswer {
	r.t.Helper()
	a := r.call(friend, "GET", "/v1/status", token, "")
	if a.status != 200 {
		r.t.Fatalf("the status: %d %s", a.status, a.raw)
	}
	y, _ := a.body["you"].(map[string]any)
	e, ok := y["elevated"].(map[string]any)
	if !ok {
		if y["class"] != "guest" {
			r.t.Errorf("not elevated, but %v", y["class"])
		}
		return nil
	}
	if y["class"] != "owner" {
		r.t.Errorf("elevated, but %v", y["class"])
	}
	return &elevatedAnswer{int64(e["left"].(float64)), int64(e["until"].(float64)), int64(e["seconds"].(float64))}
}

func TestElevateRequestGivesNothing(t *testing.T) {
	r, guest := asking(t)
	p := r.m.Page("")
	if len(p.Asks) != 1 || p.Asks[0].Node != "nFRIEND" || p.Asks[0].Name != "bobs-phone" || p.Asks[0].Seconds != 3600 || p.Asks[0].Left != 300 {
		t.Errorf("the asks: %+v", p.Asks)
	}
	if v := r.m.View(); v.ElevateAsks != 1 || len(v.Notices) == 0 || v.Notices[0].Op != protocol.ManagedElevateAsked {
		t.Errorf("the view: %+v", v)
	}
	r.want("still a guest", r.relays(friend, guest), 403, "forbidden")
	if r.elevated(guest) != nil || p.Devices[0].ElevatedLeft != 0 {
		t.Error("it has rights after asking")
	}
	// A length that is not offered, and not a request.
	r.want("a odd length", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":7}`), 400, "bad_request")
	r.want("no body", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":60,"x":1}`), 400, "bad_request")
	// What does not ask: no pairing, an owner.
	r.want("without a pairing", r.call(friend, "POST", "/v1/elevate/request", "", `{"seconds":3600}`), 401, "unauthorized")
	mine := r.pair(phone)
	r.want("an owner", r.call(phone, "POST", "/v1/elevate/request", mine, `{"seconds":3600}`), 403, "forbidden")
	// Only so often.
	r.want("again", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":900}`), 200, "")
	r.want("too often", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":900}`), 429, "slow_down")
}

// Without the user's "yes" to the new right, a guest cannot even ask.
func TestElevateNeedsAgreement(t *testing.T) {
	r := newRig(t)
	guest := r.pair(friend)
	r.want("not agreed", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":3600}`), 403, "forbidden")
	if !r.logged("denied op_not_agreed: elevate.request") || len(r.m.Page("").Asks) != 0 {
		t.Errorf("the journal: %q", r.ops())
	}
	if !r.m.Page("").Offers.More {
		t.Error("the user is not asked")
	}
}

func TestElevateGiven(t *testing.T) {
	r, guest := asking(t)
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	r.want("an owner's operation", r.relays(friend, guest), 200, "")
	e := r.elevated(guest)
	if e == nil || e.Left != 3600 || e.Seconds != 3600 || e.Until != r.clock.Now().Unix()+3600 {
		t.Errorf("elevated: %+v", e)
	}
	p := r.m.Page("")
	if len(p.Asks) != 0 || p.Devices[0].Class != "guest" || p.Devices[0].ElevatedLeft != 3600 {
		t.Errorf("the page: %+v", p)
	}
	if !r.logged("elevated 3600") {
		t.Errorf("the journal: %q", r.ops())
	}
	// It is not what the user did not agree to: full control stays off.
	r.want("a full operation", r.set(friend, guest, "advertise_exit_node", "true"), 403, "needs_full")
	// And it asks no more, being an owner.
	r.want("asking again", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":3600}`), 403, "forbidden")
}

// Nothing is given without a request of that device, or for what it did not
// ask, or when remote management is off.
func TestElevateOnlyWhatWasAsked(t *testing.T) {
	r, guest := asking(t)
	for what, err := range map[string]error{
		"nobody":        r.m.Elevate("nOTHER", 3600),
		"another time":  r.m.Elevate("nFRIEND", 900),
		"not until end": r.m.Elevate("nFRIEND", 0),
	} {
		if !errors.Is(err, errNoAsk) {
			t.Errorf("%s: %v", what, err)
		}
	}
	r.want("nothing given", r.relays(friend, guest), 403, "forbidden")
	// An owner's pairing has nothing to be raised to.
	mine := r.pair(phone)
	_ = mine
	if err := r.m.Elevate("nPHONE", 3600); !errors.Is(err, errNoAsk) {
		t.Errorf("an owner: %v", err)
	}
	// Off: the request is gone with it, and nothing is given.
	r.m.Off()
	if err := r.m.Elevate("nFRIEND", 3600); !errors.Is(err, errOff) {
		t.Errorf("when off: %v", err)
	}
	r.m.On()
	if err := r.m.Elevate("nFRIEND", 3600); !errors.Is(err, errNoAsk) {
		t.Errorf("after off and on: %v", err)
	}
}

func TestElevateRefused(t *testing.T) {
	for _, why := range []string{"", "cancelled", "failed", "bogus text"} {
		r, guest := asking(t)
		if err := r.m.RefuseElevate("nFRIEND", why); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"cancelled": "cancelled", "failed": "failed"}[why]
		if want == "" {
			want = "user"
		}
		if !r.logged("elevate_refused " + want) {
			t.Errorf("%q: the journal: %q", why, r.ops())
		}
		if err := r.m.Elevate("nFRIEND", 3600); !errors.Is(err, errNoAsk) {
			t.Errorf("%q: it was given after it was refused: %v", why, err)
		}
		r.want("still a guest", r.relays(friend, guest), 403, "forbidden")
	}
}

func TestElevateRequestExpires(t *testing.T) {
	r, _ := asking(t)
	r.clock.advance(askLife + time.Second)
	if p := r.m.Page(""); len(p.Asks) != 0 {
		t.Errorf("the asks: %+v", p.Asks)
	}
	if err := r.m.Elevate("nFRIEND", 3600); !errors.Is(err, errNoAsk) {
		t.Errorf("an old request: %v", err)
	}
}

// The rights end by themselves when their time is over.
func TestElevateEndsWithTime(t *testing.T) {
	r, guest := asking(t)
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	r.clock.advance(time.Hour - time.Second)
	r.want("the last second", r.relays(friend, guest), 200, "")
	if e := r.elevated(guest); e == nil || e.Left != 1 {
		t.Errorf("elevated: %+v", e)
	}
	r.clock.advance(time.Second)
	r.want("over", r.relays(friend, guest), 403, "forbidden")
	if e := r.elevated(guest); e != nil || !r.logged("elevate_ended time") {
		t.Errorf("elevated: %+v, %q", e, r.ops())
	}
	if p := r.m.Page(""); p.Devices[0].ElevatedLeft != 0 {
		t.Errorf("the page: %+v", p.Devices)
	}
}

// A clock that is another start of the computer is no time left.
func TestElevateNotAfterAnotherStart(t *testing.T) {
	r, guest := asking(t)
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	r.clock.set(func(c *fakeClock) { c.boot, c.up = "boot-2", time.Minute })
	r.want("after a start", r.relays(friend, guest), 403, "forbidden")
}

// A new layer never has them, whatever time is left.
func TestElevateNotAfterRestart(t *testing.T) {
	r, guest := asking(t)
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	r.want("before", r.relays(friend, guest), 200, "")
	r.restart()
	r.want("after a restart", r.relays(friend, guest), 403, "forbidden")
	if r.elevated(guest) != nil || len(r.m.Page("").Asks) != 0 {
		t.Error("it is back")
	}
}

func TestElevateEndedByUser(t *testing.T) {
	r, guest := asking(t)
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	if err := r.m.EndElevation("nFRIEND"); err != nil {
		t.Fatal(err)
	}
	r.want("at once", r.relays(friend, guest), 403, "forbidden")
	if !r.logged("elevate_ended user") {
		t.Errorf("the journal: %q", r.ops())
	}
	if err := r.m.EndElevation("nFRIEND"); err != nil { // nothing to end is fine
		t.Error(err)
	}
}

func TestElevateEndsWithThePairing(t *testing.T) {
	for name, end := range map[string]func(r *rig, token string){
		"removed": func(r *rig, _ string) { r.m.Remove("nFRIEND") },
		"unpaired": func(r *rig, token string) {
			r.want("unpair", r.call(friend, "POST", "/v1/unpair", token, "{}"), 200, "")
		},
		"off": func(r *rig, _ string) { r.m.Off() },
		"all": func(r *rig, _ string) { r.m.End() },
		"paired again": func(r *rig, _ string) {
			r.code = "345678"
			r.pair(friend)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, guest := asking(t)
			if err := r.m.Elevate("nFRIEND", 3600); err != nil {
				t.Fatal(err)
			}
			end(r, guest)
			r.m.Page("") // what is over is ended with the next look
			r.m.mu.Lock()
			left := len(r.m.elevated)
			r.m.mu.Unlock()
			if !r.logged("elevate_ended") || left != 0 {
				t.Errorf("the journal: %q, %d left", r.ops(), left)
			}
			for _, d := range r.m.Page("").Devices {
				if d.ElevatedLeft != 0 {
					t.Errorf("the device still has them: %+v", d)
				}
			}
		})
	}
}

// What an owner-for-a-while changed is judged again when the rights end: a
// change that was not confirmed is undone, as with any change of a guest
// that is not allowed.
func TestElevateChangeUndoneAtTheEnd(t *testing.T) {
	r, guest := asking(t)
	r.host.set(func() { r.host.nodes = []ExitNode{{ID: "nB", Name: "b", Online: true}} })
	if err := r.m.Elevate("nFRIEND", 3600); err != nil {
		t.Fatal(err)
	}
	r.setExitNode(Value{Node: "nA"})
	id, _, _ := r.guard(r.choose(friend, guest, "nB"))
	r.wantExitNode("changed", Value{Node: "nB"})
	// Anything that judges an open change again leaves it alone while the
	// rights last: the guest is an owner then.
	r.pair(phone)
	r.m.Remove("nPHONE")
	if c := r.m.View().Change; c == nil || c.Left == 0 {
		t.Errorf("the change is judged by the pairing's class: %+v", c)
	}
	r.wantExitNode("still changed", Value{Node: "nB"})
	if err := r.m.EndElevation("nFRIEND"); err != nil {
		t.Fatal(err)
	}
	r.settled("the rights ended")
	r.wantExitNode("undone", Value{Node: "nA"})
	if !r.logged("reverted") {
		t.Errorf("the journal for %s: %q", id, r.ops())
	}
}

func TestElevateLengths(t *testing.T) {
	for _, seconds := range []int64{900, 3600, 8 * 3600, 0} {
		r := newRig(t)
		r.agree()
		guest := r.pair(friend)
		body := map[int64]string{900: `{"seconds":900}`, 3600: `{"seconds":3600}`, 8 * 3600: `{"seconds":28800}`, 0: `{"seconds":0}`}[seconds]
		r.want("asks", r.call(friend, "POST", "/v1/elevate/request", guest, body), 200, "")
		if err := r.m.Elevate("nFRIEND", seconds); err != nil {
			t.Fatal(err)
		}
		want := seconds
		if seconds == 0 || seconds > 0 && !slices.Contains(elevateLengths, seconds) {
			want = int64(guestTime / time.Second) // until the pairing ends: a day
		}
		if e := r.elevated(guest); e == nil || e.Seconds != want {
			t.Errorf("%d: %+v", seconds, e)
		}
	}
	// Never past the pairing.
	r := newRig(t)
	r.agree()
	guest := r.pair(friend)
	r.clock.advance(guestTime - 20*time.Minute)
	r.want("asks", r.call(friend, "POST", "/v1/elevate/request", guest, `{"seconds":28800}`), 200, "")
	if err := r.m.Elevate("nFRIEND", 28800); err != nil {
		t.Fatal(err)
	}
	if e := r.elevated(guest); e == nil || e.Seconds != 1200 {
		t.Errorf("past the pairing: %+v", e)
	}
}

package supervisor

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote/remotetest"
)

func TestRemoteChange(t *testing.T) {
	r := newRemoteRig(t)
	p := protocol.RemoteChangeParams{Node: tv, What: protocol.RemoteSetExitNode, Value: "nEXIT1", Guarded: true}
	refusedWith(t, "not paired", r.i.RemoteChange(t.Context(), p).Refused, protocol.RemoteNotPaired)
	r.pair(t)
	choices := r.i.RemoteChoices(t.Context(), tv)
	if choices.Refused != nil || len(choices.ExitNodes) != 2 || !choices.Guarded {
		t.Fatalf("got %+v, %+v", choices, choices.Refused)
	}
	out := r.i.RemoteChange(t.Context(), p)
	if out.Refused != nil || out.Guard == nil {
		t.Fatalf("got %+v, %+v", out, out.Refused)
	}
	confirm := protocol.RemoteConfirmParams{Node: tv, Guard: out.Guard.ID}
	refusedWith(t, "too early", r.i.RemoteConfirm(t.Context(), confirm).Refused, protocol.RemoteTooEarly)

	// The address became another device's after the change. Nothing is
	// confirmed there, and the device takes the change back.
	r.device.Settle()
	r.device.Requests()
	r.set(func() { r.whois = belongsTo("nOTHER") })
	refusedWith(t, "another device", r.i.RemoteConfirm(t.Context(), confirm).Refused, protocol.RemoteMoved)
	if r.device.Requests() != nil {
		t.Error("another device was asked")
	}
	r.set(func() { r.whois = nil })
	if got := r.i.RemoteConfirm(t.Context(), confirm); got.Refused != nil {
		t.Errorf("not confirmed: %+v", got.Refused)
	}
	if got := r.device.Value("exit_node"); got != "nEXIT1" {
		t.Errorf("the exit node is %q", got)
	}
	log := r.log()
	if !strings.Contains(log, "the confirmation was accepted") || strings.Contains(log, "nEXIT1") || strings.Contains(log, remotetest.Token) {
		t.Errorf("the log is:\n%s", log)
	}
}

// With the address gone between the two checks, no change is sent, so its
// result is known. What has no answer is not repeated.
func TestRemoteChangeIsSentAtMostOnce(t *testing.T) {
	r := newRemoteRig(t)
	r.pair(t)
	p := protocol.RemoteChangeParams{Node: tv, What: protocol.RemoteReconnect}
	connects := 0
	r.set(func() {
		r.onDial = func() {
			if connects++; connects == 2 { // the first one is for the status
				r.whois = func(w http.ResponseWriter) { http.Error(w, "no match", http.StatusNotFound) }
			}
		}
	})
	got := r.i.RemoteChange(t.Context(), p).Refused
	refusedWith(t, "moved", got, protocol.RemoteMoved)
	if asked := r.device.Requests(); len(asked) != 1 || asked[0] != "GET /v1/status" || got.Unknown {
		t.Errorf("asked %q, and %+v", asked, got)
	}

	r.set(func() { r.whois, r.onDial = nil, nil })
	r.device.Do(func(d *remotetest.Device) { d.Script["POST /v1/actions"] = []remotetest.Reply{{}} })
	got = r.i.RemoteChange(t.Context(), p).Refused
	refusedWith(t, "no answer", got, protocol.RemoteUnreachable)
	if asked := r.device.Requests(); len(asked) != 2 || !got.Unknown || !strings.Contains(r.log(), "is not known (unreachable)") {
		t.Errorf("asked %q, and %+v", asked, got)
	}
}

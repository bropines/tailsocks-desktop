package supervisor

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The log has each change once, the latest ones last, and no secret.
func TestTailcatLog(t *testing.T) {
	f := newFakeTailcat(t)
	if events := f.tunnel.Log().Events; events == nil || len(events) != 0 {
		t.Errorf("a new tunnel: %v", events)
	}
	before := time.Now().Unix()
	address := "tc" + strings.Repeat("aB3", 30)
	f.tunnel.set(protocol.TailcatStarting, "")
	for n := range 3 { // only the numbers are others
		f.tunnel.setStatus(protocol.TailcatConnected, "", cat.Status{Path: cat.PathRelay, LatencyMS: n, Active: n, Served: n, Clients: n})
	}
	if v := f.tunnel.View(f.saved); v.Clients != 2 || v.Active != 2 {
		t.Errorf("the clients are not shown: %+v", v)
	}
	f.tunnel.setStatus(protocol.TailcatConnected, "", cat.Status{Path: cat.PathDirect})
	f.tunnel.set(protocol.TailcatWaiting, "it ended: "+address+" privkey:0123456789abcdef nodekey:0123")
	f.tunnel.set(protocol.TailcatStarting, "")
	events := f.tunnel.Log().Events
	var got []string
	for _, e := range events {
		got = append(got, e.State+" "+e.Path)
		if e.At < before || e.At > time.Now().Unix() {
			t.Errorf("the time of %+v", e)
		}
		for _, secret := range []string{address, "0123"} {
			if strings.Contains(e.Problem, secret) {
				t.Errorf("a secret is in %q", e.Problem)
			}
		}
	}
	want := "starting |connected relay|connected direct|waiting |starting "
	if text := strings.Join(got, "|"); text != want {
		t.Errorf("%q, want %q", text, want)
	}
	if !strings.HasPrefix(events[3].Problem, "it ended: ") {
		t.Errorf("the reason is missing: %q", events[3].Problem)
	}

	// What is returned stays as it is, and there are never more.
	for n := range 2 * protocol.TailcatLogSize {
		f.tunnel.set(protocol.TailcatFailed, strconv.Itoa(n))
	}
	if events[0].State != protocol.TailcatStarting {
		t.Error("an old answer has changed")
	}
	events = f.tunnel.Log().Events
	if len(events) != protocol.TailcatLogSize || events[len(events)-1].Problem != strconv.Itoa(2*protocol.TailcatLogSize-1) {
		t.Errorf("%d events, the last one is %+v", len(events), events[len(events)-1])
	}
}

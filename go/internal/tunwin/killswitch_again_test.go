package tunwin

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// The order of the failure in kit 8 (tunservice's TestKillSwitchOffOn) with
// this System: the kill switch off and at once on again, three times. The
// block is installed before anything else each time, the old tailscaled's
// tunnel stays open until it is stopped, and the new one's is opened.
func TestKillSwitchOffOnWithTheService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, c, _ := newSystem(t)
		c.luid = 7
		ann, admin := tunservice.Peer{ID: sidAnn}, tunservice.Peer{ID: sidBen, Admin: true}
		svc, err := tunservice.Open(t.TempDir(), s, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		for _, err := range []error{svc.Take(admin, sidAnn), svc.Settings(ann, ptr(true), nil), svc.On(ann)} {
			if err != nil {
				t.Fatal(err)
			}
		}
		want(t, c, "remove, install, tunnel 0, launch 1, tunnel 7")
		for _, pid := range []string{"1", "3", "5"} {
			next := string(pid[0] + 1)
			if err := svc.Settings(ann, ptr(false), nil); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Second)
			want(t, c, "remove, ask "+pid+", run --cleanup, launch "+next)
			if err := svc.Settings(ann, ptr(true), nil); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Second)
			want(t, c, "install, tunnel 7, ask "+next+", tunnel 0, launch "+string(pid[0]+2)+", tunnel 7")
			if st := svc.Status(); st.State != tunservice.StateRunning || st.Block != tunservice.BlockOn || !c.blocked {
				t.Fatalf("status %+v", st)
			}
		}
	})
}

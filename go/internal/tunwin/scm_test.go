package tunwin

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestUnderManager(t *testing.T) {
	for _, c := range []struct {
		name    string
		serve   func(stop <-chan struct{}, ready func()) error
		ask     bool // the manager asks it to stop
		failed  bool
		reports []Report
	}{
		{"a stop", func(stop <-chan struct{}, ready func()) error {
			ready()
			<-stop
			time.Sleep(20 * time.Second) // tailscaled takes its time
			return nil
		}, true, false, []Report{Starting, Running, Stopping}},
		{"a stop that goes wrong", func(stop <-chan struct{}, ready func()) error {
			ready()
			<-stop
			return errors.New("tailscaled does not end")
		}, true, true, []Report{Starting, Running, Stopping}},
		// The manager must never be told "running" for this.
		{"it cannot start", func(<-chan struct{}, func()) error { return errors.New("the folder is not ours") }, false, true, []Report{Starting}},
		{"it ends by itself", func(_ <-chan struct{}, ready func()) error {
			ready()
			time.Sleep(time.Hour)
			return nil
		}, false, true, []Report{Starting, Running}},
	} {
		synctest.Test(t, func(t *testing.T) {
			stop := make(chan struct{}, 1)
			var reports []Report
			var stopped time.Time
			if c.ask {
				go func() {
					time.Sleep(time.Minute)
					stopped = time.Now()
					stop <- struct{}{}
				}()
			}
			failed := UnderManager(stop, func(r Report) { reports = append(reports, r) }, c.serve)
			if failed != c.failed || !slices.Equal(reports, c.reports) {
				t.Errorf("%s: failed %v, reports %v; want %v, %v", c.name, failed, reports, c.failed, c.reports)
			}
			// It returns only when serve has: Windows ends the process then.
			if c.name == "a stop" && time.Since(stopped) < 20*time.Second {
				t.Errorf("%s: it returned %v after the request, before tailscaled had ended", c.name, time.Since(stopped))
			}
		})
	}
}

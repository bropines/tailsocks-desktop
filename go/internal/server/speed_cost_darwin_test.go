package server

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TestSpeedCost only measures, and takes minutes, so it has to be asked for:
//
//	TAILSOCKS_MEASURE=1 go test ./internal/server -run TestSpeedCost -v -timeout 10m
//
// It compares a minute of one question every 2 seconds, like the app's page,
// with a minute without any, twice. tailscaled is a process of its own. The
// layer is in this process with the test's client, its control server and its
// relay, so its numbers are more than those of the layer.
func TestSpeedCost(t *testing.T) {
	if os.Getenv("TAILSOCKS_MEASURE") == "" {
		t.Skip("only with TAILSOCKS_MEASURE=1")
	}
	n := newNetwork(t)
	if err := n.get(); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(n.one.PID)
	type cost struct {
		core, layer       time.Duration
		wakeups, switches int64
	}
	now := func() (c cost) {
		// The CPU time of ps is in hundredths of a second.
		out, err := exec.Command("ps", "-o", "time=", "-p", pid).Output()
		if err != nil {
			t.Fatal(err)
		}
		minutes, seconds, _ := strings.Cut(strings.TrimSpace(string(out)), ":")
		m, err1 := strconv.Atoi(minutes)
		s, err2 := strconv.ParseFloat(seconds, 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("ps says %q", out)
		}
		c.core = time.Duration(m)*time.Minute + time.Duration(s*float64(time.Second))
		// Idle wakeups and context switches since the start of the process.
		out, err = exec.Command("top", "-l", "1", "-pid", pid, "-stats", "pid,idlew,csw").Output()
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(out)) {
			if f := strings.Fields(line); len(f) == 3 && f[0] == pid {
				c.wakeups, _ = strconv.ParseInt(strings.TrimRight(f[1], "+-"), 10, 64)
				c.switches, _ = strconv.ParseInt(strings.TrimRight(f[2], "+-"), 10, 64)
			}
		}
		if c.switches == 0 {
			t.Fatalf("top says nothing about it:\n%s", out)
		}
		var self syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &self); err != nil {
			t.Fatal(err)
		}
		c.layer = time.Duration(self.Utime.Nano() + self.Stime.Nano())
		return c
	}
	// Only of those that have ended, and not those of now: it is called after
	// the first now and before the second one.
	children := func() time.Duration {
		var all syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_CHILDREN, &all); err != nil {
			t.Fatal(err)
		}
		return time.Duration(all.Utime.Nano() + all.Stime.Nano())
	}
	for range 2 {
		for _, open := range []bool{false, true} {
			before, asked := now(), 0
			childrenBefore := children()
			tick := time.NewTicker(2 * time.Second)
			for range 30 {
				<-tick.C
				if open {
					n.c.must(protocol.MethodAccountSpeed, protocol.AccountParams{ID: n.one.ID}, nil)
					asked++
				}
			}
			tick.Stop()
			started := children() - childrenBefore
			after := now()
			t.Logf("%2d questions in 60 s: tailscaled %v CPU, %d idle wakeups, %d context switches; this process %v CPU, its children %v",
				asked, after.core-before.core, after.wakeups-before.wakeups, after.switches-before.switches,
				(after.layer - before.layer).Round(time.Millisecond), started)
		}
	}
}

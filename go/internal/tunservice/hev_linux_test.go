package tunservice

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
)

// Guard does nothing that the service does too (its own part is the DNS
// guard, see TestLinuxHevDNSGuard): the plan's steps are the
// service's (VM run 03.12: done twice, "File exists" failed the guard).
// Guarding still looks for them.
func TestLinuxHevGuardRunsNoStep(t *testing.T) {
	var ran []string
	rules := "0:\tfrom all lookup local\n5195:\tfrom all lookup 8420\n32766:\tfrom all lookup main\n"
	routes := "blackhole default metric 4096\n"
	h := &linuxHev{dns: &fakeDNS{}, HevBase: HevBase{Steps: hev.LinuxPlan(false), Run: func(c hev.Cmd) (string, error) {
		ran = append(ran, c.String())
		switch c.String() {
		case "ip -4 rule show":
			return rules, nil
		case "ip -4 route show table 8420":
			return routes, nil
		}
		return "", errors.New("exit status 2: RTNETLINK answers: File exists")
	}}}
	ok(t, h.Guard(HevGuard{Owner: "1000"}))
	ok(t, h.Unguard())
	if len(ran) != 0 {
		t.Fatalf("Guard ran %q", ran)
	}
	ok(t, h.Guard(HevGuard{Owner: "1000"}))
	if on, err := h.Guarding(HevGuard{Owner: "1000"}); err != nil || !on {
		t.Errorf("guarding %v %v", on, err)
	}
	routes = ""
	if on, err := h.Guarding(HevGuard{Owner: "1000"}); err != nil || on {
		t.Errorf("without the blackhole: guarding %v %v", on, err)
	}
	if strings.Contains(strings.Join(ran, ","), "add") {
		t.Errorf("ran %q", ran)
	}
}

func TestRuns(t *testing.T) {
	self, err := os.Executable()
	ok(t, err)
	if r, err := runs(os.Getpid(), self); err != nil || !r {
		t.Errorf("runs itself: %v %v", r, err)
	}
	if r, _ := runs(os.Getpid(), "/bin/sh"); r {
		t.Error("runs /bin/sh")
	}
}

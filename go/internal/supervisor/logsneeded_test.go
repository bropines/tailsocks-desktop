package supervisor

import (
	"os"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"tailscale.com/ipn"
)

func TestNeedsLogs(t *testing.T) {
	for _, other := range []string{"", "invalid key", needsLogs + " ", "x: " + needsLogs} {
		if got := logsProblem(other); got != other {
			t.Errorf("%q became %q", other, got)
		}
	}
	i := &Instance{cfg: &Config{OnChange: func() {}}}
	message := needsLogs
	i.notify(ipn.Notify{ErrMessage: &message}, account.Options{})
	if p := i.view.Problem; strings.Contains(p, "--no-logs") || !strings.Contains(p, "never") {
		t.Errorf("the problem is %q", p)
	}
	source, err := os.ReadFile("../../../build/ts-src/ipn/ipnlocal/local.go")
	if err != nil {
		t.Skipf("NOT CHECKED: the source of the core is not there: %v", err)
	}
	if !strings.Contains(string(source), `"`+needsLogs+`"`) {
		t.Error("tailscaled says something else now")
	}
}

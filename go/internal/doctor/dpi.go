package doctor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// otherDPI are zapret, zapret2 and GoodbyeDPI. They change the packets of the
// whole computer, and so also those of ByeDPI.
var otherDPI = []string{"nfqws", "nfqws2", "tpws", "dvtws", "dvtws2", "winws", "winws2", "goodbyedpi"}

// byeDPI is about the program of this package, as the layer looks for it. It
// says nothing if no account needs it. A program of the user's own is checked
// when it is started, and the account shows what is wrong with it.
func byeDPI(accounts []Account) []protocol.Check {
	for _, a := range accounts {
		if !a.Options.ByeDPI || a.Options.ByeDPIProgram != "" || a.ByeDPI == nil {
			continue
		}
		if !a.ByeDPI.Bundled {
			return one(found("byedpi", "byedpi-missing", nil))
		}
		return one(found("byedpi", "byedpi-ok", nil))
	}
	return nil
}

// dpi only looks at the names of the processes, and says nothing if there is
// nothing to say. A list with an error may be incomplete.
func dpi(accounts []Account, list []process, listErr error) []protocol.Check {
	uses := slices.ContainsFunc(accounts, func(a Account) bool { return a.Options.ByeDPI })
	var running []string
	for _, p := range list {
		if slices.Contains(otherDPI, strings.TrimSuffix(strings.ToLower(p.name), ".exe")) {
			running = append(running, fmt.Sprintf("%s (PID %d)", p.name, p.pid))
		}
	}
	switch {
	case len(running) > 0 && uses:
		return one(found("dpi", "dpi-both", args{"what": few(running)}))
	case len(running) > 0:
		return one(found("dpi", "dpi-other", args{"what": few(running)}))
	case listErr != nil && uses:
		return one(found("dpi", "dpi-unknown", reason(listErr)))
	}
	return nil
}

package supervisor

import (
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
	"tailscale.com/ipn"
)

const (
	statusProblem = "reading the devices failed: "
	silentProblem = "tailscaled runs but does not answer: "
)

// problem is what Account.Problem says, and its code. They are only used
// together, so an old code never stands for another problem.
type problem struct {
	text, code string
	// core says that these are tailscaled's own words.
	core bool
}

// because returns the words of err for Account.Problem, and remembers its
// code. It must not be called with mu.
func (i *Instance) because(err error) string {
	p := problem{text: err.Error(), code: reason.Of(err)}
	i.mu.Lock()
	i.problem = p
	i.mu.Unlock()
	return p.text
}

func noByeDPIProgram(err error) error { return reason.Because(protocol.ReasonByeDPIProgram, err) }

// problemCode needs mu.
func (i *Instance) problemCode(v *protocol.Account) string {
	switch {
	case v.Problem == "":
		return ""
	case v.Problem == i.problem.text && i.problem.code != "":
		return i.problem.code
	case v.Problem == logsProblem(needsLogs):
		return protocol.ReasonLogs
	case v.Problem == i.problem.text && i.problem.core && v.State == ipn.NeedsLogin.String():
		return protocol.ReasonLogin
	case v.Problem == restartedForCore:
		return protocol.ReasonRestartCore
	case v.Problem == restartedForPorts:
		return protocol.ReasonRestartPorts
	case i.coreNote != "" && v.Problem == i.coreNote:
		return protocol.ReasonCoreUnknown
	case strings.HasPrefix(v.Problem, statusProblem):
		return protocol.ReasonCoreStatus
	case strings.HasPrefix(v.Problem, silentProblem):
		return protocol.ReasonCoreSilent
	}
	return ""
}

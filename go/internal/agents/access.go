package agents

import "github.com/bropines/tailsocks-desktop/go/internal/protocol"

// Class says what a tool can do. Each tool has exactly one, see mcpTools. It
// never depends on the state, which could change after a check.
type Class string

const (
	// Read is for tools that change nothing and send nothing to the network.
	Read Class = protocol.AgentClassRead
	// Normal is for what opens nothing, weakens no protection, undoes no stop
	// of the user, and breaks no protected way out: it only measures
	// something, or makes something safer.
	Normal Class = protocol.AgentClassNormal
	// Risky is for everything else. That is also all that can open a way
	// around a protected exit node, such as whatever stops or restarts a
	// tailscaled while one can be protected: its proxies are closed then, and
	// programs may connect directly.
	Risky Class = protocol.AgentClassRisky
)

// rule says whether the user must be asked for each call.
type rule struct{ asks bool }

var (
	free = rule{}
	asks = rule{asks: true}
)

// levels has what each level may use. A level or a class that is not here may
// do nothing. A higher one can do at least as much as a lower one.
var levels = []struct {
	name  string
	rules map[Class]rule
}{
	{protocol.AgentRead, map[Class]rule{Read: free}},
	{protocol.AgentAsk, map[Class]rule{Read: free, Normal: asks, Risky: asks}},
	{protocol.AgentNormal, map[Class]rule{Read: free, Normal: free, Risky: asks}},
	{protocol.AgentFull, map[Class]rule{Read: free, Normal: free, Risky: free}},
}

// rankOf is -1 for a level that this layer does not know.
func rankOf(level string) int {
	for n, l := range levels {
		if l.name == level {
			return n
		}
	}
	return -1
}

// allows says whether the level may use such tools at all, and whether each
// call needs the user's yes.
func allows(level string, class Class) (ok, ask bool) {
	n := rankOf(level)
	if n < 0 {
		return false, false
	}
	r, ok := levels[n].rules[class]
	return ok, r.asks
}

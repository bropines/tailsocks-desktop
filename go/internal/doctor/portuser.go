package doctor

import (
	"context"
	"fmt"
)

// Listening looks at the system's list of ports and returns a function that
// says whether something listens where a proxy of ours would, and which
// program it is, or "". The system may not show everything. So used is
// certain, but not used is not: try to listen as well. That alone is not
// enough either: on macOS a proxy can listen on 127.0.0.1 although another
// program has the port at all addresses, and would take its local clients.
func Listening(ctx context.Context) func(port int) (used bool, who string) {
	list, _, err := listeners(ctx)
	if err != nil {
		list = nil
	}
	return func(port int) (bool, string) { return portUser(port, list) }
}

func portUser(port int, list []listener) (used bool, who string) {
	for _, l := range list {
		if l.port != port || !l.blocks() {
			continue
		}
		used = true
		if l.pid == 0 && l.process == "" {
			continue // another entry may say more
		}
		who = l.process
		if who == "" {
			who = "a program"
		}
		if l.pid != 0 {
			who += fmt.Sprintf(" (PID %d)", l.pid)
		}
		return used, who
	}
	return used, ""
}

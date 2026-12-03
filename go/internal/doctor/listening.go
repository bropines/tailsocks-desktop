package doctor

import (
	"cmp"
	"context"
	"slices"
)

// ListeningPort is a TCP port that a connection to 127.0.0.1 reaches.
type ListeningPort struct {
	Port    int
	Process string // "" if it is not known
}

// ListeningPorts returns each port once. Without complete, those of other
// users may be missing.
func ListeningPorts(ctx context.Context) (all []ListeningPort, complete bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	list, complete, err := listeners(ctx)
	if err != nil {
		return nil, false, err
	}
	return listening(list), complete, nil
}

// listening leaves out what 127.0.0.1 does not reach. On macOS a port is there
// once with its program and once without.
func listening(list []listener) (all []ListeningPort) {
	for _, l := range list {
		if !l.blocks() || l.port < 1 || l.port > 65535 {
			continue
		}
		at := slices.IndexFunc(all, func(a ListeningPort) bool { return a.Port == l.port })
		if at < 0 {
			all = append(all, ListeningPort{l.port, l.process})
		} else {
			all[at].Process = cmp.Or(all[at].Process, l.process)
		}
	}
	slices.SortFunc(all, func(a, b ListeningPort) int { return a.Port - b.Port })
	return all
}

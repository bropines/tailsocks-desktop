package server

import (
	"testing"

	"tailscale.com/net/netstat"
)

// tcpListeners are the addresses where the process listens, as IP:port, with
// 0.0.0.0 and [::] for all. They are from Windows' own table of IPv4 and IPv6,
// which needs no rights. It can be none yet.
func tcpListeners(t *testing.T, pid int) (all []string) {
	t.Helper()
	table, err := netstat.Get()
	if err != nil {
		t.Fatalf("where tailscaled listens: %v", err)
	}
	for _, e := range table.Entries {
		if e.Pid == pid && e.State == "LISTEN" {
			all = append(all, e.Local.String())
		}
	}
	return all
}

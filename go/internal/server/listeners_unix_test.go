//go:build !windows

package server

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// tcpListeners are the addresses where the process listens, as IP:port or
// *:port. It can be none yet.
func tcpListeners(t *testing.T, pid int) (all []string) {
	t.Helper()
	out, err := exec.Command("lsof", "-nP", "-a", "-p", strconv.Itoa(pid), "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
	if err != nil {
		t.Skipf("NOT CHECKED where tailscaled listens: lsof: %v", err)
	}
	for line := range strings.Lines(string(out)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "n"); ok {
			all = append(all, name)
		}
	}
	return all
}

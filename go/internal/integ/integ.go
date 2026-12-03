// Package integ marks the tests that need more than the Go code: a real
// tailscaled, tailsocksd or other daemon, a test control server, a built
// program, many ports or long waits.
//
// Such a test calls Need first. go test -short (what scripts/pre-push.sh
// runs) skips it with a visible reason; scripts/check.sh, scripts/vm-check.sh
// and the manual deep workflow run everything.
package integ

import "testing"

// Reason is what a skipped test prints.
const Reason = "integration: run scripts/check.sh or scripts/vm-check.sh"

// Need skips the test if go test runs with -short.
func Need(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip(Reason)
	}
}

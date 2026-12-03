package tunservice

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// A leftover is a tailscaled of ours that runs without a service that knows
// it: an earlier service started it and crashed before it wrote the number
// down, or run.json was lost. The service never ends one, since it does not
// know what it is doing (see check). An administrator who asks for Reset has
// decided that TUN must end, so Reset may, but only if the system says for
// certain that the process is our own program: the very file that Start runs,
// which only an administrator can replace, named by its number and its start
// time. Everything else is left alone, and the check before the cleanup says
// what it is.

// endLeftovers ends them, for Reset only. After it the cleanup must run, so
// it leaves a run.json.
func (s *Service) endLeftovers() error {
	left, err := s.sys.Leftovers()
	if err != nil || len(left) > 0 {
		s.doubt()
	}
	if err != nil {
		return fmt.Errorf("it is not known whether a tailscaled of ours still runs without the service: %w", err)
	}
	if len(left) == 0 {
		return nil
	}
	for _, p := range left {
		s.logf("ending our own tailscaled (PID %d)", p.PID)
		if err := s.end(p); err != nil {
			return fmt.Errorf("our own tailscaled (PID %d) could not be ended: %w", p.PID, err)
		}
	}
	// Without a run.json nothing would be cleaned up after them.
	if _, err := os.Stat(s.runFile()); errors.Is(err, fs.ErrNotExist) {
		if err := writeJSON(s.runFile(), started{Owner: "unknown"}); err != nil {
			s.logf("%v", err) // such as without the folder; Reset cleans up itself then
		}
	}
	return nil
}

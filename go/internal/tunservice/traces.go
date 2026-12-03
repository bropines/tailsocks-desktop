package tunservice

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// What an ended tailscaled left in the system can keep direct access from
// working, so a user is told when it may be there. That is always, except in
// one certain case: run.json was not there, so nothing was left to clean up,
// and no start since then got as far as starting the program. Only then does
// run.json say so, and it only changes what is said. What is cleaned up, and
// when, does not depend on it.

// notStarted has the text of the error that it marks.
type notStarted struct{ error }

func (e notStarted) Unwrap() error { return e.error }

// NotStarted marks an error of System's Start: the program was certainly not
// started, not even for a moment. After every other error tailscaled may have
// run.
func NotStarted(err error) error { return notStarted{err} }

// IsNotStarted finds the mark.
func IsNotStarted(err error) bool {
	_, is := errors.AsType[notStarted](err)
	return is
}

// neverRan is why a cleanup failed for which there is nothing to clean up.
type neverRan struct{ error }

func (e neverRan) Unwrap() error { return e.error }

// never says that there is nothing of ours in the system.
func (r *started) never() bool { return r.PID == 0 && r.NotStarted != "" }

// clean says that certainly no tailscaled has run since the last cleanup. It
// must be asked before run.json is written for the next start.
func (s *Service) clean() bool {
	r, err := s.read()
	return err == nil && (r == nil || r.never()) && !s.doubted
}

// doubt is for everything that could be a tailscaled that run.json does not
// know. From then on until a cleanup has worked, one may have run.
func (s *Service) doubt() {
	s.doubted = true
	if r, err := s.read(); err == nil && r != nil && r.NotStarted != "" {
		r.NotStarted = ""
		if err := writeJSON(s.runFile(), r); err != nil {
			s.logf("%v", err)
		}
	}
}

// cleanup is the only way to clean up. Each one is in the log from its start
// on, so that the log also shows that there was none.
func (s *Service) cleanup() error {
	s.logf("cleanup: started")
	began := time.Now()
	err := s.sys.Cleanup()
	if err != nil {
		s.logf("cleanup: failed after %v: %v", took(began), err)
	} else {
		s.logf("cleanup: done after %v", took(began))
	}
	return err
}

// end is the only way to end a tailscaled. How long it takes is in the log
// too: Windows waits for the service only for some time when it shuts down.
func (s *Service) end(p Process) error {
	s.logf("tailscaled (PID %d): asked to end", p.PID)
	began := time.Now()
	err := s.sys.Stop(p)
	if err != nil {
		s.logf("tailscaled (PID %d): has not ended after %v: %v", p.PID, took(began), err)
	} else {
		s.logf("tailscaled (PID %d): ended after %v", p.PID, took(began))
	}
	return err
}

func took(began time.Time) time.Duration { return time.Since(began).Round(time.Millisecond) }

// cleanupFailed is the error for a Cleanup that failed with err.
func (s *Service) cleanupFailed(r *started, err error) error {
	if !r.never() || s.doubted {
		return fmt.Errorf("the cleanup failed: %w", err)
	}
	// Often it is the same reason: both need the same program.
	if !strings.HasPrefix(err.Error(), r.NotStarted) {
		err = fmt.Errorf("%s; the cleanup failed too: %w", r.NotStarted, err)
	}
	return neverRan{err}
}

// untidy says what an error of tidy means: that nothing was left to clean up,
// or else what may be wrong.
func untidy(may string, err error) error {
	if _, never := errors.AsType[neverRan](err); never {
		may = "tailscaled was not started, so it left nothing in the system to clean up"
	}
	return fmt.Errorf("%s: %w", may, err)
}

// withFirst keeps the reason for the first of several attempts in a row
// visible, whatever the later ones fail with.
func withFirst(first, now string) string {
	if strings.Contains(now, first) { // also if there is no first one
		return now
	}
	if strings.Contains(first, now) {
		return first
	}
	return first + "; then: " + now
}

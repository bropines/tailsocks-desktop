package proc

import (
	"errors"
	"os"
	"testing"
)

// Both ways must give exactly the same time: one may be saved and the other
// compared with it.
func TestListedStartTime(t *testing.T) {
	want, err := startTime(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := listedStartTime(os.Getpid()); err != nil || got != want {
		t.Errorf("listed start time %q (%v), want %q", got, err, want)
	}
	if _, err := listedStartTime(1); !errors.Is(err, ErrGone) { // PIDs are multiples of 4
		t.Errorf("a PID that cannot exist: %v, want %v", err, ErrGone)
	}
	// PID 4 is the System process, which a normal user cannot open.
	if s, err := startTime(4); err != nil || s == "" {
		t.Errorf("the System process: %q, %v", s, err)
	}
}

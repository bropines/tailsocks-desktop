package tunwin

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type entry struct {
	set    []Restarts
	setErr error
	closed int
}

func (e *entry) SetRestarts(r Restarts) error { e.set = append(e.set, r); return e.setErr }
func (e *entry) Close() error                 { e.closed++; return nil }

// Windows starts the service again after every crash, soon, and forgets the
// crashes after a day.
func TestRecovery(t *testing.T) {
	e := &entry{}
	if err := setRecovery(func() (ServiceConfig, error) { return e, nil }); err != nil {
		t.Fatal(err)
	}
	if len(e.set) != 1 || e.closed != 1 {
		t.Fatalf("set %v, closed %d", e.set, e.closed)
	}
	r := e.set[0]
	// The first, the second and every later failure.
	if len(r.Delays) != 3 {
		t.Errorf("delays %v", r.Delays)
	}
	for _, d := range r.Delays {
		if d <= 0 || d > 10*time.Second {
			t.Errorf("delay %v: not a restart after some seconds", d)
		}
	}
	if r.Reset != 24*time.Hour {
		t.Errorf("reset after %v", r.Reset)
	}

	// Errors are said, with what they mean.
	e = &entry{setErr: errors.New("access is denied")}
	err := setRecovery(func() (ServiceConfig, error) { return e, nil })
	if err == nil || !strings.Contains(err.Error(), "will not start the TUN service again after a crash: access is denied") || e.closed != 1 {
		t.Errorf("%v, closed %d", err, e.closed)
	}
	err = setRecovery(func() (ServiceConfig, error) { return nil, errors.New("no such service") })
	if err == nil || !strings.Contains(err.Error(), "no such service") {
		t.Errorf("%v", err)
	}
}

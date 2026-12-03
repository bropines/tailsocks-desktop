// Package proc starts tailscaled so that it outlives tailsocksd, and tells
// later whether a PID still is the process that was started.
package proc

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// ErrGone means that the process has ended; its PID may be in use again.
var ErrGone = errors.New("the process has ended")

var errNoBoot = errors.New("a process with this number and start time runs, but the record is of an older version and does not say in which run of the computer it was made")

// ID names one process. A PID alone does not: it is used again later.
type ID struct {
	PID     int    `json:"pid"`
	Started string `json:"started"` // the system's start time, only compared
	// Boot is the run of the computer. Linux counts start times from the
	// boot, so another process can have both of the above after a restart.
	// Elsewhere Identify leaves it empty and Alive ignores it, but the TUN
	// service of macOS fills it in and compares it itself.
	//
	// It is a field of its own, not a part of Started: an older layer ignores
	// it and still finds the process. With another Started it would take the
	// process for ended. A record that such a layer wrote has none, see
	// AliveAs.
	Boot string `json:"boot,omitempty"`
}

// system is what the functions below ask. Only tests change it.
var system = struct {
	startTime func(pid int) (string, error)
	boot      func() (string, error)
	arguments func(pid int) ([]string, error)
}{startTime, BootID, arguments}

// Identify fails if the boot ID is needed but not known: without it nobody
// could be certain later.
func Identify(pid int) (ID, error) {
	s, err := system.startTime(pid)
	if err != nil {
		return ID{PID: pid}, err
	}
	boot, err := system.boot()
	return ID{pid, s, boot}, err
}

// Alive reports whether the process still runs. Other errors mean that it is
// not known, and then nothing may be killed or started again. Without the
// boot ID it is still certain that a process has ended if its number is not
// in use, or by one with another start time.
func (id ID) Alive() (bool, error) {
	boot, bootErr := system.boot()
	if bootErr == nil && boot != "" && id.Boot != "" && id.Boot != boot {
		return false, nil // it ended with that run of the computer
	}
	s, err := system.startTime(id.PID)
	if errors.Is(err, ErrGone) {
		return false, nil
	}
	if err != nil || s != id.Started {
		return false, err
	}
	if bootErr != nil {
		return false, bootErr
	}
	if boot != "" && id.Boot == "" {
		return false, errNoBoot
	}
	return true, nil
}

// AliveAs is Alive, but also finds out about a record without the boot ID that
// is needed. ours gets the arguments of the process that now has the number
// and start time, and must be right both ways: only and always true for the
// recorded one. If it runs, AliveAs returns its ID with the boot ID. Only that
// one can be used for Alive and Stop.
func (id ID) AliveAs(ours func(args []string) bool) (ID, bool, error) {
	alive, err := id.Alive()
	if !errors.Is(err, errNoBoot) {
		return id, alive, err
	}
	args, argsErr := system.arguments(id.PID)
	// If it had the number before and has it now, these are its arguments.
	now, err := Identify(id.PID)
	if errors.Is(err, ErrGone) || err == nil && now.Started != id.Started {
		return id, false, nil
	}
	if err != nil {
		return id, false, err
	}
	if argsErr != nil {
		return id, false, fmt.Errorf("%w. Its arguments, which would tell, cannot be read: %w. If this stays so, restart the computer", errNoBoot, argsErr)
	}
	if !ours(args) {
		return id, false, nil
	}
	return now, true, nil
}

// Stop ends exactly this process: politely where the system can, then by
// force. It returns once the process is gone.
func (id ID) Stop(grace time.Duration) error {
	for _, step := range []struct {
		f    func(*os.Process) error
		wait time.Duration
	}{{interrupt, grace}, {(*os.Process).Kill, 10 * time.Second}} {
		alive, err := id.Alive()
		if err != nil || !alive {
			return err
		}
		p, err := os.FindProcess(id.PID)
		if err == nil {
			err = step.f(p)
			p.Release()
		}
		if err != nil {
			// If it has just ended by itself, Windows reports other errors
			// than ErrProcessDone.
			if alive, aliveErr := id.Alive(); aliveErr == nil && !alive {
				return nil
			}
			if !errors.Is(err, os.ErrProcessDone) {
				return err
			}
		}
		for end := time.Now().Add(step.wait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if alive, err := id.Alive(); err != nil || !alive {
				return err
			}
		}
	}
	return errors.New("the process does not end")
}

package proc

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// StartedAt is when the process started, only to show it. Started itself is
// only compared. This does not say whether the process still runs.
func (id ID) StartedAt() (time.Time, error) {
	return startedAt(runtime.GOOS, id.Started, func() ([]byte, error) { return os.ReadFile("/proc/stat") })
}

// startedAt reads what startTime makes on each system. stat reads /proc/stat.
func startedAt(goos, started string, stat func() ([]byte, error)) (time.Time, error) {
	whole, _, _ := strings.Cut(started, ".") // macOS also has microseconds
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	switch goos {
	case "darwin":
		return time.Unix(n, 0), nil
	case "windows":
		return time.Unix(0, n), nil
	case "linux":
		// In ticks since the start of the system. Programs always get 100 in a
		// second, whatever the kernel itself uses.
		b, err := stat()
		if err != nil {
			return time.Time{}, err
		}
		for line := range strings.Lines(string(b)) {
			if value, ok := strings.CutPrefix(line, "btime "); ok {
				boot, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
				return time.Unix(boot+n/100, 0), err
			}
		}
		return time.Time{}, errors.New("/proc/stat does not say when the system started")
	}
	return time.Time{}, fmt.Errorf("the start time of a process on %s is not known", goos)
}

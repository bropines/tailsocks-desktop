//go:build darwin || linux

package managed

import (
	"time"

	"golang.org/x/sys/unix"
)

var processStart = time.Now()

// sinceBoot also counts sleep. Go's own clock does not, and with it a pairing
// would outlive its time by as long as the computer slept.
func sinceBoot() time.Duration {
	var ts unix.Timespec
	if err := unix.ClockGettime(sleepClock, &ts); err != nil {
		return time.Since(processStart) // as on Android
	}
	return time.Duration(ts.Nano())
}

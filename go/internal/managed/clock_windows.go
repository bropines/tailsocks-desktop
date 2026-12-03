package managed

import (
	"time"

	"golang.org/x/sys/windows"
)

// sinceBoot also counts sleep, see GetTickCount64.
func sinceBoot() time.Duration { return windows.DurationSinceBoot() }

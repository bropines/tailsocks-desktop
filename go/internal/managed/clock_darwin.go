package managed

import "golang.org/x/sys/unix"

// On macOS this one goes on during sleep, see clock_gettime(3).
const sleepClock = unix.CLOCK_MONOTONIC

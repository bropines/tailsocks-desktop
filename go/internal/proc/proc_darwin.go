package proc

import (
	"errors"
	"fmt"
	"io"

	"golang.org/x/sys/unix"
)

const zombie = 5 // SZOMB in sys/proc.h

func startTime(pid int) (string, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	// For a missing process macOS returns success and no data, which x/sys
	// reports as EIO.
	if errors.Is(err, unix.EIO) || errors.Is(err, unix.ESRCH) || errors.Is(err, io.EOF) {
		return "", ErrGone
	}
	if err != nil {
		return "", err
	}
	if int(k.Proc.P_pid) != pid || k.Proc.P_stat == zombie {
		return "", ErrGone
	}
	return fmt.Sprintf("%d.%06d", k.Proc.P_starttime.Sec, k.Proc.P_starttime.Usec), nil
}

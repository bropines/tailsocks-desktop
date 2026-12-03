package proc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// BootID names this run of the computer. Containers have the host's, or one
// for each of their own runs. Both are right: their processes end with them,
// and the ticks of startTime go on with the host.
func BootID() (string, error) { return readBootID("/proc/sys/kernel/random/boot_id") }

func arguments(pid int) ([]string, error) { return readArguments(fmt.Sprintf("/proc/%d/cmdline", pid)) }

// startTime is field 22 of /proc/PID/stat, in ticks since the boot. The
// program's name before it may hold spaces and parentheses, so fields are
// counted after the last ")".
func startTime(pid int) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if errors.Is(err, fs.ErrNotExist) || strings.Contains(fmt.Sprint(err), "no such process") {
		return "", ErrGone
	}
	if err != nil {
		return "", err
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(f) < 20 {
		return "", fmt.Errorf("/proc/%d/stat: unexpected %q", pid, s)
	}
	if f[0] == "Z" || f[0] == "X" {
		return "", ErrGone // ended, its parent has not collected it yet
	}
	return f[19], nil
}

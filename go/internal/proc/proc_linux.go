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
	if f[0] == "X" {
		return "", ErrGone
	}
	if f[0] == "Z" {
		// Ended, and its parent has not collected it yet. But the main thread
		// of a program that ends with threads still running shows as a zombie
		// while the other threads, which hold its sockets, are still going
		// down. On a busy computer that takes a moment, and a new process
		// would find the ports of the old one in use.
		tasks, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
		if err == nil && othersRun(tasks, pid) {
			return f[19], nil
		}
		return "", ErrGone
	}
	return f[19], nil
}

// othersRun says whether threads other than the main one are left.
func othersRun(tasks []fs.DirEntry, pid int) bool {
	main := fmt.Sprint(pid)
	for _, t := range tasks {
		if t.Name() != main {
			return true
		}
	}
	return false
}

package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no signal for a process without a console.
func interrupt(p *os.Process) error { return p.Kill() }

// Detach lets the process outlive its parent, without a console window.
func Detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
}

func startTime(pid int) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return "", ErrGone
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// Not ours, or not any more: after a restart of Windows a system
		// process may have our old PID.
		return listedStartTime(pid)
	}
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	// An open handle keeps an ended process visible.
	if s, err := windows.WaitForSingleObject(h, 0); err != nil {
		return "", err
	} else if s == windows.WAIT_OBJECT_0 {
		return "", ErrGone
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return "", err
	}
	return fmt.Sprint(created.Nanoseconds()), nil
}

// listedStartTime finds the same time in the system's list of processes, which
// needs no access to the process itself.
func listedStartTime(pid int) (string, error) {
	const entrySize = unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{})
	for size := uint32(1 << 20); size <= 1<<28; size *= 2 {
		buf := make([]uint64, size/8) // aligned for the entries
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&buf[0]), size, nil)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) {
			continue
		}
		if err != nil {
			return "", err
		}
		for at := uintptr(0); at+entrySize <= uintptr(len(buf))*8; {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(unsafe.Pointer(&buf[0]), at))
			if p.UniqueProcessID == uintptr(pid) {
				t := windows.Filetime{LowDateTime: uint32(p.CreateTime), HighDateTime: uint32(p.CreateTime >> 32)}
				return fmt.Sprint(t.Nanoseconds()), nil
			}
			if p.NextEntryOffset == 0 {
				return "", ErrGone
			}
			at += uintptr(p.NextEntryOffset)
		}
		return "", errors.New("the list of processes is damaged")
	}
	return "", errors.New("the list of processes is too long")
}

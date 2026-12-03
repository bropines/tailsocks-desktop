package sharedfs

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

func systemFolders() []string {
	return []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/boot", "/dev", "/proc", "/sys", "/var/lib", "/var/log"}
}

// notSpecial refuses what is in /proc, see keep.go.
func notSpecial(file *os.File) error {
	return withHandle(file, func(fd uintptr) error {
		var st unix.Statfs_t
		if err := unix.Fstatfs(int(fd), &st); err != nil {
			return err
		}
		if st.Type == unix.PROC_SUPER_MAGIC {
			return errProcess
		}
		return nil
	})
}

// realOf asks the system for the path of an open file.
func realOf(file *os.File) (real string, err error) {
	err = withHandle(file, func(fd uintptr) (err error) {
		real, err = os.Readlink("/proc/self/fd/" + strconv.Itoa(int(fd)))
		return err
	})
	return real, err
}

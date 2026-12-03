//go:build !windows

package reason

import (
	"errors"
	"syscall"
)

func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

var fullDisk error = syscall.ENOSPC // for the tests

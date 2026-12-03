//go:build !linux

package proc

import "errors"

// BootID is "": the start times here are dates, not counted from the boot.
func BootID() (string, error) { return "", nil }

// arguments is only asked about an ID that needs a boot ID and has none.
func arguments(int) ([]string, error) { return nil, errors.ErrUnsupported }

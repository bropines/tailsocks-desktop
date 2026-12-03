//go:build !linux && !windows

package main

import (
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
)

// open always fails. On macOS a rule of pf for this program would stay after
// a crash of the service, so it is not built there; see docs/TUN.md.
func open(netask.Question) (netask.Dial, error) {
	return nil, errors.New("this system has no lookup in the current network's DNS")
}

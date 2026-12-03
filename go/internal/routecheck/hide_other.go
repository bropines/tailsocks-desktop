//go:build !windows

package routecheck

import "os/exec"

func hideWindow(*exec.Cmd) {}

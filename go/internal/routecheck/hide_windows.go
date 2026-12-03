//go:build windows

package routecheck

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a program from opening a console window.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

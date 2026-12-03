package server

import "github.com/bropines/tailsocks-desktop/go/internal/tunservice"

const (
	tunSocket       = tunservice.Socket
	tunDaemonSocket = tunservice.DaemonSocket
)

// tunInstallPaths are what the steps of installation leave behind. The data
// folder stays after the unit is removed, with the block's state.
var tunInstallPaths = []string{"/etc/systemd/system/tailsocks-tun.service", tunservice.Dir}

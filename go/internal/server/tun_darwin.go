package server

import "github.com/bropines/tailsocks-desktop/go/internal/tunmac"

const (
	tunSocket       = tunmac.Socket
	tunDaemonSocket = tunmac.DaemonSocket
)

// tunInstallPaths are what the steps of installation leave behind.
var tunInstallPaths = []string{"/Library/LaunchDaemons/" + tunmac.Label + ".plist", tunmac.ProgramDir}

package server

import (
	"context"
	"errors"
	"net"
	"os/user"

	"golang.org/x/sys/windows"

	"github.com/bropines/tailsocks-desktop/go/internal/tunwin"
)

// tunHost is the real service. Dial checks that only an administrator can
// have made the pipe. NOT CHECKED: this has never run on Windows.
type tunHost struct{}

func (tunHost) Dial(ctx context.Context) (net.Conn, error) {
	return tunwin.Dial(ctx, tunSocket)
}

const (
	tunSocket       = tunwin.PipePath
	tunDaemonSocket = tunwin.DaemonPipe
)

// DialNode is TUNNodeHost. It checks who owns the pipe, see tunwin.
func (tunHost) DialNode(ctx context.Context) (net.Conn, error) {
	return tunwin.DialDaemon(ctx, tunDaemonSocket)
}

func (tunHost) User() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.Uid, nil // the SID
}

// Installed is tunInstalled. It asks the service manager with the least
// rights, which every user has: mgr.Connect would want all of them.
// NOT CHECKED on Windows.
func (tunHost) Installed() (bool, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(m)
	name, err := windows.UTF16PtrFromString(tunwin.ServiceName)
	if err != nil {
		return false, err
	}
	s, err := windows.OpenService(m, name, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	windows.CloseServiceHandle(s)
	return true, nil
}

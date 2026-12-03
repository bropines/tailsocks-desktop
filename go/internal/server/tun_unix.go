//go:build !windows

package server

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"strconv"
)

// tunHost is the real service. Only root can change the folder of its socket,
// so nobody else can listen there.
type tunHost struct{}

func (tunHost) Dial(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", tunSocket)
}

// DialNode is TUNNodeHost. Its socket is in the same folder.
func (tunHost) DialNode(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", tunDaemonSocket)
}

// User is the effective one, as the service gets it from the socket.
func (tunHost) User() (string, error) { return strconv.Itoa(os.Geteuid()), nil }

// Installed is tunInstalled: whether one of tunInstallPaths is there. Only
// root can change them. Any other error than a missing file is not known.
func (tunHost) Installed() (bool, error) { return anyThere(tunInstallPaths) }

func anyThere(paths []string) (bool, error) {
	var unknown error
	for _, p := range paths {
		_, err := os.Lstat(p)
		switch {
		case err == nil:
			return true, nil
		case !errors.Is(err, fs.ErrNotExist):
			unknown = err
		}
	}
	return false, unknown
}

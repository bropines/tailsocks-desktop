package ipc

import (
	"context"
	"net"
	"os/user"

	"tailscale.com/safesocket"
)

// Path returns the pipe called name. The SID keeps users apart; safesocket
// checks the pipe's owner and access list on both sides.
func Path(root, name string) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return `\\.\pipe\tailsocks-` + u.Uid + "-" + shortID(root) + "-" + name, nil
}

func Listen(path string) (net.Listener, error) { return safesocket.ListenCurrentUser(path) }

func Dial(ctx context.Context, path string) (net.Conn, error) {
	return safesocket.ConnectCurrentUserContext(ctx, path)
}

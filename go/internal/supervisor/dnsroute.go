package supervisor

import (
	"fmt"
	"strconv"

	"tailscale.com/ipn"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// SocksRoute is where the account's SOCKS5 proxy is and how to log in, for as
// long as the account runs and is connected. Otherwise it is an error, and the
// caller must use nothing else: a tailscaled that is not connected has no
// routes, and without the kill switch its proxy would connect directly. key
// changes with the process, so nobody keeps a connection to an older one.
func (i *Instance) SocksRoute() (addr string, auth protocol.ProxyAuth, key string, err error) {
	v := i.View()
	switch {
	case v.Process != protocol.ProcessRunning:
		return "", auth, "", fmt.Errorf("%w: the account's tailscaled is %s", ErrState, v.Process)
	case v.State != ipn.Running.String():
		return "", auth, "", fmt.Errorf("%w: the account is not connected, its state is %q", ErrState, v.State)
	case v.SocksAddr == "":
		return "", auth, "", fmt.Errorf("%w: the account has no SOCKS5 port", ErrState)
	}
	if auth, err = i.webAuth(); err != nil {
		return "", auth, "", err
	}
	return v.SocksAddr, auth, strconv.Itoa(v.PID) + "@" + v.SocksAddr, nil
}

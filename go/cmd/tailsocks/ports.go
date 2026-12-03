package main

import (
	"fmt"
	"strconv"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// portsNote: nobody but the user knows all of these programs, and the app
// changes the system's proxy only after a click.
const portsNote = `Programs that were set up with the old port do not follow. Change it in them:
  - the system proxy: if it was turned on in the app, put the old settings back
    there and turn it on again. Until then it uses the old port, and another
    program may get that port;
  - browser windows opened by TailSocks: close them and open them again;
  - other programs, copied commands, SSH settings with a port and variables
    such as HTTP_PROXY;
  - the control server's proxy, also a saved one, if it is this account.
`

// wantedPort reads a port as the layer wants it: nil stays, and 0 is
// automatic. The layer checks the rest.
func wantedPort(text string) (*int, error) {
	switch text {
	case "":
		return nil, nil
	case "auto":
		return new(int), nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return nil, usageError(`a port must be a number or "auto"`)
	}
	return &n, nil
}

func (a *app) ports(args []string) error {
	fs := a.flags()
	socks := fs.String("socks", "", "")
	http := fs.String("http", "", "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	p := protocol.PortsParams{}
	if p.Socks, err = wantedPort(*socks); err == nil {
		p.HTTP, err = wantedPort(*http)
	}
	if err != nil {
		return err
	}
	change := p.Socks != nil || p.HTTP != nil
	connect := a.connect
	if change {
		connect = a.connectOrStart
	}
	c, acc, err := a.openAccount(names[0], connect)
	if err != nil {
		return err
	}
	defer c.Close()
	old := acc
	if change {
		p.ID = acc.ID
		if err := a.call(c, protocol.MethodAccountPorts, p, &acc); err != nil {
			// The ports may be saved although it failed. Then they are the
			// same as at the next start.
			return fmt.Errorf("%w\nTo see which ports it has now: tailsocks ports %s", err, old.ID)
		}
	}
	fmt.Fprint(a.out, table([][]string{{"SOCKS5:", acc.SocksAddr}, {"HTTP:", httpText(acc)}}))
	if acc.SocksAddr != old.SocksAddr || acc.HTTPPort != old.HTTPPort {
		fmt.Fprint(a.out, portsNote)
	}
	if change && acc.Process != protocol.ProcessStopped {
		if acc, err = a.wait(acc.ID, stateTimeout, running); err != nil {
			return err
		}
		a.report(acc)
	}
	return nil
}

// httpText is the HTTP proxy's address, or says that it is off and keeps the
// port that comes back when it is turned on.
func httpText(a protocol.Account) string {
	if a.HTTPAddr != "" {
		return a.HTTPAddr
	}
	if a.HTTPPort > 0 {
		return fmt.Sprintf("off (port %d is kept)", a.HTTPPort)
	}
	return "off"
}

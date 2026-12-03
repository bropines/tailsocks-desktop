// Command tailsocks-lookup asks the current network's DNS for the addresses of
// one name, writes them down and ends. Only the TUN service starts it, when
// nothing else finds the account's own control server and its block is on; see
// docs/TUN.md. It takes no arguments, no settings and no environment. The
// question is one line of its standard input, the answer is one line of its
// output. It gives up the rights that it needs for its sockets before it reads
// anything from the network, and it ends when its input closes, so it does not
// outlive the service.
//
// Without the service's rights it can only fail: it cannot make a socket that
// the block would let out.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
)

func main() {
	time.AfterFunc(netask.Limit, func() { os.Exit(3) })
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 1 {
		return fmt.Errorf("only the TUN service starts this program")
	}
	q, err := netask.ReadQuestion(os.Stdin, func() { os.Exit(4) })
	if err != nil {
		return err
	}
	dial, err := open(q)
	if err != nil {
		return err
	}
	b, err := json.Marshal(netask.Ask(context.Background(), q, dial))
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(b, '\n'))
	return err
}

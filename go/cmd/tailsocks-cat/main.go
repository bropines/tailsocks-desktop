// Command tailsocks-cat is one TailCat tunnel. Only tailsocksd starts it; what
// they say to each other is in package cat. It uses the library
// github.com/tailscale/tailcat.
//
// Nothing of that library is ever written anywhere: its log has addresses and
// keys. Errors are covered with cat.Clean, and what a person has asked for
// through a tunnel is not in them.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"

	// DERP then uses the proxy of the system, like tailscaled.
	_ "tailscale.com/feature/condregister/useproxy"
)

// askLimit is for the list of relays and for looking for the nearest one.
const askLimit = 25 * time.Second

func main() {
	log.SetOutput(io.Discard) // of the library, where it has no other log
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, cat.Clean(err.Error()))
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	in = io.LimitReader(in, cat.MaxLine)
	ctx, cancel := context.WithTimeout(context.Background(), askLimit)
	defer cancel()
	if len(args) == 3 && args[0] == cat.Run {
		dir, isDir := strings.CutPrefix(args[1], cat.DirArg)
		socket, isSocket := strings.CutPrefix(args[2], cat.SocketArg)
		if isDir && isSocket {
			return tunnel(dir, socket, in)
		}
	}
	if len(args) == 1 {
		switch args[0] {
		case cat.Read:
			return answer(in, out, func(r cat.AddressRequest) (any, error) { return readAddress(r.Address) })
		case cat.Lookup:
			return answer(in, out, func(r cat.LookupRequest) (any, error) { return lookup(ctx, r) })
		case cat.Create:
			return answer(in, out, func(r cat.LookupRequest) (any, error) { return create(ctx, r) })
		case cat.Pipe:
			return pipe(in, out)
		}
	}
	return errors.New("only TailSocks starts this program. To use it: tailsocks tailcat")
}

// decode never repeats the input in its error.
func decode[T any](in io.Reader) (v T, err error) {
	if json.NewDecoder(in).Decode(&v) != nil {
		err = errors.New("the standard input ended, or it cannot be understood")
	}
	return v, err
}

func answer[T any](in io.Reader, out io.Writer, f func(T) (any, error)) error {
	request, err := decode[T](in)
	if err != nil {
		return err
	}
	result, err := f(request)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

// tunnel runs until it is told to end. See package cat for the order.
func tunnel(dir, socket string, in io.Reader) error {
	l, err := cat.TakeLock(dir)
	if errors.Is(err, lock.ErrHeld) {
		return errors.New("another process already has this tunnel")
	}
	if err != nil {
		return fmt.Errorf("the lock file: %w", err)
	}
	defer l.Close()
	c, err := decode[cat.Config](in)
	if err != nil {
		return err
	}
	if err := c.Check(); err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	ln, err := ipc.Listen(socket)
	if err != nil {
		return fmt.Errorf("the way to tell the state: %w", err)
	}
	defer ln.Close()
	failed := make(chan error, 1)
	fail := func(err error) {
		select {
		case failed <- err:
		default: // the first one counts
		}
	}
	h := newHub(cat.Status{PID: os.Getpid(), State: cat.StateStarting})
	go func() { fail(h.serve(ln)) }()
	end, err := start(c, h, fail)
	if err != nil {
		return err
	}
	defer end()
	select {
	case <-stop:
		return nil
	case err := <-failed:
		return err
	}
}

// start begins a tunnel whose Config is right, and returns what ends it. fail
// is for what it cannot go on with: the process then ends, and the layer
// starts it again.
func start(c cat.Config, h *hub, fail func(error)) (end func(), err error) {
	switch c.Kind {
	case cat.Client:
		return startClient(c, h, fail)
	case cat.Server:
		return startServer(c, h)
	}
	return nil, errors.New("this kind of tunnel is not known")
}

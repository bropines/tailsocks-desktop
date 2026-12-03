// Package client is how Go programs, such as the CLI, speak with tailsocksd.
package client

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/folder"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The errors of this package wrap one of these where a caller may want to
// handle it in its own way. If the layer refuses a request, the error is a
// *protocol.Error.
var (
	// ErrNotRunning means that there is no layer.
	ErrNotRunning = errors.New("TailSocks is off")
	// ErrShutdown means that the layer ended on purpose. Do not start it
	// again without being asked.
	ErrShutdown = errors.New("TailSocks was turned off")
	// ErrVersion means that the layer speaks another version of the protocol.
	// Only Shutdown works with it.
	ErrVersion = errors.New("the running TailSocks layer has another version")
	// ErrLost means that the connection ended without a reason, for example
	// because the layer crashed. It is not known whether open calls were done.
	ErrLost = errors.New("the connection to the TailSocks layer was lost")
)

// errClosed is the end of a connection that this side closed.
var errClosed = errors.New("the connection is closed")

const (
	helloTimeout = 10 * time.Second // for a layer that hangs
	writeTimeout = 10 * time.Second // the same
)

type Options struct {
	// Root is the data folder. "" is the user's own one.
	Root string
	// Program is tailsocksd. Only Start needs it.
	Program string
	// Name is for the layer's log.
	Name string
	// NoEvents is for a connection that only asks something. Its Snapshot
	// stays the first one, and its Watch sees nothing new. The layer does not
	// log it, and does not tell it about an end on purpose: that is ErrLost.
	NoEvents bool
}

// root is absolute, so that the layer understands it in the same way.
func (o Options) root() (string, error) {
	if o.Root == "" {
		return folder.Default()
	}
	return filepath.Abs(o.Root)
}

// address must be the same as that of server.Folder, but it does not make the
// data folder.
func (o Options) address() (string, error) {
	root, err := o.root()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(root)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w (there is no folder %s)", ErrNotRunning, root)
	}
	if err != nil {
		return "", err
	}
	return ipc.Path(resolved, "layer")
}

// Client is one connection to the layer. It also follows the layer's state.
// Its methods may be used at the same time.
type Client struct {
	version string
	can     []string
	conn    net.Conn
	done    chan struct{} // closed once reading has ended

	writeMu sync.Mutex // one line at a time

	mu      sync.Mutex
	lastID  uint64
	waiting map[uint64]chan<- protocol.Message
	snap    protocol.Snapshot
	changed chan struct{} // closed and replaced with each new snap
	err     error         // why reading ended
}

// Connect connects to a running layer. It starts nothing.
func Connect(ctx context.Context, o Options) (*Client, error) {
	return connect(ctx, o, protocol.Version)
}

func connect(ctx context.Context, o Options, version int) (*Client, error) {
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	conn, in, err := dial(ctx, o)
	if err != nil {
		return nil, err
	}
	p := protocol.HelloParams{Protocol: version, Client: o.Name, Events: !o.NoEvents}
	var hello protocol.HelloResult
	if err := exchange(ctx, conn, in, protocol.MethodHello, p, &hello); err != nil {
		conn.Close()
		var e *protocol.Error
		if errors.As(err, &e) && e.Code == protocol.CodeProtocol {
			err = fmt.Errorf("%w: %s", ErrVersion, e.Message)
		}
		return nil, err
	}
	c := &Client{
		version: hello.Version, can: hello.Capabilities, conn: conn, done: make(chan struct{}), lastID: 1,
		waiting: map[uint64]chan<- protocol.Message{}, snap: hello.Snapshot, changed: make(chan struct{}),
	}
	go c.read(in)
	return c, nil
}

// Shutdown ends the layer, even one of another version, and returns once it no
// longer listens. See protocol.ShutdownParams for stopAccounts.
func Shutdown(ctx context.Context, o Options, stopAccounts bool) error {
	conn, in, err := dial(ctx, o)
	if err != nil {
		return err
	}
	defer conn.Close()
	p := protocol.ShutdownParams{StopAccounts: stopAccounts}
	if err := exchange(ctx, conn, in, protocol.MethodShutdown, p, nil); err != nil {
		return err
	}
	// The layer closes the connection after it has stopped listening.
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	for in.Scan() {
	}
	return ctx.Err()
}

func dial(ctx context.Context, o Options) (net.Conn, *bufio.Scanner, error) {
	path, err := o.address()
	if err != nil {
		return nil, nil, err
	}
	conn, err := ipc.Dial(ctx, path)
	// A missing socket or pipe, or a socket that a dead layer left.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return nil, nil, fmt.Errorf("%w (nothing listens on %s)", ErrNotRunning, path)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("cannot connect to the TailSocks layer: %w", err)
	}
	in := bufio.NewScanner(conn)
	in.Buffer(nil, protocol.MaxMessage)
	return conn, in, nil
}

func request(id uint64, method string, params any) ([]byte, error) {
	p, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(protocol.Request{ID: id, Method: method, Params: p})
	if err == nil && len(b) >= protocol.MaxRequest {
		err = fmt.Errorf("%s: the request is too long", method)
	}
	return append(b, '\n'), err
}

func next(in *bufio.Scanner) (m protocol.Message, err error) {
	if !in.Scan() {
		if err = in.Err(); err == nil {
			err = io.EOF
		}
		return m, fmt.Errorf("%w: %w", ErrLost, err)
	}
	if err := json.Unmarshal(in.Bytes(), &m); err != nil {
		return m, fmt.Errorf("%w: it sent something that is not a message: %w", ErrLost, err)
	}
	return m, nil
}

func answer(m protocol.Message, result any) error {
	if m.Error != nil {
		return m.Error
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(m.Result, result); err != nil {
		return fmt.Errorf("the TailSocks layer sent a wrong answer: %w", err)
	}
	return nil
}

// exchange makes the first call of a connection. No event comes before its
// answer. After an error the connection is of no use.
func exchange(ctx context.Context, conn net.Conn, in *bufio.Scanner, method string, params, result any) error {
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	b, err := request(1, method, params)
	if err != nil {
		return err
	}
	var m protocol.Message
	if _, err = conn.Write(b); err != nil {
		err = fmt.Errorf("%w: %w", ErrLost, err)
	} else {
		m, err = next(in)
	}
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("the TailSocks layer does not answer: %w", ctx.Err())
	}
	if err != nil {
		return err
	}
	return answer(m, result)
}

func (c *Client) read(in *bufio.Scanner) {
	var end error
	shutdown := false
	for {
		m, err := next(in)
		if err != nil {
			end = err
			break
		}
		switch {
		case m.Event == protocol.EventShutdown:
			shutdown = true // open calls may still be answered
		case m.Event == protocol.EventSnapshot && m.Snapshot != nil:
			c.mu.Lock()
			c.snap = *m.Snapshot
			close(c.changed)
			c.changed = make(chan struct{})
			c.mu.Unlock()
		case m.Event == "": // other events are from a newer layer
			c.mu.Lock()
			w := c.waiting[m.ID]
			delete(c.waiting, m.ID)
			c.mu.Unlock()
			if w != nil {
				w <- m
			}
		}
	}
	if shutdown {
		end = ErrShutdown
	}
	c.conn.Close()
	c.mu.Lock()
	if c.err == nil {
		c.err = end
	}
	c.mu.Unlock()
	close(c.done)
}

func (c *Client) reason() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close ends the connection. The layer goes on running.
func (c *Client) Close() {
	c.mu.Lock()
	if c.err == nil {
		c.err = errClosed
	}
	c.mu.Unlock()
	c.conn.Close()
	<-c.done
}

// Version is that of the layer.
func (c *Client) Version() string { return c.version }

// Can reports whether the layer has a capability, see protocol.HelloResult.
func (c *Client) Can(capability string) bool { return slices.Contains(c.can, capability) }

// Snapshot is the newest one that came. It may be older than the answer to the
// last call. The first one of a new connection is not.
func (c *Client) Snapshot() protocol.Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snap
}

// Call sends a request and waits for its answer. result may be nil. If ctx
// ends before the answer, it is not known whether the request was done.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w := make(chan protocol.Message, 1)
	c.mu.Lock()
	c.lastID++
	id := c.lastID
	c.waiting[id] = w
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()
	b, err := request(id, method, params)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if _, err = c.conn.Write(b); err != nil {
		c.conn.Close() // after half a line nothing can follow
	}
	c.writeMu.Unlock()
	if err != nil {
		<-c.done
		return c.reason()
	}
	select {
	case m := <-w:
		return answer(m, result)
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
	}
	select {
	case m := <-w: // it came just before the end
		return answer(m, result)
	default:
		return c.reason()
	}
}

// Watch calls f with the current snapshot and then with each newer one until f
// returns true. Several changes may come as one. An error says why there will
// be no more.
func (c *Client) Watch(ctx context.Context, f func(protocol.Snapshot) bool) error {
	for {
		c.mu.Lock()
		snap, changed := c.snap, c.changed
		c.mu.Unlock()
		if f(snap) {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		case <-c.done:
			return c.reason()
		}
	}
}

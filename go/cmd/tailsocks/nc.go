package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Exit codes of nc. ssh shows only what is on the standard error.
const (
	exitAccount = 4 // there is no such account, or it is not connected
	exitProxy   = 5 // the account's proxy does not answer or refuses us
	exitTarget  = 6 // the proxy cannot connect to HOST:PORT
)

const (
	// The proxy is on this computer.
	proxyTimeout = 10 * time.Second
	// The proxy itself gives up after 15 seconds.
	targetTimeout = time.Minute
	// For the rest of what HOST sent, after sending to it has failed.
	drainTimeout = 5 * time.Second
)

// ncError is an error with its own exit code.
type ncError struct {
	code int
	err  error
}

func (e ncError) Error() string { return e.err.Error() }
func (e ncError) Unwrap() error { return e.err }

// credentials are the user name and the password of a proxy. Without a
// password there are none.
type credentials struct{ user, password string }

// proxyCredentials returns those of an account's SOCKS5 proxy. They never come
// from the arguments, which other users of this computer can see.
// The layer tells them over its private socket.
func proxyCredentials(ctx context.Context, c *client.Client, acc protocol.Account) (cred credentials, err error) {
	if !acc.Options.ProxyAuth {
		return credentials{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, proxyTimeout)
	defer cancel()
	var a protocol.ProxyAuth
	p := protocol.ProxyAuthParams{ID: acc.ID, Action: protocol.ProxyAuthGet}
	if err := c.Call(ctx, protocol.MethodAccountProxyAuth, p, &a); err != nil {
		return credentials{}, err
	}
	if a.Password == "" { // never go on without it
		return credentials{}, errors.New("the layer sent none")
	}
	return credentials{a.User, a.Password}, nil
}

// nc connects the standard input and output to HOST:PORT. There is only one
// way out: through the account's proxy. It never resolves HOST itself.
func (a *app) nc(args []string) error {
	fs := a.flags()
	rest, err := parse(fs, args, 3, 3)
	if err != nil {
		return err
	}
	target, err := socksTarget(rest[1], rest[2])
	if err != nil {
		return usageError(err.Error())
	}
	acc, cred, err := a.ncAccount(rest[0])
	if err != nil {
		return err
	}
	conn, err := socksConnect(a.ctx, acc.SocksAddr, target, cred)
	if err != nil {
		return err
	}
	defer conn.Close()
	return pipe(a.ctx, conn, a.in, a.out)
}

// ncAccount asks the layer. Only it knows that the program at the proxy's
// address is the account's tailscaled, and not one of another user who has
// taken the port. A tailscaled that is not connected would go around the
// tailnet: it has no routes, and then its proxy connects directly.
func (a *app) ncAccount(name string) (acc protocol.Account, cred credentials, err error) {
	c, err := a.connect()
	if err != nil {
		return acc, cred, err
	}
	defer c.Close()
	if acc, err = findAccount(c.Snapshot().Accounts, name); err != nil {
		return acc, cred, ncError{exitAccount, err}
	}
	if acc.Process != protocol.ProcessRunning || acc.State != "Running" {
		return acc, cred, ncError{exitAccount, fmt.Errorf("%s is not connected, it is %q", acc.Name, stateWord(acc))}
	}
	if cred, err = proxyCredentials(a.ctx, c, acc); err != nil {
		return acc, cred, ncError{exitProxy, fmt.Errorf("the password of the proxy: %w", err)}
	}
	return acc, cred, nil
}

// socksTarget is the address of a SOCKS5 request (RFC 1928, section 4). A name
// stays a name.
func socksTarget(host, port string) ([]byte, error) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, errors.New("PORT must be a number from 1 to 65535")
	}
	if h, ok := strings.CutPrefix(host, "["); ok {
		host = strings.TrimSuffix(h, "]") // an IPv6 address as in a URL
	}
	var b []byte
	ip, err := netip.ParseAddr(host)
	ip = ip.Unmap()
	switch {
	case err == nil && ip.Zone() != "":
		return nil, errors.New("HOST must not have a zone, the proxy does not know this computer's interfaces")
	case err == nil && ip.Is4():
		b = append([]byte{1}, ip.AsSlice()...)
	case err == nil:
		b = append([]byte{4}, ip.AsSlice()...)
	case len(host) > 255:
		return nil, errors.New("HOST is longer than 255 bytes")
	case strings.ContainsFunc(host, func(r rune) bool { return r <= ' ' || r == 0x7f }):
		return nil, errors.New("HOST must not have spaces or control characters")
	default:
		b = append([]byte{3, byte(len(host))}, host...)
	}
	return append(b, byte(n>>8), byte(n)), nil
}

// socksReplies are the errors of RFC 1928, section 6. tailscaled only uses the
// first one, whatever happened.
var socksReplies = map[byte]string{
	1: "it gave no reason; the device may be offline, or refuse the connection, or its name is not known",
	2: "this is not allowed",
	3: "the network cannot be reached",
	4: "the host cannot be reached",
	5: "the connection was refused",
	6: "it took too many hops",
	7: "it does not support this",
	8: "it does not support this kind of address",
}

// socksConnect makes a connection through the proxy at addr. If anything fails
// there is no connection at all.
func socksConnect(ctx context.Context, addr string, target []byte, cred credentials) (*net.TCPConn, error) {
	d := net.Dialer{Timeout: proxyTimeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, ncError{exitProxy, fmt.Errorf("the proxy of the account does not answer: %w", err)}
	}
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	conn.SetDeadline(time.Now().Add(proxyTimeout))
	if err := socksGreet(conn, cred); err != nil {
		conn.Close()
		return nil, ncError{exitProxy, fmt.Errorf("the proxy %s: %w", addr, err)}
	}
	conn.SetDeadline(time.Now().Add(targetTimeout))
	if err := socksRequest(conn, target); err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	return conn.(*net.TCPConn), nil
}

// socksGreet also logs in (RFC 1929) if there is a password.
func socksGreet(conn io.ReadWriter, cred credentials) error {
	const none, password = 0, 2
	method := byte(none)
	if cred.password != "" {
		method = password
	}
	if len(cred.user) > 255 || len(cred.password) > 255 {
		return errors.New("the user name or the password is longer than 255 bytes")
	}
	if _, err := conn.Write([]byte{5, 1, method}); err != nil {
		return err
	}
	var answer [2]byte
	if _, err := io.ReadFull(conn, answer[:]); err != nil {
		return fmt.Errorf("it is no SOCKS5 proxy, or it ended the connection: %w", err)
	}
	switch {
	case answer[0] != 5:
		return errors.New("it is no SOCKS5 proxy")
	case answer[1] != method && method == none:
		return errors.New("it wants a password")
	case answer[1] != method:
		return errors.New("it does not take a password")
	case method == none:
		return nil
	}
	b := append([]byte{1, byte(len(cred.user))}, cred.user...)
	b = append(append(b, byte(len(cred.password))), cred.password...)
	if _, err := conn.Write(b); err != nil {
		return err
	}
	if _, err := io.ReadFull(conn, answer[:]); err != nil {
		return err
	}
	if answer[1] != 0 {
		return errors.New("it refused the password")
	}
	return nil
}

func socksRequest(conn io.ReadWriter, target []byte) error {
	broken := func(err error) error {
		return ncError{exitProxy, fmt.Errorf("the proxy did not finish its answer: %w", err)}
	}
	if _, err := conn.Write(append([]byte{5, 1, 0}, target...)); err != nil {
		return broken(err)
	}
	// Read exactly the answer: what follows is already from HOST.
	var head [5]byte
	if _, err := io.ReadFull(conn, head[:4]); err != nil {
		return broken(err)
	}
	if head[0] != 5 {
		return broken(errors.New("it is no SOCKS5 proxy"))
	}
	if head[1] != 0 {
		why := socksReplies[head[1]]
		if why == "" {
			why = fmt.Sprintf("its error is %d", head[1])
		}
		return ncError{exitTarget, fmt.Errorf("the proxy cannot connect: %s", why)}
	}
	rest := 0
	switch head[3] {
	case 1:
		rest = 4
	case 4:
		rest = 16
	case 3:
		if _, err := io.ReadFull(conn, head[4:]); err != nil {
			return broken(err)
		}
		rest = int(head[4])
	default:
		return broken(errors.New("its address has an unknown type"))
	}
	if _, err := io.CopyN(io.Discard, conn, int64(rest)+2); err != nil {
		return broken(err)
	}
	return nil
}

// pipe copies in both directions until both have ended. The end of one does
// not end the other one.
func pipe(ctx context.Context, conn *net.TCPConn, in io.Reader, out io.Writer) error {
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	sent, received := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := io.Copy(conn, in)
		conn.CloseWrite() // it only fails on a dead connection, and receiving says why
		sent <- wrap("sending", err)
	}()
	go func() {
		_, err := io.Copy(out, conn)
		if c, ok := out.(io.Closer); ok {
			if closeErr := c.Close(); err == nil {
				err = closeErr
			}
		}
		received <- wrap("receiving", err)
	}()
	select {
	case err := <-received:
		if err != nil {
			return err // do not wait: nothing can end reading the standard input
		}
		return <-sent
	case err := <-sent:
		if err == nil {
			return <-received
		}
		select { // what HOST has sent before can still arrive
		case <-received:
		case <-time.After(drainTimeout):
		}
		return err
	}
}

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("the connection broke while %s: %w", what, err)
	}
	return nil
}

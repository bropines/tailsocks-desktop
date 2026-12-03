package dnsbridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"time"
)

// Login is the name and password of the account's proxies, if it has any.
type Login struct{ User, Password string }

// Dialer is what reaches the proxy of the account. It is the only thing that
// the bridge ever connects with, and only to the proxy's address.
type Dialer func(ctx context.Context, network, addr string) (net.Conn, error)

var socksReplies = map[byte]string{
	1: "general failure", 2: "not allowed by the proxy", 3: "network unreachable", 4: "host unreachable",
	5: "connection refused", 6: "TTL expired", 7: "command not supported", 8: "address type not supported",
}

// socksConnect makes a TCP connection to target through the SOCKS5 proxy at
// proxy (RFC 1928, with RFC 1929 for a password). The target is sent as an
// address: nothing is looked up here.
func socksConnect(ctx context.Context, dial Dialer, proxy string, login Login, target string) (net.Conn, error) {
	conn, err := dial(ctx, "tcp", proxy)
	if err != nil {
		return nil, fmt.Errorf("the account's proxy cannot be reached: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	err = socksHandshake(conn, login, target)
	if !stop() {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}

func socksHandshake(conn net.Conn, login Login, target string) error {
	methods := []byte{0x00}
	if login.Password != "" {
		methods = []byte{0x00, 0x02}
	}
	if _, err := conn.Write(append([]byte{5, byte(len(methods))}, methods...)); err != nil {
		return err
	}
	var choice [2]byte
	if _, err := io.ReadFull(conn, choice[:]); err != nil {
		return err
	}
	switch {
	case choice[0] != 5:
		return errors.New("the proxy does not speak SOCKS5")
	case choice[1] == 0x02 && login.Password != "":
		msg := []byte{1, byte(len(login.User))}
		msg = append(append(msg, login.User...), byte(len(login.Password)))
		if len(login.User) > 255 || len(login.Password) > 255 {
			return errors.New("the name or password of the proxy is too long for SOCKS5")
		}
		if _, err := conn.Write(append(msg, login.Password...)); err != nil {
			return err
		}
		var ok [2]byte
		if _, err := io.ReadFull(conn, ok[:]); err != nil {
			return err
		}
		if ok[1] != 0 {
			return errors.New("the proxy did not accept the account's password")
		}
	case choice[1] != 0x00:
		return errors.New("the proxy wants a way to log in that is not known here")
	}
	host, portText, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return err
	}
	req := []byte{5, 1, 0}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is4() {
			req = append(req, 1)
		} else {
			req = append(req, 4)
		}
		req = append(req, ip.AsSlice()...)
	} else {
		if len(host) > 255 {
			return errors.New("the name is too long for SOCKS5")
		}
		req = append(append(req, 3, byte(len(host))), host...)
	}
	if _, err := conn.Write(append(req, byte(port>>8), byte(port))); err != nil {
		return err
	}
	var head [4]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return err
	}
	if head[1] != 0 {
		why := socksReplies[head[1]]
		if why == "" {
			why = "code " + strconv.Itoa(int(head[1]))
		}
		return fmt.Errorf("the proxy refused the connection to the resolver: %s", why)
	}
	var rest int
	switch head[3] {
	case 1:
		rest = 4 + 2
	case 4:
		rest = 16 + 2
	case 3:
		var n [1]byte
		if _, err := io.ReadFull(conn, n[:]); err != nil {
			return err
		}
		rest = int(n[0]) + 2
	default:
		return errors.New("the proxy answered in a way that is not SOCKS5")
	}
	_, err = io.CopyN(io.Discard, conn, int64(rest))
	return err
}

package netask

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	tryTime    = 2 * time.Second
	askTime    = Limit - time.Second // so that an answer can still be written
	maxPackets = 32                  // in one try
)

// Dial connects to port 53 of one server, network is "udp" or "tcp". The
// socket must go out through the network of the question, with a random
// source port, and receive only from that server.
type Dial func(ctx context.Context, network string, server netip.Addr) (net.Conn, error)

// Sockets is how many sockets Ask may need for each server and network: one
// for IPv4 addresses and one for IPv6 addresses.
const Sockets = 2

// RandomPort is for a source port of at least 1024.
func RandomPort() (int, error) {
	for {
		var b [2]byte
		if _, err := rand.Read(b[:]); err != nil {
			return 0, err
		}
		if n := binary.BigEndian.Uint16(b[:]); n >= 1024 {
			return int(n), nil
		}
	}
}

// Ask asks the servers in order for the addresses of the name, IPv4 and IPv6
// at the same time. It asks nothing else and follows no alias by itself.
func Ask(ctx context.Context, q Question, dial Dial) Answer {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	types := []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA}
	found, errs := make([][]netip.Addr, len(types)), make([]error, len(types))
	var wg sync.WaitGroup
	for i, t := range types {
		wg.Go(func() { found[i], errs[i] = askType(ctx, q, t, dial) })
	}
	wg.Wait()
	var a Answer
	for _, addrs := range found {
		for _, ip := range addrs {
			if len(a.Addresses) < MaxAddresses && !slices.Contains(a.Addresses, ip) {
				a.Addresses = append(a.Addresses, ip)
			}
		}
	}
	if len(a.Addresses) == 0 {
		a.Error = "the name has no usable addresses"
		if err := errors.Join(errs...); err != nil {
			a.Error = fmt.Sprintf("%.200v", err)
		}
	}
	return a
}

func askType(ctx context.Context, q Question, t dnsmessage.Type, dial Dial) ([]netip.Addr, error) {
	last := errors.New("no DNS server was asked")
	for _, server := range q.Servers {
		if ctx.Err() != nil {
			break
		}
		r, err := exchange(ctx, "udp", server, q.Name, t, dial)
		if err == nil && r.truncated {
			r, err = exchange(ctx, "tcp", server, q.Name, t, dial)
			if err == nil && r.truncated {
				err = errors.New("the DNS server sent only a part over TCP too")
			}
		}
		if err == nil {
			return r.addrs, nil
		}
		last = err
	}
	return nil, last
}

func exchange(ctx context.Context, network string, server netip.Addr, name string, t dnsmessage.Type, dial Dial) (r result, err error) {
	ctx, cancel := context.WithTimeout(ctx, tryTime)
	defer cancel()
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return r, err
	}
	id := binary.BigEndian.Uint16(b[:])
	msg, err := build(id, name, t)
	if err != nil {
		return r, err
	}
	c, err := dial(ctx, network, server)
	if err != nil {
		return r, errors.New("the DNS server cannot be reached")
	}
	defer c.Close()
	if end, ok := ctx.Deadline(); ok {
		if err := c.SetDeadline(end); err != nil {
			return r, err
		}
	}
	if network == "tcp" {
		return overTCP(c, msg, id, name, t)
	}
	if _, err := c.Write(msg); err != nil {
		return r, errors.New("the DNS server cannot be reached")
	}
	buf := make([]byte, maxUDP+1)
	for range maxPackets {
		n, err := c.Read(buf)
		if err != nil {
			return r, errors.New("the DNS server did not answer")
		}
		if n > maxUDP {
			continue
		}
		if r, err = parse(buf[:n], id, name, t); !errors.Is(err, errNotOurs) {
			return r, err
		}
	}
	return result{}, errors.New("too many packets that do not answer the question")
}

func overTCP(c net.Conn, msg []byte, id uint16, name string, t dnsmessage.Type) (r result, err error) {
	if _, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(msg))), msg...)); err != nil {
		return r, errors.New("the DNS server cannot be reached over TCP")
	}
	var size [2]byte
	if _, err := io.ReadFull(c, size[:]); err != nil {
		return r, errors.New("the DNS server did not answer over TCP")
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	if n > maxTCP {
		return r, errors.New("the DNS server's answer is too long")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		return r, errors.New("the DNS server did not answer over TCP")
	}
	return parse(buf, id, name, t)
}

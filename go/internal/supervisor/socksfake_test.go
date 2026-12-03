package supervisor

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
)

// socksFake is a SOCKS5 proxy as tailscaled's: with a login if one is wanted,
// and with a reply code instead of a connection if reply is set. It asks the
// names to nobody: the target is what the client sent, for example a name.
type socksFake struct {
	Addr string

	mu      sync.Mutex
	targets []string // "host:port", as sent
	logins  []string // "user:password" of each connection, "" if none

	user, word string // the login that is wanted, "" for none
	reply      byte   // 0 connects, else this reply code (5 refused, 4 unreachable, 6 TTL expired)
	hang       bool   // never answers the first message
	// connect gives the connection to the target. nil: serve alone does it.
	connect func(target string) (net.Conn, error)
	// serve is the device when connect is nil. onConnect runs after a
	// successful request, before the reply.
	serve     func(c net.Conn, in *bufio.Reader)
	onConnect func()
}

func newSocksFake(t *testing.T, f *socksFake) *socksFake {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f.Addr = ln.Addr().String()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.handle(c)
		}
	}()
	return f
}

func (f *socksFake) Targets() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.targets...)
}

func (f *socksFake) Logins() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.logins...)
}

func (f *socksFake) handle(c net.Conn) {
	defer c.Close()
	in := bufio.NewReader(c)
	if f.hang {
		io.Copy(io.Discard, in)
		return
	}
	head := make([]byte, 2)
	if _, err := io.ReadFull(in, head); err != nil || head[0] != 5 {
		c.Write([]byte("SSH-2.0-x\r\n")) // not a proxy
		return
	}
	io.ReadFull(in, make([]byte, head[1]))
	login := ""
	if f.word == "" {
		c.Write([]byte{5, 0})
	} else {
		c.Write([]byte{5, 2})
		io.ReadFull(in, head[:2])
		u := make([]byte, head[1])
		io.ReadFull(in, u)
		n, _ := in.ReadByte()
		p := make([]byte, n)
		io.ReadFull(in, p)
		login = string(u) + ":" + string(p)
		if string(u) != f.user || string(p) != f.word {
			f.mu.Lock()
			f.logins = append(f.logins, login)
			f.mu.Unlock()
			c.Write([]byte{1, 1})
			return
		}
		c.Write([]byte{1, 0})
	}
	req := make([]byte, 4)
	if _, err := io.ReadFull(in, req); err != nil {
		return
	}
	var host string
	switch req[3] {
	case 1:
		b := make([]byte, 4)
		io.ReadFull(in, b)
		host = net.IP(b).String()
	case 4:
		b := make([]byte, 16)
		io.ReadFull(in, b)
		host = net.IP(b).String()
	default:
		n, _ := in.ReadByte()
		b := make([]byte, n)
		io.ReadFull(in, b)
		host = string(b)
	}
	port := make([]byte, 2)
	io.ReadFull(in, port)
	target := net.JoinHostPort(host, strconv.Itoa(int(port[0])<<8|int(port[1])))
	f.mu.Lock()
	f.targets = append(f.targets, target)
	f.logins = append(f.logins, login)
	f.mu.Unlock()
	if f.reply != 0 {
		c.Write([]byte{5, f.reply, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	var out net.Conn
	if f.connect != nil {
		var err error
		if out, err = f.connect(target); err != nil {
			c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
			return
		}
		defer out.Close()
	}
	if f.onConnect != nil {
		f.onConnect()
	}
	c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	if out == nil {
		if f.serve != nil {
			f.serve(c, in)
		}
		return
	}
	go func() {
		io.Copy(c, out)
		c.Close()
	}()
	io.Copy(out, in)
}

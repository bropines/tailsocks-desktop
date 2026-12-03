package server

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/net/dnscache"
)

// TestNameTimes checks nothing. It shows how long names and connections take
// on this Windows, for http:// control servers at localhost or at a name of
// the local network (patch 99i). tailscaled dials through dnscache.Resolver,
// which wraps Go's own resolver (dnscache.Get().Forward) and answers localhost
// itself under 99i. Go's resolver knows the hosts file and the DNS servers of
// adapters with a gateway, but not what Windows knows otherwise.
//
// Two of the resolvers ask this computer's own DNS servers for its name and
// for localhost, so it belongs only in the test VM, as all of the kit.
func TestNameTimes(t *testing.T) {
	const limit = 12 * time.Second // tailscaled waits for 10
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	began := time.Now()
	ip, ip6, all, err := (&dnscache.Resolver{Forward: dnscache.Get().Forward}).LookupIP(ctx, "localhost")
	t.Logf("dnscache.Resolver (tailscaled): localhost: %v, %v, %v in %v, %v", ip, ip6, all, time.Since(began), err)
	cancel()
	names := []string{"localhost", "127.0.0.1", hostname}
	for _, r := range []struct {
		name string
		*net.Resolver
	}{
		{"dnscache.Get().Forward (Go's resolver)", dnscache.Get().Forward},
		{"Windows' resolver", net.DefaultResolver},
		{"Go's, a DNS server that answers", goResolver(t, true)},
		{"Go's, a DNS server that does not", goResolver(t, false)},
	} {
		for _, name := range names {
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			began := time.Now()
			ips, err := r.LookupNetIP(ctx, "ip", name)
			t.Logf("%s: %s: %v in %v, %v", r.name, name, ips, time.Since(began), err)
			cancel()
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	for what, address := range map[string]string{"open": ln.Addr().String(), "closed": closed.Addr().String()} {
		for _, name := range append(names, "::1", "0.0.0.0") {
			d := net.Dialer{Timeout: limit}
			began := time.Now()
			c, err := d.DialContext(t.Context(), "tcp", net.JoinHostPort(name, port(address)))
			t.Logf("a port of 127.0.0.1 that is %s, through %s: %v, %v", what, name, time.Since(began), err)
			if err == nil {
				c.Close()
			}
		}
	}
}

// goResolver asks only a DNS server on this computer, which knows no names. It
// either says so, or never answers.
func goResolver(t *testing.T, answers bool) *net.Resolver {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if !answers || m.Unpack(buf[:n]) != nil {
				continue
			}
			reply := dnsmessage.Message{
				Header:    dnsmessage.Header{ID: m.ID, Response: true, RCode: dnsmessage.RCodeNameError},
				Questions: m.Questions,
			}
			if b, err := reply.Pack(); err == nil {
				pc.WriteTo(b, from)
			}
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "udp", pc.LocalAddr().String())
	}}
}

package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
)

func TestWebHost(t *testing.T) {
	ips := []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::4"), netip.MustParseAddr("100.64.0.4")}
	for name, want := range map[string]string{
		"pc.example.ts.net.": "pc.example.ts.net",
		"my_pc.lan":          "my_pc.lan",
		"":                   "100.64.0.4",
		"pc.":                "100.64.0.4",
		"192.168.1.1":        "100.64.0.4",
		"a.b:22":             "100.64.0.4",
		"a.b/c":              "100.64.0.4",
		"me@a.b":             "100.64.0.4",
		"a.b\r\nX: y":        "100.64.0.4",
		"a..b":               "100.64.0.4",
	} {
		// What the owner of a device writes is never used.
		p := &ipnstate.PeerStatus{DNSName: name, HostName: "router.lan", TailscaleIPs: ips}
		if got := webHost(p); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
	if got := webHost(&ipnstate.PeerStatus{TailscaleIPs: ips[:1]}); got != "fd7a:115c:a1e0::4" {
		t.Errorf("only IPv6: got %q", got)
	}
	if got := webHost(&ipnstate.PeerStatus{HostName: "router.lan"}); got != "" {
		t.Errorf("without a name and an address: got %q", got)
	}
}

// fakeProxy is a SOCKS5 proxy. first is how it answers the request to connect:
// "ok", "hang", a reply code as "code N", or "garbage" for a program that is not
// a proxy. After "ok" the device answers the request with second, if that is
// not empty. asked returns what was asked, one on each line: the target, and
// the request to the device.
func fakeProxy(t *testing.T, first, second string) (addr string, asked func() string) {
	t.Helper()
	seen := make(chan string, 10)
	f := &socksFake{}
	switch {
	case first == "hang":
		f.hang = true
	case first == "garbage":
		f.hang = false
		f.reply = 0
	case strings.HasPrefix(first, "code "):
		n, _ := strconv.Atoi(strings.TrimPrefix(first, "code "))
		f.reply = byte(n)
	}
	f.serve = func(c net.Conn, in *bufio.Reader) {
		r, err := http.ReadRequest(in)
		if err != nil {
			return
		}
		seen <- fmt.Sprintf("%s %s %s", r.Method, r.RequestURI, r.Host)
		if second == "" { // it never comes
			io.Copy(io.Discard, in)
			return
		}
		io.WriteString(c, second)
	}
	if first == "garbage" {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				// Read the greeting first: closing with unread data makes
				// Windows reset the connection, which is another result.
				c.Read(make([]byte, 16))
				io.WriteString(c, "SSH-2.0-x\r\n")
				c.Close()
			}
		}()
		return ln.Addr().String(), func() string { return "" }
	}
	newSocksFake(t, f)
	return f.Addr, func() string {
		all := []string{}
		for _, target := range f.Targets() {
			all = append(all, "CONNECT "+target)
			break
		}
		for len(seen) > 0 {
			all = append(all, <-seen)
		}
		return strings.Join(all, "\n")
	}
}

func TestWebCheck(t *testing.T) {
	// A proxy of the environment would be another way out.
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "ALL_PROXY"} {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	many := strings.Repeat("x", 2*webMaxHeader)
	for _, c := range []struct {
		name, first, second string
		want                protocol.WebCheck
	}{
		{"a page that does not end", "ok", "HTTP/1.1 404 Not Found\r\nContent-Length: 99999999999\r\n\r\nabc", protocol.WebCheck{Result: "answered", Status: 404}},
		{"a redirect", "ok", "HTTP/1.1 302 x\r\nLocation: http://127.0.0.1:1/\xe2\x80\xae\x80\r\nContent-Length: 0\r\n\r\n", protocol.WebCheck{
			Result: "answered", Status: 302, Redirect: "http://127.0.0.1:1/" + `\` + "u202e" + `\x80`,
		}},
		{"a long redirect", "ok", "HTTP/1.1 301 x\r\nLocation: " + strings.Repeat("я", 5000) + "\r\n\r\n", protocol.WebCheck{
			Result: "answered", Status: 301, Redirect: strings.Repeat("я", webMaxText) + "…",
		}},
		{"refused", "code 5", "", protocol.WebCheck{Result: "refused"}},
		{"no answer", "code 6", "", protocol.WebCheck{Result: "timeout"}},
		{"another reason", "code 4", "", protocol.WebCheck{Result: "failed"}},
		{"an unknown program", "garbage", "", protocol.WebCheck{Result: "no_proxy"}},
		{"something else", "ok", "SSH-2.0-x\r\n\r\n", protocol.WebCheck{Result: "not_http"}},
		{"a device that does not end", "ok", "HTTP/1.1 200 OK\r\nA: " + many + "\r\n\r\n", protocol.WebCheck{Result: "not_http"}},
	} {
		addr, asked := fakeProxy(t, c.first, c.second)
		got := webCheck(t.Context(), addr, protocol.ProxyAuth{}, "pc.example.ts.net", 80)
		if got.Result != protocol.WebAnswered && got.Error == "" {
			t.Errorf("%s: there is no reason", c.name)
		}
		got.Error = ""
		c.want.URL = "http://pc.example.ts.net/"
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
		if c.first == "garbage" {
			continue
		}
		want := "CONNECT pc.example.ts.net:80"
		if c.second != "" && c.first == "ok" {
			want += "\nGET / pc.example.ts.net"
		}
		if all := asked(); all != want { // also: no second request after a redirect
			t.Errorf("%s: asked:\n%s\nwant:\n%s", c.name, all, want)
		}
	}

	// The login goes only to the proxy, and the address is sent as it is.
	f := newSocksFake(t, &socksFake{user: "имя", word: "a:b", serve: func(c net.Conn, in *bufio.Reader) {
		http.ReadRequest(in)
		io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
	}})
	got := webCheck(t.Context(), f.Addr, protocol.ProxyAuth{User: "имя", Password: "a:b"}, "fd7a::1", 80)
	if got.URL != "http://[fd7a::1]/" || got.Status != 200 {
		t.Errorf("with a password: %+v", got)
	}
	if logins, targets := f.Logins(), f.Targets(); len(logins) != 1 || logins[0] != "имя:a:b" || targets[0] != "[fd7a::1]:80" {
		t.Errorf("logins %q, targets %q", logins, targets)
	}
	// A wrong password says so, and asks nothing else.
	wrong := newSocksFake(t, &socksFake{user: "me", word: "secret"})
	got = webCheck(t.Context(), wrong.Addr, protocol.ProxyAuth{User: "me", Password: "nope"}, "a.b", 80)
	if got.Result != protocol.WebNoProxy || !strings.Contains(got.Error, "password") || len(wrong.Targets()) != 0 {
		t.Errorf("a wrong password: %+v, %q", got, wrong.Targets())
	}

	// The time is over while the proxy connects, and while the device thinks.
	for _, first := range []string{"hang", "ok"} {
		addr, _ := fakeProxy(t, first, "")
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		began := time.Now()
		if got := webCheck(ctx, addr, protocol.ProxyAuth{}, "a.b", 80); got.Result != protocol.WebTimeout || time.Since(began) > webTimeout/2 {
			t.Errorf("no answer after %q: %+v after %v", first, got, time.Since(began))
		}
		cancel()
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	if got := webCheck(t.Context(), ln.Addr().String(), protocol.ProxyAuth{}, "a.b", 80); got.Result != protocol.WebNoProxy || got.Error == "" {
		t.Errorf("without a proxy: %+v", got)
	}
}

package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/proxy"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Both proxies reach this computer by the name localhost and by its address.
// They do so only while the tailnet cannot reach them (patch 29), so this also
// fails without the policy of reach.go. With the kill switch on and no way
// through the exit node they still reach this computer by the name localhost. Without Android's fix this
// fails only where the hosts file lacks the name, as on Windows. That no DNS
// question is asked is checked by TestUserDialLocalhost in the core.
func TestLocalhostThroughProxies(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("one", controlURL)
	c.start(a.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	a = c.until("up", a.ID, up)
	t.Run("kill switch off", func(t *testing.T) { wantLocalhost(t, a) })

	missing, on := "nMissing9CNTRL", true
	c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, ExitNode: &missing}, nil)
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &on}, nil)
	a = c.until("the switch is on", a.ID, func(b protocol.Account) bool {
		return up(b) && b.PID != a.PID && b.KillSwitch != nil
	})
	// The control: another name is refused, so the switch really applies.
	if !blocked(t, l, a) {
		t.Fatal("the kill switch has not refused a request")
	}

	t.Run("kill switch on", func(t *testing.T) { wantLocalhost(t, a) })
}

func wantLocalhost(t *testing.T, a protocol.Account) {
	t.Helper()
	dialer, err := proxy.SOCKS5("tcp", a.SocksAddr, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	clients := map[string]*http.Transport{
		"SOCKS5": {DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.(proxy.ContextDialer).DialContext(ctx, network, addr)
		}},
		"HTTP": {Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: a.HTTPAddr})},
	}
	for _, listen := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(listen, func(t *testing.T) {
			ln, err := net.Listen("tcp", listen)
			if err != nil {
				t.Skipf("NOT CHECKED: this computer has no %s: %v", listen, err)
			}
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, "hello from "+listen)
			})}
			go srv.Serve(ln)
			defer srv.Close()
			ip, port, _ := net.SplitHostPort(ln.Addr().String())
			for name, tr := range clients {
				client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
				for _, host := range []string{"localhost", "LOCALHOST", ip} {
					resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/")
					if err != nil {
						t.Errorf("%s, %s: %v", name, host, err)
						continue
					}
					b, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					if resp.StatusCode != 200 || !strings.HasPrefix(string(b), "hello from "+listen) {
						t.Errorf("%s, %s: %s %q", name, host, resp.Status, b)
					}
				}
				tr.CloseIdleConnections()
			}
		})
	}
}

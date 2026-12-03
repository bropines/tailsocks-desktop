package server

import (
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestRouteCheck(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	var c protocol.RouteCheck
	connect(t, root).must(protocol.MethodRouteCheck, empty{}, &c)
	if c.OS == "" || len(c.Verdicts) != 2 || c.Routes == nil || c.Sources == nil || c.DNS.Resolvers == nil || c.Proxy == nil {
		t.Errorf("%+v", c)
	}
	if !strings.HasPrefix(c.Text, "Check routing (") {
		t.Errorf("text %q", c.Text)
	}
}

func TestPeerAddress(t *testing.T) {
	node := func(online bool, ips ...string) protocol.Node { return protocol.Node{Online: online, IPs: ips} }
	snap := protocol.Snapshot{Accounts: []protocol.Account{
		{Peers: []protocol.Node{node(false, "100.64.0.1"), node(true, "fd7a:115c:a1e0::2", "192.168.1.9")}},
		{Peers: []protocol.Node{node(true, "bad", "fd7a:115c:a1e0::3", "100.64.0.9")}},
	}}
	if got := peerAddress(snap); got != "100.64.0.9" {
		t.Errorf("got %q", got)
	}
	if got := peerAddress(protocol.Snapshot{}); got != "" {
		t.Errorf("got %q", got)
	}
}

// The text that is copied hides what the report hides: a public address of a
// DNS server, and the credentials of a proxy.
func TestRouteCheckTextIsHidden(t *testing.T) {
	c := protocol.RouteCheck{
		OS:     "linux",
		DNS:    protocol.RouteDNS{Resolvers: []protocol.RouteResolver{{Address: "203.0.113.77"}, {Address: "192.168.1.1"}}},
		Proxy:  []protocol.RouteProxy{{Source: "env", Kind: "http", Value: "http://user:secret@proxy.example:3128"}},
		Routes: []protocol.RouteHop{{Kind: "default", Dest: "0.0.0.0/0", State: "ok", Interface: "eth0", Gateway: "192.168.1.1"}},
	}
	text := hider(protocol.Snapshot{}).Hide(routeText(c))
	for _, bad := range []string{"203.0.113.77", "secret"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q is in:\n%s", bad, text)
		}
	}
	if !strings.Contains(text, "192.168.1.1") {
		t.Errorf("a private address is gone:\n%s", text)
	}
}

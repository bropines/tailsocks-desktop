package server

import (
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestReportSystemHasNothingPrivate(t *testing.T) {
	text := strings.Join(reportSystem(protocol.SystemNetwork{
		Routes: []protocol.SystemRoute{
			{Family: "ipv4", State: protocol.RouteTunnel, Interfaces: []string{"secret-vpn"}},
			{Family: "ipv6", State: protocol.RouteUnknown, Problem: "a secret reason"},
		},
		DNS: []protocol.SystemDNS{
			{Source: "secret-vpn", Servers: []string{"127.0.0.53", "10.0.0.77"}},
			{Source: "other", Servers: []string{"198.51.100.77", "fe80::77%secret", "2001:db8::77"}},
		},
		DNSFrom: protocol.DNSFromAdapters, DNSProblem: "a secret reason",
	}), "\n")
	want := "Way to the internet, ipv4: tunnel\nWay to the internet, ipv6: unknown\n" +
		"DNS of the system (adapters): 1 on this computer, 2 in private networks, 2 others, all could be read: no"
	if text != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}
}

func TestSystemNetwork(t *testing.T) {
	root := tempRoot(t)
	start(t, root)
	var n protocol.SystemNetwork
	connect(t, root).must(protocol.MethodSystemNetwork, empty{}, &n)
	if len(n.Routes) != 2 || n.DNS == nil || n.DNSFrom == "" {
		t.Errorf("%+v", n)
	}
}

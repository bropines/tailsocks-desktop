package supervisor

import (
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

func TestAllowEnv(t *testing.T) {
	for _, tt := range []struct {
		o    account.Options
		want []string
		fail bool
	}{
		{account.Options{KillSwitch: true}, nil, false},
		{account.Options{KillSwitchAllow: "10.0.0.0/8"}, nil, false}, // nothing without the switch
		{account.Options{KillSwitch: true, KillSwitchAllow: "10.0.0.0/8"}, []string{"TS_EXIT_GUARD_ALLOW=10.0.0.0/8"}, false},
		{account.Options{KillSwitch: true, KillSwitchAllow: "10.0.0.0/8,x"}, nil, true},
		{account.Options{KillSwitch: true, KillSwitchAllow: "::/0"}, nil, true},
	} {
		got, err := allowEnv(tt.o)
		if !slices.Equal(got, tt.want) || (err != nil) != tt.fail {
			t.Errorf("%+v: %q, %v", tt.o, got, err)
		}
	}
}

func TestNetworks(t *testing.T) {
	device := func(name, ip string, routes ...string) *ipnstate.PeerStatus {
		list := []netip.Prefix{netip.MustParsePrefix(ip + "/32")}
		for _, r := range routes {
			list = append(list, netip.MustParsePrefix(r))
		}
		allowed := views.SliceOf(list)
		return &ipnstate.PeerStatus{DNSName: name + ".", TailscaleIPs: []netip.Addr{netip.MustParseAddr(ip)}, AllowedIPs: &allowed}
	}
	st := &ipnstate.Status{
		Self: device("self.example", "100.64.0.1"),
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): device("a.example", "100.90.0.1", "0.0.0.0/0", "::/0"),
			key.NewNode().Public(): device("b.example", "100.90.0.2", "10.8.4.0/24", "100.90.0.99/32"),
		},
	}
	found := []doctor.Network{
		{Prefix: netip.MustParsePrefix("100.90.0.0/16"), Interface: "wt0", Program: "NetBird"},
		{Prefix: netip.MustParsePrefix("10.8.0.0/16"), Interface: "wg0"},
	}
	o := account.Options{KillSwitchAllow: "100.90.0.0/16,8.8.8.0/24", DNSServers: "100.90.0.53,1.1.1.1"}

	netbird := protocol.Network{
		Network: "100.90.0.0/16", Interface: "wt0", Program: "NetBird",
		Tailnet: []string{"100.90.0.99/32", "a.example", "b.example"}, DNS: []string{"100.90.0.53"},
	}
	wg := protocol.Network{Network: "10.8.0.0/16", Interface: "wg0", Tailnet: []string{"10.8.4.0/24"}}
	public := protocol.Network{Network: "8.8.8.0/24", Public: true}
	want := protocol.Networks{
		Found: []protocol.Network{netbird, wg}, FoundError: "a reason", Allowed: []protocol.Network{netbird, public},
	}
	if got := networks(o, found, errors.New("a reason"), st, true); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	// Subnet routes that are not accepted do not count. The default DNS servers do.
	o.DNSServers = ""
	got := networks(o, found, nil, st, false)
	if len(got.Found[1].Tailnet) != 0 || len(got.Found[0].Tailnet) != 3 || !slices.Equal(got.Allowed[1].DNS, []string{"8.8.8.8"}) {
		t.Errorf("without accepted routes, and with the default DNS servers: %+v", got)
	}

	// Unknown is not "none", and nothing is null in JSON.
	got = networks(account.Options{}, nil, nil, nil, true)
	if !got.TailnetUnknown || got.Found == nil || got.Allowed == nil {
		t.Errorf("without a status: %+v", got)
	}
}

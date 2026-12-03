package admin

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const networkPath = "GET /api/v2/device/n292kg92CNTRL"

func (c *console) network() (protocol.AdminDeviceNetwork, error) {
	return c.DeviceNetwork(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "n292kg92CNTRL"})
}

// The recording has a latency and an endpoint, but nothing about UDP, IPv6,
// port mapping, the NAT or incoming connections.
func TestWhatADeviceDidNotReportIsMissing(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(networkPath, recorded(t, "tailscale/device_all_fields"))
	got, err := c.network()
	if err != nil {
		t.Fatal(err)
	}
	sixty := 60
	same(t, "the network", got, protocol.AdminDeviceNetwork{
		At: c.clock.Unix(), Reported: true, Relay: "Dallas", Milliseconds: &sixty, Fastest: true,
		Endpoints: []string{"199.9.14.201:59128"},
	})
	same(t, "requests", c.api.paths(), []string{networkPath + "?fields=all"})
}

func TestTheNetworkOfADevice(t *testing.T) {
	endpoints := strings.Repeat(`"192.0.2.1:1",`, maxEndpoints+2) + `"[2001:db8::1]:2"`
	for name, test := range map[string]struct{ answer, want string }{
		"nothing":         {``, `{}`},
		"null":            {`,"clientConnectivity":null`, `{}`},
		"an empty report": {`,"clientConnectivity":{}`, `{"reported":true}`},
		"no and yes": {
			`,"blocksIncomingConnections":false,"clientConnectivity":{"mappingVariesByDestIP":false,
			"clientSupports":{"udp":false,"ipv6":true,"upnp":null,"pmp":false}}`,
			`{"reported":true,"udp":false,"ipv6":true,"pmp":false,"varies":false,"blocks":false}`,
		},
		"the home region, not the fastest one": {
			`,"clientConnectivity":{"latency":{"a":{"latencyMs":1},"b":{"preferred":true,"latencyMs":20.6},"c":{"latencyMs":0}}}`,
			`{"reported":true,"relay":"b","milliseconds":21}`,
		},
		"a home region without a latency": {
			`,"clientConnectivity":{"latency":{"a":{"latencyMs":1},"b":{"preferred":true}}}`,
			`{"reported":true,"relay":"b"}`,
		},
		"a region without anything": {`,"clientConnectivity":{"latency":{"a":{}}}`, `{"reported":true}`},
		// Each one costs only itself.
		"other shapes": {
			`,"blocksIncomingConnections":"no","clientConnectivity":{"endpoints":"x","mappingVariesByDestIP":1,
			"latency":{"a":{"latencyMs":"fast"},"b":{"latencyMs":-1},"c":{"latencyMs":5}},"clientSupports":{"udp":"yes","pcp":true}}`,
			`{"reported":true,"unread":true,"relay":"c","milliseconds":5,"fastest":true,"pcp":true}`,
		},
		"the whole report": {`,"clientConnectivity":[]`, `{"unread":true}`},
		"no endpoint":      {`,"clientConnectivity":{"endpoints":["a\u001b","192.0.2.1:1"]}`, `{"reported":true,"unread":true,"endpoints":["192.0.2.1:1"]}`},
		"many endpoints": {
			`,"clientConnectivity":{"endpoints":[` + endpoints + `]}`,
			`{"reported":true,"endpoints":[` + strings.TrimSuffix(strings.Repeat(`"192.0.2.1:1",`, maxEndpoints), ",") + `],"endpoints_more":3}`,
		},
	} {
		answer, err := decode[tsNetworkAnswer](&response{body: []byte(`{"nodeId":"nA"` + test.answer + `}`)}, "x")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := strings.Replace(text(t, answer.view()), `"at":0,`, "", 1)
		if got = strings.Replace(got, `"at":0`, "", 1); got != test.want {
			t.Errorf("%s:\ngot  %s\nwant %s", name, got, test.want)
		}
	}
}

func TestTheNetworkIsOnlyThatOfTheDevice(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	// Without all fields there is no report, and that is no error.
	c.api.on(networkPath+"?fields=all", answer{status: 404})
	c.api.ok(networkPath, `{"nodeId":"n292kg92CNTRL"}`)
	got, err := c.network()
	if err != nil || got.Reported || got.Unread {
		t.Errorf("%+v, %v", got, err)
	}
	same(t, "requests", c.api.paths(), []string{networkPath + "?fields=all", networkPath})
	c.api.ok(networkPath+"?fields=all", `{"nodeId":"nOTHER","clientConnectivity":{"clientSupports":{"udp":true}}}`)
	got, err = c.network()
	wantCode(t, err, protocol.CodeAdminUnclear)
	if got.UDP != nil {
		t.Errorf("another device's: %+v", got)
	}
	c.api.paths()
	_, err = c.DeviceNetwork(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "../users"})
	if err == nil || len(c.api.paths()) != 0 {
		t.Errorf("this is no ID: %v", err)
	}

	h := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
	h.api.ok("GET /version", recorded(t, "v029/version"))
	_, err = h.DeviceNetwork(context.Background(), protocol.AdminOneParams{Profile: h.id, ID: "1"})
	wantCode(t, err, protocol.CodeAdminUnsupported)
	for _, path := range h.api.paths() {
		if strings.Contains(path, "/device/") {
			t.Error(fmt.Sprintf("Headscale was asked: %s", path))
		}
	}
}

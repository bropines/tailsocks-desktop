package admin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The cases are those of Android's Ipv4RulesTest (DeviceQueryTest.kt, c2224f4b).
func TestWhichIPv4AddressesADeviceCanHave(t *testing.T) {
	for ip, ok := range map[string]bool{
		"100.80.0.1": true, " 100.127.255.254 ": true, "100.64.0.1": true,
		"100.80.0": false, "100.80.0.256": false, "100.080.0.1": false, "": false, "fd7a::1": false, "::ffff:100.80.0.1": false,
		"10.0.0.1": false, "100.63.255.255": false, "100.128.0.0": false,
		"100.64.0.0": false, "100.127.255.255": false, "100.100.100.100": false, "100.115.92.5": false, "100.115.93.5": false,
		"100.115.94.1": true,
	} {
		p := protocol.AdminChangeParams{Value: ip}
		if err := checkIPv4(&p); (err == nil) != ok {
			t.Errorf("%q: %v", ip, err)
		}
	}
}

func TestIPv4AndNameOfADevice(t *testing.T) {
	const one = `{"nodeId":"nA","name":"nas.x.ts.net","addresses":["100.80.0.1","fd7a::1"]}`
	c := tailnetConsole(t)
	c.host.set(protocol.Account{ID: "a1", Name: "Home", Self: &protocol.Node{ID: "nA"}, Prefs: &protocol.Prefs{}})
	c.api.ok("GET /api/v2/device/nA", one)
	c.api.ok("GET /api/v2/device/nX", `{"nodeId":"nX","name":"x","isExternal":true}`)
	c.api.ok(devicesAll, `{"devices":[`+one+`,{"nodeId":"nB","name":"pc.x.ts.net","addresses":["100.80.0.2"]}]}`)
	ipv4 := func(device, ip string) protocol.AdminChangeParams {
		return protocol.AdminChangeParams{Profile: c.id, Action: protocol.AdminDeviceIPv4, Targets: []string{device}, Value: ip}
	}
	if p := c.preview(ipv4("nA", "100.80.0.1")); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipUnchanged {
		t.Errorf("%+v", p)
	}
	if p := c.preview(ipv4("nX", "100.80.0.9")); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipExternal {
		t.Errorf("%+v", p)
	}
	if _, err := c.Preview(context.Background(), ipv4("nA", "100.80.0.2")); err == nil || !strings.Contains(err.Error(), "pc.x.ts.net") {
		t.Errorf("another device has it: %v", err)
	}
	preview := c.preview(ipv4("nA", "100.80.0.3"))
	same(t, "question", []any{preview.Targets[0].Before, preview.Targets[0].After, codes(preview.Targets[0])},
		[]any{[]string{"100.80.0.1"}, []string{"100.80.0.3"}, []string{"this_device Home"}})
	c.api.on("GET /api/v2/device/nA", fine(one), fine(strings.Replace(one, "100.80.0.1", "100.80.0.3", 1)))
	c.api.ok("POST /api/v2/device/nA/ip", "{}")
	c.api.paths()
	if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminDone || !r.Checked {
		t.Errorf("%+v", r)
	}
	if a := c.sent(); a.body != `{"ipv4":"100.80.0.3"}` {
		t.Errorf("%+v", a)
	}

	c.api.ok("POST /api/v2/device/nA/name", "{}")
	preview = c.preview(protocol.AdminChangeParams{Action: protocol.AdminDeviceResetName, Targets: []string{"nA"}})
	c.api.paths()
	if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminDone || r.Checked {
		t.Errorf("only the server knows the name: %+v", r)
	}
	if a := c.sent(); a.body != `{"name":""}` {
		t.Errorf("%+v", a)
	}

	c = newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	for _, p := range []protocol.AdminChangeParams{ipv4("1", "100.80.0.1"), {Action: protocol.AdminDeviceResetName, Targets: []string{"1"}}} {
		p.Profile = c.id
		_, err := c.Preview(context.Background(), p)
		wantCode(t, err, protocol.CodeAdminUnsupported)
	}
	if paths := c.api.paths(); slices.ContainsFunc(paths, func(p string) bool { return !strings.HasPrefix(p, "GET ") }) {
		t.Errorf("%v", paths)
	}
}

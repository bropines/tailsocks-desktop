package admin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	dnsPath      = "/api/v2/tailnet/-/dns/configuration"
	settingsAt   = "/api/v2/tailnet/-/settings"
	webhooksAt   = "/api/v2/tailnet/-/webhooks"
	dnsExample   = `{"nameservers":[{"address":"1.1.1.1","useWithExitNode":true,"new":5},{"address":"2606:4700:4700::1111"}],"splitDNS":{"corp.example":[{"address":"10.0.0.53"}]},"searchPaths":["corp.example"],"preferences":{"overrideLocalDNS":true,"magicDNS":true,"later":1},"future":{"a":[1]}}`
	webhookURL   = "https://hooks.example.com/services/T0SECRET/B0SECRET?token=verysecret"
	webhooksList = `{"webhooks":[{"endpointId":"12345","endpointUrl":"` + webhookURL + `","providerType":"slack","creatorLoginName":"a@example.com","created":"2026-01-01T00:00:00Z","subscriptions":["userNeedsApproval","nodeCreated","aNewEvent"],"secret":"tskey-webhook-old"}]}`
)

func tailnetConsole(t *testing.T) *console {
	return newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
}

func (c *console) params() protocol.AdminListParams {
	return protocol.AdminListParams{Profile: c.id, Refresh: true}
}

func TestResolversAndDomains(t *testing.T) {
	for in, want := range map[string]string{
		" 1.1.1.1 ": "1.1.1.1", "[2606:4700:4700::1111]": "2606:4700:4700::1111", "fd7a:115c:a1e0::53": "fd7a:115c:a1e0::53",
		"https://dns.nextdns.io/abc123": "https://dns.nextdns.io/abc123",
		"dns.google":                    "", "": "", "http://dns.example/q": "", "https://user:pw@dns.example/q": "",
		"fe80::1%en0": "", "01.1.1.1": "", "256.1.1.1": "", "https://dns.example/a b": "",
	} {
		if got, err := checkResolver(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for in, want := range map[string]string{
		" Corp.Example.com. ": "corp.example.com", "lan": "lan", "xn--80ak6aa92e.com": "xn--80ak6aa92e.com",
		"-bad.example": "", "bad-.example": "", "a..b": "", "with space.com": "", "under_score.com": "", "": "",
		strings.Repeat("a", 64) + ".com": "",
	} {
		if got, err := checkDomain(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
}

func TestDNSIsReadOrNotKnown(t *testing.T) {
	c := tailnetConsole(t)
	c.api.ok("GET "+dnsPath, dnsExample)
	got, err := c.DNS(context.Background(), c.params())
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the DNS", got.DNS, json.RawMessage(`{"servers":[{"address":"1.1.1.1","exit_node":true},{"address":"2606:4700:4700::1111"}],"split":[{"domain":"corp.example","servers":[{"address":"10.0.0.53"}]}],"search":["corp.example"],"magic":true,"override":true}`))
	c.api.ok("GET "+dnsPath, `{"nameservers":null}`)
	if got, err = c.DNS(context.Background(), c.params()); err != nil || got.DNS.Magic != nil || got.DNS.Override != nil {
		t.Errorf("%+v, %v", got, err)
	}
	for _, body := range []string{
		`[]`, `null`, `{}`, `{"nameservers":["1.1.1.1"]}`, `{"nameservers":[{"address":5}]}`, `{"splitDNS":{"a":"b"}}`,
		`{"preferences":{"magicDNS":"yes"}}`, `{"searchPaths":["a\u0007"]}`,
	} {
		c.api.ok("GET "+dnsPath, body)
		_, err := c.DNS(context.Background(), c.params())
		wantCode(t, err, protocol.CodeAdminUnclear)
	}
}

// Each change keeps all other parts, also those that we do not know.
func TestDNSChangeKeepsTheRest(t *testing.T) {
	no := false
	target := []string{protocol.AdminTailnet}
	for _, test := range []struct {
		change      protocol.AdminChangeParams
		part, after string
	}{
		{
			protocol.AdminChangeParams{Action: protocol.AdminDNSServers, Targets: target, Resolvers: []protocol.AdminResolver{
				{Address: "1.1.1.1"}, {Address: "9.9.9.9", ExitNode: &no},
			}},
			"nameservers", `[{"address":"1.1.1.1","new":5,"useWithExitNode":true},{"address":"9.9.9.9","useWithExitNode":false}]`,
		},
		{
			protocol.AdminChangeParams{
				Action: protocol.AdminDNSSplit, Targets: []string{"lab.example"}, Resolvers: []protocol.AdminResolver{{Address: "10.1.0.53"}},
			},
			"splitDNS", `{"corp.example":[{"address":"10.0.0.53"}],"lab.example":[{"address":"10.1.0.53"}]}`,
		},
		{protocol.AdminChangeParams{Action: protocol.AdminDNSSplit, Targets: []string{"corp.example"}}, "splitDNS", `{}`},
		{
			protocol.AdminChangeParams{Action: protocol.AdminDNSSearch, Targets: target, Values: []string{"Lab.Example."}},
			"searchPaths", `["lab.example"]`,
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminDNSMagic, Targets: target, Value: "false"},
			"preferences", `{"later":1,"magicDNS":false,"overrideLocalDNS":true}`,
		},
	} {
		c := tailnetConsole(t)
		c.api.ok("GET "+dnsPath, dnsExample)
		preview := c.preview(test.change)
		var want, sent map[string]any
		if json.Unmarshal([]byte(dnsExample), &want) != nil {
			t.Fatal("the example")
		}
		var part any
		if err := json.Unmarshal([]byte(test.after), &part); err != nil {
			t.Fatal(err)
		}
		want[test.part] = part
		c.api.on("POST "+dnsPath, answer{status: 200, body: "{}"})
		// Preview, before the change, right before it is sent, and after it.
		c.api.on("GET "+dnsPath, answer{status: 200, body: dnsExample}, answer{status: 200, body: dnsExample}, answer{status: 200, body: text(t, want)})
		c.api.paths()
		done := c.apply(preview.Plan).Results[0]
		if done.Result != protocol.AdminDone || !done.Checked {
			t.Errorf("%s: %+v", test.change.Action, done)
		}
		c.api.mu.Lock()
		for _, a := range c.api.asked {
			if a.method == "POST" {
				if err := json.Unmarshal([]byte(a.body), &sent); err != nil {
					t.Error(err)
				}
			}
		}
		c.api.mu.Unlock()
		same(t, test.change.Action, sent, want)
		same(t, "requests", c.api.paths(), []string{"GET " + dnsPath, "GET " + dnsPath, "POST " + dnsPath, "GET " + dnsPath})
	}
}

func TestDNSThatHasJustChangedIsNotSent(t *testing.T) {
	other := strings.Replace(dnsExample, `"searchPaths":["corp.example"]`, `"searchPaths":["new.example"]`, 1)
	change := protocol.AdminChangeParams{
		Action: protocol.AdminDNSSearch, Targets: []string{protocol.AdminTailnet}, Values: []string{"lab.example"},
	}
	for n := range 2 { // before the journal, and after it
		c := tailnetConsole(t)
		c.api.ok("GET "+dnsPath, dnsExample)
		preview := c.preview(change)
		answers := slices.Repeat([]answer{{status: 200, body: dnsExample}}, n)
		c.api.on("GET "+dnsPath, append(answers, answer{status: 200, body: other})...)
		c.api.paths()
		done := c.apply(preview.Plan).Results[0]
		if done.Code != protocol.CodeAdminChanged || done.Result == protocol.AdminDone || done.Result == protocol.AdminUnknown {
			t.Errorf("%d: %+v", n, done)
		}
		if slices.Contains(c.api.paths(), "POST "+dnsPath) {
			t.Errorf("%d: it was sent", n)
		}
	}
}

func TestDNSWarnings(t *testing.T) {
	plan := func(body, action, value string, resolvers ...protocol.AdminResolver) []string {
		t.Helper()
		d, err := parseDNS([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		planned, _, err := planDNS(d, protocol.AdminChangeParams{
			Action: action, Targets: []string{protocol.AdminTailnet}, Value: value, Resolvers: resolvers,
		})
		if err != nil {
			t.Fatal(err)
		}
		return codes(planned)
	}
	server := `"nameservers":[{"address":"1.1.1.1"}]`
	servers, magic, override := protocol.AdminDNSServers, protocol.AdminDNSMagic, protocol.AdminDNSOverride
	same(t, "no servers", plan(`{`+server+`,"preferences":{"magicDNS":true,"overrideLocalDNS":false}}`, servers, ""), []string{"dns_none"})
	same(t, "not known", plan(`{`+server+`}`, servers, ""), []string{"dns_none"})
	if got := plan(`{`+server+`,"preferences":{"magicDNS":false,"overrideLocalDNS":false}}`, servers, ""); len(got) != 0 {
		t.Errorf("both are off: %v", got)
	}
	same(t, "MagicDNS off", plan(`{`+server+`}`, magic, "false"), []string{"magic_off"})
	same(t, "MagicDNS on", plan(`{"nameservers":[]}`, magic, "true"), []string{"magic_needs"})
	same(t, "override", plan(`{"nameservers":[]}`, override, "true"), []string{"dns_none"})

	d, err := parseDNS([]byte(`{` + server + `}`))
	if err != nil {
		t.Fatal(err)
	}
	planned, _, err := planDNS(d, protocol.AdminChangeParams{Action: magic, Targets: []string{protocol.AdminTailnet}, Value: "false"})
	if err != nil || planned.Skip != "" || planned.Before[0] != unknownValue {
		t.Errorf("unknown is not off: %+v, %v", planned, err)
	}
}

func TestSettings(t *testing.T) {
	c := tailnetConsole(t)
	c.api.ok("GET "+settingsAt, `{"devicesApprovalOn":true,"devicesKeyDurationDays":180,"usersApprovalOn":"maybe","routeSelection":"regional-routing","postureIdentityCollectionOn":null,"aclsExternalLink":"","aNewOne":true}`)
	got, err := c.Settings(context.Background(), c.params())
	if err != nil || got.List.Unread != 1 {
		t.Errorf("%+v, %v", got, err)
	}
	same(t, "settings", got.Settings, json.RawMessage(`[{"name":"devicesApprovalOn","value":"true"},{"name":"devicesKeyDurationDays","value":"180"},{"name":"routeSelection","value":"regional-routing"},{"name":"aclsExternalLink","value":""}]`))

	for _, test := range []struct{ name, before, after, want string }{
		{"devicesApprovalOn", "true", "false", "opens"},
		{"devicesApprovalOn", unknownValue, "false", "opens"},
		{"devicesApprovalOn", "false", "true", ""},
		{settingKeyDays, "30", "90", "opens"},
		{settingKeyDays, unknownValue, "1", "opens"},
		{settingKeyDays, "90", "30", ""},
		{settingOtherTailnets, "none", "admin", "opens"},
		{settingOtherTailnets, unknownValue, "member", "opens"},
		{settingOtherTailnets, "a-new-role", "admin", "opens"},
		{settingOtherTailnets, "member", "none", ""},
		{"networkFlowLoggingOn", unknownValue, "true", "collects"},
		{"postureIdentityCollectionOn", "true", "false", ""},
		{"httpsEnabled", "false", "true", "public"},
		{settingPolicyOutside, "true", "false", "policy_owner"},
		{"routeSelection", "regional-routing", "active-passive-failover", ""},
	} {
		got := strings.Join(codes(planSetting(findSetting(test.name), test.before, test.after)), " ")
		if got != test.want {
			t.Errorf("%+v: %s", test, got)
		}
	}
	for name, bodies := range map[string][2]string{
		"devicesApprovalOn": {"false", `{"devicesApprovalOn":false}`},
		settingKeyDays:      {"30", `{"devicesKeyDurationDays":30}`},
		settingPolicyLink:   {"https://example.com/policy", `{"aclsExternalLink":"https://example.com/policy"}`},
	} {
		c.api.ok("PATCH "+settingsAt, "{}")
		preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminSettingSet, Targets: []string{name}, Value: bodies[0]})
		// The server accepts it, but still shows the old value.
		if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminUnknown || r.Code != protocol.CodeAdminConflict {
			t.Errorf("%s: %+v", name, r)
		}
		c.api.mu.Lock()
		n := slices.IndexFunc(c.api.asked, func(a asked) bool { return a.method == "PATCH" })
		if n < 0 || c.api.asked[n].body != bodies[1] {
			t.Errorf("%s: %+v", name, c.api.asked)
		}
		c.api.asked = nil
		c.api.mu.Unlock()
	}
	for name, value := range map[string]string{
		"regionalRoutingOn": "true", "devicesApprovalOn": "yes", settingKeyDays: "181", settingOtherTailnets: "owner",
		settingPolicyLink: "http://example.com",
	} {
		_, err := c.Preview(context.Background(), protocol.AdminChangeParams{
			Profile: c.id, Action: protocol.AdminSettingSet, Targets: []string{name}, Value: value,
		})
		if err == nil {
			t.Errorf("%s: %s is fine", name, value)
		}
	}
}

func TestWebhookAddresses(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://hooks.example.com/tailscale": true, "https://hooks.example.com:443/x?token=1": true,
		"https://hooks.example.com:80/x": true, " ": false, "http://hooks.example.com/x": false,
		"https://hooks.example.com:8443/x": false, "https://user:pw@hooks.example.com/x": false,
		"hooks.example.com": false, "https://localhost/x": false, "https://hooks example.com": false,
	} {
		err := checkWebhook(&protocol.AdminChangeParams{Value: address, Values: []string{"nodeCreated"}})
		if (err == nil) != ok || err != nil && strings.TrimSpace(address) != "" && strings.Contains(err.Error(), address) {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, p := range []protocol.AdminChangeParams{
		{Value: webhookURL}, {Value: webhookURL, Values: []string{"a b"}}, {Value: webhookURL, Values: []string{"a"}, Provider: "irc"},
	} {
		if checkWebhook(&p) == nil {
			t.Errorf("%+v", p)
		}
	}
}

// The secret is in one answer. The address is in no answer, error or file.
func TestWebhookSecretsAndAddressesStay(t *testing.T) {
	c := tailnetConsole(t)
	const secret = "tskey-webhook-examplesecretexample"
	var seen []string
	see := func(v any) { seen = append(seen, text(t, v)) }
	c.api.ok("GET "+webhooksAt, webhooksList)
	list, err := c.Webhooks(context.Background(), c.params())
	if err != nil {
		t.Fatal(err)
	}
	see(list)
	same(t, "webhooks", list.Webhooks, json.RawMessage(`[{"id":"12345","host":"hooks.example.com","provider":"slack","creator":"a@example.com","created":1767225600,"events":["aNewEvent","nodeCreated","userNeedsApproval"]}]`))

	create := protocol.AdminChangeParams{Action: protocol.AdminWebhookCreate, Value: webhookURL, Provider: "slack", Values: []string{"nodeCreated"}}
	rotate := protocol.AdminChangeParams{Action: protocol.AdminWebhookRotate, Targets: []string{"12345"}}
	for path, change := range map[string]protocol.AdminChangeParams{
		"POST " + webhooksAt: create, "POST /api/v2/webhooks/12345/rotate": rotate,
	} {
		c.api.ok(path, `{"endpointUrl":"`+webhookURL+`","secret":"`+secret+`"}`)
		preview := c.preview(change)
		see(preview)
		done := c.apply(preview.Plan)
		if done.Secret != secret || done.Results[0].Result != protocol.AdminDone {
			t.Errorf("%s: %+v", change.Action, done)
		}
		see(done.Results)
		for _, body := range []string{"", `{"secret":""}`} {
			c.api.ok(path, body)
			done := c.apply(c.preview(change).Plan)
			if r := done.Results[0]; r.Result != protocol.AdminUnknown || done.Secret != "" {
				t.Errorf("%s: %q: %+v", change.Action, body, done)
			}
		}
	}

	long := strings.Repeat("x", 280)
	for _, words := range []string{
		webhookURL, long + webhookURL, "no service at /services/T0SECRET/B0SECRET", "bad token verysecret", "bad channel T0SECRET",
	} {
		c.api.on("POST "+webhooksAt, answer{status: 400, body: text(t, map[string]string{"message": words})})
		done := c.apply(c.preview(create).Plan)
		if r := done.Results[0]; r.Result != protocol.AdminFailed || !strings.Contains(r.Error, "the server answered 400") {
			t.Errorf("%+v", r)
		}
		see(done)
	}
	see(c.Journal())
	b, err := os.ReadFile(filepath.Join(c.dir, "journal.jsonl"))
	if err != nil || !strings.Contains(string(b), "hooks.example.com") {
		t.Errorf("the journal: %v", err)
	}
	for _, s := range append(seen, string(b)) {
		for _, part := range []string{"T0SECRET", "verysecret", "/services", "examplesecret", "tskey-webhook"} {
			if strings.Contains(s, part) {
				t.Errorf("%s is in %s", part, s)
			}
		}
	}
}

func TestChangesOfWebhooks(t *testing.T) {
	c := tailnetConsole(t)
	c.api.ok("GET "+webhooksAt, webhooksList)
	events := protocol.AdminChangeParams{Action: protocol.AdminWebhookEvents, Targets: []string{"12345"}, Values: []string{"userNeedsApproval", "aNewEvent", "nodeCreated"}}
	if p := c.preview(events); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipUnchanged {
		t.Errorf("another order is no change: %+v", p)
	}
	c.api.ok("POST /api/v2/webhooks/12345/test", "")
	if r := c.change(protocol.AdminChangeParams{Action: protocol.AdminWebhookTest, Targets: []string{"12345"}}); r.Result != protocol.AdminDone || r.Checked {
		t.Errorf("%+v", r)
	}
	// An entry that could not be read may be the one that was deleted.
	c.api.ok("DELETE /api/v2/webhooks/12345", "")
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminWebhookDelete, Targets: []string{"12345"}})
	c.api.on("GET "+webhooksAt, answer{status: 200, body: webhooksList}, answer{status: 200, body: `{"webhooks":[5]}`})
	if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminDone || r.Checked {
		t.Errorf("%+v", r)
	}
}

func TestWhatHeadscaleHasOfATailnet(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	for what, get := range map[string]func() error{
		"DNS":      func() error { _, err := c.DNS(context.Background(), c.params()); return err },
		"webhooks": func() error { _, err := c.Webhooks(context.Background(), c.params()); return err },
		"settings": func() error { _, err := c.Settings(context.Background(), c.params()); return err },
	} {
		if err := get(); codeOf(err) != protocol.CodeAdminUnsupported {
			t.Errorf("%s: %v", what, err)
		}
	}
	same(t, "requests", c.api.paths(), []string{"GET /version"})

	c = newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	c.api.ok("GET /version", `{"version":"v0.30.0"}`)
	c.api.ok("GET /api/v2/tailnet/-/devices", `{"devices":[]}`)
	// As recorded by Android from Headscale's main branch.
	c.api.ok("GET "+settingsAt, `{"aclsExternallyManagedOn":false,"aclsExternalLink":"","devicesApprovalOn":false,"devicesAutoUpdatesOn":false,"devicesKeyDurationDays":0,"usersApprovalOn":false,"usersRoleAllowedToJoinExternalTailnets":"none","networkFlowLoggingOn":false,"regionalRoutingOn":false,"postureIdentityCollectionOn":false,"httpsEnabled":false}`)
	got, err := c.Settings(context.Background(), c.params())
	if err != nil || slices.Contains(got.List.Actions, protocol.AdminSettingSet) {
		t.Errorf("%+v, %v", got, err)
	}
	same(t, "settings", got.Settings, json.RawMessage(`[{"name":"aclsExternallyManagedOn","value":"false"}]`))
	_, err = c.Preview(context.Background(), protocol.AdminChangeParams{
		Profile: c.id, Action: protocol.AdminSettingSet, Targets: []string{settingPolicyOutside}, Value: "true",
	})
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

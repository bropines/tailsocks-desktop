package admin

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	servicesAt  = "/api/v2/tailnet/-/services"
	webService  = `{"name":"svc:web","displayName":"Web","addrs":["100.100.100.1","fd7a:115c:a1e0::1"],"comment":"old","annotations":{"a":"b"},"ports":["tcp:443"],"tags":["tag:web"],"future":[1]}`
	servicesAll = `{"vipServices":[` + webService + `]}`
	webHosts    = `{"hosts":[{"stableNodeID":"nA","approvalLevel":"approved:auto","configured":"ready"},{"stableNodeID":"nB","approvalLevel":"not-approved","configured":true},{"stableNodeID":"nC","approvalLevel":"a-new-one"}]}`
)

func servicesConsole(t *testing.T) *console {
	c := tailnetConsole(t)
	c.api.ok("GET "+servicesAt, servicesAll)
	c.api.ok("GET "+servicesAt+"/svc:web", webService)
	c.api.ok("GET "+servicesAt+"/svc:web/devices", webHosts)
	return c
}

// sent is the only request that changes something. It must have been sent
// once.
func (c *console) sent() asked {
	c.t.Helper()
	c.api.mu.Lock()
	defer c.api.mu.Unlock()
	all := slices.DeleteFunc(slices.Clone(c.api.asked), func(a asked) bool { return a.method == "GET" })
	c.api.asked = nil
	if len(all) != 1 {
		c.t.Fatalf("not one change: %+v", all)
	}
	return all[0]
}

func fine(body string) answer { return answer{status: 200, body: body} }

// The cases are those of Android's ServiceFormTest.kt (c2224f4b).
func TestWhatAServiceCanBe(t *testing.T) {
	for in, want := range map[string]string{
		"web": "svc:web", " SVC:Web ": "svc:web", "a-b-1": "svc:a-b-1", "svc:": "", "-web": "", "web-": "", "we b": "", "a/b": "",
	} {
		p := protocol.AdminChangeParams{Value: in}
		if err := checkServiceName(&p); (err == nil) != (want != "") || err == nil && p.Value != want {
			t.Errorf("%q: %q, %v", in, p.Value, err)
		}
	}
	for in, want := range map[string]string{
		"443,tcp:80, TCP:8000-8010 ,443,": "tcp:443 tcp:80 tcp:8000-8010", "tcp:1-65535,do-not-validate": "tcp:1-65535 do-not-validate",
		"": "", "udp:53": "", "tcp:70000": "", "tcp:90-80": "", "0": "", "443x": "",
	} {
		got, err := parsePorts(strings.Split(in, ","))
		if strings.Join(got, " ") != want || (err == nil) != (want != "") {
			t.Errorf("%q: %v, %v", in, got, err)
		}
	}
	port := []string{"1"}
	for n, s := range []*protocol.AdminServiceParams{
		nil, {Ports: port, IP: "100.100.300.1"}, {Ports: port, IP: "fd7a::1"}, {Ports: port, Display: strings.Repeat("x", 65)},
		{Ports: port, Comment: "a\nb"}, {Ports: port, Tags: []string{"a b"}},
	} {
		p := protocol.AdminChangeParams{Action: protocol.AdminServiceCreate, Value: "web", Service: s}
		if checkNewService(&p) == nil {
			t.Errorf("%d is fine", n)
		}
	}
	p := protocol.AdminChangeParams{Action: protocol.AdminServiceEdit, Service: &protocol.AdminServiceParams{Ports: port, IP: "100.100.1.1"}}
	if checkService(&p) == nil {
		t.Error("an edit can change the address")
	}
}

func TestServices(t *testing.T) {
	want := json.RawMessage(`[{"name":"svc:web","display":"Web","comment":"old","ips":["100.100.100.1","fd7a:115c:a1e0::1"],"ports":["tcp:443"],"tags":["tag:web"]}]`)
	c := servicesConsole(t)
	got, err := c.Services(context.Background(), c.params())
	if err != nil {
		t.Fatal(err)
	}
	same(t, "services", got.Services, want)

	// Some tailnets only have the older paths, also for the changes.
	const old = "/api/v2/tailnet/-/vip-services"
	c = tailnetConsole(t)
	c.api.ok("GET "+old, servicesAll)
	c.api.ok("GET "+old+"/svc:web", webService)
	if got, err = c.Services(context.Background(), c.params()); err != nil {
		t.Fatal(err)
	}
	same(t, "services", got.Services, want)
	preview := c.preview(protocol.AdminChangeParams{Action: protocol.AdminServiceDelete, Targets: []string{"svc:web"}})
	same(t, "its devices are not known", codes(preview.Targets[0]), []string{"hosts_unsure"})
	c.api.on("GET "+old, fine(servicesAll), fine(servicesAll), fine(`{"services":[]}`))
	c.api.ok("DELETE "+old+"/svc:web", "")
	c.api.paths()
	if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminDone || !r.Checked {
		t.Errorf("%+v", r)
	}
	if a := c.sent(); a.path != old+"/svc:web" {
		t.Errorf("%+v", a)
	}
}

func TestAnEditKeepsWhatItDoesNotKnow(t *testing.T) {
	c := servicesConsole(t)
	edit := protocol.AdminChangeParams{
		Action: protocol.AdminServiceEdit, Targets: []string{"svc:web"},
		Service: &protocol.AdminServiceParams{Display: "Web", Ports: []string{"443", "do-not-validate"}, Tags: []string{"web"}},
	}
	preview := c.preview(edit)
	planned := preview.Targets[0]
	same(t, "before", planned.Before, []string{"tcp:443", "tag:web", "displayName=Web", "comment=old"})
	same(t, "after", planned.After, []string{"do-not-validate", "tcp:443", "tag:web", "displayName=Web"})
	same(t, "warnings", codes(planned), []string{"any_port"})
	c.api.ok("PUT "+servicesAt+"/svc:web", "{}")
	c.api.paths()
	c.apply(preview.Plan)
	same(t, "body", json.RawMessage(c.sent().body), json.RawMessage(
		`{"addrs":["100.100.100.1","fd7a:115c:a1e0::1"],"annotations":{"a":"b"},"comment":"","displayName":"Web","future":[1],"name":"svc:web","ports":["do-not-validate","tcp:443"],"tags":["tag:web"]}`))

	edit.Service = &protocol.AdminServiceParams{Display: "Web", Comment: "old", Ports: []string{"tcp:443"}, Tags: []string{"tag:web"}}
	if p := c.preview(edit); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipUnchanged {
		t.Errorf("%+v", p)
	}

	preview = c.preview(protocol.AdminChangeParams{Action: protocol.AdminServiceRename, Targets: []string{"svc:web"}, Value: "New"})
	same(t, "warnings", preview.Targets[0].Warnings, []protocol.AdminWarning{{Code: "hosts", Count: 2}})
	c.api.paths()
	c.apply(preview.Plan)
	if a := c.sent(); a.method != "PUT" || a.path != servicesAt+"/svc:web" || !strings.Contains(a.body, `"name":"svc:new"`) ||
		!strings.Contains(a.body, `"addrs":["100.100.100.1"`) {
		t.Errorf("%+v", a)
	}
}

// Somebody else changes it between the last look and the request.
func TestAServiceThatChangesInTheLastMoment(t *testing.T) {
	for _, test := range []struct {
		change            protocol.AdminChangeParams
		path, before, now string
	}{
		{
			protocol.AdminChangeParams{Action: protocol.AdminServiceDelete},
			"/devices", webHosts, strings.Replace(webHosts, "not-approved", "approved:manual", 1),
		},
		{
			protocol.AdminChangeParams{Action: protocol.AdminServiceEdit, Service: &protocol.AdminServiceParams{Ports: []string{"80"}}},
			"", webService, strings.Replace(webService, `"old"`, `"new"`, 1),
		},
	} {
		c := servicesConsole(t)
		test.change.Targets = []string{"svc:web"}
		preview := c.preview(test.change)
		c.api.on("GET "+servicesAt+"/svc:web"+test.path, fine(test.before), fine(test.now))
		c.api.ok("PUT "+servicesAt+"/svc:web", "{}")
		c.api.ok("DELETE "+servicesAt+"/svc:web", "{}")
		c.api.paths()
		if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminFailed || r.Code != protocol.CodeAdminChanged {
			t.Errorf("%s: %+v", test.change.Action, r)
		}
		if slices.ContainsFunc(c.api.paths(), func(p string) bool { return !strings.HasPrefix(p, "GET ") }) {
			t.Errorf("%s was sent", test.change.Action)
		}
	}
}

func TestANewServiceReplacesNone(t *testing.T) {
	c := servicesConsole(t)
	create := protocol.AdminChangeParams{
		Profile: c.id, Action: protocol.AdminServiceCreate, Value: "web",
		Service: &protocol.AdminServiceParams{Ports: []string{"443"}, IP: "100.100.1.1", Comment: "hi"},
	}
	if p, err := c.Preview(context.Background(), create); err == nil {
		t.Errorf("there is one with this name: %+v", p)
	}
	create.Value = "db"
	c.api.ok("GET "+servicesAt, `{"services":[`+webService+`,{"name":5}]}`)
	if p, err := c.Preview(context.Background(), create); err == nil {
		t.Errorf("the one that cannot be read may have this name: %+v", p)
	}

	// Another one is made just before the request.
	c.api.ok("GET "+servicesAt, servicesAll)
	c.api.ok("PUT "+servicesAt+"/svc:db", "{}")
	preview := c.preview(create)
	c.api.on("GET "+servicesAt, fine(servicesAll), fine(`{"services":[`+strings.Replace(webService, "svc:web", "svc:db", 1)+`]}`))
	c.api.paths()
	if r := c.apply(preview.Plan).Results[0]; r.Code != protocol.CodeAdminChanged || r.Result != protocol.AdminFailed {
		t.Errorf("%+v", r)
	}

	c.api.ok("GET "+servicesAt, servicesAll)
	preview = c.preview(create)
	c.api.paths()
	if r := c.apply(preview.Plan).Results[0]; r.Result != protocol.AdminDone {
		t.Errorf("%+v", r)
	}
	same(t, "body", json.RawMessage(c.sent().body), json.RawMessage(`{"addrs":["100.100.1.1"],"comment":"hi","name":"svc:db","ports":["tcp:443"]}`))
}

func TestDevicesOfAService(t *testing.T) {
	c := servicesConsole(t)
	c.api.ok(devicesAll, `{"devices":[{"nodeId":"nA","name":"nas.x.ts.net"}]}`)
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	got, err := c.ServiceHosts(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "svc:web"})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "devices", got.Hosts, json.RawMessage(`[{"id":"nA","name":"nas","approval":"approved:auto","approved":true,"configured":"ready"},{"id":"nB","approval":"not-approved","approved":false,"configured":"true"},{"id":"nC","approval":"a-new-one"}]`))

	change := func(action, device string) protocol.AdminPlanned {
		return c.preview(protocol.AdminChangeParams{Action: action, Targets: []string{"svc:web"}, Value: device}).Targets[0]
	}
	for _, test := range []struct{ action, device, skip string }{
		{protocol.AdminServiceApprove, "nA", protocol.AdminSkipUnchanged},
		{protocol.AdminServiceApprove, "nB", ""},
		{protocol.AdminServiceApprove, "nC", ""}, // it is not known
		{protocol.AdminServiceApprove, "nX", protocol.AdminSkipGone},
		{protocol.AdminServiceUnapprove, "nA", ""}, // nC may be approved, so it may not be the last
		{protocol.AdminServiceUnapprove, "nB", protocol.AdminSkipUnchanged},
	} {
		if p := change(test.action, test.device); p.Skip != test.skip || len(p.Warnings) != 0 {
			t.Errorf("%+v: %+v", test, p)
		}
	}

	after := strings.Replace(webHosts, "not-approved", "approved:manual", 1)
	c.api.on("GET "+servicesAt+"/svc:web/devices", fine(webHosts), fine(webHosts), fine(after))
	c.api.ok("POST "+servicesAt+"/svc:web/device/nB/approved", "{}")
	c.api.paths()
	r := c.change(protocol.AdminChangeParams{Action: protocol.AdminServiceApprove, Targets: []string{"svc:web"}, Value: "nB"})
	if r.Result != protocol.AdminDone || !r.Checked {
		t.Errorf("%+v", r)
	}
	if a := c.sent(); a.body != `{"approved":true}` {
		t.Errorf("%+v", a)
	}
	c.api.ok("GET "+servicesAt+"/svc:web/devices", `{"hosts":[{"stableNodeID":"nA","approvalLevel":"approved:auto"}]}`)
	if p := change(protocol.AdminServiceUnapprove, "nA"); !slices.Equal(codes(p), []string{"last_host"}) {
		t.Errorf("%+v", p)
	}
}

func TestHeadscaleHasNoServices(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, Writable: true})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	_, err := c.Services(context.Background(), c.params())
	wantCode(t, err, protocol.CodeAdminUnsupported)
	_, err = c.ServiceHosts(context.Background(), protocol.AdminOneParams{Profile: c.id, ID: "svc:web"})
	wantCode(t, err, protocol.CodeAdminUnsupported)
	_, err = c.Preview(context.Background(), protocol.AdminChangeParams{Profile: c.id, Action: protocol.AdminServiceDelete, Targets: []string{"svc:web"}})
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

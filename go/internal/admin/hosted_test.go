package admin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	devicesAt = "/api/v2/tailnet/-/devices"
	myDevice  = `{"devices":[{"id":"1","nodeId":"nB","name":"pc.example.ts.net"}]}`
)

// hostedConsole has the account "one", whose device nB waits for svc:web.
func hostedConsole(t *testing.T, writable bool) *console {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: writable})
	c.api.ok("GET "+servicesAt, servicesAll)
	c.api.ok("GET "+servicesAt+"/svc:web", webService)
	c.api.ok("GET "+servicesAt+"/svc:web/devices", webHosts)
	c.api.ok("GET "+devicesAt, myDevice)
	c.host.set(protocol.Account{ID: "one", Name: "Home", State: "Running", Self: &protocol.Node{ID: "nB"}, Prefs: &protocol.Prefs{}})
	return c
}

func (c *console) hosted(names ...string) protocol.AdminHosted {
	c.t.Helper()
	out, err := c.Hosted(context.Background(), protocol.AdminHostedParams{Account: "one", Names: names})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

// changes are the requests that are not only for reading.
func (c *console) changes() []string {
	return slices.DeleteFunc(c.api.paths(), func(request string) bool { return strings.HasPrefix(request, "GET ") })
}

// The cases are those of Android's ServeServicesTest.kt (a9dae8cc).
func TestHostedStates(t *testing.T) {
	yes, no := true, false
	host := func(approval string, approved *bool) protocol.AdminServiceHosts {
		return protocol.AdminServiceHosts{Hosts: []protocol.AdminServiceHost{{ID: "other", Approved: &yes}, {ID: "me", Approval: approval, Approved: approved}}}
	}
	for _, tt := range []struct {
		what  string
		hosts protocol.AdminServiceHosts
		state string
		auto  bool
	}{
		{"by a rule", host("approved:auto", &yes), protocol.AdminHostedApproved, true},
		{"by a person", host("approved:manual", &yes), protocol.AdminHostedApproved, false},
		{"waiting", host("not-approved", &no), protocol.AdminHostedWaiting, false},
		{"a new word", host("new", nil), "", false},
		{"not there", protocol.AdminServiceHosts{}, protocol.AdminHostedUnlisted, false},
		{"maybe there", protocol.AdminServiceHosts{Unread: 1}, "", false},
	} {
		if state, auto := hostState(tt.hosts, "me"); state != tt.state || auto != tt.auto {
			t.Errorf("%s: %q, %v", tt.what, state, auto)
		}
	}
}

func TestHosted(t *testing.T) {
	c := hostedConsole(t, true)
	got := c.hosted("svc:web", "svc:new")
	if got.Profile != c.id || got.Name != "Test" || !got.Writable || got.Node != "nB" || got.At == 0 || !slices.Equal(got.All, []string{"svc:web"}) {
		t.Errorf("%+v", got)
	}
	web, missing := got.Services[0], got.Services[1]
	if web.State != protocol.AdminHostedWaiting || web.Service == nil || !slices.Equal(web.Service.Ports, []string{"tcp:443"}) {
		t.Errorf("%+v", web)
	}
	if missing.State != protocol.AdminHostedMissing || missing.Service != nil {
		t.Errorf("%+v", missing)
	}
	if sent := c.changes(); len(sent) != 0 {
		t.Errorf("it has sent %q", sent)
	}

	// What cannot be read is not known, and never "missing".
	c.api.ok("GET "+servicesAt, `{"vipServices":[`+webService+`,7]}`)
	c.api.on("GET "+servicesAt+"/svc:web/devices", answer{status: 403, body: `{"message":"no"}`})
	for _, s := range c.hosted("svc:web", "svc:new").Services {
		if s.State != "" || s.Error == "" {
			t.Errorf("%+v", s)
		}
	}
	c.api.on("GET "+servicesAt, answer{status: 403, body: `{"message":"no"}`})
	if got := c.hosted("svc:web"); got.Profile != "" || len(got.Services) != 0 || len(got.Problems) != 1 || got.Problems[0].Error == "" {
		t.Errorf("%+v", got)
	}
}

// Another tailnet's profile is not used, also if it is the only one.
func TestHostedNeedsTheTailnetOfTheDevice(t *testing.T) {
	for _, tt := range []struct {
		what, devices string
		problem       bool
	}{
		{"another tailnet", `{"devices":[{"id":"1","nodeId":"nX","name":"pc.example.ts.net"}]}`, false},
		{"only shared into it", `{"devices":[{"id":"1","nodeId":"nB","name":"pc.example.ts.net","isExternal":true}]}`, false},
		{"not certain", `{"devices":[7]}`, true},
	} {
		c := hostedConsole(t, true)
		c.api.ok("GET "+devicesAt, tt.devices)
		got := c.hosted("svc:web")
		if got.Profile != "" || len(got.Services) != 0 || (len(got.Problems) != 0) != tt.problem {
			t.Errorf("%s: %+v", tt.what, got)
		}
		if asked := c.api.paths(); slices.ContainsFunc(asked, func(s string) bool { return strings.Contains(s, servicesAt) }) {
			t.Errorf("%s: it has asked %q", tt.what, asked)
		}
		for _, change := range hostedChanges() {
			change.Profile = c.id
			if _, err := c.Preview(context.Background(), change); err == nil {
				t.Errorf("%s: %s was planned", tt.what, change.Action)
			}
		}
		if sent := c.changes(); len(sent) != 0 {
			t.Errorf("%s: it has sent %q", tt.what, sent)
		}
	}

	// Profiles of another kind of server, or with a question, ask nobody.
	c := hostedConsole(t, true)
	c.host.set(protocol.Account{ID: "one", State: "Running", ControlURL: headscaleAt, Self: &protocol.Node{ID: "nB"}})
	if got := c.hosted("svc:web"); got.Profile != "" || len(got.Problems) != 0 || len(c.api.paths()) != 0 {
		t.Errorf("Headscale: %+v", got)
	}
	guard := protocol.Account{ID: "two", Name: "Guard", State: "Running", ExitNode: "nE", Prefs: &protocol.Prefs{}}
	guard.Options.KillSwitch = true
	c.host.set(protocol.Account{ID: "one", State: "Running", Self: &protocol.Node{ID: "nB"}}, guard)
	if got := c.hosted("svc:web"); got.Profile != "" || len(got.Problems) != 1 || len(c.api.paths()) != 0 {
		t.Errorf("a question about the way: %+v", got)
	}
	for _, a := range []protocol.Account{
		{ID: "one", State: "Stopped", Self: &protocol.Node{ID: "nB"}}, {ID: "one", State: "Running"}, {ID: "two", State: "Running"},
	} {
		c.host.set(a)
		if _, err := c.Hosted(context.Background(), protocol.AdminHostedParams{Account: "one"}); err == nil || len(c.api.paths()) != 0 {
			t.Errorf("%+v: %v", a, err)
		}
	}
}

func hostedChanges() []protocol.AdminChangeParams {
	ports := &protocol.AdminServiceParams{Ports: []string{"tcp:8443"}}
	return []protocol.AdminChangeParams{
		{Action: protocol.AdminServiceCreate, Value: "svc:new", Service: ports, Account: "one"},
		{Action: protocol.AdminServiceEdit, Targets: []string{"svc:web"}, Service: ports, Account: "one"},
		{Action: protocol.AdminServiceApprove, Targets: []string{"svc:web"}, Value: "nB", Account: "one"},
	}
}

func TestHostedReadOnly(t *testing.T) {
	c := hostedConsole(t, false)
	if got := c.hosted("svc:web"); got.Profile == "" || got.Writable || got.Services[0].State != protocol.AdminHostedWaiting {
		t.Errorf("%+v", got)
	}
	c.api.paths()
	for _, change := range hostedChanges() {
		change.Profile = c.id
		_, err := c.Preview(context.Background(), change)
		wantCode(t, err, protocol.CodeAdminReadOnly)
	}
	if asked := c.api.paths(); len(asked) != 0 {
		t.Errorf("it has asked %q", asked)
	}
}

// A yes is only for the device that was asked about, and a lost answer is not
// asked for again.
func TestHostedChanges(t *testing.T) {
	paths := []string{"PUT " + servicesAt + "/svc:new", "PUT " + servicesAt + "/svc:web", "POST " + servicesAt + "/svc:web/device/nB/approved"}
	for n, change := range hostedChanges() {
		other := protocol.Account{ID: "one", Name: "Home", State: "Running", Self: &protocol.Node{ID: "nC"}, Prefs: &protocol.Prefs{}}
		for what, before := range map[string]func(c *console){
			"another tailnet": func(c *console) { c.api.ok("GET "+devicesAt, `{"devices":[]}`) },
			"no answer":       func(c *console) { c.api.on("GET "+devicesAt, answer{status: 403}) },
			"another device":  func(c *console) { c.host.set(other) },
			"no account":      func(c *console) { c.host.set() },
		} {
			c := hostedConsole(t, true)
			plan := c.preview(change).Plan
			before(c)
			c.api.paths()
			if r := c.apply(plan).Results[0]; r.Result != protocol.AdminNotSent || r.Error == "" {
				t.Errorf("%s, %s: %+v", change.Action, what, r)
			}
			if sent := c.changes(); len(sent) != 0 {
				t.Errorf("%s, %s: it has sent %q", change.Action, what, sent)
			}
		}

		c := hostedConsole(t, true)
		plan := c.preview(change).Plan
		c.api.on(paths[n], answer{cut: true})
		c.api.paths()
		if r := c.apply(plan).Results[0]; r.Result != protocol.AdminUnknown {
			t.Errorf("%s: %+v", change.Action, r)
		}
		if sent := c.changes(); !slices.Equal(sent, paths[n:n+1]) {
			t.Errorf("%s: it has sent %q", change.Action, sent)
		}
		_, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: plan})
		wantCode(t, err, protocol.CodeAdminChanged)
	}

	// Only this device. Without an account, the console can approve any.
	c := hostedConsole(t, true)
	approve := protocol.AdminChangeParams{Action: protocol.AdminServiceApprove, Targets: []string{"svc:web"}, Value: "nC"}
	if c.preview(approve).Plan == "" {
		t.Error("CONTROL")
	}
	approve.Profile, approve.Account = c.id, "one"
	_, err := c.Preview(context.Background(), approve)
	wantCode(t, err, protocol.CodeAdminChanged)
}

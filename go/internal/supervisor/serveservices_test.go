package supervisor

import (
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/types/views"
)

// The cases of Android's appctr/serve_services_test.go (c2224f4).
func TestAdvertiseAfter(t *testing.T) {
	for _, c := range []struct {
		name                      string
		advertised, before, after []string
		want                      []string
		changed                   bool
	}{
		{"created", nil, nil, []string{"svc:web"}, []string{"svc:web"}, true},
		{"removed", []string{"svc:web", "svc:db"}, []string{"svc:web", "svc:db"}, []string{"svc:db"}, []string{"svc:db"}, true},
		{"last one removed", []string{"svc:web"}, []string{"svc:web"}, nil, nil, true},
		{"rule edited", []string{"svc:web"}, []string{"svc:web"}, []string{"svc:web"}, []string{"svc:web"}, false},
		{"drained stays drained", nil, []string{"svc:web"}, []string{"svc:web"}, nil, false},
		{"drained, another created", nil, []string{"svc:web"}, []string{"svc:web", "svc:db"}, []string{"svc:db"}, true},
		{"drained and removed", nil, []string{"svc:web"}, nil, nil, false},
		{"advertised without rules is kept", []string{"svc:x"}, nil, []string{"svc:web"}, []string{"svc:x", "svc:web"}, true},
		{"already advertised", []string{"svc:web"}, nil, []string{"svc:web"}, []string{"svc:web"}, false},
	} {
		got, changed := advertiseAfter(c.advertised, c.before, c.after)
		if !slices.Equal(got, c.want) || changed != c.changed {
			t.Errorf("%s: got %v (changed %v), want %v (changed %v)", c.name, got, changed, c.want, c.changed)
		}
	}
}

func TestServiceNames(t *testing.T) {
	sc := decodeServe(t, `{"TCP":{"443":{"HTTPS":true}},"Services":{"svc:web":{},"svc:db":{},"bogus":{},"svc:nil":null}}`)
	if got := serviceNames(&sc); !slices.Equal(got, []string{"svc:db", "svc:web"}) {
		t.Errorf("got %q", got)
	}
	if got := serviceNames(new(ipn.ServeConfig)); len(got) != 0 {
		t.Errorf("without any: %q", got)
	}

	s := &serveState{config: &ipn.ServeConfig{Services: map[tailcfg.ServiceName]*ipn.ServiceConfig{"svc:Old": {}}}}
	for text, want := range map[string]string{
		"": "", "web-app2": "svc:web-app2", "  svc:WebApp ": "svc:webapp", "svc:Old": "svc:Old", "old": "svc:old",
	} {
		if got, err := s.serviceName(text); got != want || err != nil {
			t.Errorf("%q: %q, %v, want %q", text, got, err, want)
		}
	}
	for _, bad := range []string{" ", "svc:", "-web", "web-", "web_app", "web.app", "wéb", strings.Repeat("a", 64)} {
		if got, err := s.serviceName(bad); codeOf(err) != protocol.CodeServeService {
			t.Errorf("%q: %q, %v", bad, got, err)
		}
	}
}

// newServices is a tailscaled that may host Services.
func newServices(t *testing.T, config string, advertised ...string) *fakeServe {
	t.Helper()
	f := newFakeServe(t, config)
	tags := views.SliceOf([]string{"tag:server"})
	f.status.Self.Tags = &tags
	f.prefs.AdvertiseServices = advertised
	return f
}

func (f *fakeServe) service(t *testing.T, name string) protocol.HostedService {
	t.Helper()
	e := f.i.Exposure(t.Context())
	if e.Serve == nil || e.Serve.Services == nil {
		t.Fatalf("the Services are not known: %+v", e)
	}
	for _, svc := range e.Serve.Services.List {
		if svc.Name == name {
			return svc
		}
	}
	t.Fatalf("%s is missing in %+v", name, e.Serve.Services)
	return protocol.HostedService{}
}

func TestServeService(t *testing.T) {
	// The same port under the device's own name, with Funnel, is another one.
	const own = `"TCP":{"443":{"HTTPS":true}},"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Text":"own"}}}},
		"AllowFunnel":{"pc.example.ts.net:443":true}`
	f := newServices(t, "{"+own+"}", "svc:other")
	add := protocol.ServeChange{Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Target: "3000", Service: "Web"}
	p := f.change(t, add)
	if want := []string{protocol.ServeRiskTailnet, protocol.ServeRiskService, protocol.ServeRiskServiceCertificate}; !slices.Equal(p.Risks, want) {
		t.Errorf("the risks are %q, want %q", p.Risks, want)
	}
	if len(p.Opens) != 1 || p.Opens[0].Address != "https://web.example.ts.net/" || p.Opens[0].Internet ||
		len(p.Closes) != 0 || !slices.Equal(p.Advertises, []string{"svc:web"}) || len(p.Withdraws) != 0 {
		t.Errorf("the first entry: %+v", p)
	}
	if !slices.Equal(f.prefs.AdvertiseServices, []string{"svc:other", "svc:web"}) {
		t.Errorf("offered: %q", f.prefs.AdvertiseServices)
	}
	var e protocol.ServeEntry
	for _, entry := range f.entries(t) {
		if entry.Service != "" {
			e = entry
		}
	}
	if e.Service != "svc:web" || e.Fixed != protocol.ServeService || e.Host != "web.example.ts.net" || e.OtherName || e.Internet {
		t.Errorf("its entry: %+v", e)
	}

	// The next one is only about itself.
	p = f.change(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 5432, Listen: protocol.ServeTLS, Target: "5432", ProxyProtocol: 1, Service: "svc:web"})
	if len(p.Advertises) != 0 || slices.Contains(p.Risks, protocol.ServeRiskServiceCertificate) || f.edits != 1 {
		t.Errorf("the second entry, %d edits: %+v", f.edits, p)
	}
	tcp := decodeServe(t, f.config).Services["svc:web"].TCP[5432]
	if *tcp != (ipn.TCPPortHandler{TCPForward: "localhost:5432", TerminateTLS: "web.example.ts.net", ProxyProtocol: 1}) {
		t.Errorf("TLS: %+v", tcp)
	}
	from := &protocol.ServeRef{Port: 443, Host: e.Host, Path: "/", Service: "svc:web"}
	p = f.change(t, protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 443, Path: "/app", Listen: protocol.ServeHTTPS, Service: "svc:web", From: from,
	})
	if len(p.Opens) != 1 || p.Opens[0].Address != "https://web.example.ts.net/app" || slices.Contains(p.Risks, protocol.ServeRiskReplaces) {
		t.Errorf("a change: %+v", p)
	}

	// When the last one goes, so does the Service, and nothing else.
	f.change(t, protocol.ServeChange{Action: protocol.ServeRemove, Port: 5432, Service: "svc:web"})
	if f.edits != 1 {
		t.Error("it still has an entry, so it must stay offered")
	}
	pause := protocol.ServeChange{Action: protocol.ServePause, Port: 443, Host: e.Host, Path: "/app", Service: "svc:web"}
	if p = f.change(t, pause); !slices.Equal(p.Withdraws, []string{"svc:web"}) || len(p.Risks) != 0 {
		t.Errorf("pausing the last one: %+v", p)
	}
	if a, b := jsonOf(t, decodeServe(t, "{"+own+"}")), jsonOf(t, decodeServe(t, f.config)); a != b {
		t.Errorf("the rest has changed:\ngot  %s\nwant %s", b, a)
	}
	if !slices.Equal(f.prefs.AdvertiseServices, []string{"svc:other"}) {
		t.Errorf("offered: %q", f.prefs.AdvertiseServices)
	}
	paused := f.paused(t)
	if len(paused) != 1 || paused[0].Entry.Service != "svc:web" || paused[0].Entry.Address != "https://web.example.ts.net/app" {
		t.Fatalf("paused: %+v", paused)
	}
	p = f.change(t, protocol.ServeChange{Action: protocol.ServeResume, Paused: paused[0].ID})
	if !slices.Equal(p.Advertises, []string{"svc:web"}) || !slices.Contains(p.Risks, protocol.ServeRiskService) {
		t.Errorf("resuming it: %+v", p)
	}
}

// An entry can move between the device's own name and a Service.
func TestServeMovesToService(t *testing.T) {
	f := newServices(t, `{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Text":"x"}}}},
		"AllowFunnel":{"pc.example.ts.net:443":true}}`)
	p := f.change(t, protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 443, Listen: protocol.ServeHTTPS, Service: "web",
		From: &protocol.ServeRef{Port: 443, Host: servePC, Path: "/"},
	})
	sc := decodeServe(t, f.config)
	if len(sc.TCP) != 0 || len(sc.AllowFunnel) != 0 || sc.Services["svc:web"] == nil || slices.Contains(p.Risks, protocol.ServeRiskInternet) {
		t.Errorf("%+v, %s", p, f.config)
	}
}

func TestServiceOnOffRemove(t *testing.T) {
	const config = `{"Services":{"svc:web":{"TCP":{"80":{"HTTP":true}},"Web":{"web.example.ts.net:80":{"Handlers":{"/":{"Text":"x"}}}}},
		"svc:net":{"Tun":true}}}`
	f := newServices(t, config, "svc:lost")
	if svc := f.service(t, "svc:web"); !svc.Configured || svc.Advertised || svc.Approved == nil || *svc.Approved || svc.Host != "web.example.ts.net" {
		t.Errorf("turned off: %+v", svc)
	}
	if svc := f.service(t, "svc:lost"); svc.Configured || !svc.Advertised {
		t.Errorf("without entries: %+v", svc)
	}

	// One that is off stays off with a new entry.
	entry := protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeHTTP, Text: "y", Service: "svc:web"}
	if p := f.change(t, entry); len(p.Advertises) != 0 || !slices.Contains(p.Risks, protocol.ServeRiskService) {
		t.Errorf("a new entry: %+v", p)
	}
	// Turning it on names all that it opens.
	writes := f.writes
	on := protocol.ServeChange{Action: protocol.ServeServiceOn, Service: "svc:web"}
	p := f.change(t, on)
	if want := []string{"http://web.example.ts.net/", "http://web.example.ts.net:81/"}; !slices.Equal(addresses(p.Opens), want) {
		t.Errorf("on: %q, want %q", addresses(p.Opens), want)
	}
	if want := []string{protocol.ServeRiskTailnet, protocol.ServeRiskService}; !slices.Equal(p.Risks, want) || f.writes != writes {
		t.Errorf("on: %q, want %q, %d writes", p.Risks, want, f.writes-writes)
	}
	if svc := f.service(t, "svc:web"); !svc.Advertised {
		t.Errorf("on: %+v", svc)
	}
	// Only the network's approval says that it can be reached.
	f.status.Self.CapMap[nodecap.ServiceHost] = []tailcfg.RawMessage{
		`{"svc:web":["100.64.0.1"]}`, `{"svc:web":["fd7a:115c:a1e0::1","100.100.4.20"]}`,
	}
	if svc := f.service(t, "svc:web"); !*svc.Approved || !slices.Equal(svc.IPs, []string{"100.100.4.20", "fd7a:115c:a1e0::1"}) {
		t.Errorf("approved: %+v", svc)
	}
	f.status.Self.CapMap[nodecap.ServiceHost] = []tailcfg.RawMessage{`[]`}
	if svc := f.service(t, "svc:web"); svc.Approved != nil {
		t.Errorf("not readable is not known: %+v", svc)
	}

	old := f.plan(t, protocol.ServeChange{Action: protocol.ServeServiceRemove, Service: "svc:web"})
	off := protocol.ServeChange{Action: protocol.ServeServiceOff, Service: "svc:web"}
	if p := f.change(t, off); len(p.Risks) != 0 || !slices.Equal(p.Withdraws, []string{"svc:web"}) || f.writes != writes {
		t.Errorf("off: %+v", p)
	}
	// What is offered is a part of the version too.
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: protocol.ServeChange{Action: protocol.ServeServiceRemove, Service: "svc:web"}, ETag: old.ETag})
	if codeOf(err) != protocol.CodeServeChanged {
		t.Errorf("an old plan: %v", err)
	}
	for _, name := range []string{"svc:web", "svc:lost"} {
		f.change(t, protocol.ServeChange{Action: protocol.ServeServiceRemove, Service: name})
	}
	if sc := decodeServe(t, f.config); len(sc.Services) != 1 || !sc.Services["svc:net"].Tun || len(f.prefs.AdvertiseServices) != 0 {
		t.Errorf("after removing two: %s, %q", f.config, f.prefs.AdvertiseServices)
	}
	for _, c := range []protocol.ServeChange{on, off, {Action: protocol.ServeServiceRemove, Service: "svc:web"}, {Action: protocol.ServeServiceRemove}} {
		if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeChanged {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestServiceRefuses(t *testing.T) {
	const config = `{"TCP":{"7":{"HTTP":true}},"Services":{"svc:net":{"Tun":true},"svc:bad":{"TCP":{"80":{"HTTP":true},"9":{"TCPForward":"127.0.0.1:1055"}}}},
		"Foreground":{"s":{"TCP":{"8080":{"HTTP":true}}}}}`
	add := func(service, target string, port uint16) protocol.ServeChange {
		return protocol.ServeChange{Action: protocol.ServeAdd, Port: port, Listen: protocol.ServeTCP, Target: target, Service: service}
	}
	public := add("web", "3000", 443)
	public.Listen, public.Funnel = protocol.ServeHTTPS, true
	for _, tt := range []struct {
		c    protocol.ServeChange
		code string
	}{
		{add("a b", "3000", 81), protocol.CodeServeService},
		{add("net", "3000", 81), protocol.CodeServeListen},
		{add("bad", "3000", 80), protocol.CodeServeListen},
		{add("web", "localhost:1055", 81), protocol.CodeServeOwnProxy},
		{add("web", "unix:/run/a.sock", 81), protocol.CodeServeTarget},
		{public, protocol.CodeServeFunnel},
		// It would open a proxy that another program has put there.
		{protocol.ServeChange{Action: protocol.ServeServiceOn, Service: "svc:bad"}, protocol.CodeServeOwnProxy},
		// The same port under the device's own name is not touched.
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 7, Service: "svc:bad"}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 7, Service: "svc:none"}, protocol.CodeServeChanged},
		{protocol.ServeChange{Action: protocol.ServeRemove, Port: 9}, protocol.CodeServeChanged},
	} {
		f := newServices(t, config)
		if _, err := f.i.ServePlan(t.Context(), tt.c); codeOf(err) != tt.code {
			t.Errorf("%+v: %v, want %s", tt.c, err, tt.code)
		}
	}
	// CONTROL: a session of another program and SSH only have ports of the device.
	f := newServices(t, config)
	f.prefs.RunSSH = true
	f.plan(t, add("web", "3000", 8080))
	f.plan(t, add("web", "3000", 22))

	for _, tt := range []struct {
		blocked string
		change  func(f *fakeServe)
	}{
		{protocol.ServicesUntagged, func(f *fakeServe) { f.status.Self.Tags = nil }},
		{protocol.ServicesServer, func(f *fakeServe) { f.i.acc.ControlURL = "http://headscale.lan:8080" }},
	} {
		f := newServices(t, `{"Services":{"svc:web":{"TCP":{"80":{"TCPForward":"127.0.0.1:1"}}}}}`)
		tt.change(f)
		if got := f.i.Exposure(t.Context()).Serve.Services; got == nil || got.Blocked != tt.blocked {
			t.Errorf("%s: %+v", tt.blocked, got)
		}
		for _, c := range []protocol.ServeChange{add("new", "3000", 81), {Action: protocol.ServeServiceOn, Service: "svc:web"}} {
			if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeService {
				t.Errorf("%s: %+v: %v", tt.blocked, c, err)
			}
		}
		// What is there can still be removed.
		f.plan(t, protocol.ServeChange{Action: protocol.ServeRemove, Port: 80, Service: "svc:web"})
	}
}

// If the second step fails, it says what was done, and what is there says so.
func TestServiceIsNotOffered(t *testing.T) {
	f := newServices(t, "null")
	f.refusePrefs = "the settings are locked"
	c := protocol.ServeChange{Action: protocol.ServeAdd, Port: 80, Listen: protocol.ServeTCP, Target: "3000", Service: "web"}
	p := f.plan(t, c)
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: c, ETag: p.ETag, Accept: p.Risks})
	if err == nil || !strings.Contains(err.Error(), "entries were changed") || !strings.Contains(err.Error(), "locked") {
		t.Errorf("the error is %v", err)
	}
	if svc := f.service(t, "svc:web"); !svc.Configured || svc.Advertised {
		t.Errorf("afterwards: %+v", svc)
	}
	// Without a yes to the Service nothing is done.
	f = newServices(t, "null")
	p = f.plan(t, c)
	err = f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: c, ETag: p.ETag, Accept: []string{protocol.ServeRiskTailnet}})
	if codeOf(err) != protocol.CodeServeChanged || f.writes != 0 || f.edits != 0 {
		t.Errorf("not accepted: %v, %d writes, %d edits", err, f.writes, f.edits)
	}
}

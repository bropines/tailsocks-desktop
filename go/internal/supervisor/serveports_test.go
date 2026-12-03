package supervisor

import (
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// All ports are in the question, and one write does all of it.
func TestServeSeveralPorts(t *testing.T) {
	f := newFakeServe(t, "null")
	add := protocol.ServeChange{
		Action: protocol.ServeAdd, Port: 443, Ports: []uint16{8443, 443, 9000}, Listen: protocol.ServeHTTPS, Target: "3000",
	}
	p := f.change(t, add)
	want := []string{"https://pc.example.ts.net/", "https://pc.example.ts.net:8443/", "https://pc.example.ts.net:9000/"}
	if !slices.Equal(addresses(p.Opens), want) || f.writes != 1 {
		t.Errorf("it opens %q with %d writes, want %q", addresses(p.Opens), f.writes, want)
	}
	if got := decodeServe(t, f.config); len(got.TCP) != 3 || len(got.Web) != 3 {
		t.Errorf("the config is %s", f.config)
	}
	all := f.entries(t)
	for _, e := range all {
		if e.Group != 1 {
			t.Errorf("it is not one entry: %+v", all)
		}
	}

	// A change leaves one of them, and Funnel of that port stays.
	f.change(t, protocol.ServeChange{Action: protocol.ServeFunnelOn, Port: 443, Also: []protocol.ServeRef{{Port: 8443}}})
	if got := decodeServe(t, f.config).AllowFunnel; len(got) != 2 {
		t.Errorf("Funnel is on for %v", got)
	}
	ref := func(port uint16) protocol.ServeRef { return protocol.ServeRef{Port: port, Host: servePC, Path: "/"} }
	from := ref(443)
	edit := protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 8443, Ports: []uint16{7000}, Path: "/", Listen: protocol.ServeHTTPS,
		From: &from, Also: []protocol.ServeRef{ref(8443)},
	}
	before := f.writes
	p = f.change(t, edit)
	if slices.Contains(p.Risks, protocol.ServeRiskReplaces) || len(p.Closes) != 1 || len(p.Opens) != 1 || p.Opens[0].Port != 7000 || f.writes != before+1 {
		t.Errorf("a change: %+v, %d writes", p, f.writes-before)
	}
	got := decodeServe(t, f.config)
	if len(got.AllowFunnel) != 1 || !got.AllowFunnel["pc.example.ts.net:8443"] || got.TCP[443] != nil || got.TCP[7000] == nil || got.TCP[9000] == nil {
		t.Errorf("after the change: %s", f.config)
	}

	// Something else on the new port is replaced only with a yes to that.
	f.change(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeHTTP, Text: "mine"})
	plain := protocol.ServeChange{Action: protocol.ServeAdd, Port: 80, Ports: []uint16{81}, Listen: protocol.ServeHTTP, Target: "3000"}
	p = f.plan(t, plain)
	if !slices.Contains(p.Risks, protocol.ServeRiskReplaces) || len(p.Closes) != 1 || p.Closes[0].Target != "mine" || len(p.Opens) != 2 {
		t.Errorf("over another entry: %+v", p)
	}
	accept := slices.DeleteFunc(slices.Clone(p.Risks), func(risk string) bool { return risk == protocol.ServeRiskReplaces })
	config := f.config
	err := f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: plain, ETag: p.ETag, Accept: accept})
	if codeOf(err) != protocol.CodeServeChanged || f.config != config {
		t.Errorf("without a yes: %v", err)
	}
	// And a conflict leaves all ports as they are.
	f.before = func() { f.config = "null" }
	err = f.i.ServeApply(t.Context(), protocol.ServeApplyParams{Change: plain, ETag: p.ETag, Accept: p.Risks})
	if codeOf(err) != protocol.CodeServeChanged || f.config != "null" {
		t.Errorf("a conflict: %v, %s", err, f.config)
	}
}

// One port that cannot be used stops all of them.
func TestServeSeveralPortsOrNone(t *testing.T) {
	const config = `{"TCP":{"81":{"HTTP":true},"82":{"TCPForward":"127.0.0.1:1"},"83":{"TCPForward":"127.0.0.1:1"},
		"84":{"TCPForward":"127.0.0.1:2"},"443":{"TCPForward":"127.0.0.1:1055","TerminateTLS":"pc.example.ts.net"},
		"8443":{"TCPForward":"127.0.0.1:2","TerminateTLS":"pc.example.ts.net"}},
		"Web":{"pc.example.ts.net:81":{"Handlers":{"/":{"Text":"mine"}}}},
		"Foreground":{"s":{"TCP":{"8080":{"HTTP":true}}}}}`
	add := func(listen, target string, ports ...uint16) protocol.ServeChange {
		return protocol.ServeChange{Action: protocol.ServeAdd, Port: 90, Ports: ports, Listen: listen, Target: target}
	}
	also := func(action string, port uint16, also ...protocol.ServeRef) protocol.ServeChange {
		return protocol.ServeChange{
			Action: action, Port: port, Also: also, Listen: protocol.ServeTCP, From: &protocol.ServeRef{Port: 82},
		}
	}
	funnel := add(protocol.ServeTLS, "3000", 9)
	funnel.Port, funnel.Funnel = 8443, true
	for _, tt := range []struct {
		what, code, names string
		c                 protocol.ServeChange
	}{
		{"another kind", protocol.CodeServeListen, "port 81", add(protocol.ServeTCP, "3000", 91, 81)},
		{"another program's port", protocol.CodeServeFixed, "port 8080", add(protocol.ServeHTTP, "3000", 8080)},
		{"SSH", protocol.CodeServeListen, "port 22", add(protocol.ServeTCP, "3000", 22)},
		{"no port", protocol.CodeServeListen, "", add(protocol.ServeTCP, "3000", 0)},
		{"our proxy", protocol.CodeServeOwnProxy, "", add(protocol.ServeTCP, "1055", 91)},
		{"a TailCat tunnel", protocol.CodeServeOwnProxy, "", add(protocol.ServeTCP, "1057", 91)},
		{"not for Funnel", protocol.CodeServeFunnel, "port 9", funnel},
		{"Funnel to our proxy", protocol.CodeServeOwnProxy, "port 443", also(protocol.ServeFunnelOn, 8443, protocol.ServeRef{Port: 443})},
		{"one is gone", protocol.CodeServeChanged, "", also(protocol.ServeRemove, 82, protocol.ServeRef{Port: 99})},
		{"one cannot be paused", protocol.CodeServeChanged, "port 99", also(protocol.ServePause, 82, protocol.ServeRef{Port: 99})},
		{"one leads to something else", protocol.CodeServeChanged, "", also(protocol.ServeEdit, 90, protocol.ServeRef{Port: 83}, protocol.ServeRef{Port: 84})},
		{"ports of nothing", protocol.CodeBadRequest, "", protocol.ServeChange{Action: protocol.ServeRemove, Port: 82, Ports: []uint16{83}}},
		{"entries of a new one", protocol.CodeBadRequest, "", also(protocol.ServeAdd, 82, protocol.ServeRef{Port: 83})},
		{"all and one", protocol.CodeBadRequest, "", also(protocol.ServeRemoveAll, 0, protocol.ServeRef{Port: 83})},
		{"Funnel of a Service", protocol.CodeBadRequest, "", also(protocol.ServeFunnelOff, 82, protocol.ServeRef{Port: 83, Service: "svc:web"})},
		{"a paused one with others", protocol.CodeBadRequest, "", also(protocol.ServeRemove, 82, protocol.ServeRef{Paused: "P"})},
	} {
		f := newFakeServe(t, config)
		f.prefs.RunSSH = true
		f.i.cfg.AlsoClosed = func() []int { return []int{1057} }
		_, err := f.i.ServePlan(t.Context(), tt.c)
		if codeOf(err) != tt.code || !strings.Contains(err.Error(), tt.names) {
			t.Errorf("%s: %v, want %s about %q", tt.what, err, tt.code, tt.names)
		}
		// The same without a plan, as if it was possible before.
		n, readErr := f.i.serveNow(t.Context())
		if readErr != nil {
			t.Fatal(readErr)
		}
		err = f.i.ServeApply(t.Context(), protocol.ServeApplyParams{
			Change: tt.c, ETag: n.version(), Accept: []string{protocol.ServeRiskTailnet, protocol.ServeRiskInternet, protocol.ServeRiskCertificate},
		})
		if err == nil || f.writes != 0 || f.config != config || len(f.paused(t)) != 0 {
			t.Errorf("%s: %v, %d writes", tt.what, err, f.writes)
		}
	}
	// CONTROL: these are the same.
	f := newFakeServe(t, config)
	if p := f.change(t, also(protocol.ServeEdit, 90, protocol.ServeRef{Port: 83})); len(p.Closes) != 2 || len(p.Opens) != 1 || f.writes != 1 {
		t.Errorf("two become one: %+v, %d writes", p, f.writes)
	}
}

// What is paused together comes back together, or not at all.
func TestServePausedOnSeveralPorts(t *testing.T) {
	f := newFakeServe(t, "null")
	f.change(t, protocol.ServeChange{
		Action: protocol.ServeAdd, Port: 5000, Ports: []uint16{5001}, Listen: protocol.ServeTCP, Target: "3000",
	})
	before := f.writes
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 5000, Also: []protocol.ServeRef{{Port: 5001}}})
	paused := f.paused(t)
	if len(paused) != 2 || paused[0].Entry.Group != 1 || paused[1].Entry.Group != 1 || len(f.entries(t)) != 0 || f.writes != before+1 {
		t.Fatalf("paused: %+v, %d writes", paused, f.writes-before)
	}
	refs := []protocol.ServeRef{{Paused: paused[0].ID}, {Paused: paused[1].ID}}
	resume := protocol.ServeChange{Action: protocol.ServeResume, Paused: paused[0].ID, Also: refs[1:]}

	// Changed while it is paused: another port for one, and one more.
	f.change(t, protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 5000, Ports: []uint16{6000, 6001}, Listen: protocol.ServeTCP, From: &refs[0], Also: refs[1:],
	})
	paused = f.paused(t)
	ports := []uint16{}
	for _, p := range paused {
		ports = append(ports, p.Entry.Port)
	}
	if !slices.Equal(ports, []uint16{5000, 6000, 6001}) || paused[0].ID != refs[0].Paused || paused[1].ID != refs[1].Paused || paused[0].Entry.Group != 1 {
		t.Errorf("changed: %+v", paused)
	}
	f.config = `{"TCP":{"6000":{"TCPForward":"127.0.0.1:9"}}}`
	if _, err := f.i.ServePlan(t.Context(), resume); codeOf(err) != protocol.CodeServeListen || !strings.Contains(err.Error(), "port 6000") {
		t.Errorf("one port is used: %v", err)
	}
	f.config = "null"
	if p := f.change(t, resume); len(p.Opens) != 2 || len(f.entries(t)) != 2 || len(f.paused(t)) != 1 {
		t.Errorf("resumed: %+v", p)
	}

	// Two for one port would replace each other without a question.
	f = newFakeServe(t, `{"TCP":{"7":{"TCPForward":"127.0.0.1:1"}}}`)
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 7})
	f.config = `{"TCP":{"7":{"TCPForward":"127.0.0.1:2"}}}`
	f.change(t, protocol.ServeChange{Action: protocol.ServePause, Port: 7})
	paused = f.paused(t)
	resume = protocol.ServeChange{Action: protocol.ServeResume, Paused: paused[0].ID, Also: []protocol.ServeRef{{Paused: paused[1].ID}}}
	if _, err := f.i.ServePlan(t.Context(), resume); codeOf(err) != protocol.CodeServeListen {
		t.Errorf("two for one port: %v", err)
	}
	edit := protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 8, Listen: protocol.ServeTCP, From: &protocol.ServeRef{Paused: paused[0].ID}, Also: resume.Also,
	}
	if _, err := f.i.ServePlan(t.Context(), edit); codeOf(err) != protocol.CodeServeChanged {
		t.Errorf("two different ones: %v", err)
	}
	resume.Action = protocol.ServeForget
	if f.change(t, resume); len(f.paused(t)) != 0 {
		t.Errorf("forgotten: %+v", f.paused(t))
	}
}

// Only what differs in nothing but its port is one entry.
func TestServeGroups(t *testing.T) {
	f := newFakeServe(t, `{"TCP":{
			"1":{"TCPForward":"127.0.0.1:1"},"2":{"TCPForward":"127.0.0.1:1"},"3":{"TCPForward":"127.0.0.1:2"},
			"4":{"TCPForward":"127.0.0.1:1","ProxyProtocol":1},"5":{"TCPForward":"127.0.0.1:1","TerminateTLS":"pc.example.ts.net"},
			"6":{"TCPForward":"127.0.0.1:1","TerminateTLS":"old.example.ts.net"},"7":{"TCPForward":"127.0.0.1:1","TerminateTLS":"old.example.ts.net"},
			"443":{"HTTPS":true},"8443":{"HTTPS":true},"9443":{"HTTPS":true}},
		"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Text":"x"},"/a":{"Text":"x"}}},
			"pc.example.ts.net:8443":{"Handlers":{"/":{"Text":"x"},"/a":{"Text":"x"}}},
			"pc.example.ts.net:9443":{"Handlers":{"/":{"Text":"x"},"/a":{"Proxy":"http://localhost:1","AcceptAppCaps":["example.com/cap/a"]}}}},
		"AllowFunnel":{"pc.example.ts.net:9443":true},
		"Services":{"svc:web":{"TCP":{"1":{"TCPForward":"127.0.0.1:1"},"9":{"TCPForward":"127.0.0.1:1"}}}},
		"Foreground":{"s":{"TCP":{"8":{"TCPForward":"127.0.0.1:1"}}}}}`)
	together := map[int][]string{}
	for _, e := range f.entries(t) {
		if e.Group != 0 {
			together[e.Group] = append(together[e.Group], e.Address)
		}
	}
	var got []string
	for _, all := range together {
		got = append(got, strings.Join(all, " "))
	}
	slices.Sort(got)
	want := []string{
		"https://pc.example.ts.net/ https://pc.example.ts.net:8443/",
		"https://pc.example.ts.net/a https://pc.example.ts.net:8443/a",
		"pc.example.ts.net:1 pc.example.ts.net:2",
		"web.example.ts.net:1 web.example.ts.net:9",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	// What another program has set for one port does not move to others.
	f = newFakeServe(t, serveMany)
	f.change(t, protocol.ServeChange{
		Action: protocol.ServeAdd, Port: 443, Ports: []uint16{8444}, Listen: protocol.ServeHTTPS, Target: "127.0.0.1:3000",
	})
	sc := decodeServe(t, f.config)
	if h := sc.Web["pc.example.ts.net:443"].Handlers["/"]; len(h.AcceptAppCaps) != 1 {
		t.Errorf("its options are lost: %+v", h)
	}
	if h := sc.Web["pc.example.ts.net:8444"].Handlers["/"]; len(h.AcceptAppCaps) != 0 {
		t.Errorf("they have moved: %+v", h)
	}
}

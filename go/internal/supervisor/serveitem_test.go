package supervisor

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseRedirect(t *testing.T) {
	for text, want := range map[string]string{
		"https://example.com/a?b#c":              "https://example.com/a?b#c",
		" example.com ":                          "https://example.com", // as in Android
		"301:http://nas:8080/":                   "301:http://nas:8080/",
		"308:https://${HOST}:8443${REQUEST_URI}": "308:https://${HOST}:8443${REQUEST_URI}",
		"https://example.com${REQUEST_URI}":      "https://example.com${REQUEST_URI}",
	} {
		if got, err := parseRedirect(text); got != want || err != nil {
			t.Errorf("%q: %q, %v, want %q", text, got, err, want)
		}
	}
	for _, text := range []string{
		"200:https://a", "304:https://a", "https://", "javascript://a", "ftp://a", "https://me:secret@a", "https://a b", "https://a\nb", "https://a/\x00", "${REQUEST_URI}",
	} {
		if got, err := parseRedirect(text); codeOf(err) != protocol.CodeServeTarget {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
}

func TestServeRedirectAndTLS(t *testing.T) {
	f := newFakeServe(t, "null")
	p := f.change(t, protocol.ServeChange{
		Action: protocol.ServeAdd, Port: 443, Listen: protocol.ServeHTTPS, Path: "/old", Redirect: "301:https://example.com",
	})
	if want := []string{protocol.ServeRiskTailnet, protocol.ServeRiskCertificate}; !slices.Equal(p.Risks, want) || p.Opens[0].Kind != protocol.ServeRedirect {
		t.Errorf("a redirect: %+v", p)
	}
	p = f.change(t, protocol.ServeChange{Action: protocol.ServeAdd, Port: 5432, Listen: protocol.ServeTLS, Target: "5432", ProxyProtocol: 2})
	if len(p.Opens) != 1 || p.Opens[0].Listen != protocol.ServeTLS || p.Opens[0].ProxyProtocol != 2 || p.Opens[0].OtherName {
		t.Errorf("TLS: %+v", p)
	}
	sc := decodeServe(t, f.config)
	if got := sc.Web["pc.example.ts.net:443"].Handlers["/old"].Redirect; got != "301:https://example.com" {
		t.Errorf("the redirect is %q", got)
	}
	if got, want := *sc.TCP[5432], (ipn.TCPPortHandler{TCPForward: "localhost:5432", TerminateTLS: servePC, ProxyProtocol: 2}); got != want {
		t.Errorf("TLS: %+v, want %+v", got, want)
	}
	// The first one there needs a certificate too.
	f = newFakeServe(t, "null")
	tls := protocol.ServeChange{Action: protocol.ServeAdd, Port: 5432, Listen: protocol.ServeTLS, Target: "5432"}
	if p := f.plan(t, tls); !slices.Contains(p.Risks, protocol.ServeRiskCertificate) {
		t.Errorf("TLS: %+v", p)
	}
	f.status.CertDomains = nil
	if _, err := f.i.ServePlan(t.Context(), tls); codeOf(err) != protocol.CodeServeHTTPS {
		t.Errorf("TLS without a certificate: %v", err)
	}

	// One for an older name does not work, so the same target opens something.
	f = newFakeServe(t, `{"TCP":{"5432":{"TCPForward":"localhost:5432","TerminateTLS":"old.example.ts.net"}}}`)
	if p := f.plan(t, tls); !slices.Contains(p.Risks, protocol.ServeRiskTailnet) || !f.entries(t)[0].OtherName {
		t.Errorf("TLS for another name: %+v", p)
	}

	// They are refused as the others are.
	f = newFakeServe(t, "null")
	for _, c := range []protocol.ServeChange{
		{Listen: protocol.ServeTCP, Redirect: "https://a"},
		{Listen: protocol.ServeHTTP, Redirect: "https://a", Target: "3000"},
		{Listen: protocol.ServeHTTP, Redirect: "https://a/" + strings.Repeat("x", protocol.ServeMaxText)},
		{Listen: protocol.ServeHTTP, Target: "3000", ProxyProtocol: 1},
		{Listen: protocol.ServeTCP, Target: "3000", ProxyProtocol: 3},
		{Listen: protocol.ServeTCP, Target: "3000", ProxyProtocol: -1},
		{Listen: protocol.ServeTLS, Target: "unix:/run/a.sock"},
	} {
		c.Action, c.Port = protocol.ServeAdd, 81
		if _, err := f.i.ServePlan(t.Context(), c); codeOf(err) != protocol.CodeServeTarget {
			t.Errorf("%+v: %v", c, err)
		}
	}
	own := protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeTLS, Target: "127.1:1055"}
	if _, err := f.i.ServePlan(t.Context(), own); codeOf(err) != protocol.CodeServeOwnProxy {
		t.Errorf("a proxy with TLS: %v", err)
	}
	own = protocol.ServeChange{Action: protocol.ServeAdd, Port: 81, Listen: protocol.ServeTLS, Target: "3000", Path: "/a"}
	if _, err := f.i.ServePlan(t.Context(), own); codeOf(err) != protocol.CodeServeListen {
		t.Errorf("a path with TLS: %v", err)
	}
}

// One write replaces the entry, and nothing else changes.
func TestServeEdit(t *testing.T) {
	from := func(port uint16, host, path string) *protocol.ServeRef {
		return &protocol.ServeRef{Port: port, Host: host, Path: path}
	}
	for _, tt := range []struct {
		what   string
		change protocol.ServeChange
		want   func(sc *ipn.ServeConfig)
		risks  []string
	}{
		{
			// The port is on the internet and stays so. Options stay too.
			"the target", protocol.ServeChange{Port: 443, Path: "/", Listen: protocol.ServeHTTPS, Target: "3001", From: from(443, servePC, "/")},
			func(sc *ipn.ServeConfig) {
				sc.Web["pc.example.ts.net:443"].Handlers["/"].Proxy = "http://localhost:3001"
			},
			[]string{protocol.ServeRiskInternet, protocol.ServeRiskTailnet},
		},
		{
			"only the path", protocol.ServeChange{Port: 443, Path: "/app", Listen: protocol.ServeHTTPS, From: from(443, servePC, "/")},
			func(sc *ipn.ServeConfig) {
				all := sc.Web["pc.example.ts.net:443"].Handlers
				all["/app"] = all["/"]
				delete(all, "/")
			},
			[]string{protocol.ServeRiskInternet, protocol.ServeRiskTailnet},
		},
		{
			// Funnel was on for the old port, and does not move.
			"another port", protocol.ServeChange{Port: 8444, Path: "/old", Listen: protocol.ServeHTTPS, From: from(443, servePC, "/old")},
			func(sc *ipn.ServeConfig) {
				delete(sc.Web["pc.example.ts.net:443"].Handlers, "/old")
				sc.TCP[8444] = &ipn.TCPPortHandler{HTTPS: true}
				sc.Web["pc.example.ts.net:8444"] = &ipn.WebServerConfig{Handlers: map[string]*ipn.HTTPHandler{"/old": {Redirect: "301:https://example.com"}}}
			},
			[]string{protocol.ServeRiskTailnet},
		},
		{
			"over another one", protocol.ServeChange{Port: 443, Path: "/files/", Listen: protocol.ServeHTTPS, Text: "x", From: from(443, servePC, "/old")},
			func(sc *ipn.ServeConfig) {
				all := sc.Web["pc.example.ts.net:443"].Handlers
				all["/files/"] = &ipn.HTTPHandler{Text: "x"}
				delete(all, "/old")
			},
			[]string{protocol.ServeRiskInternet, protocol.ServeRiskTailnet, protocol.ServeRiskReplaces},
		},
		{
			"only the PROXY protocol", protocol.ServeChange{Port: 5432, Listen: protocol.ServeTCP, ProxyProtocol: 1, From: from(5432, "", "")},
			func(sc *ipn.ServeConfig) { sc.TCP[5432].ProxyProtocol = 1 },
			[]string{protocol.ServeRiskTailnet, protocol.ServeRiskElsewhere},
		},
	} {
		f := newFakeServe(t, serveMany)
		tt.change.Action = protocol.ServeEdit
		p := f.change(t, tt.change)
		want := decodeServe(t, serveMany)
		tt.want(&want)
		a, b := jsonOf(t, want), jsonOf(t, decodeServe(t, f.config))
		if a != b || f.writes != 1 {
			t.Errorf("%s, %d writes:\ngot  %s\nwant %s", tt.what, f.writes, b, a)
		}
		if !slices.Equal(p.Risks, tt.risks) {
			t.Errorf("%s: the risks are %q, want %q", tt.what, p.Risks, tt.risks)
		}
	}

	// The only entry of a port stays on the internet if its port stays.
	f := newFakeServe(t, `{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.example.ts.net:443":{"Handlers":{"/":{"Text":"x"}}}},
		"AllowFunnel":{"pc.example.ts.net:443":true}}`)
	edit := protocol.ServeChange{Action: protocol.ServeEdit, Port: 443, Listen: protocol.ServeHTTPS, Text: "y", From: from(443, servePC, "/")}
	if p := f.plan(t, edit); !slices.Contains(p.Risks, protocol.ServeRiskInternet) || !p.Opens[0].Internet {
		t.Errorf("the port stays: %+v", p)
	}
	edit.Port = 8443
	f.change(t, edit)
	if sc := decodeServe(t, f.config); len(sc.AllowFunnel) != 0 || len(sc.TCP) != 1 {
		t.Errorf("Funnel must not move to the new port: %s", f.config)
	}

	f = newFakeServe(t, serveMany)
	for _, tt := range []struct {
		c    protocol.ServeChange
		code string
	}{
		{protocol.ServeChange{Port: 1, Listen: protocol.ServeTCP, Target: "3000"}, protocol.CodeBadRequest},
		{protocol.ServeChange{Port: 1, Listen: protocol.ServeTCP, Target: "3000", From: from(2, "", "")}, protocol.CodeServeChanged},
		// tailscaled refuses another kind of connection on a port in one step.
		{protocol.ServeChange{Port: 5432, Listen: protocol.ServeHTTP, Target: "3000", From: from(5432, "", "")}, protocol.CodeServeListen},
		{protocol.ServeChange{Port: 8080, Listen: protocol.ServeHTTP, Target: "3000", From: from(5432, "", "")}, protocol.CodeServeFixed},
		{protocol.ServeChange{Port: 5432, Listen: protocol.ServeTCP, Target: "1055", From: from(5432, "", "")}, protocol.CodeServeOwnProxy},
		{protocol.ServeChange{Port: 443, Listen: protocol.ServeHTTPS, From: from(443, servePC, "/files/")}, protocol.CodeServeTarget},
		{protocol.ServeChange{Port: 82, Listen: protocol.ServeHTTP, From: from(5432, "", "")}, protocol.CodeServeTarget},
		// The sessions of other programs cannot even be named.
		{protocol.ServeChange{Port: 8080, Listen: protocol.ServeHTTP, Target: "3000", From: from(8080, servePC, "/")}, protocol.CodeServeChanged},
	} {
		tt.c.Action = protocol.ServeEdit
		if _, err := f.i.ServePlan(t.Context(), tt.c); codeOf(err) != tt.code {
			t.Errorf("%+v: %v, want %s", tt.c, err, tt.code)
		}
	}
}

// What is shown cut or cleaned must not be taken for the whole.
func TestServeSaysWhatIsShort(t *testing.T) {
	f := newFakeServe(t, `{"TCP":{"80":{"HTTP":true}},"Web":{"pc.example.ts.net:80":{"Handlers":{
		"/a":{"Text":"short"},"/b":{"Text":"two\nlines"},"/c":{"Text":"`+strings.Repeat("x", webMaxText+1)+`"}}}}}`)
	for n, e := range f.entries(t) {
		if e.Short != (n > 0) {
			t.Errorf("%s: %+v", e.Path, e)
		}
	}
	keep := protocol.ServeChange{
		Action: protocol.ServeEdit, Port: 81, Path: "/b", Listen: protocol.ServeHTTP,
		From: &protocol.ServeRef{Port: 80, Host: servePC, Path: "/b"},
	}
	f.change(t, keep)
	if got := decodeServe(t, f.config).Web["pc.example.ts.net:81"].Handlers["/b"].Text; got != "two\nlines" {
		t.Errorf("the text is %q", got)
	}
}

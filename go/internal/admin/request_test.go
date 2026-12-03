package admin

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	devicesAll = "GET /api/v2/tailnet/-/devices?fields=all"
	oneDevice  = `{"devices":[{"id":"1","nodeId":"nA","name":"a.example.ts.net","authorized":true}]}`
)

// Whatever is not a GET is a change, except for what is named here.
func TestEveryRequestSaysWhatItDoes(t *testing.T) {
	if len(endpoints) < 25 {
		t.Fatalf("only %d requests", len(endpoints))
	}
	for _, e := range endpoints {
		asks := e == getToken || e == tsCheckPolicy || e == hsCheckPolicy || e == tsPreviewPolicy
		if want := e.method != http.MethodGet && !asks; e.change != want {
			t.Errorf("%s %s: change is %v", e.method, e.path, e.change)
		}
	}
}

func TestReadOnlyIsDecidedHere(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	c.api.ok(devicesAll, oneDevice)
	if c.profile().Writable {
		t.Fatal("a new profile can change something")
	}
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	_, err := c.Preview(context.Background(), protocol.AdminChangeParams{
		Profile: c.id, Action: protocol.AdminDeviceDelete, Targets: []string{"nA"},
	})
	wantCode(t, err, protocol.CodeAdminReadOnly)
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	// Also if something in the layer goes wrong.
	_, err = s.write(context.Background(), tsDeleteDevice, request{args: []string{"nA"}})
	wantCode(t, err, protocol.CodeAdminReadOnly)
	if _, err = s.read(context.Background(), tsDeleteDevice, request{args: []string{"nA"}}); err == nil {
		t.Error("a change was sent as a read")
	}
	same(t, "requests", c.api.paths(), []string{devicesAll})
}

func TestTheSecretStaysAtItsServer(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	to := func(status int, place string) answer {
		return answer{status: status, header: map[string]string{"Location": place}}
	}
	for _, place := range []string{
		"https://evil.example/x", "http://api.tailscale.com/x", "https://api.tailscale.com:8443/x",
		"//evil.example/x", "https://user@api.tailscale.com/x",
	} {
		c.api.on(devicesAll, to(302, place))
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeAdminRedirect)
		if err == nil || !strings.Contains(err.Error(), "It was not followed") {
			t.Errorf("%s: %v", place, err)
		}
		same(t, place, c.api.paths(), []string{devicesAll})

		// sendTo checks it again by itself, if something in send goes wrong.
		u, err := url.Parse("https://api.tailscale.com/")
		if err == nil {
			u, err = u.Parse(place)
		}
		if err != nil {
			t.Fatal(err)
		}
		if u.User != nil {
			continue // the same server
		}
		s, err := c.session(c.id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.sendTo(context.Background(), tsDevices, request{}, u, apiToken)
		wantCode(t, err, protocol.CodeAdminRedirect)
		same(t, "sendTo "+place, c.api.paths(), []string(nil))
	}
	for _, addr := range c.direct {
		if addr != "api.tailscale.com:443" {
			t.Errorf("it connected to %s", addr)
		}
	}

	c.api.on(devicesAll, to(301, "/moved?a=1"))
	c.api.ok("GET /moved", oneDevice)
	if list, err := c.devices(true); err != nil || len(list.Devices) != 1 {
		t.Errorf("%+v, %v", list, err)
	}
	if last := c.api.last(t); last.path != "/moved?a=1" || last.auth != "Bearer "+apiToken {
		t.Errorf("%+v", last)
	}
	c.api.paths()
	c.api.on("GET /moved", to(302, "/moved"))
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeAdminRedirect)
	if n := len(c.api.paths()); n != maxRedirects+1 {
		t.Errorf("%d requests", n)
	}

	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	for status, unsure := range map[int]bool{303: true, 307: false} {
		c.api.on("DELETE /api/v2/device/nA", to(status, "/api/v2/device/nB"))
		_, err := s.write(context.Background(), tsDeleteDevice, request{args: []string{"nA"}})
		wantCode(t, err, protocol.CodeAdminRedirect)
		if f, ok := err.(*failure); !ok || f.unsure != unsure {
			t.Errorf("%d: %+v", status, err)
		}
		same(t, "a change is not followed", c.api.paths(), []string{"DELETE /api/v2/device/nA"})
	}
}

func TestNoSecretGetsOut(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken, Writable: true})
	c.api.on(devicesAll, answer{status: 403, body: `{"message":"no ` + apiToken + ` here\u001b[31m"}`})
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeAdminForbidden)
	if strings.Contains(err.Error(), "examplesecret") || !strings.Contains(err.Error(), "no *** here") ||
		strings.Contains(err.Error(), "\x1b") {
		t.Errorf("%q", err)
	}
	if strings.Contains(text(t, c.profile()), "examplesecret") || !c.profile().Secret {
		t.Errorf("%+v", c.profile())
	}
	c.api.ok("GET /api/v2/device/nA", `{"nodeId":"nA","name":"a"}`)
	c.api.on("POST /api/v2/device/nA/name", answer{status: 400, body: apiToken})
	c.change(protocol.AdminChangeParams{Action: protocol.AdminDeviceRename, Targets: []string{"nA"}, Value: "b"})
	found := 0
	err = filepath.Walk(c.dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		found++
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), "examplesecret") {
			t.Errorf("%s has the secret", path)
		}
		return err
	})
	if err != nil || found != 2 {
		t.Errorf("%d files, %v", found, err)
	}

	// Another server, and then no profile.
	p := protocol.AdminProfileParams{Profile: c.id, Name: "Test", Kind: kindToken, Tailnet: "T123CNTRL"}
	if _, err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	_, err = c.devices(false)
	wantCode(t, err, protocol.CodeAdminNoSecret)
	if _, err := c.SetSecret(c.id, "two words"); err == nil || strings.Contains(err.Error(), "two") {
		t.Errorf("%v", err)
	}
	if _, err := c.SetSecret(c.id, apiToken); err != nil {
		t.Fatal(err)
	}
	if all, err := c.Remove(c.id); err != nil || len(all.Profiles) != 0 {
		t.Errorf("%+v, %v", all, err)
	}
	if secret, _ := c.secrets.Get(c.id); secret != "" {
		t.Error("the secret of a removed profile is still there")
	}
}

func TestProfilesStayButSecretsDoNot(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth, ClientID: "kCLIENT1CNTRL", Writable: true})
	next := New(filepath.Dir(c.dir), c.host, []string{})
	all, err := next.Profiles()
	if err != nil || len(all.Profiles) != 1 || all.Lasting {
		t.Fatalf("%+v, %v", all, err)
	}
	if p := all.Profiles[0]; p.Secret || !p.Writable || p.ClientID != "kCLIENT1CNTRL" {
		t.Errorf("%+v", p)
	}
	_, err = next.Devices(context.Background(), protocol.AdminListParams{Profile: c.id})
	wantCode(t, err, protocol.CodeAdminNoSecret)
}

func TestOAuthTokens(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth, Writable: true})
	const getToken = "POST /api/v2/oauth/token"
	token := func(n string) answer {
		return answer{status: 200, body: `{"access_token":"tskey-access-` + n + `","expires_in":3600}`}
	}
	c.api.on(getToken, token("one"), token("two"), token("three"), token("four"))
	c.api.ok(devicesAll, oneDevice)
	refresh := func() string {
		t.Helper()
		if _, err := c.devices(true); err != nil {
			t.Fatal(err)
		}
		return c.api.last(t).auth
	}
	if auth := refresh(); auth != "Bearer tskey-access-one" {
		t.Errorf("%s", auth)
	}
	form := c.api.asked[0]
	if form.auth != "" || form.body != "client_id=kCLIENT1CNTRL&client_secret="+oauthSecret+"&grant_type=client_credentials" {
		t.Errorf("%+v", form)
	}
	c.later(58 * time.Minute)
	if auth := refresh(); auth != "Bearer tskey-access-one" {
		t.Errorf("too early: %s", auth)
	}
	c.later(90 * time.Second)
	if auth := refresh(); auth != "Bearer tskey-access-two" {
		t.Errorf("too late: %s", auth)
	}

	// It can become invalid before that. Then a read is sent again, once.
	c.api.paths()
	c.api.on(devicesAll, answer{status: 401}, answer{status: 200, body: oneDevice})
	if auth := refresh(); auth != "Bearer tskey-access-three" {
		t.Errorf("after 401: %s", auth)
	}
	same(t, "a read", c.api.paths(), []string{devicesAll, getToken, devicesAll})
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	c.api.on("DELETE /api/v2/device/nA", answer{status: 401})
	_, err = s.write(context.Background(), tsDeleteDevice, request{args: []string{"nA"}})
	wantCode(t, err, protocol.CodeAdminUnauthorized)
	same(t, "a change", c.api.paths(), []string{"DELETE /api/v2/device/nA"})

	c.api.on(getToken, answer{status: 403, body: `{"message":"bad client"}`})
	_, err = c.devices(true)
	wantCode(t, err, protocol.CodeAdminUnauthorized)
}

func TestAnswersAndTheirMeaning(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindToken})
	for _, tt := range []struct {
		status int
		code   string
	}{
		{401, protocol.CodeAdminUnauthorized}, {402, protocol.CodeAdminPlan}, {403, protocol.CodeAdminForbidden},
		{409, protocol.CodeAdminConflict}, {501, protocol.CodeAdminServer}, {418, protocol.CodeAdminUnclear},
	} {
		c.api.on("GET /api/v2/tailnet/-/devices", answer{status: tt.status, body: `{"message":"the reason"}`})
		_, err := c.devices(true)
		wantCode(t, err, tt.code)
		if !strings.Contains(err.Error(), "the reason") {
			t.Errorf("%d: %v", tt.status, err)
		}
	}
	for _, body := range []string{"", "[]", "<html>", `{"devices":1}`, "null"} {
		c.api.ok("GET /api/v2/tailnet/-/devices", body)
		_, err := c.devices(true)
		wantCode(t, err, protocol.CodeAdminUnclear)
	}

	// A wait that is too long is not waited for.
	c.api.paths()
	c.slept = nil
	c.api.on("GET /api/v2/tailnet/-/devices", answer{status: 429, header: map[string]string{"Retry-After": "42"}})
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeAdminLimited)
	if !strings.Contains(err.Error(), "42s") || len(c.slept) != 0 || len(c.api.paths()) != 1 {
		t.Errorf("%v, waited %v", err, c.slept)
	}
	c.api.on("GET /api/v2/tailnet/-/devices",
		answer{status: 429, header: map[string]string{"Retry-After": "2"}}, answer{status: 503},
		answer{status: 200, body: oneDevice})
	if _, err = c.devices(true); err != nil {
		t.Error(err)
	}
	same(t, "waits", c.slept, []time.Duration{2 * time.Second, time.Second})
	if n := len(c.api.paths()); n != maxAttempts {
		t.Errorf("%d requests", n)
	}
	c.slept = nil
	c.api.on("GET /api/v2/tailnet/-/devices", answer{cut: true})
	_, err = c.devices(true)
	wantCode(t, err, protocol.CodeAdminNoAnswer)
	same(t, "waits", c.slept, []time.Duration{firstDelay, 2 * firstDelay})
}

func TestTheScopeThatIsMissing(t *testing.T) {
	c := newConsole(t, protocol.AdminProfileParams{Kind: kindOAuth})
	c.api.ok("POST /api/v2/oauth/token", `{"access_token":"tskey-access-one"}`)
	c.api.on(devicesAll, answer{status: 403})
	_, err := c.devices(true)
	wantCode(t, err, protocol.CodeAdminForbidden)
	if !strings.Contains(err.Error(), "devices:core:read") {
		t.Errorf("%v", err)
	}
}

func TestMessagesOfAllServers(t *testing.T) {
	for body, want := range map[string]string{
		`{"message":"Tailscale"}`:        "Tailscale",
		recorded(t, "v029/node_missing"): "node not found",
		recorded(t, "v029/unauthorized"): "Unauthorized",
		recorded(t, "main/unauthorized"): "unauthorized",
		`{"title":"Not Found","status":404,"detail":"deleting user","errors":[{"message":"user not found"}]}`: "deleting user: user not found",
		"<html>a page</html>": "",
		"":                    "",
	} {
		if got := message([]byte(body)); got != want {
			t.Errorf("%s: %q, not %q", body, got, want)
		}
	}
}

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{
		" HTTP://Headscale.LAN:8080/ ":        "http://headscale.lan:8080",
		"https://example.com/headscale//":     "https://example.com/headscale",
		"http://[FD7A::1]:80":                 "http://[fd7a::1]:80",
		"https://[fd7a::1]/a%20b":             "https://[fd7a::1]/a%20b",
		"http://8.8.8.8":                      "http://8.8.8.8", // after a question
		"":                                    "",
		"headscale.lan":                       "",
		"ftp://headscale.lan":                 "",
		"https://me:secret@headscale.lan":     "",
		"https://headscale.lan/?a=1":          "",
		"https://headscale.lan/#a":            "",
		"https://headscale.lan/a/../b":        "",
		"https://":                            "",
		"https://me:secret@headscale.lan\x7f": "",
	} {
		got, err := checkURL(in)
		if got != want || (err == nil) != (want != "") || err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, host := range []string{
		"localhost", "127.0.0.1", "::1", "10.1.2.3", "172.16.0.1", "192.168.0.1", "169.254.1.1", "100.64.0.1",
		"100.127.255.255", "fd7a:115c:a1e0::1", "fe80::1", "headscale", "pc.local", "x.example.ts.net", "nas.lan.",
		"a.home.arpa", "a.internal", "::ffff:10.0.0.1",
	} {
		if !private(host) {
			t.Errorf("%s is not private", host)
		}
	}
	for _, host := range []string{
		"", "8.8.8.8", "100.63.0.1", "100.128.0.1", "172.32.0.1", "example.com", "ts.net", "local.example.com",
		"2001:db8::1", "134744072", "0x08080808", "8.8.2056",
	} {
		if private(host) {
			t.Errorf("%s is private", host)
		}
	}
	if !loopback("127.8.0.1") || !loopback("localhost") || loopback("localhost.example.com") || loopback("192.168.0.1") {
		t.Error("loopback")
	}
}

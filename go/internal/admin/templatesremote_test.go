package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Everything here is a fake: the published set is the fake server of the
// profile, and the dial of the test sends every address to it.

const publishedAt = "https://templates.example/set/index.json"

// publish makes the fake server answer with own-devices in a higher version.
func publish(t *testing.T, c *console) {
	t.Helper()
	raw := ownDevices(t, 2)
	sum := sha256.Sum256(raw)
	c.api.ok("GET /set/index.json", `{"schema":1,"templates":[{"id":"own-devices","file":"own-devices.json","version":2,"sha256":"`+
		hex.EncodeToString(sum[:])+`"}]}`)
	c.api.ok("GET /set/own-devices.json", string(raw))
}

func ownDevices(t *testing.T, version int) []byte {
	t.Helper()
	raw, err := os.ReadFile("../policy/templates/own-devices.json")
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.Replace(string(raw), `"version": 1`, `"version": `+string(rune('0'+version)), 1))
}

func (c *console) templatesNow() protocol.AdminPolicyTemplates {
	c.t.Helper()
	out, err := c.PolicyTemplates(protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *console) template(id string) *protocol.AdminPolicyTemplate {
	all := c.templatesNow().Templates
	if n := slices.IndexFunc(all, func(t protocol.AdminPolicyTemplate) bool { return t.ID == id }); n >= 0 {
		return &all[n]
	}
	return nil
}

func TestTemplatesAreNotDownloadedUnlessAsked(t *testing.T) {
	c := policyConsole(t, "")
	c.templatesURL = publishedAt
	publish(t, c)
	c.templatesNow()
	_, _ = c.PolicyModel(protocol.AdminPolicyParams{Profile: c.id, Text: "{}"})
	if got := c.templatesNow(); got.Remote != nil || c.template("own-devices").Downloaded {
		t.Errorf("%+v", got.Remote)
	}
	if len(c.direct) != 0 || len(c.host.via) != 0 {
		t.Errorf("it connected: %v %v", c.direct, c.host.via)
	}
}

func TestDownloadedTemplatesAreOnlyData(t *testing.T) {
	c := policyConsole(t, "")
	c.templatesURL = publishedAt
	publish(t, c)
	got, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err != nil || got.Newer != 1 || got.Added != 0 || len(got.Skipped) != 0 || got.NotKept != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, a := range c.api.asked {
		if a.auth != "" || a.header.Get("Authorization") != "" {
			t.Errorf("the secret went with %s", a.path)
		}
	}
	if !slices.Contains(c.direct, "templates.example:443") {
		t.Errorf("%v", c.direct)
	}
	list := c.templatesNow()
	if one := c.template("own-devices"); one == nil || !one.Downloaded || one.Version != 2 {
		t.Fatalf("%+v", one)
	}
	if len(list.Templates) != 20 || list.Remote == nil || list.Remote.UpdatedAt == 0 || list.Remote.Used != 1 || list.Remote.Error != "" {
		t.Errorf("%d: %+v", len(list.Templates), list.Remote)
	}
	// It makes a text, and a text is not saved by it.
	plan := c.plan(protocol.AdminPolicyPlanParams{Text: "{\n}\n", Template: "own-devices"})
	if len(plan.Problems) != 0 || plan.Text == "" || plan.Diff == nil {
		t.Errorf("%+v", plan)
	}
	for _, p := range c.api.paths() {
		if strings.HasPrefix(p, "POST") || strings.HasPrefix(p, "PUT") {
			t.Errorf("it changed something: %s", p)
		}
	}
	// A new layer finds the kept set, checked again.
	again := New(filepath.Dir(c.dir), c.host, []string{})
	again.templatesURL = publishedAt
	kept, err := again.PolicyTemplates(protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err != nil || kept.Remote == nil || kept.Remote.Used != 1 {
		t.Errorf("%+v, %v", kept.Remote, err)
	}
}

func TestDownloadFailureIsShownAndKeepsTheOthers(t *testing.T) {
	c := policyConsole(t, "")
	c.templatesURL = publishedAt
	c.api.on("GET /set/index.json", answer{status: 500, body: "boom"})
	_, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("the error is %v", err)
	}
	list := c.templatesNow()
	if len(list.Templates) != 20 || list.Remote == nil || !strings.Contains(list.Remote.Error, "500") || list.Remote.UpdatedAt != 0 {
		t.Errorf("%d: %+v", len(list.Templates), list.Remote)
	}
	// A page that is not an index.
	c.api.ok("GET /set/index.json", "<html>")
	_, err = c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err == nil || !strings.Contains(err.Error(), "index.json") {
		t.Errorf("the error is %v", err)
	}
	// After a good set, a failure leaves it as it was.
	publish(t, c)
	if _, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id}); err != nil {
		t.Fatal(err)
	}
	c.api.on("GET /set/index.json", answer{status: 503, body: "later"})
	if _, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id}); err == nil {
		t.Fatal("no error")
	}
	if one := c.template("own-devices"); !one.Downloaded || c.templatesNow().Remote.Error == "" {
		t.Errorf("%+v", c.templatesNow().Remote)
	}
}

func TestOneBadFileIsSkippedWithItsReason(t *testing.T) {
	c := policyConsole(t, "")
	c.templatesURL = publishedAt
	good := ownDevices(t, 2)
	sum := sha256.Sum256(good)
	c.api.ok("GET /set/index.json", `{"schema":1,"templates":[
		{"id":"own-devices","file":"own-devices.json","version":2,"sha256":"`+hex.EncodeToString(sum[:])+`"},
		{"id":"lock-down","file":"lock-down.json","version":2,"sha256":"`+strings.Repeat("a", 64)+`"}]}`)
	c.api.ok("GET /set/own-devices.json", string(good))
	c.api.ok("GET /set/lock-down.json", "{}")
	got, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id})
	if err != nil || got.Newer != 1 || len(got.Skipped) != 1 || got.Skipped[0].File != "lock-down.json" || got.Skipped[0].Reason == "" {
		t.Errorf("%+v, %v", got, err)
	}
	if one := c.template("lock-down"); one == nil || one.Downloaded {
		t.Error("the bad file replaced the built-in one")
	}
}

func TestDownloadGoesTheWayOfTheProfile(t *testing.T) {
	// Through an account: never a direct connection.
	c := policyConsole(t, "")
	c.templatesURL = publishedAt
	publish(t, c)
	c.host.set(protocol.Account{ID: "one"})
	if _, err := c.Save(protocol.AdminProfileParams{Profile: c.id, Name: "Test", Kind: kindToken, Via: "one", Writable: true}); err != nil {
		t.Fatal(err)
	}
	c.Console.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Error("it connected directly")
		return nil, net.ErrClosed
	}
	if _, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.host.via, "one templates.example:443") {
		t.Errorf("%v", c.host.via)
	}

	// With a proxy set up for the layer, a profile on this computer (which
	// itself is reached directly) still goes through it for a public address.
	d := newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale, URL: "http://127.0.0.1:8080"})
	d.templatesURL = publishedAt
	d.environ = []string{"HTTPS_PROXY=http://proxy.lan:3128"}
	var dialed []string
	d.Console.dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		dialed = append(dialed, addr)
		return nil, net.ErrClosed
	}
	_, err := d.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: d.id})
	if err == nil || !slices.Equal(dialed, []string{"proxy.lan:3128"}) {
		t.Errorf("%v, %v", err, dialed)
	}
}

func TestDownloadOnlyOverHTTPSAndFollowsNothing(t *testing.T) {
	c := policyConsole(t, "")
	c.templatesURL = "http://templates.example/set/index.json"
	if _, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id}); err == nil {
		t.Error("http was used")
	}
	c.templatesURL = publishedAt
	c.api.on("GET /set/index.json", answer{status: 302, header: map[string]string{"Location": "https://elsewhere.example/x"}})
	if _, err := c.PolicyTemplatesUpdate(context.Background(), protocol.AdminPolicyTemplatesParams{Profile: c.id}); err == nil {
		t.Error("a redirect was taken")
	}
	if len(c.direct) != 0 && slices.Contains(c.direct, "elsewhere.example:443") {
		t.Error("it went to the other place")
	}
}

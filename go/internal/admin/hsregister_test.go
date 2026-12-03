package admin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	waitingKey = "hskey-authreq-hVdrWB37PIjSteb2J2yw0qr0"
	oldWaiting = "AbCdEfGh_jKlMnOp-rStUvWx"
	carol      = `{"users":[{"id":"4","name":"carol2"},{"id":"5","name":"dave"}]}`
)

// The good ones are those of Android's RegistrationAndPolicyTest.kt, except
// for a link with something after its path.
func TestWhatARegistrationLinkSays(t *testing.T) {
	for in, want := range map[string]registration{
		waitingKey:              {key: waitingKey},
		" " + oldWaiting + "\n": {key: oldWaiting},
		"https://HS.example.com/register/" + waitingKey:                                     {waitingKey, "https://hs.example.com"},
		"https://hs.example.com/register/confirm/" + waitingKey:                             {waitingKey, "https://hs.example.com"},
		"http://headscale.lan:8080/hs/register/" + oldWaiting:                               {oldWaiting, "http://headscale.lan:8080/hs"},
		"http://[fd7a::1]:8080/register/" + oldWaiting:                                      {oldWaiting, "http://[fd7a::1]:8080"},
		"headscale auth register --auth-id " + waitingKey + " --user alice":                 {key: waitingKey},
		"headscale nodes register --user alice --key " + oldWaiting:                         {key: oldWaiting},
		"To authenticate, visit:\n\n\thttps://hs.example.com/register/" + waitingKey + "\n": {waitingKey, "https://hs.example.com"},
	} {
		if got, err := readWaiting(in); err != nil || got != want {
			t.Errorf("%q: %+v, %v", in, got, err)
		}
	}
	link := "https://hs.example.com/register/" + waitingKey
	for _, in := range []string{
		"", "hello", "https://hs.example.com/admin", "https://hs.example.com/register/short",
		"https://hs.example.com/register/hskey-authreq-tooshort", waitingKey + "A", "hskey-auth-" + oldWaiting,
		link + "?x=1", link + "#x", link + "/more", link + " " + link, link + "%20", "see " + link,
		"https://me:secret@hs.example.com/register/" + waitingKey, "ftp://hs.example.com/register/" + waitingKey,
		"https:///register/" + waitingKey, "https://hs.example.com/a/../register/" + waitingKey + "\x00",
		"https://hs.exаmple.com/register/" + waitingKey, // a Cyrillic letter
		"headscale nodes register --key " + oldWaiting + " --key " + oldWaiting,
		"rm -rf x; headscale nodes register --key " + oldWaiting, strings.Repeat(" ", maxLink) + waitingKey,
	} {
		if got, err := readWaiting(in); err == nil {
			t.Errorf("%q: %+v", in, got)
		} else if strings.Contains(err.Error(), waitingKey) || strings.Contains(err.Error(), oldWaiting) {
			t.Errorf("the key is in the error: %v", err)
		}
	}
	for other, want := range map[string]bool{
		"http://headscale.lan:8080": true, "http://HEADSCALE.lan:8080/": true, "http://headscale.lan": false,
		"https://headscale.lan:8080": false, "http://headscale.lan:8080/hs": false, "http://other.lan:8080": false,
	} {
		if sameAddress(headscaleAt, other) != want {
			t.Errorf("%s: %v", other, !want)
		}
	}
}

func register(link, user string) protocol.AdminChangeParams {
	return protocol.AdminChangeParams{Action: protocol.AdminDeviceRegister, Register: &protocol.AdminRegister{Link: link, User: user}}
}

func (c *console) posts() (out []asked) {
	c.api.mu.Lock()
	defer c.api.mu.Unlock()
	for _, a := range c.api.asked {
		if a.method == "POST" {
			out = append(out, a)
		}
	}
	return out
}

// noKey looks at what an answer, an error or the journal says.
func (c *console) noKey(all ...any) {
	c.t.Helper()
	for _, v := range append(all, c.Journal()) {
		if s := text(c.t, v); strings.Contains(s, waitingKey) || strings.Contains(s, oldWaiting) ||
			strings.Contains(s, strings.TrimPrefix(waitingKey, newKeyPrefix)) {
			c.t.Errorf("the key is in %s", s)
		}
	}
}

func TestRegistersADeviceOfHeadscale(t *testing.T) {
	for _, tt := range []struct{ version, key, path, body string }{
		{"v0.29.4", waitingKey, "/api/v1/auth/register", `{"authId":"` + waitingKey + `","user":"carol2"}`},
		{"dev", waitingKey, "/api/v1/auth/register", `{"authId":"` + waitingKey + `","user":"carol2"}`},
		{"v0.28.0", oldWaiting, "/api/v1/node/register?key=" + oldWaiting + "&user=carol2", `{}`},
		{"0.25", oldWaiting, "/api/v1/node/register?key=" + oldWaiting + "&user=carol2", `{}`},
	} {
		c := headscaleOf(t, tt.version)
		c.api.ok("GET /api/v1/user", carol)
		c.api.ok("POST "+strings.Split(tt.path, "?")[0], recorded(t, "v029/register"))
		preview := c.preview(register(headscaleAt+"/register/"+tt.key, "4"))
		if len(c.posts()) != 0 {
			t.Errorf("%s: something was sent before the yes", tt.version)
		}
		same(t, tt.version, preview.Targets, []protocol.AdminPlanned{{
			Name: headscaleAt, After: []string{"carol2"}, Warnings: warnings(protocol.AdminWarnAnyDevice),
			Register: &protocol.AdminRegistering{
				Server: headscaleAt, Link: headscaleAt, Key: "…" + tt.key[len(tt.key)-8:], User: "carol2",
			},
		}})
		done := c.apply(preview.Plan)
		same(t, tt.version, done.Results, []protocol.AdminResult{{
			Name: headscaleAt, Result: protocol.AdminDone, Device: "disposable-1, 100.64.0.3, fd7a:115c:a1e0::3",
		}})
		if all := c.posts(); len(all) != 1 || all[0].path != tt.path || all[0].body != tt.body {
			t.Errorf("%s: %+v", tt.version, all)
		}
		if _, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: preview.Plan}); err == nil {
			t.Error("a plan can be used twice")
		}
		if e := c.Journal().Entries; len(e) != 1 || e[0].ID != "3" || e[0].After != "carol2" || e[0].Target != headscaleAt {
			t.Errorf("%+v", e)
		}
		c.noKey(preview, done)
	}
}

func TestTheQuestionNamesTheServerOfTheLink(t *testing.T) {
	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/user", carol)
	for link, want := range map[string]string{
		waitingKey: protocol.AdminWarnAnyServer,
		"https://other.example.com/register/" + waitingKey: protocol.AdminWarnOtherServer,
		headscaleAt + "/hs/register/" + waitingKey:         protocol.AdminWarnOtherServer,
	} {
		for _, p := range []protocol.AdminChangeParams{
			register(link, "4"),
			{Action: protocol.AdminDeviceRefuse, Register: &protocol.AdminRegister{Link: link}},
		} {
			planned := c.preview(p).Targets[0]
			same(t, link, planned.Warnings, warnings(want, protocol.AdminWarnAnyDevice))
			if planned.Register.Server != headscaleAt || (planned.Register.Link == "") != (link == waitingKey) ||
				(planned.Register.User == "") != (p.Action == protocol.AdminDeviceRefuse) {
				t.Errorf("%s: %+v", link, planned.Register)
			}
		}
	}
	for _, a := range c.api.asked {
		if a.host != "headscale.lan:8080" {
			t.Errorf("%+v", a)
		}
	}
}

func TestWhatCannotBeRegistered(t *testing.T) {
	for name, tt := range map[string]struct {
		version, users string
		p              protocol.AdminChangeParams
		code           string
	}{
		"an old key":   {"v0.29.4", carol, register(oldWaiting, "4"), protocol.CodeAdminUnsupported},
		"a new key":    {"v0.28.0", carol, register(waitingKey, "4"), protocol.CodeAdminUnsupported},
		"refuse it":    {"v0.28.0", carol, protocol.AdminChangeParams{Action: protocol.AdminDeviceRefuse, Register: &protocol.AdminRegister{Link: oldWaiting}}, protocol.CodeAdminUnsupported},
		"no name":      {"v0.29.4", `{"users":[{"id":"4","email":"carol@example.com"}]}`, register(waitingKey, "4"), protocol.CodeAdminUnsupported},
		"two of them":  {"v0.29.4", `{"users":[{"id":"4","name":"carol"},{"id":"5","name":"Carol"}]}`, register(waitingKey, "4"), protocol.CodeAdminUnsupported},
		"not all":      {"v0.29.4", `{"users":[{"id":"4","name":"carol"},7]}`, register(waitingKey, "4"), protocol.CodeAdminUnsupported},
		"another name": {"v0.29.4", `{"users":[{"id":"4","name":"ca‮rol"}]}`, register(waitingKey, "4"), protocol.CodeAdminUnsupported},
	} {
		c := headscaleOf(t, tt.version)
		c.api.ok("GET /api/v1/user", tt.users)
		tt.p.Profile = c.id
		_, err := c.Preview(context.Background(), tt.p)
		if codeOf(err) != tt.code {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil {
			c.noKey(err.Error())
		}
		if len(c.posts()) != 0 {
			t.Errorf("%s: it was sent", name)
		}
	}
	c := headscaleOf(t, "v0.29.4")
	c.api.ok("GET /api/v1/user", carol)
	if out := c.preview(register(waitingKey, "9")); out.Plan != "" || out.Targets[0].Skip != protocol.AdminSkipGone {
		t.Errorf("%+v", out)
	}
	plan := c.preview(register(waitingKey, "4")).Plan
	c.api.ok("GET /api/v1/user", `{"users":[{"id":"4","name":"eve"}]}`)
	if r := c.apply(plan).Results[0]; r.Result != protocol.AdminNotSent || len(c.posts()) != 0 {
		t.Errorf("the user has another name since the question: %+v", r)
	}
	for _, p := range []protocol.AdminChangeParams{
		register(waitingKey, ""), register("hello", "4"), {Action: protocol.AdminDeviceRegister},
		{Action: protocol.AdminDeviceRefuse, Register: &protocol.AdminRegister{Link: waitingKey, User: "4"}},
	} {
		if _, err := checkChange(&p); err == nil {
			t.Errorf("%+v", p.Register)
		}
	}
}

// Headscale can let a device in, and then fail with its routes.
func TestALostRegistrationIsUnknown(t *testing.T) {
	const request = "POST /api/v1/auth/register"
	fail := func(status int, words string) answer {
		return answer{status: status, body: `{"code":2,"message":"` + words + `"}`}
	}
	changed := func(old, new string) answer {
		return answer{status: 200, body: strings.ReplaceAll(recorded(t, "v029/register"), old, new)}
	}
	for name, tt := range map[string]struct {
		answer answer
		want   string
		device bool
	}{
		"no answer":       {answer{cut: true}, protocol.AdminUnknown, false},
		"no such key":     {answer{status: 500, body: recorded(t, "v029/register_again")}, protocol.AdminFailed, false},
		"routes":          {fail(500, "auto approving routes: not found"), protocol.AdminUnknown, false},
		"a device's name": {fail(500, "routes of x: node not found in registration cache"), protocol.AdminUnknown, false},
		"the key itself":  {fail(500, "saving "+waitingKey), protocol.AdminUnknown, false},
		"a gateway":       {fail(503, "node not found in registration cache"), protocol.AdminUnknown, false},
		"refused":         {fail(403, "no, "+waitingKey), protocol.AdminFailed, false},
		"a web page":      {answer{status: 200, body: "<html>"}, protocol.AdminUnknown, false},
		"nothing":         {answer{status: 200, body: "{}"}, protocol.AdminUnknown, false},
		"another user":    {changed("carol2", "dave"), protocol.AdminUnknown, true},
		"no user":         {changed(`"user"`, `"other"`), protocol.AdminUnknown, true},
		"a tag":           {changed(`"tags":[]`, `"tags":["tag:a"]`), protocol.AdminUnknown, true},
	} {
		c := headscaleOf(t, "v0.29.4")
		c.api.ok("GET /api/v1/user", carol)
		c.api.on(request, tt.answer, answer{status: 200, body: recorded(t, "v029/register")})
		done := c.apply(c.preview(register(waitingKey, "4")).Plan)
		if r := done.Results[0]; r.Result != tt.want || r.Error == "" || (r.Device != "") != tt.device {
			t.Errorf("%s: %+v", name, r)
		}
		if n := len(c.posts()); n != 1 {
			t.Errorf("%s: it was sent %d times", name, n)
		}
		if e := c.Journal().Entries[0]; e.Result != tt.want {
			t.Errorf("%s: the journal says %+v", name, e)
		}
		c.noKey(done)
	}
	// The key of an older one has no prefix that would hide it, also not the
	// part of it that is left in a long text.
	c := headscaleOf(t, "v0.28.0")
	c.api.ok("GET /api/v1/user", carol)
	c.api.on("POST /api/v1/node/register", fail(500, strings.Repeat("x", maxText-35)+" "+oldWaiting))
	done := c.apply(c.preview(register(oldWaiting, "4")).Plan)
	if s := text(t, done); strings.Contains(s, oldWaiting[:4]) || !strings.Contains(s, "***") {
		t.Errorf("a part of the key is in %s", s)
	}
	c.noKey(done)
}

func TestRefusesADevice(t *testing.T) {
	const request = "POST /api/v1/auth/reject"
	for name, tt := range map[string]struct {
		answer answer
		want   string
	}{
		"yes":         {answer{status: 200, body: "{}"}, protocol.AdminDone},
		"not waiting": {answer{status: 404, body: recorded(t, "main/v1_reject_missing")}, protocol.AdminFailed},
		"no answer":   {answer{cut: true}, protocol.AdminUnknown},
		"an error":    {answer{status: 500, body: `{"code":2,"message":"` + waitingKey + `"}`}, protocol.AdminUnknown},
	} {
		c := headscaleOf(t, "v0.29.4")
		c.api.on(request, tt.answer)
		p := protocol.AdminChangeParams{Action: protocol.AdminDeviceRefuse, Register: &protocol.AdminRegister{Link: waitingKey}}
		done := c.apply(c.preview(p).Plan)
		if done.Results[0].Result != tt.want {
			t.Errorf("%s: %+v", name, done)
		}
		all := c.posts()
		if len(all) != 1 || all[0].path != strings.TrimPrefix(request, "POST ") || all[0].body != `{"authId":"`+waitingKey+`"}` {
			t.Errorf("%s: %+v", name, all)
		}
		if slices.ContainsFunc(c.api.asked, func(a asked) bool { return a.path == "/api/v1/user" }) {
			t.Error("nobody needs the users for it")
		}
		c.noKey(done)
	}
}

package admin

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	serverDevices = `{"devices":[
		{"nodeId":"nMe","name":"me.x","user":"me@example.com","addresses":["fd7a:115c:a1e0::1","100.64.0.1"]},
		{"nodeId":"nTag","name":"tag.x","user":"me@example.com","tags":["tag:a"],"addresses":["100.64.0.7"]},
		{"nodeId":"nOther","name":"other.x","user":"other@example.com","addresses":["100.64.0.2"]}]}`
	serverUsers = `{"users":[{"id":"u1","loginName":"me@example.com","type":"member"},
		{"id":"u2","loginName":"other@example.com","type":"member"}]}`
	all    = `{"matches":[{"users":["*"],"ports":["*:*"],"lineNumber":4}]}`
	nobody = `{"matches":[]}`
)

func askedFor(kind, subject string) string {
	return previewACL + "?" + url.Values{"type": {kind}, "previewFor": {subject}}.Encode()
}

var (
	askMe  = askedFor("user", "me@example.com")
	ask22  = askedFor("ipport", "100.64.0.1:22")
	ask443 = askedFor("ipport", "100.64.0.1:443")
)

func me() protocol.Account {
	return protocol.Account{
		ID: "one", Name: "Home", State: "Running", User: "me@example.com", Prefs: &protocol.Prefs{},
		Self: &protocol.Node{ID: "nMe", IPs: []string{"100.64.0.1"}},
	}
}

func is(body string) answer { return answer{status: 200, body: body} }

// serverConsole has this computer, and a server that always says the same.
func serverConsole(t *testing.T) *console {
	c := policyConsole(t, "")
	c.host.set(me())
	c.api.ok(devicesAll, serverDevices)
	c.api.ok("GET /api/v2/tailnet/-/users", serverUsers)
	c.api.ok(previewACL, all)
	return c
}

// asksOf are the questions that were sent, with their texts, and then they
// are forgotten.
func (c *console) asksOf() (out []string) {
	for _, a := range c.all() {
		if a.method == "POST" && strings.HasPrefix(a.path, "/api/v2/tailnet/-/acl/preview") {
			text := map[string]string{oldPolicy: "old", newPolicy: "new"}[a.body]
			out = append(out, a.method+" "+a.path+" "+text)
		}
	}
	c.api.paths()
	return out
}

func (c *console) warnings(review string) []string {
	c.t.Helper()
	return codes(c.preview(saveOf(review)).Targets[0])
}

func (c *console) afterSave(review string) protocol.AdminPolicyServer {
	c.t.Helper()
	out, err := c.PolicyAfter(context.Background(), protocol.AdminPolicyAfterParams{Profile: c.id, Review: review})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func whys(s protocol.AdminPolicyServer) (out []string) {
	for _, r := range s.Reasons {
		out = append(out, r.Code)
	}
	return out
}

func TestOnlyThisComputerIsAskedAboutWithBothTexts(t *testing.T) {
	c := serverConsole(t)
	rev := c.read().Rev
	same(t, "reading asks", c.asksOf(), nil)
	r := c.review(newPolicy, rev)
	same(t, "the review asks", c.asksOf(), []string{
		askMe + " old", askMe + " new", ask22 + " old", ask22 + " new", ask443 + " old", ask443 + " new",
	})
	if r.Server.Result != protocol.AdminPolicyServerSame || len(r.Server.Asks) != 3 || r.Server.Reasons != nil || r.Server.Rev != "" {
		t.Errorf("%+v", r.Server)
	}
	// The server says that all stays, and the text says that this computer
	// loses something. Each has its own answer.
	if r.Lockout.Outcome != string(policy.Lost) {
		t.Errorf("%+v", r.Lockout)
	}
	p := c.preview(saveOf(r.Review))
	codes := codes(p.Targets[0])
	if !slices.Contains(codes, protocol.AdminWarnPolicyLost) || slices.Contains(codes, protocol.AdminWarnPolicyServerLost) ||
		slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) {
		t.Errorf("%v", codes)
	}
	// The question names what is sent after the save.
	n := slices.IndexFunc(p.Targets[0].Warnings, func(w protocol.AdminWarning) bool { return w.Code == protocol.AdminWarnPolicyServerAfter })
	if n < 0 || p.Targets[0].Warnings[n].Account != "me@example.com, 100.64.0.1:22, 100.64.0.1:443" {
		t.Errorf("%+v", p.Targets[0].Warnings)
	}
	same(t, "the question asks", c.asksOf(), nil)

	// Nothing that cannot be saved is sent for this.
	c.api.ok(checkACL, `{"message":"no"}`)
	if r := c.review(newPolicy, rev); r.Server != nil || r.Review != "" {
		t.Errorf("%+v", r)
	}
	if r := c.review(oldPolicy, rev); r.Server != nil {
		t.Errorf("%+v", r.Server)
	}
	same(t, "a refused and an unchanged text ask", c.asksOf(), nil)
}

func TestTheServersAnswersAreCompared(t *testing.T) {
	for name, tc := range map[string]struct {
		asked       string
		before, now string
		result      string
		lost        string
		gained      string
		warning     string
	}{
		"a device": {
			askMe, `{"matches":[{"users":["x"],"ports":["other@example.com:22,80"]}]}`,
			`{"matches":[{"users":["x"],"ports":["other@example.com:80"]}]}`,
			"lost", `{"devices":[{"name":"other.x","ports":"22","both":"80"}]}`, "null", protocol.AdminWarnPolicyServerLost,
		},
		"nobody can connect": {
			ask22, all, nobody, "lost",
			`{"devices":[{"name":"me.x","ports":"22"},{"name":"other.x","ports":"22"},{"name":"tag.x","ports":"22"}],"wildcard":"22"}`,
			"null", protocol.AdminWarnPolicyServerLost,
		},
		// Android says that nothing is lost here.
		"all but not *": {
			askMe, all, `{"matches":[{"users":["x"],"ports":["autogroup:member:*","autogroup:tagged:*"]}]}`,
			"lost", `{"wildcard":"*"}`, "null", protocol.AdminWarnPolicyServerLost,
		},
		"what is not a device": {
			ask443, `{"matches":[{"users":["autogroup:\nshared"],"ports":["x"]}]}`, nobody,
			"lost", `{"words":["autogroup: shared"]}`, "null", protocol.AdminWarnPolicyServerLost,
		},
		"everybody can connect": {
			ask443, nobody, `{"matches":[{"users":["other@example.com"],"ports":["x"]}]}`,
			"wider", "null", `{"devices":[{"name":"other.x","ports":"443"}]}`, protocol.AdminWarnPolicyServerWider,
		},
		"less and more": {
			ask443, `{"matches":[{"users":["tag:a"],"ports":["x"]}]}`, `{"matches":[{"users":["other@example.com"],"ports":["x"]}]}`,
			"lost", `{"devices":[{"name":"tag.x","ports":"443"}]}`, `{"devices":[{"name":"other.x","ports":"443"}]}`,
			protocol.AdminWarnPolicyServerWider,
		},
		"the same in other words": {
			askMe, `{"matches":[{"users":["x"],"ports":["autogroup:tagged:22"]}]}`,
			`{"matches":[{"users":["x"],"ports":["tag:a:22"]}]}`, "same", "null", "null", "",
		},
	} {
		c := serverConsole(t)
		c.api.on(tc.asked, is(tc.before), is(tc.now))
		r := c.review(newPolicy, c.read().Rev)
		n := slices.IndexFunc(r.Server.Asks, func(a protocol.AdminPolicyServerAsk) bool { return askedFor(a.Ask, a.For) == tc.asked })
		got := r.Server.Asks[n]
		if r.Server.Result != tc.result || got.Result != tc.result || text(t, got.Lost) != tc.lost || text(t, got.Gained) != tc.gained {
			t.Errorf("%s: %s", name, text(t, r.Server))
		}
		if got.Rewritten != (tc.result == "same") {
			t.Errorf("%s: rewritten is %t", name, got.Rewritten)
		}
		codes := c.warnings(r.Review)
		if tc.warning != "" && !slices.Contains(codes, tc.warning) || slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) {
			t.Errorf("%s: %v", name, codes)
		}
		// What our own calculation says does not depend on it.
		if !slices.Contains(codes, protocol.AdminWarnPolicyLost) {
			t.Errorf("%s: the local warning is gone: %v", name, codes)
		}
	}
}

// Whatever is missing from the answer, it must not look as if nothing changed.
func TestAnAnswerThatIsNotCompleteIsUnknown(t *testing.T) {
	refused := answer{status: 403, body: `{"message":"REASON"}`}
	long := `{"matches":[{"users":["` + strings.Repeat("x", maxServerSize+1) + `"],"ports":["x"]}]}`
	var words []string
	for n := range maxServerWords + 1 {
		words = append(words, fmt.Sprintf("u%d@example.com", n))
	}
	many := `{"matches":[{"users":` + text(t, words) + `,"ports":["x"]}]}`
	off, unsure := me(), me()
	off.Self, off.State = nil, ""
	unsure.Self = &protocol.Node{ID: "nElsewhere"}
	for name, tc := range map[string]struct {
		set   func(c *console)
		error string // of the question about port 443
		why   string
	}{
		"the first text":    {func(c *console) { c.api.on(ask443, refused) }, "REASON", ""},
		"only the new text": {func(c *console) { c.api.on(ask443, is(all), refused) }, "REASON", ""},
		"no connection":     {func(c *console) { c.api.on(ask443, answer{cut: true}) }, "EOF", ""},
		"unclear":           {func(c *console) { c.api.on(ask443, is(all), is(`{}`)) }, "understood", ""},
		"a part is missing": {func(c *console) { c.api.on(ask443, is(all), is(`{"matches":[{"users":[],"ports":["x"]}]}`)) }, "understood", ""},
		"an empty word":     {func(c *console) { c.api.on(ask443, is(all), is(`{"matches":[{"users":[""],"ports":["x"]}]}`)) }, "understood", ""},
		"another question":  {func(c *console) { c.api.on(ask443, is(all), is(`{"type":"user","matches":[]}`)) }, "understood", ""},
		"too long":          {func(c *console) { c.api.ok(ask443, long) }, "too long", ""},
		"too many":          {func(c *console) { c.api.ok(ask443, many) }, "too long", ""},
		"no devices":        {func(c *console) { c.api.on(devicesAll, refused) }, "", protocol.AdminPolicyWhyDevices},
		"not all devices":   {func(c *console) { c.host.set(unsure); c.api.ok(devicesAll, `{"devices":[null]}`) }, "", protocol.AdminPolicyWhyDevices},
		"an account is off": {func(c *console) { c.host.set(me(), off) }, "", protocol.AdminPolicyWhyAccount},
		"the way of TUN":    {func(c *console) { c.host.setTUN("?") }, "", protocol.AdminPolicyWhyWay},
		"nothing is known":  {func(c *console) { c.host.set(off) }, "", protocol.AdminPolicyWhyAccount},
		"a device without IP": {func(c *console) {
			c.api.ok(devicesAll, strings.Replace(serverDevices, `"fd7a:115c:a1e0::1","100.64.0.1"`, "", 1))
		}, "", ""},
		"one without an owner": {func(c *console) {
			c.api.ok(devicesAll, strings.Replace(serverDevices, `"user":"me@example.com"`, `"user":""`, 1))
		}, "", ""},
	} {
		c := serverConsole(t)
		tc.set(c)
		r := c.review(newPolicy, c.read().Rev)
		if r.Review == "" || r.Server == nil || r.Server.Result != protocol.AdminPolicyServerUnknown {
			t.Errorf("%s: %s", name, text(t, r.Server))
			continue
		}
		if tc.why != "" && !slices.Contains(whys(*r.Server), tc.why) {
			t.Errorf("%s: %v", name, whys(*r.Server))
		}
		if tc.error != "" {
			last := r.Server.Asks[2]
			if last.Result != "unknown" || !strings.Contains(last.Error, tc.error) || last.Lost != nil || len(r.Server.Asks) != 3 {
				t.Errorf("%s: %+v", name, last)
			}
		}
		if tc.why == protocol.AdminPolicyWhyWay || tc.why == protocol.AdminPolicyWhyDevices {
			same(t, name+" asks", c.asksOf(), nil)
		}
		codes := c.warnings(r.Review)
		if !slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) {
			t.Errorf("%s: no warning in %v", name, codes)
		}
		if r.Lockout.Outcome == string(policy.Lost) != slices.Contains(codes, protocol.AdminWarnPolicyLost) {
			t.Errorf("%s: the local warning is hidden: %v", name, codes)
		}
	}

	// Something that is lost does not hide what is not known.
	c := serverConsole(t)
	c.api.on(ask22, is(all), is(nobody))
	c.api.on(ask443, refused)
	r := c.review(newPolicy, c.read().Rev)
	codes := c.warnings(r.Review)
	if r.Server.Result != protocol.AdminPolicyServerLost || !slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) ||
		!slices.Contains(codes, protocol.AdminWarnPolicyServerLost) {
		t.Errorf("%v, %s", codes, text(t, r.Server))
	}
	// Nor does a result that nobody knows here, or no answer.
	for _, s := range []*protocol.AdminPolicyServer{
		nil, {Result: "same", Asks: []protocol.AdminPolicyServerAsk{{Result: "new"}}}, {Reasons: []protocol.AdminPolicyNote{{Code: "new"}}},
	} {
		if got := serverWarnings(s); len(got) != 1 || got[0].Code != protocol.AdminWarnPolicyServerUnknown {
			t.Errorf("%+v: %+v", s, got)
		}
	}
}

func TestHeadscaleCannotBeAskedAndThatIsUnknown(t *testing.T) {
	for _, version := range []string{"0.25.1", "0.29.4"} {
		c := policyConsole(t, version)
		r := c.review(newPolicy, c.read().Rev)
		if r.Server == nil || r.Server.Result != protocol.AdminPolicyServerUnknown ||
			!slices.Equal(whys(*r.Server), []string{protocol.AdminPolicyWhyUnsupported}) {
			t.Fatalf("%s: %+v", version, r.Server)
		}
		if codes := c.warnings(r.Review); !slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) {
			t.Errorf("%s: %v", version, codes)
		}
		for _, path := range c.api.paths() {
			if strings.Contains(path, "preview") {
				t.Errorf("%s: %s", version, path)
			}
		}
	}
}

func TestWhoThisComputerIs(t *testing.T) {
	account := func(id, node string) protocol.Account {
		a := me()
		a.ID, a.Name, a.Self = id, id, &protocol.Node{ID: node}
		return a
	}
	out := me()
	out.Self, out.State = nil, "NeedsLogin"
	many := []protocol.Account{account("a", "nMe"), account("b", "nMe2"), account("c", "nTag"), account("d", "nMe3")}
	c := serverConsole(t)
	c.api.ok(devicesAll, strings.Replace(serverDevices, `{"devices":[`, `{"devices":[
		{"nodeId":"nMe2","name":"me2.x","user":"me@example.com","addresses":["fd7a:115c:a1e0::2"]},
		{"nodeId":"nMe3","name":"me3.x","user":"third@example.com","addresses":["100.64.0.3"]},`, 1))
	rev := c.read().Rev
	for name, tc := range map[string]struct {
		accounts []protocol.Account
		result   string
		asks     []string
		more     string
	}{
		"none":               {nil, "absent", nil, ""},
		"not logged in":      {[]protocol.Account{out}, "absent", nil, ""},
		"in another tailnet": {[]protocol.Account{account("a", "nElsewhere")}, "absent", nil, ""},
		"with a tag":         {[]protocol.Account{account("a", "nTag")}, "same", []string{"100.64.0.7:22", "100.64.0.7:443"}, ""},
		"two of one user": {many[:2], "same", []string{
			"me@example.com", "100.64.0.1:22", "100.64.0.1:443", "[fd7a:115c:a1e0::2]:22", "[fd7a:115c:a1e0::2]:443",
		}, ""},
		"too many": {many, "unknown", []string{
			"me@example.com", "100.64.0.1:22", "100.64.0.1:443", "[fd7a:115c:a1e0::2]:22", "[fd7a:115c:a1e0::2]:443", "100.64.0.7:22",
		}, "4"},
	} {
		c.host.set(tc.accounts...)
		c.asksOf()
		r := c.review(newPolicy, rev)
		var asks []string
		for _, a := range r.Server.Asks {
			asks = append(asks, a.For)
		}
		same(t, name, asks, tc.asks)
		if sent := c.asksOf(); r.Server.Result != tc.result || len(sent) != 2*len(tc.asks) {
			t.Errorf("%s: %v, %s", name, sent, text(t, r.Server))
		}
		if tc.more != "" && (len(r.Server.Reasons) != 1 || r.Server.Reasons[0].Detail != tc.more) {
			t.Errorf("%s: %+v", name, r.Server.Reasons)
		}
		codes := c.warnings(r.Review)
		if slices.Contains(codes, protocol.AdminWarnPolicyServerAbsent) != (tc.result == "absent") ||
			slices.Contains(codes, protocol.AdminWarnPolicyServerUnknown) != (tc.result == "unknown") ||
			strings.Contains(strings.Join(codes, " "), protocol.AdminWarnPolicyServerAfter) != (len(tc.asks) > 0) {
			t.Errorf("%s: %v", name, codes)
		}
	}
}

// otherNow are changes after which the answers are about something else.
func otherNow() map[string]func(c *console) {
	change := func(f func(a *protocol.Account)) func(c *console) {
		return func(c *console) {
			a := me()
			f(&a)
			c.host.set(a)
		}
	}
	return map[string]func(c *console){
		"another device":  change(func(a *protocol.Account) { a.Self = &protocol.Node{ID: "nOther", IPs: []string{"100.64.0.2"}} }),
		"another address": change(func(a *protocol.Account) { a.Self = &protocol.Node{ID: "nMe", IPs: []string{"100.64.0.9"}} }),
		"another login":   change(func(a *protocol.Account) { a.User = "new@example.com" }),
		"not known":       change(func(a *protocol.Account) { a.Self = nil }),
		"one more":        func(c *console) { c.host.set(me(), protocol.Account{ID: "two", State: "Running"}) },
		"another way":     func(c *console) { c.host.setTUN("other") },
		"no known way":    func(c *console) { c.host.setTUN("?") },
		"a tag on the server": func(c *console) {
			c.api.ok(devicesAll, strings.Replace(serverDevices, `"user":"me@example.com"`, `"user":"me@example.com","tags":["tag:b"]`, 1))
			c.later(policyListAge)
		},
		"no devices": func(c *console) {
			c.api.on(devicesAll, answer{status: 403})
			c.later(policyListAge)
		},
	}
}

func TestAnAnswerAboutSomethingElseIsNeverUsed(t *testing.T) {
	for name, other := range otherNow() {
		// Between the review and the question.
		c := serverConsole(t)
		r := c.review(newPolicy, c.read().Rev)
		other(c)
		params := saveOf(r.Review)
		params.Profile = c.id
		_, err := c.Preview(context.Background(), params)
		if codeOf(err) != protocol.CodeAdminChanged {
			t.Errorf("%s: %v", name, err)
		}

		// Between the question and the save.
		c = serverConsole(t)
		plan := c.preview(saveOf(c.review(newPolicy, c.read().Rev).Review)).Plan
		other(c)
		c.api.paths()
		if got := c.apply(plan).Results[0]; got.Result != protocol.AdminNotSent {
			t.Errorf("%s: %+v", name, got)
		}
		same(t, name+" sends", changesOf(c.api.paths()), nil)
	}

	// Another text, and another profile with the same server.
	c := serverConsole(t)
	rev := c.read().Rev
	r := c.review(newPolicy, rev)
	c.review(newPolicy+"// more\n", rev)
	params := saveOf(r.Review)
	params.Profile = c.id
	_, err := c.Preview(context.Background(), params)
	wantCode(t, err, protocol.CodeAdminChanged)
	r = c.review(newPolicy, rev)
	if _, err := c.SetSecret(c.id, apiToken); err != nil {
		t.Fatal(err)
	}
	params = saveOf(r.Review)
	params.Profile = c.id
	_, err = c.Preview(context.Background(), params)
	wantCode(t, err, protocol.CodeAdminChanged)

	// It can also be too old. The rest of the review stays longer.
	r = c.review(newPolicy, rev)
	if codes := c.warnings(r.Review); slices.Contains(codes, protocol.AdminWarnPolicyServerOld) {
		t.Errorf("%v", codes)
	}
	plan := c.preview(saveOf(r.Review)).Plan
	c.later(answersAge + time.Second)
	if codes := c.warnings(r.Review); !slices.Contains(codes, protocol.AdminWarnPolicyServerOld) {
		t.Errorf("%v", codes)
	}
	if got, err := c.Apply(context.Background(), protocol.AdminApplyParams{Profile: c.id, Plan: plan}); err == nil {
		t.Errorf("%+v", got)
	}
}

// saved has saved the new policy after a whole review.
func saved(t *testing.T) (c *console, review string) {
	c = serverConsole(t)
	review = c.review(newPolicy, c.read().Rev).Review
	plan := c.preview(saveOf(review)).Plan
	c.api.on(getACL, acl(oldPolicy, "e1"), acl(newPolicy, "e2"))
	c.api.on(saveACL, acl(newPolicy, "e2"))
	c.api.paths()
	if got := c.apply(plan).Results[0]; got.Result != protocol.AdminDone || !got.Checked {
		t.Fatalf("%+v", got)
	}
	same(t, "the save sends", changesOf(c.api.paths()), []string{saveACL})
	return c, review
}

func TestAfterTheSaveTheServerIsAskedAgain(t *testing.T) {
	c, review := saved(t)
	if got := c.asksOf(); got != nil {
		t.Errorf("the save asks %v", got)
	}
	c.api.ok(ask22, nobody)
	c.api.ok(ask443, `{"matches":[{"users":["*","tag:a"],"ports":["x"]}]}`)
	out := c.afterSave(review)
	same(t, "it asks with the new text", c.asksOf(), []string{askMe + " new", ask22 + " new", ask443 + " new"})
	if out.Rev != c.read().Rev || out.Result != protocol.AdminPolicyServerLost || out.Asks[0].Result != "same" ||
		out.Asks[1].Result != "lost" || out.Asks[2].Result != "same" {
		t.Errorf("%s", text(t, out))
	}
	// Only once, and only for what was saved.
	c.api.paths()
	for _, id := range []string{review, "", "other"} {
		if out := c.afterSave(id); out.Result != "unknown" || !slices.Equal(whys(out), []string{protocol.AdminPolicyWhyNoSave}) {
			t.Errorf("%q: %+v", id, out)
		}
	}
	same(t, "then it asks", c.api.paths(), nil)
	if e := c.Journal().Entries; len(e) != 1 {
		t.Errorf("%+v", e)
	}
}

// Whatever the check says, the save is done once, and nothing undoes it.
func TestAFailedCheckAfterTheSaveChangesNothing(t *testing.T) {
	refused := answer{status: 500, body: `{"message":"REASON"}`}
	cases := map[string]struct {
		set func(c *console)
		why string
	}{
		"one question":    {func(c *console) { c.api.on(ask22, refused) }, ""},
		"another version": {func(c *console) { c.api.on(getACL, acl(otherText, "e3")) }, protocol.AdminPolicyWhyVersion},
		"the old version": {func(c *console) { c.api.on(getACL, acl(oldPolicy, "e1")) }, protocol.AdminPolicyWhyVersion},
	}
	for name, other := range otherNow() {
		cases[name] = struct {
			set func(c *console)
			why string
		}{other, protocol.AdminPolicyWhyChanged}
	}
	for name, tc := range cases {
		c, review := saved(t)
		tc.set(c)
		out := c.afterSave(review)
		if out.Result != protocol.AdminPolicyServerUnknown || out.Rev == "" {
			t.Errorf("%s: %s", name, text(t, out))
		}
		sent := c.asksOf()
		if tc.why != "" && (!slices.Equal(whys(out), []string{tc.why}) || sent != nil) {
			t.Errorf("%s: %v, sent %v", name, whys(out), sent)
		}
		if tc.why == "" && (out.Asks[1].Error == "" || out.Asks[2].Result != "same") {
			t.Errorf("%s: %s", name, text(t, out))
		}
		if e := c.Journal().Entries; len(e) != 1 || e[0].Result != protocol.AdminDone {
			t.Errorf("%s: %+v", name, e)
		}
	}

	// The policy cannot be read again.
	c, review := saved(t)
	c.api.on(getACL, refused)
	if out, err := c.PolicyAfter(context.Background(), protocol.AdminPolicyAfterParams{Profile: c.id, Review: review}); err == nil {
		t.Errorf("%+v", out)
	}
	for _, request := range c.api.paths() {
		if !strings.HasPrefix(request, "GET ") {
			t.Errorf("it sent %s", request)
		}
	}

	// What was not known before has nothing to be compared with.
	c = serverConsole(t)
	c.api.on(ask22, is(all), refused)
	review = c.review(newPolicy, c.read().Rev).Review
	plan := c.preview(saveOf(review)).Plan
	c.api.on(getACL, acl(oldPolicy, "e1"), acl(newPolicy, "e2"))
	c.api.on(saveACL, acl(newPolicy, "e2"))
	c.api.ok(ask22, all)
	c.apply(plan)
	c.api.paths()
	out := c.afterSave(review)
	if out.Result != "unknown" || !slices.Equal(whys(out), []string{protocol.AdminPolicyWhyBefore}) || out.Asks[1].Result != "unknown" {
		t.Errorf("%s", text(t, out))
	}
	same(t, "it asks", c.asksOf(), []string{askMe + " new", ask443 + " new"})
}

// The ETag can be the old one again, for example if somebody undoes the save.
func TestAReviewIsOnlySentOnce(t *testing.T) {
	for _, result := range []answer{acl(newPolicy, "e2"), {cut: true}, {status: 500}} {
		c := serverConsole(t)
		review := c.review(newPolicy, c.read().Rev).Review
		c.api.on(saveACL, result)
		c.apply(c.preview(saveOf(review)).Plan)
		c.api.on(getACL, acl(oldPolicy, "e1"))
		c.api.paths()
		if p := c.preview(saveOf(review)); p.Plan != "" || p.Targets[0].Skip != protocol.AdminSkipUsed {
			t.Errorf("%+v: %+v", result, p)
		}
		if slices.Contains(c.api.paths(), saveACL) {
			t.Errorf("%+v: it was sent again", result)
		}
	}
}

func BenchmarkCompareAnswers(b *testing.B) {
	lists := serverLists{tailnet: &policy.Tailnet{}}
	var logins, rows []string
	for n := range maxEntries {
		login := fmt.Sprintf("u%d@example.com", n)
		lists.tailnet.Devices = append(lists.tailnet.Devices, policy.Device{
			ID: fmt.Sprint(n), User: login, Addresses: []string{fmt.Sprintf("100.64.%d.%d", n/250, n%250)},
		})
		lists.tailnet.Users = append(lists.tailnet.Users, policy.User{Login: login, Type: "member", Role: "member"})
		if n < maxServerWords {
			logins = append(logins, login+":22")
		}
		rows = append(rows, fmt.Sprintf(`{"action":"accept","src":["%s"],"dst":["*:22"]}`, login))
	}
	large := `{"acls":[` + strings.Join(rows, ",\n") + `]}`
	old := &policy.Preview{Kind: policy.PreviewUser, For: "x", Matches: []policy.PreviewMatch{{Ports: logins}}}
	for b.Loop() {
		ask := protocol.AdminPolicyServerAsk{}
		compareAnswers(&ask, old, &policy.Preview{Kind: policy.PreviewUser, For: "x"}, large, large, lists)
		if len(ask.Lost.Devices) != maxServerShown || ask.Lost.More != maxServerWords-maxServerShown {
			b.Fatal(ask.Lost.More)
		}
	}
}

package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	auditAt = "/api/v2/tailnet/-/logging/configuration"
	flowsAt = "/api/v2/tailnet/-/logging/network"
)

func (c *console) range_(ago time.Duration) protocol.AdminLogParams {
	return protocol.AdminLogParams{Profile: c.id, From: c.now().Add(-ago).Unix()}
}

func auditPath(from, until time.Time) string {
	colons := strings.NewReplacer(":", "%3A")
	return "GET " + auditAt + "?end=" + colons.Replace(rfc3339(until.Unix())) + "&start=" + colons.Replace(rfc3339(from.Unix()))
}

func TestTheAuditLogIsReadInSpans(t *testing.T) {
	c := tailnetConsole(t)
	now := c.now()
	one := func(ago time.Duration, group string) string {
		return `{"eventTime":"` + now.Add(-ago).Format(time.RFC3339Nano) + `","eventGroupID":"` + group + `","action":"LOGIN"}`
	}
	const day, all = 24 * time.Hour, 36 * time.Hour
	border := one(day, "both")
	older := auditPath(now.Add(-all), now.Add(-day))
	c.api.ok(auditPath(now.Add(-day), now), `{"version":"1.1","logs":[`+border+`,`+one(time.Hour, "new")+`,{"action":"LOGIN"}]}`)
	c.api.ok(older, `{"logs":[`+one(30*time.Hour, "old")+`,`+border+`]}`)
	got, err := c.AuditLog(context.Background(), c.range_(all))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "log", got.Log, protocol.AdminLogged{From: now.Add(-all).Unix(), Until: now.Unix(), Unread: 1})
	var ago []int64
	for _, e := range got.Entries {
		ago = append(ago, (now.Unix()-e.At)/3600)
	}
	same(t, "the newest first, each once", ago, []int64{1, 24, 30})
	if paths := c.api.paths(); len(paths) != 2 {
		t.Errorf("%v", paths)
	}

	// A day that is missing would look like a quiet one.
	c.api.on(older, answer{status: 402, body: `{"message":"not in your plan"}`})
	got, err = c.AuditLog(context.Background(), c.range_(all))
	wantCode(t, err, protocol.CodeAdminPlan)
	if len(got.Entries) != 0 || len(c.lists) != 0 {
		t.Errorf("%+v, and %d lists are in memory", got, len(c.lists))
	}
}

func TestALogStopsAfterItsTime(t *testing.T) {
	c := tailnetConsole(t)
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	c.api.ok("GET "+auditAt, `{"logs":[{"action":"LOGIN"}]}`)
	now := c.now().Unix()
	add := func(json.RawMessage) bool {
		c.later(logTime)
		return true
	}
	log, err := s.readLog(context.Background(), tsAuditLog, nil, now-9*3600, now, time.Hour, add, func() bool { return false })
	same(t, "log", log, protocol.AdminLogged{From: now - 3600, Until: now})
	if paths := c.api.paths(); err != nil || len(paths) != 1 {
		t.Errorf("%v, %v", paths, err)
	}

	if !s.log.TryLock() {
		t.Fatal("it is still being read")
	}
	_, err = c.AuditLog(context.Background(), c.range_(time.Hour))
	s.log.Unlock()
	wantCode(t, err, protocol.CodeState)
}

func TestNothingIsLostBetweenTwoAnswers(t *testing.T) {
	for _, test := range []struct {
		all, want []int64
		from      int64
		cut       int
	}{
		{[]int64{3, 5, 4}, []int64{5, 4, 3}, 1, 0},
		{[]int64{3, 5, 4, 2}, []int64{5, 4, 3}, 3, 0},
		{[]int64{5, 4, 4, 4, 3}, []int64{5}, 5, 0}, // 4 is in the next answer as a whole
		{[]int64{4, 4, 4, 4, 4, 3}, []int64{4, 4, 4}, 4, 2},
	} {
		log := protocol.AdminLogged{From: 1, Until: 9}
		got := newest(slices.Clone(test.all), 3, func(n int64) int64 { return n }, &log)
		if !slices.Equal(got, test.want) || log.From != test.from || log.Cut != test.cut {
			t.Errorf("%v: %v, %+v", test.all, got, log)
		}
	}
}

func TestRangesAndFiltersOfLogs(t *testing.T) {
	c := tailnetConsole(t)
	now := c.now().Unix()
	for _, p := range []protocol.AdminLogParams{
		{}, {From: now}, {From: now - 10, Until: now - 20}, {From: now - 31*24*3600}, {From: -1},
		{From: now - 10, Event: "NODE"}, {From: now - 10, Event: "node.update"}, {From: now - 10, Actor: "a\nb"},
		{From: now - 10, Target: strings.Repeat("x", 201)},
	} {
		p.Profile = c.id
		if _, err := c.AuditLog(context.Background(), p); err == nil {
			t.Errorf("%+v is fine", p)
		}
	}
	for _, p := range []protocol.AdminLogParams{{From: now - 25*3600}, {From: now - 10, Actor: "a"}} {
		p.Profile = c.id
		if _, err := c.FlowLog(context.Background(), p); err == nil {
			t.Errorf("%+v is fine", p)
		}
	}
	if paths := c.api.paths(); len(paths) != 0 {
		t.Errorf("%v", paths)
	}
	for actor, want := range map[string]string{" Bob ": "~Bob", "~bob": "~bob", "uZKk3KSfrH11CNTRL": "uZKk3KSfrH11CNTRL", "": ""} {
		filter, err := auditFilter(protocol.AdminLogParams{Actor: actor, Event: "NODE.UPDATE.MACHINE_NAME"})
		if err != nil || filter.Get("actor") != want || filter.Get("event") != "NODE.UPDATE.MACHINE_NAME" || filter.Has("target") {
			t.Errorf("%q: %v, %v", actor, filter, err)
		}
	}
}

func events(t *testing.T, all ...string) []protocol.AdminEvent {
	t.Helper()
	c := tailnetConsole(t)
	for n := range all {
		all[n] = `{"eventTime":"2026-10-09T12:00:00Z",` + all[n] + `}`
	}
	c.api.ok("GET "+auditAt, `{"logs":[`+strings.Join(all, ",")+`]}`)
	got, err := c.AuditLog(context.Background(), c.range_(10*time.Hour))
	if err != nil || len(got.Entries) != len(all) {
		t.Fatalf("%+v, %v", got, err)
	}
	return got.Entries
}

func TestWhatAnEventHasChanged(t *testing.T) {
	long := text(t, strings.Repeat("x", 1000))
	got := events(t,
		`"old":"old-name","new":"new-name"`,
		`"old":{"magicDNS":false,"a":{"b":1},"same":[1]},"new":{"magicDNS":true,"same":[1]}`,
		`"old":["tag:a","tag:b"],"new":["tag:c","tag:a"]`,
		`"old":null,"new":["10.0.0.0/8"]`,
		`"old":"a\nb\nc","new":"a\nB\nc"`,
		`"old":[{"a":1}],"new":[{"a":12345678901234567890}]`,
		`"old":["a","b"],"new":["b","a"]`,
		`"old":"","new":false`,
		`"new":`+long,
	)
	for n, want := range []string{
		`[{"before":"old-name","after":"new-name"}]`,
		`[{"path":"a.b","before":"1"},{"path":"magicDNS","before":"false","after":"true"}]`,
		`[{"before":"tag:b"},{"after":"tag:c"}]`,
		`[{"after":"10.0.0.0/8"}]`,
		`[{"before":"b"},{"after":"B"}]`,
		`[{"path":"[0].a","before":"1","after":"12345678901234567890"}]`,
		`[{"before":"[\"a\",\"b\"]","after":"[\"b\",\"a\"]"}]`,
		`[{"before":"\"\"","after":"false"}]`,
	} {
		same(t, fmt.Sprint(n), got[n].Changes, json.RawMessage(want))
	}
	if changes := got[8].Changes; len(changes) != 1 || len([]rune(changes[0].After)) != maxText+1 {
		t.Errorf("%+v", changes)
	}

	var many []string
	for n := range maxChanges + 5 {
		many = append(many, fmt.Sprintf(`"k%02d":%d`, n, n))
	}
	if e := events(t, `"new":{`+strings.Join(many, ",")+`}`)[0]; len(e.Changes) != maxChanges || e.Cut != 5 {
		t.Errorf("%d changes, and %d more", len(e.Changes), e.Cut)
	}
}

// A log has what others have typed, also what is like a password.
func TestSecretsOfALogAreHidden(t *testing.T) {
	const bad = "VERYSECRET"
	hook := "https://user:" + bad + "@hooks.example.com/services/" + bad + "?token=" + bad
	got := text(t, events(t,
		`"target":{"type":"WEBHOOK_ENDPOINT","name":"`+hook+`"},"old":{"endpointUrl":"`+hook+`"},"new":{"endpointUrl":"`+hook+`x"}`,
		`"actionDetails":"sent to `+hook+`.","error":"tskey-auth-k1CNTRL-`+bad+` hskey-api-`+bad+`"`,
		`"target":{"property":"SECRET"},"old":"`+bad+`","new":"new `+bad+`"`,
		`"old":{"clientSecret":"`+bad+`","a":1},"new":{"clientSecret":"other `+bad+`","a":1}`,
		`"old":1,"new":[{"password":"`+bad+`"}]`,
		`"old":["`+hook+`"],"new":[{"url":"`+hook+`","api_token":{"x":"`+bad+`"}}]`,
		`"old":"a\nsee `+hook+`","new":"a\nb"`,
		`"old":"{\"url\":\"`+strings.ReplaceAll(hook, "/", `\\/`)+`\"}"`,
		`"actor":{"loginName":"`+apiToken+`"}`,
	))
	if strings.Contains(got, bad) || strings.Contains(got, "examplesecret") {
		t.Error(got)
	}
	for _, want := range []string{"https://hooks.example.com/***", "tskey-auth-***", "hskey-api-***", `{"path":"clientSecret","before":"***","after":"***"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, plain := range []string{"10.0.0.0/8", "tag:a", "a@example.com", "https://example.com", "autogroup:admin:*"} {
		if masked(plain) != plain {
			t.Errorf("%s: %s", plain, masked(plain))
		}
	}
}

func TestFlows(t *testing.T) {
	c := tailnetConsole(t)
	c.api.ok(devicesAll, `{"devices":[{"nodeId":"nA","name":"nas.x.ts.net"}]}`)
	if _, err := c.devices(true); err != nil {
		t.Fatal(err)
	}
	now := c.now().Unix()
	// The clock of the first device is wrong.
	c.api.ok("GET "+flowsAt, `{"logs":[
		{"logged":"`+rfc3339(now-60)+`","nodeId":"nA","start":"2020-01-01T00:00:00Z","end":"2020-01-01T00:00:05Z",
			"virtualTraffic":[{"proto":6,"src":"100.64.0.1:22","dst":"100.64.0.2:1000","txPkts":1,"txBytes":10,"rxBytes":20}],
			"exitTraffic":[{"proto":17,"src":"100.64.0.1:53"}]},
		{"logged":"`+rfc3339(now-30)+`","nodeId":"nB","srcNode":{"name":"laptop.x.ts.net"},"physicalTraffic":[{"dst":"192.0.2.1:41641"}]},
		{"nodeId":"nC"}, 5]}`)
	for body, want := range map[string]any{
		`{"networkFlowLoggingOn":true}`: true, `{"networkFlowLoggingOn":false}`: false, `{}`: nil, `no`: nil,
	} {
		c.api.ok("GET "+settingsAt, body)
		got, err := c.FlowLog(context.Background(), c.range_(2*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		same(t, body, got.Collecting, want)
		same(t, "log", got.Log, protocol.AdminLogged{From: now - 120, Until: now, Unread: 2})
		for n := range got.Flows {
			got.Flows[n].Local = ""
		}
		same(t, "flows", got.Flows, []protocol.AdminFlow{
			{At: now - 30, Device: "laptop", Kind: "physical", Dst: "192.0.2.1:41641"},
			{At: now - 60, Device: "nas", Kind: "virtual", Proto: 6, Src: "100.64.0.1:22", Dst: "100.64.0.2:1000", Sent: 10, Got: 20},
			{At: now - 60, Device: "nas", Kind: "exit", Proto: 17, Src: "100.64.0.1:53"},
		})
	}

	// If the first span has too many, it is enough. Five are from each second.
	var all []string
	for n := range maxEvents + 8 {
		all = append(all, fmt.Sprintf(`{"logged":%q,"nodeId":"nA%d","virtualTraffic":[{"proto":1}]}`, rfc3339(now-int64(n/5)), n))
	}
	c.api.ok("GET "+flowsAt, `{"logs":[`+strings.Join(all, ",")+`]}`)
	c.api.paths()
	got, err := c.FlowLog(context.Background(), c.range_(time.Hour))
	if err != nil || len(got.Flows) != maxEvents || got.Log.From != now-199 || got.Log.Cut != 0 {
		t.Errorf("%d flows, %+v, %v", len(got.Flows), got.Log, err)
	}
	if paths := c.api.paths(); len(paths) != 2 || !strings.Contains(paths[1], "settings") {
		t.Errorf("%v", paths)
	}

	c = newConsole(t, protocol.AdminProfileParams{Kind: kindHeadscale})
	c.api.ok("GET /version", `{"version":"v0.29.4"}`)
	_, err = c.FlowLog(context.Background(), c.range_(time.Minute))
	wantCode(t, err, protocol.CodeAdminUnsupported)
	_, err = c.AuditLog(context.Background(), c.range_(time.Minute))
	wantCode(t, err, protocol.CodeAdminUnsupported)
}

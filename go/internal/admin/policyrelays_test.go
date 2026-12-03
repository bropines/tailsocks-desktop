package admin

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	relays     = `"app": {"tailscale.com/cap/relay": []}`
	relayRules = `{
	"tagOwners": {"tag:web": []},
	"grants": [
		{"src": ["alice@example.com"], "dst": ["tag:web"], ` + relays + `}, // why
		{"src": ["*"], "dst": ["tag:web"], "ip": ["22"], ` + relays + `},
		{"src": ["*"], "dst": ["tag:web"], "ip": ["22"], "srcPosture": ["posture:a"], ` + relays + `},
		{"src": ["*"], "dst": ["tag:web"], "ip": ["22"]},
	],
}
`
)

func (c *console) editRelays(op, path string, values ...protocol.AdminPolicyFieldValue) protocol.AdminPolicyEdited {
	return c.edit(protocol.AdminPolicyEditParams{
		Text: relayRules, Op: op, Section: protocol.AdminPolicyRelays, Path: path, Values: values,
	})
}

func TestTheFormOfPeerRelays(t *testing.T) {
	c := policyConsole(t, "")
	form := formOf(t, c.model(relayRules), protocol.AdminPolicyRelays)
	if form.Rules || form.Named || form.Others != 0 || len(form.Items) != 3 {
		t.Fatalf("%+v", form)
	}
	for n, want := range [][]string{nil, {"ip"}, {"ip", "srcPosture"}} {
		item := form.Items[n]
		same(t, item.Path, item.Also, want)
		if item.Path != fmt.Sprint("/grants/", n) || item.Extra != nil {
			t.Errorf("%+v", item)
		}
	}
	// The form of all grants is as before.
	if all := formOf(t, c.model(relayRules), "grants"); len(all.Items) != 4 || all.Items[0].Also != nil || all.Items[0].Extra[0] != "app" {
		t.Errorf("%+v", all)
	}

	changed := c.editRelays(protocol.AdminPolicyChangeOp, "/grants/0", set("src", "alice@example.com", "tag:web"))
	same(t, "the new values", formOf(t, c.model(changed.Text), protocol.AdminPolicyRelays).Items[0].Values, []protocol.AdminPolicyFieldValue{
		set("src", "alice@example.com", "tag:web"), set("dst", "tag:web"),
	})
	// Its list can have more lines now, but all after it is the same.
	before, after, _ := strings.Cut(relayRules, `["alice@example.com"]`)
	if !strings.HasPrefix(changed.Text, before) || !strings.HasSuffix(changed.Text, after) {
		t.Errorf("%s", changed.Text)
	}
	added := c.editRelays(protocol.AdminPolicyAdd, "", set("src", "tag:web"), set("dst", "tag:web"))
	if items := formOf(t, c.model(added.Text), protocol.AdminPolicyRelays).Items; len(items) != 4 || items[3].Also != nil || items[3].Path != "/grants/4" {
		t.Errorf("%+v", items)
	}
	removed := c.editRelays(protocol.AdminPolicyRemove, "/grants/1")
	if want := strings.Replace(relayRules, `["22"], `+relays+`}`, `["22"]}`, 1); removed.Text != want || removed.Path != "" {
		t.Errorf("%s", removed.Text)
	}
	split := c.editRelays(protocol.AdminPolicySplit, "/grants/1")
	items := formOf(t, c.model(split.Text), protocol.AdminPolicyRelays).Items
	if split.Path != "/grants/2" || len(items) != 3 || items[1].Path != "/grants/2" || items[1].Also != nil {
		t.Errorf("%+v, %+v", split.Path, items)
	}
}

func TestAGrantWithMoreThanRelaysIsNotChangedInTheirForm(t *testing.T) {
	c := policyConsole(t, "")
	comment := "other"
	for name, tc := range map[string]struct {
		p            protocol.AdminPolicyEditParams
		code, detail string
	}{
		"its values":      {protocol.AdminPolicyEditParams{Op: "change", Path: "/grants/2", Values: []protocol.AdminPolicyFieldValue{set("src", "tag:web")}}, "mixed", "ip, srcPosture"},
		"its comment":     {protocol.AdminPolicyEditParams{Op: "change", Path: "/grants/1", Comment: &comment}, "mixed", "ip"},
		"more devices":    {protocol.AdminPolicyEditParams{Op: "split", Path: "/grants/2"}, "ambiguous", "srcPosture"},
		"nothing else":    {protocol.AdminPolicyEditParams{Op: "split", Path: "/grants/0"}, "invalid", ""},
		"no relays":       {protocol.AdminPolicyEditParams{Op: "remove", Path: "/grants/3"}, "not_found", ""},
		"one side":        {protocol.AdminPolicyEditParams{Op: "add", Values: []protocol.AdminPolicyFieldValue{set("src", "tag:web")}}, "missing", "dst"},
		"an empty side":   {protocol.AdminPolicyEditParams{Op: "change", Path: "/grants/0", Values: []protocol.AdminPolicyFieldValue{set("dst")}}, "missing", "dst"},
		"another field":   {protocol.AdminPolicyEditParams{Op: "change", Path: "/grants/0", Values: []protocol.AdminPolicyFieldValue{set("ip", "*")}}, "invalid", "ip"},
		"moving it":       {protocol.AdminPolicyEditParams{Op: "down", Path: "/grants/0"}, "invalid", ""},
		"a copy":          {protocol.AdminPolicyEditParams{Op: "duplicate", Path: "/grants/0"}, "invalid", ""},
		"another section": {protocol.AdminPolicyEditParams{Op: "split", Path: "/grants/1", Section: "grants"}, "invalid", ""},
	} {
		tc.p.Text = relayRules
		if tc.p.Section == "" {
			tc.p.Section = protocol.AdminPolicyRelays
		}
		out := c.edit(tc.p)
		if out.Refused == nil || out.Refused.Code != tc.code || tc.detail != "" && out.Refused.Detail != tc.detail {
			t.Errorf("%s: %+v, %s", name, out.Refused, out.Text)
		}
	}
	same(t, "requests", c.api.paths(), nil)
}

func TestARelayRuleSaysWhoTakesNoPart(t *testing.T) {
	c := reachConsole(t)
	devices := strings.NewReplacer(
		`"nodeId":"nA",`, `"nodeId":"nA","clientVersion":"1.80.0-t1","os":"linux",`,
		`"nodeId":"nW",`, `"nodeId":"nW","clientVersion":"1.90.0-t1","os":"android",`,
	).Replace(reachDevices)
	c.api.ok(devicesAll, devices)
	got := c.covers(relayRules, "/grants/0")
	same(t, "who takes no part", got.Out, []protocol.AdminPolicyNote{
		{Code: "too_old", Detail: "a.tail1.ts.net"}, {Code: "cannot_relay", Detail: "w.tail1.ts.net"},
	})
	if got.OutMore != 0 || got.Broad != nil {
		t.Errorf("%+v", got)
	}
	same(t, "broad", c.covers(relayRules, "/grants/1").Broad, []string{"*"})
	// Any other grant has neither.
	if got := c.covers(relayRules, "/grants/3"); got.Out != nil || got.Broad != nil {
		t.Errorf("%+v", got)
	}
	// Nobody is judged without the devices.
	c = reachConsole(t)
	c.api.on(devicesAll, answer{status: 403})
	if got := c.covers(relayRules, "/grants/0"); !got.Unknown || got.Out != nil {
		t.Errorf("%+v", got)
	}
}

// Also if they were changed as text, or in the form of all grants.
func TestTheQuestionNamesChangesOfRelaysAndDERP(t *testing.T) {
	with := func(rest string) string { return strings.Replace(oldPolicy, "{\n", "{\n\t"+rest+",\n", 1) }
	for text, want := range map[string][]string{
		oldPolicy + "// more\n": nil,
		newPolicy:               nil,
		with(`"grants": [{"src": ["a@example.com"], "dst": ["b@example.com"], ` + relays + `}]`): {protocol.AdminWarnPolicyRelays},
		with(`"derpMap": {"Regions": {"1": null}}`):                                              {protocol.AdminWarnPolicyDERP},
		with(`"DerpMAP": {"OmitDefaultRegions": true}`):                                          {protocol.AdminWarnPolicyDERP},
	} {
		c := policyConsole(t, "")
		r := c.review(text, c.read().Rev)
		if r.Review == "" {
			t.Fatalf("%s: %+v", text, r)
		}
		codes := c.warnings(r.Review)
		for _, code := range []string{protocol.AdminWarnPolicyRelays, protocol.AdminWarnPolicyDERP} {
			if slices.Contains(codes, code) != slices.Contains(want, code) {
				t.Errorf("%s: %v", text, codes)
			}
		}
	}
}

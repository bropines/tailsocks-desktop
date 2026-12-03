package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

const derpPolicy = "{\n\t// Helsinki is off\n\t\"derpMap\": {\n\t\t\"Regions\": {\n\t\t\t\"28\": null,\n\t\t\t\"900\": {\"Nodes\": [{}]},\n\t\t},\n\t},\n\t\"acls\": [],\n}\n"

// derpConsole has this computer in the tailnet, which has three of Tailscale's
// regions and one of its own. base is the policy in force.
func derpConsole(t *testing.T, base string) *console {
	c := serverConsole(t)
	c.api.on(getACL, acl(base, "e1"))
	c.host.regions = map[string][]Region{"one": {
		{ID: "1", Code: "nyc", Name: "New York", Servers: 4},
		{ID: "4", Code: "fra", Name: "Frankfurt", Servers: 2, Homes: []string{"me.x", "other.x"}},
		{ID: "5", Code: "stun", Name: "Only STUN"},
		{ID: "900", Code: "own", Name: "Own", Servers: 1},
	}}
	c.read()
	c.api.paths()
	return c
}

func (c *console) derp(text string) protocol.AdminPolicyDERP {
	c.t.Helper()
	out, err := c.PolicyDERP(context.Background(), protocol.AdminPolicyParams{Profile: c.id, Text: text})
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *console) region(text, id string, exclude bool) protocol.AdminPolicyEdited {
	c.t.Helper()
	out, err := c.PolicyRegion(context.Background(), protocol.AdminPolicyRegionParams{Profile: c.id, Text: text, ID: id, Exclude: exclude})
	if err != nil {
		c.t.Fatal(err)
	}
	if (out.Text == "") != (out.Refused != nil) || (out.Diff == nil) != (out.Text == "") {
		c.t.Errorf("%+v", out)
	}
	return out
}

func short(all []protocol.AdminPolicyRegion) (out []string) {
	for _, r := range all {
		line := []string{r.ID}
		if r.Left != "" {
			line = append(line, r.Left)
		}
		if r.Excluded {
			line = append(line, "excluded")
		}
		if !r.Known {
			line = append(line, "unknown")
		}
		out = append(out, strings.Join(line, " "))
	}
	return out
}

func TestTheRegionsOfDERP(t *testing.T) {
	c := derpConsole(t, derpPolicy)
	got := c.derp(derpPolicy)
	// The region of the policy in force is none of Tailscale's. The home of
	// devices is first.
	same(t, "regions", short(got.Regions), []string{"4", "1", "5", "28 excluded unknown"})
	same(t, "own", short(got.Own), []string{"900"})
	if fra := got.Regions[0]; !slices.Equal(fra.Homes, []string{"me.x", "other.x"}) || fra.Name != "Frankfurt" || fra.Servers != 2 {
		t.Errorf("%+v", fra)
	}
	if got.Account != "Home" || got.Why != nil || got.Lock != "" || got.Line != 3 || got.Regions[3].Line != 5 || got.Own[0].Line != 6 {
		t.Errorf("%+v", got)
	}
	// Without the tailnet's own region in the new text, it is not used after
	// the save. So it is none of Tailscale's, and nothing that is left.
	same(t, "without its own region", short(c.derp("{}").Regions), []string{"4", "1", "5"})
	alone := `{"derpMap": {"Regions": {"1": null, "5": null}}}`
	same(t, "only its own region would be left", short(c.derp(alone).Regions), []string{"4 none", "1 excluded", "5 excluded"})
	if out := c.region(alone, "4", true); out.Refused == nil || out.Refused.Code != "last_region" {
		t.Errorf("%+v", out)
	}
	// One that the text replaces, and one that only the new text has.
	got = c.derp(strings.Replace(derpPolicy, `"28": null`, `"1": {"RegionName": "Mine"}, "901": 7`, 1))
	same(t, "regions", short(got.Regions), []string{"4 own", "5"})
	same(t, "own", short(got.Own), []string{"1", "901 unknown", "900"})
	if !got.Own[1].Odd || got.Own[0].Name != "Mine" {
		t.Errorf("%+v", got.Own)
	}
	omit := c.derp(strings.Replace(derpPolicy, `"Regions"`, `"OmitDefaultRegions": true, "Regions"`, 1))
	if !omit.Omit || omit.Regions != nil || len(omit.Own) != 1 {
		t.Errorf("%+v", omit)
	}
	for text, lock := range map[string]string{
		`{"DERPMap": {}}`:             "spelling",
		`{"derpMap": 7}`:              "shape",
		`{"hosts": {}, "hosts": {}}`:  "unclear",
		`{"derpMap": {}, "acls": []}`: "",
	} {
		if got := c.derp(text); got.Lock != lock {
			t.Errorf("%s: %q", text, got.Lock)
		}
	}
	if got := c.derp("{"); got.Issue == nil || got.Regions != nil {
		t.Errorf("%+v", got)
	}
	same(t, "requests that send something", changesOf(c.api.paths()), nil)
}

func TestTheLastRegionStaysAndNothingElseChanges(t *testing.T) {
	c := derpConsole(t, derpPolicy)
	out := c.region(derpPolicy, "4", true)
	want := strings.Replace(derpPolicy, "\t\t\t\"28\"", "\t\t\t\"4\": null,\n\t\t\t\"28\"", 1)
	if out.Text != want || out.Diff.Review != "" || out.Diff.Added != 1 || out.Diff.Removed != 0 {
		t.Errorf("%s", out.Text)
	}
	if back := c.region(out.Text, "4", false); back.Text != derpPolicy {
		t.Errorf("%s", back.Text)
	}
	if in := c.region(derpPolicy, "28", false); strings.Contains(in.Text, `"28"`) || !strings.Contains(in.Text, `"900"`) {
		t.Errorf("%s", in.Text)
	}
	// Region 5 has no server, so without 4, region 1 is the last one. The
	// text's own region could still be used.
	same(t, "only the own one is left", short(c.derp(out.Text).Regions), []string{"4 excluded", "1 own", "5", "28 excluded unknown"})
	if last := c.region(out.Text, "1", true); last.Refused != nil {
		t.Errorf("%+v", last.Refused)
	}
	alone := strings.Replace(out.Text, `"900": {"Nodes": [{}]}`, `"900": {"Nodes": []}`, 1)
	same(t, "nothing would be left", short(c.derp(alone).Regions)[1], "1 none")
	for id, code := range map[string]string{
		"1":   "last_region",
		"28":  "region_unknown", // excluded, but nobody knows it
		"900": "region_unknown",
		"77":  "region_unknown",
		"x":   "region_unknown",
	} {
		if got := c.region(alone, id, true); got.Refused == nil || got.Refused.Code != code {
			t.Errorf("%s: %+v", id, got)
		}
	}
	for text, code := range map[string]string{`{"DERPMap": {}}`: "ambiguous", "{": "unparsable", `{"hosts": {}, "hosts": {}}`: "ambiguous"} {
		if got := c.region(text, "4", true); got.Refused == nil || got.Refused.Code != code {
			t.Errorf("%s: %+v", text, got)
		}
	}
	same(t, "requests that send something", changesOf(c.api.paths()), nil)
}

// Without the list, a region can be used again, but none can be excluded.
func TestRegionsThatAreNotKnownAreNotExcluded(t *testing.T) {
	other := me()
	other.Self = &protocol.Node{ID: "nElsewhere"}
	for name, tc := range map[string]struct {
		set         func(c *console)
		why, detail string
	}{
		"not connected":     {func(c *console) { c.host.regions = nil }, "account", "Home: NOTCONNECTED"},
		"another tailnet":   {func(c *console) { c.host.set(other) }, "account", ""},
		"no account":        {func(c *console) { c.host.set() }, "account", ""},
		"no devices":        {func(c *console) { c.api.on(devicesAll, answer{status: 403, body: `{"message":"REASON"}`}) }, "devices", "REASON"},
		"no version":        {func(c *console) { _, _ = c.SetSecret(c.id, apiToken) }, "version", ""},
		"an unclear region": {func(c *console) { c.api.on(getACL, acl(`{"derpMap": 7}`, "e2")); c.read() }, "version", ""},
		"an unclear policy": {func(c *console) { c.api.on(getACL, acl(`{`, "e2")); c.read() }, "version", ""},
	} {
		c := derpConsole(t, derpPolicy)
		tc.set(c)
		got := c.derp(derpPolicy)
		if got.Why == nil || got.Why.Code != tc.why || !strings.Contains(got.Why.Detail, tc.detail) || got.Account != "" {
			t.Errorf("%s: %+v", name, got.Why)
		}
		same(t, name, short(got.Regions), []string{"28 excluded unknown"})
		if out := c.region(derpPolicy, "4", true); out.Refused == nil || out.Refused.Code != "region_unknown" {
			t.Errorf("%s: %+v", name, out)
		}
		if out := c.region(derpPolicy, "28", false); out.Refused != nil {
			t.Errorf("%s: %+v", name, out.Refused)
		}
	}

	// Headscale has them somewhere else.
	c := policyConsole(t, "0.29.4")
	c.read()
	if got := c.derp(derpPolicy); got.Why == nil || got.Why.Code != "headscale" || len(got.Regions) != 1 {
		t.Errorf("%+v", got)
	}
	for _, exclude := range []bool{true, false} {
		if out := c.region(derpPolicy, "28", exclude); out.Refused == nil || out.Refused.Code != "region_unknown" {
			t.Errorf("%+v", out)
		}
	}
}

func TestRegionsOfTailscaled(t *testing.T) {
	peer := func(id, name, relay string) (key.NodePublic, *ipnstate.PeerStatus) {
		return key.NewNode().Public(), &ipnstate.PeerStatus{ID: tailcfg.StableNodeID(id), DNSName: name, Relay: relay}
	}
	st := &ipnstate.Status{Self: &ipnstate.PeerStatus{ID: "me", DNSName: "me.x.ts.net.", Relay: "fra"}, Peer: map[key.NodePublic]*ipnstate.PeerStatus{}}
	for n, relay := range []string{"fra", "", "gone", "two"} {
		k, p := peer(fmt.Sprint("n", n), fmt.Sprintf("a%d.x.ts.net.", n), relay)
		st.Peer[k] = p
	}
	k, p := peer("n9", "", "fra")
	st.Peer[k] = p
	m := &tailcfg.DERPMap{Regions: map[tailcfg.DERPRegionID]*tailcfg.DERPRegion{
		10: {RegionID: 10, RegionCode: "two", RegionName: "Ten\nname", Nodes: []*tailcfg.DERPNode{{}, {STUNOnly: true}, nil}},
		4:  {RegionID: 4, RegionCode: "fra"},
		9:  {RegionID: 9, RegionCode: "two"},
		7:  nil,
	}}
	same(t, "regions", RegionsOf(m, st), []Region{
		{ID: "4", Code: "fra", Homes: []string{"a0.x.ts.net", "me.x.ts.net", "n9"}},
		{ID: "9", Code: "two", Homes: []string{"a3.x.ts.net"}},
		{ID: "10", Code: "two", Name: `Ten\x0aname`, Servers: 1, Homes: []string{"a3.x.ts.net"}},
	})
}

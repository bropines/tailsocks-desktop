package policy

// Cases of Android's VisualSupportTest.kt, DefinitionsTest.kt and
// CataloguesTest.kt (c2224f4b), and what only this linter checks.

import (
	"slices"
	"strings"
	"testing"
)

func TestCheckSelector(t *testing.T) {
	m := mustParse(t, sample).Model()
	for _, tc := range []struct {
		word      string
		slot      Slot
		headscale bool
		want      Problem
	}{
		{"group:dev-admin", SlotACLSrc, false, ProblemNone},
		{"group:nobody", SlotACLSrc, false, ProblemUndefined},
		{"group:eng@example.com", SlotACLSrc, false, ProblemNone},
		{"tag:undeclared", SlotACLDst, false, ProblemUndefined},
		{"*", SlotSSHSrc, false, ProblemNotAllowedHere},
		{"autogroup:internet", SlotACLSrc, false, ProblemNotAllowedHere},
		{"autogroup:internet", SlotACLDst, false, ProblemNone},
		{"tag:master", SlotMember, false, ProblemNotAllowedHere},
		{"group:dev-admin", SlotGrantVia, false, ProblemNotAllowedHere},
		{"nas", SlotACLDst, false, ProblemUndefined},
		{"nas", SlotTagOwner, false, ProblemUnknownForm},
		{"", SlotACLDst, false, ProblemEmpty},
		{"root", SlotSSHUser, false, ProblemNone},
		{"autogroup:nonroot", SlotSSHUser, false, ProblemNone},
		{"autogroup:member", SlotSSHUser, false, ProblemNotAllowedHere},
		{"autogroup:new", SlotACLSrc, false, ProblemUnknownAutogroup},
		{"group://partner/eng", SlotGrantSrc, false, ProblemUndefined},
		{"group://partner/eng", SlotACLSrc, false, ProblemNotAllowedHere},
		{"autogroup:admin", SlotACLSrc, true, ProblemNotOnHeadscale},
		{"autogroup:admin", SlotACLSrc, false, ProblemNone},
		{"ipset:x", SlotACLSrc, true, ProblemNotOnHeadscale},
		{"autogroup:member", SlotTagOwner, true, ProblemNotOnHeadscale},
		{"autogroup:member", SlotTagOwner, false, ProblemNone},
		{"*", SlotSSHUser, true, ProblemNotOnHeadscale},
		{"localpart:x", SlotSSHUser, true, ProblemUnknownForm},
	} {
		if got := CheckSelector(tc.word, tc.slot, m, tc.headscale); got != tc.want {
			t.Errorf("%q in %s, Headscale %v: %q, want %q", tc.word, tc.slot, tc.headscale, got, tc.want)
		}
	}
	for dst, want := range map[string]Problem{
		"tag:homelab:80,443,8096": ProblemNone, "tag:homelab": ProblemBadPorts,
		"tag:homelab:70000": ProblemBadPorts, "tag:homelab:90-80": ProblemBadPorts,
	} {
		if got := checkACLDestination(dst, m.names(), false); got != want {
			t.Errorf("%s: %s", dst, got)
		}
	}
	for dst, want := range map[string]Problem{
		"tag:master:443": ProblemNone, "tag:master:*": ProblemNeedsOnePort, "tag:master:80,443": ProblemNeedsOnePort,
	} {
		if got := checkTestDestination(dst, m.names(), false); got != want {
			t.Errorf("%s: %s", dst, got)
		}
	}
	equalLists(t, "kinds", SlotKinds(SlotGrantVia, false), []SelectorKind{SelectTag})
	equalLists(t, "kinds", SlotKinds(SlotPosture, true), nil)
	equalLists(t, "autogroups", SlotAutogroups(SlotSSHUser, false), []string{"autogroup:nonroot"})
	equalLists(t, "autogroups", SlotAutogroups(SlotTagOwner, true), nil)
}

func TestSmallChecks(t *testing.T) {
	for period, want := range map[string]bool{
		"always": true, "12h": true, "1h30m": true, "60s": true, "168h": true,
		"": false, "59s": false, "169h": false, "12": false, "0h": false, "1d": false, "999999999999h": false,
	} {
		if periodOK(period) != want {
			t.Errorf("period %q", period)
		}
	}
	for entry, want := range map[string]Problem{
		"*": ProblemNone, "443": ProblemNone, "tcp:443": ProblemNone, "132:1-2": ProblemNone, "icmp:*": ProblemNone,
		"": ProblemEmpty, "x:443": ProblemUnknownForm, "tcp:x": ProblemBadPorts, "tcp:": ProblemBadPorts, "256:1": ProblemUnknownForm,
	} {
		if got := checkIP(entry); got != want {
			t.Errorf("%q: %q", entry, got)
		}
	}
	for _, tc := range []struct {
		section Section
		name    string
		want    bool
	}{
		{SectionGroups, "group:a.b_c", true}, {SectionGroups, "a", false}, {SectionGroups, "group:", false},
		{SectionTagOwners, "tag:web-1", true}, {SectionTagOwners, "tag:1web", false}, {SectionTagOwners, "tag:a_b", false},
		{SectionHosts, "nas", true}, {SectionHosts, "a@b", false}, {SectionHosts, "10.0.0.1", false},
		{SectionIPSets, "ipset:x", true}, {SectionPostures, "x", false},
	} {
		if nameOK(tc.section, tc.name) != tc.want {
			t.Errorf("%s in %s", tc.name, tc.section)
		}
	}
}

// found writes the findings as "severity code problem detail line".
func found(list []Finding) []string {
	var out []string
	for _, f := range list {
		parts := slices.DeleteFunc([]string{string(f.Severity), string(f.Code), string(f.Problem), f.Detail},
			func(s string) bool { return s == "" })
		out = append(out, strings.Join(parts, " "))
	}
	return out
}

func TestLintOfAGoodPolicy(t *testing.T) {
	// Tailscale took this policy.
	findings, more := mustParse(t, sample).Lint(nil)
	equalLists(t, "findings", found(findings), []string{"info mixed"})
	if more {
		t.Error("there are more")
	}
}

func TestLint(t *testing.T) {
	headscale := &Tailnet{Headscale: true}
	for _, tc := range []struct {
		text    string
		tailnet *Tailnet
		want    string
	}{
		{`"groups": {"group:a": []}`, nil, "info unused group:a"},
		{`"groups": {"group:a": ["group:b"]}`, nil, "error selector not_allowed_here group:b"},
		{`"groups": {"a": []}`, nil, "error bad_name a"},
		{`"groups": {"group:a": ["x@y", "x@y"]}`, nil, "warning duplicate_value x@y"},
		{`"groups": {"group:a": [], "group:a": []}`, nil, "warning duplicate_key"},
		{`"groups": {"group:a": [], "group:a": []}`, headscale, "error duplicate_key"},
		{`"groups": {"group:a": [1]}`, nil, "error wrong_type not_a_string"},
		{`"groups": []`, nil, "error wrong_type groups"},
		{`"groups": {}, "groups": {}`, nil, "warning duplicate_section groups"},
		{`"groups": {}, "groups": {}`, headscale, "error duplicate_section groups"},
		{`"Groups": {}`, nil, "warning odd_case Groups"},
		{`"something": {}`, nil, "info unknown_section something"},
		{`"hosts": {"h": "x"}`, nil, "error bad_address x"},
		{`"hosts": {"h": "10.0.0.1/33"}`, nil, "error bad_address 10.0.0.1/33"},
		{`"hosts": {"h": "10.0.0.1"}`, nil, "info unused h"},
		{`"ipsets": {"ipset:a": ["add host:x"]}`, nil, "error selector undefined add host:x"},
		{`"ipsets": {"ipset:a": ["ipset:a"]}`, nil, "error selector not_allowed_here ipset:a"},
		{`"ipsets": {}`, headscale, "error not_on_headscale ipsets"},
		{`"postures": {}`, headscale, "error not_on_headscale postures"},
		{`"derpMap": {}`, headscale, "warning not_on_headscale derpMap"},
		{`"defaultSrcPosture": ["posture:x"]`, nil, "error selector undefined posture:x"},
		{`"autoApprovers": {"routes": {"10.0.0.1": []}}`, nil, "error bad_address 10.0.0.1"},
		{`"autoApprovers": {"services": {"web": []}}`, nil, "error bad_name web"},
		{`"autoApprovers": {"exitNode": ["tag:x"]}`, nil, "error selector undefined tag:x"},
		{`"autoApprovers": {"exitNode": ["*"]}`, nil, "error selector not_allowed_here *"},
		{`"acls": [{"action": "deny", "src": ["*"], "dst": ["*:*"]}]`, nil, "error bad_action deny"},
		{`"acls": [{"action": "accept", "src": ["*"]}]`, nil, "error missing_field dst"},
		{`"acls": [{"action": "accept", "src": ["*"], "dst": ["*:70000"]}]`, nil, "error selector bad_ports *:70000"},
		{`"acls": [{"action": "accept", "src": ["*"], "dst": ["*"]}]`, nil, "error selector bad_ports *"},
		{`"acls": [{"action": "accept", "src": ["*"], "dst": ["*:*"], "proto": "x"}]`, nil, "error bad_protocol x"},
		{`"acls": [{"action": "accept", "users": ["*"], "ports": ["*:*"]}]`, nil, "warning legacy_field"},
		{`"acls": [{"Action": "accept", "src": ["*"], "dst": ["*:*"]}]`, nil, "warning odd_case"},
		{`"acls": [{"action": "accept", "src": ["*"], "dst": ["*:*"], "x": 1}]`, nil, "info unknown_field x"},
		{`"acls": [{"action": "accept", "src": ["autogroup:members"], "dst": ["*:*"]}]`, nil, "warning legacy_autogroup autogroup:members"},
		{`"acls": [{"action": "accept", "src": ["autogroup:new"], "dst": ["*:*"]}]`, nil, "warning selector unknown_autogroup autogroup:new"},
		{`"acls": [{"action": "accept", "src": ["autogroup:admin"], "dst": ["*:*"]}]`, headscale, "error selector not_on_headscale autogroup:admin"},
		{`"acls": [{"action": "accept", "src": ["autogroup:tagged"], "dst": ["autogroup:self:*"]}]`, nil, "error selector not_allowed_here autogroup:tagged"},
		{`"acls": [1]`, nil, "error wrong_type acls"},
		{`"acls": [], "grants": [{"src": ["*"], "dst": ["*"], "ip": ["22"]}, {"ip": ["22"], "dst": "*", "src": ["*"]}]`, nil, "warning duplicate_rule"},
		{`"grants": [{"src": ["*"], "dst": ["*"]}]`, nil, "error missing_field ip"},
		{`"grants": [{"src": ["*"], "dst": ["*"], "ip": ["x:1"]}]`, nil, "warning selector unknown_form x:1"},
		{`"grants": [{"src": ["*"], "dst": ["*"], "app": {"tailscale.com/cap/new": []}}]`, headscale, "error not_on_headscale tailscale.com/cap/new"},
		{`"ssh": [{"action": "x", "src": ["a@b"], "dst": ["autogroup:self"], "users": ["root"]}]`, nil, "error bad_action x"},
		{`"ssh": [{"action": "check", "checkPeriod": "1s", "src": ["a@b"], "dst": ["autogroup:self"], "users": ["root"]}]`, nil, "error bad_period 1s"},
		{`"ssh": [{"action": "accept", "checkPeriod": "1h", "src": ["a@b"], "dst": ["autogroup:self"], "users": ["root"]}]`, headscale, "error bad_period 1h"},
		{`"nodeAttrs": [{"target": ["*"], "attr": ["funnel"]}]`, headscale, "error not_on_headscale funnel"},
		{`"nodeAttrs": [{"target": ["*"], "attr": ["disable-cache-network-maps"]}]`, headscale, "info no_effect disable-cache-network-maps"},
		{`"nodeAttrs": [{"target": ["*"], "ipPool": ["100.64.0.0/16"]}]`, headscale, "error not_on_headscale ipPool"},
		{`"tests": [{"src": "a@b", "accept": ["a@b:*"]}]`, nil, "error selector needs_one_port a@b:*"},
		{`"tests": [{"src": "a@b", "allow": ["a@b:22"]}]`, nil, "warning legacy_field"},
		{`"groups": {}`, nil, "warning no_access_rules"},
		{`"tagOwners": {"tag:a": []}`, &Tailnet{Devices: []Device{}}, "info unused tag:a"},
		{`"tagOwners": {}`, &Tailnet{Devices: []Device{webServer}}, "warning unowned_tag tag:web"},
	} {
		findings, _ := mustParse(t, "{"+tc.text+"}").Lint(tc.tailnet)
		if !slices.Contains(found(findings), tc.want) {
			t.Errorf("%s: no %q in %q", tc.text, tc.want, found(findings))
		}
	}
	// Without the devices, a tag can be in use.
	findings, _ := mustParse(t, `{"tagOwners": {"tag:a": []}, "acls": []}`).Lint(nil)
	equalLists(t, "findings", found(findings), nil)
	findings, _ = mustParse(t, "{\"acls\": [\n{\"action\": \"accept\", \"src\": [\"*\",\n\"tag:x\"], \"dst\": [\"*:*\"]}]}").Lint(nil)
	if len(findings) != 1 || findings[0].Line != 3 || findings[0].Path != "/acls/0/src/1" {
		t.Errorf("%+v", findings)
	}
	many := strings.Repeat(`{"action": "x", "src": ["a"], "dst": ["b"]},`, 1000)
	if findings, more := mustParse(t, `{"acls": [`+many+`]}`).Lint(nil); len(findings) != maxFindings || !more {
		t.Errorf("%d findings, more %v", len(findings), more)
	}
}

func TestLocate(t *testing.T) {
	f := mustParse(t, sample)
	line := strings.Count(sample[:strings.Index(sample, `"src":    ["carol@example.com"]`)], "\n") + 1
	if got := f.Locate("Line " + numbered("", line)[line-1] + ", column 4: invalid src"); len(got) == 0 || got[0] != "/acls/12" {
		t.Errorf("%v", got)
	}
	got := f.Locate(`tag "tag:guest" not found in tagOwners`)
	for _, p := range []Path{"/acls/10", "/tagOwners/tag:guest"} {
		if !slices.Contains(got, p) {
			t.Errorf("%s is not in %v", p, got)
		}
	}
	for _, message := range []string{"", "internal error", "line 0", "line 9999999", strings.Repeat("ж", 10_001)} {
		if got := f.Locate(message); len(got) > 0 && message != "line 0" {
			t.Errorf("%q: %v", clip(message, 20), got)
		}
	}
	for p, want := range map[Path]Path{
		"/acls/3/dst/0": "/acls/3", "/groups/group:a/1": "/groups/group:a", "/derpMap/Regions/28": "/derpMap",
		"/autoApprovers/exitNode/0": "/autoApprovers/exitNode", "/autoApprovers": "/autoApprovers",
		"/autoApprovers/routes/10.0.0.0~18/0": "/autoApprovers/routes/10.0.0.0~18", "": "",
	} {
		if got := elementOf(p); got != want {
			t.Errorf("%s is part of %s", p, got)
		}
	}
}

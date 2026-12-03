package policy

// Cases of Android's BundledTemplatesTest.kt, TemplateEngineTest.kt,
// TemplateExpandTest.kt, TemplateConditionsTest.kt, TemplateRulesTest.kt and
// NetworkTemplatesTest.kt (c2224f4b).

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
)

const templateNames = `{
	"groups": {
		"group:admins":  ["alice@example.com"],
		"group:family":  ["mom@example.com", "dad@example.com"],
	},
	"tagOwners": {
		"tag:tv":  ["alice@example.com"],
		"tag:web": ["alice@example.com"],
	},`

var (
	templateACLs = templateNames + `
	"acls": [
		{"action": "accept", "src": ["autogroup:member"], "dst": ["autogroup:self:22,443"]},
	],
}
`
	templateGrants = templateNames + `
	"grants": [
		{"src": ["autogroup:member"], "dst": ["autogroup:self"], "ip": ["22", "443"]},
	],
}
`
)

const templateEmpty = "{\n}\n"

func items(list ...string) ParamValue { return ParamValue{Items: list} }

func bundled(t *testing.T, id string) *Template {
	t.Helper()
	list, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(tp *Template) bool { return tp.ID == id })
	if i < 0 {
		t.Fatalf("there is no template %s", id)
	}
	return list[i]
}

// planned plans with the defaults and some values.
func planned(tp *Template, text string, values map[string]ParamValue, tailnet *Tailnet) TemplatePlan {
	all := tp.Defaults()
	maps.Copy(all, values)
	return tp.Plan(text, all, tailnet, "ru")
}

func applied(t *testing.T, tp *Template, text string, values map[string]ParamValue, tailnet *Tailnet) *Model {
	t.Helper()
	p := planned(tp, text, values, tailnet)
	if !p.Ready() {
		t.Fatalf("%s: %+v", tp.ID, p.Issues)
	}
	// The edits are normal ones, and make what the plan shows.
	got, err := Apply(text, p.Edits...)
	if err != nil || got != p.Text || p.Diff == nil || p.Diff.Same {
		t.Fatalf("%s: %v\n%s\n%s", tp.ID, err, got, p.Text)
	}
	for _, c := range p.Diff.Changes {
		if c.Kind == Removed || c.Kind == Reordered {
			t.Errorf("%s removes or moves something: %+v", tp.ID, c)
		}
	}
	return mustParse(t, p.Text).Model()
}

func TestBundledTemplates(t *testing.T) {
	list, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(templateFiles, "templates/*.json")
	if err != nil || len(files) != len(list)+1 {
		t.Errorf("%d files for %d templates: %v", len(files), len(list), err)
	}
	for _, tp := range list {
		texts := []LocalText{tp.Title, tp.Description}
		for _, p := range tp.Params {
			texts = append(texts, p.Label)
		}
		for _, c := range tp.Checks {
			if c.Note != nil {
				texts = append(texts, c.Note)
			}
		}
		for _, l := range texts {
			if l["ru"] == "" {
				t.Errorf("%s: %v has no Russian text", tp.ID, l)
			}
			if l.In("ja") != l["en"] {
				t.Errorf("%s: another language is not English", tp.ID)
			}
		}
	}
}

// aValue is what a person could choose.
func aValue(p *TemplateParam, headscale bool) ParamValue {
	switch p.Kind {
	case ParamBool:
		return ParamValue{On: true}
	case ParamPort:
		return items("443")
	case ParamHost:
		return items("100.64.0.10")
	case ParamCIDR:
		return items("10.0.0.0/24")
	case ParamChoice:
		return items(p.Options[0].Value)
	case ParamGroup:
		return items("group:admins")
	case ParamUser:
		return items("alice@example.com")
	case ParamText:
		return items("sample")
	case ParamSelector:
		kinds := p.Allow
		if len(kinds) == 0 {
			kinds = SlotKinds(p.Slot, headscale)
		}
		if !slices.Contains(kinds, SelectTag) {
			return items("group:admins")
		}
	}
	return items("tag:web")
}

func TestEveryTemplateWithEveryPolicy(t *testing.T) {
	list, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range list {
		for _, headscale := range []bool{false, true} {
			chosen := map[string]ParamValue{}
			missing := false
			for i := range tp.Params {
				p := &tp.Params[i]
				if d := tp.Defaults()[p.ID]; len(d.Items) == 0 && !d.On {
					chosen[p.ID] = aValue(p, headscale)
					missing = missing || (p.Required && p.Kind != ParamBool)
				}
			}
			for name, text := range map[string]string{
				"empty": templateEmpty, "acls": templateACLs, "grants": templateGrants, "sample": sample,
				"windows": strings.ReplaceAll(templateACLs, "\n", "\r\n"),
			} {
				tailnet := &Tailnet{Headscale: headscale}
				if missing {
					if p := planned(tp, text, nil, tailnet); p.Ready() || p.Text != "" || len(p.Edits) > 0 || p.Diff != nil {
						t.Errorf("%s into %s without values: %+v", tp.ID, name, p)
					}
				}
				p := planned(tp, text, chosen, tailnet)
				switch {
				case headscale && tp.Headscale.Supported == HeadscaleNone:
					if !slices.Contains(p.Issues, TemplateIssue{Kind: TemplateNotOnHeadscale}) || p.Text != "" {
						t.Errorf("%s on Headscale: %+v", tp.ID, p)
					}
				case p.Ready():
					mustParse(t, p.Text)
					if p.Text == text || len(p.Diff.Changes) == 0 {
						t.Errorf("%s into %s changed nothing", tp.ID, name)
					}
				case !slices.Equal(p.Issues, []TemplateIssue{{Kind: TemplateNothing}}):
					t.Errorf("%s into %s, Headscale %v: %+v", tp.ID, name, headscale, p.Issues)
				}
			}
		}
	}
}

// made makes a template for a test.
func made(t *testing.T, params, checks, fragments, more string) *Template {
	t.Helper()
	tp, err := parseTemplate([]byte(`{"schema": 1, "id": "t", "version": 1, "category": "access",
		"title": {"en": "T"}, "description": {"en": "D"},
		"params": ` + params + `, "checks": ` + checks + `, "fragments": ` + fragments + more + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return tp
}

const testParams = `[
	{"id": "who", "kind": "selector", "slot": "acl-src", "label": {"en": "Who"}, "multi": true},
	{"id": "ports", "kind": "port", "label": {"en": "Ports"}, "multi": true, "default": ["22"]},
	{"id": "full", "kind": "bool", "label": {"en": "Full"}},
	{"id": "name", "kind": "text", "format": "name", "label": {"en": "Name"}},
	{"id": "addr", "kind": "host", "label": {"en": "Address"}}]`

func TestAccessRulesInTheFilesOwnForm(t *testing.T) {
	tp := made(t, testParams, "[]", `{"access": [{"src": ["{{who}}"], "dst": ["tag:web"], "ports": ["{{ports}}"], "proto": "tcp"}]}`, "")
	values := map[string]ParamValue{"who": items("group:admins"), "ports": items("80", "443")}
	a := applied(t, tp, templateACLs, values, nil).ACLs[1]
	equalLists(t, "dst", a.Dst, []string{"tag:web:80,443"})
	if a.Action != "accept" || a.Proto != "tcp" {
		t.Errorf("%+v", a)
	}
	equalLists(t, "ip", applied(t, tp, templateGrants, values, nil).Grants[1].IP, []string{"tcp:80", "tcp:443"})
	if m := applied(t, tp, templateEmpty, values, nil); len(m.Grants) != 1 {
		t.Errorf("%+v", m)
	}
	if m := applied(t, tp, templateEmpty, values, &Tailnet{Headscale: true}); len(m.ACLs) != 1 {
		t.Errorf("%+v", m)
	}
	// Nothing for one side: no rule.
	equalLists(t, "issues", planned(tp, templateACLs, nil, nil).Issues, []TemplateIssue{{Kind: TemplateNothing}})
	// With via it is always a grant.
	tp = made(t, "[]", "[]", `{"access": [{"src": ["*"], "dst": ["tag:web"], "ports": ["22", "*"], "via": ["tag:exit"]}]}`, "")
	g := applied(t, tp, templateACLs, nil, nil).Grants[0]
	equalLists(t, "ip", g.IP, []string{"*"})
	equalLists(t, "via", g.Via, []string{"tag:exit"})
	// A device with tags has no "own devices".
	tp = made(t, testParams, "[]", `{"access": [{"src": ["{{who}}"], "dst": ["autogroup:self"]}]}`, "")
	p := planned(tp, templateACLs, map[string]ParamValue{"who": items("alice@example.com", "tag:tv")}, nil)
	equalLists(t, "issues", p.Issues, []TemplateIssue{{Kind: TemplateSelfNoOwner, Value: "tag:tv"}})
}

func TestConditionsCommentsAndWhatIsThere(t *testing.T) {
	tp := made(t, testParams, "[]", `[
		{"nodeAttrs": [{"target": ["{{who}}"], "attr": ["funnel"]}, {"when": "param:full", "target": ["{{who}}"], "attr": ["drive:share"]}]},
		{"when": "headscale", "tagOwners": {"tag:hs": ["{{who}}"]}},
		{"when": "style:acls && !param:full", "groups": {"group:acl-only": ["{{who}}"]}}]`, "")
	sections := func(p TemplatePlan) []Section {
		var out []Section
		for _, e := range p.Edits {
			out = append(out, e.Section)
		}
		return out
	}
	values := map[string]ParamValue{"who": items("a@b")}
	equalLists(t, "sections", sections(planned(tp, templateACLs, values, nil)), []Section{SectionNodeAttrs, SectionGroups})
	values["full"] = ParamValue{On: true}
	equalLists(t, "sections", sections(planned(tp, templateACLs, values, &Tailnet{Headscale: true})),
		[]Section{SectionNodeAttrs, SectionNodeAttrs, SectionTagOwners})

	tp = made(t, testParams, "[]", `{"grants": [{"comment": {"en": "For {{who|join}}", "ru": "Для {{who|join}}"}, "src": ["{{who}}"], "dst": ["*"], "ip": ["*"]}]}`, "")
	g := applied(t, tp, templateGrants, map[string]ParamValue{"who": items("a@b", "c@d")}, nil).Grants[1]
	if g.Origin.Note != "Для a@b,c@d" || len(g.Origin.Extra) > 0 {
		t.Errorf("%+v", g)
	}

	tp = made(t, "[]", "[]", `{"grants": [
		{"src": ["autogroup:member"], "dst": ["autogroup:self"], "ip": ["22", "443"]},
		{"src": ["*"], "dst": ["*"], "ip": ["*"]}, {"src": ["*"], "dst": ["*"], "ip": ["*"]}]}`, "")
	p := planned(tp, templateGrants, nil, nil)
	if p.Kept != 2 || len(p.Edits) != 1 || !slices.Contains(riskKinds(p.Diff.Risks), RiskWildcardSource) {
		t.Errorf("%+v", p)
	}
	equalLists(t, "issues", planned(tp, p.Text, nil, nil).Issues, []TemplateIssue{{Kind: TemplateNothing}})
}

func TestListsAreExtended(t *testing.T) {
	tp := made(t, testParams, "[]",
		`{"groups": {"group:family": ["{{who}}"], "group:{{name}}": ["{{who}}"]}, "tagOwners": {"tag:tv": ["alice@example.com"]}}`, "")
	m := applied(t, tp, templateACLs, map[string]ParamValue{"who": items("mom@example.com", "kid@example.com"), "name": items("kids")}, nil)
	equalLists(t, "family", m.Groups[1].Values, []string{"mom@example.com", "dad@example.com", "kid@example.com"})
	equalLists(t, "kids", m.Groups[2].Values, []string{"mom@example.com", "kid@example.com"})
	if p := planned(tp, templateACLs, map[string]ParamValue{"who": items("x@y")}, nil); len(p.Edits) != 1 || p.Kept != 1 {
		t.Errorf("%+v", p)
	}

	tp = made(t, testParams, "[]", `{"autoApprovers": {"routes": {"10.0.0.0/24": ["{{who}}"]}, "exitNode": ["{{who}}"]}}`, "")
	once := planned(tp, templateACLs, map[string]ParamValue{"who": items("tag:tv")}, nil).Text
	a := applied(t, tp, once, map[string]ParamValue{"who": items("group:admins", "tag:tv")}, nil).AutoApprovers
	equalLists(t, "exit nodes", a.ExitNode, []string{"tag:tv", "group:admins"})
	equalLists(t, "routes", a.Routes[0].Values, []string{"tag:tv", "group:admins"})

	tp = made(t, testParams, "[]", `{"hosts": {"nas": "{{addr}}"}}`, "")
	first := planned(tp, templateEmpty, map[string]ParamValue{"addr": items("10.0.0.2")}, nil)
	if !first.Ready() {
		t.Fatalf("%+v", first.Issues)
	}
	for address, want := range map[string]TemplateIssue{
		"10.0.0.2":   {Kind: TemplateNothing},
		"10.0.0.3":   {Kind: TemplateConflict, Param: "nas", Value: "10.0.0.3", Existing: "10.0.0.2"},
		"10.0.0.300": {Kind: TemplateBadValue, Param: "addr", Value: "10.0.0.300"},
	} {
		p := planned(tp, first.Text, map[string]ParamValue{"addr": items(address)}, nil)
		if len(p.Issues) == 0 || p.Issues[0] != want || p.Text != "" {
			t.Errorf("%s: %+v", address, p)
		}
	}
}

func TestParamValues(t *testing.T) {
	for _, tc := range []struct {
		kind          ParamKind
		format, value string
		want          bool
	}{
		{ParamPort, "", "8000-8100", true}, {ParamPort, "", "http", false}, {ParamPort, "", "99999", false},
		{ParamCIDR, "", "192.168.1.0/24", true}, {ParamCIDR, "", "192.168.1.0", false}, {ParamHost, "", "10.0.0.0/8", false},
		{ParamText, "tag-name", "web-1", true}, {ParamText, "tag-name", "1web", false},
		{ParamText, "duration", "12h", true}, {ParamText, "duration", "12", false},
		{ParamText, "login", "a@", true}, {ParamText, "login", "a", false},
		{ParamText, "", "a\nb", false}, {ParamText, "", " ", false}, {ParamText, "", "\xff", false},
		{ParamText, "", strings.Repeat("ж", 200), true}, {ParamText, "", strings.Repeat("x", 201), false},
		{ParamChoice, "", "other", false},
	} {
		if got := valueOK(&TemplateParam{Kind: tc.kind, Format: tc.format}, tc.value); got != tc.want {
			t.Errorf("%s %q: %q", tc.kind, tc.format, tc.value)
		}
	}
	one := made(t, testParams, "[]", `{"hosts": {"nas": "{{addr}}"}}`, "")
	p := planned(one, templateEmpty, map[string]ParamValue{"addr": items("10.0.0.1", "10.0.0.2")}, nil)
	equalLists(t, "issues", p.Issues, []TemplateIssue{{Kind: TemplateBadValue, Param: "addr", Value: "10.0.0.2"}})
	if p := planned(one, "{ nope", nil, nil); !slices.Equal(p.Issues, []TemplateIssue{{Kind: TemplateUnreadable}}) {
		t.Errorf("%+v", p)
	}
	// A value is never read as a template.
	group := made(t, testParams, "[]", `{"groups": {"group:a": ["{{who}}"]}}`, "")
	m := applied(t, group, templateEmpty, map[string]ParamValue{"who": items("{{name}}", `"], "x": ["`)}, nil)
	equalLists(t, "members", m.Groups[0].Values, []string{"{{name}}", `"], "x": ["`})
	if len(m.Sections) != 1 {
		t.Errorf("%+v", m.Sections)
	}
}

func TestAccessOpen(t *testing.T) {
	tp := made(t, testParams,
		`[{"id": "open", "kind": "access-open", "src": ["{{who}}"], "dst": ["tag:tv"], "ports": ["{{ports}}"], "proto": "tcp"}]`,
		`{"access": [{"when": "!check:open", "src": ["{{who}}"], "dst": ["tag:tv"], "ports": ["22"]}]}`, "")
	open := `{"acls": [{"action": "accept", "src": ["group:admins"], "dst": ["tag:tv:*"]}]}`
	admins := map[string]ParamValue{"who": items("group:admins")}
	p := planned(tp, open, admins, nil)
	equalLists(t, "paths", p.Checks[0].Paths, []Path{"/acls/0"})
	equalLists(t, "issues", p.Issues, []TemplateIssue{{Kind: TemplateNothing}})

	if p := planned(tp, open, map[string]ParamValue{"who": items("alice@example.com")}, nil); p.Checks[0].Holds {
		t.Error("it is open for someone else")
	}
	// None of these is certainly open. If one counted as open, the template
	// would leave out the rule, and say that all is well.
	for _, change := range [][2]string{
		{`}]}`, `, "proto": "udp"}]}`},
		{`}]}`, `, "srcPosture": ["posture:x"]}]}`},
		{`}]}`, `, "something": 1}]}`},
		{`}]}`, `}], "defaultSrcPosture": ["posture:x"]}`},
		{`}]}`, `}], "something": 1}`},
		{`}]}`, `}, {"action": "deny", "src": ["*"], "dst": ["*:*"]}]}`},
		{`tag:tv:*`, `tag:tv:80`},
		{`"acls": [{"action": "accept", "src": ["group:admins"], "dst": ["tag:tv:*"]}]`,
			`"grants": [{"src": ["group:admins"], "dst": ["tag:tv"], "ip": ["*"], "via": ["tag:x"]}]`},
	} {
		text := strings.Replace(open, change[0], change[1], 1)
		if p := planned(tp, text, admins, nil); text == open || p.Checks[0].Holds || !p.Ready() {
			t.Errorf("%s: %+v", text, p)
		}
	}
}

func TestRelayDevices(t *testing.T) {
	tp := made(t, testParams, `[{"id": "d", "kind": "relay-devices", "relays": ["tag:relay"], "clients": ["{{who}}"]}]`,
		`{"grants": [{"src": ["{{who}}"], "dst": ["tag:relay"], "app": {"tailscale.com/cap/relay": []}}]}`, "")
	check := func(who string, devices ...Device) CheckResult {
		return planned(tp, templateGrants, map[string]ParamValue{"who": items(who)}, &Tailnet{Devices: devices}).Checks[0]
	}
	equalLists(t, "broad", check("autogroup:member").Broad, []string{"autogroup:member"})
	phone := Device{ID: "1", OS: "Android", Tags: []string{"tag:relay"}, Addresses: []string{"100.64.0.9"}}
	old := Device{ID: "2", ClientVersion: "1.84.3-t1", Tags: []string{"tag:tv"}}
	if c := check("tag:tv", phone, old); !c.Holds || !slices.Equal(c.Relays, []RelayNote{{"1", RelayCannot}, {"2", RelayTooOld}}) {
		t.Errorf("%+v", c)
	}
	if c := check("tag:tv"); c.Holds {
		t.Errorf("%+v", c)
	}
	for version, want := range map[string]bool{"1.85.9": true, "1.86.0": false, "2.0": false, "0.9": true, "": false, "x.1": false} {
		if tooOldForRelays(version) != want {
			t.Error(version)
		}
	}
}

func TestSuggested(t *testing.T) {
	tp := made(t, "[]", `[{"id": "cache", "kind": "node-attr", "attrs": ["cache-network-maps"]}]`,
		`{"nodeAttrs": [{"target": ["autogroup:member"], "attr": ["cache-network-maps"]}]}`,
		`, "suggest": [{"page": "attributes", "slot": "after", "when": "!check:cache"}], "headscale": {"supported": "partial"}`)
	if !tp.Suggested("attributes", "after", templateEmpty, nil) || !tp.Suggested("attributes", "after", templateEmpty, &Tailnet{Headscale: true}) {
		t.Error("it is not suggested")
	}
	on := planned(tp, templateEmpty, nil, nil).Text
	if tp.Suggested("attributes", "before", templateEmpty, nil) || tp.Suggested("access", "after", templateEmpty, nil) ||
		tp.Suggested("attributes", "after", on, nil) || tp.Suggested("attributes", "after", "{", nil) {
		t.Error("it is suggested in the wrong place")
	}
}

func TestExpand(t *testing.T) {
	b := func() *bindings {
		return &bindings{
			t: &Template{Params: []TemplateParam{
				{ID: "hosts", Kind: ParamSelector, Multi: true}, {ID: "ports", Kind: ParamPort, Multi: true},
				{ID: "one", Kind: ParamSelector}, {ID: "none", Kind: ParamSelector, Multi: true},
				{ID: "single", Kind: ParamSelector}, {ID: "on", Kind: ParamBool}, {ID: "off", Kind: ParamBool},
			}},
			values: map[string]ParamValue{
				"hosts": items("a", "b"), "ports": items("22", "80"), "one": items("x"), "on": {On: true},
			},
		}
	}
	for in, want := range map[string]string{
		`["first","{{hosts}}","last"]`:                      `["first","a","b","last"]`,
		`["first","{{none}}"]`:                              `["first"]`,
		`["{{hosts}}:{{ports}}"]`:                           `["a:22","a:80","b:22","b:80"]`,
		`["{{none}}:{{ports}}"]`:                            `[]`,
		`["{{hosts}}:{{ports|join}}"]`:                      `["a:22,80","b:22,80"]`,
		`{"k":"{{ports|join}}"}`:                            `{"k":"22,80"}`,
		`["{{ports|join}}"]`:                                `["22,80"]`,
		`["{{on}}",{"k":"is {{off}}"}]`:                     `[true,{"k":"is false"}]`,
		`{"k":"{{off}}"}`:                                   `{"k":false}`,
		`{"dst":"{{hosts}}"}`:                               `{"dst":["a","b"]}`,
		`{"a":1,"b":"{{none}}","c":3}`:                      `{"a":1,"c":3}`,
		`{"a":1,"b":"{{single}}"}`:                          `{"a":1}`,
		`{"note":"for {{one}}"}`:                            `{"note":"for x"}`,
		`{"group:{{one}}":["{{hosts}}"]}`:                   `{"group:x":["a","b"]}`,
		`{"n":5,"b":false,"z":null,"o":{"in":["{{one}}"]}}`: `{"n":5,"b":false,"z":null,"o":{"in":["x"]}}`,
	} {
		v, err := parseValue(in)
		if err != nil {
			t.Fatal(err)
		}
		bound := b()
		if got := bound.expand(v).source(); got != want || bound.err != nil {
			t.Errorf("%s becomes %s, %v, want %s", in, got, bound.err, want)
		}
	}
	for _, in := range []string{`{"note":"for {{hosts}}"}`, `{"{{hosts}}":1}`, `["{{ghost}}"]`, `{"k":"{{ghost}}"}`} {
		v, err := parseValue(in)
		if err != nil {
			t.Fatal(err)
		}
		bound := b()
		if bound.expand(v); bound.err == nil {
			t.Errorf("%s is not refused", in)
		}
	}
	bound := b()
	equalLists(t, "strings", bound.strings([]string{"{{hosts}}", "{{on}}", "x"}), []string{"a", "b", "x"})
	long := make([]string, 200)
	bound.values["hosts"], bound.values["ports"] = ParamValue{Items: long}, ParamValue{Items: long}
	if bound.itemsFor("{{hosts}}:{{ports}}"); bound.err == nil {
		t.Error("40,000 items are not too many")
	}
}

func TestConditions(t *testing.T) {
	for _, tc := range []struct {
		condition string
		facts     []string
		want      bool
	}{
		{"check:a", []string{"check:a"}, true},
		{"!check:a", []string{"check:a"}, false},
		{"!!check:a", []string{"check:a"}, true},
		{"check:a && param:b", []string{"check:a"}, false},
		{"check:a || param:b", []string{"param:b"}, true},
		{"param:mode=check", []string{"param:mode=check"}, true},
		{"a || b && c", []string{"a"}, true},
		{"a || b && c", []string{"b"}, false},
		{"(a || b) && c", []string{"a"}, false},
		{"(a || b) && c", []string{"a", "c"}, true},
		{"!(check:attrs && check:grant)", []string{"check:attrs"}, true},
		{"!(check:attrs && check:grant)", []string{"check:attrs", "check:grant"}, false},
	} {
		c, err := parseCondition(tc.condition)
		if err != nil {
			t.Error(err)
			continue
		}
		if got := c.eval(func(name string) bool { return slices.Contains(tc.facts, name) }); got != tc.want {
			t.Errorf("%s with %v is %v", tc.condition, tc.facts, got)
		}
	}
	for _, bad := range []string{
		"", "&&", "a &&", "(a", "a)", "a b", "A", "a & b", "a | b", "()", "!", "! || a", strings.Repeat("x", 301), "param:x y",
		strings.Repeat("(", 300), strings.Repeat("!", 300),
	} {
		if _, err := parseCondition(bad); err == nil {
			t.Errorf("%q can be read", bad)
		}
	}
}

func TestBrokenTemplates(t *testing.T) {
	const good = `{"schema": 1, "id": "t", "version": 1, "category": "access", "title": {"en": "T"}, "description": {"en": "D"},
		"docs": [{"title": {"en": "X"}, "url": "https://tailscale.com/x"}],
		"params": [{"id": "who", "kind": "selector", "slot": "acl-src", "label": {"en": "Who"}, "multi": true}],
		"checks": [{"id": "c", "kind": "grant-app", "cap": "x"}],
		"fragments": {"access": [{"when": "check:c", "src": ["{{who}}"], "dst": ["*"]}], "groups": {"group:a": ["{{who}}"]}}}`
	if _, err := parseTemplate([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"schema": 1`, `"schema": 2`},
		{`"id": "t"`, `"id": "T"`},
		{`"version": 1`, `"version": 0`},
		{`"version": 1`, `"version": 1, "minApp": "9.0"`},
		{`"title": {"en": "T"}`, `"title": {"ru": "T"}`},
		{`https://tailscale.com/x`, `http://tailscale.com/x`},
		{`https://tailscale.com/x`, `https://tailscale.com.evil.example/x`},
		{`https://tailscale.com/x`, `https://a@tailscale.com/x`},
		{`"slot": "acl-src"`, `"slot": "other"`},
		{`"kind": "selector"`, `"kind": "other"`},
		{`"multi": true}]`, `"default": ["a"]}]`},
		{`"kind": "grant-app", "cap": "x"`, `"kind": "grant-app"`},
		{`"when": "check:c"`, `"when": "check:other"`},
		{`"when": "check:c"`, `"when": "code:c"`},
		{`"when": "check:c"`, `"when": 1`},
		{`["{{who}}"], "dst"`, `["{{other}}"], "dst"`},
		{`["{{who}}"], "dst"`, `["{{who}"], "dst"`},
		{`"dst": ["*"]`, `"dst": "*"`},
		{`"dst": ["*"]`, `"dst": ["*"], "other": ["x"]`},
		{`"group:a": ["{{who}}"]`, `"group:{{who}}": ["x"]`},
		{`"group:a": ["{{who}}"]`, `"group:a": "x"`},
		// Nothing but what it adds can be changed.
		{`"groups": {`, `"derpMap": {`},
		{`"fragments": {`, `"fragments": [1], "x": {`},
	} {
		text := strings.Replace(good, change[0], change[1], 1)
		if _, err := parseTemplate([]byte(text)); text == good || err == nil {
			t.Errorf("%s is not refused", change[1])
		}
	}
}

func TestNetworkTemplates(t *testing.T) {
	plan := func(id, text string, values map[string]ParamValue) *Model {
		t.Helper()
		return applied(t, bundled(t, id), text, values, nil)
	}
	nothing := func(id, text string, values map[string]ParamValue) {
		t.Helper()
		equalLists(t, id, planned(bundled(t, id), text, values, nil).Issues, []TemplateIssue{{Kind: TemplateNothing}})
	}
	family := map[string]ParamValue{"who": items("group:family"), "exit": items()}
	m := plan("exit-nodes-group", templateACLs, family)
	equalLists(t, "dst", m.ACLs[len(m.ACLs)-1].Dst, []string{"autogroup:internet:*"})
	if m.AutoApprovers != nil {
		t.Error("exit nodes are approved without a tag")
	}
	nothing("exit-nodes-group", planned(bundled(t, "exit-nodes-group"), templateACLs, family, nil).Text, family)

	m = plan("subnet-router", templateGrants, map[string]ParamValue{"who": items("group:family"), "subnet": items("192.168.1.0/24")})
	if m.AutoApprovers == nil || len(m.AutoApprovers.Routes) != 1 || m.AutoApprovers.Routes[0].Name != "192.168.1.0/24" || len(m.Tests) > 0 {
		t.Errorf("%+v", m.AutoApprovers)
	}

	ssh := map[string]ParamValue{"admins": items("group:admins"), "servers": items("tag:web")}
	m = plan("ssh-admins", templateGrants, ssh)
	if m.SSH[0].Action != "check" || !slices.Equal(m.SSHTests[0].Check, []string{"root"}) ||
		!slices.Equal(m.Tests[0].Accept, []string{"tag:web:22"}) || !slices.Equal(m.Grants[1].IP, []string{"tcp:22"}) {
		t.Errorf("%+v", m)
	}
	ssh["mode"] = items("accept")
	p := planned(bundled(t, "ssh-admins"), templateGrants, ssh, nil)
	hasRisks(t, p.Diff.Risks, RiskSSHRoot)

	equalLists(t, "ip", plan("dns-server", templateGrants, nil).Grants[1].IP, []string{"udp:53", "tcp:53"})
	if m = plan("dns-server", templateACLs, nil); m.ACLs[1].Proto != "udp" || m.ACLs[2].Proto != "tcp" {
		t.Errorf("%+v", m.ACLs)
	}
	nothing("dns-server", sample, nil)

	allowAll := "{\n\t\"grants\": [\n\t\t{\"src\": [\"*\"], \"dst\": [\"*\"], \"ip\": [\"*\"]},\n\t],\n}\n"
	p = planned(bundled(t, "lock-down"), allowAll, nil, nil)
	if !p.Checks[0].Holds || !p.Ready() {
		t.Errorf("%+v", p)
	}
	if m = mustParse(t, p.Text).Model(); len(m.Grants) < 2 || m.Grants[0].Src[0] != "*" {
		t.Error("the rule that allows everything went away without a word")
	}

	m = plan("posture-tailscale-version", templateGrants, map[string]ParamValue{
		"who": items("group:family"), "dst": items("tag:web"), "version": items("1.98"),
	})
	equalLists(t, "posture", m.Postures[0].Assertions, []string{"node:tsVersion >= '1.98'"})
	equalLists(t, "posture", m.Grants[1].SrcPosture, []string{m.Postures[0].Name})
	p = planned(bundled(t, "posture-tailscale-version"), templateGrants, map[string]ParamValue{
		"who": items("group:family"), "dst": items("tag:web"), "version": items("1.9'"),
	}, nil)
	if p.Ready() || p.Issues[0].Kind != TemplateBadValue {
		t.Errorf("%+v", p.Issues)
	}

	m = plan("guests-exit-nodes", templateGrants, map[string]ParamValue{
		"guests": items("group:family"), "tester": items("mom@example.com"), "closed": items("alice@example.com", "tag:web"),
	})
	if len(m.Tests) != 1 || len(m.Tests[0].Deny) != 4 {
		t.Errorf("%+v", m.Tests)
	}

	// The test needs sides that have devices, if they are known.
	remote := bundled(t, "tailsocks-remote")
	tailnet := &Tailnet{Devices: []Device{
		{ID: "1", User: "mom@example.com", Addresses: []string{"100.64.0.1"}},
		{ID: "2", Tags: []string{"tag:web"}, Addresses: []string{"100.64.0.2"}},
	}}
	m = applied(t, remote, templateGrants, map[string]ParamValue{
		"managers": items("group:admins", "group:family"), "managed": items("tag:tv", "tag:web"),
	}, tailnet)
	if len(m.Tests) != 1 || m.Tests[0].Src != "group:family" || !slices.Equal(m.Tests[0].Accept, []string{"tag:web:28115"}) {
		t.Errorf("%+v", m.Tests)
	}
}

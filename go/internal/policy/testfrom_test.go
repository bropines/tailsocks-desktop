package policy

import (
	"strings"
	"testing"
)

func TestATestIsOnlyMadeFromWhatItCanSay(t *testing.T) {
	const around = `{"groups": {"group:dev": ["a@example.com"]}, "tagOwners": {"tag:web": ["group:dev"], "tag:db": []},
		"hosts": {"nas": "10.0.0.1"}, "postures": {"posture:a": ["node:os == 'macos'"]}, RULES}`
	acl := func(rest string) string { return `"acls": [{"action": "accept", ` + rest + `}]` }
	grant := func(rest string) string { return `"grants": [{` + rest + `}]` }
	for rules, want := range map[string]string{
		// As in Android: the first one that a test can name, and port 22 for all.
		acl(`"src": ["*", "group:dev", "tag:web"], "dst": ["tag:web:80,443", "*:22", "nas:*", "tag:web:80"]`): `src="group:dev" accept=["tag:web:80","nas:22"]`,
		acl(`"src": ["tag:web"], "proto": "udp", "dst": ["tag:db:1000-2000"]`):                                `src="tag:web" proto="udp" accept=["tag:db:1000"]`,
		grant(`"src": ["a@example.com"], "dst": ["tag:web"], "ip": ["icmp:*", "tcp:443", "22"]`):              `src="a@example.com" proto="tcp" accept=["tag:web:443"]`,
		grant(`"src": ["group:dev"], "dst": ["fd7a:115c:a1e0::1", "100.64.0.1"], "ip": ["*"]`):                `src="group:dev" accept=["[fd7a:115c:a1e0::1]:22","100.64.0.1:22"]`,

		acl(`"src": ["*"], "dst": ["tag:web:80"]`):                                      "! src",
		acl(`"src": ["autogroup:member"], "dst": ["tag:web:80"]`):                       "! src",
		acl(`"src": ["group:missing"], "dst": ["tag:web:80"]`):                          "! src",
		acl(`"src": ["group:dev"], "dst": ["*:80", "10.0.0.0/8:22"]`):                   "! dst",
		acl(`"src": ["group:dev"], "dst": ["tag:web", "tag:web:0"]`):                    "! dst",
		acl(`"src": ["group:dev"], "dst": ["autogroup:internet:443"]`):                  "! dst",
		acl(`"src": ["group:dev"], "proto": "icmp", "dst": ["tag:web:*"]`):              "! proto",
		acl(`"src": ["group:dev"], "proto": "6", "dst": ["tag:web:1"]`):                 "! proto",
		acl(`"users": ["group:dev"], "ports": ["tag:web:80"]`):                          "! rule",
		`"acls": [{"action": "new", "src": ["group:dev"], "dst": ["tag:web:80"]}]`:      "! action",
		grant(`"src": ["group:dev"], "dst": ["tag:web"], "app": {"example.com/a": []}`): "! ip",
		grant(`"src": ["group:dev"], "dst": ["tag:web"], "ip": ["icmp:*"]`):             "! ip",

		// Not more than is certain: a test knows none of these conditions.
		acl(`"src": ["group:dev"], "dst": ["tag:web:80"], "srcPosture": ["posture:a"]`):                        "! srcPosture",
		grant(`"src": ["group:dev"], "dst": ["tag:web"], "ip": ["22"], "srcPosture": ["posture:a"]`):           "! srcPosture",
		grant(`"src": ["group:dev"], "dst": ["tag:web"], "ip": ["22"], "via": ["tag:db"]`):                     "! via",
		acl(`"src": ["group:dev"], "dst": ["tag:web:80"], "new": 1`):                                           "! new",
		acl(`"src": ["group:dev"], "dst": ["tag:web:80"]`) + `, "defaultSrcPosture": ["posture:a"]`:            "! defaultSrcPosture",
		grant(`"src": ["group:dev"], "dst": ["tag:web"], "ip": ["22"]`) + `, "defaultSrcPosture": "posture:a"`: "! defaultSrcPosture",
	} {
		f := mustParse(t, strings.Replace(around, "RULES", rules, 1))
		section := SectionACLs
		if strings.HasPrefix(rules, `"grants"`) {
			section = SectionGrants
		}
		fields, doubt := f.TestFrom(PathOf(section, 0), false)
		var got []string
		for _, field := range fields {
			got = append(got, field.Key+"="+string(field.Value))
		}
		if doubt != "" {
			got = append(got, "!", doubt)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %s, not %s", rules, strings.Join(got, " "), want)
		}
		if doubt != "" {
			continue
		}
		// It is a test that the hints about the text have nothing against.
		text, err := Apply(f.Text(), Edit{Op: EditAddRule, Section: SectionTests, Fields: fields})
		if err != nil {
			t.Fatal(err)
		}
		made := mustParse(t, text)
		if n := len(made.Model().Tests); n != 1 || !made.Model().Tests[0].Origin.Editable() {
			t.Errorf("%s: %d tests", rules, n)
		}
		findings, _ := made.Lint(&Tailnet{})
		for _, found := range findings {
			if strings.HasPrefix(string(found.Path), "/tests") {
				t.Errorf("%s: %+v", rules, found)
			}
		}
	}
	if _, doubt := mustParse(t, `{"groups": {}}`).TestFrom("/groups/a", false); doubt != "rule" {
		t.Error(doubt)
	}
	for spec, want := range map[string]int{"*": 22, "0-65535": 22, "0": 0, "": 0, "x": 0, "443, 80": 443, "8000-8001,22": 8000} {
		if got := firstPort(spec); got != want {
			t.Errorf("%q: %d", spec, got)
		}
	}
}

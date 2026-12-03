package policy

import "testing"

func TestUseCounts(t *testing.T) {
	f := mustParse(t, `{"groups": {"group:a": ["a@b"]}, "hosts": {"nas": "10.0.0.1"}, "tagOwners": {"tag:a": ["group:a"]},
		"ipsets": {"ipset:x": ["add host:nas", "remove nas", "10.0.0.0/8"], "ipset:y": ["add ipset:x"]},
		"acls": [{"src": ["group:a", "nas"], "dst": ["nas:22", "tag:a:*", "nas", "ipset:x:80"]}],
		"ssh": [{"src": ["group:a"], "dst": ["tag:a"], "users": ["nas"]}]}`)
	counts := f.UseCounts()
	for name, want := range map[string]int{"group:a": 3, "nas": 5, "tag:a": 2, "ipset:x": 2, "ipset:y": 0} {
		if counts[name] != want || len(f.Uses(name)) != want {
			t.Errorf("%s: %d and %d, not %d", name, counts[name], len(f.Uses(name)), want)
		}
	}
}

func TestSections(t *testing.T) {
	f := mustParse(t, "{\"acls\": [\n\t// Part\n\t{},\n\t1,\n\t], \"hosts\": null, \"groups\": 7, \"disableIPv4\": \"x\"}")
	for s, want := range map[Section]int{SectionACLs: 2, SectionHosts: 0, SectionGroups: 1, SectionSSH: 0} {
		if got := f.Count(s); got != want {
			t.Errorf("%s has %d, not %d", s, got, want)
		}
	}
	if !f.HasKind(SectionACLs) || f.HasKind(SectionDisableIPv4) || f.HasKind(SectionSSH) {
		t.Error("wrong kinds")
	}
	if f.Heading("/acls/0") != "Part" || f.Heading("/acls/1") != "" || f.Heading("/acls/9") != "" {
		t.Errorf("%q", f.Heading("/acls/0"))
	}
	if !IsSection("ACLs") || IsSection("new") {
		t.Error("wrong sections")
	}
}

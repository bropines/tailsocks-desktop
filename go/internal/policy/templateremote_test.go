package policy

// The template for remote management (F118). The cases are those of Android's
// RemoteTemplateTest.kt (a9dae8cc) about what it writes.

import (
	"slices"
	"strings"
	"testing"
)

func TestRemoteTemplateWritesOneRuleAndItsTest(t *testing.T) {
	remote := bundled(t, "tailsocks-remote")
	const member, self = "autogroup:member", "autogroup:self"
	for name, tc := range map[string]struct {
		text     string
		from, to []string
		acl      *ACL
		grant    *Grant
		test     string // "source destination", or "" if there is none
	}{
		"users in a file of ACLs": {
			text: templateACLs, from: []string{"alice@example.com"}, to: []string{"mom@example.com", "dad@example.com"},
			acl:  &ACL{Src: []string{"alice@example.com"}, Dst: []string{"mom@example.com:28115", "dad@example.com:28115"}},
			test: "alice@example.com mom@example.com:28115",
		},
		"groups": {
			text: templateACLs, from: []string{"group:admins"}, to: []string{"group:family"},
			acl:  &ACL{Src: []string{"group:admins"}, Dst: []string{"group:family:28115"}},
			test: "group:admins group:family:28115",
		},
		"their own devices": {
			text: templateACLs, from: []string{member}, to: []string{self},
			acl: &ACL{Src: []string{member}, Dst: []string{self + ":28115"}},
		},
		"their own devices as a grant": {
			text: templateGrants, from: []string{member}, to: []string{self},
			grant: &Grant{Src: []string{member}, Dst: []string{self}},
		},
		"tags as a grant": {
			text: templateGrants, from: []string{"tag:web"}, to: []string{"tag:tv"},
			grant: &Grant{Src: []string{"tag:web"}, Dst: []string{"tag:tv"}},
			test:  "tag:web tag:tv:28115",
		},
		// The test has the first pair that it can name.
		"their own devices and a tag": {
			text: templateACLs, from: []string{"alice@example.com"}, to: []string{self, "tag:tv"},
			acl:  &ACL{Src: []string{"alice@example.com"}, Dst: []string{self + ":28115", "tag:tv:28115"}},
			test: "alice@example.com tag:tv:28115",
		},
	} {
		t.Run(name, func(t *testing.T) {
			before := mustParse(t, tc.text).Model()
			plan := planned(remote, tc.text, map[string]ParamValue{"managers": items(tc.from...), "managed": items(tc.to...)}, nil)
			if !plan.Ready() {
				t.Fatalf("%+v", plan.Issues)
			}
			m := mustParse(t, plan.Text).Model()
			has(t, plan.Text, "// Удалённое управление TailSocks (TCP 28115)\n")
			if plan.Diff.Lines.Removed != 0 {
				t.Errorf("it removed something: %s", plan.Diff.Text())
			}
			if acl := tc.acl; acl != nil {
				if len(m.ACLs) != len(before.ACLs)+1 || len(m.Grants) != 0 {
					t.Fatal(plan.Text)
				}
				got := m.ACLs[len(m.ACLs)-1]
				if !slices.Equal(got.Src, acl.Src) || !slices.Equal(got.Dst, acl.Dst) || got.Proto != "tcp" || got.Action != "accept" {
					t.Errorf("%+v", got)
				}
			} else {
				if len(m.Grants) != len(before.Grants)+1 || len(m.ACLs) != 0 {
					t.Fatal(plan.Text)
				}
				got := m.Grants[len(m.Grants)-1]
				if !slices.Equal(got.Src, tc.grant.Src) || !slices.Equal(got.Dst, tc.grant.Dst) || !slices.Equal(got.IP, []string{"tcp:28115"}) {
					t.Errorf("%+v", got)
				}
			}
			var tests []string
			for _, one := range m.Tests {
				tests = append(tests, one.Src+" "+strings.Join(one.Accept, ",")+one.Proto)
			}
			var want []string
			if tc.test != "" {
				want = []string{tc.test + "tcp"}
			}
			if !slices.Equal(tests, want) {
				t.Errorf("the tests are %v, not %v", tests, want)
			}

			// A second time there is nothing to add.
			again := planned(remote, plan.Text, map[string]ParamValue{"managers": items(tc.from...), "managed": items(tc.to...)}, nil)
			if len(again.Issues) != 1 || again.Issues[0].Kind != TemplateNothing {
				t.Errorf("%+v", again.Issues)
			}
		})
	}
}

// It opens one TCP port, and nothing that was not chosen.
func TestRemoteTemplateOpensOnlyItsPort(t *testing.T) {
	remote := bundled(t, "tailsocks-remote")
	plan := planned(remote, templateACLs, map[string]ParamValue{"managers": items("group:admins"), "managed": items("tag:tv")}, nil)
	tailnet := &Tailnet{Devices: []Device{}, Users: []User{{Login: "alice@example.com"}, {Login: "mom@example.com"}}}
	for _, tc := range []struct {
		from, to, proto string
		port            int
		want            Answer
	}{
		{"alice@example.com", "tag:tv", "tcp", 28115, Yes},
		{"alice@example.com", "tag:tv", "udp", 28115, No},
		{"alice@example.com", "tag:tv", "tcp", 28114, No},
		{"alice@example.com", "tag:tv", "tcp", 22, No},
		{"alice@example.com", "tag:web", "tcp", 28115, No},
		{"mom@example.com", "tag:tv", "tcp", 28115, No},
	} {
		got := CanReach(plan.Text, tailnet, Query{
			From: Endpoint{Kind: EndpointUser, Value: tc.from}, To: Endpoint{Kind: EndpointTag, Value: tc.to},
			Port: tc.port, Proto: tc.proto,
		}).Policy
		if got.Answer != tc.want {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}

func TestRemoteTemplateNeedsPeopleForTheirOwnDevices(t *testing.T) {
	plan := planned(bundled(t, "tailsocks-remote"), templateACLs, map[string]ParamValue{
		"managers": items("alice@example.com", "tag:web"), "managed": items("autogroup:self"),
	}, nil)
	if len(plan.Issues) != 1 || plan.Issues[0].Kind != TemplateSelfNoOwner || plan.Text != "" {
		t.Errorf("%+v", plan)
	}
}

package admin

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (c *console) plan(p protocol.AdminPolicyPlanParams) protocol.AdminPolicyPlan {
	c.t.Helper()
	p.Profile = c.id
	out, err := c.PolicyPlan(context.Background(), p)
	if err != nil {
		c.t.Fatal(err)
	}
	return out
}

func remoteValues(from, to string) []protocol.AdminPolicyValue {
	return []protocol.AdminPolicyValue{{Param: "managers", Items: []string{from}}, {Param: "managed", Items: []string{to}}}
}

func problems(all []protocol.AdminPolicyProblem) (out []string) {
	for _, p := range all {
		out = append(out, strings.TrimSpace(p.Code+" "+p.Param+" "+p.Value))
	}
	return out
}

func TestTemplatesForEachServer(t *testing.T) {
	for _, headscale := range []string{"", "0.29.4"} {
		c := policyConsole(t, headscale)
		for _, russian := range []bool{false, true} {
			all, err := c.PolicyTemplates(protocol.AdminPolicyTemplatesParams{Profile: c.id, Russian: russian})
			if err != nil || len(all.Templates)+all.Unusable != 20 || (all.Unusable > 0) != (headscale != "") {
				t.Fatalf("%d and %d, %v", len(all.Templates), all.Unusable, err)
			}
			find := func(id string) *protocol.AdminPolicyTemplate {
				n := slices.IndexFunc(all.Templates, func(one protocol.AdminPolicyTemplate) bool { return one.ID == id })
				if n < 0 {
					return nil
				}
				return &all.Templates[n]
			}
			if (find("funnel-tag") == nil) != (headscale != "") {
				t.Errorf("%q: funnel-tag", headscale)
			}
			remote := find("tailsocks-remote")
			if remote == nil || strings.Contains(remote.Title, "Удалённое") != russian || len(remote.Params) != 2 {
				t.Fatalf("%+v", remote)
			}
			same(t, "kinds", remote.Params[0].Takes, []string{"autogroup", "group", "tag", "user"})
			same(t, "autogroups", remote.Params[1].Autogroups, []string{"autogroup:self"})
			if starter := find("faster-start"); !slices.Equal(starter.Params[0].Items, []string{"autogroup:member"}) {
				t.Errorf("%+v", starter)
			}
		}
		if _, err := c.PolicyTemplates(protocol.AdminPolicyTemplatesParams{Profile: "other"}); err == nil {
			t.Error("there is no such profile")
		}
		same(t, "requests", c.api.paths(), nil)
	}
}

func TestAPlanOnlyAddsAndIsNothingThatCouldBeSaved(t *testing.T) {
	c := reachConsole(t)
	rev := c.read().Rev
	c.api.paths()
	plan := c.plan(protocol.AdminPolicyPlanParams{
		Text: reachPolicy, Template: "tailsocks-remote", Values: remoteValues("group:ops", "tag:web"), Russian: true,
	})
	if plan.Problems != nil || plan.Hints != nil || plan.Diff == nil || plan.Diff.Removed != 0 || plan.Diff.Added == 0 {
		t.Fatalf("%+v", plan)
	}
	for _, part := range []string{"28115", "// Удалённое управление TailSocks (TCP 28115)", "// alice wrote this", `"tests"`} {
		if !strings.Contains(plan.Text, part) {
			t.Errorf("no %s in %s", part, plan.Text)
		}
	}
	if len(plan.Diff.Changes) != 2 || len(plan.Diff.Lines) == 0 || plan.Diff.Review != "" {
		t.Errorf("%+v", plan.Diff)
	}
	for _, request := range c.api.paths() {
		if strings.HasPrefix(request, "POST") {
			t.Errorf("it sent %s", request)
		}
	}
	// There is no review now, so the only way to a save begins with one.
	for _, value := range []string{plan.Text, "tailsocks-remote", plan.Diff.Review} {
		p := saveOf(value)
		p.Profile = c.id
		if _, err := c.Preview(context.Background(), p); err == nil {
			t.Error("a plan could be saved")
		}
	}
	// It also ends with the version that the text was made from.
	c.api.on(getACL, acl(otherText, "e2"))
	if r := c.review(plan.Text, rev); r.Newer == nil || r.Review != "" {
		t.Errorf("%+v", r)
	}

	// Once it is there, there is nothing to add, and the plan says where.
	again := c.plan(protocol.AdminPolicyPlanParams{
		Text: plan.Text, Template: "tailsocks-remote", Values: remoteValues("group:ops", "tag:web"),
	})
	same(t, "problems", problems(again.Problems), []string{"nothing_to_add"})
	if again.Text != "" || again.Diff != nil || len(again.Noted) != 1 || len(again.Noted[0].Lines) != 1 ||
		!strings.Contains(again.Noted[0].Text, "28115") {
		t.Errorf("%+v", again)
	}
}

func TestAPlanSaysWhatIsWrong(t *testing.T) {
	c := reachConsole(t)
	for _, tc := range []struct {
		text, template string
		values         []protocol.AdminPolicyValue
		problems       []string
		hints          []string
	}{
		{reachPolicy, "tailsocks-remote", nil, []string{"missing managers", "missing managed"}, nil},
		{"{", "tailsocks-remote", remoteValues("group:ops", "tag:web"), []string{"unreadable"}, nil},
		{reachPolicy, "tailsocks-remote", remoteValues("*", "tag:web"), []string{"not_allowed_here managers *"}, nil},
		{reachPolicy, "tailsocks-remote", remoteValues("group:ops", "autogroup:internet"), []string{"not_allowed_here managed autogroup:internet"}, nil},
		{reachPolicy, "tailsocks-remote", remoteValues("group:new", "tag:web"), nil, []string{"undefined managers group:new"}},
		{reachPolicy, "ssh-admins", []protocol.AdminPolicyValue{
			{Param: "admins", Items: []string{"tag:web"}}, {Param: "servers", Items: []string{"tag:web"}},
			{Param: "users", Items: []string{"root"}}, {Param: "mode", Items: []string{"check"}},
		}, []string{"not_allowed_here admins tag:web"}, nil},
		{reachPolicy, "group-to-tag", []protocol.AdminPolicyValue{
			{Param: "group", Items: []string{"tag:web"}}, {Param: "tag", Items: []string{"tag:new"}}, {Param: "ports", Items: []string{"0x"}},
		}, []string{"bad_value ports 0x", "not_allowed_here group tag:web"}, []string{"undefined tag tag:new"}},
	} {
		plan := c.plan(protocol.AdminPolicyPlanParams{Text: tc.text, Template: tc.template, Values: tc.values})
		same(t, tc.template, problems(plan.Problems), tc.problems)
		same(t, tc.template, problems(plan.Hints), tc.hints)
		if (plan.Text != "") != (tc.problems == nil) || (plan.Diff != nil) != (tc.problems == nil) {
			t.Errorf("%s: %+v", tc.template, plan)
		}
	}
	if _, err := c.PolicyPlan(context.Background(), protocol.AdminPolicyPlanParams{Profile: c.id, Template: "none"}); err == nil {
		t.Error("there is no such template")
	}
	c = policyConsole(t, "0.29.4")
	plan := c.plan(protocol.AdminPolicyPlanParams{Text: "{}", Template: "funnel-tag", Values: []protocol.AdminPolicyValue{
		{Param: "devices", Items: []string{"tag:web"}},
	}})
	if !slices.Contains(problems(plan.Problems), "not_on_headscale") || plan.Text != "" {
		t.Errorf("%+v", plan)
	}
}

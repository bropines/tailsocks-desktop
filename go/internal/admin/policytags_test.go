package admin

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func (c *console) tags() protocol.AdminPolicyTags {
	c.t.Helper()
	out, err := c.PolicyTags(context.Background(), protocol.AdminParams{Profile: c.id})
	if err != nil {
		c.t.Fatal(err)
	}
	out.At = 0
	return out
}

func TestTheTagsOfThePolicy(t *testing.T) {
	c := policyConsole(t, "")
	for text, want := range map[string]protocol.AdminPolicyTags{
		`{"tagOwners": {"tag:web": [], "tag:db": ["a@x"]}, /* "tag:comment" */}`: {Tags: []string{"tag:db", "tag:web"}},
		`{"acls": []}`:                                {},
		`{"tagOwners": {}}`:                           {},
		`{"tagOwners": []}`:                           {Unclear: true},
		`{"tagOwners": "x"}`:                          {Unclear: true},
		`{"TagOwners": {"tag:web": []}}`:              {Unclear: true},
		`{"tagOwners": {"tag:web": [], "web\n": []}}`: {Unclear: true, Tags: []string{"tag:web"}},
	} {
		c.api.on(getACL, acl(text, "e1"))
		same(t, text, c.tags(), want)
	}
	// This text is no policy. Its tags are not known, so they are not guessed.
	c.api.on(getACL, acl(`{"tagOwners": {"tag:web": []`, "e1"))
	if got := c.tags(); got.Issue == nil || got.Tags != nil {
		t.Errorf("%+v", got)
	}
	var many strings.Builder
	for n := range maxValues + 3 {
		fmt.Fprintf(&many, `"tag:t%04d": [],`, n)
	}
	c.api.on(getACL, acl(`{"tagOwners": {`+many.String()+`}}`, "e1"))
	if got := c.tags(); len(got.Tags) != maxValues || got.More != 3 || got.Unclear {
		t.Errorf("%d tags, %d more, %t", len(got.Tags), got.More, got.Unclear)
	}

	h := policyConsole(t, "0.29.0")
	h.api.ok("GET /api/v1/policy", `{"policy":"{\"tagOwners\":{\"tag:web\":[]}}","updatedAt":"2026-10-09T18:18:48Z"}`)
	same(t, "Headscale", h.tags(), protocol.AdminPolicyTags{Tags: []string{"tag:web"}})
}

func TestATagListThatCannotBeReadIsAnErrorAndNoEmptyList(t *testing.T) {
	c := policyConsole(t, "")
	c.api.on(getACL, answer{status: 403})
	_, err := c.PolicyTags(context.Background(), protocol.AdminParams{Profile: c.id})
	wantCode(t, err, protocol.CodeAdminForbidden)
}

// Reading the tags does not make the version of a review known or old.
func TestReadingTheTagsIsNoVersionOfThePolicy(t *testing.T) {
	c := policyConsole(t, "")
	c.tags()
	s, err := c.session(c.id)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.policies.versions); n != 0 {
		t.Fatalf("%d versions", n)
	}
	rev := c.read().Rev
	c.api.on(getACL, acl(otherText, "e2"))
	c.tags()
	if _, ok := s.policies.version(rev); !ok || len(s.policies.versions) != 1 {
		t.Errorf("the versions are %v", s.policies.versions)
	}
	if got := c.review(newPolicy, rev); got.Review != "" || got.Newer == nil {
		t.Errorf("the review did not see the other version: %+v", got)
	}
}

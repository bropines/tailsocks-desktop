package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The policy. What its text means is worked out in package policy. Here it is
// read, reviewed and saved. The steps are those of Android's PolicyPipeline.kt
// (c2224f4b), in which the server also has to accept the text before a save.
//
// A save has no text of its own. It names a review, so nothing can be saved
// that was not compared with the server's version. The journal has only
// hashes.
func init() {
	addKind(protocol.AdminPolicySave, kind{
		targets: 1, check: checkPolicySave, look: lookPolicy, apply: savePolicy,
	})
}

// policyServer is what a backend needs for the policy.
type policyServer interface {
	policy(ctx context.Context) (policyVersion, error)
	// checkPolicy changes nothing. A text that the server refuses is no error.
	checkPolicy(ctx context.Context, text string) (protocol.AdminPolicyCheck, error)
	// savePolicy sends it once, and only if the server still has this etag.
	savePolicy(ctx context.Context, text, etag string) error
	owner() *session
}

func policyOf(b backend) (policyServer, error) {
	p, ok := b.(policyServer)
	if !ok {
		return nil, unsupported(protocol.AdminPolicySave)
	}
	return p, nil
}

// policyVersion is what the server had at one moment.
type policyVersion struct {
	text, etag, place    string
	isDefault, unguarded bool
}

// rev also depends on the etag: the same text can be another version.
func (v policyVersion) rev() string { return hash(v.etag + "\x00" + v.text) }

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

func (v policyVersion) locked() string {
	switch {
	case v.place == protocol.AdminPolicyFile:
		return protocol.AdminPolicyLockedFile
	case v.place == protocol.AdminPolicyElsewhere:
		return protocol.AdminPolicyLockedElsewhere
	case v.etag == "":
		return protocol.AdminPolicyLockedNoETag
	case checkPolicySize(v.text) != nil:
		return protocol.AdminPolicyLockedSize
	}
	return ""
}

// newPolicyVersion refuses what could not be shown and sent back unchanged.
func newPolicyVersion(text, etag, place string) (policyVersion, error) {
	if len(text) > policy.MaxSize {
		return policyVersion{}, &failure{
			code: protocol.CodeAdminUnclear, text: fmt.Sprintf("the policy has more than %d KB", policy.MaxSize>>10),
		}
	}
	if !utf8.ValidString(text) {
		return policyVersion{}, unclear("the policy")
	}
	return policyVersion{text: text, etag: strings.TrimSpace(etag), place: place}, nil
}

// checkPolicySize: the client must be able to send it back in one request.
func checkPolicySize(text string) error {
	b, err := json.Marshal(text)
	if err == nil && len(b) > protocol.MaxAdminPolicy {
		err = fmt.Errorf("the policy is too large to edit here: it can have up to %d KB in JSON", protocol.MaxAdminPolicy>>10)
	}
	return err
}

const (
	maxVersions = 3
	// Longer than the plan that is made from it.
	reviewAge = 3 * planAge
)

// policies is what a session knows of its policy. It ends with the session.
type policies struct {
	mu       sync.Mutex
	inFile   bool            // the Headscale has said that it is in a file
	versions []policyVersion // the last ones, for a merge
	review   *policyReview   // only the last one can be saved
	saved    *policyReview   // until PolicyAfter has looked at it
}

// policyReview is a text and the version with which it was compared.
type policyReview struct {
	id       string
	at       time.Time
	base     policyVersion
	text     string
	changed  string // such as "+3 -1"
	warnings []protocol.AdminWarning
	server   serverAnswers
	// used is set before the save is sent. Whatever becomes of that, another
	// save needs another review.
	used atomic.Bool
}

func (p *policies) remember(v policyVersion) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.versions = slices.DeleteFunc(p.versions, func(old policyVersion) bool { return old.rev() == v.rev() })
	p.versions = append(p.versions, v)
	p.versions = slices.Clone(p.versions[max(len(p.versions)-maxVersions, 0):])
}

func (p *policies) version(rev string) (policyVersion, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := slices.IndexFunc(p.versions, func(v policyVersion) bool { return v.rev() == rev })
	if n < 0 {
		return policyVersion{}, false
	}
	return p.versions[n], true
}

func (p *policies) setReview(r *policyReview) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.review = r
}

func (s *session) policyReview(id string) (*policyReview, error) {
	s.policies.mu.Lock()
	defer s.policies.mu.Unlock()
	r := s.policies.review
	if r == nil || id == "" || r.id != id || s.c.now().Sub(r.at) > reviewAge {
		return nil, &failure{
			code: protocol.CodeAdminChanged,
			text: "this review is too old, or there is a newer one. Nothing was sent, so review the text again",
		}
	}
	return r, nil
}

// policyNow reads the policy and remembers this version.
func (s *session) policyNow(ctx context.Context, b backend) (policyServer, policyVersion, error) {
	server, err := policyOf(b)
	if err != nil {
		return nil, policyVersion{}, err
	}
	now, err := server.policy(ctx)
	if err == nil {
		s.policies.remember(now)
	}
	return server, now, err
}

func (v policyVersion) view(s *session, b backend) *protocol.AdminPolicy {
	var about protocol.AdminListed
	b.about(&about)
	return &protocol.AdminPolicy{
		Text: v.text, Rev: v.rev(), At: s.c.now().Unix(), Place: v.place, Locked: v.locked(),
		Default: v.isDefault, Unguarded: v.unguarded, Server: about.Server,
	}
}

// Policy reads it from the server, and never from memory.
func (c *Console) Policy(ctx context.Context, p protocol.AdminParams) (out protocol.AdminPolicy, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	_, now, err := s.policyNow(ctx, b)
	if err != nil {
		return out, err
	}
	return *now.view(s, b), nil
}

// PolicyLint needs no secret, and asks nobody.
func (c *Console) PolicyLint(p protocol.AdminPolicyParams) (protocol.AdminPolicyLint, error) {
	all, err := c.Profiles()
	if err != nil {
		return protocol.AdminPolicyLint{}, err
	}
	n := slices.IndexFunc(all.Profiles, func(q protocol.AdminProfile) bool { return q.ID == p.Profile })
	if n < 0 {
		return protocol.AdminPolicyLint{}, noProfile(p.Profile)
	}
	f, issue := parsePolicy(p.Text)
	if issue != nil {
		return protocol.AdminPolicyLint{Issue: issue}, nil
	}
	return lintPolicy(f, &policy.Tailnet{Headscale: all.Profiles[n].Kind == kindHeadscale}), nil
}

func parsePolicy(text string) (*policy.File, *protocol.AdminPolicyIssue) {
	f, err := policy.Parse(text)
	var issue *policy.Issue
	if errors.As(err, &issue) {
		return nil, issueView(issue)
	}
	return f, nil
}

func issueView(i *policy.Issue) *protocol.AdminPolicyIssue {
	return &protocol.AdminPolicyIssue{Kind: string(i.Kind), Line: i.Line, Column: i.Column, Text: i.Text}
}

func lintPolicy(f *policy.File, t *policy.Tailnet) protocol.AdminPolicyLint {
	findings, more := f.Lint(t)
	out := protocol.AdminPolicyLint{More: more}
	for _, found := range findings {
		code := string(found.Code)
		if found.Problem != policy.ProblemNone {
			code = string(found.Problem)
		}
		out.Findings = append(out.Findings, protocol.AdminPolicyNote{
			Level: string(found.Severity), Code: code, Detail: found.Detail, Line: found.Line,
		})
	}
	return out
}

// PolicyMerge only uses versions that the server has sent.
func (c *Console) PolicyMerge(p protocol.AdminPolicyParams) (out protocol.AdminPolicyMerged, err error) {
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	base, ok := s.policies.version(p.Rev)
	theirs, known := s.policies.version(p.New)
	if !ok || !known {
		return out, &failure{
			code: protocol.CodeAdminChanged,
			text: "a version that is needed for this is not known any more, so the texts cannot be put together",
		}
	}
	text, conflicts := policy.Merge(base.text, p.Text, theirs.text)
	for _, r := range conflicts {
		out.Conflicts = append(out.Conflicts, protocol.AdminPolicyRange{First: r.First, Last: r.Last})
	}
	if len(conflicts) > 0 {
		return out, nil
	}
	if err := checkPolicySize(text); err != nil {
		return out, bad(err)
	}
	out.Text = text
	return out, nil
}

// PolicyReview says all about a text before it can be saved. It changes
// nothing: the server only checks the text.
func (c *Console) PolicyReview(ctx context.Context, p protocol.AdminPolicyParams) (out protocol.AdminPolicyReview, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := checkPolicySize(p.Text); err != nil {
		return out, bad(err)
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	s.policies.setReview(nil) // whatever comes now, the last one is over
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	server, now, err := s.policyNow(ctx, b)
	if err != nil {
		return out, err
	}
	if now.rev() != p.Rev {
		return protocol.AdminPolicyReview{Newer: now.view(s, b)}, nil
	}
	f, issue := parsePolicy(p.Text)
	if issue != nil {
		return protocol.AdminPolicyReview{Issue: issue}, nil
	}
	diff, err := policy.Compare(now.text, p.Text)
	if err != nil {
		return out, bad(err)
	}
	compared(&out, diff)
	tailnet, devices, missing := s.policyLists(ctx)
	lint := lintPolicy(f, tailnet)
	out.Lint = &lint
	lockout := s.lockout(ctx, tailnet, devices, now.text, p.Text)
	out.Lockout = &lockout
	check, err := server.checkPolicy(ctx, p.Text)
	if err != nil {
		check = protocol.AdminPolicyCheck{Result: protocol.AdminPolicyCheckFailed, Messages: []string{clean(err.Error())}}
	}
	out.Check = &check
	accepted := check.Result == protocol.AdminPolicyCheckOK || check.Result == protocol.AdminPolicyCheckNone
	if p.Text == now.text || !accepted {
		return out, nil
	}
	answers := s.askServer(ctx, b, serverLists{tailnet, devices, missing}, now.text, p.Text)
	out.Server = &answers.view
	if now.locked() != "" {
		return out, nil
	}
	r := &policyReview{
		id: rand.Text(), at: c.now(), base: now, text: p.Text, server: answers,
		changed:  fmt.Sprintf("+%d -%d", out.Added, out.Removed),
		warnings: append(policyWarnings(out, now), pathWarnings(now.text, p.Text)...),
	}
	s.policies.setReview(r)
	out.Review = r.id
	return out, nil
}

// compared fills in what changed.
func compared(out *protocol.AdminPolicyReview, d *policy.Diff) {
	out.Same, out.NotEvaluated = d.Same, d.NotEvaluated
	out.Added, out.Removed = d.Lines.Added, d.Lines.Removed
	for _, r := range d.Risks {
		out.Risks = append(out.Risks, protocol.AdminPolicyNote{Code: string(r.Kind), Detail: r.Detail, Line: r.Line})
	}
	if d.BeforeIssue != nil {
		out.Unclear = append(out.Unclear, protocol.AdminPolicyNote{Code: "server_version", Detail: d.BeforeIssue.Error()})
	}
	out.Unclear = append(out.Unclear, notes(d.Unclear)...)
	for _, c := range d.Changes {
		out.Changes = append(out.Changes, changeView(c))
	}
	for _, l := range d.Lines.Rows {
		out.Lines = append(out.Lines, protocol.AdminPolicyLine{
			Kind: string(l.Kind), Old: l.Old, New: l.New, Text: l.Text, Skipped: l.Skipped,
		})
	}
}

func notes(reasons []policy.Reason) (out []protocol.AdminPolicyNote) {
	for _, r := range reasons {
		out = append(out, protocol.AdminPolicyNote{Code: string(r.Code), Detail: r.Detail, Line: r.Line})
	}
	return out
}

func changeView(c policy.Change) protocol.AdminPolicyChange {
	out := protocol.AdminPolicyChange{Kind: string(c.Kind), Section: clean(c.Section), Name: c.Name, Wider: c.Wider}
	if c.After != nil {
		out.Line = c.After.Line
	} else if c.Before != nil {
		out.Line = c.Before.Line
	}
	for _, f := range c.Fields {
		key := f.Key
		if key != "" {
			key += ": "
		}
		for _, v := range f.Added {
			out.Details = append(out.Details, "+ "+key+v)
		}
		for _, v := range f.Removed {
			out.Details = append(out.Details, "- "+key+v)
		}
		if f.Before != "" || f.After != "" {
			out.Details = append(out.Details, key+f.Before+" -> "+f.After)
		}
	}
	return out
}

// policyWarnings are for the question before the save.
func policyWarnings(r protocol.AdminPolicyReview, base policyVersion) (out []protocol.AdminWarning) {
	warn := func(code string, count int) { out = append(out, protocol.AdminWarning{Code: code, Count: count}) }
	switch r.Lockout.Outcome {
	case string(policy.Stays), outcomeAbsent:
	case string(policy.Lost):
		lost := 0
		for _, w := range r.Lockout.Ways {
			if w.Outcome == string(policy.Lost) {
				lost++
			}
		}
		warn(protocol.AdminWarnPolicyLost, lost)
	default:
		warn(protocol.AdminWarnPolicyUnsure, 0)
	}
	wider := len(r.Risks)
	for _, c := range r.Changes {
		if c.Wider {
			wider++
		}
	}
	if wider > 0 {
		warn(protocol.AdminWarnPolicyWider, wider)
	}
	if len(r.Unclear)+len(r.NotEvaluated) > 0 {
		warn(protocol.AdminWarnPolicyUnclear, 0)
	}
	if r.Check.Result == protocol.AdminPolicyCheckNone {
		warn(protocol.AdminWarnPolicyUnchecked, 0)
	}
	if base.unguarded {
		warn(protocol.AdminWarnPolicyUnguarded, 0)
	}
	return append(out, serverWarnings(r.Server)...)
}

func checkPolicySave(p *protocol.AdminChangeParams) error {
	if p.Targets[0] != protocol.AdminPolicyTarget || p.Value == "" {
		return errors.New("a save of the policy needs its target and a review")
	}
	return nil
}

// lookPolicy reads the policy again. After the save, the server may have
// another text that means the same.
func lookPolicy(ctx context.Context, l *looker, id string) (protocol.AdminPlanned, error) {
	out := protocol.AdminPlanned{ID: id}
	r, err := l.s.policyReview(l.params.Value)
	if err != nil {
		return out, err
	}
	_, now, err := l.s.policyNow(ctx, l.b)
	if err != nil {
		return out, err
	}
	out.Before = []string{"sha256 " + hash(now.text)[:12]}
	out.After = []string{"sha256 " + hash(r.text)[:12] + " (" + r.changed + ")"}
	isBase := now.rev() == r.base.rev()
	switch {
	case now.text == r.text, !isBase && sameMeaning(now.text, r.text):
		out.Skip = protocol.AdminSkipUnchanged
	case !isBase:
		out.Skip = protocol.AdminSkipNewer
	case r.used.Load():
		out.Skip = protocol.AdminSkipUsed
	case now.locked() != "":
		return out, unsupported(protocol.AdminPolicySave)
	default:
		// Not before: it does not matter any more after the save.
		old, err := l.s.serverStill(ctx, l.b, &r.server)
		if err != nil {
			return out, err
		}
		out.Warnings = slices.Concat(r.warnings, old, l.mine.warnings(protocol.AdminDevice{}))
	}
	return out, nil
}

func sameMeaning(a, b string) bool {
	f, errA := policy.Parse(a)
	g, errB := policy.Parse(b)
	return errA == nil && errB == nil && f.Meaning() == g.Meaning()
}

// savePolicy sends exactly the text of the review, for its version.
func savePolicy(ctx context.Context, b backend, c *change) (string, error) {
	server, err := policyOf(b)
	if err != nil {
		return "", err
	}
	r, err := server.owner().policyReview(c.params.Value)
	if err != nil {
		return "", err
	}
	if r.base.etag == "" {
		return "", unsupported(protocol.AdminPolicySave) // it could overwrite another change
	}
	if r.used.Swap(true) {
		return "", &failure{code: protocol.CodeAdminChanged, text: "this review was already used for a save. Nothing was sent, so review the text again"}
	}
	if err := server.savePolicy(ctx, r.text, r.base.etag); err != nil {
		return "", err
	}
	server.owner().policies.setSaved(r)
	return "", nil
}

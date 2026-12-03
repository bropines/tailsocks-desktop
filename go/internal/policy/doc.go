// Package policy works with the text of a tailnet's policy (the ACL file) of
// Tailscale or Headscale. It has no network, files, page or protocol: the
// caller reads the policy from the admin API, and sends it back with the ETag
// it came with.
//
//   - Parse, File.Model: read it, with the line and column of an error
//   - Apply, Draft: change it without touching anything else in the text
//   - Compare, DiffLines, Merge: what changed, and what may have got wider
//   - File.Lint, File.Risks, CheckSelector, File.Locate: what is wrong, and where
//   - CheckLockout: what a change could lock the user out of
//   - CanReach, WhoCanReach, File.Covers: who can reach what
//   - ComparePreviews: what the server's own preview loses
//   - Export: the policy and a map of the tailnet for an AI agent
//   - Templates, Template.Plan: ready-made parts, added as normal edits
//
// A page or a command edits a policy like this:
//
//	draft := policy.NewDraft(serverText)
//	draft, err := draft.Edit(policy.Edit{
//		Op: policy.EditPutNamed, Section: policy.SectionGroups,
//		Name: "group:ops", Values: []string{"alice@example.com"},
//	})
//	diff, err := policy.Compare(serverText, draft.Text)
//	lockout := policy.CheckLockout(policy.LockoutRequest{
//		Before: serverText, After: draft.Text, Tailnet: tailnet, Device: self,
//	})
//	// Show diff.Risks, diff and lockout. Let the server validate the text.
//	// Ask. Save it with the ETag of serverText.
//
// # What it does not prove
//
// Nothing here replaces the server's validation or preview. An answer is Yes,
// No or Unknown. It is Unknown whenever something involved is not understood:
// posture checks, via, app capabilities, IP sets, services, shared devices,
// groups from outside, autogroups without the data they need, and any field or
// section that is not known here. NotEvaluated lists what is never looked at,
// so even a Yes does not mean that a connection works. "Wider" is only a hint.
//
// All names in the results come from the tailnet, so they are only text to
// show. Those that are only for showing are cut short, without control
// characters. Names that an edit needs again, as in Model, are unchanged.
package policy

package protocol

// How devices reach each other if they can't connect directly: peer relays and
// the DERP map. A mistake there can cut off devices, so the question before
// each save names a change of them, whichever way the text was changed.

// AdminWarning.Code of AdminPolicySave. Both need their own yes.
const (
	AdminWarnPolicyRelays = "policy_relays" // the grants for peer relays change
	AdminWarnPolicyDERP   = "policy_derp"   // the DERP map changes
)

// AdminPolicyForm.Section of the grants for peer relays. An item is there
// again in the form of all grants, with the same path. Its src are the
// devices that can use the relays in dst.
const AdminPolicyRelays = "grants/relay"

// AdminPolicyEditParams.Op, only with AdminPolicyRelays. There,
// AdminPolicyRemove only takes the relays out of a grant that gives something
// else as well.
const AdminPolicySplit = "split" // the relays get a grant of their own

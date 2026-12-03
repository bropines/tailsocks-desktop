package protocol

// ManagedReason codes accompany the original text. Others may be added.
const (
	ManagedReasonProtected         = "protected"
	ManagedReasonExitChanged       = "exit_changed"
	ManagedReasonAroundChanged     = "around_changed"
	ManagedReasonProtectionChanged = "protection_changed"
	ManagedReasonIncoming          = "incoming"
	ManagedReasonConnector         = "connector"
	ManagedReasonStillOffered      = "still_offered"
	ManagedReasonNotAsked          = "not_asked"
	ManagedReasonOtherID           = "other_id"
	ManagedReasonNotKnown          = "not_known"
	ManagedReasonOtherProfile      = "other_profile"
	ManagedReasonGone              = "gone"
	ManagedReasonUnchecked         = "unchecked"
	ManagedReasonWhose             = "whose"
	ManagedReasonWhoseIP           = "whose_ip"
	ManagedReasonKeepUnknown       = "keep_unknown"
	ManagedReasonKeepValue         = "keep_value"
)

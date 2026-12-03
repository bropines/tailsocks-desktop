package managed

import (
	"errors"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

// A question keeps its own code even if the underlying error has another.
type question struct {
	error
	code string
}

func (q question) Unwrap() error { return q.error }

// ReasonCode describes a known management error, without changing its words.
func ReasonCode(err error) string {
	var q question
	if errors.As(err, &q) {
		return q.code
	}
	if code := reason.Of(err); code == protocol.ManagedReasonKeepUnknown || code == protocol.ManagedReasonKeepValue {
		return code
	}
	switch {
	case errors.Is(err, errUnchecked):
		return protocol.ManagedReasonUnchecked
	case errors.Is(err, errWhoseIP):
		return protocol.ManagedReasonWhoseIP
	case errors.Is(err, errWhose):
		return protocol.ManagedReasonWhose
	case errors.Is(err, errProtected):
		return protocol.ManagedReasonProtected
	case errors.Is(err, errExitChanged):
		return protocol.ManagedReasonExitChanged
	case errors.Is(err, errAroundChanged):
		return protocol.ManagedReasonAroundChanged
	case errors.Is(err, errProtectionChanged):
		return protocol.ManagedReasonProtectionChanged
	case errors.Is(err, errIncoming):
		return protocol.ManagedReasonIncoming
	case errors.Is(err, errConnector):
		return protocol.ManagedReasonConnector
	case errors.Is(err, errStillOffered):
		return protocol.ManagedReasonStillOffered
	case errors.Is(err, errNotAsked):
		return protocol.ManagedReasonNotAsked
	case errors.Is(err, errOtherID):
		return protocol.ManagedReasonOtherID
	case errors.Is(err, errNotKnown):
		return protocol.ManagedReasonNotKnown
	case errors.Is(err, errOtherProfile):
		return protocol.ManagedReasonOtherProfile
	case errors.Is(err, errGone):
		return protocol.ManagedReasonGone
	}
	return ""
}

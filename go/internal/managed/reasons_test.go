package managed

import (
	"errors"
	"fmt"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"testing"
)

func TestManagedReasonCodes(t *testing.T) {
	for _, tt := range []struct {
		err  error
		code string
	}{
		{errProtected, protocol.ManagedReasonProtected},
		{errExitChanged, protocol.ManagedReasonExitChanged},
		{errAroundChanged, protocol.ManagedReasonAroundChanged},
		{errProtectionChanged, protocol.ManagedReasonProtectionChanged},
		{errIncoming, protocol.ManagedReasonIncoming},
		{errConnector, protocol.ManagedReasonConnector},
		{errStillOffered, protocol.ManagedReasonStillOffered},
		{errNotAsked, protocol.ManagedReasonNotAsked},
		{errOtherID, protocol.ManagedReasonOtherID},
		{errNotKnown, protocol.ManagedReasonNotKnown},
		{errOtherProfile, protocol.ManagedReasonOtherProfile},
		{errGone, protocol.ManagedReasonGone},
		{errUnchecked, protocol.ManagedReasonUnchecked},
		{errWhose, protocol.ManagedReasonWhose},
		{errWhoseIP, protocol.ManagedReasonWhoseIP},
	} {
		for _, err := range []error{tt.err, fmt.Errorf("detail: %w", tt.err)} {
			if got := ReasonCode(err); got != tt.code {
				t.Errorf("%v: got %q want %q", err, got, tt.code)
			}
		}
	}
	if got := ReasonCode(errors.New("unrecognised")); got != "" {
		t.Fatalf("unknown: %q", got)
	}
	if got := ReasonCode(fmt.Errorf("%w: %w", errUnchecked, errGone)); got != protocol.ManagedReasonUnchecked {
		t.Fatalf("outer reason: %q", got)
	}
	if got := ReasonCode(fmt.Errorf("%w. %w", errWhose, errExitChanged)); got != protocol.ManagedReasonWhose {
		t.Fatalf("ownership reason: %q", got)
	}
}

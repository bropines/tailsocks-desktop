package server

import (
	"errors"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/reason"
)

func TestManagedReasonInError(t *testing.T) {
	original := reason.Because(protocol.ManagedReasonKeepValue, errors.New("the value is example"))
	got := asError(original)
	if got.Code != protocol.CodeFailed || got.ReasonCode != protocol.ManagedReasonKeepValue || got.Message != original.Error() {
		t.Fatalf("error: %+v", got)
	}
	if got := asError(errors.New("unknown")); got.ReasonCode != "" || got.Message != "unknown" {
		t.Fatalf("unknown: %+v", got)
	}
	other := reason.Because(protocol.ReasonPort, errors.New("port"))
	if got := asError(other); got.ReasonCode != "" {
		t.Fatalf("unrelated reason: %+v", got)
	}
}

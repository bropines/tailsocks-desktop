package supervisor

import (
	"errors"
	"strings"
	"testing"
)

func TestPACRefusesUnknownTailnetProtection(t *testing.T) {
	i := &Instance{cfg: &Config{Follows: func() error { return errors.New("test reason") }}}
	if err := i.PreparePAC(24567); err == nil || !strings.Contains(err.Error(), "test reason") {
		t.Fatalf("PAC protection not confirmed: %v", err)
	}
}

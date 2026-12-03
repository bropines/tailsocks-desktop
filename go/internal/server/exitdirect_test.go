package server

import (
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// No account is started here: whether its kill switch is off is not known.
func TestExitDirectAutoIsRefusedWhileNotCertain(t *testing.T) {
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("Home", "")
	yes, no := true, false
	err := c.call(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, ExitDirectAuto: &yes}, nil)
	if err == nil || !strings.Contains(err.Error(), "kill switch") {
		t.Errorf("turned on: %v", err)
	}
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, ExitDirectAuto: &no}, nil)
	err = c.call(protocol.MethodAccountExitDirect, protocol.ExitDirectParams{ID: a.ID, Node: "nA"}, nil)
	if err == nil {
		t.Error("went direct")
	}
	c.must(protocol.MethodAccountExitReturn, protocol.AccountParams{ID: a.ID}, nil) // nothing to end
}

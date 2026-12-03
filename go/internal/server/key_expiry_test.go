package server

import (
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The app warns before this device's own key expires, so the snapshot must
// tell when that is.
func TestOwnKeyExpiry(t *testing.T) {
	t.Parallel()
	ctl, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one := c.add("one", controlURL)
	c.start(one.ID)
	c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: one.ID, AuthKey: "any"}, nil)
	a := c.until("one is up", one.ID, up)

	want := time.Now().Add(100 * 24 * time.Hour).Truncate(time.Second)
	for _, n := range ctl.AllNodes() {
		if string(n.StableID) == a.Self.ID {
			n.KeyExpiry = want
			ctl.UpdateNode(n)
		}
	}
	c.until("the new date", one.ID, func(a protocol.Account) bool {
		return a.Self != nil && a.Self.KeyExpiry == want.Unix()
	})
}

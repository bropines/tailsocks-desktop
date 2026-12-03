package server

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/version"
)

// Our devices say that they run TailSocks and which system they really have,
// to the control server and through it to the others.
func TestAppName(t *testing.T) {
	t.Parallel()
	ctl, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	one, two := loggedIn(c, "one", controlURL), loggedIn(c, "two", controlURL)
	nodes := ctl.AllNodes()
	if len(nodes) != 2 {
		t.Fatalf("the control server has %d nodes, want 2", len(nodes))
	}
	for _, n := range nodes {
		if app, os := n.Hostinfo.App(), n.Hostinfo.OS(); app != "tailsocks" || os != version.OS() {
			t.Errorf("the control server sees the app %q and the system %q, want tailsocks and %q", app, os, version.OS())
		}
	}
	for _, pair := range [][2]protocol.Account{{one, two}, {two, one}} {
		a := c.until("the other device", pair[0].ID, func(a protocol.Account) bool { return len(a.Peers) == 1 })
		// The screens show TailSocks for this, see is_tailsocks in nodes.rs.
		if p := a.Peers[0]; p.ID != pair[1].Self.ID || p.App != "tailsocks" || p.OS != version.OS() {
			t.Errorf("%s sees the other device as %+v", a.Name, p)
		}
	}
}

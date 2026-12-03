package server

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
)

// Another program can let tailscaled choose the exit node. Until it finds one,
// ExitNodeID is "auto:any" and nothing goes out. A node that the user chooses
// then must be selected. With none, everything would go out directly.
func TestExitNodeAfterTheAutomaticOne(t *testing.T) {
	_, controlURL := localControl(t)
	root := tempRoot(t)
	l := start(t, root)
	c := connect(t, root)
	a := c.add("a", controlURL)
	c.start(a.ID)
	a = c.login(a.ID)
	lc := localClient(t, l, a.ID)

	const gone = "nMissing9CNTRL"
	// In this order: with a node there would be nothing to wait for.
	for _, want := range []string{"", gone} {
		p, err := lc.EditPrefs(t.Context(), &ipn.MaskedPrefs{
			Prefs: ipn.Prefs{AutoExitNode: "any"}, AutoExitNodeSet: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if p.ExitNodeID != "auto:any" || p.AutoExitNode != "any" {
			t.Fatalf("the control: tailscaled does not wait for an exit node: %q, %q", p.ExitNodeID, p.AutoExitNode)
		}
		c.must(protocol.MethodAccountSet, protocol.SetParams{ID: a.ID, ExitNode: &want}, nil)
		if p, err = lc.GetPrefs(t.Context()); err != nil {
			t.Fatal(err)
		}
		if p.ExitNodeID != tailcfg.StableNodeID(want) || p.AutoExitNode.IsSet() || p.ExitNodeIP.IsValid() {
			t.Errorf("after choosing %q: %q, %q, %v", want, p.ExitNodeID, p.AutoExitNode, p.ExitNodeIP)
		}
	}
}

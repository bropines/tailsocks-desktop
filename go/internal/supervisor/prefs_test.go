package supervisor

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

func TestDefaultPrefs(t *testing.T) {
	p := ipn.NewPrefs()
	p.RouteAll = true // as on Windows
	newProfile(p, "") // an account from before this setting
	if v := *viewPrefs(p.View()); v != (protocol.Prefs{}) {
		t.Errorf("not Android's defaults: %+v", v)
	}
	for range 2 { // a second try before the login is done
		newProfile(p, "pc-tailsocks")
		if p.Hostname != "pc-tailsocks" {
			t.Errorf("the name is %q", p.Hostname)
		}
	}
	p.Hostname = "by-policy"
	if newProfile(p, "pc-tailsocks"); p.Hostname != "by-policy" {
		t.Errorf("the policy's name became %q", p.Hostname)
	}
	p.Hostname = ""
	p.RouteAll, p.ExitNodeAllowLANAccess, p.CorpDNS = true, true, false
	want := protocol.Prefs{AcceptRoutes: true, ExitNodeLAN: true, TailnetDNSOff: true}
	if v := *viewPrefs(p.View()); v != want {
		t.Errorf("not what tailscaled has: %+v", v)
	}
}

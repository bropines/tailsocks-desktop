package supervisor

import (
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// viewPrefs always makes a new value: copies of the old view point to the old
// one.
func viewPrefs(p ipn.PrefsView) *protocol.Prefs {
	return &protocol.Prefs{
		Hostname:      p.Hostname(),
		AcceptRoutes:  p.RouteAll(),
		ShieldsUp:     p.ShieldsUp(),
		ExitNodeLAN:   p.ExitNodeAllowLANAccess(),
		TailnetDNSOff: !p.CorpDNS(),
	}
}

// newProfile sets the defaults for a login without a saved profile, so a new
// login of a device that exists never renames it. A saved profile keeps its
// own. Like Android it accepts no routes, which tailscaled does on Windows. A
// name that is there already is from a policy or from the last try.
func newProfile(p *ipn.Prefs, name string) {
	p.RouteAll = false
	if p.Hostname == "" {
		p.Hostname = name
	}
}

package supervisor

import (
	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"tailscale.com/ipn"
)

// tailscaled keeps its settings only after a login, so those of a restored
// account wait in accounts.json. The login itself gives them to tailscaled,
// together with the control server: there is no moment at which it is
// connected without them. Once an account is connected they are forgotten, so
// that they never replace what the user has chosen since, also not after a
// logout. A login that does not go through TailSocks, for example with the CLI
// of tailscaled, does not use them.

func (i *Instance) loginPrefs() account.LoginPrefs {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.acc.LoginPrefs
}

// setLoginPrefs is for a login without a saved profile. Without any it changes
// nothing: then the defaults are right.
func setLoginPrefs(p *ipn.Prefs, l account.LoginPrefs) {
	if l == (account.LoginPrefs{}) {
		return
	}
	p.ShieldsUp, p.RouteAll, p.ExitNodeAllowLANAccess, p.CorpDNS = l.ShieldsUp, l.AcceptRoutes, l.ExitNodeLAN, !l.TailnetDNSOff
}

func hasLoginPrefs(p *ipn.Prefs, l account.LoginPrefs) bool {
	want := p.Clone()
	setLoginPrefs(want, l)
	return want.Equals(p)
}

// loginPrefsUsed is called after each message of tailscaled. If it cannot be
// recorded, the next message tries again.
func (i *Instance) loginPrefsUsed() {
	i.mu.Lock()
	used := i.acc.LoginPrefs != account.LoginPrefs{} && i.view.State == ipn.Running.String()
	i.mu.Unlock()
	if !used || i.cfg.LoginPrefsUsed == nil {
		return
	}
	if err := i.cfg.LoginPrefsUsed(i.acc.ID); err != nil {
		i.logf("the settings for the first login are not forgotten yet: %v", err)
		return
	}
	i.mu.Lock()
	i.acc.LoginPrefs = account.LoginPrefs{}
	i.mu.Unlock()
}

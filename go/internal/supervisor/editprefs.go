package supervisor

import (
	"context"
	"fmt"
	"strings"

	"tailscale.com/hostinfo"
	"tailscale.com/ipn"
	"tailscale.com/util/dnsname"
)

// editSaved changes settings that tailscaled keeps in the account's profile.
// It needs op and a tailscaled that runs.
func (i *Instance) editSaved(ctx context.Context, mp *ipn.MaskedPrefs) error {
	profile, _, err := i.lc.ProfileStatus(ctx)
	if err != nil {
		return err
	}
	if profile.ID == "" {
		return fmt.Errorf("%w: log in first, tailscaled saves no settings before that", ErrState)
	}
	if mp.HostnameSet && mp.Hostname == "" {
		// With an empty name tailscaled goes on sending the old one until its
		// next start. So first give it the name that it will find then.
		own, err := hostinfo.Hostname()
		if err != nil {
			return fmt.Errorf("the name of this computer is not known: %w", err)
		}
		var first ipn.MaskedPrefs
		first.Hostname, first.HostnameSet = dnsname.FirstLabel(own), true
		if _, err := i.lc.EditPrefs(ctx, &first); err != nil {
			return becauseOfSSH(&first, err)
		}
	}
	i.managedTaken(mp)
	_, err = i.lc.EditPrefs(ctx, mp)
	return becauseOfSSH(mp, err)
}

// becauseOfSSH explains an error of EditPrefs. tailscaled checks all settings
// as they would be after a change, and not only the change. If SSH is on and
// the tailnet stops allowing it, it refuses every other change as well, such
// as another exit node or disconnecting.
func becauseOfSSH(mp *ipn.MaskedPrefs, err error) error {
	if err == nil || mp.RunSSHSet || !strings.Contains(err.Error(), "Tailscale SSH server") {
		return err
	}
	return fmt.Errorf("tailscaled changes no settings of this account while its SSH server is on but not possible. "+
		"Turn it off in the settings, under \"For other devices\", and try again: %w", err)
}

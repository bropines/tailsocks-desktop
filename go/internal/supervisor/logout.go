package supervisor

import (
	"context"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
)

// tailscaled's logout asks the control server first, and deletes the node's
// profile only after its answer. Without one the profile stays, with its key
// and LoggedOut. A user who has logged out must log in again, so no button may
// use that key: the profile is deleted here too, as in the Android app. The
// control server may go on listing the device.
//
// If the layer or the daemon ends in between, the next Login or Set with
// Connected finishes it first (FinishLogout). Nothing connects by itself: such
// a daemon has WantRunning off, and since Android's patch 38 it uses no saved
// network map while LoggedOut is set. All of them hold i.op, so they can't
// get between the steps. Other clients of LocalAPI can.

// Logout deletes the node's key and tailscaled's settings. unconfirmed is why
// the control server may still list the device, or "". After an error the key
// may still be there.
func (i *Instance) Logout(ctx context.Context) (unconfirmed string, err error) {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.clearTrustedPause(); err != nil {
		return "", err
	}
	if err := i.needRunning(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return "", err
	}
	if !st.HaveNodeKey {
		return "", fmt.Errorf("%w: this account is already logged out", ErrState)
	}
	// Before the logout: only the profile that is logged out may be deleted.
	profile, _, err := i.lc.ProfileStatus(ctx)
	if err != nil {
		return "", err
	}
	i.cutSends(becauseLoggedOut)
	if unconfirmed, err = Logout(ctx, i.lc, profile.ID); err != nil {
		return "", err
	}
	i.clearPairings()
	i.managing.m.LoggedOut(string(profile.ID))
	i.update(func(v *protocol.Account) { v.LoginURL, v.Problem = "", "" })
	return unconfirmed, nil
}

// DeleteProfile deletes the profile with its key and saved network map, also
// from tailscaled's memory. A new, empty one takes its place. One that is
// not saved has no ID and is only replaced.
func DeleteProfile(ctx context.Context, lc *local.Client, id ipn.ProfileID) error {
	if id == "" {
		return lc.SwitchToEmptyProfile(ctx)
	}
	return lc.DeleteProfile(ctx, id)
}

// FinishLogout finishes a logout that was cut short: the profile is logged out
// of but still has its key. If that can't be found out, nothing may connect.
//
// The order counts. The profile comes first, so that one that is logged in to
// meanwhile is not deleted. The status comes before LoggedOut: a login
// sets the key and clears LoggedOut at once, but can stay in NeedsLogin until the
// network map comes. The other way round, a login that has just worked would
// look like a logout that was cut short. With a link out, one is under way.
func FinishLogout(ctx context.Context, lc *local.Client) (finished bool, err error) {
	profile, _, err := lc.ProfileStatus(ctx)
	if err != nil {
		return false, err
	}
	st, err := lc.StatusWithoutPeers(ctx)
	if err != nil {
		return false, err
	}
	prefs, err := lc.GetPrefs(ctx)
	if err != nil {
		return false, err
	}
	if !logoutCutShort(st.BackendState, st.AuthURL, st.HaveNodeKey, prefs.LoggedOut) {
		return false, nil
	}
	if err := DeleteProfile(ctx, lc, profile.ID); err != nil {
		return false, fmt.Errorf("an earlier logout could not be finished, so nothing was connected: %w", err)
	}
	return true, nil
}

func logoutCutShort(state, authURL string, haveKey, loggedOut bool) bool {
	return haveKey && loggedOut && authURL == "" && (state == ipn.Stopped.String() || state == ipn.NeedsLogin.String())
}

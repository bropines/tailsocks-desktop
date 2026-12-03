package supervisor

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

// What is the same for an account's tailscaled and for the one of TUN, which
// another process runs and which the layer keeps nothing about. The caller
// lets only one of these run at a time for a tailscaled.

// Connected needs a tailscaled that is connected to its network.
func Connected(st *ipnstate.Status) error { return connected(st) }

// ViewNode is this device.
func ViewNode(p *ipnstate.PeerStatus) protocol.Node { return node(p) }

// SelectExitNode makes mp select a node by its ID, or none with "".
func SelectExitNode(mp *ipn.MaskedPrefs, id string) { selectExitNode(mp, id) }

// Login is what tailscaled says before a login.
type Login struct {
	Status  *ipnstate.Status
	Prefs   *ipn.Prefs // the other settings stay on a new login
	Profile ipn.LoginProfile
}

// ReadLogin needs a finished logout, see FinishLogout.
func ReadLogin(ctx context.Context, lc *local.Client) (l Login, err error) {
	l.Status, err = lc.StatusWithoutPeers(ctx)
	// A node that is logged in also begins with NoState, and must not be
	// logged in again. If its key is refused, NoState stays.
	for end := time.Now().Add(settleTime); err == nil && l.Status.HaveNodeKey && l.Status.BackendState == ipn.NoState.String() && time.Now().Before(end); {
		time.Sleep(200 * time.Millisecond)
		l.Status, err = lc.StatusWithoutPeers(ctx)
	}
	if err != nil {
		return l, err
	}
	if l.Prefs, err = lc.GetPrefs(ctx); err != nil {
		return l, err
	}
	// NoState stays when the control server refuses the node's old key.
	if s := l.Status.BackendState; s != ipn.NeedsLogin.String() && s != ipn.NoState.String() {
		return l, fmt.Errorf("%w: this account needs no login, its state is %s", ErrState, s)
	}
	l.Profile, _, err = lc.ProfileStatus(ctx)
	return l, err
}

// Prepare sets what the login changes. name is for a new profile, and an
// empty controlURL keeps the server.
func (l *Login) Prepare(name, controlURL string) {
	if l.Profile.ID == "" {
		newProfile(l.Prefs, name)
	}
	l.Prefs.WantRunning, l.Prefs.LoggedOut = true, false
	if controlURL != "" {
		l.Prefs.ControlURL = controlURL
	}
	if runtime.GOOS == "windows" {
		l.Prefs.ForceDaemon = true // Unattended: stay connected without tailsocksd
	}
}

// Interactive goes on after Start. Like "tailscale up": with a node key Start
// has already begun to log in, and a new node must be told to, even if it has
// an auth key.
func (l *Login) Interactive(ctx context.Context, lc *local.Client, authKey string) error {
	if authKey != "" && l.Status.HaveNodeKey {
		return nil
	}
	return lc.StartLoginInteractive(ctx)
}

// Logout deletes the node's key and tailscaled's settings, see logout.go.
// profile is from before it: only the one that is logged out may be deleted.
func Logout(ctx context.Context, lc *local.Client, profile ipn.ProfileID) (unconfirmed string, err error) {
	if err := lc.Logout(ctx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New("the control server does not answer")
		}
		// Also if the time for the logout is over, or the client is gone.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTimeout)
		defer cancel()
		if derr := DeleteProfile(ctx, lc, profile); derr != nil {
			return "", fmt.Errorf("the logout did not finish and the account's key may not be deleted; log out again: %w", errors.Join(err, derr))
		}
		unconfirmed = err.Error()
	}
	return unconfirmed, nil
}

// CheckExitNode returns an error unless st says that this node can be used.
func CheckExitNode(st *ipnstate.Status, id string) error {
	why := "is not in the network any more"
	for _, p := range st.Peer {
		switch {
		case id == "" || string(p.ID) != id:
			continue
		case !p.ExitNodeOption:
			why = "is not offered as an exit node any more"
		case !p.Online:
			why = "is offline now"
		default:
			why = ""
		}
		break
	}
	if why != "" {
		return fmt.Errorf("%w: the device %s, so the exit node was not changed", ErrState, why)
	}
	return nil
}

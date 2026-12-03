package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg/nodecap"
)

// tailscaled's list of shares, which never has the real folders.
//
// tailscaled needs a folder for each name, but without root it never opens
// one (patch 99e). A tailscaled without that patch does: at its start, if sudo
// or su lets it, it serves all folders of its list. That knows nothing of what
// the user has agreed to, of "off", or of our data folder. An older TailSocks
// has such a tailscaled, and going back to one must open nothing. So all
// shares have the same folder in tailscaled, the stand-in: empty, private, in
// the account's own folder. Which folders they really are is only in
// drive-shares.json, which older versions do not read.
//
// For tailscaled a path can be in its list more than once, and is checked only
// when a share is added: a folder must be there. A link would be followed, so
// it is none. Names, rules and what devices see do not depend on it.
//
// Another program can still put a real path there, such as "tailscale drive
// share", and so did the first builds with this feature. The layer moves each
// into its own file as soon as it sees it, also while sharing is off. It is
// not served without a yes. What nobody can prevent: the real path stays there
// while no layer follows that tailscaled, or if the program writes it when the
// layer has ended. Also, whoever has a copy of the old state has the old paths.
//
// As root nothing is changed, and that tailscaled shares as upstream does.

const standInName = "drive-empty"

func (i *Instance) standIn() string { return filepath.Join(i.cfg.Dir(i.acc.ID), standInName) }

// isStandIn also knows it if the data folder was somewhere else before. The
// account's ID is random.
func (i *Instance) isStandIn(path string) bool {
	return path == i.standIn() || filepath.IsAbs(path) &&
		filepath.Base(path) == standInName && filepath.Base(filepath.Dir(path)) == i.acc.ID
}

// makeStandIn makes sure that it is there and that there is nothing to share.
func (i *Instance) makeStandIn() (string, error) {
	const mode = 0o500 // so a file server of this user could not write to it either
	path := i.standIn()
	if err := os.Mkdir(path, mode); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	fi, err := os.Lstat(path)
	if err == nil && !fi.IsDir() {
		err = fmt.Errorf("%s is not a folder", path)
	}
	if err == nil && runtime.GOOS != "windows" && fi.Mode().Perm() != mode {
		err = os.Chmod(path, mode)
	}
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(path)
	if err == nil && len(entries) > 0 {
		err = fmt.Errorf("%s must be empty, because an older version of TailSocks could share what is in it. Move it somewhere else", path)
	}
	return path, err
}

// sharingNow is what tailscaled says.
type sharingNow struct {
	owner  shareOwner // none is not known
	shares []driveShare
	known  bool // the list
	shield bool
	// problem is one of the Problems of protocol.DriveShares, or "".
	problem, reason string

	raw   []*drive.Share // as tailscaled has them
	plain []driveShare   // those with real paths
	// ours: tailscaled may be told to change its list.
	ours bool
}

func (n *sharingNow) block(problem, reason string) {
	if n.problem == "" {
		n.problem, n.reason = problem, reason
	}
}

// readShares needs no lock. Its error is also in what it returns. folders are
// the real ones by their names.
func (i *Instance) readShares(ctx context.Context, folders map[string]string) (n sharingNow, err error) {
	if err := i.needRunning(); err != nil {
		n.block(protocol.DriveNotConnected, err.Error())
		return n, nil
	}
	i.mu.Lock()
	core := i.coreNote
	i.mu.Unlock()
	if os.Geteuid() == 0 {
		n.block(protocol.DriveShareRoot, "TailSocks runs as root, and would share what only root may read")
	}
	if core != "" {
		n.block(protocol.DriveShareCore, core)
	}
	n.ours = n.problem == ""
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		n.block(protocol.DriveShareFailed, err.Error())
		return n, err
	}
	// Not drive/shares, which says nothing without "drive:share".
	prefs, err := i.lc.GetPrefs(ctx)
	if err != nil {
		n.block(protocol.DriveShareFailed, err.Error())
		return n, err
	}
	n.known, n.shield = true, prefs.ShieldsUp
	i.readList(&n, prefs, folders)
	switch err := connected(st); {
	case err != nil:
		n.block(protocol.DriveNotConnected, err.Error())
	case st.Self == nil || !st.Self.InNetworkMap || st.Self.ID == "":
		n.block(protocol.DriveNotConnected, "the network is not known yet")
	default:
		owner := shareOwner{string(st.Self.ID), int64(st.Self.UserID), prefs.ControlURL}
		if owner.Control == "" || ipn.IsLoginServerSynonym(owner.Control) {
			owner.Control = ipn.DefaultControlURL
		}
		if !st.Self.HasCap(nodecap.TaildriveShare) {
			n.block(protocol.DriveShareNotAllowed, "the control server does not give this device drive:share")
		}
		if n.owner = owner; !owner.known() {
			n.block(protocol.DriveShareFailed, "the control server does not say which user this device belongs to, "+
				"so TailSocks cannot know whether that is still the one that you agreed to")
		}
	}
	return n, nil
}

func (i *Instance) readList(n *sharingNow, prefs *ipn.Prefs, folders map[string]string) {
	n.raw, n.shares, n.plain = nil, nil, nil
	for _, s := range prefs.DriveShares {
		if s == nil {
			continue
		}
		n.raw = append(n.raw, s)
		share := driveShare{s.Name, s.Path}
		if i.isStandIn(s.Path) {
			share.Path = folders[s.Name] // none is not known
		} else {
			n.plain = append(n.plain, share)
		}
		n.shares = append(n.shares, share)
	}
}

// hidePaths makes sure that the stand-in is all that tailscaled has. First
// the real paths go to our file, so none is lost. It needs share.mu: nothing
// of ours may change the list meanwhile.
//
// It sets the preferences, because drive/shares needs "drive:share". A real
// path must not wait for that.
func (i *Instance) hidePaths(ctx context.Context, now *sharingNow) error {
	if !now.ours || len(now.raw) == 0 {
		return nil
	}
	path, err := i.makeStandIn()
	if err == nil && !slices.ContainsFunc(now.raw, func(s *drive.Share) bool { return s.Path != path }) {
		return nil
	}
	if err == nil && len(now.plain) > 0 {
		err = i.editSharing(func(s *sharing) {
			for _, share := range now.plain {
				s.forget(share.Name) // also if it is the same folder
				s.setFolder(share)
			}
		})
	}
	if err == nil {
		err = i.setPaths(ctx, now, path)
	}
	if err != nil {
		return fmt.Errorf("tailscaled may still have the real path of a folder, and an older version of TailSocks could share that: %w", err)
	}
	i.logf("tailscaled had other paths of shared folders than %s, and they were replaced", path)
	return nil
}

func (i *Instance) setPaths(ctx context.Context, now *sharingNow, path string) error {
	mp := &ipn.MaskedPrefs{DriveSharesSet: true}
	folders := map[string]string{}
	for n, s := range now.raw {
		s := s.Clone()
		s.Path = path
		mp.DriveShares = append(mp.DriveShares, s)
		folders[s.Name] = now.shares[n].Path
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	prefs, err := i.lc.EditPrefs(ctx, mp)
	if err != nil {
		return err
	}
	i.readList(now, prefs, folders)
	if slices.ContainsFunc(now.raw, func(s *drive.Share) bool { return s.Path != path }) {
		return errors.New("tailscaled has not stored the other path")
	}
	return nil
}

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
)

// DriveShareApply does what the user wants. What closes something does that
// before it waits for anything: another operation, a sync, tailscaled or a
// folder. What opens something looks at the folders before it waits, and then
// checks that nothing else has changed.
func (i *Instance) DriveShareApply(ctx context.Context, p protocol.DriveShareApplyParams) error {
	switch p.Change.Action {
	case protocol.DriveShareTurnOff:
		return i.sharingOff()
	case protocol.DriveShareRemove:
		return i.removeShare(ctx, p.Change.Name)
	case protocol.DriveShareReadOnly:
		return i.setShareReadOnly(ctx, p.Change.Name, p.Change.ReadOnly)
	}
	c, err := i.planShares(ctx, p.Change)
	if err != nil {
		return err
	}
	if c.plan.Token != p.Token {
		return errShareChanged()
	}
	i.op.Lock()
	defer i.op.Unlock()
	if i.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if err := i.openAgreed(ctx, p.Change, c); err != nil {
		return err
	}
	if err := i.syncShares(ctx); err != nil {
		i.kickShares() // and that tries again
		return fmt.Errorf("the change is saved, but the folders are not served now: %w", err)
	}
	return nil
}

func errShareChanged() error {
	return shareError(protocol.CodeDriveChanged, "something has changed since the question, so nothing was done. Look at it again")
}

// openAgreed changes tailscaled's list and then saves the agreement.
func (i *Instance) openAgreed(ctx context.Context, change protocol.DriveShareChange, c shareChange) error {
	i.share.mu.Lock()
	defer i.share.mu.Unlock()
	s, saveErr, err := i.shareState(ctx)
	if err := errors.Join(saveErr, err); err != nil {
		return err
	}
	if !s.same(c.state) {
		return errShareChanged()
	}
	if err := i.hidePaths(ctx, &s.now); err != nil {
		return err
	}
	folders := maps.Clone(s.saved.Folders)
	if folders == nil {
		folders = map[string]string{}
	}
	for _, share := range s.now.shares {
		folders[share.Name] = share.Path
	}
	if c.share.Name != "" {
		folders[c.share.Name] = c.share.Path
		// If the layer dies after this, the folder of the new name is known,
		// and the user has to agree to it again.
		if err := i.editSharing(func(s *sharing) {
			s.forget(c.share.Name)
			s.setFolder(c.share)
		}); err != nil {
			return fmt.Errorf("nothing was changed, because it could not be saved: %w", err)
		}
	}
	if err := i.changeList(ctx, change, c.share.Name); err != nil {
		return err
	}
	// tailscaled must have exactly what was agreed to, and only the stand-in.
	now, err := i.readShares(ctx, folders)
	if err != nil {
		return err
	}
	if len(now.plain) > 0 || c.share.Name != "" && !slices.Contains(now.shares, c.share) {
		i.kickShares()
		return fmt.Errorf("tailscaled has not stored %s as the share %q, so it is not served", c.share.Path, c.share.Name)
	}
	for _, share := range now.shares { // not those that are not there any more
		if share.Path != "" {
			c.next.setFolder(share)
		}
	}
	if err := i.agree(c.state.closed, c.next); err != nil {
		return fmt.Errorf("it is not served, because the agreement could not be saved: %w", err)
	}
	return nil
}

func (i *Instance) changeList(ctx context.Context, change protocol.DriveShareChange, name string) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	switch change.Action {
	case protocol.DriveShareAdd:
		path, err := i.makeStandIn()
		if err != nil {
			return err
		}
		return i.lc.DriveShareSet(ctx, &drive.Share{Name: name, Path: path})
	case protocol.DriveShareRename:
		return i.lc.DriveShareRename(ctx, change.Name, name)
	}
	return nil
}

// closedResult also says if something that a device had started still runs.
func closedResult(err, running error) error {
	switch {
	case !errors.Is(running, errStillRuns):
		return err // what still listens serves nothing
	case err != nil:
		return shareError(protocol.CodeDriveRunning, "%v. And %v", running, err)
	}
	return shareError(protocol.CodeDriveRunning, "%v", running)
}

// sharingOff ends all access, and then saves that. Saving only waits for
// another change of the same file. It is also how to get rid of a file that
// cannot be read.
func (i *Instance) sharingOff() error {
	server := i.cutShares()
	err := i.editSharing(func(*sharing) {})
	if _, readErr := i.readSharing(); err != nil && readErr != nil {
		err = i.resetSharing()
	}
	if err != nil {
		err = fmt.Errorf("nothing is shared now, but this could not be saved. "+
			"So sharing is on again when TailSocks starts the next time: %w", err)
		i.setUnsaved(err.Error())
	}
	running := i.settle(server)
	i.rest()
	return closedResult(err, running)
}

// removeShare ends the access first, then saves that, and then tailscaled
// forgets the share. Each of them is tried, also if another one fails.
func (i *Instance) removeShare(ctx context.Context, name string) error {
	if normal, err := drive.NormalizeShareName(name); err == nil {
		name = normal // as tailscaled does it
	}
	server := i.cutShares(name)
	saveErr := i.editSharing(func(*sharing) {})
	err := i.unlistShare(ctx, name)
	switch {
	case err != nil && saveErr != nil:
		err = fmt.Errorf("the folder is not served now, but this could not be saved, and tailscaled still has it in its list. "+
			"So it can be shared again when TailSocks starts the next time: %w", errors.Join(saveErr, err))
		i.setUnsaved(err.Error())
	case err != nil:
		err = fmt.Errorf("the folder is not served any more, but tailscaled still has it in its list: %w", err)
	case saveErr != nil:
		err = fmt.Errorf("the folder is not served any more, and it is not in the list. But TailSocks could not save "+
			"that you do not agree to it any more: %w", saveErr)
	}
	running := i.settle(server)
	if i.syncShares(ctx) != nil { // that is about what stays shared
		i.kickShares()
	}
	return closedResult(err, running)
}

// setShareReadOnly stops the old server before changing its file systems.
func (i *Instance) setShareReadOnly(ctx context.Context, name string, value *bool) error {
	if value == nil {
		return shareError(protocol.CodeBadRequest, "read_only is required")
	}
	i.op.Lock()
	defer i.op.Unlock()
	if i.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	i.share.mu.Lock()
	saved, err := i.readSharing()
	if err == nil && saved.Folders[name] == "" {
		err = shareError(protocol.CodeNotFound, "there is no share %.60q", name)
	}
	if err == nil {
		err = i.closeShares()
	}
	if err == nil {
		err = i.editSharing(func(s *sharing) {
			if s.ReadOnly == nil {
				s.ReadOnly = map[string]string{}
			}
			if *value {
				s.ReadOnly[name] = s.Folders[name]
			} else {
				delete(s.ReadOnly, name)
			}
		})
	}
	follows := i.share.follows
	i.share.mu.Unlock()
	i.kickShares()
	if err != nil {
		return err
	}
	if !follows {
		return nil
	}
	if err := i.syncShares(ctx); err != nil {
		return fmt.Errorf("the choice is saved, but the folders are not served now: %w", err)
	}
	return nil
}

func (i *Instance) unlistShare(ctx context.Context, name string) error {
	i.op.Lock()
	defer i.op.Unlock()
	if i.left {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if err := i.needRunning(); err != nil {
		return err
	}
	i.share.mu.Lock()
	defer i.share.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.lc.DriveShareRemove(ctx, name); err != nil {
		return err
	}
	// Only its name leads to it, and that is not in the list any more.
	if err := i.editSharing(func(s *sharing) { delete(s.Folders, name); delete(s.ReadOnly, name) }); err != nil {
		i.logf("%s still has the path of the removed share: %v", sharingName, err)
	}
	return nil
}

package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// What the user has agreed to share, in drive-shares.json. Nothing is shared
// if it cannot be read. What the user closes also counts if it could not be
// saved, see closedShares.

const (
	sharingName = "drive-shares.json"
	// damagedName gets a file that cannot be read when the user turns sharing
	// off. It can still have the paths of the folders.
	damagedName = "drive-shares.damaged.json"
)

// sharing is the file.
type sharing struct {
	// What the user wants is only for the one who this account was then.
	shareOwner
	On     bool         `json:"on"`
	Agreed []driveShare `json:"agreed,omitempty"`
	// Folders are the real ones by the names in tailscaled's list, also those
	// that the user has not agreed to. See drivelist.go.
	Folders  map[string]string `json:"folders,omitempty"`
	ReadOnly map[string]string `json:"read_only,omitempty"`
}

// shareOwner is who this account is in its network. A new login can be another
// device, another user or another network, with other rules and other people.
// All of it must be as it was when the user agreed. A file of the first builds
// has only the device, so it needs a new yes.
//
// The network itself has no ID, only names that change, and sometimes that is
// an email address. A device is only in one network of its control server.
type shareOwner struct {
	Node    string `json:"node"`              // its stable ID
	User    int64  `json:"user,omitempty"`    // the ID, no name
	Control string `json:"control,omitempty"` // the URL
}

func (o shareOwner) known() bool { return o.Node != "" && o.User != 0 && o.Control != "" }

type driveShare struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *sharing) agreed(share driveShare) bool { return s.On && slices.Contains(s.Agreed, share) }

// forget ends the agreement to a share.
func (s *sharing) forget(name string) {
	s.Agreed = slices.DeleteFunc(slices.Clone(s.Agreed), func(a driveShare) bool { return a.Name == name })
}

func (s *sharing) setFolder(share driveShare) {
	if s.Folders == nil {
		s.Folders = map[string]string{}
	}
	s.Folders[share.Name] = share.Path
}

func (i *Instance) sharingFile() string { return filepath.Join(i.cfg.Dir(i.acc.ID), sharingName) }

// readSharing returns nothing that the user wants if there is no file.
func (i *Instance) readSharing() (s sharing, err error) {
	b, err := os.ReadFile(i.sharingFile())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil {
		return sharing{}, fmt.Errorf("it is not known what may be shared, so nothing is: %s: %w", i.sharingFile(), err)
	}
	return s, nil
}

func (i *Instance) writeSharing(s sharing) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return account.WriteFile(i.sharingFile(), b)
}

// wanted is what the file says without what was closed since.
func (i *Instance) wanted(closed *closedShares) (s sharing, err error) {
	if s, err = i.readSharing(); err != nil {
		return s, err
	}
	if !s.known() {
		s.On, s.Agreed = false, nil
	}
	s.On = s.On && !closed.off
	for name := range closed.names {
		s.forget(name)
	}
	return s, nil
}

// editSharing changes the file, and also saves everything that was closed. It
// opens nothing, see agree for that.
func (i *Instance) editSharing(change func(s *sharing)) error {
	i.share.file.Lock()
	defer i.share.file.Unlock()
	if err := i.mayWriteSharing(); err != nil {
		return err
	}
	before, err := i.readSharing()
	if err != nil {
		return err
	}
	s, err := i.wanted(i.share.closed.Load()) // the same without what was closed
	if err != nil {
		return err
	}
	change(&s)
	if !reflect.DeepEqual(s, before) {
		if err := i.writeSharing(s); err != nil {
			return err
		}
	}
	i.setUnsaved("")
	return nil
}

func (i *Instance) mayWriteSharing() error {
	if i.share.left {
		return fmt.Errorf("%w: tailsocksd is ending, or the account is being removed", ErrState)
	}
	return nil
}

// agree saves what the user has agreed to, unless something was closed since
// the question. Then that is more important.
func (i *Instance) agree(closed *closedShares, s sharing) error {
	i.share.file.Lock()
	defer i.share.file.Unlock()
	if err := i.mayWriteSharing(); err != nil {
		return err
	}
	if i.share.closed.Load() != closed {
		return errCut
	}
	if err := i.writeSharing(s); err != nil {
		return err
	}
	// The file has all of it now. If something was closed just now, then that
	// stays, and is saved after this.
	if !i.share.closed.CompareAndSwap(closed, &closedShares{}) {
		return errCut
	}
	i.setUnsaved("")
	i.mu.Lock()
	i.share.view.On = s.On
	i.mu.Unlock()
	i.cfg.OnChange()
	return nil
}

// resetSharing is for a file that cannot be read. Without one nothing is
// shared.
func (i *Instance) resetSharing() error {
	i.share.file.Lock()
	defer i.share.file.Unlock()
	if err := i.mayWriteSharing(); err != nil {
		return err
	}
	if _, err := i.readSharing(); err == nil {
		return nil // somebody has repaired it
	}
	to := filepath.Join(filepath.Dir(i.sharingFile()), damagedName)
	if err := os.Rename(i.sharingFile(), to); err != nil {
		return err
	}
	i.logf("%s could not be read, and is %s now", sharingName, to)
	i.setUnsaved("")
	return nil
}

// setUnsaved says what was closed but is not in the file, or nothing.
func (i *Instance) setUnsaved(reason string) {
	i.mu.Lock()
	changed := i.share.unsaved != reason
	i.share.unsaved = reason
	i.mu.Unlock()
	if changed {
		i.cfg.OnChange()
	}
}

// leaveSharing returns when nothing writes to the file any more. After that
// another layer can have it, or it can be deleted.
func (i *Instance) leaveSharing() {
	i.share.file.Lock()
	defer i.share.file.Unlock()
	i.share.left = true
}

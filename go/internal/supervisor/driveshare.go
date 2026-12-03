package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/local"
	"tailscale.com/drive"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg/peercap"
)

// What a user sees and plans, see driveapply.go for how it is done and
// driveserve.go for how it is served.
//
// tailscaled keeps the list of names, and drive-shares.json their folders and
// what the user has agreed to. Both must have a share. What closes something
// ends the access first, and then changes the file.
// What opens something changes it last, after a yes to a plan that is still
// true. So if the layer dies in between, less is served than was wanted, and
// the list shows it.

const (
	// shareDevices is how many devices are asked about in one answer, and
	// shareDevicesShown how many of them are named.
	shareDevices      = 1000
	shareDevicesShown = 20
)

func shareError(code, format string, args ...any) error {
	return &protocol.Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// shareState is all that a change depends on, except for the folders.
type shareState struct {
	closed *closedShares
	saved  sharing
	now    sharingNow
}

// shareState needs no lock. saved is also there after an error of tailscaled.
func (i *Instance) shareState(ctx context.Context) (s shareState, saveErr, err error) {
	s.closed = i.share.closed.Load()
	s.saved, saveErr = i.wanted(s.closed)
	s.now, err = i.readShares(ctx, s.saved.Folders)
	for _, share := range s.now.plain { // as hidePaths will do
		s.saved.forget(share.Name)
	}
	return s, saveErr, err
}

// same says whether nothing has changed that could change what is opened.
func (s shareState) same(o shareState) bool {
	return s.closed == o.closed && s.saved.shareOwner == o.saved.shareOwner && s.saved.On == o.saved.On &&
		slices.Equal(s.saved.Agreed, o.saved.Agreed) && maps.Equal(s.saved.ReadOnly, o.saved.ReadOnly) && s.now.owner == o.now.owner &&
		slices.Equal(s.now.shares, o.now.shares) && s.now.shield == o.now.shield && s.now.problem == o.now.problem
}

// DriveShares does not wait for other operations. With access it also asks
// about all devices.
func (i *Instance) DriveShares(ctx context.Context, access bool) protocol.DriveShares {
	v := protocol.DriveShares{Shares: []protocol.DriveShare{}}
	s, saveErr, _ := i.shareState(ctx) // now.problem has the other error
	now := s.now
	i.mu.Lock()
	serving, shown := i.sharing(), i.share.shown
	i.mu.Unlock()
	switch serving.Problem {
	case protocol.DriveNotConnected, protocol.DriveShareNotAllowed, protocol.DriveShareRoot, protocol.DriveShareCore,
		protocol.DriveShareConsent:
		if now.problem == "" {
			// That was so for the last sync. tailscaled does not say when it
			// is allowed if there are no shares.
			i.kickShares()
		}
	case protocol.DriveShareRunning:
		now.problem, now.reason = serving.Problem, serving.Reason
	case protocol.DriveShareUnsaved:
		if now.problem == protocol.DriveNotConnected {
			now.problem = "" // the user must know this also without a connection
		}
		now.block(serving.Problem, serving.Reason)
	default:
		now.block(serving.Problem, serving.Reason)
	}
	if saveErr != nil {
		now.problem, now.reason = protocol.DriveShareConsent, saveErr.Error()
	}
	v.On = s.saved.On && (!now.owner.known() || now.owner == s.saved.shareOwner)
	v.Known, v.Problem, v.Reason, v.ShieldsUp = now.known, now.problem, now.reason, now.shield
	looks := i.lookAt(ctx, now.shares...)
	for _, share := range now.shares {
		state := protocol.DriveShareOff
		switch path, served := shown[share.Name]; {
		case served && path == share.Path:
			state = protocol.DriveShareServed
		case v.On && !slices.Contains(s.saved.Agreed, share):
			state = protocol.DriveShareNew
		}
		view := viewShare(share, state, looks)
		if saveErr == nil && share.Path != "" {
			readonly := s.saved.ReadOnly[share.Name] == share.Path
			view.ShareReadOnly = &readonly
		}
		if share.Path == "" && saveErr != nil {
			view.Reason = saveErr.Error()
		}
		v.Shares = append(v.Shares, view)
	}
	if access {
		i.addAccess(ctx, v.Shares)
	}
	return v
}

// shareDevice is a device that may use Taildrive here, with what it may do.
type shareDevice struct {
	protocol.DriveAccessDevice
	may drive.Permissions
}

// addAccess says who may use each of the shares.
func (i *Instance) addAccess(ctx context.Context, shares []protocol.DriveShare) {
	if len(shares) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	devices, unchecked, err := i.shareDevices(ctx)
	for n := range shares {
		if err != nil {
			shares[n].Access = &protocol.DriveAccess{Problem: err.Error()}
		} else {
			shares[n].Access = accessTo(shares[n].Name, devices, unchecked)
		}
	}
}

// shareDevices asks tailscaled what each device may do with this one. These
// are the rules that it checks for a request.
func (i *Instance) shareDevices(ctx context.Context) (devices []shareDevice, unchecked int, err error) {
	if err := i.needRunning(); err != nil {
		return nil, 0, err
	}
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return nil, 0, err
	}
	asked := 0
	for _, p := range st.Peer {
		if len(p.TailscaleIPs) == 0 {
			continue
		}
		if asked++; asked > shareDevices {
			unchecked++
			continue
		}
		d, found, err := i.shareDevice(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		if found {
			devices = append(devices, d)
		}
	}
	return devices, unchecked, nil
}

func (i *Instance) shareDevice(ctx context.Context, p *ipnstate.PeerStatus) (d shareDevice, found bool, err error) {
	who, err := i.lc.WhoIs(ctx, p.TailscaleIPs[0].String())
	if errors.Is(err, local.ErrPeerNotFound) {
		return d, false, nil // it has just gone
	}
	if err != nil {
		return d, false, err
	}
	var rules [][]byte
	for _, rule := range who.CapMap[peercap.Taildrive] {
		rules = append(rules, []byte(rule))
	}
	if d.may, err = drive.ParsePermissions(rules); err != nil || len(d.may) == 0 {
		return d, false, nil // tailscaled then refuses it too
	}
	n := node(p)
	d.Name = webText(n.Name)
	if who.Node != nil {
		d.User = whoUser(who)
	}
	return d, true, nil
}

func accessTo(name string, devices []shareDevice, unchecked int) *protocol.DriveAccess {
	a := &protocol.DriveAccess{Unchecked: unchecked}
	var all []protocol.DriveAccessDevice
	for _, d := range devices {
		one := d.DriveAccessDevice
		switch d.may.For(name) {
		case drive.PermissionReadWrite:
			one.Write = true
			a.Write++
		case drive.PermissionReadOnly:
			a.Read++
		default:
			continue
		}
		all = append(all, one)
	}
	slices.SortFunc(all, func(a, b protocol.DriveAccessDevice) int {
		if a.Write != b.Write {
			if a.Write {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.User, b.User))
	})
	a.Devices = all[:min(len(all), shareDevicesShown)]
	return a
}

// shareChange is a plan with what it would leave.
type shareChange struct {
	plan  protocol.DriveSharePlan
	state shareState
	next  sharing // without Folders
	// For "add" and "rename", with the name as it will be.
	share driveShare
}

func newShareName(name string, shares []driveShare) (string, error) {
	name, err := drive.NormalizeShareName(name)
	if err != nil {
		return "", shareError(protocol.CodeDriveName, "a share needs a name of the letters a to z, digits, spaces, _, ( and )")
	}
	if slices.ContainsFunc(shares, func(s driveShare) bool { return s.Name == name }) {
		return "", shareError(protocol.CodeDriveName, "there already is a share %q", name)
	}
	return name, nil
}

// planShares says what would be after a change that opens something. It looks
// at folders, which can take long, so nobody may call it with a lock.
func (i *Instance) planShares(ctx context.Context, c protocol.DriveShareChange) (p shareChange, err error) {
	if s := i.share.server.Load(); s != nil && s.late.Load() {
		return p, shareError(protocol.CodeDriveBlocked, "%v", s.problem())
	}
	var saveErr error
	if p.state, saveErr, err = i.shareState(ctx); saveErr != nil {
		return p, shareError(protocol.CodeDriveBlocked, "%v", saveErr)
	}
	now := p.state.now
	if err == nil && now.problem != "" {
		return p, shareError(protocol.CodeDriveBlocked, "%s", now.reason)
	}
	if err != nil {
		return p, err
	}
	saved := p.state.saved
	if saved.shareOwner != now.owner {
		saved = sharing{shareOwner: now.owner}
	}
	before := now.folders(saved)
	after := now
	after.shares = slices.Clone(now.shares)
	p.next = saved
	p.next.ReadOnly = maps.Clone(saved.ReadOnly)
	p.next.Folders = nil
	p.next.Agreed = slices.DeleteFunc(slices.Clone(saved.Agreed), func(s driveShare) bool {
		return !slices.Contains(now.shares, s) // it is agreed to anew if it comes back
	})
	looks := i.lookAt(ctx, now.shares...)

	switch c.Action {
	case protocol.DriveShareOn:
		if len(now.shares) == 0 {
			return p, fmt.Errorf("%w: there are no folders to share. Add one first", ErrState)
		}
		p.next.On = true
		p.next.Agreed = nil
		for _, share := range now.shares {
			if share.Path != "" && viewShare(share, "", looks).State != protocol.DriveShareOurs {
				p.next.Agreed = append(p.next.Agreed, share)
			}
		}
	case protocol.DriveShareAdd:
		if p.share.Name, err = newShareName(c.Name, now.shares); err != nil {
			return p, err
		}
		if p.share.Path, err = newSharePath(c.Folder); err != nil {
			return p, err
		}
		look := i.lookAt(ctx, p.share)[p.share.Path]
		if err := canShare(p.share.Path, look); err != nil {
			return p, err
		}
		looks[p.share.Path] = look
		after.shares = append(after.shares, p.share)
		p.next.On = true
		p.next.Agreed = append(p.next.Agreed, p.share)
	case protocol.DriveShareRename:
		at := slices.IndexFunc(now.shares, func(s driveShare) bool { return s.Name == c.Name })
		if at < 0 {
			return p, shareError(protocol.CodeNotFound, "there is no share %.60q", c.Name)
		}
		old := now.shares[at]
		p.share.Path = old.Path
		if p.share.Name, err = newShareName(c.NewName, now.shares); err != nil {
			return p, err
		}
		after.shares[at] = p.share
		if p.next.ReadOnly[old.Name] == old.Path && old.Path != "" {
			p.next.ReadOnly[p.share.Name] = p.share.Path
		}
		delete(p.next.ReadOnly, old.Name)
		if n := slices.Index(p.next.Agreed, old); n >= 0 {
			p.next.Agreed[n] = p.share
		}
	default:
		return p, shareError(protocol.CodeBadRequest, "there is no plan for %.40q", c.Action)
	}
	p.plan.Name, p.plan.ShieldsUp = p.share.Name, now.shield
	p.plan.Opens = []protocol.DriveShare{}
	folders := after.folders(p.next)
	for _, share := range after.shares {
		if path, open := folders[share.Name]; open && path == share.Path && before[share.Name] != path {
			p.plan.Opens = append(p.plan.Opens, viewShare(share, protocol.DriveShareServed, looks))
		}
	}
	// All that decides what is done, not only what is shown.
	b, err := json.Marshal([]any{c, p.plan, p.next, now.shares})
	if err != nil {
		return p, err
	}
	p.plan.Token = Fingerprint(b)
	return p, nil
}

// newSharePath returns the path as it is stored.
func newSharePath(path string) (string, error) {
	if !filepath.IsAbs(path) || !utf8.ValidString(path) || strings.ContainsRune(path, 0) {
		return "", shareError(protocol.CodeDriveFolder, "a share needs the full path of a folder")
	}
	return filepath.Clean(path), nil
}

func canShare(path string, look folderLook) error {
	switch {
	case look.err != nil:
		return shareError(protocol.CodeDriveFolder, "%s cannot be shared: %v", path, look.err)
	case look.Ours:
		return shareError(protocol.CodeDriveFolder, "%s cannot be shared: TailSocks keeps its keys and passwords there", path)
	}
	return nil
}

// DriveSharePlan does not wait for other operations.
func (i *Instance) DriveSharePlan(ctx context.Context, c protocol.DriveShareChange) (protocol.DriveSharePlan, error) {
	p, err := i.planShares(ctx, c)
	if err == nil {
		i.addAccess(ctx, p.plan.Opens)
	}
	return p.plan, err
}

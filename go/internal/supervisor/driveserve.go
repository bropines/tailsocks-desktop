package supervisor

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/sharedfs"
	"tailscale.com/drive"
	"tailscale.com/ipn"
)

// The folders that an account shares with its network (Taildrive).
//
// Another device asks tailscaled, which checks the rules of the network and
// then asks the layer for the file. So the files are read and written with
// the user's rights, and only while the layer runs. tailscaled starts nothing
// for that (patch 99e). What is never served is in package sharedfs.
//
//   - The layer does not listen on a port, but on a socket in its private
//     folder, or on a pipe that only this user can open. No device, proxy,
//     TailCat tunnel or target of Serve can lead there, and no other user of
//     the computer. So there is no port to close or to keep.
//   - Each request also needs a random token of 256 bits. A new one is made
//     for each start of the server. Only the two processes know it: it goes
//     to tailscaled over its LocalAPI, and is in no file, log, argument or
//     answer. tailscaled puts it only into the address of its requests.
//   - While there is no layer, tailscaled finds nobody there and answers
//     others with an error. Nobody else can take the place of the layer: the
//     folder is private, and tailscaled checks who owns the pipe. A new layer
//     makes a new server and tells tailscaled, also one that went on running.
//   - What is not to be served any more also ends for those who are just
//     using it: the whole server ends, with all it does, and a new one begins
//     with what is left. If something that a device had started does not end,
//     there is no new one, and the user is told. See driveserver.go.
//
// What is served is what the user has agreed to (driveconsent.go) and
// tailscaled still has (drivelist.go). tailscaled says when its list changes.

// endWait is how long a change of the user waits until what others do has
// ended. Usually it has at once.
const endWait = 3 * time.Second

// folderServer is a part of Instance.
type folderServer struct {
	keep  *sharedfs.Keep
	looks looks
	kick  chan struct{} // see kickShares
	wait  time.Duration // endWait

	// closed and server are changed without a lock to end all access at once,
	// see cutShares. A server is only added with mu.
	closed atomic.Pointer[closedShares]
	server atomic.Pointer[shareServer]

	// file is held for each change of drive-shares.json. No other lock may be
	// taken with it, except for Instance.mu.
	file sync.Mutex
	left bool // nothing may be written any more; guarded by file

	// mu is held during a sync, and while tailscaled's list changes. It may be
	// taken with Instance.op, and file with it, but not the other way around.
	// Nothing that closes something for the user waits for it.
	mu      sync.Mutex
	follows bool // shareLoop runs, and ends the server

	// These are guarded by Instance.mu. shown is never changed, only
	// replaced. It is what a device can get now.
	view    protocol.Sharing
	shown   map[string]string
	unsaved string // see protocol.DriveShareUnsaved
}

// closedShares is what the user has closed, also if it could not be saved. It
// is never changed, only replaced, so each has its own address. Whoever opens
// something must compare that at the end.
type closedShares struct {
	off   bool
	names map[string]bool // of shares that were removed
}

// openSharing is for New.
func (i *Instance) openSharing() {
	others := slices.DeleteFunc(slices.Clone(i.cfg.AlsoKept), func(dir string) bool { return dir == i.cfg.Root })
	s := &i.share
	s.keep = sharedfs.NewKeep(i.cfg.Root, others...)
	s.keep.Logf = i.logf
	s.kick = make(chan struct{}, 1)
	s.wait = endWait
	s.closed.Store(&closedShares{})
	i.openLooks()
	s.view = i.restingSharing()
	if s.view.Reason != "" {
		i.logf("%s", s.view.Reason)
	}
}

// restingSharing is what is true while no tailscaled is followed.
func (i *Instance) restingSharing() protocol.Sharing {
	saved, err := i.wanted(i.share.closed.Load())
	if err != nil {
		return protocol.Sharing{Problem: protocol.DriveShareConsent, Reason: err.Error()}
	}
	return protocol.Sharing{On: saved.On}
}

// rest shows that nothing is served. A login of which it was known that it is
// another one than in the file stays so.
func (i *Instance) rest() {
	closed, s := i.share.closed.Load(), i.restingSharing()
	i.mu.Lock()
	s.On = s.On && i.share.view.On
	i.mu.Unlock()
	i.setSharing(closed, s, nil)
}

// addSharing needs mu.
func (i *Instance) addSharing(v *protocol.Account) {
	s := i.sharing()
	v.Sharing = &s
}

// sharing needs mu. What is true without a sync is more important than what
// the last one has found out.
func (i *Instance) sharing() protocol.Sharing {
	v := i.share.view
	v.Served = len(i.share.shown)
	v.On = v.On && !i.share.closed.Load().off
	server := i.share.server.Load()
	late := server != nil && server.late.Load()
	switch {
	case v.Problem == protocol.DriveShareConsent:
		if late {
			v.Reason += ". " + server.problem().Error()
		}
	case late:
		v.Problem, v.Reason = protocol.DriveShareRunning, server.problem().Error()
	case v.Problem == "" && i.share.unsaved != "":
		v.Problem, v.Reason = protocol.DriveShareUnsaved, i.share.unsaved
	}
	return v
}

// setSharing needs to know what is served. If the user has closed or agreed to
// something since, that was never true, and there must be another sync.
func (i *Instance) setSharing(closed *closedShares, s protocol.Sharing, served map[string]string) {
	i.mu.Lock()
	if i.share.closed.Load() != closed {
		s, served = i.share.view, i.share.shown
		if server := i.share.server.Load(); server == nil || server.hasEnded() {
			served = nil
		}
		i.kickShares()
	}
	changed := i.share.view != s || !maps.Equal(i.share.shown, served)
	i.share.view, i.share.shown = s, served
	i.mu.Unlock()
	if changed {
		i.cfg.OnChange()
	}
}

// cutShares ends all access at once, to all shares or to those with these
// names. It does not wait for what is running: a sync can wait for tailscaled,
// and everything else can wait for a folder. A sync that has begun before
// opens nothing. Afterwards settle waits for the server that it returns.
func (i *Instance) cutShares(names ...string) *shareServer {
	for {
		old := i.share.closed.Load()
		next := &closedShares{off: old.off || len(names) == 0, names: maps.Clone(old.names)}
		for _, name := range names {
			if next.names == nil {
				next.names = map[string]bool{}
			}
			next.names[name] = true
		}
		if i.share.closed.CompareAndSwap(old, next) {
			break
		}
	}
	server := i.share.server.Load()
	if server == nil || len(names) > 0 && !slices.ContainsFunc(names, server.serves) {
		i.cfg.OnChange()
		return nil
	}
	server.end()
	i.mu.Lock()
	i.share.shown = nil // a sync shows what is left
	i.mu.Unlock()
	i.cfg.OnChange()
	return server
}

// kickShares makes shareLoop look again. It never waits.
func (i *Instance) kickShares() {
	select {
	case i.share.kick <- struct{}{}:
	default:
	}
}

// shareNotify is for what tailscaled says on its bus.
func (i *Instance) shareNotify(n ipn.Notify) {
	look := n.State != nil || !n.DriveShares.IsNil()
	if n.Prefs != nil && n.Prefs.Valid() {
		for _, s := range n.Prefs.DriveShares().All() {
			look = look || s.Valid() && s.Path() != i.standIn()
		}
	}
	if look {
		i.kickShares()
	}
}

// shareLoop serves as long as a tailscaled is followed. The first kick comes
// when that answers.
func (i *Instance) shareLoop(ctx context.Context) {
	s := &i.share
	s.mu.Lock()
	s.follows = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.follows = false
		if err := i.closeShares(); err != nil {
			i.logf("sharing folders: %v", err)
		}
		i.rest()
	}()
	last := ""
	var again <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		case <-again:
		}
		again = nil
		err := i.syncShares(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			last = ""
			continue
		}
		again = time.After(statusRetry)
		if text := err.Error(); text != last {
			last = text
			i.logf("sharing folders: %v", err)
		}
	}
}

var (
	errStillRuns = errors.New("the access to the shared folders has ended. But something that another device had started, " +
		"such as copying, moving or deleting, is still running, because the computer has not answered yet. " +
		"So it may still change files. Nothing is shared until it ends")
	errStillListens = errors.New("the access to the shared folders has ended, but their server has not closed its socket yet. " +
		"Nothing is shared until it has")
	errCut = errors.New("something was closed meanwhile")
)

// problem is why a server that has ended is still there.
func (s *shareServer) problem() error {
	select {
	case <-s.idle:
		return errStillListens
	default:
		return errStillRuns
	}
}

// closeShares returns when no request gets an answer any more. Its error means
// that the server has not really ended, and so there can be no other one. It
// needs share.mu.
func (i *Instance) closeShares() error {
	s := i.share.server.Load()
	if s != nil {
		s.end()
	}
	return i.settle(s)
}

// settle waits for a limited time until a server that was told to end has
// ended. It needs no lock.
func (i *Instance) settle(s *shareServer) error {
	if s == nil || !s.hasEnded() {
		return nil
	}
	if !s.late.Load() { // otherwise it has had its time
		select {
		case <-s.gone:
		case <-time.After(i.share.wait):
		}
	}
	select {
	case <-s.gone:
		i.serverGone(s)
		return nil
	default:
	}
	if !s.late.Swap(true) {
		i.cfg.OnChange()
	}
	return s.problem()
}

func (i *Instance) serverGone(s *shareServer) {
	if i.share.server.CompareAndSwap(s, nil) {
		i.logf("serves no shared folders any more")
	}
}

// openShares needs share.mu and no server.
func (i *Instance) openShares() error {
	path, err := ipc.Path(i.cfg.Root, "drive-"+i.acc.ID)
	if err != nil {
		return err
	}
	if strings.Contains(path, "|") { // tailscaled divides the token from the path there
		return fmt.Errorf("tailscaled cannot use the socket %s because of the character | in its path", path)
	}
	ln, err := ipc.Listen(path)
	if err != nil {
		return err
	}
	s, err := newShareServer(ln, func(err error) {
		i.logf("the server of the shared folders ended: %v", err)
		time.AfterFunc(statusRetry, i.kickShares)
	})
	if err != nil {
		ln.Close()
		return err
	}
	i.share.server.Store(s)
	go func() {
		<-s.gone
		i.serverGone(s)
		if s.late.Load() { // it was shown, and nothing could be shared
			i.cfg.OnChange()
			i.kickShares()
		}
	}()
	return nil
}

// serve makes the server serve exactly these folders, or ends it if there are
// none. It needs share.mu.
func (i *Instance) serve(ctx context.Context, closed *closedShares, folders map[string]string, readOnly map[string]string) error {
	if s := i.share.server.Load(); s != nil {
		end := s.hasEnded()
		for name, path := range *s.served.Load() {
			end = end || folders[name] != path
		}
		if end {
			if err := i.closeShares(); err != nil {
				return err
			}
		}
	}
	if len(folders) == 0 {
		return nil
	}
	if err := i.share.keep.Check(); err != nil {
		return errors.Join(err, i.closeShares())
	}
	if i.share.server.Load() == nil {
		if err := i.openShares(); err != nil {
			return fmt.Errorf("the folders cannot be served: %w", err)
		}
	}
	s := i.share.server.Load()
	if s == nil {
		return errCut // it has just ended
	}
	// cutShares first says what is closed, and then ends the server that has
	// it. This is the other way around, so one of them always sees the other.
	before := *s.served.Swap(new(maps.Clone(folders)))
	if i.share.closed.Load() != closed {
		return errors.Join(errCut, i.closeShares())
	}
	s.files.LockShares()
	for name, path := range folders {
		if before[name] == "" { // the others keep their WebDAV locks
			folder := i.share.keep.Dir(s.ctx, path)
			if readOnly[name] == path {
				folder = sharedfs.ReadOnly(folder)
			}
			s.files.AddShareFSLocked(name, folder)
		}
	}
	s.files.UnlockShares()
	if len(folders) != len(before) {
		i.logf("serves %d shared folders", len(folders))
	}
	// Also if it was told before: it may be another tailscaled by now.
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := i.lc.DriveSetServerAddr(ctx, s.files.Addr()); err != nil {
		err = fmt.Errorf("tailscaled was not told who serves the folders: %w", err)
		return errors.Join(err, i.closeShares())
	}
	return nil
}

// folders are the shares that are served with these settings.
func (n sharingNow) folders(s sharing) map[string]string {
	all := map[string]string{}
	if !n.owner.known() || n.owner != s.shareOwner {
		return all
	}
	for _, share := range n.shares {
		// tailscaled only asks for names that it would also accept. Other
		// paths would begin where the layer was started.
		name, err := drive.NormalizeShareName(share.Name)
		if err == nil && name == share.Name && filepath.IsAbs(share.Path) && s.agreed(share) {
			all[name] = share.Path
		}
	}
	return all
}

// syncShares makes what is served fit. After it nothing more is served than
// that, also after an error. An error is worth another try.
func (i *Instance) syncShares(ctx context.Context) error {
	i.share.mu.Lock()
	defer i.share.mu.Unlock()
	if !i.share.follows {
		return fmt.Errorf("%w: the account's tailscaled does not run", ErrState)
	}
	closed := i.share.closed.Load()
	saved, werr := i.wanted(closed)
	if werr != nil || !saved.On { // before anything that can wait
		i.closeShares() // its error is shown, see sharing
		i.setSharing(closed, i.restingSharing(), nil)
	}
	if werr != nil {
		return werr
	}
	now, err := i.readShares(ctx, saved.Folders)
	if err == nil {
		if err = i.hidePaths(ctx, &now); err != nil {
			now.problem, now.reason = protocol.DriveShareFailed, err.Error()
		}
	}
	if !saved.On {
		if err != nil && now.known { // the rest is only about what is shared
			i.setSharing(closed, protocol.Sharing{Problem: now.problem, Reason: now.reason}, nil)
		}
		return err
	}
	if saved, werr = i.wanted(closed); werr != nil { // hidePaths can have changed it
		i.closeShares()
		i.setSharing(closed, i.restingSharing(), nil)
		return werr
	}
	view := protocol.Sharing{On: !now.owner.known() || now.owner == saved.shareOwner}
	var served map[string]string
	if now.problem != "" { // also after an error
		err = errors.Join(err, i.closeShares())
	} else {
		served = now.folders(saved)
		if err = i.serve(ctx, closed, served, saved.ReadOnly); err != nil {
			served = nil
			now.block(protocol.DriveShareFailed, err.Error())
		}
	}
	view.Problem, view.Reason = now.problem, now.reason
	i.setSharing(closed, view, served)
	return err
}

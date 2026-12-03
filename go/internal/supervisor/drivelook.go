package supervisor

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/doctor"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/sharedfs"
)

// Looking at a folder waits as long as the system does. With a lost network
// drive that can be for ever, and nothing can end it. So nobody looks with
// Instance.op, and each call waits only for a limited time.

const (
	lookWait = 5 * time.Second
	// looksMost is how many folders one account looks at at once. Those that
	// hang count too, so there are never more threads that wait.
	looksMost = 8
)

var (
	errSilent = errors.New("it does not answer. Perhaps it is on a network drive that is not connected")
	errBusy   = errors.New("it was not looked at, because too many other folders do not answer")
)

type folderLook struct {
	sharedfs.Look
	readOnly bool // the user cannot change the folder itself
	err      error
}

// silent says whether nothing is known about the folder.
func (l folderLook) silent() bool { return errors.Is(l.err, errSilent) || errors.Is(l.err, errBusy) }

type oneLook struct {
	done   chan struct{}
	result folderLook
}

// looks shares the look at a folder between all who ask for it. One that
// hangs is never begun again before it has ended.
type looks struct {
	look  func(path string) folderLook
	wait  time.Duration
	slots chan struct{}

	mu      sync.Mutex
	running map[string]*oneLook
}

func (i *Instance) openLooks() {
	l := &i.share.looks
	l.wait, l.slots, l.running = lookWait, make(chan struct{}, looksMost), map[string]*oneLook{}
	l.look = func(path string) (f folderLook) {
		if f.Look, f.err = i.share.keep.Look(path); f.err == nil && !f.Ours {
			can, err := doctor.CanWrite(path)
			f.readOnly = err == nil && !can
		}
		return f
	}
}

// at looks at these folders at the same time.
func (l *looks) at(ctx context.Context, paths ...string) map[string]folderLook {
	ctx, cancel := context.WithTimeout(ctx, l.wait)
	defer cancel()
	all := map[string]folderLook{}
	for _, path := range paths {
		all[path] = folderLook{}
	}
	results := make(chan func(), len(all))
	for path := range all {
		go func() {
			result := l.one(ctx, path)
			results <- func() { all[path] = result }
		}()
	}
	for range len(all) {
		(<-results)()
	}
	return all
}

// one returns at the latest when ctx ends.
func (l *looks) one(ctx context.Context, path string) folderLook {
	l.mu.Lock()
	one := l.running[path]
	l.mu.Unlock()
	if one == nil {
		select {
		case l.slots <- struct{}{}:
			one = l.begin(path)
		case <-ctx.Done():
			return folderLook{err: errBusy}
		}
	}
	select {
	case <-one.done:
		return one.result
	case <-ctx.Done():
		return folderLook{err: errSilent}
	}
}

// begin needs a slot, which is free again when it ends.
func (l *looks) begin(path string) *oneLook {
	l.mu.Lock()
	defer l.mu.Unlock()
	if one := l.running[path]; one != nil { // somebody else was quicker
		<-l.slots
		return one
	}
	one := &oneLook{done: make(chan struct{})}
	l.running[path] = one
	go func() {
		one.result = l.look(path)
		l.mu.Lock()
		delete(l.running, path)
		l.mu.Unlock()
		<-l.slots
		close(one.done)
	}()
	return one
}

// lookAt looks at the folders of these shares, as far as they are full paths.
func (i *Instance) lookAt(ctx context.Context, shares ...driveShare) map[string]folderLook {
	var paths []string
	for _, share := range shares {
		if filepath.IsAbs(share.Path) {
			paths = append(paths, share.Path)
		}
	}
	return i.share.looks.at(ctx, paths...)
}

// viewShare says what is true of a folder now. A state that it finds out is
// more important than the given one.
func viewShare(share driveShare, state string, looks map[string]folderLook) protocol.DriveShare {
	v := protocol.DriveShare{Name: webText(share.Name), Path: share.Path, State: state}
	l, looked := looks[share.Path]
	switch {
	case share.Path == "":
		v.State = protocol.DriveShareDenied
		v.Reason = "TailSocks does not know which folder this is. Remove it from the list and add it again"
	case !looked:
		v.State, v.Reason = protocol.DriveShareDenied, "its path is not a full one"
	case l.silent():
		v.State, v.Reason = protocol.DriveShareSilent, l.err.Error()
	case sharedfs.Gone(l.err):
		v.State = protocol.DriveShareGone
	case l.err != nil:
		v.State, v.Reason = protocol.DriveShareDenied, l.err.Error()
	case l.Ours:
		v.State = protocol.DriveShareOurs
	default:
		v.Real, v.Data, v.Home, v.System, v.ReadOnly = l.Real, l.Data, l.Home, l.System, l.readOnly
	}
	return v
}

package supervisor

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
)

// A folder on a lost network drive. Looking at it never ends.
func TestShareNeverWaitsForAFolder(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	l := &f.i.share.looks
	l.wait = 30 * time.Millisecond
	var began atomic.Int32
	answer := make(chan struct{})
	look := l.look
	l.look = func(path string) folderLook {
		if strings.Contains(path, "lost") {
			began.Add(1)
			<-answer
		}
		return look(path)
	}
	lostFolder := filepath.VolumeName(f.docs) + string(filepath.Separator) + "lost"
	lost := protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: "papers", Folder: lostFolder}
	for range 3 {
		if _, err := f.i.DriveSharePlan(t.Context(), lost); code(err) != protocol.CodeDriveFolder || !strings.Contains(err.Error(), "does not answer") {
			t.Errorf("adding it: %v", err)
		}
	}
	if n := began.Load(); n != 1 {
		t.Errorf("%d looks at the same folder have begun", n)
	}

	// It is in the list, and the others still have their state.
	f.set(func() { f.shares = append(f.shares, &drive.Share{Name: "papers", Path: lostFolder}) })
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Error(err)
	}
	if got := f.folders(""); got["docs"] != "served "+f.docs || got["papers"] != "silent "+lostFolder {
		t.Errorf("the list is %q", got)
	}
	on := protocol.DriveShareChange{Action: protocol.DriveShareOn}
	if p := f.plan(on); len(p.Opens) != 1 || p.Opens[0].State != protocol.DriveShareSilent || p.Opens[0].Reason == "" {
		t.Errorf("turning it on opens %+v", p.Opens)
	}

	// Nobody who looks has a lock that off, stop or the end need.
	l.look = func(path string) folderLook {
		for name, lock := range map[string]interface {
			TryLock() bool
			Unlock()
		}{"op": &f.i.op, "share.mu": &f.i.share.mu, "share.file": &f.i.share.file, "mu": &f.i.mu} {
			if !lock.TryLock() {
				t.Errorf("%s is held while a folder is looked at", name)
				continue
			}
			lock.Unlock()
		}
		return look(path)
	}
	if err := f.apply(protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: "new", Folder: f.docs}); err != nil {
		t.Error(err)
	}

	// More of them do not begin more and more looks.
	l.look = func(path string) folderLook {
		began.Add(1)
		<-answer
		return look(path)
	}
	for n := range 2 * looksMost {
		l.at(t.Context(), fmt.Sprintf("/lost/%d", n))
	}
	if n := began.Load(); n != looksMost {
		t.Errorf("%d looks hang", n)
	}
	if got := l.at(t.Context(), f.docs)[f.docs]; !got.silent() || !strings.Contains(got.err.Error(), "too many other folders") {
		t.Errorf("another folder: %v", got.err)
	}
	if err := f.i.DriveShareApply(t.Context(), turnOff); err != nil {
		t.Errorf("off: %v", err)
	}
	f.want("off", "")
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	f.i.shareLoop(ended)

	// They can be looked at again as soon as they answer.
	close(answer)
	for range looksMost {
		l.slots <- struct{}{}
	}
	for range looksMost {
		<-l.slots
	}
	l.look, l.wait = look, lookWait
	if got := l.at(t.Context(), f.docs)[f.docs]; got.err != nil {
		t.Errorf("after they have answered: %v", got.err)
	}
	if len(l.running) != 0 {
		t.Errorf("%d looks are left", len(l.running))
	}
}

// What has changed while a folder was looked at needs another question.
func TestShareComparesAfterTheLook(t *testing.T) {
	for what, change := range map[string]func(f *fakeSharer){
		"another list":   func(f *fakeSharer) { f.shares = append(f.shares, &drive.Share{Name: "new", Path: f.docs}) },
		"another device": func(f *fakeSharer) { f.status.Self.ID = "n2" },
		"another user":   func(f *fakeSharer) { f.status.Self.UserID = 8 },
		"another server": func(f *fakeSharer) { f.control = "http://headscale.lan:8080" },
		"not allowed":    func(f *fakeSharer) { f.status.Self.CapMap = nil },
		"another file": func(f *fakeSharer) {
			if err := f.i.editSharing(func(s *sharing) { s.Agreed = append(s.Agreed, driveShare{"x", f.docs}) }); err != nil {
				t.Error(err)
			}
		},
		"off": func(f *fakeSharer) { go f.i.DriveShareApply(context.Background(), turnOff) },
	} {
		f := newFakeSharer(t)
		if err := f.apply(f.add("docs")); err != nil {
			t.Fatal(err)
		}
		p := protocol.DriveShareApplyParams{Change: f.add("papers")}
		p.Token = f.plan(p.Change).Token
		look := f.i.share.looks.look
		done := false
		f.i.share.looks.look = func(path string) folderLook {
			if !done {
				done = true
				f.set(func() { change(f) })
				if what == "off" {
					waitUntil(t, what, func() bool { return f.i.share.closed.Load().off })
				}
			}
			return look(path)
		}
		err := f.i.DriveShareApply(t.Context(), p)
		if code(err) != protocol.CodeDriveChanged {
			t.Errorf("%s: %v", what, err)
		}
		f.set(func() {
			for _, s := range f.shares {
				if s.Name == "papers" {
					t.Errorf("%s: it is in the list", what)
				}
			}
		})
	}
}

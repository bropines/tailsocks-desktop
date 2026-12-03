package supervisor

import (
	"os"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

// A yes is only for this device, this user and this control server.
func TestShareNeedsTheSameOwner(t *testing.T) {
	const own = "http://headscale.lan:8080"
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	saved, err := f.i.readSharing()
	if want := (shareOwner{"n1", 7, ipn.DefaultControlURL}); saved.shareOwner != want || err != nil {
		t.Errorf("the file has %+v, %v", saved.shareOwner, err)
	}
	on := protocol.DriveShareChange{Action: protocol.DriveShareOn}
	for what, change := range map[string]func(){
		"another device": func() { f.status.Self.ID = "n2" },
		"another user":   func() { f.status.Self.UserID = 8 },
		"another server": func() { f.control = own },
	} {
		f.set(change)
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		f.want(what, "")
		if v := f.i.DriveShares(t.Context(), false); v.On || f.i.View().Sharing.On {
			t.Errorf("%s: %+v", what, v)
		}
		if p := f.plan(on); len(p.Opens) != 1 || p.Opens[0].Path != f.docs {
			t.Errorf("%s: the question is about %+v", what, p.Opens)
		}
		f.set(func() { f.status.Self.ID, f.status.Self.UserID, f.control = "n1", 7, "https://login.tailscale.com" })
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
		f.want("as before "+what, "", "docs")
	}

	// Without the user nothing is known.
	f.set(func() { f.status.Self.UserID = 0 })
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Error(err)
	}
	f.want("an unknown user", protocol.DriveShareFailed)
	if _, err := f.i.DriveSharePlan(t.Context(), on); code(err) != protocol.CodeDriveBlocked {
		t.Errorf("there is a plan for an unknown user: %v", err)
	}
	f.set(func() { f.status.Self.UserID = 7 })

	// The first builds saved only the device, and others can be missing too.
	for what, owner := range map[string]shareOwner{
		"only the device": {Node: "n1"}, "no server": {Node: "n1", User: 7}, "no user": {Node: "n1", Control: ipn.DefaultControlURL},
	} {
		saved.shareOwner = owner
		if err := f.i.writeSharing(saved); err != nil {
			t.Fatal(err)
		}
		f.i.syncShares(t.Context())
		f.want(what, "")
		again, err := New(f.i.cfg, f.i.acc)
		if err != nil {
			t.Fatal(err)
		}
		if again.View().Sharing.On || f.i.View().Sharing.On {
			t.Errorf("%s: it is on", what)
		}
		again.drop.Close()
		if p := f.plan(on); len(p.Opens) != 1 {
			t.Errorf("%s: the question is about %+v", what, p.Opens)
		}
	}
}

// readOnly makes it impossible to save what is shared.
func (f *fakeSharer) readOnly(t *testing.T) (undo func()) {
	t.Helper()
	undo = unwritable(t, f.i.sharingFile())
	if err := account.WriteFile(f.i.sharingFile(), nil); err == nil {
		t.Fatal("it can be saved, so this shows nothing")
	}
	return undo
}

func TestShareRemoveEndsTheAccessWithoutSaving(t *testing.T) {
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	f := newFakeSharer(t)
	for _, name := range []string{"docs", "papers"} {
		if err := f.apply(f.add(name)); err != nil {
			t.Fatal(err)
		}
	}
	undo := f.readOnly(t)
	f.set(func() { f.fail = "shares" })
	err := f.i.DriveShareApply(t.Context(), remove)
	if err == nil || !strings.Contains(err.Error(), "shared again when TailSocks starts the next time") {
		t.Errorf("neither is saved: %v", err)
	}
	for _, what := range []string{"neither is saved", "after another sync"} {
		f.want(what, protocol.DriveShareUnsaved, "papers")
		if v := f.i.DriveShares(t.Context(), false); !v.On || !strings.Contains(v.Reason, "next time") {
			t.Errorf("%s: %+v", what, v)
		}
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
	}
	if s, err := f.i.readSharing(); len(s.Agreed) != 2 || err != nil {
		t.Errorf("the file is %+v, %v, so this shows nothing", s, err)
	}

	// It is only not saved. Then nothing leads to it.
	f.set(func() { f.fail = "" })
	if err := f.i.DriveShareApply(t.Context(), remove); err == nil || !strings.Contains(err.Error(), "could not save") ||
		strings.Contains(err.Error(), "next time") {
		t.Errorf("it is not saved: %v", err)
	}
	undo()
	if err := f.i.DriveShareApply(t.Context(), turnOff); err != nil {
		t.Error(err)
	}
	f.want("all of it is saved", "")
	if s, err := f.i.readSharing(); s.On || len(s.Agreed) != 1 || err != nil {
		t.Errorf("the file is %+v, %v", s, err)
	}

	// A new yes is for a removed name too.
	if err := f.apply(f.add("docs")); err != nil {
		t.Error(err)
	}
	f.want("a new yes", "", "papers", "docs")

	// A damaged file cannot say that it is not agreed to any more.
	if err := os.WriteFile(f.i.sharingFile(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.i.DriveShareApply(t.Context(), remove); err == nil {
		t.Error("with a damaged file it is no error")
	}
	f.want("a damaged file", protocol.DriveShareConsent)
	f.onlyStandIn("a damaged file", "papers")
}

// Another layer can have the file after the end, and an account's folder is
// deleted when it is removed.
func TestShareWritesNothingAfterTheEnd(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	f.i.leaveSharing()
	if err := f.i.DriveShareApply(t.Context(), turnOff); err == nil {
		t.Error("it was not saved, and there is no error")
	}
	f.want("after the end", protocol.DriveShareUnsaved)
	if s, err := f.i.readSharing(); !s.On || err != nil {
		t.Errorf("the file has changed: %+v, %v", s, err)
	}
	if err := f.i.agree(f.i.share.closed.Load(), sharing{}); err == nil {
		t.Error("a yes was saved")
	}
}

// tailscaled says nothing when it is allowed and has no shares.
func TestShareIsAllowedLater(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	if err := f.i.DriveShareApply(t.Context(), remove); err != nil {
		t.Fatal(err)
	}
	for problem, change := range map[string][2]func(){
		protocol.DriveShareNotAllowed: {
			func() { f.status.Self.CapMap = nil },
			func() { f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.TaildriveShare: nil} },
		},
		protocol.DriveNotConnected: {func() { f.status.BackendState = "Stopped" }, func() { f.status.BackendState = "Running" }},
	} {
		f.set(change[0])
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
		kicked := func() bool { return len(f.i.share.kick) == 1 }
		if v := f.i.DriveShares(t.Context(), false); v.Problem != problem || kicked() {
			t.Errorf("%s: %+v, and a new sync: %v", problem, v, kicked())
		}
		f.set(change[1])
		if v := f.i.DriveShares(t.Context(), false); v.Problem != "" || !kicked() {
			t.Errorf("after %s: %+v, and a new sync: %v", problem, v, kicked())
		}
		select {
		case <-f.i.share.kick:
		default: // it was said above
		}
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
		if v := f.i.DriveShares(t.Context(), false); v.Problem != "" || kicked() || f.i.View().Sharing.Problem != "" {
			t.Errorf("after the sync: %+v, and a new sync: %v", v, kicked())
		}
	}

	// What only a sync can find out stays.
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	f.set(func() { f.fail = "address" })
	f.i.syncShares(t.Context())
	f.want("tailscaled was not told", protocol.DriveShareFailed)
	if v := f.i.DriveShares(t.Context(), false); v.Problem != protocol.DriveShareFailed || v.Reason == "" {
		t.Errorf("%+v", v)
	}
}

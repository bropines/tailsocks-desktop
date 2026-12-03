package supervisor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/drive"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tailcfg/peercap"
	"tailscale.com/types/key"
)

// The whole way to another device is in driveshare_test.go of the server.

// fakeSharer is a tailscaled with a list of shares.
type fakeSharer struct {
	t    *testing.T
	i    *Instance
	docs string // a folder that can be shared

	mu     sync.Mutex
	status ipnstate.Status
	shares []*drive.Share
	addr   string            // who serves them, with the token
	rules  map[string]string // of the device with this address
	fail   string            // the end of the path of a call that fails
	// instead is stored as the folder of a new share.
	instead string
	control string
	before  func(call string) // of each call, without mu
}

func newFakeSharer(t *testing.T) *fakeSharer {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("NOT CHECKED: as root nothing is shared")
	}
	f := &fakeSharer{t: t, rules: map[string]string{}, status: ipnstate.Status{
		BackendState: "Running",
		Self: &ipnstate.PeerStatus{
			ID: "n1", UserID: 7, InNetworkMap: true, CapMap: tailcfg.NodeCapMap{nodecap.TaildriveShare: nil},
		},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{},
	}}
	api := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(api.Close)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.docs = filepath.Join(root, "docs")
	data := filepath.Join(root, "data")
	for _, dir := range []string{f.docs, filepath.Join(data, "accounts", "0123456789ab")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.docs, "a.txt"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{Root: data, Logf: func(string, ...any) {}, OnChange: func() {}, Downloads: func() (string, error) { return root, nil }}
	if f.i, err = New(cfg, account.Account{ID: "0123456789ab"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.i.drop.Close)
	f.i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", api.Listener.Addr().String())
	}
	f.i.view.Process, f.i.view.State = protocol.ProcessRunning, "Running"
	// As shareLoop does, but a test decides when there is a sync.
	f.i.share.follows = true
	t.Cleanup(func() {
		f.i.share.mu.Lock()
		defer f.i.share.mu.Unlock()
		f.i.closeShares()
	})
	return f
}

func (f *fakeSharer) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/localapi/v0/")
	var before func(call string)
	f.set(func() { before = f.before })
	if before != nil {
		before(r.Method + " " + path)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if f.fail != "" && strings.HasSuffix(path, f.fail) {
		http.Error(w, "the fake reason", http.StatusInternalServerError)
		return
	}
	switch r.Method + " " + path {
	case "GET status":
		json.NewEncoder(w).Encode(f.status)
	case "GET prefs":
		json.NewEncoder(w).Encode(&ipn.Prefs{DriveShares: f.shares, ControlURL: f.control})
	case "PATCH prefs":
		var mp ipn.MaskedPrefs
		if err := json.Unmarshal(body, &mp); err != nil || !mp.DriveSharesSet {
			f.t.Errorf("it changes %s, %v", body, err)
		}
		only := ipn.MaskedPrefs{DriveSharesSet: true}
		only.DriveShares = mp.DriveShares
		if want, _ := json.Marshal(&only); !bytes.Equal(bytes.TrimSpace(body), want) {
			f.t.Errorf("it changes more than the shares: %s", body)
		}
		f.shares = mp.DriveShares
		json.NewEncoder(w).Encode(&ipn.Prefs{DriveShares: f.shares, ControlURL: f.control})
	case "GET whois":
		ip := r.URL.Query().Get("addr")
		who := apitype.WhoIsResponse{Node: &tailcfg.Node{}, UserProfile: &tailcfg.UserProfile{LoginName: "bob@example.com"}}
		if rule, ok := f.rules[ip]; ok {
			who.CapMap = tailcfg.PeerCapMap{peercap.Taildrive: {tailcfg.RawMessage(rule)}}
		}
		json.NewEncoder(w).Encode(who)
	case "PUT drive/fileserver-address":
		f.addr = string(body)
		w.WriteHeader(http.StatusCreated)
	case "PUT drive/shares":
		var s drive.Share
		json.Unmarshal(body, &s)
		s.Path = cmp.Or(f.instead, s.Path)
		f.shares = append(f.shares, &s)
		w.WriteHeader(http.StatusCreated)
	case "POST drive/shares":
		var names [2]string
		json.Unmarshal(body, &names)
		for _, s := range f.shares {
			if s.Name == names[0] {
				s.Name = names[1]
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case "DELETE drive/shares":
		f.shares = slices.DeleteFunc(f.shares, func(s *drive.Share) bool { return s.Name == string(body) })
		w.WriteHeader(http.StatusNoContent)
	default:
		f.t.Errorf("tailscaled was asked for %s %s", r.Method, path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeSharer) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeSharer) plan(c protocol.DriveShareChange) protocol.DriveSharePlan {
	f.t.Helper()
	p, err := f.i.DriveSharePlan(f.t.Context(), c)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fakeSharer) apply(c protocol.DriveShareChange) error {
	f.t.Helper()
	return f.i.DriveShareApply(f.t.Context(), protocol.DriveShareApplyParams{Change: c, Token: f.plan(c).Token})
}

func (f *fakeSharer) add(name string) protocol.DriveShareChange {
	return protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: name, Folder: f.docs}
}

// get asks as tailscaled would, with what it was told last.
func (f *fakeSharer) get(name string) (int, error) {
	f.t.Helper()
	var addr string
	f.set(func() { addr = f.addr })
	token, socket, _ := strings.Cut(addr, "|")
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return ipc.Dial(ctx, socket)
	}}
	res, err := (&http.Client{Transport: tr}).Get("http://layer/" + token + "/" + name + "/a.txt")
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

// want checks what is served, what the snapshot says, and the list.
func (f *fakeSharer) want(what, problem string, names ...string) {
	f.t.Helper()
	for _, name := range []string{"docs", "papers"} {
		code, err := f.get(name)
		if served := err == nil && code == http.StatusOK; served != slices.Contains(names, name) {
			f.t.Errorf("%s: %s: %d, %v", what, name, code, err)
		}
	}
	if s := f.i.View().Sharing; s == nil || s.Served != len(names) || s.Problem != problem || (s.Reason == "") != (problem == "") {
		f.t.Errorf("%s: the snapshot says %+v, want %q", what, s, problem)
	}
	var served []string
	for _, s := range f.i.DriveShares(f.t.Context(), false).Shares {
		if s.State == protocol.DriveShareServed {
			served = append(served, s.Name)
		}
	}
	if !slices.Equal(served, names) {
		f.t.Errorf("%s: the list says that %q are served, want %q", what, served, names)
	}
}

func code(err error) string {
	var e *protocol.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestShareFollowsTailscaled(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	f.want("after the yes", "", "docs")
	first := f.addr
	for _, tt := range []struct {
		what, problem string
		on, off       func()
	}{
		{"no drive:share", protocol.DriveShareNotAllowed, func() { f.status.Self.CapMap = nil },
			func() { f.status.Self.CapMap = tailcfg.NodeCapMap{nodecap.TaildriveShare: nil} }},
		{"disconnected", protocol.DriveNotConnected, func() { f.status.BackendState = "Stopped" }, func() { f.status.BackendState = "Running" }},
		{"no status", protocol.DriveShareFailed, func() { f.fail = "status" }, func() { f.fail = "" }},
		{"no list", protocol.DriveShareFailed, func() { f.fail = "prefs" }, func() { f.fail = "" }},
		{"another tailscaled", protocol.DriveShareCore, func() { f.i.coreNote = "it is another one" }, func() { f.i.coreNote = "" }},
	} {
		f.set(tt.on)
		err := f.i.syncShares(t.Context())
		if (err != nil) != (tt.problem == protocol.DriveShareFailed) {
			t.Errorf("%s: %v", tt.what, err)
		}
		f.want(tt.what, tt.problem)
		if v := f.i.DriveShares(t.Context(), false); !v.On || v.Problem != tt.problem || v.Reason == "" {
			t.Errorf("%s: %+v", tt.what, v)
		}
		if _, err := f.i.DriveSharePlan(t.Context(), f.add("papers")); err == nil {
			t.Errorf("%s: there is a plan", tt.what)
		}
		f.set(tt.off)
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Errorf("after %s: %v", tt.what, err)
		}
		f.want("after "+tt.what, "", "docs")
	}
	if f.addr == first {
		t.Error("a new server has the old token")
	}

	// With another login it is another network, which nobody was asked about.
	f.set(func() { f.status.Self.ID = "n2" })
	f.i.syncShares(t.Context())
	f.want("another login", "")
	if v := f.i.DriveShares(t.Context(), false); v.On || len(v.Shares) != 1 || v.Shares[0].State != protocol.DriveShareOff {
		t.Errorf("another login: %+v", v)
	}
	p := f.plan(protocol.DriveShareChange{Action: protocol.DriveShareOn})
	if len(p.Opens) != 1 {
		t.Errorf("turning it on opens %+v", p.Opens)
	}
	f.set(func() { f.status.Self.ID = "n1" })
	f.i.syncShares(t.Context())
	f.want("the login from before", "", "docs")

	// tailscaled was not told, so it cannot be served.
	f.set(func() { f.fail = "address"; f.addr = "" })
	if err := f.i.syncShares(t.Context()); err == nil {
		t.Error("tailscaled was not told, and there is no error")
	}
	f.want("tailscaled was not told", protocol.DriveShareFailed)
}

// A stop, or the end of tailscaled, ends the loop while it does nothing.
func TestShareLoopEndsTheServer(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	f.i.share.mu.Lock()
	f.i.share.follows = false
	f.i.closeShares()
	f.i.share.mu.Unlock()
	f.i.rest()
	if err := f.i.syncShares(t.Context()); !errors.Is(err, ErrState) {
		t.Errorf("without a tailscaled: %v", err)
	}

	served := make(chan struct{}, 1)
	f.i.cfg.OnChange = func() {
		if f.i.View().Sharing.Served == 1 {
			served <- struct{}{}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		f.i.shareLoop(ctx)
	}()
	f.i.kickShares()
	<-served
	f.i.share.mu.Lock() // the sync is over, and no other one comes
	f.i.share.mu.Unlock()
	f.want("in the loop", "", "docs")
	cancel()
	<-ended
	f.want("after the loop", "")
	if !f.i.View().Sharing.On {
		t.Error("the end of the loop has turned sharing off")
	}
}

func TestShareOffIsFinal(t *testing.T) {
	f := newFakeSharer(t)
	off := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareTurnOff}}
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}

	// Also if it cannot be recorded, and then the user knows.
	file := f.i.sharingFile()
	dir := filepath.Dir(file)
	if err := os.Rename(dir, dir+"2"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+"2", dir); err != nil {
		t.Skip("NOT CHECKED: no links:", err)
	}
	undo := f.readOnly(t)
	if err := f.i.DriveShareApply(t.Context(), off); err == nil || !strings.Contains(err.Error(), "nothing is shared now") {
		t.Errorf("it could not be saved: %v", err)
	}
	undo()
	unsaved := func(what string) {
		t.Helper()
		f.want(what, protocol.DriveShareUnsaved)
		s, v := f.i.View().Sharing, f.i.DriveShares(t.Context(), false)
		if s.On || v.On || v.Problem != protocol.DriveShareUnsaved || !strings.Contains(v.Reason, "starts the next time") {
			t.Errorf("%s: %+v, %+v", what, s, v)
		}
	}
	unsaved("off, not saved")
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Error(err)
	}
	unsaved("off, not saved, and something changes")
	f.i.rest()
	unsaved("off, not saved, and the account stops")
	if s, err := f.i.readSharing(); !s.On || err != nil {
		t.Errorf("the file is %+v, %v, so this shows nothing", s, err)
	}
	if err := f.i.DriveShareApply(t.Context(), off); err != nil {
		t.Error(err)
	}
	if s, err := f.i.readSharing(); s.On || len(s.Agreed) != 1 || err != nil {
		t.Errorf("after it was saved: %+v, %v", s, err)
	}
	f.want("off, and saved", "")

	// A second folder also opens the first one, and the plan says so.
	if p := f.plan(f.add("papers")); len(p.Opens) != 2 {
		t.Errorf("the plan opens %+v", p.Opens)
	}
	if err := f.apply(f.add("papers")); err != nil {
		t.Fatal(err)
	}
	f.want("both", "", "docs", "papers")

	// A damaged file shares nothing, and what the user wants is not known,
	// also without tailscaled. Off puts it away, and forgets the folders.
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.i.syncShares(t.Context()); err == nil {
		t.Error("a damaged file is no error")
	}
	f.want("a damaged file", protocol.DriveShareConsent)
	if _, err := f.i.DriveSharePlan(t.Context(), protocol.DriveShareChange{Action: protocol.DriveShareOn}); code(err) != protocol.CodeDriveBlocked {
		t.Errorf("a plan with a damaged file: %v", err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	f.i.shareLoop(ended)
	f.want("a damaged file, and the account has stopped", protocol.DriveShareConsent)
	if v := f.i.DriveShares(t.Context(), false); v.Problem != protocol.DriveShareConsent || !v.Known || v.Shares[0].Reason != v.Reason {
		t.Errorf("a damaged file: %+v", v)
	}
	if again, err := New(f.i.cfg, f.i.acc); err != nil || again.View().Sharing.Problem != protocol.DriveShareConsent {
		t.Errorf("a damaged file in a new layer: %v", err)
	} else {
		again.drop.Close()
	}
	f.i.share.follows = true
	if err := f.i.DriveShareApply(t.Context(), off); err != nil {
		t.Error(err)
	}
	f.want("it was put away", "")
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(file), damagedName)); string(b) != "{" {
		t.Errorf("the damaged file is %q, %v", b, err)
	}
	if p := f.plan(protocol.DriveShareChange{Action: protocol.DriveShareOn}); len(p.Opens) != 0 {
		t.Errorf("no folder is known, but turning it on opens %+v", p.Opens)
	}
	for _, s := range f.i.DriveShares(t.Context(), false).Shares {
		if s.State != protocol.DriveShareDenied || s.Path != "" || !strings.Contains(s.Reason, "add it again") {
			t.Errorf("its folder is not known: %+v", s)
		}
	}
}

func TestShareLosesNothingThatWasNotAgreed(t *testing.T) {
	f := newFakeSharer(t)
	// tailscaled stores something else than was agreed to.
	plan := f.plan(f.add("docs"))
	other := filepath.Dir(f.docs)
	f.set(func() { f.instead = other })
	if err := f.i.DriveShareApply(t.Context(), protocol.DriveShareApplyParams{Change: f.add("docs"), Token: plan.Token}); err == nil {
		t.Error("another folder was stored, and there is no error")
	}
	f.want("another folder was stored", "")
	f.set(func() { f.instead = "" })
	if v := f.i.DriveShares(t.Context(), false); v.On || len(v.Shares) != 1 || v.Shares[0].Path != other {
		t.Errorf("%+v", v)
	}

	// Removing ends the access first, also if tailscaled keeps it.
	f.set(func() { f.shares = nil })
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	f.want("agreed", "", "docs")
	f.set(func() { f.fail = "shares" })
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	if err := f.i.DriveShareApply(t.Context(), remove); err == nil || !strings.Contains(err.Error(), "not served any more") {
		t.Errorf("tailscaled keeps it: %v", err)
	}
	f.want("removed, but tailscaled keeps it", "")

	f.set(func() { f.fail = "" })
	f.i.left = true
	if err := f.i.DriveShareApply(t.Context(), remove); !errors.Is(err, ErrState) {
		t.Errorf("while the layer ends: %v", err)
	}
}

// Without a full path it would begin where the layer was started.
func TestShareNeedsAFullPath(t *testing.T) {
	f := newFakeSharer(t)
	t.Chdir(f.docs)
	f.set(func() { f.shares = []*drive.Share{{Name: "docs"}, {Name: "papers", Path: "."}} })
	on := protocol.DriveShareChange{Action: protocol.DriveShareOn}
	if p := f.plan(on); len(p.Opens) != 0 {
		t.Errorf("it would open %+v", p.Opens)
	}
	if err := f.apply(on); err != nil {
		t.Error(err)
	}
	f.want("paths that are not full", "")
	for _, s := range f.i.DriveShares(t.Context(), false).Shares {
		if s.State != protocol.DriveShareDenied || s.Reason == "" {
			t.Errorf("%+v", s)
		}
	}
}

func TestShareAccess(t *testing.T) {
	f := newFakeSharer(t)
	for n, rule := range []string{
		`{"shares":["docs"],"access":"ro"}`, `{"shares":["*"],"access":"rw"}`, `{"shares":["papers"],"access":"rw"}`,
		"", `{"shares":["docs"],"access":"something new"}`, `"not a rule"`,
	} {
		ip := netip.AddrFrom4([4]byte{100, 64, 0, byte(n + 2)})
		f.status.Peer[key.NewNode().Public()] = &ipnstate.PeerStatus{
			ID: tailcfg.StableNodeID(fmt.Sprint(n)), DNSName: fmt.Sprintf("device%d\x1b.ts.net.", n), TailscaleIPs: []netip.Addr{ip},
		}
		if rule != "" {
			f.rules[ip.String()] = rule
		}
	}
	a := f.plan(f.add("docs")).Opens[0].Access
	if a == nil || a.Problem != "" || a.Write != 1 || a.Read != 2 || a.Unchecked != 0 || len(a.Devices) != 3 {
		t.Fatalf("%+v", a)
	}
	if d := a.Devices; !d[0].Write || d[0].Name != `device1\x1b.ts.net` || d[0].User != "bob@example.com" ||
		d[1].Write || d[1].Name != `device0\x1b.ts.net` {
		t.Errorf("the devices are %+v", d)
	}
	f.set(func() { f.fail = "whois" })
	if a := f.plan(f.add("docs")).Opens[0].Access; a == nil || a.Problem == "" || a.Read+a.Write+len(a.Devices) != 0 {
		t.Errorf("it is not known: %+v", a)
	}

	devices := make([]shareDevice, 30)
	for n := range devices {
		devices[n].Name, devices[n].may = fmt.Sprint(n), drive.Permissions{"docs": drive.PermissionReadOnly}
	}
	devices[29].may = drive.Permissions{"*": drive.PermissionReadWrite}
	if a := accessTo("docs", devices, 7); a.Read != 29 || a.Write != 1 || a.Unchecked != 7 || len(a.Devices) != shareDevicesShown || !a.Devices[0].Write {
		t.Errorf("many devices: %+v", a)
	}
}

func TestShareNames(t *testing.T) {
	f := newFakeSharer(t)
	for _, tt := range []struct{ want, name, folder string }{
		{protocol.CodeDriveName, "Документы", f.docs}, {protocol.CodeDriveName, " ", f.docs},
		{protocol.CodeDriveFolder, "a", "relative"}, {protocol.CodeDriveFolder, "a", f.docs + "\x00"},
		{protocol.CodeDriveFolder, "a", f.docs + "\xff"}, {protocol.CodeDriveFolder, "a", f.i.cfg.Root},
		{protocol.CodeDriveFolder, "a", f.i.cfg.Dir("0123456789ab")}, {protocol.CodeDriveFolder, "a", filepath.Join(f.docs, "a.txt")},
	} {
		_, err := f.i.DriveSharePlan(t.Context(), protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: tt.name, Folder: tt.folder})
		if code(err) != tt.want {
			t.Errorf("%q, %q: %v, want %s", tt.name, tt.folder, err, tt.want)
		}
	}
	parent := filepath.Dir(f.docs) // the data folder is in it
	p := f.plan(protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: "All (1)", Folder: parent + string(filepath.Separator)})
	if p.Name != "all (1)" || len(p.Opens) != 1 || p.Opens[0].Path != parent || !p.Opens[0].Data || p.Opens[0].Home {
		t.Errorf("%+v", p)
	}
	for _, c := range []protocol.DriveShareChange{
		{Action: protocol.DriveShareOn}, {Action: protocol.DriveShareRename, Name: "none", NewName: "a"},
		{Action: protocol.DriveShareTurnOff}, {Action: "something new"},
	} {
		if _, err := f.i.DriveSharePlan(t.Context(), c); err == nil {
			t.Errorf("%+v has a plan", c)
		}
	}
}

func TestShareReadOnlyRefusesWrites(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	put := func(body string) int {
		var addr string
		f.set(func() { addr = f.addr })
		token, socket, _ := strings.Cut(addr, "|")
		tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return ipc.Dial(ctx, socket) }}
		defer tr.CloseIdleConnections()
		req, err := http.NewRequest(http.MethodPut, "http://layer/"+token+"/docs/new.txt", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res, err := (&http.Client{Transport: tr}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if code := put("test"); code < 200 || code >= 300 {
		t.Fatalf("default write: %d", code)
	}
	yes := true
	change := protocol.DriveShareChange{Action: protocol.DriveShareReadOnly, Name: "docs", ReadOnly: &yes}
	if err := f.i.DriveShareApply(t.Context(), protocol.DriveShareApplyParams{Change: change}); err != nil {
		t.Fatal(err)
	}
	// The WebDAV implementation maps an OpenFile refusal to 404.
	if code := put("changed"); code != http.StatusNotFound {
		t.Fatalf("read-only write: %d", code)
	}
	if b, err := os.ReadFile(filepath.Join(f.docs, "new.txt")); err != nil || string(b) != "test" {
		t.Fatalf("file changed: %q, %v", b, err)
	}
	saved, err := f.i.readSharing()
	if err != nil || saved.ReadOnly["docs"] != f.docs {
		t.Fatalf("choice not saved: %+v, %v", saved.ReadOnly, err)
	}
	shares := f.i.DriveShares(t.Context(), false)
	if len(shares.Shares) != 1 || shares.Shares[0].ShareReadOnly == nil || !*shares.Shares[0].ShareReadOnly {
		t.Fatalf("view: %+v", shares)
	}
	f.i.share.mu.Lock()
	err = f.i.closeShares()
	f.i.share.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Fatal(err)
	}
	if code := put("changed again"); code != http.StatusNotFound {
		t.Fatalf("after restart: %d", code)
	}
	yes = false
	if err := f.i.DriveShareApply(t.Context(), protocol.DriveShareApplyParams{Change: change}); err != nil {
		t.Fatal(err)
	}
	if code := put("changed"); code < 200 || code >= 300 {
		t.Fatalf("write restored: %d", code)
	}
}

package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tailcfg/peercap"
	"tailscale.com/tstest/integration/testcontrol"
)

// Like taildrop_test.go: two accounts of one layer in one network, with the
// real tailscaled. "reader" uses Taildrive as any other device would.

type shareTest struct {
	t              *testing.T
	ctl            *testcontrol.Server
	root, dir      string
	l              *layer
	c              *conn
	sharer, reader protocol.Account
	http           *http.Client // through the reader's Taildrive
	base           string       // the URL of the sharer
}

// fakeLogins puts a sudo and a su before the real ones, which only write down
// how they were started. At the end there must be nothing. su seems to work:
// after both have failed, a tailscaled without patch 99e starts file servers
// as this user, and they go on after its end.
func fakeLogins(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "started")
	for name, code := range map[string]string{"sudo": "1", "su": "0"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\nexit " + code + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() {
		if b, err := os.ReadFile(log); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("tailscaled has started these, %v:\n%s", err, b)
		}
	})
}

func newShareTest(t *testing.T) *shareTest {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("NOT CHECKED: as root nothing is shared")
	}
	fakeLogins(t) // its check comes after the daemons have ended
	s := &shareTest{t: t, dir: t.TempDir()}
	var url string
	s.ctl, url = control(t)
	s.ctl.AllNodesSameUser, s.ctl.AllOnline = true, true
	s.root = tempRoot(t)
	s.l = start(t, s.root)
	s.c = connect(t, s.root)
	for n, a := range []*protocol.Account{&s.sharer, &s.reader} {
		*a = s.c.add([]string{"sharer", "reader"}[n], url)
		s.c.start(a.ID)
		s.c.must(protocol.MethodAccountLogin, protocol.LoginParams{ID: a.ID, AuthKey: "any"}, nil)
	}
	for _, a := range []*protocol.Account{&s.sharer, &s.reader} {
		*a = s.c.until("it knows the other one", a.ID, func(a protocol.Account) bool { return up(a) && len(a.Peers) == 1 })
	}
	s.write("docs/a.txt", "text")
	return s
}

func (s *shareTest) write(name, text string) string {
	s.t.Helper()
	path := filepath.Join(s.dir, filepath.FromSlash(name))
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte(text), 0o600)
	}
	if err != nil {
		s.t.Fatal(err)
	}
	return path
}

// allow gives both devices the attributes of Taildrive.
func (s *shareTest) allow(attributes ...nodecap.Cap) {
	s.t.Helper()
	for _, n := range s.ctl.AllNodes() {
		all := tailcfg.NodeCapMap{nodecap.TaildriveAccess: nil}
		for _, a := range attributes {
			all[a] = nil
		}
		s.ctl.SetNodeCapMap(n.Key, all)
	}
}

// grant lets every device do this with every device.
func (s *shareTest) grant(shares, access string) {
	s.ctl.SetGlobalAppCaps(tailcfg.PeerCapMap{
		peercap.Taildrive:       {tailcfg.RawMessage(fmt.Sprintf(`{"shares":[%q],"access":%q}`, shares, access))},
		peercap.TaildriveSharer: nil,
	})
}

func (s *shareTest) shares() (v protocol.DriveShares) {
	s.t.Helper()
	s.c.must(protocol.MethodDriveShares, protocol.AccountParams{ID: s.sharer.ID}, &v)
	return v
}

// untilShares is for what comes from the control server.
func (s *shareTest) untilShares(what string, ok func(protocol.DriveShares) bool) {
	s.t.Helper()
	var v protocol.DriveShares
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if v = s.shares(); ok(v) {
			return
		}
	}
	s.t.Fatalf("%s: never came, the shares are %+v", what, v)
}

func (s *shareTest) plan(c protocol.DriveShareChange) (p protocol.DriveSharePlan) {
	s.t.Helper()
	c.ID = s.sharer.ID
	s.c.must(protocol.MethodDriveSharePlan, c, &p)
	return p
}

// change is a yes to what the plan says.
func (s *shareTest) change(c protocol.DriveShareChange) {
	s.t.Helper()
	c.ID = s.sharer.ID
	p := protocol.DriveShareApplyParams{Change: c}
	if c.Action != protocol.DriveShareTurnOff && c.Action != protocol.DriveShareRemove {
		p.Token = s.plan(c).Token
	}
	s.c.must(protocol.MethodDriveShareApply, p, nil)
}

func (s *shareTest) add(name, folder string) {
	s.t.Helper()
	s.change(protocol.DriveShareChange{Action: protocol.DriveShareAdd, Name: name, Folder: filepath.Join(s.dir, folder)})
}

func (s *shareTest) state(name string) string {
	s.t.Helper()
	for _, share := range s.shares().Shares {
		if share.Name == name {
			return share.State
		}
	}
	return "none"
}

func (s *shareTest) wantState(name, want string) {
	s.t.Helper()
	if got := s.state(name); got != want {
		s.t.Errorf("%s is %s, want %s: %+v", name, got, want, s.shares())
	}
}

// wantStandIn waits until tailscaled has these shares, and the same empty
// folder of ours for each of them. Without patch 99e a tailscaled would serve
// what it has.
func (s *shareTest) wantStandIn(what string, names ...string) {
	s.t.Helper()
	standIn := filepath.Join(s.l.s.cfg.Root, "accounts", s.sharer.ID, "drive-empty")
	lc := localClient(s.t, s.l, s.sharer.ID)
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		prefs, err := lc.GetPrefs(s.t.Context())
		if err != nil {
			s.t.Fatal(err)
		}
		var got []string
		ours := true
		for _, share := range prefs.DriveShares {
			got = append(got, share.Name)
			ours = ours && share.Path == standIn
		}
		if ours && slices.Equal(got, names) {
			break
		}
		if time.Now().After(end) {
			s.t.Fatalf("%s: tailscaled has %v of %q, want only %s", what, prefs.DriveShares, got, standIn)
		}
	}
	if entries, err := os.ReadDir(standIn); len(entries) != 0 || err != nil {
		s.t.Errorf("%s: the stand-in has %v, %v", what, entries, err)
	}
}

// bufferedConn may have read ahead.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c bufferedConn) Read(b []byte) (int, error) { return c.r.Read(b) }

// openReader connects to the Taildrive of the reader's tailscaled, and to
// nothing else: the client of Tailscale could connect by itself.
func (s *shareTest) openReader() {
	s.t.Helper()
	lc := localClient(s.t, s.l, s.reader.ID)
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := lc.Dial(ctx, "", "")
		if err != nil {
			return nil, err
		}
		r := bufio.NewReader(c)
		_, err = io.WriteString(c, "POST /localapi/v0/dial HTTP/1.1\r\nHost: local-tailscaled.sock\r\n"+
			"Upgrade: ts-dial\r\nConnection: upgrade\r\nDial-Host: 100.100.100.100\r\nDial-Port: 8080\r\nDial-Network: tcp\r\n\r\n")
		var res *http.Response
		if err == nil {
			res, err = http.ReadResponse(r, nil)
		}
		if err == nil && res.StatusCode != http.StatusSwitchingProtocols {
			err = fmt.Errorf("tailscaled did not connect: %s", res.Status)
		}
		if err != nil {
			c.Close()
			return nil, err
		}
		return bufferedConn{c, r}, nil
	}}
	s.t.Cleanup(tr.CloseIdleConnections)
	s.http = &http.Client{Transport: tr, Timeout: 30 * time.Second}
	st, err := lc.Status(context.Background())
	if err != nil {
		s.t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var list protocol.DriveList
		s.c.must(protocol.MethodDriveList, protocol.DriveListParams{ID: s.reader.ID}, &list)
		if len(list.Entries) == 1 {
			s.base = "http://100.100.100.100:8080/" + url.PathEscape(st.CurrentTailnet.Name) + "/" + url.PathEscape(list.Entries[0].Name)
			return
		}
		if time.Now().After(end) {
			s.t.Fatalf("the reader sees %+v", list)
		}
	}
}

func (s *shareTest) ask(method, path, body string) (code int, text string) {
	s.t.Helper()
	req, err := http.NewRequest(method, s.base+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	res, err := s.http.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, err.Error()
	}
	return res.StatusCode, string(b)
}

func (s *shareTest) wantText(path, want string) {
	s.t.Helper()
	if code, text := s.ask("GET", path, ""); code != http.StatusOK || text != want {
		s.t.Errorf("%s: %d %.200q, want %q", path, code, text, want)
	}
}

func (s *shareTest) wantNothing(what, path string) {
	s.t.Helper()
	if code, text := s.ask("GET", path, ""); code == http.StatusOK || code == 0 {
		s.t.Errorf("%s: %s: %d %.200q", what, path, code, text)
	}
}

func (s *shareTest) socket() string {
	s.t.Helper()
	path, err := ipc.Path(s.l.s.cfg.Root, "drive-"+s.sharer.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return path
}

// direct asks the layer's server without tailscaled.
func (s *shareTest) direct(path string) (int, error) {
	s.t.Helper()
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return ipc.Dial(ctx, s.socket())
	}}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr, Timeout: 10 * time.Second}).Get("http://layer" + path)
	if err != nil {
		return 0, err
	}
	return res.StatusCode, res.Body.Close()
}

func TestDriveShareNeedsTheNetwork(t *testing.T) {
	s := newShareTest(t)
	add := protocol.DriveShareChange{ID: s.sharer.ID, Action: protocol.DriveShareAdd, Name: "docs", Folder: filepath.Join(s.dir, "docs")}
	if v := s.shares(); !v.Known || v.On || len(v.Shares) != 0 || v.Problem != protocol.DriveShareNotAllowed || v.Reason == "" {
		t.Errorf("without drive:share: %+v", v)
	}
	s.c.wantCode(protocol.CodeDriveBlocked, protocol.MethodDriveSharePlan, add)
	s.c.wantCode(protocol.CodeDriveBlocked, protocol.MethodDriveShareApply, protocol.DriveShareApplyParams{Change: add})

	s.allow(nodecap.TaildriveShare)
	s.untilShares("it may share", func(v protocol.DriveShares) bool { return v.Problem == "" })
	s.change(add)
	s.wantState("docs", protocol.DriveShareServed)
	s.c.until("it is in the snapshot", s.sharer.ID, func(a protocol.Account) bool { return a.Sharing.On && a.Sharing.Served == 1 })

	// The network takes it back, and then gives it again.
	s.allow()
	s.untilShares("it may not share", func(v protocol.DriveShares) bool { return v.Problem == protocol.DriveShareNotAllowed })
	if v := s.shares(); !v.On || len(v.Shares) != 1 {
		t.Errorf("%+v", v)
	}
	s.allow(nodecap.TaildriveShare)
	s.untilShares("it may share again", func(v protocol.DriveShares) bool { return v.Problem == "" })

	s.c.must(protocol.MethodAccountSet, protocol.SetParams{ID: s.sharer.ID, Connected: new(false)}, nil)
	s.c.until("nothing is served without a connection", s.sharer.ID, func(a protocol.Account) bool {
		return a.Sharing.On && a.Sharing.Served == 0 && a.Sharing.Problem == protocol.DriveNotConnected
	})
	s.c.must(protocol.MethodAccountSet, protocol.SetParams{ID: s.sharer.ID, Connected: new(true)}, nil)
	s.c.until("it is served again", s.sharer.ID, func(a protocol.Account) bool { return a.Sharing.Served == 1 && a.Sharing.Problem == "" })

	if code, err := s.direct("/"); code != http.StatusForbidden || err != nil {
		t.Errorf("before the stop: %d, %v", code, err)
	}
	s.c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: s.sharer.ID}, nil)
	if v := s.shares(); !v.On || v.Known || v.Problem != protocol.DriveNotConnected || len(v.Shares) != 0 {
		t.Errorf("a stopped account: %+v", v)
	}
	if code, err := s.direct("/"); err == nil {
		t.Errorf("a stopped account still serves: %d", code)
	}
	s.c.must(protocol.MethodDriveShareApply, protocol.DriveShareApplyParams{
		Change: protocol.DriveShareChange{ID: s.sharer.ID, Action: protocol.DriveShareTurnOff},
	}, nil)
	if v := s.shares(); v.On {
		t.Errorf("it cannot be turned off without its tailscaled: %+v", v)
	}
}

func TestDriveShare(t *testing.T) {
	s := newShareTest(t)
	s.allow(nodecap.TaildriveShare)
	s.grant("*", "rw")
	s.untilShares("it may share", func(v protocol.DriveShares) bool { return v.Problem == "" })
	s.openReader()
	docs := filepath.Join(s.dir, "docs")
	linked := os.Symlink(s.l.s.cfg.Root, filepath.Join(docs, "ours")) == nil
	if !linked {
		t.Log("NOT CHECKED: a link to the data folder")
	}

	// Nothing happens without a yes to exactly this.
	add := protocol.DriveShareChange{ID: s.sharer.ID, Action: protocol.DriveShareAdd, Name: " My Docs ", Folder: docs}
	p := s.plan(add)
	if p.Name != "my docs" || len(p.Opens) != 1 || p.Opens[0].Path != docs || p.Token == "" {
		t.Fatalf("the plan is %+v", p)
	}
	if a := p.Opens[0].Access; a == nil || a.Problem != "" || a.Write != 1 || a.Read != 0 || len(a.Devices) != 1 || !a.Devices[0].Write || a.Devices[0].Name == "" {
		t.Errorf("who may use it is %+v", a)
	}
	other := add
	other.Folder = s.dir
	for _, p := range []protocol.DriveShareApplyParams{{Change: add}, {Change: add, Token: "x"}, {Change: other, Token: p.Token}} {
		s.c.wantCode(protocol.CodeDriveChanged, protocol.MethodDriveShareApply, p)
	}
	s.wantState("my docs", "none")
	s.c.must(protocol.MethodDriveShareApply, protocol.DriveShareApplyParams{Change: add, Token: p.Token}, nil)
	s.wantState("my docs", protocol.DriveShareServed)
	s.c.wantCode(protocol.CodeDriveChanged, protocol.MethodDriveShareApply, protocol.DriveShareApplyParams{
		Change: protocol.DriveShareChange{ID: s.sharer.ID, Action: protocol.DriveShareOn}, Token: p.Token,
	})
	for _, bad := range []struct{ code, name, folder string }{
		{protocol.CodeDriveName, "my DOCS", docs}, {protocol.CodeDriveName, "a/b", docs}, {protocol.CodeDriveName, "", docs},
		{protocol.CodeDriveFolder, "x", "docs"}, {protocol.CodeDriveFolder, "x", filepath.Join(docs, "a.txt")},
		{protocol.CodeDriveFolder, "x", filepath.Join(docs, "none")}, {protocol.CodeDriveFolder, "x", s.l.s.cfg.Root},
		{protocol.CodeDriveFolder, "x", filepath.Join(s.l.s.cfg.Root, "accounts")},
	} {
		add.Name, add.Folder = bad.name, bad.folder
		s.c.wantCode(bad.code, protocol.MethodDriveSharePlan, add)
	}

	// The other device reads, and may write.
	s.wantText("/my%20docs/a.txt", "text")
	if code, text := s.ask("PUT", "/my%20docs/new.txt", "from the reader"); code != http.StatusCreated {
		t.Errorf("PUT: %d %s", code, text)
	}
	if b, err := os.ReadFile(filepath.Join(docs, "new.txt")); string(b) != "from the reader" {
		t.Errorf("the new file has %q, %v", b, err)
	}
	if linked {
		s.wantNothing("our own data", "/my%20docs/ours/accounts.json")
		if code, text := s.ask("PUT", "/my%20docs/ours/new", "x"); code < 400 {
			t.Errorf("PUT into our own data: %d %s", code, text)
		}
	}

	// The rules of the network decide, at once and for each share.
	s.grant("*", "ro")
	s.untilShares("only reading is allowed", func(v protocol.DriveShares) bool { return v.Shares[0].Access.Read == 1 })
	s.wantText("/my%20docs/a.txt", "text")
	if code, text := s.ask("PUT", "/my%20docs/a.txt", "x"); code != http.StatusForbidden {
		t.Errorf("PUT with only reading: %d %s", code, text)
	}
	s.grant("papers", "rw")
	s.untilShares("nobody may use it", func(v protocol.DriveShares) bool {
		return v.Shares[0].Access.Read+v.Shares[0].Access.Write == 0 && v.Shares[0].Access.Problem == ""
	})
	s.wantNothing("another share is allowed", "/my%20docs/a.txt")

	// A new name is another share for the rules, so it asks.
	rename := protocol.DriveShareChange{ID: s.sharer.ID, Action: protocol.DriveShareRename, Name: "my docs", NewName: "Papers"}
	if p := s.plan(rename); p.Name != "papers" || len(p.Opens) != 1 || p.Opens[0].Access.Write != 1 {
		t.Errorf("the plan to rename is %+v", p)
	}
	s.c.wantCode(protocol.CodeDriveChanged, protocol.MethodDriveShareApply, protocol.DriveShareApplyParams{Change: rename})
	s.change(rename)
	s.wantText("/papers/a.txt", "text")
	s.wantNothing("the old name", "/my%20docs/a.txt")
	s.grant("*", "rw")
	s.untilShares("all is allowed", func(v protocol.DriveShares) bool { return v.Shares[0].Access.Write == 1 })

	// Another program adds a folder, and changes one that was agreed to.
	lc := localClient(t, s.l, s.sharer.ID)
	s.write("private/a.txt", "private")
	private := filepath.Join(s.dir, "private")
	s.wantStandIn("what was agreed to", "papers")
	if err := lc.DriveShareSet(t.Context(), &drive.Share{Name: "private", Path: private}); err != nil {
		t.Fatal(err)
	}
	s.wantState("private", protocol.DriveShareNew)
	s.wantNothing("a folder that another program added", "/private/a.txt")
	s.wantStandIn("another program added one", "papers", "private")
	s.wantState("private", protocol.DriveShareNew)
	s.wantNothing("a folder that another program added", "/private/a.txt")
	s.wantText("/papers/a.txt", "text")
	// Also if it changes it back: each real path needs a new yes.
	for _, folder := range []string{private, docs} {
		if err := lc.DriveShareSet(t.Context(), &drive.Share{Name: "papers", Path: folder}); err != nil {
			t.Fatal(err)
		}
		s.c.until("the changed one is not served", s.sharer.ID, func(a protocol.Account) bool { return a.Sharing.Served == 0 })
		s.wantStandIn("another program has changed one", "papers", "private")
		s.wantState("papers", protocol.DriveShareNew)
		s.wantNothing("the changed folder", "/papers/a.txt")
	}
	on := protocol.DriveShareChange{Action: protocol.DriveShareOn}
	if p := s.plan(on); len(p.Opens) != 2 || p.Opens[0].Path != docs || p.Opens[1].Path != private {
		t.Errorf("what is new is %+v", p.Opens)
	}
	s.change(on)
	s.wantText("/papers/a.txt", "text")
	s.wantText("/private/a.txt", "private")
	s.wantStandIn("after the yes", "papers", "private")

	// Its folder is gone, and comes back.
	if err := os.Rename(private, private+"2"); err != nil {
		t.Fatal(err)
	}
	s.wantState("private", protocol.DriveShareGone)
	s.wantNothing("a folder that is gone", "/private/a.txt")
	if err := os.Rename(private+"2", private); err != nil {
		t.Fatal(err)
	}
	s.wantText("/private/a.txt", "private")

	// Removing one ends also what is just being read, and keeps the folder.
	big := filepath.Join(private, "big")
	const size = 1 << 30 // more than all buffers between the two
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, size); err != nil {
		t.Fatal(err)
	}
	res, err := s.http.Get(s.base + "/private/big")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(io.Discard, res.Body, 1<<20); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("%s, %v", res.Status, err)
	}
	s.change(protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "private"})
	if n, err := io.Copy(io.Discard, res.Body); err == nil {
		t.Errorf("after the share was removed, %d more bytes came, to the end", n)
	}
	res.Body.Close()
	s.wantState("private", "none")
	s.wantNothing("a removed share", "/private/a.txt")
	if b, err := os.ReadFile(filepath.Join(private, "a.txt")); string(b) != "private" {
		t.Errorf("its folder has changed: %q, %v", b, err)
	}
	s.wantText("/papers/a.txt", "text")

	// Off is off, also for a new layer and after a restart of the account.
	s.change(protocol.DriveShareChange{Action: protocol.DriveShareTurnOff})
	s.wantNothing("it is off", "/papers/a.txt")
	if code, err := s.direct("/"); err == nil {
		t.Errorf("it is off, but the server answers: %d", code)
	}
	s.wantState("papers", protocol.DriveShareOff)
	s.restartLayer()
	s.c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: s.sharer.ID}, nil)
	s.c.must(protocol.MethodAccountStart, protocol.AccountParams{ID: s.sharer.ID}, nil)
	s.sharer = s.c.until("it is connected", s.sharer.ID, up)
	s.untilShares("it can share", func(v protocol.DriveShares) bool { return v.Problem == "" })
	if v := s.shares(); v.On || len(v.Shares) != 1 || v.Shares[0].State != protocol.DriveShareOff {
		t.Errorf("after off and a restart: %+v", v)
	}
	s.wantNothing("it is still off", "/papers/a.txt")
	if p := s.plan(on); len(p.Opens) != 1 || p.Opens[0].Name != "papers" {
		t.Errorf("turning it on opens %+v", p.Opens)
	}
	s.change(on)
	s.wantText("/papers/a.txt", "text")
}

// restartLayer leaves the daemons as they are.
func (s *shareTest) restartLayer() {
	s.t.Helper()
	s.l.close(s.t)
	s.l = start(s.t, s.root)
	s.c = connect(s.t, s.root)
	for _, a := range []*protocol.Account{&s.sharer, &s.reader} {
		pid := a.PID
		*a = s.c.until("the layer has found it", a.ID, up)
		if a.PID != pid {
			s.t.Fatalf("%s has process %d, and had %d", a.Name, a.PID, pid)
		}
	}
}

func TestDriveShareRestarts(t *testing.T) {
	s := newShareTest(t)
	s.allow(nodecap.TaildriveShare)
	s.grant("*", "rw")
	s.untilShares("it may share", func(v protocol.DriveShares) bool { return v.Problem == "" })
	s.openReader()
	s.add("docs", "docs")
	s.wantText("/docs/a.txt", "text")

	// Only this user gets to the server, and only tailscaled knows the token.
	if runtime.GOOS != "windows" {
		dir, socket := filepath.Dir(s.socket()), s.socket()
		for path, want := range map[string]os.FileMode{dir: 0o700, socket: 0o600} {
			if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
				t.Errorf("%s: %v, %v", path, fi, err)
			}
		}
	}
	for _, path := range []string{"", "/", "/docs/a.txt", "//docs/a.txt", "/" + strings.Repeat("0", 64) + "/docs/a.txt"} {
		if code, err := s.direct(path); code != http.StatusForbidden || err != nil {
			t.Errorf("%q without the token: %d, %v", path, code, err)
		}
	}

	// Without a layer there is nothing. Here the test takes its place, which
	// nobody but this user can, to see what tailscaled knows.
	s.l.close(t)
	s.wantNothing("there is no layer", "/docs/a.txt")
	ln, err := ipc.Listen(s.socket())
	if err != nil {
		t.Fatal(err)
	}
	paths := make(chan string, 1)
	fake := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case paths <- r.URL.Path:
		default:
		}
		w.WriteHeader(http.StatusTeapot)
	})}
	go fake.Serve(ln)
	if code, text := s.ask("GET", "/docs/a.txt", ""); code != http.StatusTeapot {
		t.Fatalf("%d %s", code, text)
	}
	fake.Close()
	known := <-paths
	token := strings.Split(strings.Trim(known, "/"), "/")[0]
	if len(token) != 64 {
		t.Fatalf("tailscaled asks for %q", known)
	}

	// A new layer serves with another token, for the same tailscaled.
	before := s.l
	s.l = start(t, s.root)
	raw := s.c.raw.String()
	s.c = connect(t, s.root)
	pid := s.sharer.PID
	s.sharer = s.c.until("it is served again", s.sharer.ID, func(a protocol.Account) bool { return up(a) && a.Sharing.Served == 1 })
	if s.sharer.PID != pid {
		t.Errorf("tailscaled has process %d, and had %d", s.sharer.PID, pid)
	}
	s.wantText("/docs/a.txt", "text")
	if code, err := s.direct(known); code != http.StatusForbidden || err != nil {
		t.Errorf("with the old token: %d, %v", code, err)
	}

	// A new tailscaled is told too, and one that has ended serves nothing.
	id, err := s.l.s.instances[s.sharer.ID].Daemon()
	if err != nil || id.PID != pid {
		t.Fatalf("%+v, %v", id, err)
	}
	args := ""
	if runtime.GOOS != "windows" {
		b, err := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(id.PID)).Output()
		if args = string(b); err != nil || !strings.Contains(args, s.sharer.ID) {
			t.Errorf("its arguments are %q, %v", args, err)
		}
	}
	if err := id.Stop(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	s.sharer = s.c.until("a new tailscaled shares", s.sharer.ID, func(a protocol.Account) bool {
		return up(a) && a.PID != pid && a.Sharing.Served == 1
	})
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		code, text := s.ask("GET", "/docs/a.txt", "")
		if code == http.StatusOK && text == "text" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("from the new tailscaled: %d %s", code, text)
		}
	}
	s.c.must(protocol.MethodAccountStop, protocol.AccountParams{ID: s.sharer.ID}, nil)
	if code, err := s.direct("/"); err == nil {
		t.Errorf("a stopped account still serves: %d", code)
	}

	// The old token was in use like each of them, and must be nowhere.
	places := map[string]string{
		"an answer": raw + s.c.raw.String(), "the layer's log": before.log.String() + s.l.log.String(),
		"the arguments": args, "the environment": strings.Join(os.Environ(), " "),
	}
	err = filepath.WalkDir(s.root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			places[path], err = readLayerFile(s.root, path)
		}
		return err
	})
	if err != nil || !slices.ContainsFunc(slices.Collect(maps.Keys(places)), func(p string) bool { return filepath.Base(p) == "tailscaled.log" }) {
		t.Errorf("the files of the layer: %v", err)
	}
	for where, text := range places {
		if strings.Contains(text, token) {
			t.Errorf("%s has the token", where)
		}
	}
}

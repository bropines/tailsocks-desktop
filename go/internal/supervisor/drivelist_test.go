package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
	"tailscale.com/drive/driveimpl"
	"tailscale.com/ipn"
	"tailscale.com/types/logger"
)

// onlyStandIn checks that tailscaled has these names and no real path.
func (f *fakeSharer) onlyStandIn(what string, names ...string) {
	f.t.Helper()
	var all []*drive.Share
	f.set(func() { all = f.shares })
	var got []string
	for _, s := range all {
		got = append(got, s.Name)
		if s.Path != f.i.standIn() {
			f.t.Errorf("%s: tailscaled has %s for %q", what, s.Path, s.Name)
		}
	}
	if strings.Join(got, "|") != strings.Join(names, "|") {
		f.t.Errorf("%s: tailscaled has %q, want %q", what, got, names)
	}
}

func (f *fakeSharer) folders(what string) (found map[string]string) {
	f.t.Helper()
	found = map[string]string{}
	for _, s := range f.i.DriveShares(f.t.Context(), false).Shares {
		found[s.Name] = s.State + " " + s.Path
	}
	return found
}

func TestShareOnlyTheStandInIsInTailscaled(t *testing.T) {
	f := newFakeSharer(t)
	for _, name := range []string{"docs", "papers"} {
		if err := f.apply(f.add(name)); err != nil {
			t.Fatal(err)
		}
	}
	f.onlyStandIn("after two shares", "docs", "papers")
	f.want("two shares", "", "docs", "papers")
	path := f.i.standIn()
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o500 {
		t.Errorf("the stand-in: %v, %v", fi, err)
	}
	if l, err := f.i.share.keep.Look(path); !l.Ours || err != nil {
		t.Errorf("the stand-in is not in our data folder: %+v, %v", l, err)
	}

	rename := protocol.DriveShareChange{Action: protocol.DriveShareRename, Name: "papers", NewName: "more"}
	if err := f.apply(rename); err != nil {
		t.Fatal(err)
	}
	f.onlyStandIn("after the rename", "docs", "more")
	if got := f.folders(""); got["more"] != "served "+f.docs || got["docs"] != "served "+f.docs {
		t.Errorf("after the rename: %q", got)
	}
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "More"}}
	if err := f.i.DriveShareApply(t.Context(), remove); err != nil {
		t.Error(err)
	}
	f.onlyStandIn("after the removal", "docs")
	f.want("after the removal", "", "docs")
	if s, err := f.i.readSharing(); err != nil || len(s.Agreed) != 1 || len(s.Folders) != 1 || s.Folders["docs"] != f.docs {
		t.Errorf("the file is %+v, %v", s, err)
	}

	// The data folder was somewhere else before. The real path stays known.
	old := filepath.VolumeName(f.docs) + string(filepath.Separator) + "old" // without its drive it is no full path on Windows
	f.set(func() { f.shares[0].Path = filepath.Join(old, "accounts", f.i.acc.ID, standInName) })
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Error(err)
	}
	f.onlyStandIn("after the data folder has moved", "docs")
	f.want("after the data folder has moved", "", "docs")

	// Nothing may ever be in it.
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(path, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.i.syncShares(t.Context()); err == nil || !strings.Contains(err.Error(), "must be empty") {
		t.Errorf("there is a file in it: %v", err)
	}
	f.want("there is a file in it", protocol.DriveShareFailed)
	os.Chmod(path, 0o700)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := f.i.syncShares(t.Context()); err != nil {
		t.Error(err)
	}
	f.want("it is empty again", "", "docs")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.docs, path); err != nil {
		t.Skip("NOT CHECKED: no links:", err)
	}
	if err := f.i.syncShares(t.Context()); err == nil {
		t.Error("it is a link")
	}
	f.want("it is a link", protocol.DriveShareFailed)
}

// Another program, or the first builds with this feature, wrote real paths.
func TestShareMovesRealPathsOutOfTailscaled(t *testing.T) {
	for what, change := range map[string]func(f *fakeSharer){
		"off":                 func(*fakeSharer) {},
		"without drive:share": func(f *fakeSharer) { f.status.Self.CapMap = nil },
		"disconnected":        func(f *fakeSharer) { f.status.BackendState = "Stopped" },
		"the file of the first builds": func(f *fakeSharer) {
			b, _ := json.Marshal(map[string]any{"node": "n1", "on": true, "agreed": []driveShare{{"docs", f.docs}}})
			if err := os.WriteFile(f.i.sharingFile(), b, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		f := newFakeSharer(t)
		was := f.status.Self.CapMap
		f.set(func() {
			change(f)
			f.shares = []*drive.Share{{Name: "docs", Path: f.docs, As: "me"}, {Name: "papers", Path: f.i.standIn()}}
		})
		f.set(func() { f.fail = "prefs" })
		if err := f.i.syncShares(t.Context()); err == nil {
			t.Errorf("%s: tailscaled does not answer, and there is no error", what)
		}
		f.set(func() { f.fail = "" })
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		f.onlyStandIn(what, "docs", "papers")
		if s, err := f.i.readSharing(); s.On || len(s.Agreed) != 0 || s.Folders["docs"] != f.docs || len(s.Folders) != 1 || err != nil {
			t.Errorf("%s: the file is %+v, %v", what, s, err)
		}
		f.set(func() { f.status.Self.CapMap, f.status.BackendState = was, "Running" })
		f.i.syncShares(t.Context())
		f.want(what, "")
		if got := f.folders(what); got["docs"] != "off "+f.docs || got["papers"] != "denied " {
			t.Errorf("%s: %q", what, got)
		}
		p := f.plan(protocol.DriveShareChange{Action: protocol.DriveShareOn})
		if len(p.Opens) != 1 || p.Opens[0].Path != f.docs {
			t.Errorf("%s: the question is about %+v", what, p.Opens)
		}
	}
}

// Also if the user has agreed to this folder with this name before.
func TestShareRealPathsNeedAYes(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	other := filepath.Dir(f.docs)
	for _, path := range []string{other, f.docs} {
		f.set(func() { f.shares = []*drive.Share{{Name: "docs", Path: path}} })
		if got := f.folders(""); got["docs"] != "new "+path {
			t.Errorf("before the sync: %q", got)
		}
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
		f.onlyStandIn(path, "docs")
		f.want(path, "")
		if got := f.folders(""); got["docs"] != "new "+path {
			t.Errorf("%q", got)
		}
	}
	if err := f.apply(protocol.DriveShareChange{Action: protocol.DriveShareOn}); err != nil {
		t.Error(err)
	}
	f.want("after the yes", "", "docs")

	// It cannot be moved. Then nothing is served, and it stays new.
	f.set(func() { f.shares = []*drive.Share{{Name: "docs", Path: f.docs}} })
	undo := f.readOnly(t)
	err := f.i.syncShares(t.Context())
	undo()
	if err == nil || !strings.Contains(err.Error(), "older version") {
		t.Errorf("the real path stays in tailscaled: %v", err)
	}
	f.want("it could not be saved", protocol.DriveShareFailed)
}

// Our tailscaled (patch 99e) serves nothing before it is told who has the
// files. That comes only after the real paths are out of its list.
func TestShareMovesRealPathsBeforeItServes(t *testing.T) {
	f := newFakeSharer(t)
	for _, name := range []string{"docs", "papers"} {
		if err := f.apply(f.add(name)); err != nil {
			t.Fatal(err)
		}
	}
	f.i.share.mu.Lock()
	f.i.closeShares()
	f.i.share.mu.Unlock()
	var changes []string
	f.set(func() {
		f.addr = "" // as after its start
		f.shares[0].Path = f.docs
		f.before = func(call string) {
			if !strings.HasPrefix(call, "GET ") {
				changes = append(changes, call)
			}
		}
		f.fail = "fileserver-address"
	})
	f.i.syncShares(t.Context())
	f.set(func() { f.fail = "" })
	if got := strings.Join(changes, ", "); got != "PATCH prefs, PUT drive/fileserver-address" {
		t.Errorf("the changes are %s", got)
	}
	f.onlyStandIn("before it is told", "docs", "papers")

	// If that fails, it is never told.
	changes = nil
	f.set(func() {
		f.shares[0].Path = f.docs
		f.before = func(call string) {
			if !strings.HasPrefix(call, "GET ") {
				changes = append(changes, call)
				f.set(func() { f.fail = "prefs" })
			}
		}
	})
	if err := f.i.syncShares(t.Context()); err == nil || !strings.Contains(err.Error(), "older version") {
		t.Errorf("the real path stays: %v", err)
	}
	f.set(func() { f.fail, f.before = "", nil })
	if got := strings.Join(changes, ", "); got != "PATCH prefs" || f.addr != "" {
		t.Errorf("the changes are %s, and it was told %q", got, f.addr)
	}
}

func TestShareTellsWhenAPathIsNew(t *testing.T) {
	f := newFakeSharer(t)
	kicked := func() bool {
		select {
		case <-f.i.share.kick:
			return true
		default:
			return false
		}
	}
	for path, want := range map[string]bool{f.i.standIn(): false, f.docs: true} {
		prefs := (&ipn.Prefs{DriveShares: []*drive.Share{{Name: "docs", Path: path}}}).View()
		f.i.shareNotify(ipn.Notify{Prefs: &prefs})
		if kicked() != want {
			t.Errorf("%s: want a sync: %v", path, want)
		}
	}
}

// This is upstream's tailscaled, as in older versions of TailSocks: it starts
// a file server for its whole list. sudo is a fake one, and the file server
// is in this test, but the rest is as it is there.
func TestShareGivesNothingToAnOlderTailscaled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there it never starts file servers")
	}
	f := newFakeSharer(t)
	for _, name := range []string{"docs", "papers"} {
		if err := f.apply(f.add(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.i.DriveShareApply(t.Context(), protocol.DriveShareApplyParams{
		Change: protocol.DriveShareChange{Action: protocol.DriveShareTurnOff},
	}); err != nil {
		t.Fatal(err)
	}
	f.set(func() {
		for _, s := range f.shares { // an old one would have set it
			s.As = "somebody"
		}
	})
	// Each of them ends before the next one starts.
	t.Run("the stand-in", func(t *testing.T) {
		old := f.startOlder(t, f.shares)
		for _, name := range []string{"docs", "papers"} {
			if code, body := old("GET", "/"+name+"/a.txt", ""); code != http.StatusNotFound {
				t.Errorf("%s: %d %s", name, code, body)
			}
			code, body := old("PROPFIND", "/"+name, "")
			if code != http.StatusMultiStatus || strings.Count(body, "<D:response>") != 1 {
				t.Errorf("the list of %s: %d %s", name, code, body)
			}
			if code, body := old("PUT", "/"+name+"/new.txt", "x"); code < http.StatusBadRequest {
				t.Errorf("writing to %s: %d %s", name, code, body)
			}
		}
		if entries, err := os.ReadDir(f.i.standIn()); len(entries) != 0 || err != nil {
			t.Errorf("the stand-in has %v, %v", entries, err)
		}
	})
	// This shows that the test shows something.
	t.Run("the real path", func(t *testing.T) {
		old := f.startOlder(t, []*drive.Share{{Name: "docs", Path: f.docs, As: "somebody"}})
		if code, body := old("GET", "/docs/a.txt", ""); code != http.StatusOK || body != "text" {
			t.Errorf("with the real path: %d %s", code, body)
		}
	})
}

// userServers is how many goroutines of upstream's file servers there are, also
// those that have not begun yet. Close does not wait for them, and each of them
// can still look for sudo and su after it. Patch 99e has the same.
func userServers() int {
	const made = "created by tailscale.com/drive/driveimpl.(*FileSystemForRemote).SetShares"
	for buf := make([]byte, 1<<20); ; buf = make([]byte, 2*len(buf)) {
		if n := runtime.Stack(buf, true); n < len(buf) {
			return strings.Count(string(buf[:n]), made)
		}
	}
}

// endUserServers returns when none of them can start anything. Otherwise it
// ends the whole process: after a failure or a panic, the cleanups would go on
// and bring back the real sudo and su.
func endUserServers() {
	for end := time.Now().Add(90 * time.Second); userServers() > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) { // upstream waits up to 30 seconds between two tries
			fmt.Fprintln(os.Stderr, "FAIL: upstream's file servers have not ended, so the real sudo and su could be started")
			os.Exit(1)
		}
	}
}

// guardLogins is before the fakes of a test. What comes too late for them
// still finds no real sudo or su, and fails the test.
func guardLogins(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "started")
	for name, code := range map[string]string{"sudo": "1", "su": "0"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\nexit " + code + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() { // this PATH is still there
		endUserServers()
		if b, err := os.ReadFile(log); !os.IsNotExist(err) {
			t.Errorf("after the test had ended, this was started, %v:\n%s", err, b)
		}
	})
}

// startOlder returns what another device would use.
func (f *fakeSharer) startOlder(t *testing.T, shares []*drive.Share) func(method, path, body string) (int, string) {
	t.Helper()
	guardLogins(t)
	dir := t.TempDir()
	args, addr := filepath.Join(dir, "args"), filepath.Join(dir, "addr")
	// With -h it only says that it works. Then it waits for the address of
	// the file server that upstream would have started, and stays as that
	// would. sleep takes its place, so it is the process that upstream ends.
	// Even if nobody does, it ends.
	sudo := "#!/bin/sh\ncase \"$*\" in *' -h') exit 0;; esac\n" +
		"printf '%s\\n' \"$@\" > '" + args + ".new'\nmv '" + args + ".new' '" + args + "'\n" +
		"n=0\nwhile [ ! -e '" + addr + "' ] && [ $n -lt 500 ]; do sleep 0.02; n=$((n+1)); done\n" +
		"cat '" + addr + "'\nexec sleep 60\n"
	// If su failed too, upstream would start this test itself as the server.
	for name, script := range map[string]string{"sudo": sudo, "su": "#!/bin/sh\nexit 0\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !drive.AllowShareAs() {
		t.Fatal("this is not upstream's rule, so this shows nothing")
	}
	fs := driveimpl.NewFileSystemForRemote(logger.Discard, nil)
	t.Cleanup(func() {
		fs.Close()
		endUserServers()
	})
	fs.SetShares(shares)
	if userServers() == 0 {
		t.Error("upstream's file servers cannot be seen, so nobody would wait for them")
	}

	waitFor := func(what string, ready func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ready(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never came: %s", what)
			}
		}
	}
	var started []string
	waitFor("sudo", func() bool {
		b, err := os.ReadFile(args)
		started = strings.Split(strings.TrimSpace(string(b)), "\n")
		return err == nil
	})
	if len(started) < 5 || strings.Join(started[:3], " ") != "-n -u somebody" || started[4] != "serve-taildrive" {
		t.Fatalf("sudo got %q", started)
	}
	// What upstream's serve-taildrive does with the rest.
	server, err := driveimpl.NewFileServer()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	paths := map[string]string{}
	for n := 5; n+1 < len(started); n += 2 {
		paths[started[n]] = started[n+1]
	}
	if len(paths) != len(shares) {
		t.Fatalf("it serves %q", paths)
	}
	server.SetShares(paths)
	go server.Serve()
	if err := os.WriteFile(addr+".new", []byte(server.Addr()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(addr+".new", addr); err != nil {
		t.Fatal(err)
	}

	ask := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Depth", "1")
		fs.ServeHTTPWithPerms(drive.Permissions{"*": drive.PermissionReadWrite}, w, r)
		return w.Code, w.Body.String()
	}
	waitFor("the file server", func() bool {
		code, _ := ask("PROPFIND", "/"+shares[0].Name, "")
		return code == http.StatusMultiStatus
	})
	return ask
}

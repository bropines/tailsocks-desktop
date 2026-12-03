//go:build !windows

package tunmac

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

func TestStart(t *testing.T) {
	s, m, _ := newSystem(t)
	if _, err := s.Start("../x", false, false); err == nil {
		t.Error("a bad owner was accepted")
	}
	p, err := s.Start("501", true, false)
	ok(t, err)
	if p.PID != 1 || p.Started == "" || p.Boot != "boot-1" {
		t.Errorf("process %+v", p)
	}
	c := m.launched[0]
	state := filepath.Join(s.dir, "users", "501", "state")
	if c.Path != exe || c.GID != BlockGID || c.Log != filepath.Join(s.dir, "tailscaled.log") ||
		!slices.Equal(c.Args, []string{"--tun=utun842", "--port=41642", "--statedir=" + state, "--socket=/var/run/tailsocks/tailscaled.sock"}) {
		t.Errorf("started %+v", c)
	}
	for _, v := range []string{"TS_LOCALAPI_OWNER=501", "TS_EXIT_GUARD=1", "TS_EXIT_GATE=" + AdminSocket, "TS_DISABLE_SSH_SERVER=1",
		"TS_NO_LOGS_NO_SUPPORT=true", "TS_LOGS_DIR=" + filepath.Join(s.dir, "users", "501", "logs"), "PATH=/usr/bin:/bin"} {
		if !slices.Contains(c.Env, v) {
			t.Errorf("env lacks %s: %q", v, c.Env)
		}
	}
	if slices.Contains(c.Env, "TS_DEBUG_FAKE=1") || slices.Contains(c.Env, "PORT=1") {
		t.Errorf("the service's own settings reach tailscaled: %q", c.Env)
	}
	if fi, err := os.Stat(state); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the state folder: %v, %v", fi, err)
	}
	// Without the kill switch it does not ask the service, and an
	// administrator has allowed SSH.
	_, err = s.Start("501", false, true)
	ok(t, err)
	if env := m.launched[1].Env; slices.Contains(env, "TS_EXIT_GUARD=1") || slices.Contains(env, "TS_EXIT_GATE="+AdminSocket) || slices.Contains(env, "TS_DISABLE_SSH_SERVER=1") {
		t.Errorf("env %q", env)
	}
	// Launch alone knows whether it has started anything.
	m.launchErr = errors.New("no")
	if _, err := s.Start("501", false, false); err == nil || tunservice.IsNotStarted(err) {
		t.Errorf("err = %v, but it may have run", err)
	}
	m.launchErr = tunservice.NotStarted(m.launchErr)
	if _, err := s.Start("501", false, false); !tunservice.IsNotStarted(err) {
		t.Errorf("err = %v, which does not say that it was not started", err)
	}
}

// tailscaled runs as root, so nobody else may be able to replace it.
func TestProgramOnlyRootCanReplace(t *testing.T) {
	dir := fs.ModeDir | 0o755
	for name, set := range map[string]func(m *mac){
		"the file is a user's":       func(m *mac) { m.owners[exe] = Owner{UID: 501, Mode: 0o755} },
		"the file is group-writable": func(m *mac) { m.owners[exe] = Owner{Mode: 0o775} },
		"the file is a folder":       func(m *mac) { m.owners[exe] = Owner{Mode: dir} },
		"the file is a link":         func(m *mac) { m.owners[exe] = Owner{Mode: fs.ModeSymlink | 0o755} },
		"its folder is a user's":     func(m *mac) { m.owners[ProgramDir] = Owner{UID: 501, Mode: dir} },
		"its folder is writable":     func(m *mac) { m.owners[ProgramDir] = Owner{Mode: fs.ModeDir | 0o757} },
		"a folder above is admin's":  func(m *mac) { m.owners["/Library"] = Owner{Mode: fs.ModeDir | 0o775} },
		"a folder above is a link":   func(m *mac) { m.owners["/Library/PrivilegedHelperTools"] = Owner{Mode: fs.ModeSymlink | 0o755} },
		"the root folder":            func(m *mac) { m.owners["/"] = Owner{UID: 501, Mode: dir} },
		"a link into /Applications": func(m *mac) {
			m.links[exe] = "/Applications/TailSocks.app/Contents/MacOS/tailscaled"
			m.owners["/Applications/TailSocks.app/Contents/MacOS/tailscaled"] = Owner{Mode: 0o755}
			m.owners["/Applications"] = Owner{Mode: fs.ModeDir | 0o775}
		},
	} {
		s, m, _ := newSystem(t)
		// A tailscaled that runs from there is not certainly ours either.
		m.procs = []macProcess{{PID: 8, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=utun842"}}}
		set(m)
		if _, err := s.Start("501", false, false); err == nil || !strings.Contains(err.Error(), "only root can replace") || !tunservice.IsNotStarted(err) {
			t.Errorf("%s: Start: %v", name, err)
		}
		if err := s.Cleanup(); err == nil {
			t.Errorf("%s: Cleanup ran the program", name)
		}
		if left, err := s.Leftovers(); err == nil {
			t.Errorf("%s: a program that others can replace counts as ours: %+v", name, left)
		}
		if found, err := s.Others(0); err != nil || len(found) != 1 {
			t.Errorf("%s: Others: %q, %v; want it as another client", name, found, err)
		}
		// Getting out of the block never depends on the program.
		ok(t, s.Unblock())
		if calls := m.took(); calls != "unload" {
			t.Errorf("%s: calls: %s", name, calls)
		}
	}
	// CONTROL: the folders as macOS has them, the sticky bit included, and a
	// link of root's to the program.
	s, m, _ := newSystem(t)
	m.owners["/Library/PrivilegedHelperTools"] = Owner{Mode: fs.ModeDir | fs.ModeSticky | 0o755}
	s.tailscaled = "/usr/local/bin/tailsocks-tailscaled"
	m.links[s.tailscaled] = exe
	_, err := s.Start("501", false, false)
	ok(t, err)
	if m.launched[0].Path != exe {
		t.Errorf("it runs %s, not the file that was checked", m.launched[0].Path)
	}
}

func TestOthers(t *testing.T) {
	ours := macProcess{PID: 8, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=utun842"}}
	brew := macProcess{PID: 9, Root: true, Name: "tailscaled", Path: "/opt/homebrew/bin/tailscaled", Args: []string{"tailscaled"}}
	app := macProcess{PID: 10, Root: true, Name: "io.tailscale.ipn", Path: "/Library/SystemExtensions/X/io.tailscale.ipn.macsys.network-extension"}
	leftover := []string{"tunservice.ErrLeftover"}
	for _, c := range []struct {
		name  string
		procs []macProcess
		want  []string
	}{
		{"nothing", nil, nil},
		{"the official app", []macProcess{app}, []string{"the official Tailscale app's network extension (PID 10)"}},
		{"the open source tailscaled", []macProcess{brew}, []string{"tailscaled (PID 9)"}},
		// Certainly our own program: not another client, the service waits.
		{"a tailscaled of ours that nobody knows", []macProcess{ours}, leftover},
		{"ours and the official app", []macProcess{ours, app}, []string{"tailscaled (PID 8)", "the official Tailscale app's network extension (PID 10)"}},
		{"ours without readable arguments", []macProcess{{PID: 8, Root: true, Name: "tailscaled"}}, []string{"tailscaled (PID 8)"}},
		{"a proxy account that root started", []macProcess{{PID: 8, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=userspace-networking"}}}, nil},
		{"a user's program with these names", []macProcess{{PID: 8, Name: "tailscaled"}, {PID: 9, Name: "IPNExtension"}}, nil},
		{"NetBird", []macProcess{{PID: 8, Root: true, Name: "netbird"}}, nil},
	} {
		s, m, _ := newSystem(t)
		m.procs = c.procs
		got, err := s.Others(7)
		if len(c.want) == 1 && c.want[0] == leftover[0] {
			if !errors.Is(err, tunservice.ErrLeftover) || got != nil {
				t.Errorf("%s: %q, %v; want ErrLeftover", c.name, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	// The one that the service started is not another client.
	s, m, _ := newSystem(t)
	p, err := s.Start("501", false, false)
	ok(t, err)
	if got, err := s.Others(p.PID); err != nil || got != nil {
		t.Errorf("our own: %q, %v", got, err)
	}
	if _, err := s.Others(0); !errors.Is(err, tunservice.ErrLeftover) {
		t.Errorf("our own, asked without its number: %v", err)
	}
	m.listErr = errors.New("no list")
	if _, err := s.Others(0); err == nil || errors.Is(err, tunservice.ErrLeftover) {
		t.Errorf("an unknown answer was taken for none: %v", err)
	}
}

// What Reset may end: only the very program that Start runs, with TUN.
func TestLeftovers(t *testing.T) {
	s, m, _ := newSystem(t)
	m.procs = []macProcess{
		{PID: 8, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=utun842"}},
		{PID: 9, Root: true, Name: "tailscaled", Path: "/opt/homebrew/bin/tailscaled", Args: []string{"tailscaled"}},
		{PID: 10, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=userspace-networking"}},
		{PID: 11, Root: true, Name: "tailscaled"}, // its path could not be read
		{PID: 12, Root: true, Name: "io.tailscale.ipn", Path: exe, Args: []string{exe}},
		{PID: 13, Name: "tailscaled", Path: exe, Args: []string{exe, "--tun=utun842"}}, // a user's: its path proves nothing
	}
	left, err := s.Leftovers()
	if err != nil || len(left) != 1 || left[0].PID != 8 || left[0].Started == "" || left[0].Boot != "boot-1" {
		t.Errorf("leftovers: %+v, %v; want process 8", left, err)
	}
	ok(t, s.Stop(left[0]))
	if left, err := s.Leftovers(); err != nil || len(left) != 0 {
		t.Errorf("after the stop: %+v, %v", left, err)
	}
	if calls := m.took(); calls != "stop 8" {
		t.Errorf("calls: %s", calls)
	}
	s, m, _ = newSystem(t)
	m.procs = []macProcess{{PID: 8, Root: true, Name: "tailscaled", Path: exe, Args: []string{exe}}}
	for name, set := range map[string]func(){
		"no list":       func() { m.listErr = errors.New("no") },
		"no start time": func() { m.listErr, m.identifyErr = nil, errors.New("no") },
		"no boot":       func() { m.identifyErr, m.bootErr = nil, errors.New("no") },
	} {
		m.listErr, m.identifyErr, m.bootErr = nil, nil, nil
		set()
		if left, err := s.Leftovers(); err == nil {
			t.Errorf("%s: an unknown answer was taken for %+v", name, left)
		}
	}
}

func TestBlocking(t *testing.T) {
	s, m, _ := newSystem(t)
	blocking := func() (on, lan bool) {
		t.Helper()
		on, lan, err := s.Blocking()
		ok(t, err)
		return on, lan
	}
	if on, _ := blocking(); on {
		t.Error("a Mac without our rules blocks")
	}
	ok(t, s.Block(false))
	if on, lan := blocking(); !on || lan {
		t.Errorf("blocking %v, with the LAN %v", on, lan)
	}
	ok(t, s.Block(true))
	if on, lan := blocking(); !on || !lan {
		t.Errorf("blocking %v, with the LAN %v", on, lan)
	}
	// Rules of another program before ours: not "on", and the error, which
	// tunservice puts into the status, names them. Block cannot repair it.
	m.change(func() { m.main = "pass out quick on en0 all\n" + appleMain })
	for name, f := range map[string]func() error{
		"Blocking": func() error {
			on, _, err := s.Blocking()
			if on {
				t.Error("rules of another program come first, and the block counts as on")
			}
			return err
		},
		"Block": func() error { return s.Block(true) },
	} {
		if err := f(); err == nil || !strings.Contains(err.Error(), "pass out quick on en0 all") {
			t.Errorf("%s does not name the rule that comes before ours: %v", name, err)
		}
	}
	if m.anchor == "" {
		t.Error("our rules were dropped")
	}
	// Another program replaced the main ruleset: our rules are there, but
	// the block is not on, and Block says why it cannot repair that.
	m.change(func() { m.main = "pass all\n" })
	if on, _ := blocking(); on {
		t.Error("rules that pf does not use count as a block")
	}
	if err := s.Block(true); err == nil || !strings.Contains(err.Error(), "main rules of pf") {
		t.Errorf("Block: %v", err)
	}
	m.change(func() { m.main = appleMain; m.fail = map[string]error{"-s info": errors.New("Permission denied")} })
	if _, _, err := s.Blocking(); err == nil {
		t.Error("an unknown state was taken for a known one")
	}
	m.change(func() { m.fail = nil })
	ok(t, s.Unblock())
	if on, _ := blocking(); on || m.enabled {
		t.Error("still blocking, or pf is still enabled though only we asked for it")
	}
	onlyOurs(t, m)
}

func TestCleanup(t *testing.T) {
	s, m, _ := newSystem(t)
	ok(t, s.Cleanup())
	c := m.ran[0]
	if c.Path != exe || c.GID != 0 || !slices.Equal(c.Args, []string{"--cleanup", "--tun=utun842", "--socket=/var/run/tailsocks/tailscaled.sock"}) ||
		slices.Contains(c.Env, "TS_DEBUG_FAKE=1") {
		t.Errorf("cleaned up with %+v", c)
	}
	m.cleanupOut, m.cleanupErr = "first\nit broke\n", errors.New("exit status 3")
	if err := s.Cleanup(); err == nil || !strings.Contains(err.Error(), "it broke") || strings.Contains(err.Error(), "first") {
		t.Errorf("Cleanup: %v", err)
	}
}

func TestAliveAndStop(t *testing.T) {
	s, m, _ := newSystem(t)
	p, err := s.Start("501", false, false)
	ok(t, err)
	m.took()
	if alive, err := s.Alive(p); !alive || err != nil {
		t.Errorf("it does not run: %v, %v", alive, err)
	}
	// After a restart of the computer the number is another process's.
	m.boot = "boot-2"
	if alive, err := s.Alive(p); alive || err != nil {
		t.Errorf("after a restart of the computer: %v, %v", alive, err)
	}
	ok(t, s.Stop(p))
	if calls := m.took(); calls != "" {
		t.Errorf("another process was stopped: %s", calls)
	}
	m.boot = "boot-1"
	ok(t, s.Stop(p))
	if calls := m.took(); calls != "stop 1" {
		t.Errorf("calls: %s", calls)
	}
	m.bootErr = errors.New("no")
	if _, err := s.Alive(p); err == nil {
		t.Error("an unknown answer was taken for a known one")
	}
}

func TestCheckUser(t *testing.T) {
	s, _, _ := newSystem(t)
	for _, id := range []string{"0", "501", "4294967294"} {
		ok(t, s.CheckUser(id))
	}
	for _, id := range []string{"", "-1", "0501", "+5", "ann", "../x", "4294967295", "4294967296"} {
		if s.CheckUser(id) == nil {
			t.Errorf("%q was accepted", id)
		}
	}
	if name, err := s.Account("501"); err != nil || name != "ann" {
		t.Errorf("%q, %v", name, err)
	}
	if name, err := s.Account("777"); err != nil || name != "" {
		t.Errorf("a UID without an account: %q, %v", name, err)
	}
}

// The shared service on the fake Mac, with the real rules for pf.
func TestWithTheService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, m, _ := newSystem(t)
		// tailscaled as the service's socket sees it: root, and the process
		// that the service started.
		tailscaled := func() tunservice.Peer {
			m.mu.Lock()
			defer m.mu.Unlock()
			return tunservice.Peer{ID: "0", Admin: true, PID: m.pid}
		}
		dir := t.TempDir()
		ann, root := tunservice.Peer{ID: "501"}, tunservice.Peer{ID: "0", Admin: true}
		// A member of the group "admin" without sudo is an ordinary user.
		admin := tunservice.Peer{ID: "502"}
		svc, err := tunservice.Open(dir, s, t.Logf)
		ok(t, err)
		want(t, m, "unload")
		if err := svc.Take(admin, "502"); !errors.Is(err, tunservice.ErrDenied) {
			t.Fatalf("an administrator without sudo chose the owner: %v", err)
		}
		ok(t, svc.Take(root, "501"))
		ok(t, svc.Settings(ann, ptr(true), nil))
		ok(t, svc.On(ann))
		want(t, m, "load, enable, launch 1")
		if st := svc.Status(); st.State != tunservice.StateRunning || st.Block != tunservice.BlockOn || st.OwnerNote != "" {
			t.Fatalf("status %+v", st)
		}
		if c := m.launched[0]; c.GID != BlockGID || !slices.Contains(c.Env, "TS_EXIT_GATE="+AdminSocket) || !slices.Contains(c.Env, "TS_LOCALAPI_OWNER=501") {
			t.Errorf("started %+v", c)
		}
		// Without an exit node there is nothing to protect: tailscaled's own
		// word takes the block away. Before it may use one, it is back.
		if err := svc.ExitNode(tunservice.Peer{ID: "0", Admin: true, PID: tailscaled().PID + 1}, false, false); err == nil {
			t.Fatal("another program of root spoke for tailscaled")
		}
		if err := svc.ExitNode(tunservice.Peer{ID: "501", PID: tailscaled().PID}, false, false); err == nil {
			t.Fatal("the owner spoke for tailscaled")
		}
		ok(t, svc.ExitNode(tailscaled(), false, false))
		want(t, m, "unload, release")
		ok(t, svc.ExitNode(tailscaled(), true, true))
		want(t, m, "load with the LAN, enable")
		ok(t, svc.ExitNode(tailscaled(), true, false))
		want(t, m, "load")
		// pf is disabled by another program: the service enables it again
		// and the status says that the block was gone.
		m.change(func() { m.enabled, m.tokens = false, nil })
		time.Sleep(6 * time.Second)
		want(t, m, "load, enable")
		if note := svc.Status().BlockNote; !strings.Contains(note, "put back") {
			t.Errorf("the status does not say that the block was gone: %q", note)
		}
		// Another program replaces the main ruleset. That is not ours to
		// repair: the status says so and does not call it a block.
		m.change(func() { m.main = "pass all\n" })
		time.Sleep(6 * time.Second)
		if st := svc.Status(); st.Block != tunservice.BlockUnknown || !strings.Contains(st.BlockNote+st.Warning, "main rules of pf") {
			t.Errorf("status %+v", st)
		}
		if m.main != "pass all\n" {
			t.Error("the other program's rules were changed")
		}
		// The reference comes back, as after "pfctl -f /etc/pf.conf".
		m.change(func() { m.main = appleMain })
		time.Sleep(2 * time.Second)
		m.took()
		if st := svc.Status(); st.Block != tunservice.BlockOn {
			t.Fatalf("the block did not come back: %+v", st)
		}
		// The service is stopped, as for an update: tailscaled is stopped,
		// the block stays, and nothing is cleaned up.
		ok(t, svc.Close())
		want(t, m, "stop 1")
		if on, _, _ := s.Blocking(); !on {
			t.Fatal("the block is gone")
		}
		// The next service starts it again. "off" is the way out.
		svc, err = tunservice.Open(dir, s, t.Logf)
		ok(t, err)
		defer svc.Close()
		want(t, m, "load, launch 2")
		ok(t, svc.Off(ann))
		want(t, m, "stop 2, run --cleanup, unload, release")
		if st := svc.Status(); st.State != tunservice.StateStopped || st.Block != tunservice.BlockOff || m.enabled || m.anchor != "" {
			t.Fatalf("status %+v", st)
		}
		onlyOurs(t, m)
	})
}

package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

var errStep = errors.New("the disk is full")

// atStep calls f with the name of each step of a restore.
func atStep(t *testing.T, f func(step string) error) {
	old := backupStep
	t.Cleanup(func() { backupStep = old })
	backupStep = f
}

func restoreConfig(t *testing.T, root string) *Config {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "accounts"), 0o700); err != nil {
		t.Fatal(err)
	}
	return &Config{Root: root, Logf: t.Logf, OnChange: func() {}, Downloads: func() (string, error) { return root, nil }}
}

func openStore(t *testing.T, root string) *account.Store {
	t.Helper()
	s, err := account.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func idle(int) error { return nil }

// found is what the next layer makes of an account.
type found struct {
	state   backup.State
	account account.Account // without the random names of its passwords
}

// nextLayer is the beginning of a layer after a crash. It also says if
// something was left that nobody needs.
func nextLayer(t *testing.T, root string) (out []found) {
	t.Helper()
	cfg, store := restoreConfig(t, root), openStore(t, root)
	list := store.List()
	exists := func(id string) bool {
		return slices.ContainsFunc(list, func(a account.Account) bool { return a.ID == id })
	}
	if err := cfg.FinishRestore(exists); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(cfg.restoringFile()); err == nil {
		t.Error("the note is still there")
	}
	folders, err := os.ReadDir(filepath.Join(root, "accounts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if !exists(f.Name()) {
			t.Errorf("the folder of no account is still there: %s", f.Name())
		}
	}
	for _, a := range list {
		i, err := New(cfg, a)
		if err != nil {
			t.Fatal(err)
		}
		state, err := i.savedLocked()
		if err != nil {
			t.Errorf("a password does not fit its options: %v", err)
		}
		i.drop.Close()
		if got := len(names(t, i)); got != min(1, len(a.Options.ProxyAuth)) {
			t.Errorf("%d proxy passwords are there", got)
		}
		a.Options.ProxyAuth, a.Options.ControlProxySecret = "", ""
		out = append(out, found{state, a})
	}
	return out
}

func login(name string) *protocol.ProxyAuth { return &protocol.ProxyAuth{User: name, Password: name} }

// before and after are such that any mix of them has less than both.
func restoreCase(t *testing.T) (root string, i *Instance, store *account.Store, after backup.State) {
	t.Helper()
	root = t.TempDir()
	cfg := restoreConfig(t, root)
	store = openStore(t, root)
	a, err := store.Prepare("Home", "http://lan:8080", idle)
	if err != nil {
		t.Fatal(err)
	}
	o := lanOptions(t)
	o.KillSwitch, o.LANReturn, o.ControlProxy = true, true, "socks5://old@lan:1"
	o.ByeDPIFlags, o.ByeDPIProgram = "-s1", "/usr/bin/own"
	a.Options, a.Settings = o, account.Settings{OpenSocks: true, DrivePort: 5, DriveAuth: "D"}
	if err := (&Instance{cfg: cfg, acc: a}).writePasswords(backup.State{}, backup.State{ProxyAuth: login("old"), ControlProxyPassword: "old"}, &a.Options); err != nil {
		t.Fatal(err)
	}
	if err := store.Insert(a); err != nil {
		t.Fatal(err)
	}
	if i, err = New(cfg, a); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(i.drop.Close)
	after = backup.StateOf(account.Account{Options: account.Options{KillSwitchDNS: true, ControlProxy: "http://new@lan:2"}, Settings: account.Settings{Strict: true, StopIfOpen: true}})
	after.ProxyAuth, after.ControlProxyPassword = login("new"), "new"
	return root, i, store, after
}

func restoreInto(i *Instance, store *account.Store, after backup.State) (warning, err error) {
	return i.Restore(func(backup.State) (backup.State, error) { return after, nil }, func(o account.Options, s account.Settings) error {
		return store.Restore(i.acc.ID, o, s)
	})
}

// A crash at any step leaves the account as it was or as it will be.
func TestRestoreIntoAfterACrash(t *testing.T) {
	root, i, store, after := restoreCase(t)
	old := nextLayer(t, copyOf(t, root))
	copies := map[string]string{}
	var steps []string
	atStep(t, func(step string) error {
		steps = append(steps, step)
		copies[step] = copyOf(t, root)
		return nil
	})
	if warning, err := restoreInto(i, store, after); warning != nil || err != nil {
		t.Fatalf("%v, %v", warning, err)
	}
	if want := []string{"proxy password", "control password", "record", "clean"}; !slices.Equal(steps, want) {
		t.Fatalf("the steps are %q, want %q", steps, want)
	}
	done := nextLayer(t, copyOf(t, root))
	if reflect.DeepEqual(old, done) || !reflect.DeepEqual(done[0].state.ProxyAuth, login("new")) || !done[0].state.Settings.Strict {
		t.Fatalf("CONTROL: nothing was restored: %+v", done)
	}
	for _, step := range steps {
		want := old
		if step == "clean" {
			want = done
		}
		if got := nextLayer(t, copies[step]); !reflect.DeepEqual(got, want) {
			t.Errorf("after a crash before %q:\n%+v, want\n%+v", step, got, want)
		}
	}
	// Its ID, name and ports, and what is in no backup, stay.
	was, is := old[0].account, done[0].account
	if is.ID != was.ID || is.Name != was.Name || is.ControlURL != was.ControlURL || is.Ports() != was.Ports() || is.Enabled ||
		is.Options.ByeDPIProgram != was.Options.ByeDPIProgram || is.Options.ByeDPIFlags != was.Options.ByeDPIFlags ||
		is.Settings.DrivePort != was.Settings.DrivePort || is.Settings.DriveAuth != was.Settings.DriveAuth {
		t.Errorf("it was %+v and is %+v", was, is)
	}
	if v := i.View(); v.Process != protocol.ProcessStopped || v.Options.KillSwitch || !v.Settings.Strict {
		t.Errorf("the view is %+v", v)
	}
}

// After an error the account is as it was, also in memory. Only the cleaning
// comes after the change, so that is a warning.
func TestRestoreIntoThatFails(t *testing.T) {
	for _, fails := range []string{"proxy password", "control password", "record", "clean", "accounts.json"} {
		atStep(t, func(string) error { return nil })
		root, i, store, after := restoreCase(t)
		old, view := nextLayer(t, copyOf(t, root)), i.View()
		atStep(t, func(step string) error {
			if step == fails {
				return errStep
			}
			return nil
		})
		warning, err := i.Restore(func(backup.State) (backup.State, error) { return after, nil }, func(o account.Options, s account.Settings) error {
			if fails == "accounts.json" {
				return errStep
			}
			return store.Restore(i.acc.ID, o, s)
		})
		if fails == "clean" {
			if !errors.Is(warning, errStep) || err != nil || i.View().Options.KillSwitch {
				t.Errorf("%s: %v, %v", fails, warning, err)
			}
			continue
		}
		if !errors.Is(err, errStep) || warning != nil || !reflect.DeepEqual(i.View(), view) {
			t.Errorf("%s: %v, %v, the view is %+v, want %+v", fails, warning, err, i.View(), view)
		}
		if got := nextLayer(t, root); !reflect.DeepEqual(got, old) {
			t.Errorf("%s: got %+v, want %+v", fails, got, old)
		}
	}
}

// A new account is there with everything, or nothing of it is.
func TestRestoreNewAfterACrashAndAnError(t *testing.T) {
	_, _, _, next := restoreCase(t)
	next.Settings.KillSwitch = true
	next.Prefs = &account.LoginPrefs{ShieldsUp: true}
	run := func(root string, failing error) (account.Account, error, error) {
		cfg, store := restoreConfig(t, root), openStore(t, root)
		a, err := store.Prepare("Restored", "", idle)
		if err != nil {
			t.Fatal(err)
		}
		exists := func(string) bool { return len(store.List()) > 0 }
		warning, err := cfg.RestoreNew(a, next, exists, func(a account.Account) error {
			return errors.Join(failing, store.Insert(a))
		})
		return a, warning, err
	}
	want := []string{"note", "folder", "proxy password", "control password", "record", "clean"}
	root := t.TempDir()
	copies := map[string]string{}
	var steps []string
	atStep(t, func(step string) error {
		steps = append(steps, step)
		copies[step] = copyOf(t, root)
		return nil
	})
	a, warning, err := run(root, nil)
	if warning != nil || err != nil || !slices.Equal(steps, want) {
		t.Fatalf("%v, %v, the steps are %q, want %q", warning, err, steps, want)
	}
	left, _ := os.ReadDir(filepath.Join(copies["record"], "accounts"))
	if len(left) != 1 {
		t.Error("CONTROL: a crash leaves nothing that has to be deleted")
	}
	for _, step := range steps {
		got := nextLayer(t, copies[step])
		if step != "clean" {
			if len(got) != 0 {
				t.Errorf("after a crash before %q there is %+v", step, got)
			}
			continue
		}
		if len(got) != 1 || got[0].account.Enabled || got[0].account.Ports() != a.Ports() || !got[0].account.Options.KillSwitch ||
			!reflect.DeepEqual(got[0].state, next) || got[0].account.LoginPrefs != *next.Prefs {
			t.Errorf("after a crash before %q there is %+v, want %+v", step, got, next)
		}
	}
	for _, fails := range want {
		atStep(t, func(step string) error {
			if step == fails {
				return errStep
			}
			return nil
		})
		root := t.TempDir()
		_, warning, err := run(root, nil)
		made := 0
		if fails == "clean" {
			made = 1
			warning, err = err, warning // only a warning
		}
		if !errors.Is(err, errStep) || warning != nil {
			t.Errorf("%s: %v, %v", fails, warning, err)
		}
		if fails != "clean" {
			if _, err := os.Stat(filepath.Join(root, "restoring.json")); err == nil {
				t.Errorf("%s: the note is still there", fails)
			}
			if left, _ := os.ReadDir(filepath.Join(root, "accounts")); len(left) != 0 {
				t.Errorf("%s: a folder is still there", fails)
			}
		}
		if got := nextLayer(t, root); len(got) != made {
			t.Errorf("%s: there is %+v", fails, got)
		}
	}
}

// Nothing is deleted if it is not known what, and no account that is there.
func TestFinishRestoreDeletesOnlyItsFolder(t *testing.T) {
	const id = "0123456789ab"
	for _, tt := range []struct {
		note         string
		exists, left bool
		fails        bool
	}{
		{`{"id":"0123456789ab"}`, false, false, false},
		{`{"id":"0123456789ab"}`, true, true, false},
		{`{"id":""}`, false, true, true},
		{`{"id":"../accounts"}`, false, true, true},
		{`{"id`, false, true, true},
	} {
		cfg := restoreConfig(t, t.TempDir())
		if err := os.Mkdir(cfg.Dir(id), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfg.restoringFile(), []byte(tt.note), 0o600); err != nil {
			t.Fatal(err)
		}
		err := cfg.FinishRestore(func(string) bool { return tt.exists })
		_, left := os.Stat(cfg.Dir(id))
		if (err != nil) != tt.fails || (left == nil) != tt.left {
			t.Errorf("%s, exists %v: %v, the folder: %v", tt.note, tt.exists, err, left)
		}
	}
}

// Nothing that may run is changed, and what is not known may run.
func TestRestoreNeedsAStoppedAccount(t *testing.T) {
	for _, process := range []string{protocol.ProcessStarting, protocol.ProcessRunning, protocol.ProcessWaiting, protocol.ProcessFailed} {
		_, i, store, after := restoreCase(t)
		i.setProcess(process, "")
		if _, err := restoreInto(i, store, after); !errors.Is(err, ErrState) {
			t.Errorf("%s: %v", process, err)
		}
	}
	_, i, store, after := restoreCase(t)
	if err := os.WriteFile(i.pidFile(), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreInto(i, store, after); !errors.Is(err, ErrState) {
		t.Errorf("it is not known whether it runs: %v", err)
	}
	if _, err := i.BeforeRestore(); !errors.Is(err, ErrState) {
		t.Errorf("it is not known whether it runs, before: %v", err)
	}
	if err := os.Remove(i.pidFile()); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreInto(i, store, after); err != nil {
		t.Errorf("CONTROL: %v", err)
	}
}

// The addresses were opened with another password, or without one if somebody
// has edited the file. A restored one must not open them with the next start.
func TestRestoredPasswordOpensNothingToTheLAN(t *testing.T) {
	_, i, store, after := restoreCase(t)
	opens := func() bool {
		env, told, err := i.lanEnv(i.options(), lanGrant{}) // as when the account starts by itself
		if err != nil {
			t.Fatal(err)
		}
		return len(env) > 0 || len(told.addrs) > 0
	}
	if !opens() {
		t.Fatal("CONTROL: the next start would not open anything")
	}
	same := after
	same.ProxyAuth = login("old")
	if _, err := restoreInto(i, store, same); err != nil || !opens() {
		t.Errorf("with the same password what the user has opened stays: %v", err)
	}
	if _, err := restoreInto(i, store, after); err != nil || opens() || i.options().LAN != "" || i.options().LANReturn {
		t.Errorf("with a password from the file: %v, %+v", err, i.options())
	}

	// One that had none.
	_, i, store, after = restoreCase(t)
	o := i.options()
	o.ProxyAuth = ""
	if err := store.SetOptions(i.acc.ID, o); err != nil {
		t.Fatal(err)
	}
	i.acc.Options = o
	if opens() {
		t.Error("CONTROL: it opens without a password")
	}
	if _, err := restoreInto(i, store, after); err != nil || opens() || i.options().ProxyAuth == "" {
		t.Errorf("the first password: %v, %+v", err, i.options())
	}
	if a := store.List()[0]; a.Options.LAN != "" || a.Options.LANReturn {
		t.Errorf("saved is %+v", a.Options)
	}
}

// The login gives them to tailscaled, and they are used once.
func TestLoginPrefs(t *testing.T) {
	i := testInstance(t)
	want := account.LoginPrefs{ShieldsUp: true, AcceptRoutes: true, ExitNodeLAN: true, TailnetDNSOff: true}
	p := ipn.NewPrefs()
	newProfile(p, "pc")
	if !hasLoginPrefs(p, account.LoginPrefs{}) || hasLoginPrefs(p, want) {
		t.Error("CONTROL: the defaults are taken for something else")
	}
	setLoginPrefs(p, want)
	if !p.ShieldsUp || !p.RouteAll || !p.ExitNodeAllowLANAccess || p.CorpDNS || !hasLoginPrefs(p, want) {
		t.Errorf("got %v", p.Pretty())
	}

	var recorded []string
	var fails error
	i.cfg.LoginPrefsUsed = func(id string) error { recorded = append(recorded, id); return fails }
	i.acc.LoginPrefs = want
	i.view.State = ipn.NeedsLogin.String()
	if i.loginPrefsUsed(); len(recorded) != 0 || i.loginPrefs() != want {
		t.Error("they are forgotten before the login")
	}
	i.view.State, fails = ipn.Running.String(), errStep
	if i.loginPrefsUsed(); len(recorded) != 1 || i.loginPrefs() != want {
		t.Error("they are forgotten although that could not be recorded")
	}
	fails = nil
	i.loginPrefsUsed()
	if i.loginPrefsUsed(); len(recorded) != 2 || i.loginPrefs() != (account.LoginPrefs{}) {
		t.Errorf("recorded %d times, %+v", len(recorded), i.loginPrefs())
	}
}

// Connecting before the first login would be a login without them. An account
// of Tailscale itself has no other check that refuses it.
func TestConnectingNeedsTheLoginPrefs(t *testing.T) {
	now := ipn.NewPrefs()
	profile, edits := "", 0
	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/profiles/current", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(ipn.LoginProfile{ID: ipn.ProfileID(profile)})
	})
	mux.HandleFunc("/localapi/v0/profiles/", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode([]ipn.LoginProfile{})
	})
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(ipnstate.Status{BackendState: ipn.NeedsLogin.String()})
	})
	mux.HandleFunc("/localapi/v0/prefs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			edits++
		}
		json.NewEncoder(w).Encode(now)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	i, err := New(restoreConfig(t, t.TempDir()), account.Account{ID: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	defer i.drop.Close()
	i.lc.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	i.view.Process = protocol.ProcessRunning
	on, want := true, account.LoginPrefs{ShieldsUp: true}
	connect := func(what string, ok bool) {
		t.Helper()
		before := edits
		err := i.Set(t.Context(), protocol.SetParams{Connected: &on})
		if ok != (err == nil) || !ok && !errors.Is(err, ErrState) || (edits > before) != ok {
			t.Errorf("%s: %v, %d changes", what, err, edits-before)
		}
	}
	connect("CONTROL: nothing waits", true)
	i.acc.LoginPrefs = want
	connect("before the login", false)
	setLoginPrefs(now, want)
	connect("during the login, which has set them", true)
	now, profile = ipn.NewPrefs(), "p1"
	connect("with a profile, whose settings are the user's", true)
}

// What tailscaled says before a login is only its default.
func TestSavedPrefs(t *testing.T) {
	i := testInstance(t)
	i.view.Process, i.view.Prefs = protocol.ProcessRunning, &protocol.Prefs{ShieldsUp: true}
	prefs := func() *account.LoginPrefs {
		a, err := i.Saved()
		if err != nil {
			t.Fatal(err)
		}
		return a.Prefs
	}
	for state, known := range map[string]bool{"": false, "NoState": false, "NeedsLogin": false, "new": false, "Running": true, "Stopped": true} {
		i.view.State = state
		if got := prefs(); (got != nil) != known || known && !got.ShieldsUp {
			t.Errorf("%q: %+v", state, got)
		}
	}
	i.view.Process = protocol.ProcessStopped
	if got := prefs(); got != nil {
		t.Errorf("stopped: %+v", got)
	}
	i.acc.LoginPrefs.AcceptRoutes = true
	if got := prefs(); got == nil || !got.AcceptRoutes {
		t.Errorf("before the first login of a restored account: %+v", got)
	}
	i.acc.Options.ProxyAuth = "MISSING"
	if _, err := i.Saved(); err == nil {
		t.Error("a password that cannot be read was left out")
	}
}

func copyOf(t *testing.T, root string) string {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	return to
}

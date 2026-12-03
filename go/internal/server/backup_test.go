package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

const backupPassword = "marker-of-the-backup"

// weakerKeys are what needs an answer.
func weakerKeys(a protocol.BackupAccount) (out []string) {
	for _, c := range a.Changes {
		if c.Weaker && c.Blocked == "" {
			out = append(out, c.Key)
		}
	}
	return out
}

func (c *conn) inspect(data []byte, targets ...string) protocol.BackupContents {
	c.t.Helper()
	var out protocol.BackupContents
	c.must(protocol.MethodBackupInspect, protocol.BackupInspectParams{Data: data, Password: backupPassword, Targets: targets}, &out)
	return out
}

// No account is started here.
func TestBackup(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a, work := c.add("Home", "http://headscale.lan:8080"), c.add("Work", "")
	yes, proxy, program := true, "socks5://marker-name:marker-control@proxy.lan:1080", filepath.Join(root, "marker-program.exe") // Windows takes no other name
	c.must(protocol.MethodAccountOptions, protocol.OptionsParams{ID: a.ID, KillSwitch: &yes}, nil)
	c.must(protocol.MethodAccountControl, protocol.ControlParams{ID: a.ID, Proxy: &proxy}, nil)
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, OpenSocks: &yes, Strict: &yes}, nil)
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: a.ID, Action: protocol.ProxyAuthSet, User: "marker-user", Password: "marker-proxy"}, nil)
	c.must(protocol.MethodDriveProxy, protocol.DriveProxyParams{ID: a.ID, On: &yes}, nil)
	var drive protocol.ProxyAuth
	c.must(protocol.MethodDriveProxyLogin, protocol.AccountParams{ID: a.ID}, &drive)
	if err := os.WriteFile(program, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	c.must(protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: a.ID, Program: &program}, nil)
	// What a login would have left, with keys.
	state := filepath.Join(root, "accounts", a.ID, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "tailscaled.state"), []byte(`{"_machinekey":"privkey:marker-machine"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var file protocol.BackupFile
	app := map[string]json.RawMessage{"theme": json.RawMessage(`"dark"`)}
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword, App: app}, &file)
	if file.Hash != backup.Hash(file.Data) || !slices.Equal(file.Unknown, []string{"Home", "Work"}) {
		t.Errorf("the hash is %s, unknown are %q", file.Hash, file.Unknown)
	}
	if strings.Contains(string(file.Data), "marker") {
		t.Error("something can be read without the password")
	}
	inside, err := backup.Open(file.Data, backupPassword, supervisor.CheckProxyAuth)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(inside)
	plain := string(b)
	for _, want := range []string{"marker-user", "marker-proxy", "marker-control", "marker-name"} {
		if !strings.Contains(plain, want) {
			t.Errorf("CONTROL: %s is not in the decrypted contents", want)
		}
	}
	for _, never := range []string{"marker-machine", "marker-program", "marker-of-the-backup", "privkey", drive.Password, a.ID, work.ID, strings.Split(a.SocksAddr, ":")[1], strconv.Itoa(a.HTTPPort)} {
		if strings.Contains(plain, never) {
			t.Errorf("%s is in the decrypted contents", never)
		}
	}

	// What cannot be used, and what is not accepted.
	c.wantCode(protocol.CodeBackupPassword, protocol.MethodBackupInspect, protocol.BackupInspectParams{Data: file.Data, Password: "marker-wrong"})
	c.wantCode(protocol.CodeBackupPassword, protocol.MethodBackupInspect, protocol.BackupInspectParams{Data: file.Data[:len(file.Data)-1], Password: backupPassword})
	c.wantCode(protocol.CodeBackupFile, protocol.MethodBackupInspect, protocol.BackupInspectParams{Data: []byte("{}"), Password: backupPassword})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodBackupCreate, protocol.BackupCreateParams{})
	c.wantCode(protocol.CodeBadRequest, protocol.MethodBackupCreate, protocol.BackupCreateParams{
		Password: backupPassword, App: map[string]json.RawMessage{"theme": json.RawMessage(`"tskey-auth-marker"`)},
	})

	// The same file on a computer without these accounts.
	otherRoot := tempRoot(t)
	other := startEnv(t, otherRoot, plainEnviron())
	d := connect(t, otherRoot)
	shown := d.inspect(file.Data)
	if shown.Hash != file.Hash || string(shown.App["theme"]) != `"dark"` || len(shown.Accounts) != 2 || len(d.snap.Accounts) != 0 {
		t.Fatalf("shown is %+v, there are %d accounts", shown, len(d.snap.Accounts))
	}
	home := shown.Accounts[0]
	keys := weakerKeys(home)
	if !slices.Equal(keys, []string{"control_proxy", "open_socks", "shields_up"}) {
		t.Fatalf("weaker are %q", keys)
	}
	restore := protocol.BackupRestoreParams{Data: file.Data, Password: backupPassword, Hash: shown.Hash, Plan: home.Plan, Allow: keys}
	for _, key := range keys {
		less := restore
		less.Allow = slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return k == key })
		if why := d.wantCode(protocol.CodeBadRequest, protocol.MethodBackupRestore, less); !strings.Contains(why, key) {
			t.Errorf("without the yes for %s: %s", key, why)
		}
	}
	// Another file with the same password, and another plan.
	var next protocol.BackupFile
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword, App: app}, &next)
	replaced := restore
	replaced.Data = next.Data
	if why := d.wantCode(protocol.CodeBackupChanged, protocol.MethodBackupRestore, replaced); !strings.Contains(why, "the backup file is another one") {
		t.Errorf("another file: %s", why)
	}
	replaced.Hash = next.Hash // as if it had been shown, but not this plan
	d.wantCode(protocol.CodeBackupChanged, protocol.MethodBackupRestore, replaced)
	replaced = restore
	replaced.Account = 2
	d.wantCode(protocol.CodeBadRequest, protocol.MethodBackupRestore, replaced)
	if list := openAccounts(t, otherRoot); len(list) != 0 {
		t.Fatalf("a refused restore has made %+v", list)
	}

	var done protocol.BackupRestored
	d.must(protocol.MethodBackupRestore, restore, &done)
	if done.Warning != "" || done.ID == a.ID {
		t.Errorf("done: %+v", done)
	}
	list := openAccounts(t, otherRoot)
	if len(list) != 1 {
		t.Fatalf("there are %+v", list)
	}
	r := list[0]
	if r.ID != done.ID || r.Name != "Home" || r.ControlURL != "http://headscale.lan:8080" || r.Enabled || !r.Options.KillSwitch ||
		!r.Settings.OpenSocks || !r.Settings.Strict || r.Options.ByeDPIProgram != "" || bool(r.Settings.DriveOn) || r.Settings.DrivePort != 0 ||
		r.Options.LAN != "" || r.LoginPrefs.ShieldsUp || slices.Contains([]int{r.SocksPort, r.HTTPPort}, 0) {
		t.Errorf("restored is %+v", r)
	}
	answers := d.raw.String()
	var login protocol.ProxyAuth
	d.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: r.ID, Action: protocol.ProxyAuthGet}, &login)
	if login != (protocol.ProxyAuth{User: "marker-user", Password: "marker-proxy"}) {
		t.Error("the proxies have another password")
	}
	v := d.until("the restored account", r.ID, func(protocol.Account) bool { return true })
	if v.Process != protocol.ProcessStopped || v.PID != 0 || !v.Options.ControlProxyPassword {
		t.Errorf("it is %+v", v)
	}
	if files, _ := filepath.Glob(filepath.Join(otherRoot, "accounts", "*", "process.json")); len(files) != 0 {
		t.Errorf("something was started: %q", files)
	}
	d.raw.Reset() // one answer had the password of the proxies, as it was asked for

	// Into the first account again: a no for the unknown answer is also kept.
	again := restore
	again.Allow, again.Keep = []string{"control_proxy", "open_socks"}, []string{"shields_up"}
	d.must(protocol.MethodBackupRestore, again, &done)
	if list := openAccounts(t, otherRoot); len(list) != 2 || !list[1].LoginPrefs.ShieldsUp || list[1].ID == list[0].ID ||
		list[1].SocksPort == list[0].SocksPort || list[1].HTTPPort == list[0].HTTPPort {
		t.Errorf("the second restore: %+v", list)
	}

	answers += c.raw.String() + d.raw.String()
	for what, text := range map[string]string{"the log": l.log.String(), "the other log": other.log.String(), "the answers": answers} {
		for _, secret := range []string{backupPassword, "marker-wrong", "marker-proxy", "marker-control", "marker-user", "tskey-auth-marker"} {
			if strings.Contains(text, secret) {
				t.Errorf("%s has %s", what, secret)
			}
		}
	}
	if !strings.Contains(answers, shown.Hash) || !strings.Contains(l.log.String(), "listening") {
		t.Error("CONTROL: the answers or the log were not looked at")
	}
}

func openAccounts(t *testing.T, root string) []account.Account {
	t.Helper()
	s, err := account.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return s.List()
}

// Neither the addresses of the local network nor the shared folders are in a
// backup, and a password from one opens nothing.
func TestBackupOpensNothingElse(t *testing.T) {
	root := tempRoot(t)
	l := startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a, source := c.add("Home", ""), c.add("Source", "")
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: a.ID, Action: protocol.ProxyAuthSet, User: "old", Password: "old"}, nil)
	c.must(protocol.MethodAccountProxyAuth, protocol.ProxyAuthParams{ID: source.ID, Action: protocol.ProxyAuthSet, User: "new", Password: "new"}, nil)
	l.close(t)

	// As if the user had opened both, with "open again by itself".
	store, err := account.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	list := store.List()
	for n := range list {
		o := list[n].Options
		o.LAN, o.LANReturn, o.LANThisComputer = "192.168.77.5 marker0", true, true
		if err := store.SetOptions(list[n].ID, o); err != nil {
			t.Fatal(err)
		}
	}
	shares := filepath.Join(root, "accounts", a.ID, "drive-shares.json")
	const shared = `{"node":"nMarker","on":true,"agreed":[{"name":"docs","path":"/marker/docs"}]}`
	for _, id := range []string{a.ID, source.ID} {
		if err := os.WriteFile(filepath.Join(root, "accounts", id, "drive-shares.json"), []byte(shared), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	startEnv(t, root, plainEnviron())
	c = connect(t, root)
	var file protocol.BackupFile
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword}, &file)
	inside, err := backup.Open(file.Data, backupPassword, supervisor.CheckProxyAuth)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(inside); strings.Contains(string(b), "192.168.77") || strings.Contains(strings.ToLower(string(b)), "marker") {
		t.Errorf("the file has %s", b)
	}

	// A new account.
	shown := c.inspect(file.Data, "", a.ID)
	var done protocol.BackupRestored
	c.must(protocol.MethodBackupRestore, protocol.BackupRestoreParams{
		Data: file.Data, Password: backupPassword, Hash: shown.Hash, Account: 0, Plan: shown.Accounts[0].Plan,
		Allow: weakerKeys(shown.Accounts[0]),
	}, &done)
	list = openAccounts(t, root)
	if fresh := list[2]; fresh.ID != done.ID || fresh.Options.ProxyAuth == "" || fresh.Options.LAN != "" || fresh.Options.LANReturn {
		t.Errorf("the new account is %+v", fresh)
	}
	if _, err := os.Stat(filepath.Join(root, "accounts", done.ID, "drive-shares.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the new account has shared folders: %v", err)
	}

	// One that is there, with the password of the other one.
	into := shown.Accounts[1]
	if !slices.Equal(weakerKeys(into), []string{"proxy_password"}) || into.Target != a.ID || !into.Changes[0].ClosesLAN {
		t.Fatalf("shown is %+v", into)
	}
	restore := protocol.BackupRestoreParams{
		Data: file.Data, Password: backupPassword, Hash: shown.Hash, Account: 1, Target: a.ID, Plan: into.Plan,
		Keep: []string{"proxy_password"},
	}
	c.must(protocol.MethodBackupRestore, restore, nil)
	if kept := openAccounts(t, root)[0]; kept != list[0] {
		t.Errorf("CONTROL: with a no it was %+v and is %+v", list[0], kept)
	}
	restore.Allow, restore.Keep = restore.Keep, nil
	c.must(protocol.MethodBackupRestore, restore, nil)
	changed := openAccounts(t, root)[0]
	if changed.Options.ProxyAuth == list[0].Options.ProxyAuth || changed.Options.LAN != "" || changed.Options.LANReturn || changed.Options.LANThisComputer {
		t.Errorf("with another password it is %+v", changed)
	}
	if changed.Name != "Home" || changed.Ports() != list[0].Ports() || changed.Enabled {
		t.Errorf("it was %+v and is %+v", list[0], changed)
	}
	if b, err := os.ReadFile(shares); err != nil || string(b) != shared {
		t.Errorf("its shared folders are %s, %v", b, err)
	}

	// The plan was for how it was before.
	restore.Keep, restore.Allow = restore.Allow, nil
	c.wantCode(protocol.CodeBackupChanged, protocol.MethodBackupRestore, restore)
	shown = c.inspect(file.Data, "none")
	if shown.Accounts[0].Problem == "" || shown.Accounts[0].Plan != "" {
		t.Errorf("into an account that does not exist: %+v", shown.Accounts[0])
	}
}

// The first login of a restored account already has its protection. It is
// used once: a logout resets it like any other setting.
func TestRestoredAccountLogsInProtected(t *testing.T) {
	_, controlURL := localControl(t)
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("Home", controlURL)
	c.start(a.ID)
	c.login(a.ID)
	yes := true
	c.must(protocol.MethodAccountPrefs, protocol.PrefsParams{ID: a.ID, ShieldsUp: &yes}, nil)
	c.until("shields up", a.ID, func(a protocol.Account) bool { return up(a) && a.Prefs != nil && a.Prefs.ShieldsUp })

	// Nothing has to be stopped for a backup.
	var file protocol.BackupFile
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword}, &file)
	if len(file.Unknown) != 0 || !up(c.until("still up", a.ID, up)) {
		t.Errorf("unknown are %q", file.Unknown)
	}
	into := c.inspect(file.Data, a.ID).Accounts[0]
	if into.Problem == "" || into.Plan != "" {
		t.Errorf("into an account that runs: %+v", into)
	}
	shown := c.inspect(file.Data)
	if keys := weakerKeys(shown.Accounts[0]); len(keys) != 0 {
		t.Fatalf("weaker are %q", keys)
	}
	restore := protocol.BackupRestoreParams{Data: file.Data, Password: backupPassword, Hash: shown.Hash, Plan: shown.Accounts[0].Plan}
	var done protocol.BackupRestored
	c.must(protocol.MethodBackupRestore, restore, &done)
	restore.Target, restore.Plan = a.ID, backup.Plan(shown.Hash, 0, a.ID, shown.Accounts[0].Changes)
	c.wantCode(protocol.CodeState, protocol.MethodBackupRestore, restore)

	c.start(done.ID)
	// Connecting alone would be a login without it.
	c.wantCode(protocol.CodeState, protocol.MethodAccountSet, protocol.SetParams{ID: done.ID, Connected: &yes})
	first := c.login(done.ID)
	if first.Prefs == nil || !first.Prefs.ShieldsUp {
		t.Errorf("after the first login: %+v", first.Prefs)
	}
	if first.Self.ID == c.until("the other one", a.ID, up).Self.ID {
		t.Error("the restored account is the same device")
	}
	c.until("the settings were used", done.ID, func(protocol.Account) bool {
		return openAccounts(t, root)[1].LoginPrefs == (account.LoginPrefs{})
	})
}

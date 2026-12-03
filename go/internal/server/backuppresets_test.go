package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Saved proxies get from one computer to another with their passwords, which
// no answer has. Nothing starts, and no account changes.
func TestBackupOfSavedProxies(t *testing.T) {
	const proxy = "http://marker-user@proxy.lan:3128"
	root := tempRoot(t)
	startEnv(t, root, plainEnviron())
	c := connect(t, root)
	a := c.add("Home", "")
	save := func(c *conn, id, name, address, password string) (list protocol.ProxyPresets) {
		t.Helper()
		c.must(protocol.MethodAccountControl, protocol.ControlParams{ID: id, Proxy: &address, Password: &password}, nil)
		c.must(protocol.MethodProxyPresetSave, protocol.ProxyPresetSaveParams{ID: id, Name: name}, &list)
		return list
	}
	save(c, a.ID, "work", proxy, "marker-new")
	save(c, a.ID, "new", "socks5://new.lan:1080", "")
	var file protocol.BackupFile
	c.must(protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword}, &file)
	if !file.HasPresets || bytes.Contains(file.Data, []byte("marker")) {
		t.Error("the presets are missing, or can be read without the password")
	}

	otherRoot := tempRoot(t)
	other := startEnv(t, otherRoot, plainEnviron())
	d := connect(t, otherRoot)
	b := d.add("Other", "")
	before := save(d, b.ID, "work", proxy, "marker-old")
	shown := d.inspect(file.Data)
	if text, _ := json.Marshal(shown); strings.Contains(string(text), "marker") {
		t.Errorf("the preview has a login: %s", text)
	}
	if len(shown.Presets) != 2 || shown.Presets[0].Action != protocol.BackupPresetAdd || shown.Presets[1].Action != protocol.BackupPresetReplace || shown.PresetsPlan == "" {
		t.Fatalf("shown are %+v", shown.Presets)
	}
	params := protocol.BackupPresetsParams{Data: file.Data, Password: backupPassword, Hash: shown.Hash, Plan: shown.PresetsPlan, Replace: []int{1}}
	for _, tt := range []struct {
		code   string
		change func(p *protocol.BackupPresetsParams)
	}{
		{protocol.CodeBackupChanged, func(p *protocol.BackupPresetsParams) { p.Hash = "other" }},
		{protocol.CodeBackupChanged, func(p *protocol.BackupPresetsParams) { p.Plan = "" }},
		{protocol.CodeBackupPassword, func(p *protocol.BackupPresetsParams) { p.Password = "marker-wrong" }},
		{protocol.CodeBadRequest, func(p *protocol.BackupPresetsParams) { p.Replace = []int{0} }},
	} {
		wrong := params
		tt.change(&wrong)
		if why := d.wantCode(tt.code, protocol.MethodBackupPresets, wrong); strings.Contains(why, "marker") {
			t.Errorf("the error has a secret: %s", why)
		}
	}
	// What is here is another one now than what was shown.
	d.must(protocol.MethodProxyPresetRemove, protocol.ProxyPresetParams{Preset: before.Presets[0].ID}, nil)
	before = save(d, b.ID, "work", proxy, "marker-old")
	d.wantCode(protocol.CodeBackupChanged, protocol.MethodBackupPresets, params)
	if now, err := other.s.presets.List(); err != nil || len(now) != 1 || now[0].Password != "marker-old" {
		t.Fatalf("after the refusals there are %d, %v", len(now), err)
	}

	params.Plan = d.inspect(file.Data).PresetsPlan
	// The folder of the presets cannot be written.
	dir := filepath.Join(otherRoot, "proxy-presets")
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if why := d.wantCode(protocol.CodeBackupNothing, protocol.MethodBackupPresets, params); why == "" || strings.Contains(why, "marker") {
		t.Errorf("the reason is %q", why)
	}
	if bad := d.inspect(file.Data); bad.PresetsProblem == "" || bad.PresetsPlan != "" || bad.Presets[0].Action != "" {
		t.Errorf("it seems to be known what would change: %+v", bad.Presets)
	}
	d.wantCode(protocol.CodeFailed, protocol.MethodBackupCreate, protocol.BackupCreateParams{Password: backupPassword})
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+"-away", dir); err != nil {
		t.Fatal(err)
	}

	accounts, err := os.ReadFile(filepath.Join(otherRoot, "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var done protocol.BackupPresetsImported
	d.must(protocol.MethodBackupPresets, params, &done)
	if done != (protocol.BackupPresetsImported{Added: 1, Replaced: 1}) {
		t.Errorf("done is %+v", done)
	}
	now, err := other.s.presets.List()
	if err != nil || len(now) != 2 || now[0].Name != "new" || now[1].Password != "marker-new" || now[1].ID == before.Presets[0].ID {
		t.Errorf("there are %d, %v", len(now), err)
	}
	if again := d.inspect(file.Data); again.Presets[0].Action != protocol.BackupPresetSame || again.Presets[1].Action != protocol.BackupPresetSame {
		t.Errorf("the second time would do %+v", again.Presets)
	}
	d.wantCode(protocol.CodeBackupChanged, protocol.MethodBackupPresets, params)
	after, err := os.ReadFile(filepath.Join(otherRoot, "accounts.json"))
	if err != nil || !bytes.Equal(after, accounts) {
		t.Errorf("the accounts are others now: %v\n%s\n%s", err, accounts, after)
	}
	if got := connect(t, otherRoot).account(b.ID); got.Process != protocol.ProcessStopped || !got.Options.ControlProxyPassword {
		t.Errorf("the account that uses such a proxy is %+v", got)
	}
}

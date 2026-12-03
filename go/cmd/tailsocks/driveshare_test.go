package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
	"tailscale.com/tailcfg/nodecap"
)

func wantParts(t *testing.T, text string, parts ...string) {
	t.Helper()
	printable(t, text)
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing in:\n%s", part, text)
		}
	}
}

func TestSharePlanText(t *testing.T) {
	const evil = "a\x1b[2J‮b"
	text := sharePlanText(evil, protocol.DriveSharePlan{ShieldsUp: true, Opens: []protocol.DriveShare{
		{
			Name: "all", Path: "/home/me" + evil, Real: "/data/me", Home: true, System: true, Data: true, ReadOnly: true,
			State: protocol.DriveShareServed,
			Access: &protocol.DriveAccess{Read: 4, Write: 1, Unchecked: 7, Devices: []protocol.DriveAccessDevice{
				{Name: evil, User: "bob@example.com", Write: true}, {Name: "nas"},
			}},
		},
		{Name: "usb", Path: "/media/usb", State: protocol.DriveShareGone, Access: &protocol.DriveAccess{Problem: evil}},
	}})
	wantParts(t, text,
		"/home/me", "which is /data/me", "your home folder", "a folder of the system", "the data folder of TailSocks is in there",
		"You cannot change this folder", "1 may read, change and delete, 4 may only read, 7 are not checked",
		"(bob@example.com) [may change]", "nas, +3", "usb: /media/usb", "not there now", "is not known: ",
		"blocks incoming connections", "DELETE", "cap/drive", "no setting", "Links", "lead out", "your rights", "is never shared",
	)
	if text := sharePlanText("one", protocol.DriveSharePlan{}); text != "" {
		t.Errorf("nothing opens, but it says %q", text)
	}
}

func TestSharesText(t *testing.T) {
	v := protocol.DriveShares{Known: true, On: true, ShieldsUp: true}
	for _, state := range []string{
		protocol.DriveShareServed, protocol.DriveShareOff, protocol.DriveShareNew, protocol.DriveShareGone,
		protocol.DriveShareDenied, protocol.DriveShareOurs, protocol.DriveShareSilent, "new\x1b",
	} {
		v.Shares = append(v.Shares, protocol.DriveShare{Name: "x", Path: "/x", State: state, Reason: "the reason", Home: true})
	}
	text := sharesText(v, true)
	wantParts(t, text, "Sharing: on", "not shared now", "another program", "is gone", "cannot be read: the reason",
		"never shared", "not known: the reason", "not known: new?", "nobody gets to the folders", "your home folder")
	if strings.Count(text, "WARNING") != 1 {
		t.Errorf("it warns about what is not shared:\n%s", text)
	}
	v = protocol.DriveShares{Problem: protocol.DriveShareNotAllowed, Reason: "the reason"}
	wantParts(t, sharesText(v, true), "Sharing: off", "the reason", `"drive:share"`, "Headscale", "not known")
	if strings.Contains(sharesText(v, false), "Headscale") {
		t.Error("Tailscale's own server is no Headscale")
	}
	if text := sharesText(protocol.DriveShares{Known: true}, false); !strings.Contains(text, "There are no folders") {
		t.Errorf("there are none:\n%s", text)
	}
	for problem, want := range map[string]string{
		protocol.DriveShareConsent: "Sharing: not known\n", protocol.DriveShareRunning: "WARNING: the reason\n",
		protocol.DriveShareUnsaved: "Sharing: off\nWARNING: the reason\n",
	} {
		text := sharesText(protocol.DriveShares{Problem: problem, Reason: "the reason"}, false)
		wantParts(t, text, want, "the reason")
		if strings.Contains(text, "Not possible") || problem == protocol.DriveShareConsent && strings.Contains(text, "Sharing: off") {
			t.Errorf("%s:\n%s", problem, text)
		}
	}
}

func TestDriveCommands(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("NOT CHECKED: as root nothing is shared")
	}
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, t.TempDir()) // tailsocksd also looks where the user's own data folder is
	}
	c := newCLI(t)
	for _, args := range [][]string{
		{"drive", "shares"}, {"drive", "share", "one", "docs", ".", "--yes"}, {"drive", "rename", "one", "docs", "b", "--yes"},
		{"drive", "unshare", "one", "docs"}, {"drive", "on", "one", "--yes"}, {"drive", "off", "one"},
	} {
		c.fails(exitNotRunning, args, "TailSocks is off") // and does not start it
	}
	for _, args := range [][]string{
		{"drive"}, {"drive", "new"}, {"drive", "share", "one", "docs"}, {"drive", "rename", "one", "docs"},
		{"drive", "unshare", "one"}, {"drive", "unshare", "one", "docs", "--yes"}, {"drive", "off"}, {"drive", "on", "one", "x"},
	} {
		c.fails(exitUsage, args)
	}

	ctl, url := layertest.Control(t)
	c.add("one", url)
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("any"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	share := []string{"drive", "share", "one", "Docs", dir}
	c.ok([]string{"start", "one"})
	c.ok([]string{"login", "one", "--auth-key-file", key})
	c.ok([]string{"drive", "shares", "one"}, "Sharing: off", "drive:share", "Headscale", "There are no folders")
	c.fails(exitFailed, append(share, "--yes"), "drive:share")
	for _, n := range ctl.AllNodes() {
		ctl.SetNodeCapMap(n.Key, tailcfg.NodeCapMap{nodecap.TaildriveShare: nil})
	}
	for end := time.Now().Add(30 * time.Second); strings.Contains(c.ok([]string{"drive", "shares"}), "drive:share"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it never may share")
		}
	}

	// Without --yes it only says what would open.
	code, out, errOut := c.run("", share...)
	if code != exitUsage || !strings.Contains(out, "docs: "+dir) || !strings.Contains(out, "0 may read, change") || !strings.Contains(errOut, "--yes is missing") {
		t.Errorf("without --yes: %d %q %q", code, out, errOut)
	}
	c.ok([]string{"drive", "shares"}, "There are no folders")
	c.ok(append(share, "--yes"), "This opens", "Done.")
	c.ok([]string{"drive", "shares", "--json"}, `"on": true`, `"name": "docs"`, `"state": "served"`)
	c.fails(exitFailed, append(share, "--yes"), "already is a share")
	c.fails(exitUsage, []string{"drive", "rename", "one", "docs", "papers"}, "--yes is missing")
	c.ok([]string{"drive", "rename", "one", "docs", "papers", "--yes"}, "papers: "+dir, "Done.")
	c.ok([]string{"drive", "off", "one"}, "Done.")
	c.ok([]string{"drive", "shares"}, "Sharing: off", "papers", "not shared now")
	c.fails(exitUsage, []string{"drive", "on", "one"}, "--yes is missing")
	c.ok([]string{"drive", "on", "one", "--yes"}, "papers: "+dir, "Done.")
	c.ok([]string{"drive", "unshare", "one", "papers"}, "Done.")
	c.ok([]string{"drive", "shares"}, "There are no folders")

	// Off forgets something only if the agreement cannot be read, and asks.
	c.ok(append(share, "--yes"), "Done.")
	files, err := filepath.Glob(filepath.Join(c.o.Root, "accounts", "*", "drive-shares.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("the agreements are %q, %v", files, err)
	}
	if err := os.WriteFile(files[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.ok([]string{"stop", "one"})
	c.fails(exitUsage, []string{"drive", "off", "one"}, "--yes is missing")
	c.ok([]string{"drive", "shares"}, "Sharing: not known")
	c.ok([]string{"drive", "off", "one", "--yes"}, "Done.")
	c.ok([]string{"drive", "shares"}, "Sharing: off")
	if b, err := os.ReadFile(filepath.Join(filepath.Dir(files[0]), "drive-shares.damaged.json")); string(b) != "{" {
		t.Errorf("the damaged file is %q, %v", b, err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Error(err)
	}
}

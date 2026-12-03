package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg/nodecap"
)

// TestDriveChangesWithTailscaled: the reader changes the sharer's share with
// the calls of the layer, through the real tailscaled on both sides.
func TestDriveChangesWithTailscaled(t *testing.T) {
	s := newShareTest(t)
	s.allow(nodecap.TaildriveShare)
	s.grant("*", "rw")
	s.untilShares("it may share", func(v protocol.DriveShares) bool { return v.Problem == "" })
	s.add("docs", "docs")
	docs := filepath.Join(s.dir, "docs")
	reader := s.reader.ID

	var device string
	for end := time.Now().Add(30 * time.Second); device == ""; time.Sleep(50 * time.Millisecond) {
		var list protocol.DriveList
		s.c.must(protocol.MethodDriveList, protocol.DriveListParams{ID: reader}, &list)
		if len(list.Entries) == 1 {
			device = list.Entries[0].Name
		} else if time.Now().After(end) {
			t.Fatalf("the reader sees %+v", list)
		}
	}
	at := func(names ...string) []string { return append([]string{device, "docs"}, names...) }
	change := func(what, method string, params any, problem string) protocol.DriveChange {
		t.Helper()
		var c protocol.DriveChange
		s.c.must(method, params, &c)
		if c.Problem != problem {
			t.Errorf("%s: %+v, want %q", what, c, problem)
		}
		return c
	}

	change("mkdir", protocol.MethodDriveMkdir, protocol.DriveMkdirParams{ID: reader, Path: at("new")}, "")
	if fi, err := os.Stat(filepath.Join(docs, "new")); err != nil || !fi.IsDir() {
		t.Fatalf("the folder was not made: %v", err)
	}
	change("mkdir again", protocol.MethodDriveMkdir, protocol.DriveMkdirParams{ID: reader, Path: at("new")}, protocol.DriveExists)

	local := t.TempDir()
	file := filepath.Join(local, "f.txt")
	tree := filepath.Join(local, "tree")
	for path, content := range map[string]string{file: "uploaded by the reader", filepath.Join(tree, "sub", "x.txt"): "x"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var begun protocol.DriveUploadsBegun
	s.c.must(protocol.MethodDriveUpload, protocol.DriveUploadParams{ID: reader, Folder: at("new"), Files: []string{file, tree, file}}, &begun)
	if len(begun.Items) != 3 || begun.Items[0].Upload == "" || begun.Items[1].Upload == "" || begun.Items[2].Error == "" {
		t.Fatalf("the same name twice at once: %+v", begun)
	}
	ended := func(u protocol.DriveUpload) bool {
		return u.ID != "" && u.State != protocol.DownloadQueued && u.State != protocol.DownloadLoading
	}
	got := map[string]protocol.DriveUpload{}
	s.c.until("the uploads end", reader, func(a protocol.Account) bool {
		for _, u := range a.Drive.Uploads {
			got[u.ID] = u
		}
		return ended(got[begun.Items[0].Upload]) && ended(got[begun.Items[1].Upload])
	})
	if u := got[begun.Items[0].Upload]; u.State != protocol.DownloadDone || u.Loaded != 22 {
		t.Errorf("the file: %+v", u)
	}
	if u := got[begun.Items[1].Upload]; u.State != protocol.DownloadDone || u.Tree == nil || u.Tree.Files != 1 || u.Tree.Folders != 2 {
		t.Errorf("the folder: %+v with %+v", u, u.Tree)
	}
	s.c.must(protocol.MethodDriveUpload, protocol.DriveUploadParams{ID: reader, Folder: at("new"), Files: []string{file}}, &begun)
	again := begun.Items[0].Upload
	s.c.until("the second upload ends", reader, func(a protocol.Account) bool {
		for _, u := range a.Drive.Uploads {
			got[u.ID] = u
		}
		return ended(got[again])
	})
	if u := got[again]; u.Problem != protocol.DriveExists {
		t.Errorf("the same file again: %+v", u)
	}
	for name, want := range map[string]string{"new/f.txt": "uploaded by the reader", "new/tree/sub/x.txt": "x"} {
		if b, err := os.ReadFile(filepath.Join(docs, filepath.FromSlash(name))); string(b) != want {
			t.Errorf("%s has %q, %v", name, b, err)
		}
	}

	var r protocol.DriveRead
	s.c.must(protocol.MethodDriveRead, protocol.DriveReadParams{ID: reader, Path: at("new", "f.txt"), Limit: 8}, &r)
	if string(r.Data) != "uploaded" || r.Size != 22 || !r.More || r.Problem != "" {
		t.Errorf("read: %+v", r)
	}
	s.c.wantCode(protocol.CodeBadRequest, protocol.MethodDriveRead, protocol.DriveReadParams{ID: reader, Path: at("a.txt"), Limit: protocol.DriveMaxRead + 1})
	s.c.wantCode(protocol.CodeBadRequest, protocol.MethodDriveMkdir, protocol.DriveMkdirParams{ID: reader, Path: at("..")})

	change("rename onto a file", protocol.MethodDriveRename, protocol.DriveRenameParams{ID: reader, Path: at("new", "f.txt"), To: at("a.txt")}, protocol.DriveExists)
	change("move", protocol.MethodDriveRename, protocol.DriveRenameParams{ID: reader, Path: at("new", "f.txt"), To: at("g.txt")}, "")
	if b, _ := os.ReadFile(filepath.Join(docs, "a.txt")); string(b) != "text" {
		t.Errorf("a.txt was replaced with %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "g.txt")); string(b) != "uploaded by the reader" {
		t.Errorf("g.txt has %q", b)
	}

	var d protocol.DriveDeleted
	s.c.must(protocol.MethodDriveDelete, protocol.DriveDeleteParams{ID: reader, Paths: [][]string{at("g.txt"), at("gone"), at("new")}}, &d)
	if len(d.Items) != 3 || d.Items[0].Problem != "" || d.Items[1].Problem != protocol.DriveNotFound || d.Items[2].Problem != "" {
		t.Errorf("delete: %+v", d)
	}
	if entries, _ := os.ReadDir(docs); len(entries) != 1 || entries[0].Name() != "a.txt" {
		t.Errorf("after delete there is %v", entries)
	}

	// The rules of the network decide, and the reason comes back.
	s.grant("*", "ro")
	s.untilShares("only reading is allowed", func(v protocol.DriveShares) bool { return v.Shares[0].Access.Read == 1 })
	c := change("mkdir with only reading", protocol.MethodDriveMkdir, protocol.DriveMkdirParams{ID: reader, Path: at("x")}, protocol.DriveDenied)
	if !strings.Contains(c.Reason, "403") {
		t.Errorf("the reason is %q", c.Reason)
	}
	if _, err := os.Stat(filepath.Join(docs, "x")); !os.IsNotExist(err) {
		t.Errorf("x was made: %v", err)
	}
}

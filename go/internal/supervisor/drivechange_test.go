package supervisor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/tailscale/xnet/webdav"
	"tailscale.com/tailcfg"
)

// withShare lets the fake Taildrive serve a folder as "nas/docs", which may be
// changed, and "nas/ro", which may not.
func (f *fakeDrive) withShare(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	dav := &webdav.Handler{Prefix: "/me@example.com/nas/docs", FileSystem: webdav.Dir(folder), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/me@example.com/nas/ro/") && r.Method != "PROPFIND" && r.Method != http.MethodGet {
			http.Error(w, "permission denied", http.StatusForbidden)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	f.change(func() { f.dav = server.Listener.Addr().String() })
	return folder
}

func in(names ...string) []string { return append([]string{"nas", "docs"}, names...) }

func TestDriveChanges(t *testing.T) {
	f := newFakeDrive(t)
	folder := f.withShare(t)
	ctx := context.Background()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	change := func(what string, c protocol.DriveChange, err error, problem string) {
		t.Helper()
		if err != nil || c.Problem != problem || (problem != "") != (c.Reason != "") {
			t.Errorf("%s: %+v, %v, want %q", what, c, err, problem)
		}
	}

	c, err := f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: in("new")})
	change("mkdir", c, err, "")
	c, err = f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: in("new")})
	change("mkdir again", c, err, protocol.DriveExists)
	c, err = f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: []string{"nas", "ro", "x"}})
	change("mkdir in a read-only share", c, err, protocol.DriveDenied)
	if !strings.Contains(c.Reason, "403") {
		t.Errorf("the reason is %q", c.Reason)
	}

	write("a.txt", "the content")
	write("b.txt", "b")
	c, err = f.i.DriveRename(ctx, protocol.DriveRenameParams{Path: in("a.txt"), To: in("b.txt")})
	change("rename onto another file", c, err, protocol.DriveExists)
	c, err = f.i.DriveRename(ctx, protocol.DriveRenameParams{Path: in("a.txt"), To: in("new", "c.txt")})
	change("move", c, err, "")
	if b, _ := os.ReadFile(filepath.Join(folder, "new", "c.txt")); string(b) != "the content" {
		t.Errorf("after the move: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "b.txt")); string(b) != "b" {
		t.Errorf("b.txt was replaced: %q", b)
	}

	r, err := f.i.DriveRead(ctx, protocol.DriveReadParams{Path: in("new", "c.txt"), Limit: 3})
	if string(r.Data) != "the" || r.Size != 11 || !r.More || r.Problem != "" || err != nil {
		t.Errorf("read: %+v, %v", r, err)
	}
	r, err = f.i.DriveRead(ctx, protocol.DriveReadParams{Path: in("gone"), Limit: 3})
	if r.Problem != protocol.DriveNotFound || r.Size != -1 || r.Data != nil || err != nil {
		t.Errorf("read one that is not there: %+v, %v", r, err)
	}

	d, err := f.i.DriveDelete(ctx, protocol.DriveDeleteParams{Paths: [][]string{in("new"), in("gone"), in("b.txt")}})
	if err != nil || len(d.Items) != 3 || d.Items[0].Problem != "" || d.Items[1].Problem != protocol.DriveNotFound || d.Items[2].Problem != "" ||
		strings.Join(d.Items[1].Path, "/") != "nas/docs/gone" {
		t.Errorf("delete: %+v, %v", d, err)
	}
	if entries, _ := os.ReadDir(folder); len(entries) != 0 {
		t.Errorf("after delete there is %v", entries)
	}

	// Without the attribute nothing is asked.
	f.change(func() { f.status.Self.CapMap = tailcfg.NodeCapMap{} })
	c, err = f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: in("new")})
	change("without drive:access", c, err, protocol.DriveNotAllowed)
	d, err = f.i.DriveDelete(ctx, protocol.DriveDeleteParams{Paths: [][]string{in("a"), in("b")}})
	if err != nil || len(d.Items) != 2 || d.Items[1].Problem != protocol.DriveNotAllowed || d.Items[1].Path[2] != "b" {
		t.Errorf("delete without drive:access: %+v, %v", d, err)
	}
	if got := f.requests(); got != "" {
		t.Errorf("asked for %q", got)
	}
}

func TestDriveChangesRefuse(t *testing.T) {
	f := newFakeDrive(t)
	f.withShare(t)
	ctx := context.Background()
	for _, path := range [][]string{nil, {"nas"}, {"nas", "docs"}, in(".."), in("a."), in("a/b")} {
		_, err1 := f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: path})
		_, err2 := f.i.DriveRename(ctx, protocol.DriveRenameParams{Path: path, To: in("x")})
		_, err3 := f.i.DriveRename(ctx, protocol.DriveRenameParams{Path: in("x"), To: path})
		_, err4 := f.i.DriveRead(ctx, protocol.DriveReadParams{Path: path, Limit: 1})
		// One bad path, and nothing is deleted.
		_, err5 := f.i.DriveDelete(ctx, protocol.DriveDeleteParams{Paths: [][]string{in("x"), path}})
		for n, err := range []error{err1, err2, err3, err4, err5} {
			if !errors.Is(err, taildrive.ErrPath) {
				t.Errorf("%q, call %d: %v", path, n+1, err)
			}
		}
	}
	if _, err := f.i.DriveRename(ctx, protocol.DriveRenameParams{Path: in("x"), To: []string{"nas", "ro", "x"}}); !errors.Is(err, taildrive.ErrPath) {
		t.Errorf("into another share: %v", err)
	}
	if _, err := f.i.DriveRead(ctx, protocol.DriveReadParams{Path: in("x"), Limit: protocol.DriveMaxRead + 1}); !errors.Is(err, taildrive.ErrLimit) {
		t.Errorf("read more than the limit: %v", err)
	}
	for _, n := range []int{0, protocol.DriveMaxItems + 1} {
		paths := make([][]string, n)
		for k := range paths {
			paths[k] = in("x")
		}
		if _, err := f.i.DriveDelete(ctx, protocol.DriveDeleteParams{Paths: paths}); !errors.Is(err, taildrive.ErrLimit) {
			t.Errorf("delete %d: %v", n, err)
		}
		if _, err := f.i.DriveUpload(protocol.DriveUploadParams{Folder: in(), Files: make([]string, n)}); !errors.Is(err, taildrive.ErrLimit) {
			t.Errorf("upload %d: %v", n, err)
		}
	}
	if _, err := f.i.DriveUpload(protocol.DriveUploadParams{Folder: []string{"nas"}, Files: []string{"/a"}}); !errors.Is(err, taildrive.ErrPath) {
		t.Errorf("upload onto a device: %v", err)
	}
	if got := f.requests(); got != "" {
		t.Errorf("asked for %q", got)
	}
	f.i.update(func(v *protocol.Account) { v.Process = protocol.ProcessStopped })
	if _, err := f.i.DriveMkdir(ctx, protocol.DriveMkdirParams{Path: in("x")}); !errors.Is(err, ErrState) {
		t.Errorf("a stopped account: %v", err)
	}
	if _, err := f.i.DriveUpload(protocol.DriveUploadParams{Folder: in(), Files: []string{"/a"}}); !errors.Is(err, ErrState) {
		t.Errorf("upload of a stopped account: %v", err)
	}
}

func (f *fakeDrive) waitUpload(t *testing.T, id string) (found protocol.DriveUpload) {
	t.Helper()
	until(t, f.i, "the end of the upload", func(v protocol.Account) bool {
		for _, u := range v.Drive.Uploads {
			if u.ID == id && u.State != protocol.DownloadQueued && u.State != protocol.DownloadLoading {
				found = u
				return true
			}
		}
		return false
	})
	return found
}

func TestDriveUpload(t *testing.T) {
	f := newFakeDrive(t)
	folder := f.withShare(t)
	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	upload := func(files ...string) protocol.DriveUploadsBegun {
		t.Helper()
		r, err := f.i.DriveUpload(protocol.DriveUploadParams{Folder: in(), Files: files})
		if err != nil || len(r.Items) != len(files) {
			t.Fatalf("%+v, %v", r, err)
		}
		return r
	}
	r := upload(local, "relative.txt")
	if r.Items[0].Upload == "" || r.Items[1].Upload != "" || r.Items[1].Error == "" {
		t.Fatalf("%+v", r)
	}
	if u := f.waitUpload(t, r.Items[0].Upload); u.State != protocol.DownloadDone || u.Loaded != 4 {
		t.Errorf("%+v", u)
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "a.txt")); string(b) != "mine" {
		t.Errorf("the device has %q", b)
	}
	if u := f.waitUpload(t, upload(local).Items[0].Upload); u.State != protocol.DownloadFailed || u.Problem != protocol.DriveExists {
		t.Errorf("a second time: %+v", u)
	}

	// What is not allowed any more when it begins is not uploaded.
	f.change(func() { f.status.Self.CapMap = nil })
	if u := f.waitUpload(t, upload(local).Items[0].Upload); u.Problem != protocol.DriveNotAllowed || f.requests() != "" {
		t.Errorf("%+v, asked for %q", u, f.requests())
	}
}

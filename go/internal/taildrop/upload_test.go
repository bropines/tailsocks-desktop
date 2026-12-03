package taildrop

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/tailscale/xnet/webdav"
)

// davDevice is a share "nas/docs" that may be changed, as a WebDAV server of the
// same code as Taildrive's, and a share "nas/ro" that may not.
type davDevice struct {
	t      *testing.T
	folder string

	mu      sync.Mutex
	block   bool          // PUTs give a little and then wait for release
	started chan struct{} // gets one for each blocked PUT
	release chan struct{}
	methods []string

	client taildrive.Client
	free   func() // closes release
}

func newDavDevice(t *testing.T) *davDevice {
	d := &davDevice{t: t, folder: t.TempDir(), started: make(chan struct{}, 10), release: make(chan struct{})}
	dav := &webdav.Handler{Prefix: "/nas/docs", FileSystem: webdav.Dir(d.folder), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		d.methods = append(d.methods, r.Method)
		block := d.block
		d.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/nas/ro/") {
			if r.Method == "PROPFIND" {
				http.NotFound(w, r)
			} else {
				http.Error(w, "permission denied", http.StatusForbidden)
			}
			return
		}
		if block && r.Method == http.MethodPut {
			r.Body = &stalling{body: r.Body, d: d}
		}
		dav.ServeHTTP(w, r)
	}))
	var once sync.Once
	t.Cleanup(func() {
		once.Do(func() { close(d.release) })
		server.Close()
	})
	addr := server.Listener.Addr().String()
	d.client = taildrive.Client{Dial: func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", addr)
	}}
	d.free = func() { once.Do(func() { close(d.release) }) }
	return d
}

// stalling gives 4 bytes, and the rest after release.
type stalling struct {
	body  io.ReadCloser
	d     *davDevice
	given bool
}

func (s *stalling) Read(p []byte) (int, error) {
	if !s.given {
		s.given = true
		n, err := io.ReadFull(s.body, p[:min(4, len(p))])
		s.d.started <- struct{}{}
		return n, err
	}
	<-s.d.release
	return s.body.Read(p)
}

func (s *stalling) Close() error { return s.body.Close() }

func (d *davDevice) Exists(ctx context.Context, path []string) (bool, error) {
	return d.client.Exists(ctx, nil, path)
}
func (d *davDevice) Mkdir(ctx context.Context, path []string) error {
	return d.client.Mkdir(ctx, nil, path)
}
func (d *davDevice) Put(ctx context.Context, path []string, body io.Reader, size int64) error {
	return d.client.Put(ctx, nil, path, body, size)
}
func (d *davDevice) Delete(ctx context.Context, path []string) error {
	return d.client.Delete(ctx, nil, path)
}

func (d *davDevice) asked(method string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, m := range d.methods {
		if m == method {
			n++
		}
	}
	return n
}

// uploading is a box whose uploads go to a device.
func (w *world) uploading(d *davDevice) {
	w.box.Close()
	cfg := w.box.cfg
	cfg.Share = func(context.Context) (Share, error) { return d, nil }
	w.box = Open(cfg)
	w.t.Cleanup(w.box.Close)
}

func (w *world) upload(folder []string, local string) string {
	w.t.Helper()
	id, err := w.box.Upload(folder, local)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) uploaded(id string, state ...string) protocol.DriveUpload {
	w.t.Helper()
	var found protocol.DriveUpload
	w.until(id+" is "+strings.Join(state, " or "), func(*protocol.Taildrop) bool {
		for _, u := range w.box.Drive().Uploads {
			if u.ID == id {
				found = u
			}
		}
		for _, s := range state {
			if found.State == s {
				return true
			}
		}
		return false
	})
	return found
}

var docs = []string{"nas", "docs"}

func TestUploadFile(t *testing.T) {
	w, d := newWorld(t), newDavDevice(t)
	w.uploading(d)
	local := write(t, filepath.Join(t.TempDir(), "a b.txt"), "mine")
	u := w.uploaded(w.upload(docs, local), protocol.DownloadDone)
	if u.Size != 4 || u.Loaded != 4 || u.Local != local || strings.Join(u.Path, "/") != "nas/docs/a b.txt" || u.Error != "" {
		t.Errorf("the upload is %+v", u)
	}
	w.want(d.folder, map[string]string{"a b.txt": "mine"})

	// Nothing is replaced.
	other := write(t, filepath.Join(t.TempDir(), "a b.txt"), "another one")
	u = w.uploaded(w.upload(docs, other), protocol.DownloadFailed)
	if u.Problem != protocol.DriveExists || u.Reason == "" {
		t.Errorf("onto a file that exists: %+v", u)
	}
	write(t, filepath.Join(d.folder, "dir", "x"), "theirs")
	dir := filepath.Join(t.TempDir(), "dir")
	write(t, filepath.Join(dir, "x"), "mine")
	if u = w.uploaded(w.upload(docs, dir), protocol.DownloadFailed); u.Problem != protocol.DriveExists {
		t.Errorf("a folder onto one that exists: %+v", u)
	}
	if got := files(d.folder)["a b.txt"]; got != "mine" {
		t.Errorf("the file was replaced with %q", got)
	}
	w.want(filepath.Join(d.folder, "dir"), map[string]string{"x": "theirs"})
	if n := d.asked(http.MethodDelete); n != 0 {
		t.Errorf("%d deletes after uploads that were refused", n)
	}

	// The device says why.
	u = w.uploaded(w.upload([]string{"nas", "ro"}, local), protocol.DownloadFailed)
	if u.Problem != protocol.DriveDenied || !strings.Contains(u.Reason, "403") {
		t.Errorf("into a read-only share: %+v", u)
	}
}

func TestUploadRefuses(t *testing.T) {
	w := newWorld(t)
	w.uploading(newDavDevice(t))
	dir := t.TempDir()
	odd := write(t, filepath.Join(dir, "a."), "x")
	for what, local := range map[string]string{
		"not a full path": "a.txt", "missing": filepath.Join(dir, "gone"), "a name that cannot be listed": odd, "the root": filepath.VolumeName(dir) + string(filepath.Separator),
	} {
		if id, err := w.box.Upload(docs, local); !errors.Is(err, ErrFile) {
			t.Errorf("%s: %q, %v", what, id, err)
		}
	}
	if n := len(w.box.Drive().Uploads); n != 0 {
		t.Errorf("%d uploads", n)
	}
}

func TestUploadFolder(t *testing.T) {
	w, d := newWorld(t), newDavDevice(t)
	w.uploading(d)
	outside := t.TempDir()
	secret := write(t, filepath.Join(outside, "secret.txt"), "secret")
	dir := filepath.Join(t.TempDir(), "Папка")
	write(t, filepath.Join(dir, "x.txt"), "x")
	write(t, filepath.Join(dir, "sub", "deeper", "y.txt"), "yy")
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	links := 0
	for name, to := range map[string]string{"up": outside, "file": secret, "loop": dir} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err == nil {
			links++
		} else {
			t.Logf("no link %s: %v", name, err)
		}
	}
	u := w.uploaded(w.upload(docs, dir), protocol.DownloadDone)
	want := protocol.DriveSaved{AllFiles: 2, AllFolders: 4, Files: 2, Folders: 4, Skipped: links}
	if u.Tree == nil || *u.Tree != want || u.Size != 3 || u.Loaded != 3 {
		t.Errorf("the upload is %+v with %+v", u, u.Tree)
	}
	remote := filepath.Join(d.folder, "Папка")
	w.want(filepath.Join(remote, "sub", "deeper"), map[string]string{"y.txt": "yy"})
	entries, _ := os.ReadDir(remote)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "empty sub x.txt" {
		t.Errorf("the device has %q", names)
	}
}

// TestUploadCancel: the part of a file is deleted, also while the device
// still writes it, and only two run at once.
func TestUploadCancel(t *testing.T) {
	w, d := newWorld(t), newDavDevice(t)
	w.uploading(d)
	d.block = true
	content := strings.Repeat("0123456789", 100)
	var ids []string
	for _, name := range []string{"1.bin", "2.bin", "3.bin"} {
		ids = append(ids, w.upload(docs, write(t, filepath.Join(t.TempDir(), name), content)))
	}
	for range 2 {
		select {
		case <-d.started:
		case <-time.After(10 * time.Second):
			t.Fatal("the uploads did not begin")
		}
	}
	for until := time.Now().Add(10 * time.Second); len(files(d.folder)) < 2 && time.Now().Before(until); {
		time.Sleep(5 * time.Millisecond)
	}
	running := 0
	for _, u := range w.box.Drive().Uploads {
		if u.State == protocol.DownloadLoading {
			running++
		}
	}
	if parts := files(d.folder); len(parts) != 2 || running != 2 {
		t.Fatalf("%d run, and the device has %q", running, parts)
	}
	if id, err := w.box.Upload(docs, write(t, filepath.Join(t.TempDir(), "1.bin"), "x")); !errors.Is(err, ErrState) {
		t.Errorf("the same name while it runs: %q, %v", id, err)
	}
	w.box.CancelUpload(ids[2]) // queued
	if u := w.uploaded(ids[2], protocol.DownloadCanceled); u.Loaded != 0 {
		t.Errorf("the queued one: %+v", u)
	}
	w.box.CancelUpload(ids[0])
	w.box.CancelUpload(ids[1])
	// The device is still busy with them, and refuses to delete.
	for until := time.Now().Add(10 * time.Second); d.asked(http.MethodDelete) < 2 && time.Now().Before(until); {
		time.Sleep(5 * time.Millisecond)
	}
	d.free()
	for _, id := range ids[:2] {
		if u := w.uploaded(id, protocol.DownloadCanceled, protocol.DownloadFailed); u.State != protocol.DownloadCanceled || u.Error != "" {
			t.Errorf("a canceled one: %+v", u)
		}
	}
	w.want(d.folder, nil)
	if n := d.asked(http.MethodPut); n != 2 {
		t.Errorf("%d PUTs", n)
	}
}

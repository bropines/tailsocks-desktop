package supervisor

import (
	"iter"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tailscale.com/drive"
	"tailscale.com/drive/driveimpl"
)

type sharingDevice struct{ url string }

func (d sharingDevice) Generation() uint64           { return 1 }
func (d sharingDevice) Domain() string               { return "me@example.com" }
func (d sharingDevice) Transport() http.RoundTripper { return &http.Transport{DisableKeepAlives: true} }
func (d sharingDevice) Remotes() iter.Seq[*drive.Remote] {
	return func(yield func(*drive.Remote) bool) {
		yield(&drive.Remote{Name: "nas", URL: func() string { return d.url }, Available: func() bool { return true }})
	}
}

// Taildrive's own code on both sides, as in its tailscaled and on a device
// that shares a folder. It never redirects, not even for a folder without a
// slash at its end, a file with one, or index.html. So forbidding that breaks
// nothing with it.
func TestDriveProxyWithTheCore(t *testing.T) {
	w := newDAVWorld(t)
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "sub folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "a.txt", "sub folder/index.html"} {
		if err := os.WriteFile(filepath.Join(folder, filepath.FromSlash(name)), []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := drive.DisallowShareAs
	drive.DisallowShareAs = true // so it starts no programs
	t.Cleanup(func() { drive.DisallowShareAs = before })
	quiet := func(string, ...any) {} // it may log after the test
	files, err := driveimpl.NewFileServer()
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve()
	t.Cleanup(func() { files.Close() })
	files.SetShares(map[string]string{"docs": folder})
	sharing := driveimpl.NewFileSystemForRemote(quiet, nil)
	t.Cleanup(func() { sharing.Close() })
	sharing.SetFileServerAddr(files.Addr())
	sharing.SetShares([]*drive.Share{{Name: "docs", Path: folder}})
	device := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		sharing.ServeHTTPWithPerms(drive.Permissions{"docs": drive.PermissionReadWrite}, rw, r)
	}))
	t.Cleanup(device.Close)
	local := driveimpl.NewFileSystemForLocal(quiet)
	local.SetRemoteSource(sharingDevice{device.URL})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close(); local.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			local.HandleConn(c, c.RemoteAddr())
		}
	}()
	w.f.change(func() { w.f.dav = ln.Addr().String() })
	url, password := w.on()

	share := url + "/me@example.com/nas/docs"
	for _, path := range []string{
		url, url + "/", url + "/me@example.com", url + "/me@example.com/", url + "/me@example.com/nas", url + "/me@example.com/nas/",
		share, share + "/", share + "//", share + "/sub%20folder", share + "/sub%20folder/", share + "/sub%20folder/../a.txt",
		share + "/a.txt", share + "/a.txt/", share + "//a.txt", share + "/index.html", share + "/sub%20folder/index.html", share + "/gone",
	} {
		for _, method := range []string{"GET", "HEAD", "OPTIONS", "PROPFIND"} {
			code, body, h := ask(t, method, path, password, "Depth", "0")
			if code >= 300 && code < 400 || code == http.StatusBadGateway || h.Get("Location") != "" {
				t.Errorf("%s %s: %d, %s, %s", method, strings.TrimPrefix(path, url), code, body, h.Get("Location"))
			}
		}
	}
	// What a file manager does, with and without a slash.
	for _, tt := range []struct {
		method, path, to string
		want             int
	}{
		{"GET", "/index.html", "", 200}, {"GET", "/sub%20folder/index.html", "", 200}, {"PROPFIND", "/sub%20folder", "", 207},
		{"MKCOL", "/new", "", 201}, {"MKCOL", "/newer/", "", 201}, {"PUT", "/new/b.txt", "", 201},
		{"MOVE", "/new/b.txt", "/newer/c%20d.txt", 201}, {"GET", "/newer/c%20d.txt", "", 200},
		{"COPY", "/a.txt", "/newer/a.txt", 201}, {"DELETE", "/new", "", 204}, {"DELETE", "/newer/", "", 204},
	} {
		header := []string{"Depth", "1"}
		if tt.to != "" {
			header = []string{"Destination", share + tt.to}
		}
		if code, body, _ := ask(t, tt.method, share+tt.path, password, header...); code != tt.want {
			t.Errorf("%s %s: %d instead of %d, %s", tt.method, tt.path, code, tt.want, body)
		}
	}
}

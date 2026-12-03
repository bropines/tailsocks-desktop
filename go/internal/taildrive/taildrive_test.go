package taildrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/drive"
	"tailscale.com/drive/driveimpl"
)

func TestNamesThatCannotBeUsed(t *testing.T) {
	for _, name := range []string{"", ".", "..", "...", "a.", "a/b", "/", "a\x00b", "\xff", strings.Repeat("a", maxName+1)} {
		if err := CheckPath([]string{"nas", name}); !errors.Is(err, ErrPath) {
			t.Errorf("%.20q: %v", name, err)
		}
	}
	for _, name := range []string{".hidden", "..a", "a b", `a\b`, "50% #1?", "con", "Привет 👋.txt", "\xe2\x80\xaetxt.exe"} {
		if err := CheckPath([]string{name}); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestOrder(t *testing.T) {
	want := []protocol.DriveEntry{
		{Name: "b", Folder: true}, {Name: "Z", Folder: true},
		{Name: ""}, {Name: "!"}, {Name: "2 b"}, {Name: "02 c"}, {Name: "10"}, {Name: "99999999999999999999999"},
		{Name: "A"}, {Name: "a"}, {Name: "a1"}, {Name: "a01b"}, {Name: "a2"}, {Name: "é"},
	}
	for x, a := range want {
		for y, b := range want {
			if got := compare(a, b); (got < 0) != (x < y) || (got == 0) != (x == y) {
				t.Errorf("compare(%q, %q) = %d, and they are %d and %d", a.Name, b.Name, got, x, y)
			}
		}
	}
}

// dialer connects to a server, whatever the address is.
func dialer(addr string) Client {
	return Client{Dial: func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", addr)
	}}
}

type remote struct{ url string }

func (r remote) Generation() uint64           { return 1 }
func (r remote) Domain() string               { return "me@example.com" }
func (r remote) Transport() http.RoundTripper { return &http.Transport{DisableKeepAlives: true} }
func (r remote) Remotes() iter.Seq[*drive.Remote] {
	return func(yield func(*drive.Remote) bool) {
		for _, d := range []drive.Remote{
			{Name: "nas", URL: func() string { return r.url }, Available: func() bool { return true }},
			{Name: "off", URL: func() string { return "http://127.0.0.1:1" }, Available: func() bool { return false }},
		} {
			if !yield(&d) {
				return
			}
		}
	}
}

// core is Taildrive's own code on both sides: what a tailscaled serves on
// 100.100.100.100:8080, and a device that shares the folder as "docs".
func core(t *testing.T, folder string) Client { t.Helper(); return coreWith(t, folder, "") }

// coreWith also shares rw as "rw", which may be changed, unless it is "".
func coreWith(t *testing.T, folder, rw string) Client {
	t.Helper()
	before := drive.DisallowShareAs
	drive.DisallowShareAs = true // so it starts no programs
	t.Cleanup(func() { drive.DisallowShareAs = before })

	files, err := driveimpl.NewFileServer()
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve()
	t.Cleanup(func() { files.Close() })
	fileShares := map[string]string{"docs": folder, "secret": t.TempDir()}
	shares := []*drive.Share{{Name: "docs", Path: folder}, {Name: "secret", Path: folder}}
	perms := drive.Permissions{"docs": drive.PermissionReadOnly}
	if rw != "" {
		fileShares["rw"] = rw
		shares = slices.Insert(shares, 1, &drive.Share{Name: "rw", Path: rw}) // in their order
		perms["rw"] = drive.PermissionReadWrite
	}
	files.SetShares(fileShares)
	quiet := func(string, ...any) {} // it may log after the test
	sharing := driveimpl.NewFileSystemForRemote(quiet, nil)
	t.Cleanup(func() { sharing.Close() })
	sharing.SetFileServerAddr(files.Addr())
	sharing.SetShares(shares)
	device := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sharing.ServeHTTPWithPerms(perms, w, r)
	}))
	t.Cleanup(device.Close)

	local := driveimpl.NewFileSystemForLocal(quiet)
	local.SetRemoteSource(remote{device.URL})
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
	return dialer(ln.Addr().String())
}

func TestWithTheCore(t *testing.T) {
	folder := t.TempDir()
	const odd = "50% off & more #1 + привет.txt"
	deep := filepath.Join(folder, "a folder", "Вложенная")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(folder, "10.txt"): "ten", filepath.Join(folder, "2.txt"): "", filepath.Join(deep, odd): "odd",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, root := core(t, folder), []string{"me@example.com"}
	list := func(path ...string) (out []string) {
		t.Helper()
		l, err := c.List(t.Context(), root, path, nil, 100)
		if err != nil || l.More || l.Skipped != 0 {
			t.Fatalf("%q: %+v, %v", path, l, err)
		}
		for _, e := range l.Entries {
			out = append(out, fmt.Sprint(e.Name, " ", e.Folder, " ", e.Size))
			if !e.Folder && e.Modified == 0 {
				t.Errorf("%s has no date", e.Name)
			}
		}
		return out
	}
	for _, tt := range []struct{ path, want []string }{
		{nil, []string{"nas true -1"}}, // only those that can be asked
		{[]string{"nas"}, []string{"docs true -1"}},
		{[]string{"nas", "docs"}, []string{"a folder true -1", "2.txt false 0", "10.txt false 3"}},
		{[]string{"nas", "docs", "a folder", "Вложенная"}, []string{odd + " false 3"}},
	} {
		if got := list(tt.path...); !slices.Equal(got, tt.want) {
			t.Errorf("%q has %q, want %q", tt.path, got, tt.want)
		}
	}

	body, size, err := c.Open(t.Context(), root, []string{"nas", "docs", "a folder", "Вложенная", odd})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(body); string(b) != "odd" || size != 3 || err != nil {
		t.Errorf("got %q of %d bytes, %v", b, size, err)
	}
	body.Close()
	for _, path := range [][]string{{"nas", "secret", "a"}, {"nas", "docs", "gone"}, {"other", "docs", "a"}} {
		_, _, err := c.Open(t.Context(), root, path)
		if p := new(Problem); !errors.As(err, &p) || p.Code != protocol.DriveNotFound {
			t.Errorf("%q: %v", path, err)
		}
	}
}

// page is a list of these addresses, of which every "/" at the end is a folder.
func page(hrefs ...string) string {
	out := `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:">`
	for _, href := range hrefs {
		kind := "<D:getcontentlength>7</D:getcontentlength>"
		if strings.HasSuffix(href, "/") {
			kind = "<D:resourcetype><D:collection/></D:resourcetype>"
		}
		out += "<D:response><D:href>" + href + "</D:href><D:propstat><D:prop>" + kind + "</D:prop>" +
			"<D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>"
	}
	return out + "</D:multistatus>"
}

func TestAnAnswerIsNotTrusted(t *testing.T) {
	l, err := read(strings.NewReader(page(
		"/t/nas/docs/", "http://elsewhere.example/t/nas/docs/full.txt", "/t/nas/docs/ok/", "/t/nas/docs/ok/",
		// What could lead somewhere else.
		"/t/nas/docs/..", "/t/nas/docs/%2e%2e/", "/t/nas/docs/..%2f..%2fetc", "/t/nas/docs/a%00b", "/t/nas/docs/%ff",
		"/t/nas/docs/%zz", "/t/nas/docs/a/b.txt", "/up.txt", "/t/nas/docs/"+strings.Repeat("a", 5000),
		// What is bad only for a file system, see taildrop's own names.
		"/t/nas/docs/con", "/t/nas/docs/a%5cb", "/t/nas/docs/%E2%80%AEtxt.exe",
	)), 3, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if want := []string{"ok", `a\b`, "con", "full.txt", "\xe2\x80\xaetxt.exe"}; !slices.Equal(names, want) || l.Skipped != 9 {
		t.Errorf("got %q without %d, want %q without 9", names, l.Skipped, want)
	}
	for _, half := range []string{"", "<html>", page("/t/nas/docs/a")[:120], strings.TrimSuffix(page(), "</D:multistatus>")} {
		if l, err := read(strings.NewReader(half), 3, nil, 100); err == nil {
			t.Errorf("%q is the whole list %+v", half, l)
		}
	}
}

func TestPages(t *testing.T) {
	const all = 1000
	var hrefs []string
	for n := range all {
		hrefs = append(hrefs, fmt.Sprintf("/s/%d", (n*7919)%all)) // in some other order
	}
	whole := page(hrefs...)
	var after *protocol.DriveAfter
	next := 0
	for next < all {
		l, err := read(strings.NewReader(whole), 1, after, 30)
		if err != nil || len(l.Entries) != min(30, all-next) || l.More != (next+30 < all) || cap(l.Entries) > 1000 {
			t.Fatalf("after %d: %d entries with room for %d, more: %v, %v", next, len(l.Entries), cap(l.Entries), l.More, err)
		}
		for _, e := range l.Entries {
			if e.Name != fmt.Sprint(next) || e.Size != 7 {
				t.Fatalf("instead of %d: %+v", next, e)
			}
			next++
		}
		after = &protocol.DriveAfter{Name: l.Entries[len(l.Entries)-1].Name}
	}
	// The last entry was deleted meanwhile.
	l, err := read(strings.NewReader(page("/s/1", "/s/3")), 1, &protocol.DriveAfter{Name: "2"}, 30)
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Name != "3" {
		t.Errorf("after one that is gone: %+v, %v", l, err)
	}
}

func TestProblems(t *testing.T) {
	var asked atomic.Int32
	var current atomic.Pointer[http.HandlerFunc]
	set := func(answer http.HandlerFunc) { current.Store(&answer) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Host != "100.100.100.100:8080" {
			t.Errorf("the host is %q", r.Host)
		}
		(*current.Load())(w, r)
	}))
	defer server.Close()
	c := dialer(server.Listener.Addr().String())
	code := func(err error) string {
		if p := new(Problem); errors.As(err, &p) {
			return p.Code
		}
		return fmt.Sprint(err)
	}
	for status, want := range map[int]string{
		403: protocol.DriveDenied, 404: protocol.DriveNotFound, 502: protocol.DriveUnreachable,
		504: protocol.DriveTimeout, 405: "Taildrive answered 405 Method Not Allowed",
	} {
		set(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		_, err := c.List(t.Context(), nil, []string{"nas"}, nil, 9)
		if _, _, err2 := c.Open(t.Context(), nil, []string{"nas", "docs", "a"}); code(err) != want || code(err2) != want {
			t.Errorf("%d: %v and %v, want %s", status, err, err2, want)
		}
	}
	set(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) })
	if _, err := c.List(t.Context(), []string{"t"}, nil, nil, 9); code(err) == protocol.DriveUnreachable {
		t.Error("without a device no device can be unreachable")
	}

	set(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) })
	asked.Store(0)
	if _, _, err := c.Open(t.Context(), nil, []string{"nas", "docs", "a"}); err == nil || asked.Load() != 1 {
		t.Errorf("a redirect was followed: %v, asked %d times", err, asked.Load())
	}
	// As without drive:access.
	set(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	if _, err := c.List(t.Context(), nil, nil, nil, 9); code(err) != protocol.DriveBroken {
		t.Errorf("a connection that is only closed: %v", err)
	}
	set(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "10")
		w.Write([]byte("half"))
	})
	body, size, err := c.Open(t.Context(), nil, []string{"nas", "docs", "a"})
	if err != nil || size != 10 {
		t.Fatal(size, err)
	}
	if _, err := io.ReadAll(body); code(err) != protocol.DriveBroken {
		t.Errorf("half of a file: %v", err)
	}
	body.Close()

	defer func(old int64) { maxList = old }(maxList)
	maxList = 2000
	set(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, page(slices.Repeat([]string{"/nas/a"}, 100)...))
	})
	if l, err := c.List(t.Context(), nil, []string{"nas"}, nil, 9); code(err) != protocol.DriveTooLarge {
		t.Errorf("a list that is too long: %+v, %v", l, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	set(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done() // the client has left
	})
	if _, err := c.List(ctx, nil, nil, nil, 9); !errors.Is(err, context.Canceled) {
		t.Errorf("after the end: %v", err)
	}
	if _, err := c.List(t.Context(), nil, []string{"nas", ".."}, nil, 9); !errors.Is(err, ErrPath) {
		t.Errorf("a path that goes up: %v", err)
	}
}

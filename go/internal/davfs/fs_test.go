package davfs

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

const testPassword = "the-secret"

// server is a WebDAV server in memory, with the proxy's user and password.
type server struct {
	*httptest.Server
	fs       webdav.FileSystem
	requests atomic.Int64
	readOnly atomic.Bool
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{fs: webdav.NewMemFS()}
	dav := &webdav.Handler{FileSystem: s.fs, LockSystem: webdav.NewMemLS()}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		if user, password, ok := r.BasicAuth(); !ok || user != "tailsocks" || password != testPassword {
			http.Error(w, "who are you", http.StatusUnauthorized)
			return
		}
		if s.readOnly.Load() && r.Method != "GET" && r.Method != "PROPFIND" && r.Method != "HEAD" {
			http.Error(w, "read only", http.StatusForbidden)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) write(t *testing.T, name, data string) {
	t.Helper()
	f, err := s.fs.OpenFile(context.Background(), name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte(data))
	f.Close()
}

func (s *server) read(t *testing.T, name string) string {
	t.Helper()
	f, err := s.fs.OpenFile(context.Background(), name, os.O_RDONLY, 0)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	defer f.Close()
	var b bytes.Buffer
	b.ReadFrom(f)
	return b.String()
}

func newFS(t *testing.T, s *server) *FS {
	t.Helper()
	c, err := NewClient(s.URL+"/", "tailsocks", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	fs := New(c, t.TempDir())
	fs.ShareDepth = 0 // the whole server is one share
	t.Cleanup(fs.Close)
	return fs
}

func names(entries []Entry) string {
	var all []string
	for _, e := range entries {
		n := e.Name
		if e.Dir {
			n += "/"
		}
		all = append(all, n)
	}
	sort.Strings(all)
	return strings.Join(all, " ")
}

func TestOnlyAnAddressOfThisComputerGetsThePassword(t *testing.T) {
	for _, bad := range []string{
		"https://127.0.0.1:1/", "http://192.168.1.5:20001/", "http://example.com:80/", "http://127.0.0.1/",
		"http://u:p@127.0.0.1:1/", "ftp://127.0.0.1:1/", "127.0.0.1:1",
	} {
		if _, err := NewClient(bad, "tailsocks", "x"); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	for _, good := range []string{"http://127.0.0.1:20001/", "http://[::1]:5/", "http://localhost:9/"} {
		if _, err := NewClient(good, "tailsocks", "x"); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
}

func TestPathsAreEscaped(t *testing.T) {
	c, _ := NewClient("http://127.0.0.1:1/", "u", "p")
	for in, want := range map[string]string{
		"/":             "http://127.0.0.1:1/",
		"":              "http://127.0.0.1:1/",
		"/a b/c#d?e%f":  "http://127.0.0.1:1/a%20b/c%23d%3Fe%25f",
		"/a/../../b":    "http://127.0.0.1:1/b",
		`\dir\file.txt`: "http://127.0.0.1:1/dir/file.txt",
		"/я/файл.txt":   "http://127.0.0.1:1/%D1%8F/%D1%84%D0%B0%D0%B9%D0%BB.txt",
		"/trailing/":    "http://127.0.0.1:1/trailing",
	} {
		if got := c.URL(in); got != want {
			t.Errorf("%q: %s, not %s", in, got, want)
		}
	}
}

func TestReadsFoldersAndFiles(t *testing.T) {
	s := newServer(t)
	s.fs.Mkdir(context.Background(), "/share", 0o755)
	s.fs.Mkdir(context.Background(), "/share/sub dir", 0o755)
	s.write(t, "/share/a.txt", "hello world")
	s.write(t, "/share/sub dir/я.txt", "x")
	fs := newFS(t, s)

	root, err := fs.Readdir("/")
	if err != nil || names(root) != "share/" {
		t.Fatalf("root: %q %v", names(root), err)
	}
	list, err := fs.Readdir("/share")
	if err != nil || names(list) != "a.txt sub dir/" {
		t.Fatalf("share: %q %v", names(list), err)
	}
	inner, err := fs.Readdir("/share/sub dir")
	if err != nil || names(inner) != "я.txt" {
		t.Fatalf("sub dir: %q %v", names(inner), err)
	}
	e, err := fs.Getattr("/share/a.txt")
	if err != nil || e.Dir || e.Size != 11 || e.Modified.IsZero() {
		t.Fatalf("a.txt: %+v %v", e, err)
	}
	if _, err := fs.Getattr("/share/none"); ErrnoOf(err) != ENOENT {
		t.Fatalf("a missing file: %v", err)
	}
	if _, err := fs.Readdir("/share/a.txt"); ErrnoOf(err) != ENOTDIR {
		t.Fatalf("a file as a folder: %v", err)
	}
	if _, err := fs.Open("/share", false, false); ErrnoOf(err) != EISDIR {
		t.Fatalf("a folder as a file: %v", err)
	}

	fh, err := fs.Open("/share/a.txt", false, false)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 5)
	if n, err := fs.Read(fh, buf, 6); err != nil || string(buf[:n]) != "world" {
		t.Fatalf("read %q %v", buf[:n], err)
	}
	if n, err := fs.Read(fh, buf, 9); err != nil || string(buf[:n]) != "ld" {
		t.Fatalf("read at the end %q %v", buf[:n], err)
	}
	if n, err := fs.Read(fh, buf, 100); err != nil || n != 0 {
		t.Fatalf("read after the end %d %v", n, err)
	}
	if err := fs.Release(fh); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Read(fh, buf, 0); ErrnoOf(err) != EINVAL {
		t.Fatalf("a closed handle: %v", err)
	}
}

// Explorer asks again and again. A change made here is seen at once.
func TestAnswersAreKeptBrieflyAndDroppedAfterAChange(t *testing.T) {
	s := newServer(t)
	s.write(t, "/a.txt", "1")
	fs := newFS(t, s)
	now := time.Unix(1000, 0)
	fs.now = func() time.Time { return now }

	fs.Readdir("/")
	fs.Getattr("/a.txt")
	fs.Getattr("/none")
	before := s.requests.Load()
	for range 5 {
		fs.Readdir("/")
		fs.Getattr("/a.txt")
		fs.Getattr("/none")
	}
	if s.requests.Load() != before {
		t.Fatalf("asked %d times more", s.requests.Load()-before)
	}
	if err := fs.Mkdir("/new"); err != nil {
		t.Fatal(err)
	}
	if list, _ := fs.Readdir("/"); names(list) != "a.txt new/" {
		t.Fatalf("after mkdir: %q", names(list))
	}
	s.write(t, "/b.txt", "from elsewhere")
	if list, _ := fs.Readdir("/"); strings.Contains(names(list), "b.txt") {
		t.Fatal("not kept")
	}
	now = now.Add(cacheFor)
	if list, _ := fs.Readdir("/"); !strings.Contains(names(list), "b.txt") {
		t.Fatalf("kept too long: %q", names(list))
	}
}

func TestWritesAreSentWholeOnFlushAndClose(t *testing.T) {
	s := newServer(t)
	s.write(t, "/a.txt", "hello world")
	fs := newFS(t, s)

	fh, err := fs.Open("/a.txt", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := fs.Write(fh, []byte("WORLD!"), 6); err != nil || n != 6 {
		t.Fatalf("write %d %v", n, err)
	}
	if got := s.read(t, "/a.txt"); got != "hello world" {
		t.Fatalf("sent too early: %q", got)
	}
	if e, _ := fs.Getattr("/a.txt"); e.Size != 12 {
		t.Fatalf("the size of an open file: %d", e.Size)
	}
	buf := make([]byte, 20)
	if n, _ := fs.Read(fh, buf, 0); string(buf[:n]) != "hello WORLD!" {
		t.Fatalf("read back %q", buf[:n])
	}
	if err := fs.Flush(fh); err != nil {
		t.Fatal(err)
	}
	if got := s.read(t, "/a.txt"); got != "hello WORLD!" {
		t.Fatalf("after flush: %q", got)
	}
	before := s.requests.Load()
	if err := fs.Release(fh); err != nil || s.requests.Load() != before {
		t.Fatalf("sent twice: %v", err)
	}

	fh, err = fs.Create("/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.read(t, "/new.txt"); got != "" {
		t.Fatalf("not made at once: %q", got)
	}
	fs.Write(fh, []byte("abc"), 0)
	if err := fs.Release(fh); err != nil || s.read(t, "/new.txt") != "abc" {
		t.Fatalf("new: %q %v", s.read(t, "/new.txt"), err)
	}

	fh, _ = fs.Open("/a.txt", true, true)
	fs.Write(fh, []byte("x"), 0)
	fs.Release(fh)
	if got := s.read(t, "/a.txt"); got != "x" {
		t.Fatalf("truncated: %q", got)
	}

	if err := fs.Truncate("/new.txt", 2, 0); err != nil || s.read(t, "/new.txt") != "ab" {
		t.Fatalf("truncate: %q %v", s.read(t, "/new.txt"), err)
	}
	if err := fs.Truncate("/new.txt", 0, 0); err != nil || s.read(t, "/new.txt") != "" {
		t.Fatalf("truncate to 0: %q %v", s.read(t, "/new.txt"), err)
	}
	entries, _ := os.ReadDir(fs.tmp)
	if len(entries) != 0 {
		t.Fatalf("temporary files stay: %v", entries)
	}
}

func TestDeletesAndRenames(t *testing.T) {
	s := newServer(t)
	s.fs.Mkdir(context.Background(), "/d", 0o755)
	s.write(t, "/d/a.txt", "a")
	s.write(t, "/b.txt", "b")
	fs := newFS(t, s)

	if err := fs.Rmdir("/d"); ErrnoOf(err) != ENOTEMPTY {
		t.Fatalf("a full folder: %v", err)
	}
	if err := fs.Unlink("/d"); ErrnoOf(err) != EISDIR {
		t.Fatalf("unlink of a folder: %v", err)
	}
	fh, _ := fs.Open("/b.txt", true, false)
	fs.Write(fh, []byte("B"), 0)
	if err := fs.Rename("/b.txt", "/d/c.txt"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Release(fh); err != nil || s.read(t, "/d/c.txt") != "B" {
		t.Fatalf("an open file that was moved: %q %v", s.read(t, "/d/c.txt"), err)
	}
	if err := fs.Rename("/d/c.txt", "/d/a.txt"); err != nil || s.read(t, "/d/a.txt") != "B" {
		t.Fatalf("replaced: %q %v", s.read(t, "/d/a.txt"), err)
	}
	if err := fs.Unlink("/d/a.txt"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Rmdir("/d"); err != nil {
		t.Fatal(err)
	}
	if list, _ := fs.Readdir("/"); names(list) != "" {
		t.Fatalf("left: %q", names(list))
	}
	if err := fs.Rmdir("/"); ErrnoOf(err) != EBUSY {
		t.Fatalf("the root: %v", err)
	}
}

func TestErrorsOfTheServerAreKept(t *testing.T) {
	s := newServer(t)
	s.write(t, "/a.txt", "a")
	fs := newFS(t, s)
	var failures []string
	fs.Failed = func(op, p string, err error) { failures = append(failures, op+" "+p+": "+err.Error()) }

	// The share became read-only after the probe said it was not.
	if fs.ReadOnly("/a.txt") {
		t.Fatal("read-only too early")
	}
	s.readOnly.Store(true)
	fh, err := fs.Open("/a.txt", true, false)
	if err != nil {
		t.Fatal(err)
	}
	fs.Write(fh, []byte("b"), 0)
	err = fs.Flush(fh)
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusForbidden || ErrnoOf(err) != EACCES {
		t.Fatalf("a write that is refused: %v", err)
	}
	if !fs.ReadOnly("/a.txt") {
		t.Fatal("a 403 did not make the share read-only")
	}
	if err := fs.Release(fh); ErrnoOf(err) != EACCES {
		t.Fatalf("release after a failed flush: %v", err)
	}
	if len(failures) != 2 || !strings.HasPrefix(failures[0], "write /a.txt: PUT /a.txt: 403") {
		t.Fatalf("failures: %q", failures)
	}
	if got := s.read(t, "/a.txt"); got != "a" {
		t.Fatalf("changed: %q", got)
	}

	c, _ := NewClient(s.URL+"/", "tailsocks", "wrong")
	if _, err := c.Stat("/"); ErrnoOf(err) != EACCES || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a wrong password: %v", err)
	}
	if _, err := c.CanWrite("/"); err == nil {
		t.Fatal("a wrong password is not an answer about the share")
	}
	s.Close()
	if _, err := New(c, t.TempDir()).Getattr("/x"); ErrnoOf(err) != EIO {
		t.Fatalf("no server: %v", err)
	}
}

func TestOnlyChildrenAreListed(t *testing.T) {
	const body = `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:">
<D:response><D:href>/s/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>
<D:response><D:href>http://127.0.0.1:1/s/a%20b.txt</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>5</D:getcontentlength><D:getlastmodified>Mon, 02 Jan 2006 15:04:05 GMT</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>
<D:response><D:href>/s/x/y</D:href><D:propstat><D:prop><D:resourcetype/></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>
<D:response><D:href>/other/z</D:href><D:propstat><D:prop><D:resourcetype/></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>
<D:response><D:href>/s/gone</D:href><D:propstat><D:prop/><D:status>HTTP/1.1 404 Not Found</D:status></D:propstat></D:response>
</D:multistatus>`
	self, children, err := ParseMultistatus(strings.NewReader(body), "/s")
	if err != nil || self == nil || !self.Dir {
		t.Fatalf("%+v %v", self, err)
	}
	if len(children) != 1 || children[0].Name != "a b.txt" || children[0].Size != 5 || children[0].Modified.Year() != 2006 {
		t.Fatalf("%+v", children)
	}
}

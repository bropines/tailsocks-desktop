package davfs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

// taildrive is a server like tailscaled's Taildrive behind the proxy:
// /tailnet/device/share/…, where a read-only share refuses every method that
// writes with 403 before it looks at anything else, as remote_impl.go does.
type taildrive struct {
	*httptest.Server
	fs       webdav.FileSystem
	readOnly map[string]bool // by share name
	putFails atomic.Int32    // the code of every PUT, if not 0
	offline  atomic.Bool     // the device does not answer: 502

	mu   sync.Mutex
	seen []string // "METHOD path code"
}

var writeMethods = map[string]bool{
	"PUT": true, "POST": true, "COPY": true, "LOCK": true, "UNLOCK": true, "MKCOL": true, "MOVE": true,
	"PROPPATCH": true, "DELETE": true,
}

type recorder struct {
	http.ResponseWriter
	code int
}

func (r *recorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.code == 0 {
		r.code = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func newTaildrive(t *testing.T) *taildrive {
	t.Helper()
	d := &taildrive{fs: webdav.NewMemFS(), readOnly: map[string]bool{"ro": true, "rw": false}}
	ctx := context.Background()
	for _, dir := range []string{"/tn", "/tn/dev", "/tn/dev/ro", "/tn/dev/rw", "/tn/dev/ro/sub"} {
		if err := d.fs.Mkdir(ctx, dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{"/tn/dev/ro/a.txt": "ro-a", "/tn/dev/rw/a.txt": "rw-a", "/tn/dev/rw/b.txt": "rw-b"} {
		f, _ := d.fs.OpenFile(ctx, name, os.O_CREATE|os.O_WRONLY, 0o644)
		f.Write([]byte(data))
		f.Close()
	}
	dav := &webdav.Handler{FileSystem: d.fs, LockSystem: webdav.NewMemLS()}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &recorder{ResponseWriter: w}
		defer func() {
			d.mu.Lock()
			d.seen = append(d.seen, r.Method+" "+r.URL.Path+" "+http.StatusText(rec.code))
			d.mu.Unlock()
		}()
		if user, password, ok := r.BasicAuth(); !ok || user != "tailsocks" || password != testPassword {
			http.Error(rec, "who are you", http.StatusUnauthorized)
			return
		}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 3 && d.offline.Load() {
			http.Error(rec, "the device does not answer", http.StatusBadGateway)
			return
		}
		d.mu.Lock()
		readOnly := len(parts) < 3 || d.readOnly[parts[2]]
		d.mu.Unlock()
		if writeMethods[r.Method] && readOnly {
			http.Error(rec, "permission denied", http.StatusForbidden)
			return
		}
		if code := d.putFails.Load(); code != 0 && r.Method == http.MethodPut {
			http.Error(rec, "no", int(code))
			return
		}
		dav.ServeHTTP(rec, r)
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *taildrive) read(name string) string {
	f, err := d.fs.OpenFile(context.Background(), name, os.O_RDONLY, 0)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	defer f.Close()
	var b strings.Builder
	buf := make([]byte, 64)
	for {
		n, err := f.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return b.String()
		}
	}
}

// requests are those whose method is one of these.
func (d *taildrive) requests(methods ...string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, line := range d.seen {
		for _, m := range methods {
			if strings.HasPrefix(line, m+" ") {
				out = append(out, line)
			}
		}
	}
	return out
}

func newTaildriveFS(t *testing.T, d *taildrive) (*FS, *[]string) {
	t.Helper()
	c, err := NewClient(d.URL+"/", "tailsocks", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	fs := New(c, t.TempDir()) // TaildriveDepth
	t.Cleanup(fs.Close)
	var mu sync.Mutex
	failures := &[]string{}
	fs.Failed = func(op, p string, err error) {
		mu.Lock()
		*failures = append(*failures, op+" "+p+": "+err.Error())
		mu.Unlock()
	}
	return fs, failures
}

// The PC run: on a read-only share, delete and overwrite said "done" while the
// server answered 403 and kept the file. Now each is refused where the
// program gets the error, and nothing that writes is even sent.
func TestAReadOnlyShareRefusesChangesBeforeTheyAreMade(t *testing.T) {
	d := newTaildrive(t)
	fs, failures := newTaildriveFS(t, d)

	for p, want := range map[string]bool{
		"/": true, "/tn": true, "/tn/dev": true, // made by tailscaled
		"/tn/dev/ro": true, "/tn/dev/ro/a.txt": true, "/tn/dev/ro/sub": true,
		"/tn/dev/rw": false, "/tn/dev/rw/a.txt": false,
	} {
		e, err := fs.Getattr(p)
		if err != nil || e.ReadOnly != want {
			t.Errorf("%s: read-only %v, %v", p, e.ReadOnly, err)
		}
	}
	shares, err := fs.Readdir("/tn/dev")
	if err != nil || len(shares) != 2 {
		t.Fatalf("shares: %+v %v", shares, err)
	}
	for _, e := range shares {
		if e.ReadOnly != (e.Name == "ro") {
			t.Errorf("listed share %s: read-only %v", e.Name, e.ReadOnly)
		}
	}
	files, _ := fs.Readdir("/tn/dev/ro")
	for _, e := range files {
		if !e.ReadOnly {
			t.Errorf("listed %s is not read-only", e.Name)
		}
	}

	// Reading works.
	fh, err := fs.Open("/tn/dev/ro/a.txt", false, false)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 10)
	if n, err := fs.Read(fh, buf, 0); err != nil || string(buf[:n]) != "ro-a" {
		t.Fatalf("read %q %v", buf[:n], err)
	}
	if _, err := fs.Write(fh, []byte("x"), 0); ErrnoOf(err) != EACCES {
		t.Fatalf("write to a handle opened for reading: %v", err)
	}
	if err := fs.Truncate("", 0, fh); ErrnoOf(err) != EACCES {
		t.Fatalf("truncate of an open file: %v", err)
	}
	if err := fs.Release(fh); err != nil {
		t.Fatal(err)
	}

	const f = "/tn/dev/ro/a.txt"
	refused := map[string]error{}
	_, refused["open for writing"] = fs.Open(f, true, false)
	_, refused["overwrite"] = fs.Open(f, true, true)
	_, refused["create"] = fs.Create("/tn/dev/ro/new.txt")
	refused["truncate"] = fs.Truncate(f, 0, 0)
	refused["truncate to 1"] = fs.Truncate(f, 1, 0)
	refused["access to delete"] = fs.Access(f, false, true)
	refused["access to write"] = fs.Access(f, true, false)
	refused["unlink"] = fs.Unlink(f)
	refused["rmdir"] = fs.Rmdir("/tn/dev/ro/sub")
	refused["mkdir"] = fs.Mkdir("/tn/dev/ro/new")
	refused["rename in"] = fs.Rename(f, "/tn/dev/ro/b.txt")
	refused["rename out"] = fs.Rename(f, "/tn/dev/rw/c.txt")
	refused["rename into"] = fs.Rename("/tn/dev/rw/a.txt", "/tn/dev/ro/c.txt")
	refused["mkdir above the shares"] = fs.Mkdir("/tn/dev/new")
	refused["create above the shares"] = func() error { _, err := fs.Create("/tn/x.txt"); return err }()
	for what, err := range refused {
		if ErrnoOf(err) != EACCES {
			t.Errorf("%s: %v, not access denied", what, err)
		}
	}
	if err := fs.Access(f, false, false); err != nil {
		t.Errorf("access to read: %v", err)
	}
	if sent := d.requests("PUT", "DELETE", "MOVE", "MKCOL", "COPY"); len(sent) != 0 {
		t.Errorf("sent: %q", sent)
	}
	if got := d.read(f); got != "ro-a" {
		t.Errorf("changed: %q", got)
	}
	if got := d.read("/tn/dev/rw/a.txt"); got != "rw-a" {
		t.Errorf("rw changed: %q", got)
	}
	if len(*failures) != 0 {
		t.Errorf("refused here, not failures of the server: %q", *failures)
	}
	// One question per share, and it changed nothing.
	probes := d.requests("PROPPATCH")
	if strings.Join(probes, "|") != "PROPPATCH /tn/dev/ro Forbidden|PROPPATCH /tn/dev/rw Precondition Failed" &&
		strings.Join(probes, "|") != "PROPPATCH /tn/dev/rw Precondition Failed|PROPPATCH /tn/dev/ro Forbidden" {
		t.Errorf("probes: %q", probes)
	}
}

// A read-write share: what changes is checked or sent where its error still
// reaches the program, and every failure of the server is told.
func TestAReadWriteShareReturnsErrorsWhereTheProgramSeesThem(t *testing.T) {
	d := newTaildrive(t)
	fs, failures := newTaildriveFS(t, d)
	const a, b = "/tn/dev/rw/a.txt", "/tn/dev/rw/b.txt"

	// Overwrite, as Notepad saves: sent on flush, before the file is closed.
	fh, err := fs.Open(a, true, true)
	if err != nil {
		t.Fatal(err)
	}
	fs.Write(fh, []byte("new"), 0)
	if _, unsent := fs.Busy(); len(unsent) != 1 || unsent[0] != a {
		t.Fatalf("unsent: %q", unsent)
	}
	if err := fs.Flush(fh); err != nil || d.read(a) != "new" {
		t.Fatalf("flush: %q %v", d.read(a), err)
	}
	if _, unsent := fs.Busy(); len(unsent) != 0 {
		t.Fatalf("still unsent: %q", unsent)
	}
	before := len(d.requests("PUT"))
	if err := fs.Release(fh); err != nil || len(d.requests("PUT")) != before {
		t.Fatalf("sent again on close: %v", err)
	}

	// The server refuses the data: the flush says so, and so does Release.
	d.putFails.Store(http.StatusInsufficientStorage)
	fh, _ = fs.Open(a, true, true)
	fs.Write(fh, []byte("lost?"), 0)
	if err := fs.Flush(fh); ErrnoOf(err) != ENOSPC {
		t.Fatalf("a refused flush: %v", err)
	}
	if _, unsent := fs.Busy(); len(unsent) != 1 {
		t.Fatal("a failed flush is not unsent any more")
	}
	if err := fs.Release(fh); ErrnoOf(err) != ENOSPC {
		t.Fatalf("a refused release: %v", err)
	}
	if d.read(a) != "new" || len(*failures) != 2 || !strings.Contains((*failures)[1], "507") {
		t.Fatalf("%q %q", d.read(a), *failures)
	}
	if fs.ReadOnly(a) {
		t.Fatal("507 is not read-only")
	}
	d.putFails.Store(0)

	// A failed flush is sent once more when the file is closed.
	d.putFails.Store(http.StatusBadGateway)
	fh, _ = fs.Open(b, true, true)
	fs.Write(fh, []byte("second try"), 0)
	if err := fs.Flush(fh); ErrnoOf(err) != EIO {
		t.Fatalf("flush: %v", err)
	}
	d.putFails.Store(0)
	if err := fs.Release(fh); err != nil || d.read(b) != "second try" {
		t.Fatalf("release: %q %v", d.read(b), err)
	}

	// Delete: checked first, where the error reaches the program.
	if err := fs.Access(b, false, true); err != nil {
		t.Fatalf("may be deleted: %v", err)
	}
	if err := fs.Access("/tn/dev/rw/none", false, true); ErrnoOf(err) != ENOENT {
		t.Fatalf("a missing file: %v", err)
	}
	d.offline.Store(true)
	if err := fs.Access(b, false, true); ErrnoOf(err) != EIO {
		t.Fatalf("an offline device: %v", err)
	}
	n := len(*failures)
	if err := fs.Unlink(b); err == nil {
		t.Fatal("an offline device deleted it")
	}
	d.offline.Store(false)
	if len(*failures) != n+1 {
		t.Fatalf("a delete that failed was not told: %q", *failures)
	}
	if err := fs.Unlink(b); err != nil || !strings.HasPrefix(d.read(b), "<") {
		t.Fatalf("unlink: %v %q", err, d.read(b))
	}
}

// What the share allows is not known while the device does not answer: the
// server decides then, and it is asked again soon.
func TestUnknownRightsAreAskedAgain(t *testing.T) {
	d := newTaildrive(t)
	fs, _ := newTaildriveFS(t, d)
	now := time.Unix(1000, 0)
	fs.now = func() time.Time { return now }
	d.offline.Store(true)
	if fs.ReadOnly("/tn/dev/ro/a.txt") {
		t.Fatal("unknown is not read-only")
	}
	d.offline.Store(false)
	if fs.ReadOnly("/tn/dev/ro/a.txt") {
		t.Fatal("kept too briefly")
	}
	now = now.Add(cacheFor)
	if !fs.ReadOnly("/tn/dev/ro/a.txt") {
		t.Fatal("not asked again")
	}
	if fs.ReadOnly("/tn/dev/rw/a.txt") {
		t.Fatal("known read-write")
	}
	d.mu.Lock()
	d.readOnly["rw"] = true // the grant changed; asked again after a minute
	d.mu.Unlock()
	now = now.Add(cacheFor)
	if fs.ReadOnly("/tn/dev/rw/a.txt") {
		t.Fatal("asked again too early")
	}
	now = now.Add(rightsFor)
	if !fs.ReadOnly("/tn/dev/rw/a.txt") {
		t.Fatal("a known answer is kept too long")
	}
}

func TestOpenFilesAreWaitedFor(t *testing.T) {
	d := newTaildrive(t)
	fs, _ := newTaildriveFS(t, d)
	fh, _ := fs.Open("/tn/dev/rw/a.txt", true, false)
	fs.Write(fh, []byte("x"), 0)
	open, unsent := fs.WaitIdle(50 * time.Millisecond)
	if len(open) != 1 || len(unsent) != 1 {
		t.Fatalf("%q %q", open, unsent)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		fs.Release(fh)
	}()
	if open, unsent := fs.WaitIdle(5 * time.Second); len(open) != 0 || len(unsent) != 0 {
		t.Fatalf("%q %q", open, unsent)
	}
	if got := d.read("/tn/dev/rw/a.txt"); got != "xw-a" {
		t.Fatalf("not sent before it was idle: %q", got)
	}
}

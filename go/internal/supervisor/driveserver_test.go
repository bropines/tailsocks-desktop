package supervisor

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/tailscale/xnet/webdav"
)

var turnOff = protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareTurnOff}}

// ask sends any request, as tailscaled would. The path begins with the share.
func (f *fakeSharer) ask(method, path string, body io.Reader, header ...string) (int, string, error) {
	f.t.Helper()
	var addr string
	f.set(func() { addr = f.addr })
	token, socket, _ := strings.Cut(addr, "|")
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return ipc.Dial(ctx, socket)
	}}
	r, err := http.NewRequest(method, "http://layer/"+token+path, body)
	if err != nil {
		f.t.Fatal(err)
	}
	for n := 0; n < len(header); n += 2 {
		r.Header.Set(header[n], header[n+1])
	}
	res, err := tr.RoundTrip(r)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, string(b), err
}

// waitUntil is for what another goroutine does.
func waitUntil(t *testing.T, what string, ready func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ready(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never came: %s", what)
		}
	}
}

func countFiles(t *testing.T, dir string) (files int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files++
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A change of another device ends with the access to the folder.
func TestShareEndsWhatOthersDo(t *testing.T) {
	integ.Need(t)
	const files = 3000
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	for _, tt := range []struct {
		method, what string
		end          func(f *fakeSharer) error
		begun        func(old, new int) bool
	}{
		{"DELETE", "off", func(f *fakeSharer) error { return f.i.DriveShareApply(t.Context(), turnOff) },
			func(old, _ int) bool { return old < files }},
		{"COPY", "remove", func(f *fakeSharer) error { return f.i.DriveShareApply(t.Context(), remove) },
			func(_, new int) bool { return new > 0 }},
		{"COPY", "the end of the account", func(f *fakeSharer) error {
			f.i.share.mu.Lock()
			defer f.i.share.mu.Unlock()
			return f.i.closeShares()
		}, func(_, new int) bool { return new > 0 }},
	} {
		f := newFakeSharer(t)
		f.i.share.wait = 20 * time.Second // it ends by itself, and not because of this
		from, to := filepath.Join(f.docs, "many"), filepath.Join(f.docs, "new")
		for n := range files {
			dir := filepath.Join(from, fmt.Sprint(n%10))
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(n)), []byte("text"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.apply(f.add("docs")); err != nil {
			t.Fatal(err)
		}
		answered := make(chan error, 1)
		go func() {
			code, _, err := f.ask(tt.method, "/docs/many", nil, "Destination", "/new")
			if err == nil {
				err = fmt.Errorf("the answer is %d", code)
			} else {
				err = nil
			}
			answered <- err
		}()
		waitUntil(t, "the "+tt.method, func() bool { return tt.begun(countFiles(t, from), countFiles(t, to)) })
		if err := tt.end(f); err != nil {
			t.Errorf("%s during a %s: %v", tt.what, tt.method, err)
		}
		// Nothing may change from here on.
		old, new := countFiles(t, from), countFiles(t, to)
		if err := <-answered; err != nil {
			t.Errorf("%s during a %s: %v", tt.what, tt.method, err)
		}
		if f.i.share.server.Load() != nil && tt.what != "remove" {
			t.Errorf("%s during a %s: the server is still there", tt.what, tt.method)
		}
		if old == 0 && tt.method == "DELETE" || new == files {
			t.Errorf("%s during a %s: it was finished, with %d old and %d new files", tt.what, tt.method, old, new)
		}
		for range 20 {
			time.Sleep(5 * time.Millisecond)
			if o, n := countFiles(t, from), countFiles(t, to); o != old || n != new {
				t.Errorf("%s during a %s: %d and %d files, and then %d and %d", tt.what, tt.method, old, new, o, n)
				break
			}
		}
	}
}

// hungFolder is on a drive that does not answer.
type hungFolder struct {
	webdav.FileSystem
	entered chan struct{}
	answer  chan struct{}
}

func (h *hungFolder) RemoveAll(context.Context, string) error {
	h.entered <- struct{}{}
	<-h.answer
	return nil
}

func TestShareSaysThatAChangeStillRuns(t *testing.T) {
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	for what, end := range map[string]func(f *fakeSharer) error{
		"off":    func(f *fakeSharer) error { return f.i.DriveShareApply(t.Context(), turnOff) },
		"remove": func(f *fakeSharer) error { return f.i.DriveShareApply(t.Context(), remove) },
		"the end of the account": func(f *fakeSharer) error {
			ended, cancel := context.WithCancel(t.Context())
			cancel()
			f.i.shareLoop(ended)
			return shareError(protocol.CodeDriveRunning, "there is nobody to tell")
		},
	} {
		f := newFakeSharer(t)
		f.i.share.wait = 20 * time.Millisecond
		for _, name := range []string{"docs", "papers"} {
			if err := f.apply(f.add(name)); err != nil {
				t.Fatal(err)
			}
		}
		server := f.i.share.server.Load()
		hung := &hungFolder{webdav.Dir(f.docs), make(chan struct{}), make(chan struct{})}
		server.files.LockShares()
		server.files.AddShareFSLocked("docs", hung)
		server.files.UnlockShares()
		go f.ask("DELETE", "/docs/a.txt", nil)
		<-hung.entered

		err := end(f)
		late := f.i.share.server.Load() == server && server.late.Load()
		if code(err) != protocol.CodeDriveRunning || !late {
			t.Errorf("%s: %v, and the server is known to run: %v", what, err, late)
			close(hung.answer) // below this it would wait for its end
			continue
		}
		f.i.share.mu.Lock()
		f.i.share.follows = true
		f.i.share.mu.Unlock()
		for range 2 {
			f.want(what, protocol.DriveShareRunning)
			if v := f.i.DriveShares(t.Context(), false); v.Problem != protocol.DriveShareRunning || !strings.Contains(v.Reason, "may still change files") {
				t.Errorf("%s: the list says %q: %s", what, v.Problem, v.Reason)
			}
			// No other server may hide it, also not after another try.
			if _, err := f.i.DriveSharePlan(t.Context(), f.add("new")); code(err) != protocol.CodeDriveBlocked {
				t.Errorf("%s: there is a plan: %v", what, err)
			}
			if err := f.i.syncShares(t.Context()); (err == nil) != (what == "off") {
				t.Errorf("%s: another try: %v", what, err)
			}
			if f.i.share.server.Load() != server {
				t.Errorf("%s: there is another server", what)
			}
		}
		select {
		case <-f.i.share.kick:
		default:
		}
		changed := make(chan struct{}, 100)
		f.i.cfg.OnChange = func() { changed <- struct{}{} }
		close(hung.answer)
		<-changed
		<-f.i.share.kick
		if s := f.i.View().Sharing; s.Problem == protocol.DriveShareRunning {
			t.Errorf("%s: it has ended, but the snapshot says %+v", what, s)
		}
		if err := f.i.syncShares(t.Context()); err != nil {
			t.Error(err)
		}
		f.want(what+", after its end", "", map[string][]string{
			"off": nil, "remove": {"papers"}, "the end of the account": {"docs", "papers"},
		}[what]...)
	}
}

// slowListener is a pipe of Windows that does not close.
type slowListener struct {
	net.Listener
	open   atomic.Int32 // connections
	closed chan int32   // how many were open when Close was called
	answer chan struct{}
}

type countedConn struct {
	net.Conn
	open *atomic.Int32
	once atomic.Bool
}

func (c *countedConn) Close() error {
	if !c.once.Swap(true) {
		defer c.open.Add(-1)
	}
	return c.Conn.Close()
}

func (l *slowListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		l.open.Add(1)
		c = &countedConn{Conn: c, open: &l.open}
	}
	return c, err
}

func (l *slowListener) Close() error {
	select {
	case l.closed <- l.open.Load():
	default:
	}
	<-l.answer
	return l.Listener.Close()
}

func TestShareEndsConnectionsBeforeTheListener(t *testing.T) {
	f := newFakeSharer(t)
	f.i.share.wait = 20 * time.Millisecond
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	slow := &slowListener{Listener: ln, closed: make(chan int32, 1), answer: make(chan struct{})}
	s, err := newShareServer(slow, func(err error) { t.Errorf("it ended: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	f.i.share.server.Store(s)
	big := filepath.Join(f.docs, "big")
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, 1<<30); err != nil {
		t.Fatal(err)
	}
	s.files.LockShares()
	s.files.AddShareFSLocked("docs", f.i.share.keep.Dir(s.ctx, f.docs))
	s.files.UnlockShares()
	token, _, _ := strings.Cut(s.files.Addr(), "|")
	res, err := http.Get("http://" + ln.Addr().String() + "/" + token + "/docs/big")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err := io.CopyN(io.Discard, res.Body, 1<<20); err != nil {
		t.Fatal(err)
	}
	if err := f.i.DriveShareApply(t.Context(), turnOff); err != nil {
		t.Errorf("only the listener is still there: %v", err)
	}
	if open := <-slow.closed; open != 0 {
		t.Errorf("the listener was closed before %d connections", open)
	}
	if n, err := io.Copy(io.Discard, res.Body); err == nil {
		t.Errorf("after off, %d more bytes came, to the end", n)
	}
	if got := f.i.View().Sharing; got.Problem != protocol.DriveShareRunning || got.Reason != errStillListens.Error() {
		t.Errorf("the snapshot says %+v", got)
	}
	if err := f.i.closeShares(); !errors.Is(err, errStillListens) {
		t.Errorf("there could be another server: %v", err)
	}
	close(slow.answer)
	<-s.gone
}

// Off and remove end the access first, whatever somebody else waits for.
func TestShareClosesBeforeItWaits(t *testing.T) {
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	for what, p := range map[string]protocol.DriveShareApplyParams{"off": turnOff, "remove": remove} {
		f := newFakeSharer(t)
		if err := f.apply(f.add("docs")); err != nil {
			t.Fatal(err)
		}
		f.want(what, "", "docs")
		// An operation and a sync have their locks, and wait for tailscaled.
		server := f.i.share.server.Load()
		f.i.op.Lock()
		f.i.share.mu.Lock()
		result := make(chan error, 1)
		go func() { result <- f.i.DriveShareApply(t.Context(), p) }()
		select {
		case <-server.ctx.Done():
		case <-time.After(2 * time.Second):
			code, err := f.get("docs")
			t.Errorf("%s waits for a lock, and the folder is still served: %d, %v", what, code, err)
			f.i.share.mu.Unlock()
			f.i.op.Unlock()
			<-result
			continue
		}
		waitUntil(t, "the end of the access", func() bool { return f.i.View().Sharing.Served == 0 })
		if code, err := f.get("docs"); err == nil {
			t.Errorf("%s: it is still served: %d", what, code)
		}
		if what == "off" { // also its end needs none of them
			if err := <-result; err != nil {
				t.Error(err)
			}
		}
		waitUntil(t, "that "+what+" is saved", func() bool {
			s, err := f.i.readSharing()
			return err == nil && !s.agreed(driveShare{"docs", f.docs})
		})
		f.i.share.mu.Unlock()
		f.i.op.Unlock()
		if what != "off" {
			if err := <-result; err != nil {
				t.Error(err)
			}
		}
		f.want(what+", after it", "")
	}
}

// A sync or a yes that has begun before opens nothing after it.
func TestShareOpensNothingAfterOff(t *testing.T) {
	remove := protocol.DriveShareApplyParams{Change: protocol.DriveShareChange{Action: protocol.DriveShareRemove, Name: "docs"}}
	for _, p := range []protocol.DriveShareApplyParams{turnOff, remove} {
		for _, call := range []string{"GET status", "GET prefs", "PUT drive/fileserver-address", "PUT drive/shares"} {
			what := p.Change.Action + " during " + call
			f := newFakeSharer(t)
			if err := f.apply(f.add("docs")); err != nil {
				t.Fatal(err)
			}
			f.i.share.mu.Lock()
			f.i.closeShares()
			f.i.share.mu.Unlock()
			params := protocol.DriveShareApplyParams{Change: f.add("papers")}
			params.Token = f.plan(params.Change).Token
			var once atomic.Bool
			result := make(chan error, 1)
			f.set(func() {
				f.before = func(now string) {
					if now != call || once.Swap(true) {
						return
					}
					go func() { result <- f.i.DriveShareApply(context.Background(), p) }()
					waitUntil(t, what, func() bool { return f.i.share.closed.Load().off || f.i.share.closed.Load().names["docs"] })
					if call != "PUT drive/fileserver-address" {
						return
					}
					if code, err := f.get("docs"); err == nil && code == http.StatusOK {
						t.Errorf("%s: it is served", what)
					}
				}
			})
			if call == "PUT drive/shares" {
				if err := f.i.DriveShareApply(t.Context(), params); err == nil {
					t.Errorf("%s: no error", what)
				}
			} else if err := f.i.syncShares(t.Context()); err != nil && !errors.Is(err, errCut) &&
				call != "PUT drive/fileserver-address" {
				t.Errorf("%s: %v", what, err)
			}
			if code, err := f.get("docs"); err == nil && code == http.StatusOK {
				t.Errorf("%s: it is served after the sync", what)
			}
			if err := <-result; err != nil {
				t.Errorf("%s: %v", what, err)
			}
			f.i.syncShares(t.Context())
			if s := f.i.View().Sharing; s.Problem != "" || s.Served != 0 {
				t.Errorf("%s: %+v", what, s)
			}
			f.want(what, "")
		}
	}
}

func TestShareLimitsXML(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	long := bytes.Repeat([]byte(" "), xmlMost+1)
	for _, method := range []string{"PROPFIND", "PROPPATCH", "LOCK"} {
		for what, body := range map[string]io.Reader{
			"with its length":    bytes.NewReader(long),
			"without its length": struct{ io.Reader }{bytes.NewReader(long)},
		} {
			code, text, err := f.ask(method, "/docs/a.txt", body)
			if code != http.StatusRequestEntityTooLarge || !strings.Contains(text, "at most 1048576 bytes") {
				t.Errorf("%s %s: %d %s, %v", method, what, code, text, err)
			}
		}
	}
	// Usual ones work, and so does the longest one.
	const list = `<propfind xmlns="DAV:"><allprop/></propfind>`
	for _, body := range []string{"", list, strings.Repeat(" ", xmlMost-len(list)) + list} {
		code, text, err := f.ask("PROPFIND", "/docs/", strings.NewReader(body), "Depth", "1")
		if code != http.StatusMultiStatus || !strings.Contains(text, "/a.txt") {
			t.Errorf("%d bytes: %d %s, %v", len(body), code, text, err)
		}
		if err := xml.Unmarshal([]byte(text), new(struct{ XMLName xml.Name })); err != nil {
			t.Error(err)
		}
	}
	if code, text, err := f.ask("PUT", "/docs/long", bytes.NewReader(append(long, long...))); code != http.StatusCreated {
		t.Errorf("a long file: %d %s, %v", code, text, err)
	}
	if fi, err := os.Stat(filepath.Join(f.docs, "long")); err != nil || fi.Size() != 2*int64(len(long)) {
		t.Errorf("a long file: %v, %v", fi, err)
	}
}

// Go ends the program if the XML decoder needs more than 1 GB for its stack.
func TestShareSurvivesDeepXML(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ method, begin, deep string }{
		{"PROPFIND", `<propfind xmlns="DAV:"><x>`, "<a>"},
		{"PROPFIND", `<propfind xmlns="DAV:"><allprop>`, "<a>"},
		{"PROPFIND", "", "<a>"},
		{"PROPPATCH", `<propertyupdate xmlns="DAV:"><set><prop><x>`, "<a>"},
		{"PROPPATCH", `<propertyupdate xmlns="DAV:">`, "<set>"},
		{"LOCK", `<lockinfo xmlns="DAV:"><owner>`, "<a>"},
	} {
		body := tt.begin + strings.Repeat(tt.deep, (xmlMost-len(tt.begin))/len(tt.deep))
		answered, most := make(chan struct{}), make(chan uint64)
		go func() {
			var m runtime.MemStats
			var stack uint64
			for {
				runtime.ReadMemStats(&m)
				stack = max(stack, m.StackInuse)
				select {
				case <-answered:
					most <- stack
					return
				case <-time.After(time.Millisecond):
				}
			}
		}()
		code, _, err := f.ask(tt.method, "/docs/a.txt", strings.NewReader(body))
		close(answered)
		if code != http.StatusBadRequest || err != nil {
			t.Errorf("%s %s: %d, %v", tt.method, tt.begin, code, err)
		}
		t.Logf("%s %s: the stacks had up to %d MiB", tt.method, tt.begin, <-most>>20)
	}
}

// A list that the end has made incomplete must not look like a whole one.
func TestShareAnswersNothingAfterTheEnd(t *testing.T) {
	f := newFakeSharer(t)
	if err := f.apply(f.add("docs")); err != nil {
		t.Fatal(err)
	}
	s := f.i.share.server.Load()
	token, _, _ := strings.Cut(s.files.Addr(), "|")
	s.cancel() // it ends, but the connections are still there
	code, text, err := f.ask("PROPFIND", "/docs/", nil, "Depth", "1")
	if err == nil {
		t.Errorf("%d %s", code, text)
	}
	s.end()
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("a request came in after the end")
		}
	}()
	s.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/"+token+"/docs/a.txt", nil))
}

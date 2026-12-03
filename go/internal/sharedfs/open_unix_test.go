//go:build !windows

package sharedfs

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tailscale/xnet/webdav"
	"golang.org/x/sys/unix"
)

// untouched does something, and checks that it opens the pipe in no way.
// Somebody who waits for its other end makes it possible to open that.
func untouched(t *testing.T, what, pipe string, do func() error) {
	t.Helper()
	result := make(chan error, 1)
	go func() { result <- do() }()
	for {
		select {
		case err := <-result:
			if err == nil {
				t.Errorf("%s: no error", what)
			}
			return
		case <-time.After(time.Millisecond):
		}
		if f, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			t.Errorf("%s: it has opened the pipe", what)
			select { // it may have waited for the other end
			case <-result:
				f.Close()
			case <-time.After(50 * time.Millisecond): // it reads until that ends
				f.Close()
				<-result
			}
			return
		}
	}
}

func TestDirNeverOpensAPipe(t *testing.T) {
	p := newPlace(t)
	pipe := filepath.Join(p.docs, "pipe")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	p.link("pipe", filepath.Join(p.docs, "link"))
	dir := p.keep.Dir(ctx, p.docs)
	for what, do := range map[string]func() error{
		"read":           func() error { _, err := get(dir, "/pipe"); return err },
		"read a link":    func() error { _, err := get(dir, "/link"); return err },
		"a folder in it": func() error { return dir.Mkdir(ctx, "/pipe/new", 0o777) },
		"delete in it":   func() error { return dir.RemoveAll(ctx, "/pipe/new") },
		"move into it":   func() error { return dir.Rename(ctx, "/a.txt", "/pipe/new") },
		"share it":       func() error { _, err := p.keep.Look(pipe); return err },
	} {
		untouched(t, what, pipe, do)
	}

	// The server would read the beginning of each file without an extension.
	untouched(t, "a list", pipe, func() error {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("PROPFIND", "/", nil)
		r.Header.Set("Depth", "1")
		(&webdav.Handler{FileSystem: dir, LockSystem: webdav.NewMemLS()}).ServeHTTP(w, r)
		if w.Code != http.StatusMultiStatus || !strings.Contains(w.Body.String(), "/a.txt") {
			t.Errorf("a list: %d %s", w.Code, w.Body)
		}
		return errors.New("it has ended")
	})

	if err := dir.Rename(ctx, "/pipe", "/other"); err != nil {
		t.Errorf("a pipe can be moved: %v", err)
	}
	if err := dir.RemoveAll(ctx, "/other"); err != nil {
		t.Errorf("a pipe can be deleted: %v", err)
	}
}

// If it becomes a pipe after the first check, nothing waits either.
func TestOpenNeverWaits(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		f, err := openAtOnce(ctx, pipe, os.O_WRONLY)
		if err == nil {
			f.Close()
		}
		result <- err
	}()
	var err error
	select {
	case err = <-result:
	case <-time.After(2 * time.Second): // it waits, and gets what it waits for
		f, oerr := os.OpenFile(pipe, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if oerr != nil {
			t.Fatal(oerr)
		}
		defer f.Close()
		err = <-result
	}
	if !errors.Is(err, syscall.ENXIO) {
		t.Errorf("without a reader: %v", err)
	}
}

func TestDirServesOnlyFilesAndFolders(t *testing.T) {
	p := newPlace(t)
	for _, device := range []string{"null", "zero", "tty"} {
		p.link("/dev/"+device, filepath.Join(p.docs, device))
	}
	// The path of a socket must be short.
	short, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	ln, err := net.Listen("unix", filepath.Join(short, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	p.link(filepath.Join(short, "s"), filepath.Join(p.docs, "socket"))
	dir := p.keep.Dir(ctx, p.docs)
	for _, name := range []string{"/null", "/zero", "/tty", "/socket"} {
		for _, flag := range []int{os.O_RDONLY, os.O_RDWR | os.O_CREATE | os.O_TRUNC} {
			f, err := dir.OpenFile(ctx, name, flag, 0o666)
			if !errors.Is(err, errKind) && !errors.Is(err, os.ErrPermission) {
				t.Errorf("%s: %v", name, err)
			}
			if err == nil {
				f.Close()
			}
		}
	}
}

// What a slow file system does with a request must not depend on how the file
// was opened.
func TestOpenFilesWaitAsUsual(t *testing.T) {
	p := newPlace(t)
	for _, path := range []string{filepath.Join(p.docs, "a.txt"), p.docs} {
		f, err := open(ctx, path, os.O_RDONLY)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		err = withHandle(f, func(fd uintptr) error {
			flags, err := unix.FcntlInt(fd, unix.F_GETFL, 0)
			if flags&unix.O_NONBLOCK != 0 {
				t.Errorf("%s does not wait", path)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

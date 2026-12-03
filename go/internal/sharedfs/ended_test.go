package sharedfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/tailscale/xnet/webdav"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
)

// endsLater ends after it was asked a number of times, so always at the same
// place.
type endsLater struct {
	context.Context
	left atomic.Int64
}

func (c *endsLater) Err() error {
	if c.left.Add(-1) < 0 {
		return context.Canceled
	}
	return nil
}

func (p *place) count(dir string) (files int) {
	p.t.Helper()
	err := filepath.WalkDir(filepath.Join(p.docs, dir), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files++
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return files
}

// Both go through a folder, one in the WebDAV server and the other one here.
// With only one folder, all depends on the check for each entry: the one after
// the last entry is too late.
func TestDirEndsInTheMiddle(t *testing.T) {
	integ.Need(t)
	for _, folders := range []int{1, 3} {
		testDirEndsInTheMiddle(t, folders)
	}
}

func testDirEndsInTheMiddle(t *testing.T, folders int) {
	const files = 200 // all of a folder are read at once
	for _, tt := range []struct {
		method, left string
		stays        func(p *place) bool
	}{
		{"DELETE", "many", func(p *place) bool { return p.count("many") > 0 && p.count("many") < files }},
		{"COPY", "new", func(p *place) bool { return p.count("many") == files && p.count("new") > 0 && p.count("new") < files }},
	} {
		p := newPlace(t)
		for n := range files {
			p.write(filepath.Join(p.docs, "many", fmt.Sprint(n%folders), fmt.Sprint(n)), "text")
		}
		end := &endsLater{Context: ctx}
		end.left.Store(files / 2)
		h := &webdav.Handler{FileSystem: p.keep.Dir(end, p.docs), LockSystem: webdav.NewMemLS()}
		r := httptest.NewRequest(tt.method, "/many", nil)
		r.Header.Set("Destination", "/new")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < http.StatusBadRequest {
			t.Errorf("%s: %d", tt.method, w.Code)
		}
		if !tt.stays(p) {
			t.Errorf("%s in %d folders ended with %d files, and %d new ones", tt.method, folders, p.count("many"), p.count("new"))
		}
	}
}

func TestDirBeginsNothingAfterTheEnd(t *testing.T) {
	p := newPlace(t)
	end, cancel := context.WithCancel(ctx)
	dir := p.keep.Dir(end, p.docs)
	p.write(filepath.Join(p.docs, "b", "c.txt"), "fine")
	f, err := dir.OpenFile(ctx, "/a.txt", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	list, err := dir.OpenFile(ctx, "/", os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer list.Close()
	cancel()
	for what, do := range map[string]func() error{
		"read":   func() error { _, err := f.Read(make([]byte, 1)); return err },
		"write":  func() error { _, err := f.Write([]byte("x")); return err },
		"list":   func() error { _, err := list.Readdir(0); return err },
		"open":   func() error { _, err := get(dir, "/a.txt"); return err },
		"put":    func() error { return put(dir, "/a.txt", "x") },
		"create": func() error { return put(dir, "/new", "x") },
		"stat":   func() error { _, err := dir.Stat(ctx, "/a.txt"); return err },
		"mkdir":  func() error { return dir.Mkdir(ctx, "/new", 0o777) },
		"move":   func() error { return dir.Rename(ctx, "/a.txt", "/new") },
		"delete": func() error { return dir.RemoveAll(ctx, "/b") },
	} {
		// With an *os.PathError the WebDAV server would leave it out of a
		// list, as if it was deleted.
		if err := do(); !errors.Is(err, errEnded) || errors.As(err, new(*os.PathError)) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(p.docs, "a.txt")); string(b) != "fine" || p.count(".") != 2 {
		t.Errorf("something has changed: %q, %v", b, err)
	}
}

// A Rename can wait for another one, such as one that hangs.
func TestRenameStopsWaiting(t *testing.T) {
	p := newPlace(t)
	renames <- struct{}{}
	defer func() { <-renames }()
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if err := p.fs.Rename(gone, "/docs/a.txt", "/docs/b.txt"); !errors.Is(err, context.Canceled) {
		t.Errorf("the client has left: %v", err)
	}
	// It ends while it waits: the first two questions are before that.
	end, cancel := context.WithCancel(ctx)
	result := make(chan error)
	go func() { result <- p.keep.Dir(end, p.docs).Rename(ctx, "/a.txt", "/b.txt") }()
	cancel()
	if err := <-result; !errors.Is(err, errEnded) {
		t.Errorf("the server has ended: %v", err)
	}
}

// Like os.Root.RemoveAll.
func TestRemove(t *testing.T) {
	integ.Need(t)
	p := newPlace(t)
	for n := range 2*atOnce + 1 {
		p.write(filepath.Join(p.docs, "many", fmt.Sprint(n), "a"), "x")
	}
	p.link(filepath.Join(p.home, "Library"), filepath.Join(p.docs, "many", "1", "link"))
	p.link(filepath.Join(p.home, "nothing"), filepath.Join(p.docs, "many", "2", "link"))
	for _, name := range []string{"/docs/many", "/docs/many", "/docs/a.txt"} {
		if err := p.fs.RemoveAll(ctx, name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if files := p.count("."); files != 0 {
		t.Errorf("%d files are left", files)
	}
	if b, err := os.ReadFile(filepath.Join(p.home, "Library", "Support", "other.txt")); string(b) != "fine" {
		t.Errorf("what a link leads to: %q, %v", b, err)
	}
	p.unchanged("after it")
}

// A folder that was looked at is replaced by a link before it is opened. The
// link leads to something next to it that nobody has looked at.
func TestRemoveOpensOnlyWhatWasChecked(t *testing.T) {
	for what, change := range map[string]func(p *place, x string) error{
		"nothing": func(*place, string) error { return nil },
		"a link to the data folder next to it": func(p *place, x string) error {
			return errors.Join(os.Rename(x, x+"2"), os.Symlink(filepath.Base(p.data), x))
		},
		"another folder": func(p *place, x string) error {
			return errors.Join(os.Rename(x, x+"2"), os.Mkdir(x, 0o700))
		},
	} {
		p := newPlace(t)
		dir := filepath.Dir(p.data)
		x := filepath.Join(dir, "x")
		p.write(filepath.Join(x, "a"), "x")
		p.link("x", filepath.Join(dir, "can be made"))
		r, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		fi, err := r.Lstat("x")
		if err != nil {
			t.Fatal(err)
		}
		if err := change(p, x); err != nil {
			t.Fatal(err)
		}
		in, err := openSame(r, "x", fi)
		if err == nil {
			in.Close()
		}
		if (what == "nothing") != (err == nil) || err != nil && !errors.Is(err, errChanged) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

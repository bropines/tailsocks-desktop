package taildrive

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func code(err error) string {
	if p := new(Problem); errors.As(err, &p) {
		return p.Code
	}
	return fmt.Sprint(err)
}

// TestChangesWithTheCore goes through Taildrive's own code on both sides, so
// MOVE's Destination is rewritten as tailscaled does it.
func TestChangesWithTheCore(t *testing.T) {
	ro, rw := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(ro, "a.txt"), []byte("read only"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, root := coreWith(t, ro, rw), []string{"me@example.com"}
	ctx := t.Context()
	at := func(names ...string) []string { return append([]string{"nas", "rw"}, names...) }
	has := func(name string) string {
		b, err := os.ReadFile(filepath.Join(rw, name))
		if err != nil {
			return "missing"
		}
		return string(b)
	}

	if err := c.Mkdir(ctx, root, at("new")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(rw, "new")); err != nil || !fi.IsDir() {
		t.Fatalf("the folder was not made: %v", err)
	}
	if err := c.Mkdir(ctx, root, at("new")); code(err) != protocol.DriveExists {
		t.Errorf("mkdir of one that exists: %v", err)
	}
	if err := c.Mkdir(ctx, root, at("gone", "new")); code(err) != protocol.DriveNotFound {
		t.Errorf("mkdir without its parent: %v", err)
	}

	const content = "the content of a file"
	if err := c.Put(ctx, root, at("new", "f.txt"), strings.NewReader(content), int64(len(content))); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, root, at("empty"), strings.NewReader(""), 0); err != nil {
		t.Fatal(err)
	}
	if got := has("new/f.txt"); got != content {
		t.Errorf("put wrote %q", got)
	}
	for path, want := range map[string]bool{"new/f.txt": true, "new": true, "nothing": false} {
		if ok, err := c.Exists(ctx, root, at(strings.Split(path, "/")...)); ok != want || err != nil {
			t.Errorf("%s exists: %v, %v", path, ok, err)
		}
	}

	data, size, more, err := c.Read(ctx, root, at("new", "f.txt"), 3)
	if string(data) != content[:3] || size != int64(len(content)) || !more || err != nil {
		t.Errorf("read 3: %q of %d, more %v, %v", data, size, more, err)
	}
	data, size, more, err = c.Read(ctx, root, at("new", "f.txt"), protocol.DriveMaxRead)
	if string(data) != content || size != int64(len(content)) || more || err != nil {
		t.Errorf("read all: %q of %d, more %v, %v", data, size, more, err)
	}
	data, size, more, err = c.Read(ctx, root, at("empty"), 10)
	if len(data) != 0 || size != 0 || more || err != nil {
		t.Errorf("read an empty file: %q of %d, more %v, %v", data, size, more, err)
	}
	if _, _, _, err := c.Read(ctx, root, at("new"), 10); code(err) != protocol.DriveNotFile {
		t.Errorf("read a folder: %v", err)
	}
	if _, _, _, err := c.Read(ctx, root, at("new", "f.txt"), protocol.DriveMaxRead+1); !errors.Is(err, ErrLimit) {
		t.Errorf("read more than the limit: %v", err)
	}

	if err := c.Put(ctx, root, at("other.txt"), strings.NewReader("x"), 1); err != nil {
		t.Fatal(err)
	}
	if err := c.Move(ctx, root, at("new", "f.txt"), at("other.txt")); code(err) != protocol.DriveExists {
		t.Errorf("a move onto another file: %v", err)
	}
	if has("other.txt") != "x" || has("new/f.txt") != content {
		t.Error("a move replaced a file")
	}
	if err := c.Move(ctx, root, at("new", "f.txt"), at("g.txt")); err != nil {
		t.Fatal(err)
	}
	if has("g.txt") != content || has("new/f.txt") != "missing" {
		t.Error("the file was not moved")
	}
	if err := c.Move(ctx, root, at("new"), at("renamed")); err != nil {
		t.Fatal(err)
	}
	if err := c.Move(ctx, root, at("renamed"), at("renamed", "in")); !errors.Is(err, ErrPath) {
		t.Errorf("a folder into itself: %v", err)
	}
	if err := c.Move(ctx, root, at("g.txt"), []string{"nas", "docs", "g.txt"}); !errors.Is(err, ErrPath) {
		t.Errorf("into another share: %v", err)
	}

	for _, name := range []string{"g.txt", "renamed"} {
		if err := c.Delete(ctx, root, at(name)); err != nil {
			t.Errorf("delete %s: %v", name, err)
		}
		if _, err := os.Lstat(filepath.Join(rw, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there: %v", name, err)
		}
	}
	if err := c.Delete(ctx, root, at("gone")); code(err) != protocol.DriveNotFound {
		t.Errorf("delete one that is not there: %v", err)
	}

	// The device decides, and says why.
	readOnly := []string{"nas", "docs", "a.txt"}
	for what, err := range map[string]error{
		"mkdir":  c.Mkdir(ctx, root, []string{"nas", "docs", "x"}),
		"put":    c.Put(ctx, root, []string{"nas", "docs", "x"}, strings.NewReader("x"), 1),
		"delete": c.Delete(ctx, root, readOnly),
		"move":   c.Move(ctx, root, readOnly, []string{"nas", "docs", "b.txt"}),
	} {
		if p := new(Problem); !errors.As(err, &p) || p.Code != protocol.DriveDenied || !strings.Contains(p.Text, "403") {
			t.Errorf("%s in a read-only share: %v", what, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(ro, "a.txt")); string(b) != "read only" {
		t.Error("the read-only share was changed")
	}
	if data, _, _, err := c.Read(ctx, root, readOnly, 4); string(data) != "read" || err != nil {
		t.Errorf("read in a read-only share: %q, %v", data, err)
	}
}

func TestChangesRefuseNames(t *testing.T) {
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked++ }))
	defer server.Close()
	c, ctx := dialer(server.Listener.Addr().String()), t.Context()
	for _, path := range [][]string{nil, {"nas"}, {"nas", "docs"}, {"nas", "docs", ".."}, {"nas", "docs", "a."}, {"nas", "docs", "a/b"}} {
		errs := []error{
			c.Mkdir(ctx, nil, path),
			c.Delete(ctx, nil, path),
			c.Put(ctx, nil, path, bytes.NewReader(nil), 0),
			c.Move(ctx, nil, path, []string{"nas", "docs", "b"}),
			c.Move(ctx, nil, []string{"nas", "docs", "b"}, path),
		}
		_, _, _, err := c.Read(ctx, nil, path, 1)
		for n, err := range append(errs, err) {
			if !errors.Is(err, ErrPath) {
				t.Errorf("%q, call %d: %v", path, n, err)
			}
		}
	}
	if asked != 0 {
		t.Errorf("Taildrive was asked %d times", asked)
	}
}

// What a device answers in other ways.
func TestChangeAnswers(t *testing.T) {
	var answer http.HandlerFunc
	var got *http.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		answer(w, r)
	}))
	defer server.Close()
	c, ctx := dialer(server.Listener.Addr().String()), t.Context()
	from, to := []string{"nas", "docs", "a b"}, []string{"nas", "docs", "dir", "c#d"}

	answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPreconditionFailed) }
	if err := c.Move(ctx, []string{"t"}, from, to); code(err) != protocol.DriveExists {
		t.Errorf("412: %v", err)
	}
	if d := got.Header.Get("Destination"); d != "http://100.100.100.100:8080/t/nas/docs/dir/c%23d" || got.Header.Get("Overwrite") != "F" {
		t.Errorf("Destination %q, Overwrite %q", d, got.Header.Get("Overwrite"))
	}
	answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }
	if err := c.Delete(ctx, nil, from); code(err) != protocol.DriveUnreachable {
		t.Errorf("502: %v", err)
	}
	// A server that does not know Range sends all of it.
	answer = func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("0123456789")) }
	if data, size, more, err := c.Read(ctx, nil, from, 4); string(data) != "0123" || size != 10 || !more || err != nil {
		t.Errorf("without Range: %q of %d, more %v, %v", data, size, more, err)
	}
	if r := got.Header.Get("Range"); r != "bytes=0-4" {
		t.Errorf("Range %q", r)
	}
	answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Range", "bytes 0-4/*")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("01234"))
	}
	if data, size, more, err := c.Read(ctx, nil, from, 4); string(data) != "0123" || size != -1 || !more || err != nil {
		t.Errorf("without a size: %q of %d, more %v, %v", data, size, more, err)
	}
}

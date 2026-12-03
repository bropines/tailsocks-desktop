package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// serveTree lets tree be the shared folder nas/docs. The files are opened by
// their path in it, without the first "/".
func (w *world) serveTree(tree *taildrive.Tree, open func(ctx context.Context, path string) (io.ReadCloser, int64, error)) {
	w.box.Close()
	cfg := w.box.cfg
	cfg.Walk = func(_ context.Context, path []string) (*taildrive.Tree, error) {
		if !slices.Equal(path, []string{"nas", "docs"}) {
			w.t.Errorf("%q was counted", path)
		}
		return tree, nil
	}
	cfg.Open = func(ctx context.Context, path []string) (io.ReadCloser, int64, error) {
		return open(ctx, strings.Join(path[2:], "/"))
	}
	w.box = Open(cfg)
	w.t.Cleanup(w.box.Close)
}

func (w *world) downloadTree(agreed protocol.DriveTree) string {
	w.t.Helper()
	id, err := w.box.DownloadTree([]string{"nas", "docs"}, "", agreed)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

// all lists the files and folders in a folder.
func all(t *testing.T, folder string) (found []string) {
	t.Helper()
	err := filepath.WalkDir(folder, func(path string, e fs.DirEntry, err error) error {
		if err != nil || path == folder {
			return err
		}
		name, err := filepath.Rel(folder, path)
		if name = filepath.ToSlash(name); e.IsDir() {
			name += "/"
		} else if b, err := os.ReadFile(path); err == nil {
			name += " " + string(b)
		} else {
			return err
		}
		found = append(found, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	return found
}

func small() *taildrive.Tree {
	return &taildrive.Tree{
		Folders: []taildrive.Folder{{Name: "docs", Parent: -1}, {Name: "a", Parent: 0}, {Name: "empty", Parent: 1}},
		Files:   []taildrive.File{{Name: "1", Size: 3}, {Name: "2", Folder: 1, Size: 3}, {Name: "3", Folder: 1, Size: 3}},
		Size:    9, Skipped: 1,
	}
}

func TestDownloadTree(t *testing.T) {
	w := newWorld(t)
	// The names are those of another device, and several become the same.
	tree := &taildrive.Tree{
		Folders: []taildrive.Folder{
			{Name: "docs", Parent: -1}, {Name: "1.5", Parent: 0}, {Name: `..\..\evil`, Parent: 0},
			{Name: ".. .. evil. ", Parent: 1}, {Name: "a:b", Parent: 0}, {Name: "a?b", Parent: 0}, {Name: "CON", Parent: 0},
		},
		Files: []taildrive.File{{Name: "x?", Size: 3}, {Name: "x*", Size: 3}, {Name: "y", Folder: 5, Size: 3}},
		Size:  9, Unlisted: 1,
	}
	w.serveTree(tree, func(_ context.Context, path string) (io.ReadCloser, int64, error) {
		return text(map[string]string{"x?": "one", "x*": "two", "a?b/y": "six"}[path])
	})
	theirs := write(t, filepath.Join(w.own(), "docs", "theirs"), "the user's")
	d := w.reach(w.downloadTree(tree.Counts()), protocol.DownloadDone)
	top := filepath.Join(w.own(), "docs (1)")
	saved := protocol.DriveSaved{AllFiles: 3, AllFolders: 7, Files: 3, Folders: 7, Unlisted: 1}
	if d.Saved != top || *d.Tree != saved || d.Size != 9 || d.Loaded != 9 || d.Error != "" {
		t.Errorf("the download is %+v with %+v", d, *d.Tree)
	}
	want := []string{
		".._.._evil/", "1.5/", "1.5/.. .. evil/", "_CON/", "a_b (1)/", "a_b (1)/y six", "a_b/", "x_ (1) two", "x_ one",
	}
	slices.Sort(want)
	if got := all(t, top); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	checkMark(t, filepath.Join(top, "x_"))
	checkMark(t, filepath.Join(top, "a_b (1)", "y"))
	if b, err := os.ReadFile(theirs); string(b) != "the user's" {
		t.Errorf("the other folder: %q, %v", b, err)
	}
	if got := all(t, filepath.Dir(theirs)); len(got) != 1 {
		t.Errorf("the other folder has %q", got)
	}
	w.clean(w.own())
}

func TestNumberedFolders(t *testing.T) {
	for n, want := range []string{"1.5", "1.5 (1)"} { // as on Android
		if got := numberedFolder("1.5", n); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if got := numberedFolder(strings.Repeat("я", 127), 12); len(got) > maxName || !strings.HasSuffix(got, "я (12)") {
		t.Errorf("a long one is %q", got)
	}
}

// Nothing is even made.
func TestNoMoreThanTheUserHasAgreedTo(t *testing.T) {
	w := newWorld(t)
	tree := small()
	w.serveTree(tree, func(_ context.Context, path string) (io.ReadCloser, int64, error) {
		t.Errorf("%s was opened", path)
		return text("")
	})
	fewer := func(change func(c *protocol.DriveTree)) protocol.DriveTree {
		c := tree.Counts()
		change(&c)
		return c
	}
	for _, agreed := range []protocol.DriveTree{
		{}, fewer(func(c *protocol.DriveTree) { c.Files-- }), fewer(func(c *protocol.DriveTree) { c.Folders-- }),
		fewer(func(c *protocol.DriveTree) { c.Size-- }),
	} {
		if d := w.reach(w.downloadTree(agreed), protocol.DownloadFailed); d.Error != errTreeGrown.Error() || d.Saved != "" {
			t.Errorf("%+v: %+v", agreed, d)
		}
	}
	tree.Unlisted = 1
	if d := w.reach(w.downloadTree(small().Counts()), protocol.DownloadFailed); d.Error != errTreeGrown.Error() {
		t.Errorf("more cannot be read: %+v", d)
	}
	tree.Over = protocol.DriveOverDepth
	if d := w.reach(w.downloadTree(tree.Counts()), protocol.DownloadFailed); d.Error != errTreeLimit.Error() {
		t.Errorf("too deep: %+v", d)
	}
	w.want(w.downloads, nil)
}

// What is not as it was counted is left out, and the others are saved.
func TestChangedFilesInATree(t *testing.T) {
	w := newWorld(t)
	w.serveTree(small(), func(_ context.Context, path string) (io.ReadCloser, int64, error) {
		switch path {
		case "1":
			return text("longer, and it says so")
		case "a/2":
			body, _, err := text("longer, but it does not say so")
			return body, -1, err
		}
		return text("333")
	})
	d := w.reach(w.downloadTree(small().Counts()), protocol.DownloadDone)
	saved := protocol.DriveSaved{AllFiles: 3, AllFolders: 3, Files: 1, Folders: 3, Skipped: 3}
	if *d.Tree != saved || d.Loaded != 3 {
		t.Errorf("%d bytes, %+v, want %+v", d.Loaded, *d.Tree, saved)
	}
	if got := all(t, d.Saved); !slices.Equal(got, []string{"a/", "a/3 333", "a/empty/"}) {
		t.Errorf("it has %q", got)
	}
	w.clean(d.Saved)
	w.clean(filepath.Join(d.Saved, "a"))
}

func TestFilesThatFailInATree(t *testing.T) {
	w := newWorld(t)
	var next error
	w.serveTree(small(), func(_ context.Context, path string) (io.ReadCloser, int64, error) {
		switch path {
		case "1":
			return text("111")
		case "a/2":
			return nil, 0, next
		}
		return text("333")
	})
	for _, tt := range []struct {
		err  error
		want protocol.DriveSaved
	}{
		{taildrive.ErrNotFile, protocol.DriveSaved{Files: 2, Skipped: 2}},
		{&taildrive.Problem{Code: protocol.DriveDenied, Text: "no"}, protocol.DriveSaved{Files: 2, Skipped: 1, Failed: 1}},
		// This would also be the next one's.
		{&taildrive.Problem{Code: protocol.DriveOffline, Text: "gone"}, protocol.DriveSaved{Files: 1, Skipped: 1}},
	} {
		next = tt.err // no worker runs
		state := protocol.DownloadFailed
		if errors.Is(tt.err, taildrive.ErrNotFile) {
			state = protocol.DownloadDone
		}
		d := w.reach(w.downloadTree(small().Counts()), state)
		tt.want.AllFiles, tt.want.AllFolders, tt.want.Folders = 3, 3, 3
		if *d.Tree != tt.want || d.Loaded != int64(3*d.Tree.Files) || d.Saved == "" {
			t.Errorf("%v: %+v with %+v, want %+v", tt.err, d, *d.Tree, tt.want)
		}
		var p *taildrive.Problem
		if errors.As(tt.err, &p) && (d.Problem != p.Code || !strings.Contains(d.Error, p.Text)) {
			t.Errorf("%v: it says %q, %q", tt.err, d.Problem, d.Error)
		}
	}
}

// The half file is gone, nothing else begins, and it says what is there.
func TestCancelATree(t *testing.T) {
	for _, reason := range []error{errByUser, Canceled("logged out"), ErrEnded} {
		w := newWorld(t)
		give := make(chan string)
		opened := make(chan string, 9)
		w.serveTree(small(), func(ctx context.Context, path string) (io.ReadCloser, int64, error) {
			opened <- path
			if path == "1" {
				return text("111")
			}
			return &slow{ctx: ctx, give: give}, 3, nil
		})
		id := w.downloadTree(small().Counts())
		give <- "2"
		w.until("half of the second file", func(*protocol.Taildrop) bool {
			d := w.box.Drive().Downloads[0]
			return d.Loaded == 4 && d.Tree.Files == 1
		})
		switch reason {
		case errByUser:
			w.box.CancelDownload(id)
		case ErrEnded:
			w.box.Close()
		default:
			w.box.CancelAll(reason)
		}
		d := w.reach(id, protocol.DownloadCanceled)
		saved := protocol.DriveSaved{AllFiles: 3, AllFolders: 3, Files: 1, Folders: 3, Skipped: 1}
		if *d.Tree != saved || d.Loaded != 3 || d.Saved != filepath.Join(w.own(), "docs") || d.Error != reason.Error() {
			t.Errorf("%v: %+v with %+v", reason, d, *d.Tree)
		}
		if got := all(t, d.Saved); !slices.Equal(got, []string{"1 111", "a/", "a/empty/"}) {
			t.Errorf("%v: it has %q", reason, got)
		}
		if got := fmt.Sprint(<-opened, <-opened, len(opened)); got != "1a/20" {
			t.Errorf("%v: opened %s", reason, got)
		}
		w.clean(filepath.Join(d.Saved, "a"))
	}
}

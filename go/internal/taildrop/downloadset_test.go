package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// TestDownloadsAtOnce: a change counts at once, and never stops one that runs.
func TestDownloadsAtOnce(t *testing.T) {
	w := newWorld(t)
	give := make(chan string)
	w.serve(func(ctx context.Context, _ string) (io.ReadCloser, int64, error) {
		return &slow{ctx: ctx, give: give}, 100, nil
	})
	if d := w.box.Drive(); d.AtOnce != 3 || d.Folder != "" {
		t.Errorf("at first: %+v", d)
	}
	loading := func() (n int) {
		for _, d := range w.box.Drive().Downloads {
			if d.State == protocol.DownloadLoading {
				n++
			}
		}
		return n
	}
	set := func(atOnce int) {
		t.Helper()
		if err := w.box.SetDownloads(nil, atOnce); err != nil {
			t.Fatal(err)
		}
	}
	set(1)
	var ids []string
	for n := range 7 {
		ids = append(ids, w.download("", fmt.Sprint(n)))
	}
	if n := loading(); n != 1 {
		t.Errorf("%d run, not 1", n)
	}
	set(4)
	if n := loading(); n != 4 {
		t.Errorf("%d run, not 4", n)
	}
	set(2)
	if n := loading(); n != 4 {
		t.Errorf("%d go on, not 4", n)
	}
	for n := range 2 {
		w.box.CancelDownload(ids[n])
		w.reach(ids[n], protocol.DownloadCanceled)
	}
	if n := loading(); n != 2 {
		t.Errorf("%d run, not 2", n)
	}
	for _, wrong := range []int{-1, 5, 100} {
		if err := w.box.SetDownloads(nil, wrong); !errors.Is(err, ErrSetting) {
			t.Errorf("%d at once: %v", wrong, err)
		}
	}
	w.box.Close()
	w.open("Home")
	if d := w.box.Drive(); d.AtOnce != 2 || len(d.Downloads) != 0 {
		t.Errorf("after a new start: %+v", d)
	}
	// Such a number is only in a file that somebody has changed.
	if n := (&state{AtOnce: 500}).atOnce(); n != 3 {
		t.Errorf("%d at once", n)
	}
}

func TestDownloadFolderIsRemembered(t *testing.T) {
	w := newWorld(t)
	folder := t.TempDir()
	set := func(folder string) error { return w.box.SetDownloads(&folder, 0) }
	if err := set(folder + "/"); err != nil {
		t.Fatal(err)
	}
	file := write(t, filepath.Join(t.TempDir(), "file"), "")
	for _, wrong := range []string{"relative", filepath.Join(folder, "gone"), file} {
		if err := set(wrong); !errors.Is(err, ErrFolder) {
			t.Errorf("%s: %v", wrong, err)
		}
	}
	if v := w.box.View(); w.box.Drive().Folder != folder || v.Folder != w.own() {
		t.Errorf("for downloads it is %s, and for received files %s", w.box.Drive().Folder, v.Folder)
	}
	w.box.Close()
	w.open("Home")
	w.serve(func(context.Context, string) (io.ReadCloser, int64, error) { return text("theirs") })
	if got := w.box.Drive().Folder; got != folder {
		t.Errorf("after a new start it is %q", got)
	}

	// Once it is gone, it is never made again, and nothing goes elsewhere.
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if _, err := w.box.Download([]string{"nas", "docs", "a"}, w.box.Drive().Folder); !errors.Is(err, ErrFolder) {
		t.Errorf("the folder is gone: %v", err)
	}
	if _, err := os.Lstat(folder); !os.IsNotExist(err) || len(w.box.Drive().Downloads) != 0 {
		t.Errorf("the folder: %v; the downloads: %+v", err, w.box.Drive().Downloads)
	}
	w.want(w.downloads, nil)
	if got := w.box.Drive().Folder; got != folder {
		t.Errorf("it was forgotten: %q", got) // its drive may only be missing now
	}
	if err := set(""); err != nil || w.box.Drive().Folder != "" {
		t.Errorf("back to the first one: %v, %q", err, w.box.Drive().Folder)
	}
}

package taildrop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

func TestForeignNames(t *testing.T) {
	long := strings.Repeat("я", 300)
	for name, want := range map[string]string{
		"a b.txt":                              "a b.txt",
		"Привет 👋.txt":                         "Привет 👋.txt",
		".hidden":                              ".hidden",
		`..\..\evil.dll`:                       `.._.._evil.dll`,
		"a/b":                                  "a_b",
		"CON.txt":                              "_CON.txt",
		"a.txt:stream":                         "a.txt_stream",
		"end. . ":                              "end",
		"..":                                   "_",
		long + ".txt":                          strings.Repeat("я", 125) + ".txt",
		"a." + long:                            "a." + strings.Repeat("я", 126),
		strings.Repeat("a", 253) + ". " + long: strings.Repeat("a", 253),
		"gpj.\xe2\x80\xaeexe":                  "gpj._exe", // turns the text around
		"a\xe2\x80\x8bb\r\nc\x7f":              "a_b__c_",  // the first one has no width
	} {
		got := foreign(name)
		if got != want || len(got) > maxName || !utf8.ValidString(got) || !filepath.IsLocal(got) || filepath.Base(got) != got {
			t.Errorf("foreign(%q) = %q, want %q", name, got, want)
		}
	}
}

// slow gives what it gets from a test, and ends when the download does.
type slow struct {
	ctx  context.Context
	give chan string
	rest string
	end  error // once give is closed
}

func (s *slow) Read(p []byte) (int, error) {
	if s.rest == "" {
		select {
		case <-s.ctx.Done():
			return 0, errors.New("the connection was closed")
		case text, ok := <-s.give:
			if !ok {
				return 0, s.end
			}
			s.rest = text
		}
	}
	n := copy(p, s.rest)
	s.rest = s.rest[n:]
	return n, nil
}

func (s *slow) Close() error { return nil }

// serve lets downloads have their content by the last name.
func (w *world) serve(open func(ctx context.Context, name string) (io.ReadCloser, int64, error)) {
	w.box.Close()
	cfg := w.box.cfg
	cfg.Open = func(ctx context.Context, path []string) (io.ReadCloser, int64, error) {
		return open(ctx, path[len(path)-1])
	}
	w.box = Open(cfg)
	w.t.Cleanup(w.box.Close)
}

func text(s string) (io.ReadCloser, int64, error) {
	return io.NopCloser(strings.NewReader(s)), int64(len(s)), nil
}

func (w *world) download(folder string, name string) string {
	w.t.Helper()
	id, err := w.box.Download([]string{"nas", "docs", name}, folder)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) reach(id, state string) protocol.DriveDownload {
	w.t.Helper()
	var found protocol.DriveDownload
	w.until(id+" is "+state, func(*protocol.Taildrop) bool {
		for _, d := range w.box.Drive().Downloads {
			if d.ID == id {
				found = d
			}
		}
		return found.State == state
	})
	return found
}

// clean makes sure that no part of a file is left, and nothing is to be
// deleted after a crash.
func (w *world) clean(folder string) {
	w.t.Helper()
	for name := range files(folder) {
		if strings.HasSuffix(name, ".part") {
			w.t.Errorf("%s is left", name)
		}
	}
	if _, err := os.Stat(w.box.partsFile()); !errors.Is(err, os.ErrNotExist) {
		w.t.Errorf("the list of parts: %v", err)
	}
}

func TestDownload(t *testing.T) {
	w := newWorld(t)
	w.serve(func(_ context.Context, name string) (io.ReadCloser, int64, error) {
		if name == "unknown size" {
			r, _, err := text("four")
			return r, -1, err
		}
		return text("theirs")
	})
	write(t, filepath.Join(w.own(), "a.txt"), "the user's")
	a := w.reach(w.download("", "a.txt"), protocol.DownloadDone)
	if a.Saved != filepath.Join(w.own(), "a (1).txt") || a.Size != 6 || a.Loaded != 6 || a.Error != "" {
		t.Errorf("the download is %+v", a)
	}
	checkMark(t, a.Saved)
	w.reach(w.download("", `..\CON`), protocol.DownloadDone)
	w.want(w.own(), map[string]string{"a.txt": "the user's", "a (1).txt": "theirs", `.._CON`: "theirs"})

	other := t.TempDir()
	b := w.reach(w.download(other, "unknown size"), protocol.DownloadDone)
	if b.Folder != other || b.Size != 4 {
		t.Errorf("the download to another folder is %+v", b)
	}
	w.want(other, map[string]string{"unknown size": "four"})
	for _, folder := range []string{"relative", filepath.Join(other, "gone"), b.Saved} {
		if _, err := w.box.Download([]string{"nas", "docs", "a"}, folder); !errors.Is(err, ErrFolder) {
			t.Errorf("to %s: %v", folder, err)
		}
	}
	w.box.Close()
	w.clean(w.own())
	w.clean(other)
	if _, err := w.box.Download([]string{"nas", "docs", "a"}, ""); !errors.Is(err, ErrState) {
		t.Errorf("after the end: %v", err)
	}
}

func TestDownloadThatFails(t *testing.T) {
	w := newWorld(t)
	fail := true
	w.serve(func(ctx context.Context, name string) (io.ReadCloser, int64, error) {
		switch name {
		case "refused":
			if !fail {
				return text("now")
			}
			return nil, 0, &taildrive.Problem{Code: protocol.DriveDenied, Text: "no"}
		case "short":
			r, _, err := text("half")
			return r, 8, err
		}
		give := make(chan string, 1)
		give <- "half"
		close(give)
		return &slow{ctx: ctx, give: give, end: io.ErrUnexpectedEOF}, -1, nil
	})
	first := w.reach(w.download("", "refused"), protocol.DownloadFailed)
	if first.Problem != protocol.DriveDenied || first.Error != "no" {
		t.Errorf("a refusal: %+v", first)
	}
	w.want(w.downloads, nil) // not even the folder was made
	if d := w.reach(w.download("", "short"), protocol.DownloadFailed); d.Problem != protocol.DriveBroken || d.Loaded != 4 {
		t.Errorf("too short: %+v", d)
	}
	if d := w.reach(w.download("", "cut"), protocol.DownloadFailed); d.Error != io.ErrUnexpectedEOF.Error() {
		t.Errorf("cut off: %+v", d)
	}
	w.want(w.own(), nil)
	w.clean(w.own())

	// The next one takes the place of the failed one.
	w.reach(w.download("", "cut"), protocol.DownloadFailed)
	fail = false // the worker of the first one is over
	w.reach(w.download("", "refused"), protocol.DownloadDone)
	if all := w.box.Drive().Downloads; len(all) != 3 || all[2].ID == first.ID {
		t.Errorf("the list is %+v", all)
	}
}

// Nothing of a download that was stopped stays, whatever stopped it, and the
// next one begins.
func TestDownloadsAreStopped(t *testing.T) {
	defer func(old time.Duration) { loadSilence = old }(loadSilence)
	w := newWorld(t)
	give := make(chan string)
	w.serve(func(ctx context.Context, name string) (io.ReadCloser, int64, error) {
		return &slow{ctx: ctx, give: give}, 100, nil
	})
	var ids []string
	for n := range loadAtOnce + 2 {
		ids = append(ids, w.download("", fmt.Sprint(n)))
	}
	w.until("as many as may run", func(*protocol.Taildrop) bool { return len(files(w.own())) == loadAtOnce })
	w.reach(ids[loadAtOnce], protocol.DownloadQueued)
	w.box.CancelDownload(ids[0])
	if d := w.reach(ids[0], protocol.DownloadCanceled); d.Error != "" || d.Problem != "" {
		t.Errorf("canceled by the user: %+v", d)
	}
	w.reach(ids[loadAtOnce], protocol.DownloadLoading)
	w.box.CancelDownload(ids[loadAtOnce+1]) // in the queue
	w.reach(ids[loadAtOnce+1], protocol.DownloadCanceled)

	w.box.CancelAll(Canceled("logged out"))
	for _, d := range w.box.Drive().Downloads[1 : loadAtOnce+1] {
		if d.State != protocol.DownloadCanceled || d.Error != "logged out" { // it has waited for it
			t.Errorf("after the logout: %+v", d)
		}
	}
	w.clean(w.own())

	loadSilence = 10 * time.Millisecond // no worker runs
	if d := w.reach(w.download("", "silent"), protocol.DownloadFailed); d.Problem != protocol.DriveTimeout {
		t.Errorf("a silent one: %+v", d)
	}
	w.clean(w.own())
}

func TestTheListOfDownloadsStaysShort(t *testing.T) {
	integ.Need(t)
	w := newWorld(t)
	w.serve(func(context.Context, string) (io.ReadCloser, int64, error) { return text("") })
	last := ""
	for n := range maxLoaded + 10 {
		last = w.download("", fmt.Sprint(n))
	}
	w.until("the end", func(*protocol.Taildrop) bool {
		all := w.box.Drive().Downloads
		return len(all) == maxLoaded && all[maxLoaded-1].ID == last && all[maxLoaded-1].State == protocol.DownloadDone &&
			all[0].State == protocol.DownloadDone
	})
}

// After a crash only parts of ours are deleted.
func TestPartsAreDeletedLater(t *testing.T) {
	w := newWorld(t)
	w.box.Close()
	folder := t.TempDir()
	part := write(t, filepath.Join(folder, ".tailsocks-ABC.part"), "half")
	theirs := write(t, filepath.Join(folder, "theirs.txt"), "the user's")
	missing := filepath.Join(folder, "unplugged", ".tailsocks-DEF.part")
	data, err := json.Marshal([]string{part, theirs, ".tailsocks-relative.part", missing})
	if err != nil {
		t.Fatal(err)
	}
	write(t, w.box.partsFile(), string(data))
	w.open("Home")
	w.want(folder, map[string]string{"theirs.txt": "the user's"})

	write(t, missing, "half")
	w.box.Close()
	w.open("Home")
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("once its drive is back: %v", err)
	}
	w.clean(folder)
}

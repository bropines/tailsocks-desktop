package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

func TestNames(t *testing.T) {
	for name, want := range map[string]string{
		"notes..txt":   "notes..txt",
		"..notes":      "..notes",
		"a.b.c":        "a.b.c",
		"con":          "_con",
		"CON.txt":      "_CON.txt",
		"nul .tar.gz":  "_nul .tar.gz",
		"com1":         "_com1",
		"LPT².x":       "_LPT².x",
		"com10":        "com10",
		"console.txt":  "console.txt",
		"a/b\\c:d":     "a_b_c_d",
		"end. . ":      "end",
		"..":           "_",
		"":             "_",
		"tab\tand\x7f": "tab_and_",
		"Привет 👋.txt": "Привет 👋.txt",
	} {
		if got := portable(name); got != want {
			t.Errorf("portable(%q) = %q, want %q", name, got, want)
		}
	}
	for _, tt := range []struct {
		name string
		n    int
		want string
	}{
		{"a.txt", 0, "a.txt"},
		{"a.txt", 1, "a (1).txt"},
		{"a (1).txt", 1, "a (1) (1).txt"},
		{"notes..txt", 2, "notes. (2).txt"},
		{"x.tar.gz", 3, "x (3).tar.gz"},
		{".tar.gz", 1, ".tar (1).gz"},
		{".profile", 1, ".profile (1)"},
		{"none", 10, "none (10)"},
	} {
		if got := numbered(tt.name, tt.n); got != tt.want {
			t.Errorf("numbered(%q, %d) = %q, want %q", tt.name, tt.n, got, tt.want)
		}
	}
	for _, long := range []string{strings.Repeat("я", 125) + ".txt", "a." + strings.Repeat("я", 126)} {
		got := numbered(long, 12)
		if len(got) > maxName || !utf8.ValidString(got) || !strings.Contains(got, " (12)") {
			t.Errorf("numbered(%q) = %q", long, got)
		}
	}
	for _, tt := range [][2]string{
		{"Home", "Home-012345"},
		{" ../../etc ", "_.._etc-012345"},
		{"aux", "_aux-012345"},
		{"..", "_-012345"},
		{strings.Repeat("я", 100), strings.Repeat("я", 40) + "-012345"},
	} {
		got := folderName(tt[0], "0123456789ab")
		if got != tt[1] || !filepath.IsLocal(got) || filepath.Base(got) != got {
			t.Errorf("folderName(%q) = %q, want %q", tt[0], got, tt[1])
		}
	}
}

func TestXDG(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the paths are Linux's")
	}
	for dirs, want := range map[string]string{
		"": "/home/me/Downloads",
		"# a comment\nXDG_DOWNLOAD_DIR=\"$HOME/Загрузки\"\n":       "/home/me/Загрузки",
		"XDG_DESKTOP_DIR=\"$HOME/D\"\nXDG_DOWNLOAD_DIR=\"/mnt/d\"": "/mnt/d",
		"XDG_DOWNLOAD_DIR=\"$HOME/\"":                              "/home/me/Downloads", // there is none
		"XDG_DOWNLOAD_DIR=\"relative\"":                            "/home/me/Downloads",
	} {
		if got := xdgDownloads(dirs, "/home/me"); got != want {
			t.Errorf("%q: %q, want %q", dirs, got, want)
		}
	}
}

// world is an account's folder, the user's downloads, and the device that
// files are sent to.
type world struct {
	t         *testing.T
	dir       string
	downloads string
	box       *Box

	mu   sync.Mutex
	got  map[string]string
	push func(ctx context.Context, name string, size int64, r io.Reader) error // nil to take it
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: filepath.Join(t.TempDir(), "account"), downloads: t.TempDir(), got: map[string]string{}}
	w.open("Home")
	return w
}

func (w *world) open(name string) {
	w.box = Open(Config{
		Dir: w.dir, ID: "0123456789ab", Name: name,
		Downloads: func() (string, error) { return w.downloads, nil },
		NodeName:  func(id string) string { return map[string]string{"n1": "phone"}[id] },
		Changed:   func() {}, Logf: w.t.Logf,
		Push: func(ctx context.Context, node string, size int64, name string, r io.Reader) error {
			w.mu.Lock()
			push := w.push
			w.mu.Unlock()
			if push != nil {
				return push(ctx, name, size, r)
			}
			b, err := io.ReadAll(r)
			if err == nil && int64(len(b)) != size {
				err = fmt.Errorf("%d bytes instead of %d", len(b), size)
			}
			if err == nil {
				w.mu.Lock()
				w.got[name] = string(b)
				w.mu.Unlock()
			}
			return err
		},
	})
	w.t.Cleanup(w.box.Close)
}

func (w *world) own() string { return filepath.Join(w.downloads, "TailSocks", "Home-012345") }

// arrive makes a file as tailscaled does.
func (w *world) arrive(name, content string) string {
	w.t.Helper()
	return write(w.t, filepath.Join(Incoming(w.dir), name), content)
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte(content), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// files lists a folder with the files' content, or nil if there is none.
func files(dir string) map[string]string {
	var m map[string]string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			b = []byte(err.Error())
		}
		if m == nil {
			m = map[string]string{}
		}
		m[e.Name()] = string(b)
	}
	return m
}

func (w *world) want(dir string, want map[string]string) {
	w.t.Helper()
	if got := files(dir); fmt.Sprint(got) != fmt.Sprint(want) {
		w.t.Errorf("%s has %q, want %q", dir, got, want)
	}
}

func (w *world) until(what string, ok func(v *protocol.Taildrop) bool) *protocol.Taildrop {
	w.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if v := w.box.View(); ok(v) {
			return v
		}
	}
	w.t.Fatalf("not seen: %s; the last view: %+v", what, w.box.View())
	return nil
}

func (w *world) collect() {
	w.t.Helper()
	if err := w.box.collect(); err != nil {
		w.t.Fatal(err)
	}
}

// quiet waits until nothing is saved in the background, and returns how many
// moves are left. SetFolder and Save begin it.
func (w *world) quiet() (moves int) {
	w.t.Helper()
	w.until("the end of collecting", func(*protocol.Taildrop) bool {
		w.box.mu.Lock()
		defer w.box.mu.Unlock()
		moves = len(w.box.st.Moves)
		return !w.box.collecting
	})
	return moves
}

func TestReceive(t *testing.T) {
	w := newWorld(t)
	if v := w.box.View(); v.Folder != w.own() || !v.OwnFolder {
		t.Errorf("the folder is %+v", v)
	}
	w.want(w.downloads, nil) // nothing is made before the first file

	write(t, filepath.Join(w.own(), "a.txt"), "the user's")
	w.arrive("a.txt", "one")
	w.arrive("notes..txt", "two")
	w.arrive("empty", "")
	w.arrive("half.iso.n1.partial", "half")
	w.arrive("old.deleted", "")
	// A daemon without TS_TAILDROP_DIR writes here.
	write(t, filepath.Join(w.dir, "state", "files", "me-example.com-uid-1", "b.txt"), "three")
	w.box.Notify([]ipn.PartialFile{{
		Name: "a.txt", Done: true, Started: time.Now(),
		PartialPath: filepath.Join(Incoming(w.dir), "a.txt.n1.partial"), FinalPath: filepath.Join(Incoming(w.dir), "a.txt"),
	}})
	w.box.Kick()
	v := w.until("all files", func(v *protocol.Taildrop) bool { return len(v.Received) == 4 })
	want := map[string]string{"a.txt": "the user's", "a (1).txt": "one", "notes..txt": "two", "empty": "", "b.txt": "three"}
	w.want(w.own(), want)
	for _, r := range v.Received {
		if r.Name == "a.txt" && (r.From != "phone" || r.Path != filepath.Join(w.own(), "a (1).txt") || r.Size != 3 || r.At == 0) {
			t.Errorf("wrong entry: %+v", r)
		}
		if runtime.GOOS == "linux" != (r.Note != "") {
			t.Errorf("the note is %q", r.Note)
		}
		checkMark(t, r.Path)
	}

	// A new name of the account does not move its folder, and the list stays.
	w.box.Close()
	w.want(Incoming(w.dir), map[string]string{"half.iso.n1.partial": "half", "old.deleted": ""})
	w.open("Work")
	if v := w.box.View(); v.Folder != w.own() || len(v.Received) != 4 {
		t.Errorf("after a new start: %+v", v)
	}
}

// TestFolderMissing has a folder of the user, such as one on a stick.
func TestFolderMissing(t *testing.T) {
	w := newWorld(t)
	stick := filepath.Join(t.TempDir(), "stick")
	if err := w.box.SetFolder(stick); err == nil {
		t.Error("a missing folder was taken")
	}
	if err := w.box.SetFolder("stick"); err == nil {
		t.Error("a relative folder was taken")
	}
	if err := os.Mkdir(stick, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := w.box.SetFolder(stick); err != nil {
		t.Fatal(err)
	}
	w.quiet()
	if err := os.Remove(stick); err != nil {
		t.Fatal(err)
	}
	w.arrive("a.txt", "one")
	w.box.Kick()
	v := w.until("the problem", func(v *protocol.Taildrop) bool { return v.Problem != "" })
	if v.Waiting != 1 || !strings.Contains(v.Problem, stick) || v.ProblemCode != protocol.ReasonFolder {
		t.Errorf("wrong problem: %+v", v)
	}
	if _, err := os.Stat(stick); err == nil {
		t.Error("the folder was made, perhaps on the wrong drive")
	}
	if err := w.box.Rescue(); err == nil {
		t.Error("the account could be removed with the file")
	}
	w.want(Incoming(w.dir), map[string]string{"a.txt": "one"})

	if err := os.Mkdir(stick, 0o700); err != nil {
		t.Fatal(err)
	}
	w.box.Save()
	w.until("the file", func(v *protocol.Taildrop) bool { return v.Problem == "" && v.Waiting == 0 && len(v.Received) == 1 })
	w.want(stick, map[string]string{"a.txt": "one"})

	w.arrive("b.txt", "two")
	if err := w.box.Rescue(); err != nil {
		t.Error(err)
	}
	w.want(stick, map[string]string{"a.txt": "one", "b.txt": "two"})
}

func TestNoRights(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("the folder cannot be made read-only here")
	}
	w := newWorld(t)
	dir := t.TempDir()
	if err := w.box.SetFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	w.arrive("a.txt", "one")
	w.box.Kick()
	w.until("the problem", func(v *protocol.Taildrop) bool { return strings.Contains(v.Problem, "permission denied") })
	w.want(Incoming(w.dir), map[string]string{"a.txt": "one"})
	if err := w.box.SetFolder(dir); err == nil {
		t.Error("a folder without rights was taken")
	}
	if err := w.box.SetFolder(""); err != nil { // goes on at once
		t.Fatal(err)
	}
	w.until("the file", func(v *protocol.Taildrop) bool { return len(v.Received) == 1 && v.Problem == "" })
	w.want(w.own(), map[string]string{"a.txt": "one"})
	if n := w.quiet(); n != 0 {
		t.Errorf("%d moves are left", n)
	}
}

// TestCrash starts again after a crash at each step of a move.
func TestCrash(t *testing.T) {
	const sumOne = "7692c3ad3540bb803c020b3aee66cd8887123234ea0c6e7143c0add73ff431ed" // of "one"
	for _, tt := range []struct {
		name        string
		temp, final string // their content, or "-"
		source      string
		recorded    bool // the final name
		saved       bool
		want        map[string]string
	}{
		{name: "copying", temp: "o", final: "-", source: "one", want: map[string]string{"a.txt": "one"}},
		{name: "copied", temp: "one", final: "-", source: "one", recorded: true, want: map[string]string{"a.txt": "one"}},
		{name: "another program took the name", temp: "one", final: "other", source: "one", recorded: true,
			want: map[string]string{"a.txt": "other", "a (1).txt": "one"}},
		{name: "renamed", temp: "-", final: "one", source: "one", recorded: true, want: map[string]string{"a.txt": "one"}},
		{name: "recorded", temp: "-", final: "one", source: "one", recorded: true, saved: true, want: map[string]string{"a.txt": "one"}},
		{name: "recorded, and the user has deleted it", temp: "-", final: "-", source: "one", recorded: true, saved: true, want: nil},
		{name: "all done", temp: "-", final: "one", source: "-", recorded: true, saved: true, want: map[string]string{"a.txt": "one"}},
		{name: "the next file has the name", temp: "-", final: "one", source: "new", recorded: true, saved: true,
			want: map[string]string{"a.txt": "one", "a (1).txt": "new"}},
		{name: "renamed, but not the same file", temp: "-", final: "two", source: "one", recorded: true,
			want: map[string]string{"a.txt": "two", "a (1).txt": "one"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			m := move{
				ID: "M1", Source: filepath.Join(Incoming(w.dir), "a.txt"),
				Temp: filepath.Join(w.own(), ".tailsocks-M1.part"), Saved: tt.saved,
			}
			final := filepath.Join(w.own(), "a.txt")
			if tt.recorded {
				m.Final, m.Size, m.SHA256 = final, 3, sumOne
			}
			if err := os.MkdirAll(w.own(), 0o700); err != nil {
				t.Fatal(err)
			}
			for path, content := range map[string]string{m.Temp: tt.temp, final: tt.final, m.Source: tt.source} {
				if content != "-" {
					write(t, path, content)
				}
			}
			if err := w.box.setMove(m.ID, &m); err != nil {
				t.Fatal(err)
			}
			w.box.Close()
			w.open("Home")
			w.collect()
			w.want(w.own(), tt.want)
			w.want(Incoming(w.dir), nil)
			if n := w.quiet(); n != 0 {
				t.Errorf("%d moves are left", n)
			}
			w.collect()
			w.want(w.own(), tt.want) // not twice
		})
	}
}

// TestCrashWithoutFolder must not guess while the folder is away.
func TestCrashWithoutFolder(t *testing.T) {
	w := newWorld(t)
	stick := t.TempDir()
	if err := w.box.SetFolder(stick); err != nil {
		t.Fatal(err)
	}
	w.quiet()
	source := w.arrive("a.txt", "one")
	m := move{ID: "M1", Source: source, Temp: filepath.Join(stick, "t"), Final: filepath.Join(stick, "a.txt"), Size: 3, SHA256: "x"}
	if err := errors.Join(w.box.setMove(m.ID, &m), os.Remove(stick)); err != nil {
		t.Fatal(err)
	}
	if err := w.box.collect(); err == nil || w.quiet() != 1 {
		t.Errorf("the move was decided without its folder: %v", err)
	}
	if err := w.box.SetFolder(""); err != nil { // the stick is lost
		t.Fatal(err)
	}
	w.until("the file", func(v *protocol.Taildrop) bool { return len(v.Received) == 1 })
	w.want(w.own(), map[string]string{"a.txt": "one"})
}

// TestOneFolder has two accounts that save into one folder at once.
func TestOneFolder(t *testing.T) {
	integ.Need(t)
	a, b := newWorld(t), newWorld(t)
	dir := t.TempDir()
	for n := range 20 {
		name := fmt.Sprintf("%d.txt", n)
		a.arrive(name, "a")
		b.arrive(name, "b")
	}
	var wg sync.WaitGroup
	for _, w := range []*world{a, b} {
		wg.Go(func() {
			if err := w.box.SetFolder(dir); err != nil {
				t.Error(err)
			}
			w.until("all", func(v *protocol.Taildrop) bool { return len(v.Received) == 20 })
		})
	}
	wg.Wait()
	got := files(dir)
	for n := range 20 {
		pair := []string{got[fmt.Sprintf("%d.txt", n)], got[fmt.Sprintf("%d (1).txt", n)]}
		slices.Sort(pair)
		if !slices.Equal(pair, []string{"a", "b"}) {
			t.Errorf("%d: %q", n, pair)
		}
	}
	if len(got) != 40 {
		t.Errorf("%d files, want 40: %v", len(got), got)
	}
}

func TestPublishNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	from := write(t, filepath.Join(dir, "from"), "new")
	to := write(t, filepath.Join(dir, "to"), "old")
	if err := publish(t.Context(), from, to); !errors.Is(err, os.ErrExist) {
		t.Errorf("publish: %v", err)
	}
	if got := files(dir); got["to"] != "old" || got["from"] != "new" {
		t.Errorf("the files are %q", got)
	}
}

func TestBroken(t *testing.T) {
	w := newWorld(t)
	w.box.Close()
	path := write(t, filepath.Join(w.dir, "taildrop.json"), "{")
	w.open("Home")
	w.arrive("a.txt", "one")
	w.box.Kick()
	if v := w.until("the problem", func(v *protocol.Taildrop) bool { return v.Problem != "" }); !strings.Contains(v.Problem, path) ||
		v.ProblemCode != protocol.ReasonFileList {
		t.Errorf("the problem is %q", v.Problem)
	}
	if err := w.box.SetFolder(t.TempDir()); err == nil {
		t.Error("the broken file was replaced")
	}
	if b, _ := os.ReadFile(path); string(b) != "{" {
		t.Errorf("the broken file is now %q", b)
	}
	w.want(Incoming(w.dir), map[string]string{"a.txt": "one"})
}

func TestIncoming(t *testing.T) {
	integ.Need(t)
	w := newWorld(t)
	f := ipn.PartialFile{
		Name: "a.b.iso", Started: time.Now(), DeclaredSize: 100, Received: 10,
		PartialPath: filepath.Join(Incoming(w.dir), "a.b.iso.n1.partial"),
	}
	w.box.Notify([]ipn.PartialFile{f})
	v := w.box.View()
	if len(v.Incoming) != 1 || v.Incoming[0].From != "phone" || v.Incoming[0].Received != 10 || v.Incoming[0].Size != 100 {
		t.Errorf("incoming: %+v", v.Incoming)
	}
	w.until("that it stalls", func(v *protocol.Taildrop) bool { return len(v.Incoming) == 1 && v.Incoming[0].Stalled })
	f.Received = 20
	w.box.Notify([]ipn.PartialFile{f})
	if v := w.box.View(); v.Incoming[0].Stalled || v.Incoming[0].Received != 20 || v.Incoming[0].Speed == 0 {
		t.Errorf("incoming: %+v", v.Incoming)
	}
	// It is gone, and was never done.
	w.box.Notify([]ipn.PartialFile{})
	if v := w.box.View(); len(v.Incoming) != 0 || len(v.Received) != 1 || v.Received[0].Error == "" || v.Received[0].Path != "" {
		t.Errorf("a lost file: %+v", v)
	}
}

func (w *world) send(paths ...string) []string {
	w.t.Helper()
	ids, err := w.box.Send("n1", "phone", paths)
	if err != nil {
		w.t.Fatal(err)
	}
	return ids
}

func sent(v *protocol.Taildrop, id string) protocol.Send {
	for _, s := range v.Sends {
		if s.ID == id {
			return s
		}
	}
	return protocol.Send{}
}

// slow reads one byte and then waits until it is let go.
func (w *world) slow() (started chan struct{}, goOn chan struct{}) {
	started, goOn = make(chan struct{}, 10), make(chan struct{})
	w.mu.Lock()
	defer w.mu.Unlock()
	w.push = func(ctx context.Context, _ string, _ int64, r io.Reader) error {
		if _, err := r.Read(make([]byte, 1)); err != nil {
			return err
		}
		started <- struct{}{}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-goOn:
		}
		_, err := io.Copy(io.Discard, r)
		if err != nil {
			return errors.New("broken pipe") // the HTTP client does not say why
		}
		return nil
	}
	return started, goOn
}

func TestSend(t *testing.T) {
	w := newWorld(t)
	dir := t.TempDir()
	a, b := write(t, filepath.Join(dir, "a.txt"), "one"), write(t, filepath.Join(dir, "empty"), "")
	for path, want := range map[string]string{
		dir:                          "it is a folder",
		filepath.Join(dir, "no.txt"): "there is no such file",
		"a.txt":                      "not a full path",
	} {
		if _, err := w.box.Send("n1", "phone", []string{a, path}); !errors.Is(err, ErrFile) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		unreadable := write(t, filepath.Join(dir, "secret.txt"), "x")
		if err := os.Chmod(unreadable, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(unreadable, 0o600) })
		if _, err := w.box.Send("n1", "phone", []string{unreadable}); !errors.Is(err, ErrFile) {
			t.Errorf("unreadable: %v", err)
		}
	}
	if v := w.box.View(); len(v.Sends) != 0 {
		t.Errorf("a part of the files was taken: %+v", v.Sends)
	}
	ids := w.send(a, b)
	for n, id := range ids {
		s := sent(w.until(id, func(v *protocol.Taildrop) bool { return sent(v, id).State == protocol.SendDone }), id)
		if s.NodeName != "phone" || s.Name != filepath.Base([]string{a, b}[n]) || s.Sent != s.Size {
			t.Errorf("wrong entry: %+v", s)
		}
	}
	w.mu.Lock()
	if fmt.Sprint(w.got) != fmt.Sprint(map[string]string{"a.txt": "one", "empty": ""}) {
		t.Errorf("sent: %q", w.got)
	}
	w.mu.Unlock()
	if err := w.box.Retry(ids[0]); !errors.Is(err, ErrState) {
		t.Errorf("a file that was sent can be sent again: %v", err)
	}
}

func TestChangedFile(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(path string) error
		want   string
	}{
		"longer":  {func(p string) error { return os.WriteFile(p, []byte("one, two, three"), 0o600) }, "changed"},
		"shorter": {func(p string) error { return os.Truncate(p, 2) }, "shorter"},
		"same size": {func(p string) error {
			return errors.Join(os.WriteFile(p, []byte("ONE"), 0o600), os.Chtimes(p, time.Time{}, time.Now().Add(time.Hour)))
		}, "changed"},
		"deleted":  {os.Remove, "deleted or moved"},
		"replaced": {func(p string) error { return errors.Join(os.Remove(p), os.WriteFile(p, []byte("two"), 0o600)) }, "changed"},
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.HasPrefix(tt.want, "deleted") || name == "replaced" && runtime.GOOS == "windows" {
				t.Skip("Windows does not let anybody delete an open file")
			}
			w := newWorld(t)
			started, goOn := w.slow()
			path := write(t, filepath.Join(t.TempDir(), "a.txt"), "one")
			id := w.send(path)[0]
			<-started
			if err := tt.change(path); err != nil {
				t.Fatal(err)
			}
			close(goOn)
			s := sent(w.until("failed", func(v *protocol.Taildrop) bool { return sent(v, id).State == protocol.SendFailed }), id)
			if !strings.Contains(s.Error, tt.want) || s.Reason != protocol.ReasonFileChanged {
				t.Errorf("the error is %q, want %q", s.Error, tt.want)
			}
		})
	}
}

func TestCancelAndRetry(t *testing.T) {
	w := newWorld(t)
	started, goOn := w.slow()
	dir := t.TempDir()
	var paths []string
	for n := range 4 {
		paths = append(paths, write(t, filepath.Join(dir, fmt.Sprint(n)), "content"))
	}
	ids := w.send(paths...)
	<-started
	v := w.until("progress", func(v *protocol.Taildrop) bool { return sent(v, ids[0]).Sent == 1 })
	if a, b := sent(v, ids[0]).State, sent(v, ids[1]).State; a != protocol.SendSending || b != protocol.SendQueued {
		t.Errorf("not one after another: %s, %s", a, b)
	}
	for _, id := range ids[:2] { // one that is being sent, and one that waits
		if err := w.box.Cancel(id); err != nil {
			t.Fatal(err)
		}
		s := sent(w.until("canceled", func(v *protocol.Taildrop) bool { return sent(v, id).State == protocol.SendCanceled }), id)
		if s.Error != "" {
			t.Errorf("the user's own cancel has an error: %q", s.Error)
		}
	}
	<-started // the third
	w.box.CancelAll(Canceled("the reason"))
	for _, id := range ids[2:] {
		if s := sent(w.box.View(), id); s.State != protocol.SendCanceled || s.Error != "the reason" {
			t.Errorf("after CancelAll: %+v", s)
		}
	}
	close(goOn)
	if err := w.box.Retry(ids[0]); err != nil {
		t.Fatal(err)
	}
	w.until("sent", func(v *protocol.Taildrop) bool { return sent(v, ids[0]).State == protocol.SendDone })
}

// TestCancelIsNeverLost cancels a file while the worker takes it from the
// queue.
func TestCancelIsNeverLost(t *testing.T) {
	integ.Need(t)
	w := newWorld(t)
	started, _ := w.slow()
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "content")
	for n := range 100 {
		ids := w.send(path, path)
		<-started
		for _, id := range ids {
			if err := w.box.Cancel(id); err != nil {
				t.Fatal(err)
			}
			// The worker is now writing the end of the first one, and takes
			// the second one next. Each round cancels that a bit later.
			for end := time.Now().Add(5 * time.Second); id == ids[0] && sent(w.box.View(), id).State != protocol.SendCanceled; {
				if time.Now().After(end) {
					t.Fatalf("round %d: the first one goes on", n)
				}
			}
			time.Sleep(time.Duration(n%10) * time.Millisecond)
		}
		// Without the cancel the second one would be sent for ever.
		for end := time.Now().Add(5 * time.Second); sent(w.box.View(), ids[1]).State != protocol.SendCanceled; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("round %d: the cancel is lost: %+v", n, sent(w.box.View(), ids[1]))
			}
		}
		w.until("the end of the first", func(v *protocol.Taildrop) bool { return sent(v, ids[0]).State == protocol.SendCanceled })
		for len(started) > 0 { // the second one may have begun
			<-started
		}
	}
}

// TestLayerEnds has a good end. A crash leaves the same file, but with
// "sending" and "queued".
func TestLayerEnds(t *testing.T) {
	w := newWorld(t)
	started, goOn := w.slow()
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "one")
	ids := w.send(path, path)
	<-started
	crashed, err := os.ReadFile(filepath.Join(w.dir, "taildrop.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, crash := range []bool{false, true} {
		w.box.Close()
		if _, err := w.box.Send("n1", "phone", []string{path}); !errors.Is(err, ErrState) {
			t.Errorf("a closed box takes files: %v", err)
		}
		if crash {
			write(t, filepath.Join(w.dir, "taildrop.json"), string(crashed))
		}
		w.open("Home")
		for _, id := range ids {
			if s := sent(w.box.View(), id); s.State != protocol.SendFailed || s.Error != ErrEnded.Error() ||
				s.Reason != protocol.ReasonEnded {
				t.Errorf("crash %v: %+v", crash, s)
			}
		}
	}
	close(goOn)
	if err := w.box.Retry(ids[1]); err != nil {
		t.Fatal(err)
	}
	w.until("sent", func(v *protocol.Taildrop) bool { return sent(v, ids[1]).State == protocol.SendDone })
}

func TestSilentDevice(t *testing.T) {
	old := silence
	silence = time.Second
	t.Cleanup(func() { silence = old })
	w := newWorld(t)
	w.slow()
	id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	s := sent(w.until("failed", func(v *protocol.Taildrop) bool { return sent(v, id).State == protocol.SendFailed }), id)
	if s.Error != errSilent.Error() || s.Reason != protocol.ReasonDeviceSilent {
		t.Errorf("the error is %q", s.Error)
	}
}

func TestListsAreShort(t *testing.T) {
	var s state
	for n := range 2 * maxFinished {
		state := protocol.SendDone
		if n%2 == 0 {
			state = protocol.SendQueued
		}
		s.Sends = append(s.Sends, send{Send: protocol.Send{ID: fmt.Sprint(n), State: state}})
	}
	s.Sends = append(s.Sends, send{Send: protocol.Send{ID: "last", State: protocol.SendFailed}})
	for n := range 2 * maxFinished {
		s.Sends = append([]send{{Send: protocol.Send{ID: fmt.Sprint("old", n), State: protocol.SendDone}}}, s.Sends...)
	}
	s.trim()
	if len(s.Sends) != 2*maxFinished || s.Sends[len(s.Sends)-1].ID != "last" {
		t.Errorf("%d entries, the last is %q", len(s.Sends), s.Sends[len(s.Sends)-1].ID)
	}
}

package sharedfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tailscale/xnet/webdav"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
)

const secret = "the node's key"

// place is a home folder with the data folder deep in it, and a folder next to
// it that has nothing of ours.
type place struct {
	t                *testing.T
	home, data, docs string
	keep             *Keep
	fs               webdav.FileSystem // of home
}

func newPlace(t *testing.T) *place {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &place{
		t: t, home: home,
		data: filepath.Join(home, "Library", "Support", "TailSocks"),
		docs: filepath.Join(home, "docs"),
	}
	p.write(filepath.Join(p.data, "accounts", "one", "state"), secret)
	p.write(filepath.Join(p.home, "Library", "Support", "other.txt"), "fine")
	p.write(filepath.Join(p.docs, "a.txt"), "fine")
	p.keep = NewKeep(p.data, filepath.Join(home, "another installation"))
	p.fs = p.keep.Dir(ctx, home)
	return p
}

func (p *place) write(path, text string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		p.t.Fatal(err)
	}
}

func (p *place) link(to, at string) {
	p.t.Helper()
	if err := os.Symlink(to, at); err != nil {
		if runtime.GOOS == "windows" {
			p.t.Skip("NOT CHECKED: this user may not make links:", err)
		}
		p.t.Fatal(err)
	}
}

var ctx = context.Background()

func get(dir webdav.FileSystem, name string) (string, error) {
	f, err := dir.OpenFile(ctx, name, os.O_RDONLY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	return string(b), err
}

// put is what the WebDAV server does for PUT.
func put(dir webdav.FileSystem, name, text string) error {
	f, err := dir.OpenFile(ctx, name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, text)
	return errors.Join(err, f.Close())
}

func (p *place) list(name string) (names []string) {
	p.t.Helper()
	f, err := p.fs.OpenFile(ctx, name, os.O_RDONLY, 0)
	if err != nil {
		p.t.Fatal(err)
	}
	defer f.Close()
	all, err := f.Readdir(0)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, fi := range all {
		names = append(names, fi.Name())
	}
	slices.Sort(names)
	return names
}

// unchanged checks that the data folder has exactly what it had.
func (p *place) unchanged(what string) {
	p.t.Helper()
	var files []string
	err := filepath.WalkDir(p.data, func(path string, d fs.DirEntry, err error) error {
		if err == nil && path != p.data {
			files = append(files, strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(p.data)))
		}
		return err
	})
	if want := []string{"/accounts", "/accounts/one", "/accounts/one/state"}; err != nil || !slices.Equal(files, want) {
		p.t.Fatalf("%s: the data folder has %q, %v", what, files, err)
	}
	if b, err := os.ReadFile(filepath.Join(p.data, "accounts", "one", "state")); string(b) != secret {
		p.t.Fatalf("%s: the state is %q, %v", what, b, err)
	}
}

func TestDirServesEverythingElse(t *testing.T) {
	p := newPlace(t)
	do := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	has := func(name, want string) {
		t.Helper()
		if got, err := get(p.fs, name); got != want || err != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	has("/docs/a.txt", "fine")
	has("/Library/Support/other.txt", "fine") // right next to the data folder
	do("put", put(p.fs, "/docs/b.txt", "a long text"))
	do("put again", put(p.fs, "/docs/b.txt", "short"))
	has("/docs/b.txt", "short")
	do("mkdir", p.fs.Mkdir(ctx, "/docs/new", 0o777))
	do("rename", p.fs.Rename(ctx, "/docs/b.txt", "/docs/new/c.txt"))
	has("/docs/new/c.txt", "short")
	do("rename a folder", p.fs.Rename(ctx, "/docs/new", "/Library/new"))
	fi, err := p.fs.Stat(ctx, "/Library/new/c.txt")
	if err != nil || fi.Size() != 5 {
		t.Errorf("stat: %v", err)
	}
	do("delete", p.fs.RemoveAll(ctx, "/Library/new"))
	if _, err := p.fs.Stat(ctx, "/Library/new"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after its end: %v", err)
	}
	if err := put(p.fs, "/no/such/folder.txt", "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file in no folder: %v", err)
	}
	for _, err := range []error{
		p.fs.RemoveAll(ctx, "/"), p.fs.Rename(ctx, "/", "/docs/x"), p.fs.Rename(ctx, "/docs", "/"), p.fs.Mkdir(ctx, "/", 0o777),
	} {
		if err == nil {
			t.Error("the shared folder itself was changed")
		}
	}
	for _, name := range []string{"/docs/../../" + filepath.Base(p.home) + "/docs/a.txt", "/../../etc/passwd"} {
		if _, err := get(p.fs, name); err == nil {
			t.Errorf("%s leads out of the folder", name)
		}
	}
	p.unchanged("after all of this")
}

// Links of the user work, also out of the shared folder. The question says so.
func TestDirFollowsLinks(t *testing.T) {
	p := newPlace(t)
	p.link(p.docs, filepath.Join(p.home, "Library", "to-docs"))
	p.link("../docs/a.txt", filepath.Join(p.home, "Library", "to-a"))
	p.link(filepath.Join(p.docs, "nothing"), filepath.Join(p.home, "Library", "to-nothing"))
	dir := p.keep.Dir(ctx, filepath.Join(p.home, "Library"))
	if got, err := get(dir, "/to-docs/a.txt"); got != "fine" {
		t.Errorf("%q, %v", got, err)
	}
	if err := put(dir, "/to-a", "changed"); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(filepath.Join(p.docs, "a.txt")); string(b) != "changed" {
		t.Errorf("the link was not followed: %q", b)
	}
	if err := put(dir, "/to-docs/new.txt", "new"); err != nil {
		t.Error(err)
	}
	if err := put(dir, "/to-nothing", "x"); err == nil {
		t.Error("a file was made through a link to nothing")
	}
	// Deleting a link leaves what it leads to.
	if err := dir.RemoveAll(ctx, "/to-docs"); err != nil {
		t.Error(err)
	}
	if b, err := os.ReadFile(filepath.Join(p.docs, "new.txt")); string(b) != "new" {
		t.Errorf("%q, %v", b, err)
	}
}

// ways are names of the state file, each in another way.
func (p *place) ways() map[string]string {
	state := "/Library/Support/TailSocks/accounts/one/state"
	ways := map[string]string{"its own name": state, "dots": "/docs/../Library/./Support/TailSocks/accounts/one/state"}
	if _, err := os.Stat(strings.ToUpper(p.data)); err == nil {
		ways["another case"] = "/LIBRARY/support/TAILSOCKS/Accounts/One/STATE"
	}
	return ways
}

func (p *place) refused(dir webdav.FileSystem, what, name string) {
	t := p.t
	t.Helper()
	if got, err := get(dir, name); !errors.Is(err, fs.ErrNotExist) || got != "" {
		t.Errorf("%s: read %q, %v", what, got, err)
	}
	if _, err := dir.Stat(ctx, name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: stat: %v", what, err)
	}
	if err := put(dir, name, "x"); err == nil {
		t.Errorf("%s: written", what)
	}
	p.unchanged(what)
}

func TestDirNeverServesTheDataFolder(t *testing.T) {
	p := newPlace(t)
	var refused []string
	p.keep.Logf = func(format string, a ...any) { refused = append(refused, fmt.Sprintf(format, a...)) }
	for what, name := range p.ways() {
		p.refused(p.fs, what, name)
	}
	if len(refused) != 1 || !strings.Contains(refused[0], "belongs to TailSocks") {
		t.Errorf("the log has %q", refused)
	}
	const data = "/Library/Support/TailSocks"
	p.refused(p.fs, "a new file", data+"/new")
	if names := p.list("/Library/Support"); !slices.Equal(names, []string{"other.txt"}) {
		t.Errorf("its parent lists %q", names)
	}
	if names := p.list("/"); !slices.Equal(names, []string{"Library", "docs"}) {
		t.Errorf("the folder above lists %q", names)
	}
	for what, do := range map[string]func() error{
		"list":               func() error { _, err := get(p.fs, data); return err },
		"mkdir":              func() error { return p.fs.Mkdir(ctx, data+"/new", 0o777) },
		"delete":             func() error { return p.fs.RemoveAll(ctx, data) },
		"delete a file":      func() error { return p.fs.RemoveAll(ctx, data+"/accounts/one/state") },
		"delete a parent":    func() error { return p.fs.RemoveAll(ctx, "/Library/Support") },
		"delete above that":  func() error { return p.fs.RemoveAll(ctx, "/Library") },
		"move":               func() error { return p.fs.Rename(ctx, data, "/docs/x") },
		"move out":           func() error { return p.fs.Rename(ctx, data+"/accounts/one/state", "/docs/x") },
		"move in":            func() error { return p.fs.Rename(ctx, "/docs/a.txt", data+"/x") },
		"move a parent":      func() error { return p.fs.Rename(ctx, "/Library/Support", "/docs/x") },
		"move above that":    func() error { return p.fs.Rename(ctx, "/Library", "/docs/x") },
		"replace":            func() error { return p.fs.Rename(ctx, "/docs", data) },
		"replace its parent": func() error { return p.fs.Rename(ctx, "/docs", "/Library/Support") },
	} {
		if do() == nil {
			t.Errorf("%s: no error", what)
		}
		p.unchanged(what)
	}
	for what, folder := range map[string]string{"the data folder": p.data, "a folder in it": filepath.Join(p.data, "accounts")} {
		if _, err := get(p.keep.Dir(ctx, folder), "/one/state"); err == nil {
			t.Errorf("%s is shared", what)
		}
		if _, err := p.keep.Dir(ctx, folder).OpenFile(ctx, "/", os.O_RDONLY, 0); err == nil {
			t.Errorf("%s is listed", what)
		}
	}
}

func TestDirNeverFollowsLinksToTheDataFolder(t *testing.T) {
	for what, c := range map[string]struct{ to, name string }{
		"to the folder":      {"../Library/Support/TailSocks", "/l/accounts/one/state"},
		"to a folder in it":  {"../Library/Support/TailSocks/accounts", "/l/one/state"},
		"to its parent":      {"../Library/Support", "/l/TailSocks/accounts/one/state"},
		"to the file":        {"../Library/Support/TailSocks/accounts/one/state", "/l"},
		"through two links":  {"m", "/l/one/state"},
		"to something new":   {"../Library/Support/TailSocks", "/l/new"},
		"to nothing in it":   {"../Library/Support/TailSocks/new", "/l"},
		"through a new link": {"../Library/Support/TailSocks/accounts/one", "/l/state"},
	} {
		p := newPlace(t)
		p.link("../Library/Support/TailSocks/accounts", filepath.Join(p.docs, "m"))
		p.link(c.to, filepath.Join(p.docs, "l"))
		dir := p.keep.Dir(ctx, p.docs)
		p.refused(dir, what, c.name)
		if strings.Count(c.name, "/") > 1 {
			if err := dir.RemoveAll(ctx, c.name); err == nil && !strings.HasSuffix(c.name, "/new") {
				t.Errorf("%s: deleted", what)
			}
			if err := dir.Mkdir(ctx, c.name+"x", 0o777); err == nil {
				t.Errorf("%s: a new folder", what)
			}
			if err := dir.Rename(ctx, "/a.txt", c.name); err == nil {
				t.Errorf("%s: replaced", what)
			}
			p.unchanged(what)
		}
		// A link that moved still leads there.
		if err := dir.Rename(ctx, "/l", "/k"); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		p.refused(dir, what+", and moved", strings.Replace(c.name, "/l", "/k", 1))

		// The shared folder is such a link itself.
		if what == "to its parent" {
			p.refused(p.keep.Dir(ctx, filepath.Join(p.docs, "k")), "a share that is a link", "/TailSocks/accounts/one/state")
		}
	}
}

func TestDirNeverServesHardLinks(t *testing.T) {
	p := newPlace(t)
	at := filepath.Join(p.docs, "hard")
	if err := os.Link(filepath.Join(p.data, "accounts", "one", "state"), at); err != nil {
		t.Fatal(err)
	}
	if got, err := get(p.fs, "/docs/hard"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read %q, %v", got, err)
	}
	if err := put(p.fs, "/docs/hard", "x"); err == nil {
		t.Error("written")
	}
	p.unchanged("after a hard link")
	if err := os.Link(filepath.Join(p.docs, "a.txt"), filepath.Join(p.docs, "b.txt")); err != nil {
		t.Fatal(err)
	}
	if got, err := get(p.fs, "/docs/b.txt"); got != "fine" {
		t.Errorf("another hard link: %q, %v", got, err)
	}
}

// Somebody who may write renames a link and a folder all the time, so that
// the name of a request leads to the data folder only between two steps.
func TestDirRace(t *testing.T) {
	integ.Need(t)
	p := newPlace(t)
	p.write(filepath.Join(p.docs, "x", "accounts", "one", "state"), "fine")
	p.link("../Library/Support/TailSocks", filepath.Join(p.docs, "l"))
	dir := p.keep.Dir(ctx, p.docs)
	const name = "/x/accounts/one/state"
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			// An error only means that this round does nothing.
			dir.Rename(ctx, "/x", "/y")
			dir.Rename(ctx, "/l", "/x")
			dir.Rename(ctx, "/x", "/l")
			dir.Rename(ctx, "/y", "/x")
		}
	})
	var read, written int
	for n := range 3000 {
		switch n % 4 {
		case 0:
			if put(dir, name, "fine") == nil {
				written++
			}
		case 1:
			dir.Mkdir(ctx, "/x/new", 0o777)
			dir.RemoveAll(ctx, "/x/new")
			put(dir, "/x/new2", "x")
			dir.RemoveAll(ctx, "/x/new2")
		default:
			switch got, err := get(dir, name); {
			case strings.Contains(got, secret):
				t.Fatal("it served the state")
			case err == nil:
				read++
			}
		}
	}
	close(stop)
	wg.Wait()
	p.unchanged("after the race")
	if read == 0 || written == 0 {
		t.Errorf("only %d reads and %d writes worked, so this shows nothing", read, written)
	}
}

// Two devices rename at once. One moves what is in a folder while the other
// one puts a link to the data folder in its place.
func TestDirRaceOfRenames(t *testing.T) {
	integ.Need(t)
	p := newPlace(t)
	p.write(filepath.Join(p.docs, "x", "accounts", "one", "state"), "fine")
	p.link("../Library/Support/TailSocks", filepath.Join(p.docs, "l"))
	var wg sync.WaitGroup
	var moved [2]atomic.Int64
	stop := make(chan struct{})
	for n, all := range [][][2]string{
		{{"/x", "/y"}, {"/l", "/x"}, {"/x", "/l"}, {"/y", "/x"}},
		{{"/x/accounts", "/out"}, {"/out", "/x/accounts"}},
	} {
		dir := p.keep.Dir(ctx, p.docs) // each device uses another share
		wg.Go(func() {
			for step := 0; ; step++ {
				select {
				case <-stop:
					return
				default:
				}
				// The second one must not always come after the same step of
				// the first one.
				names := all[(step+n*rand.IntN(2))%len(all)]
				if dir.Rename(ctx, names[0], names[1]) == nil {
					moved[n].Add(1)
				}
			}
		})
	}
	const enough = 300
	end := time.Now().Add(30 * time.Second)
	for moved[0].Load() < enough || moved[1].Load() < enough {
		if _, err := os.Stat(filepath.Join(p.data, "accounts", "one", "state")); err != nil {
			t.Errorf("the data folder has changed: %v", err)
			break
		}
		if time.Now().After(end) {
			t.Errorf("only %d and %d renames worked, so this shows nothing", moved[0].Load(), moved[1].Load())
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(stop)
	wg.Wait()
	p.unchanged("after the race")
}

// Another process cannot be asked for the files that it has open, nor can the
// layer itself.
func TestDirNeverServesOpenFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such files")
	}
	p := newPlace(t)
	f, err := os.Open(filepath.Join(p.data, "accounts", "one", "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	root := p.keep.Dir(ctx, "/")
	name := fmt.Sprintf("/dev/fd/%d", f.Fd())
	if b, err := os.ReadFile(name); string(b) != secret {
		t.Fatalf("the system has no %s, so this shows nothing: %q, %v", name, b, err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil { // on macOS the other one moved it
		t.Fatal(err)
	}
	if got, err := get(root, name); err == nil {
		t.Errorf("%s: %q", name, got)
	}
	if runtime.GOOS != "linux" {
		return
	}
	for _, name := range []string{"/proc/self/environ", "/proc/self/mem", fmt.Sprintf("/proc/%d/cmdline", os.Getpid())} {
		if got, err := get(root, name); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s: %d bytes, %v", name, len(got), err)
		}
	}
	if got, err := get(root, "/proc/self/root"+filepath.ToSlash(p.data)+"/accounts/one/state"); err == nil {
		t.Errorf("through the root of a process: %q", got)
	}
}

// On macOS the same folder has another path, without any link.
func TestDirOtherRoot(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS has it")
	}
	p := newPlace(t)
	other := "/System/Volumes/Data" + p.home
	if _, err := os.Stat(other); err != nil {
		t.Skip("NOT CHECKED:", err)
	}
	dir := p.keep.Dir(ctx, other)
	if got, err := get(dir, "/docs/a.txt"); got != "fine" {
		t.Fatalf("%q, %v", got, err)
	}
	p.refused(dir, "the other path", "/Library/Support/TailSocks/accounts/one/state")
}

// If the data folder cannot be found, nothing can be compared.
func TestDirWithoutTheDataFolder(t *testing.T) {
	p := newPlace(t)
	if err := p.keep.Check(); err != nil {
		t.Error(err)
	}
	p.keep = NewKeep(filepath.Join(p.home, "gone"), p.data)
	if err := p.keep.Check(); err == nil {
		t.Error("it can be told from others without being there")
	}
	dir := p.keep.Dir(ctx, p.home)
	if got, err := get(dir, "/docs/a.txt"); err == nil {
		t.Errorf("served %q", got)
	}
	if err := put(dir, "/docs/new", "x"); err == nil {
		t.Error("written")
	}
}

func TestLook(t *testing.T) {
	p := newPlace(t)
	home := filepath.Join(p.home, "docs")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	system := "/etc"
	if runtime.GOOS == "windows" {
		system = os.Getenv("SystemRoot")
	}
	for path, want := range map[string]Look{
		p.data:                            {Ours: true},
		filepath.Join(p.data, "accounts"): {Ours: true},
		filepath.Dir(p.data):              {Data: true},
		p.home:                            {Data: true, Home: true},
		p.docs:                            {Home: true},
	} {
		if got, err := p.keep.Look(path); got != want || err != nil {
			t.Errorf("%s: %+v, %v, want %+v", path, got, err, want)
		}
	}
	if got, err := p.keep.Look(system); !got.System || err != nil {
		t.Errorf("%s: %+v, %v", system, got, err)
	}
	if got, err := p.keep.Look(filepath.VolumeName(p.home) + string(filepath.Separator)); !got.System || !got.Data || err != nil {
		t.Errorf("the whole disk: %+v, %v", got, err)
	}
	if _, err := p.keep.Look(filepath.Join(p.home, "none")); !Gone(err) {
		t.Errorf("a missing folder: %v", err)
	}
	if _, err := p.keep.Look(filepath.Join(p.docs, "a.txt")); err == nil || Gone(err) {
		t.Errorf("a file: %v", err)
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		closed := filepath.Join(p.home, "closed")
		if err := os.Mkdir(closed, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := p.keep.Look(closed); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("a folder without rights: %v", err)
		}
	}
	p.link(filepath.Dir(p.data), filepath.Join(p.docs, "l"))
	if got, err := p.keep.Look(filepath.Join(p.docs, "l")); !got.Data || !strings.HasSuffix(got.Real, "Support") || err != nil {
		t.Errorf("a link: %+v, %v", got, err)
	}
}

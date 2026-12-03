package taildrop

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// late is a world whose stops wait only for a moment, with its log.
type late struct {
	*world
	mu  sync.Mutex
	log strings.Builder
}

func newLate(t *testing.T) *late {
	integ.Need(t)
	old := patience
	patience = 50 * time.Millisecond
	l := &late{world: newWorld(t)}
	l.box.Close()
	l.reopen()
	t.Cleanup(func() {
		l.box.Close()
		patience = old
	})
	return l
}

func (l *late) reopen() {
	cfg := l.box.cfg
	cfg.Logf = func(format string, a ...any) {
		l.mu.Lock()
		defer l.mu.Unlock()
		fmt.Fprintf(&l.log, format+"\n", a...)
	}
	cfg.Open = func(context.Context, []string) (io.ReadCloser, int64, error) { return text("theirs") }
	l.box = Open(cfg)
}

func (l *late) logged(want string) {
	l.t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !strings.Contains(l.log.String(), want) {
		l.t.Errorf("the log does not have %q:\n%s", want, l.log.String())
	}
}

// hang stops every worker right before it gives a file its name, as a disk
// that does not answer would, until go on is called.
func (l *late) hang() (goOn func()) {
	publishing.Lock()
	goOn = sync.OnceFunc(publishing.Unlock)
	l.t.Cleanup(goOn) // before the box is closed
	return goOn
}

// hangs waits for the worker that has come there.
func (l *late) hangs() {
	l.t.Helper()
	stacks := make([]byte, 1<<20)
	l.until("a worker that waits for the disk", func(*protocol.Taildrop) bool {
		return strings.Contains(string(stacks[:runtime.Stack(stacks, true)]), "/taildrop.publish(")
	})
}

// returns fails if stop waits for what hangs.
func (l *late) returns(what string, stop func()) {
	l.t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		stop()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		l.t.Fatalf("%s waits for the disk", what)
	}
}

// workers waits until all work of a box has ended, also after its Close.
func (l *late) workers(b *Box) {
	l.t.Helper()
	l.returns("a worker", b.work.Wait)
}

func (l *late) read(path string) string {
	l.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		l.t.Fatal(err)
	}
	return string(b)
}

func TestStopDoesNotWaitForTheDisk(t *testing.T) {
	l := newLate(t)
	goOn := l.hang()
	id := l.download("", "a.txt")
	l.hangs()
	l.returns("the stop", func() { l.box.CancelAll(Canceled("stopped")) })
	l.logged("download " + id + " was stopped, but still waits")

	// The same file again, while the late one still has its part.
	next := l.download("", "a.txt")
	if next == id {
		t.Fatal("both are one")
	}
	l.until("two parts", func(*protocol.Taildrop) bool { return len(files(l.own())) == 2 })
	goOn()
	if d := l.reach(id, protocol.DownloadCanceled); d.Error != "stopped" || d.Saved != "" {
		t.Errorf("the late one: %+v", d)
	}
	l.reach(next, protocol.DownloadDone)
	l.want(l.own(), map[string]string{"a.txt": "theirs"})
	l.workers(l.box)
	l.clean(l.own())
}

func TestCloseDoesNotWaitForTheDisk(t *testing.T) {
	l := newLate(t)
	goOn := l.hang()
	l.download("", "a.txt")
	l.hangs()
	old := l.box
	l.returns("Close", old.Close)
	l.logged("not all work has ended")
	parts := l.read(old.partsFile())
	goOn()
	l.workers(old)
	l.want(l.own(), nil) // not published, and it has deleted its part
	if now := l.read(old.partsFile()); now != parts {
		t.Errorf("after Close it has changed the list of parts from %s to %s", parts, now)
	}
	l.reopen()
	l.clean(l.own())
}

func TestCloseDoesNotWaitForAReceivedFile(t *testing.T) {
	l := newLate(t)
	goOn := l.hang()
	source := l.arrive("a.txt", "content")
	l.box.Save()
	l.hangs()
	old := l.box
	l.returns("Close", old.Close)
	state := l.read(old.file())
	goOn()
	l.workers(old)
	l.want(l.own(), nil)
	if now := l.read(old.file()); now != state {
		t.Errorf("after Close it has changed the state from %s to %s", state, now)
	}
	if got := l.read(source); got != "content" {
		t.Errorf("the received file has %q", got)
	}
	// The next one saves it, and only once.
	l.reopen()
	l.collect()
	l.want(l.own(), map[string]string{"a.txt": "content"})
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Errorf("it is still in the private folder: %v", err)
	}
}

// A send can wait for the disk too. Here ctx does not end that.
func TestStopDoesNotWaitForASend(t *testing.T) {
	for what, end := range map[string]func(b *Box){
		"stop":  func(b *Box) { b.CancelAll(Canceled("stopped")) },
		"Close": func(b *Box) { b.Close() },
	} {
		t.Run(what, func(t *testing.T) {
			l := newLate(t)
			began, disk := make(chan struct{}), make(chan struct{})
			goOn := sync.OnceFunc(func() { close(disk) })
			t.Cleanup(goOn)
			var read error
			l.world.mu.Lock()
			l.push = func(ctx context.Context, _ string, _ int64, r io.Reader) error {
				close(began)
				<-disk
				_, read = io.ReadAll(r)
				return ctx.Err() // as PushFile does
			}
			l.world.mu.Unlock()
			file := write(t, filepath.Join(t.TempDir(), "a.txt"), "one")
			ids, err := l.box.Send("n1", "phone", []string{file})
			if err != nil {
				t.Fatal(err)
			}
			<-began
			l.returns(what, func() { end(l.box) })
			l.logged("send " + ids[0] + " was stopped, but has not ended")
			state := l.read(l.box.file())
			goOn()
			l.workers(l.box)
			if what == "Close" {
				if now := l.read(l.box.file()); now != state {
					t.Errorf("after Close it has changed the state from %s to %s", state, now)
				}
				// The last bytes are only given away once that is recorded.
				if read == nil {
					t.Error("after Close the whole file was given away")
				}
				return
			}
			if s := l.box.View().Sends; len(s) != 1 || s[0].State != protocol.SendCanceled || s[0].Error != "stopped" {
				t.Errorf("the late one: %+v", s)
			}
		})
	}
}

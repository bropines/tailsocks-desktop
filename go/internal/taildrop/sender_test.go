package taildrop

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// done is tailscaled's message that a file has its final name.
func (w *world) done(name, node string, size int64, started time.Time) ipn.PartialFile {
	return ipn.PartialFile{
		Name: name, Started: started, DeclaredSize: size, Received: size, Done: true,
		PartialPath: filepath.Join(Incoming(w.dir), name+"."+node+".partial"),
		FinalPath:   filepath.Join(Incoming(w.dir), name),
	}
}

func (w *world) tell(f ...ipn.PartialFile) { w.box.Notify(f) }

// now returns a time after all that was read from the clock before, and before
// all that is read later. Windows' clock has steps of up to 16 ms, and what
// these tests do in one step takes longer between real devices.
func now() time.Time {
	next := func(after time.Time) time.Time {
		for {
			if n := time.Now(); n.After(after) {
				return n
			}
			time.Sleep(time.Millisecond)
		}
	}
	n := next(time.Now())
	next(n)
	return n
}

// names counts the files in a folder without opening them: on Windows a file
// that is open for reading cannot be deleted, and the box deletes the ones that
// this test waits for.
func names(dir string) int {
	entries, _ := os.ReadDir(dir)
	return len(entries)
}

// saved waits until n files are saved and nothing is left to move.
func (w *world) saved(n int) {
	w.t.Helper()
	w.box.Save()
	w.until("the files are saved", func(v *protocol.Taildrop) bool {
		return len(v.Received) == n && names(Incoming(w.dir)) == 0
	})
}

// wantFrom checks the senders, the newest file first.
func (w *world) wantFrom(what string, want ...string) {
	w.t.Helper()
	var got []string
	for _, f := range w.box.View().Received {
		got = append(got, f.From)
	}
	if !slices.Equal(got, want) {
		w.t.Errorf("%s: the senders are %q, want %q", what, got, want)
	}
}

// tailscaled renames a file first and tells about it later, and any other
// message makes us look for files.
func TestLateSender(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.saved(1)
	w.wantFrom("before the message", "")
	w.tell(w.done("a.txt", "n1", 3, began))
	w.wantFrom("after the message", "phone")
}

// A late message is about the file before, not about the next one with that
// name.
func TestLateSenderIsNotForTheNextFile(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.saved(1)
	w.tell(w.done("a.txt", "n1", 3, began))
	w.arrive("a.txt", "from another device")
	w.saved(2)
	w.wantFrom("the next file", "", "phone")
}

func TestSenderInTime(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	f := w.done("a.txt", "n1", 3, began)
	w.tell(f)
	w.saved(1)
	w.wantFrom("the message came first", "phone")
	// tailscaled repeats it in the lists of other transfers.
	w.arrive("a.txt", "two")
	w.tell(f)
	w.saved(2)
	w.tell(f)
	w.wantFrom("an old message again", "", "phone")
}

// The message comes after a save has begun and before it ends.
func TestSenderWhileSaving(t *testing.T) {
	w := newWorld(t)
	began := now()
	source := w.arrive("a.txt", "one")
	m := move{ID: "M", Source: source, Final: write(t, filepath.Join(t.TempDir(), "a.txt"), "one"), Size: 3}
	if m.From = w.box.moves(source, m.ID); m.From != "" {
		t.Errorf("before the message it came from %q", m.From)
	}
	w.tell(w.done("a.txt", "n1", 3, began))
	if err := w.box.saved(m); err != nil {
		t.Fatal(err)
	}
	w.wantFrom("after the save", "phone")
}

// The app is told, and so is the next tailsocksd.
func TestLateSenderIsKept(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.saved(1)
	w.quiet()
	changes := 0
	w.box.cfg.Changed = func() { changes++ }
	w.tell(w.done("a.txt", "n1", 3, began))
	if changes == 0 {
		t.Error("the app is not told")
	}
	w.box.Close()
	w.open("Home")
	w.wantFrom("after a restart", "phone")
}

// The same device sends two files with one name, the second one begins while
// the first is still there, and both messages come late.
func TestLateSendersOfOneDevice(t *testing.T) {
	for name, order := range map[string][]int{"in order": {0, 1}, "the other way": {1, 0}} {
		w := newWorld(t)
		a := w.done("a.txt", "n1", 3, now())
		w.arrive("a.txt", "one")
		b := w.done("a.txt", "n1", 3, now())
		w.saved(1)
		w.arrive("a.txt", "two")
		w.saved(2)
		messages := []ipn.PartialFile{a, b}
		w.tell(messages[order[0]])
		w.wantFrom(name+", one message", "", "")
		w.tell(messages[order[1]])
		w.wantFrom(name, "phone", "phone")
	}
}

// Two devices send files with one name at the same time.
func TestSendersOfOneName(t *testing.T) {
	for name, order := range map[string][]int{
		"in order": {0, 1}, "the other way": {1, 0}, "the first is lost": {1}, "the second is lost": {0},
	} {
		w := newWorld(t)
		began := now()
		messages := []ipn.PartialFile{w.done("a.txt", "n1", 3, began), w.done("a.txt", "n2", 3, began)}
		w.arrive("a.txt", "one")
		w.saved(1)
		w.arrive("a.txt", "two")
		for _, n := range order {
			w.tell(messages[n]) // the second file is there, but not looked at
		}
		w.saved(2)
		w.wantFrom(name, "", "")
	}
	// Not at the same time: then it is certain.
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.saved(1)
	w.tell(w.done("a.txt", "n1", 3, began))
	began = now()
	w.arrive("a.txt", "two")
	w.saved(2)
	w.tell(w.done("a.txt", "n2", 3, began))
	w.wantFrom("one after the other", "n2", "phone")
}

// tailscaled throws the second of two files with the same name and content
// away, so two messages are about one file.
func TestReplacedFile(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.tell(w.done("a.txt", "n1", 3, began))
	w.tell(w.done("a.txt", "n2", 3, began))
	w.saved(1)
	w.wantFrom("two devices", "")

	w = newWorld(t)
	began = now()
	w.arrive("a.txt", "one")
	w.tell(w.done("a.txt", "n1", 3, began))
	w.saved(1)
	w.arrive("a.txt", "from a third device")
	w.tell(w.done("a.txt", "n2", 3, began)) // about the first one
	w.saved(2)
	w.wantFrom("a message about the first one", "", "phone")

	// Somebody else takes the file away.
	w = newWorld(t)
	began = now()
	if err := os.Remove(w.arrive("a.txt", "one")); err != nil {
		t.Fatal(err)
	}
	w.tell(w.done("a.txt", "n1", 3, began))
	w.arrive("a.txt", "another one")
	w.saved(1)
	w.wantFrom("after a file that was taken away", "")
}

func TestSenderAfterRestart(t *testing.T) {
	// A message about a file that the last tailsocksd saved.
	w := newWorld(t)
	old := w.done("a.txt", "n1", 3, now())
	w.box.Close()
	w.open("Home")
	w.arrive("a.txt", "from another device")
	w.tell(old)
	w.saved(1)
	w.tell(old)
	w.wantFrom("an old message", "")

	// A file that was there before, and one that is thrown away for it.
	w = newWorld(t)
	w.box.Close()
	w.arrive("a.txt", "one")
	w.open("Home")
	w.tell(w.done("a.txt", "n1", 3, now()))
	w.saved(1)
	w.wantFrom("a file from before", "")

	// At the same step of the clock nobody knows which was first.
	w = newWorld(t)
	w.arrive("a.txt", "one")
	w.tell(w.done("a.txt", "n1", 3, w.box.senders.since))
	w.saved(1)
	w.wantFrom("as old as what we know", "")

	// We have seen this transfer go on, so its file is new. The first message
	// that it is done has no final name yet.
	w = newWorld(t)
	f := w.done("b.txt", "n1", 3, now())
	w.box.Close()
	w.open("Home")
	going := f
	going.Done, going.FinalPath, going.Received = false, "", 1
	w.tell(going)
	going.Done = true
	w.tell(going)
	w.tell() // it is done, so it is not lost
	w.arrive("b.txt", "two")
	w.saved(1)
	w.tell(f)
	w.wantFrom("a transfer that we have seen", "phone")
}

// What is remembered has a limit, and then old messages count no more.
func TestSendersHaveALimit(t *testing.T) {
	w := newWorld(t)
	began := now()
	w.arrive("a.txt", "one")
	w.saved(1)
	w.box.mu.Lock()
	for range maxArrivals {
		w.box.senders.arrivals = append(w.box.senders.arrivals, &arrival{name: "x", gone: time.Now()})
	}
	w.box.mu.Unlock()
	w.arrive("b.txt", "two")
	w.saved(2)
	w.arrive("a.txt", "new")
	w.tell(w.done("a.txt", "n1", 3, began))
	w.saved(3)
	w.wantFrom("after the limit", "", "", "")
	w.box.mu.Lock()
	defer w.box.mu.Unlock()
	if n := len(w.box.senders.arrivals); n > maxArrivals+1 {
		t.Errorf("%d files are remembered", n)
	}
}

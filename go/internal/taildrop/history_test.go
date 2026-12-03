package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

func (w *world) entries() []string {
	var all []string
	for _, e := range w.box.History().Entries {
		all = append(all, strings.Join([]string{e.Direction, e.Name, e.Device, e.State}, " "))
	}
	return all
}

// TestHistory has what was sent and received, what failed, and each attempt.
func TestHistory(t *testing.T) {
	w := newWorld(t)
	if h := w.box.History(); len(h.Entries) != 0 || h.Entries == nil || h.Limit != 500 || h.Problem != "" {
		t.Errorf("at first: %+v", h)
	}
	w.arrive("got.txt", "theirs")
	w.collect()
	w.box.Notify([]ipn.PartialFile{{Name: "lost.iso", DeclaredSize: 10, PartialPath: "lost.iso.n1.partial"}})
	w.box.Notify([]ipn.PartialFile{}) // it was never done

	fail := errors.New("403 Forbidden: Taildrop disabled")
	w.push = func(_ context.Context, _ string, _ int64, r io.Reader) error {
		_, err := io.Copy(io.Discard, r)
		return errors.Join(err, fail)
	}
	id := w.send(write(t, filepath.Join(t.TempDir(), "mine.txt"), "mine"))[0]
	w.untilState(id, protocol.SendFailed)
	w.mu.Lock()
	w.push = nil
	w.mu.Unlock()
	if err := w.box.Retry(id); err != nil {
		t.Fatal(err)
	}
	w.untilState(id, protocol.SendDone)

	want := map[string]bool{
		"received got.txt  done": true, "received lost.iso phone failed": true,
		"sent mine.txt phone failed": true, "sent mine.txt phone done": true,
	}
	check := func() {
		t.Helper()
		got := w.entries()
		for _, e := range got {
			if !want[e] {
				t.Errorf("there is %q", e)
			}
		}
		if len(got) != len(want) {
			t.Errorf("the history is %q", got)
		}
	}
	check()
	ids := map[string]bool{}
	for _, e := range w.box.History().Entries {
		if ids[e.ID] || e.At == 0 {
			t.Errorf("no ID of its own, or no time: %+v", e)
		}
		ids[e.ID] = true
	}
	w.box.Close()
	w.open("Home")
	check() // after a new start
}

// TestHistoryNeverSaysMoreThanIsKnown: only tailscaled's answer says that a
// file was sent, and only its refusal that it was not.
func TestHistoryNeverSaysMoreThanIsKnown(t *testing.T) {
	for _, c := range []struct {
		push  error
		all   bool // the device got all bytes
		want  string
		sends string
	}{
		{nil, true, protocol.SendDone, protocol.SendDone},
		{errors.New("403 Forbidden: Taildrop disabled"), true, protocol.SendFailed, protocol.SendFailed},
		{errors.New("502 Bad Gateway: no answer"), true, protocol.TaildropUnknown, protocol.SendFailed},
		{errors.New("502 Bad Gateway: no answer"), false, protocol.SendFailed, protocol.SendFailed},
	} {
		w := newWorld(t)
		w.push = func(_ context.Context, _ string, _ int64, r io.Reader) error {
			if c.all {
				io.Copy(io.Discard, r)
			}
			return c.push
		}
		id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
		s := w.untilState(id, c.sends)
		if unsure := c.want == protocol.TaildropUnknown; s.Unsure != unsure {
			t.Errorf("%v: the send is %+v", c, s)
		}
		if e := w.box.History().Entries[0]; e.State != c.want {
			t.Errorf("%v: the entry is %+v", c, e)
		}
	}

	// A layer that crashed may have sent all of it.
	maybe := send{Send: protocol.Send{State: protocol.SendFailed, Error: ErrEnded.Error()}, Whole: true}
	if e := maybe.entry(); e.State != protocol.TaildropUnknown {
		t.Errorf("after a crash: %+v", e)
	}
	earlier := send{Send: protocol.Send{State: protocol.SendFailed, Reason: protocol.SendReasonMaybeThere}}
	if e := earlier.entry(); e.State != protocol.TaildropUnknown {
		t.Errorf("perhaps there from before: %+v", e)
	}
	if e := receivedEntry(protocol.ReceivedFile{Name: "a"}); e.State != protocol.TaildropUnknown {
		t.Errorf("nothing says that it was saved: %+v", e)
	}
	// What goes on is no entry.
	w := newWorld(t)
	started, goOn := w.slow()
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "one")
	ids := w.send(path, path)
	<-started
	if got := w.entries(); len(got) != 0 {
		t.Errorf("before the end there is %q", got)
	}
	close(goOn)
	w.untilState(ids[1], protocol.SendDone)
}

// TestHistoryHasALimit also makes sure that the older entries have no paths.
func TestHistoryHasALimit(t *testing.T) {
	var s state
	for n := range 300 {
		at := int64(1000 + 2*n)
		s.addReceived(protocol.ReceivedFile{ID: fmt.Sprint("r", n), Name: "r", Path: "/secret/place", At: at})
		s.Sends = append(s.Sends, send{
			Send: protocol.Send{ID: fmt.Sprint("s", n), Name: "s", State: protocol.SendDone, At: at + 1},
			Path: "/secret/place",
		})
		s.trim()
	}
	s.Sends = append(s.Sends, send{Send: protocol.Send{ID: "now", State: protocol.SendQueued}})
	b := &Box{st: s}
	h := b.History()
	if len(s.Received) != maxReceived || len(s.Past) != maxHistory-maxReceived-maxFinished || len(h.Entries) != maxHistory {
		t.Fatalf("%d received, %d older and %d together", len(s.Received), len(s.Past), len(h.Entries))
	}
	seen := map[string]bool{}
	for n, e := range h.Entries {
		if n > 0 && e.At > h.Entries[n-1].At {
			t.Fatalf("%+v is after %+v", e, h.Entries[n-1])
		}
		if seen[e.ID] || e.ID == "now" {
			t.Errorf("%+v is there twice, or not over", e)
		}
		seen[e.ID] = true
		if strings.Contains(fmt.Sprintf("%+v", e), "secret") {
			t.Errorf("there is a path: %+v", e)
		}
	}
	if !seen["r299"] || !seen["s299"] || seen["r0"] || seen["s0"] {
		t.Error("not the newest are kept")
	}

	// The same file is never there twice.
	s = state{Past: []protocol.TaildropEntry{{ID: "x"}}}
	s.addReceived(protocol.ReceivedFile{ID: "x"})
	if len(s.Past) != 0 || len(s.Received) != 1 {
		t.Errorf("twice: %+v", s)
	}
}

func TestHistoryTextsAreShort(t *testing.T) {
	long := strings.Repeat("я", 5000)
	e := (&send{Send: protocol.Send{Name: long, NodeName: long, Error: long}}).entry()
	for _, text := range []string{e.Name, e.Device, e.Error} {
		if len(text) > maxHistoryReason || !strings.HasSuffix(text, "…") || !utf8.ValidString(text) {
			t.Errorf("a text has %d bytes", len(text))
		}
	}
	if len(e.Name) > maxHistoryName || len(e.Device) > maxHistoryName {
		t.Errorf("names of %d and %d bytes", len(e.Name), len(e.Device))
	}
	name := strings.Repeat("a", maxHistoryName)
	if e := receivedEntry(protocol.ReceivedFile{Name: name}); e.Name != name {
		t.Error("a name of the usual length is cut")
	}
}

// TestHistoryOfAnOlderLayer: such a file has no older entries, and sends
// without a time.
func TestHistoryOfAnOlderLayer(t *testing.T) {
	w := newWorld(t)
	w.box.Close()
	path := write(t, filepath.Join(w.dir, "taildrop.json"), `{"version": 1, "own": "/own",
		"received": [{"id": "R1", "name": "r.txt", "path": "/own/r.txt", "from": "phone", "size": 3, "at": 1790000000}],
		"sends": [
			{"id": "S1", "node": "n1", "node_name": "nas", "name": "old.txt", "size": 1, "sent": 1, "speed": 0, "state": "done", "path": "/a"},
			{"id": "S2", "node": "n1", "node_name": "nas", "name": "new.txt", "size": 1, "sent": 1, "speed": 0, "state": "canceled", "path": "/b", "at": 1790000001}
		]}`)
	before, _ := os.ReadFile(path)
	w.open("Home")
	want := "[sent new.txt nas canceled received r.txt phone done sent old.txt nas done]"
	if got := fmt.Sprint(w.entries()); got != want {
		t.Errorf("the history is %s", got)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("reading has changed the file to %s", after)
	}
	if err := w.box.SetFolder(t.TempDir()); err != nil { // writes all of it
		t.Fatal(err)
	}
	if got := fmt.Sprint(w.entries()); got != want {
		t.Errorf("after writing it is %s", got)
	}
	if fi, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v, %v", fi.Mode(), err)
	}
}

func TestDamagedHistory(t *testing.T) {
	for _, damaged := range []string{"{", `{"version": 1, "past": 5}`, `{"version": 9}`} {
		w := newWorld(t)
		w.box.Close()
		path := write(t, filepath.Join(w.dir, "taildrop.json"), damaged)
		w.open("Home")
		h := w.box.History()
		if len(h.Entries) != 0 || !strings.Contains(h.Problem, path) {
			t.Errorf("%s: the history is %+v", damaged, h)
		}
		if _, err := w.box.Send("n1", "phone", []string{path}); err == nil {
			t.Errorf("%s: something new was written", damaged)
		}
		w.box.Close()
		if b, _ := os.ReadFile(path); string(b) != damaged {
			t.Errorf("%s was replaced with %q", damaged, b)
		}
	}
}

func TestHistoryGetsALateSender(t *testing.T) {
	w := newWorld(t)
	w.box.senders.arrivals = []*arrival{{id: "R1", from: "phone"}}
	w.box.st.Past = []protocol.TaildropEntry{{ID: "R1", Name: "a"}, {ID: "R2", Name: "b"}}
	w.box.updateSenders()
	if p := w.box.History().Entries; p[0].Device != "phone" || p[1].Device != "" {
		t.Errorf("the history is %+v", p)
	}
}

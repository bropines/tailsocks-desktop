package taildrop

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
)

// device refuses as a real one does, as often as a test wants, and tailscaled
// lists all attempts. Nothing here depends on a race.
type device struct {
	w *world

	mu       sync.Mutex
	refuse   int // how often, -1 for always
	answer   error
	attempts int
	got      []string
	list     []*ipn.OutgoingFile
	silent   bool // tailscaled's list does not come
}

var errRefused = errors.New("409 Conflict: file already exists\n")

func newDevice(w *world, refuse int) *device {
	d := &device{w: w, refuse: refuse, answer: errRefused}
	w.mu.Lock()
	w.push = d.push
	w.mu.Unlock()
	return d
}

func (d *device) push(_ context.Context, name string, _ int64, r io.Reader) error {
	d.mu.Lock()
	d.attempts++
	f := &ipn.OutgoingFile{PeerID: "n1", Name: url.PathEscape(name), Started: time.Now()}
	d.list = append(d.list, f)
	refused := d.refuse != 0
	if d.refuse > 0 {
		d.refuse--
	}
	answer := d.answer
	d.mu.Unlock()
	// The HTTP client may have read all of a small file before the answer.
	b, err := io.ReadAll(r)
	d.mu.Lock()
	f.Finished = true
	if err == nil && refused {
		err = answer
	} else if err == nil {
		d.got = append(d.got, string(b))
	}
	d.mu.Unlock()
	d.tell()
	return err
}

// tell sends tailscaled's list.
func (d *device) tell() {
	d.mu.Lock()
	list, silent := slices.Clone(d.list), d.silent
	d.mu.Unlock()
	if !silent {
		d.w.box.Outgoing(list)
	}
}

// want checks how often it was tried, and what the device has.
func (d *device) want(attempts int, got ...string) {
	d.w.t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.attempts != attempts || !slices.Equal(d.got, got) {
		d.w.t.Errorf("%d attempts, the device has %q; want %d and %q", d.attempts, d.got, attempts, got)
	}
}

// waits changes the times of the waiting.
func waits(t *testing.T, first, most, limit time.Duration) {
	a, b, c := busyFirst, busyMost, busyLimit
	busyFirst, busyMost, busyLimit = first, most, limit
	t.Cleanup(func() { busyFirst, busyMost, busyLimit = a, b, c })
}

func (w *world) untilState(id, state string) protocol.Send {
	w.t.Helper()
	return sent(w.until(state, func(v *protocol.Taildrop) bool { return sent(v, id).State == state }), id)
}

func (w *world) untilBusy(id string) {
	w.t.Helper()
	w.until("the device is busy", func(v *protocol.Taildrop) bool {
		s := sent(v, id)
		return s.State == protocol.SendSending && s.Busy
	})
}

func TestBusyThenSent(t *testing.T) {
	waits(t, time.Millisecond, 4*time.Millisecond, time.Minute)
	for name, content := range map[string]string{"a b.txt": "one", "empty": ""} {
		w := newWorld(t)
		d := newDevice(w, 4)
		id := w.send(write(t, filepath.Join(t.TempDir(), name), content))[0]
		s := w.untilState(id, protocol.SendDone)
		if s.Busy || s.Error != "" || s.Reason != "" || s.Sent != s.Size {
			t.Errorf("%s: %+v", name, s)
		}
		d.want(5, content)
	}
}

func TestBusyForTooLong(t *testing.T) {
	waits(t, time.Millisecond, 10*time.Millisecond, 100*time.Millisecond)
	w := newWorld(t)
	d := newDevice(w, -1)
	id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	s := w.untilState(id, protocol.SendFailed)
	if s.Reason != protocol.SendReasonBusy || s.Error != errBusy.Error() || s.Busy || s.Sent != 0 {
		t.Errorf("%+v", s)
	}
	d.mu.Lock()
	if d.attempts < 3 || len(d.got) > 0 {
		t.Errorf("%d attempts, the device has %q", d.attempts, d.got)
	}
	d.refuse = 0
	d.mu.Unlock()
	// The user can try it again, and then it has no old reason.
	if err := w.box.Retry(id); err != nil {
		t.Fatal(err)
	}
	if s := w.untilState(id, protocol.SendDone); s.Reason != "" || s.Error != "" {
		t.Errorf("%+v", s)
	} else if s.At == 0 || time.Since(time.Unix(s.At, 0)) > time.Minute {
		t.Errorf("a send that is over says when it ended: %+v", s)
	}
}

// Each end of the waiting comes at once, though the next attempt is far away,
// and nothing is sent afterwards.
func TestBusyEnds(t *testing.T) {
	waits(t, time.Hour, time.Hour, 2*time.Hour)
	for name, tt := range map[string]struct {
		end          func(w *world, id string)
		state, error string
	}{
		"cancel": {func(w *world, id string) {
			if err := w.box.Cancel(id); err != nil {
				w.t.Error(err)
			}
		}, protocol.SendCanceled, ""},
		"stop":           {func(w *world, _ string) { w.box.CancelAll(Canceled("stopped")); w.box.Settle() }, protocol.SendCanceled, "stopped"},
		"layer shutdown": {func(w *world, _ string) { w.box.Close() }, protocol.SendFailed, ErrEnded.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			d := newDevice(w, 1)
			id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
			w.untilBusy(id)
			began := time.Now()
			tt.end(w, id)
			s := w.untilState(id, tt.state)
			if took := time.Since(began); took > time.Second {
				t.Errorf("it took %v", took)
			}
			if s.Error != tt.error || s.Busy {
				t.Errorf("%+v", s)
			}
			d.want(1)
		})
	}
}

// Only the exact answer starts it: the device chooses the text.
func TestOtherErrorsAreNotTriedAgain(t *testing.T) {
	waits(t, time.Millisecond, time.Millisecond, time.Minute)
	for _, text := range []string{
		"502 Bad Gateway: ", "500 Internal Server Error: file already exists\n",
		"409 Conflict: something else", "403 Forbidden: 409 Conflict: file already exists",
		"broken pipe", "Access denied: file already exists",
	} {
		w := newWorld(t)
		d := newDevice(w, 1)
		d.answer = errors.New(text)
		id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
		reason := ""
		if strings.HasPrefix(text, "502 ") {
			reason = protocol.ReasonConnection
		}
		if s := w.untilState(id, protocol.SendFailed); s.Busy || s.Reason != reason {
			t.Errorf("%q: %+v", text, s)
		}
		d.want(1)
	}
}

// The earlier transfer gave the device the whole file, and only the answer is
// missing. The device may keep it, so another attempt could make two.
func TestNothingIsSentTwice(t *testing.T) {
	waits(t, time.Millisecond, time.Millisecond, time.Minute)
	for _, crash := range []bool{false, true} {
		for _, content := range []string{"one", ""} {
			w := newWorld(t)
			whole := make(chan struct{})
			w.push = func(ctx context.Context, _ string, _ int64, r io.Reader) error {
				if _, err := io.ReadAll(r); err != nil {
					return err
				}
				close(whole)
				<-ctx.Done()
				return ctx.Err()
			}
			id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), content))[0]
			<-whole
			if crash {
				state, err := os.ReadFile(filepath.Join(w.dir, "taildrop.json"))
				if err != nil {
					t.Fatal(err)
				}
				w.box.Close()
				write(t, filepath.Join(w.dir, "taildrop.json"), string(state))
				w.open("Home")
				w.untilState(id, protocol.SendFailed)
			} else {
				w.box.CancelAll(Canceled("stopped"))
			}
			d := newDevice(w, 1) // a second attempt would work
			if err := w.box.Retry(id); err != nil {
				t.Fatal(err)
			}
			s := w.untilState(id, protocol.SendFailed)
			if s.Reason != protocol.SendReasonMaybeThere || s.Error != errMaybeThere.Error() {
				t.Errorf("crash %v, %q: %+v", crash, content, s)
			}
			d.want(1)
			// Nor with a new entry for the same file.
			d.mu.Lock()
			d.refuse = 1
			d.mu.Unlock()
			again := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), content))[0]
			if s := w.untilState(again, protocol.SendFailed); s.Reason != protocol.SendReasonMaybeThere {
				t.Errorf("crash %v, %q, a new entry: %+v", crash, content, s)
			}
			d.want(2)
		}
	}
}

// Another transfer of that name to that device, for example of the CLI, must
// be over before the next attempt, and so must ours. Other ones do not matter.
func TestAnotherTransferIsNotDisturbed(t *testing.T) {
	waits(t, time.Millisecond, time.Millisecond, time.Minute)
	for _, silent := range []bool{false, true} {
		w := newWorld(t)
		d := newDevice(w, 1)
		d.silent = silent // then it is not known
		other := &ipn.OutgoingFile{PeerID: "n1", Name: "a%20b.txt", Finished: silent}
		d.list = []*ipn.OutgoingFile{
			other, {PeerID: "n2", Name: "a%20b.txt"}, {PeerID: "n1", Name: "c.txt"},
		}
		id := w.send(write(t, filepath.Join(t.TempDir(), "a b.txt"), "one"))[0]
		w.untilBusy(id)
		time.Sleep(50 * time.Millisecond) // many pauses
		d.want(1)
		d.mu.Lock()
		over := *other
		over.Finished = true
		d.list[0], d.silent = &over, false
		d.mu.Unlock()
		d.tell()
		w.untilState(id, protocol.SendDone)
		d.want(2, "one")
	}
}

// A tailscaled that was started again has a new list, which is not longer
// than the old one.
func TestBusyAfterTailscaledRestart(t *testing.T) {
	waits(t, time.Millisecond, time.Millisecond, 5*time.Second)
	old := []*ipn.OutgoingFile{
		{PeerID: "n1", Name: "a.txt", Started: time.Now(), Finished: true},
		{PeerID: "n1", Name: "a.txt", Started: time.Now()}, // it ended with that tailscaled
	}
	w := newWorld(t)
	w.box.Outgoing(old)
	d := newDevice(w, 1)
	id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	w.untilState(id, protocol.SendDone)
	d.want(2, "one")

	// A list from before our attempt says nothing about now, also if it is
	// the first one that a new tailsocksd gets.
	w = newWorld(t)
	d = newDevice(w, 1)
	d.silent = true
	id = w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	w.untilBusy(id)
	w.box.Outgoing(old[:1])
	time.Sleep(50 * time.Millisecond) // many pauses
	d.want(1)
}

// A late read after the answer must not count for the refused attempt.
func TestNoReadAfterTheAnswer(t *testing.T) {
	waits(t, 20*time.Millisecond, 20*time.Millisecond, time.Minute)
	w := newWorld(t)
	d := newDevice(w, 0)
	late := make(chan error, 1)
	var once sync.Once
	w.push = func(ctx context.Context, name string, size int64, r io.Reader) (err error) {
		refused := false
		once.Do(func() {
			refused = true
			d.mu.Lock()
			d.list = append(d.list, &ipn.OutgoingFile{PeerID: tailcfg.StableNodeID("n1"), Name: name, Started: time.Now(), Finished: true})
			d.mu.Unlock()
			d.tell()
			go func() {
				time.Sleep(5 * time.Millisecond)
				_, err := io.ReadAll(r)
				late <- err
			}()
		})
		if refused {
			return errRefused
		}
		return d.push(ctx, name, size, r)
	}
	id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	w.untilState(id, protocol.SendDone)
	if err := <-late; err == nil {
		t.Error("it was read after the answer")
	}
	d.want(1, "one")
}

// Only a transfer that was broken off is given time, and never more than that.
func TestSettle(t *testing.T) {
	old := closing
	closing = 300 * time.Millisecond
	t.Cleanup(func() { closing = old })
	took := func(w *world) time.Duration {
		began := time.Now()
		w.box.Settle()
		return time.Since(began)
	}
	w := newWorld(t)
	if d := took(w); d > closing/2 {
		t.Errorf("without a transfer it took %v", d)
	}
	w.untilState(w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0], protocol.SendDone)
	if d := took(w); d > closing/2 {
		t.Errorf("after a good transfer it took %v", d)
	}
	started, _ := w.slow()
	w.send(write(t, filepath.Join(t.TempDir(), "b.txt"), "two"))
	<-started
	w.box.CancelAll(Canceled("stopped"))
	if d := took(w); d < closing/2 || d > closing+time.Second {
		t.Errorf("after a broken transfer it took %v, want about %v", d, closing)
	}
	if d := took(w); d > closing/2 {
		t.Errorf("the second time it took %v", d)
	}
}

// What an older app reads stays the same.
func TestBusyIsStillSending(t *testing.T) {
	waits(t, time.Hour, time.Hour, 2*time.Hour)
	w := newWorld(t)
	newDevice(w, -1)
	id := w.send(write(t, filepath.Join(t.TempDir(), "a.txt"), "one"))[0]
	w.untilBusy(id)
	if s := sent(w.box.View(), id); s.State != protocol.SendSending || s.Sent != 0 || s.Error != "" {
		t.Errorf("%+v", s)
	}
	if strings.Contains(errBusy.Error()+errMaybeThere.Error(), "minute") {
		t.Error("nobody knows that a minute is enough")
	}
}

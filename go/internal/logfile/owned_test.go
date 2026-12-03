package logfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A tailscaled that limits its log has this lock. Another handle of this
// process is for the system like one of another process.
func TestOwned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	lines := numbered(0, 100, 100)
	write(t, path, join(lines))
	owner, err := lock.Log(path)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	do := func() error {
		called = true
		return nil
	}
	if err := TrimThen(path, 1000, do); err != nil || called {
		t.Errorf("TrimThen of a log with an owner: %v, called: %v", err, called)
	}
	if err := Alone(path, do); !errors.Is(err, ErrOwned) || called {
		t.Errorf("Alone: %v, called: %v", err, called)
	}
	if _, err := os.Stat(path + ".1"); err == nil {
		t.Error("there is a FILE.1")
	}
	same(t, "with an owner", backward(t, path), lines)

	owner.Close()
	if err := TrimThen(path, 100_000, do); err != nil || called {
		t.Errorf("TrimThen of a small log: %v, called: %v", err, called)
	}
	if err := TrimThen(path, 1000, do); err != nil || !called {
		t.Errorf("TrimThen without an owner: %v, called: %v", err, called)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() != 0 {
		t.Errorf("after the rotation: %v, %v", fi, err)
	}

	called = false
	if err := Alone(path+" that is missing", do); err != nil || !called {
		t.Errorf("Alone without a log: %v, called: %v", err, called)
	}
	want := errors.New("wanted")
	if err := Alone(path, func() error { return want }); err != want {
		t.Errorf("the error of do: %v", err)
	}
	if err := Alone(path, do); err != nil { // the lock is free again
		t.Error(err)
	}
}

// While FILE is copied, and after a crash then, FILE.1 has some of its lines a
// second time. They are shown once.
func TestCopyIsShownOnce(t *testing.T) {
	lines := numbered(0, 100, 100)
	text := join(lines)
	for _, size := range []int{0, 5, 300, len(text) / 2, len(text)} {
		path := filepath.Join(t.TempDir(), "log")
		write(t, path, text)
		write(t, path+".1", text[:size])
		same(t, fmt.Sprint(size, " bytes, backward"), backward(t, path), lines)
		same(t, fmt.Sprint(size, " bytes, forward"), firstOf(forward(t, path, protocol.LogPos{})), lines)
	}
	// The same first line alone is not a copy.
	path := filepath.Join(t.TempDir(), "log")
	write(t, path+".1", "same\nold\n")
	write(t, path, "same\nnew\nmore\n")
	same(t, "two logs", backward(t, path), []string{"same", "old", "same", "new", "more"})
}

// Another program rotates without our mutex, as tailscaled does, while the log
// is read. Each line is shown once and in order.
func TestReadWhileOwnerRotates(t *testing.T) {
	integ.Need(t)
	path := filepath.Join(t.TempDir(), "log")
	lines := numbered(0, 4000, 100)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	var seen atomic.Int64
	done := make(chan error, 1)
	go func() {
		begin := 0 // the first line in FILE
		for n, l := range lines {
			if fi, err := out.Stat(); err != nil {
				done <- err
				return
			} else if fi.Size() > 20_000 {
				// The reader's place must be in FILE: FILE.1 will be gone.
				for seen.Load() <= int64(begin) && !t.Failed() {
					time.Sleep(time.Millisecond)
				}
				b, err := os.ReadFile(path)
				if err == nil {
					err = os.WriteFile(path+".1", b, 0o600)
				}
				if err == nil {
					err = os.Truncate(path, 0)
				}
				if err != nil {
					done <- err
					return
				}
				begin = n
			}
			if _, err := fmt.Fprintln(out, l); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	var all []string
	place := protocol.LogPos{}
	for end := time.Now().Add(time.Minute); len(all) < len(lines); {
		r, err := Read(path, protocol.LogsParams{After: &place}, hide)
		if err != nil || r.Gap || time.Now().After(end) {
			t.Errorf("after %d lines: %v, gap: %v", len(all), err, r.Gap)
			break
		}
		all = append(all, texts(r.Lines)...)
		place = r.End
		seen.Store(int64(len(all)))
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	if !slices.Equal(all, lines) {
		same(t, "all that was written", all, lines)
	}
	if b, err := os.ReadFile(path + ".1"); err != nil || !strings.HasPrefix(string(b), "line ") {
		t.Errorf("there was no rotation: %v", err)
	}
}

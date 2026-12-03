package tunwin

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

func TestExplain(t *testing.T) {
	why := errors.New(`C:\ProgramData\TailSocks: its owner is ` + sidAnn)
	for _, c := range []struct {
		name     string
		err      error
		logged   bool
		writeErr error
		want     string // the entry, or empty
	}{
		{"before its own log", why, false, nil, "The TUN service ended: " + why.Error()},
		{"it is in its own log", why, true, nil, ""},
		{"no error", nil, false, nil, ""},
		{"the entry fails", why, false, errors.New("no"), "The TUN service ended: " + why.Error()},
	} {
		var entries []string
		err := Explain(func(logged func()) error {
			if c.logged {
				logged()
			}
			return c.err
		}, func(text string) error {
			entries = append(entries, text)
			return c.writeErr
		})
		if err != c.err {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.err)
		}
		if strings.Join(entries, "|") != c.want {
			t.Errorf("%s: entries %q, want %q", c.name, entries, c.want)
		}
	}

	// Windows must be able to take it.
	Explain(func(func()) error { return errors.New("a\x00" + strings.Repeat("ы", 5000)) }, func(text string) error {
		if strings.Contains(text, "\x00") || len(text) > eventLimit+len("…") || !utf8.ValidString(text) || !strings.HasSuffix(text, "ы…") {
			t.Errorf("a long text: %d bytes, %.40q", len(text), text)
		}
		return nil
	})
}

// An entry that hangs, and an error in the service before it, must not keep
// the service from ending.
func TestExplainDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		why, hang, began := errors.New("why"), make(chan struct{}), time.Now()
		defer close(hang)
		err := Explain(func(func()) error { return why }, func(string) error { <-hang; return nil })
		if took := time.Since(began); err != why || took != eventGrace {
			t.Errorf("%v after %v", err, took)
		}
	})
}

func TestSetEventSource(t *testing.T) {
	gone, denied := fmt.Errorf("the key: %w", fs.ErrNotExist), errors.New("denied")
	for _, c := range []struct {
		name           string
		on, there      bool
		remove, add    error
		after, wantErr bool
	}{
		{"add", true, false, nil, nil, true, false},
		{"add again", true, true, nil, nil, true, false},
		{"remove", false, true, nil, nil, false, false},
		{"remove again", false, false, nil, nil, false, false},
		{"it may not be removed", false, true, denied, nil, true, true},
		{"it may not be added", true, false, nil, denied, false, true},
	} {
		there := c.there
		err := setEventSource(c.on, func() error {
			if there {
				return errors.New("it already exists")
			}
			there = c.add == nil
			return c.add
		}, func() error {
			if c.remove != nil {
				return c.remove
			}
			if !there {
				return gone
			}
			there = false
			return nil
		})
		if there != c.after || (err != nil) != c.wantErr {
			t.Errorf("%s: there %v, err = %v", c.name, there, err)
		}
	}
}
